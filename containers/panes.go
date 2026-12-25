package containers

import (
	"github.com/gdamore/tcell/v3"
	"github.com/radix29/gokit/slicex"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/layout"
)

// Panes routes input across a host's actual children and the splitters between
// them: the composition a multi-grid panel would otherwise hand-write as a zone
// enum, a routeDrag switch and an overlayGrid lookup. Children are borrowed
// focus stops (the embedded FocusGroup); the host keeps their geometry, its own
// chrome (toolbars, title rows) and every application key.
//
// Mouse rules (ARCHITECTURE.md § Mouse gestures): a press claims the gesture for
// whatever took it (a splitter, a child, or host chrome through Claim) until
// the physical release, which reaches every child and splitter wherever the
// pointer ended. A child's open overlay outranks positional routing, and held
// input is dropped once an overlay opened or closed since its press. Blur,
// a bounds change and a keyboard splitter move retire the held gesture without
// handing it to another owner.
//
// A host's HandleMouse either delegates wholly to HandleMouse or, with chrome
// of its own, calls Intercept, then its chrome (Claim on each press it
// consumed), then Dispatch.
type Panes[T comparable] struct {
	core.FocusGroup[T]

	// WheelToOwner gives a wheel event during a held gesture to the child that
	// owns it. By default it is swallowed: routing it by position scrolls
	// whatever the pointer drifted over.
	WheelToOwner bool
	// WheelFocus makes a wheel event outside a gesture focus the child it
	// scrolls, as a press does, so the keys that follow act on what moved.
	WheelFocus bool
	// OnLayout re-places the children after a splitter moved, by mouse or key.
	OnLayout func()

	rect      core.Rect
	splitters []*layout.Splitter
	gesture   core.Gesture[paneZone]
	guard     core.OverlayGuard[bool]
}

// paneZone is the gesture owner: a child (by stop index), a splitter, or
// inert host chrome whose route does nothing.
type paneZone struct {
	kind  paneKind
	index int
}

type paneKind int

const (
	paneInert paneKind = iota
	paneChild
	paneSplitter
)

// SetSplitters registers the splitters in key and hit-test order. They take
// part in release and cancellation without becoming focus stops.
func (p *Panes[T]) SetSplitters(splitters ...*layout.Splitter) {
	p.splitters = splitters
}

// SetBounds records the host rect positional routing is confined to, retiring
// a held gesture when it changes: the geometry the press hit is gone.
func (p *Panes[T]) SetBounds(x, y, w, h int) {
	r := core.Rect{X: x, Y: y, W: max(0, w), H: max(0, h)}
	if r != p.rect {
		p.CancelMouseDrag()
	}
	p.rect = r
}

func (p *Panes[T]) Bounds() core.Rect { return p.rect }

// Focus also retires a held gesture on blur and focuses the splitters with the
// host, which is what lets them take their resize keys. Only a change from
// focused retires: a host may reapply its unchanged focus before every event.
func (p *Panes[T]) Focus(on bool) {
	if !on && p.Focused() {
		p.CancelMouseDrag()
	}
	p.FocusGroup.Focus(on)
	for _, sp := range p.splitters {
		sp.Focus(on)
	}
}

// Held reports a gesture between its press and release, cancelled or not.
// A host defers a source rebuild that would retire it until it ends.
func (p *Panes[T]) Held() bool {
	_, held := p.gesture.Owner()
	return held
}

// CancelMouseDrag retires the held gesture and every child's and splitter's
// own capture. The rest of the held press is consumed until its release.
func (p *Panes[T]) CancelMouseDrag() {
	p.gesture.Cancel()
	p.FocusGroup.CancelMouseDrag()
	for _, sp := range p.splitters {
		sp.CancelMouseDrag()
	}
}

// HandleKey offers an open overlay every key, then the splitters' resize keys,
// then the focused child and Tab traversal. A host's own keys go between its
// OverlayActive check and this call.
func (p *Panes[T]) HandleKey(ev *tcell.EventKey) bool {
	if p.OverlayActive() {
		return p.FocusGroup.HandleKey(ev)
	}
	for _, sp := range p.splitters {
		if sp.HandleKey(ev) {
			p.CancelMouseDrag()
			p.layout()
			return true
		}
	}
	return p.FocusGroup.HandleKey(ev)
}

// HandleMouse is Intercept followed by Dispatch, for a host with no chrome of
// its own.
func (p *Panes[T]) HandleMouse(ev *tcell.EventMouse) bool {
	if handled, done := p.Intercept(ev); done {
		return handled
	}
	return p.Dispatch(ev)
}

// Intercept handles everything that precedes positional routing: the release,
// a retired gesture, an overlay change mid-press, the held gesture's owner and
// an open overlay. done reports that the event was settled, with handled the
// answer to return.
func (p *Panes[T]) Intercept(ev *tcell.EventMouse) (handled, done bool) {
	if ev.Buttons() == tcell.ButtonNone {
		p.gesture.Release()
		extra := slicex.Map(p.splitters, func(sp *layout.Splitter) core.MouseHandler { return sp })
		return p.ReleaseMouse(ev, extra...), true
	}
	if p.gesture.Cancelled() {
		return true, true
	}
	// The held gesture goes to its owner ahead of any overlay, after the
	// transition guard, so neither a held button nor a held wheel reaches a
	// popup that opened since the press (GridDetailView's order).
	zone, held := p.gesture.Owner()
	if p.guard.DropWithHeld(ev, !held && ev.Buttons() == tcell.Button1, held, p.OverlayActive) {
		p.CancelMouseDrag()
		return true, true
	}
	if held {
		const wheels = tcell.WheelUp | tcell.WheelDown | tcell.WheelLeft | tcell.WheelRight
		if p.WheelToOwner && ev.Buttons()&wheels != 0 {
			p.route(ev, zone)
		} else {
			p.gesture.Route(ev, p.route)
		}
		return true, true
	}
	if child := p.OverlayChild(); child != nil {
		mouse, ok := child.(core.MouseHandler)
		if !ok {
			return true, true
		}
		p.armChild(ev, child)
		return mouse.HandleMouse(ev), true
	}
	return false, false
}

// Claim arms the gesture for host chrome that consumed a press (a toolbar
// cell that ran its action, a title row), so the held repeats reach nothing.
func (p *Panes[T]) Claim(ev *tcell.EventMouse) {
	p.gesture.ArmButton(ev, paneZone{kind: paneInert}, ev.Buttons())
}

// Dispatch routes by position, inside Bounds: a press to the splitter or child
// under it (the child also takes focus), a wheel to the child under it
// (focusing it only with WheelFocus). A
// press that hits nothing still claims the gesture and reports false.
func (p *Panes[T]) Dispatch(ev *tcell.EventMouse) bool {
	x, y := ev.Position()
	if !p.rect.Contains(x, y) {
		return false
	}
	press := ev.Buttons() == tcell.Button1 || ev.Buttons() == tcell.Button2
	if press {
		for i, sp := range p.splitters {
			if sp.HandleMouse(ev) {
				p.gesture.Arm(ev, paneZone{kind: paneSplitter, index: i})
				p.layout()
				return true
			}
		}
	}
	for i := range p.childCount() {
		child, mouse := p.childAt(i)
		b, ok := child.(core.Bounded)
		if mouse == nil || !ok || !b.Bounds().Contains(x, y) {
			continue
		}
		if press {
			p.gesture.ArmButton(ev, paneZone{kind: paneChild, index: i}, ev.Buttons())
		}
		if press || p.WheelFocus {
			p.Select(p.Stop(i).ID)
		}
		return mouse.HandleMouse(ev)
	}
	if press {
		p.Claim(ev)
	}
	return false
}

// route delivers held input to the zone that took the press.
func (p *Panes[T]) route(ev *tcell.EventMouse, zone paneZone) {
	switch zone.kind {
	case paneSplitter:
		if zone.index < len(p.splitters) && p.splitters[zone.index].HandleMouse(ev) {
			p.layout()
		}
	case paneChild:
		if zone.index < p.childCount() {
			if _, mouse := p.childAt(zone.index); mouse != nil {
				mouse.HandleMouse(ev)
			}
		}
	}
}

func (p *Panes[T]) armChild(ev *tcell.EventMouse, child core.Focusable) {
	for i := range p.childCount() {
		if p.Stop(i).Control == child {
			p.gesture.ArmButton(ev, paneZone{kind: paneChild, index: i}, ev.Buttons())
			return
		}
	}
}

func (p *Panes[T]) childCount() int { return p.StopCount() }

func (p *Panes[T]) childAt(i int) (core.Focusable, core.MouseHandler) {
	// A stop index survives SetStops only while the host keeps its stop order,
	// which every rebinding host does (it registers the same children each time).
	child := p.Stop(i).Control
	mouse, _ := child.(core.MouseHandler)
	return child, mouse
}

func (p *Panes[T]) layout() {
	if p.OnLayout != nil {
		p.OnLayout()
	}
}
