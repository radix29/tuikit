package core

import (
	"slices"

	"github.com/gdamore/tcell/v3"
)

// FocusStop binds a stable identity to an actual child. Available supplies
// visibility or host eligibility, not the child's enabled-field policy.
type FocusStop[T comparable] struct {
	ID        T
	Control   Focusable
	Available func() bool
}

// FocusGroup binds nonmodal child focus, overlays and clipboard targets.
// Tab leaves at either boundary unless Wrap is set. Boundary traversal prepares
// the opposite entry for the next visit. The zero value is an empty group.
type FocusGroup[T comparable] struct {
	Wrap     bool
	stops    []FocusStop[T]
	selected T
	focused  bool
}

// SetStops rebinds borrowed children without blurring the retained target.
func (g *FocusGroup[T]) SetStops(stops ...FocusStop[T]) {
	for _, old := range g.stops {
		if old.Control != nil && !slices.ContainsFunc(stops, func(s FocusStop[T]) bool {
			return s.Control == old.Control
		}) {
			old.Control.Focus(false)
		}
	}
	g.stops = slices.Clone(stops)
	g.Sync()
}

// StopCount and Stop expose the registered stops in traversal order, available
// or not, for a composition routing the mouse to the same children.
func (g *FocusGroup[T]) StopCount() int          { return len(g.stops) }
func (g *FocusGroup[T]) Stop(i int) FocusStop[T] { return g.stops[i] }

func (g *FocusGroup[T]) Focused() bool { return g.focused }
func (g *FocusGroup[T]) Selected() T   { return g.selected }

func (g *FocusGroup[T]) Focus(on bool) {
	g.focused = on
	g.Sync()
}

func (g *FocusGroup[T]) available(i int) bool {
	s := g.stops[i]
	if b, ok := s.Control.(Bounded); ok {
		r := b.Bounds()
		if r.W <= 0 || r.H <= 0 {
			return false
		}
	}
	return s.Control != nil && (s.Available == nil || s.Available())
}

func (g *FocusGroup[T]) index() int {
	first := -1
	for i, s := range g.stops {
		if g.available(i) {
			if s.ID == g.selected {
				return i
			}
			if first < 0 {
				first = i
			}
		}
	}
	return first
}

// Sync normalizes eligibility and applies focus before input or drawing.
func (g *FocusGroup[T]) Sync() {
	index := g.index()
	if index >= 0 {
		g.selected = g.stops[index].ID
	} else {
		var zero T
		g.selected = zero
	}
	for i, s := range g.stops {
		if s.Control != nil && i != index {
			s.Control.Focus(false)
		}
	}
	if index >= 0 {
		g.stops[index].Control.Focus(g.focused)
	}
}

// Select accepts a visible stop without resetting the child's own selection.
func (g *FocusGroup[T]) Select(id T) {
	g.selected = id
	g.Sync()
}

// Child returns the selected eligible control, independently of outer focus.
func (g *FocusGroup[T]) Child() Focusable {
	if i := g.index(); i >= 0 {
		return g.stops[i].Control
	}
	return nil
}

// OverlayChild returns the first registered child with an open overlay.
// Keyboard eligibility can change while a popup still owns input.
func (g *FocusGroup[T]) OverlayChild() Focusable {
	for _, stop := range g.stops {
		if overlay, ok := stop.Control.(interface{ OverlayActive() bool }); ok &&
			overlay.OverlayActive() {
			return stop.Control
		}
	}
	return nil
}

func (g *FocusGroup[T]) OverlayActive() bool { return g.OverlayChild() != nil }

// DrawOverlay draws borrowed children's overlays after the host's content.
func (g *FocusGroup[T]) DrawOverlay(s tcell.Screen) {
	if overlay, ok := g.OverlayChild().(Overlay); ok {
		overlay.DrawOverlay(s)
		return
	}
	for i, stop := range g.stops {
		if overlay, ok := stop.Control.(Overlay); ok && g.available(i) {
			overlay.DrawOverlay(s)
		}
	}
}

// ReleaseMouse resets every registered child's latches, including children
// that became unavailable during the gesture. Extra children, such as splitters,
// participate without becoming keyboard focus stops.
func (g *FocusGroup[T]) ReleaseMouse(ev *tcell.EventMouse, extra ...MouseHandler) bool {
	children := make([]MouseHandler, 0, len(g.stops)+len(extra))
	for _, stop := range g.stops {
		if child, ok := stop.Control.(MouseHandler); ok {
			children = append(children, child)
		}
	}
	return ReleaseMouse(ev, append(children, extra...)...)
}

func (g *FocusGroup[T]) CancelMouseDrag() {
	for _, stop := range g.stops {
		if child, ok := stop.Control.(DragCanceller); ok {
			child.CancelMouseDrag()
		}
	}
}

// FocusedClipboardTarget resolves the popup first, then the focused child.
// A child's ClipboardHost answer, including nil, takes priority over its own
// ClipboardTarget capability.
func (g *FocusGroup[T]) FocusedClipboardTarget() ClipboardTarget {
	child := g.OverlayChild()
	if child == nil {
		if !g.focused {
			return nil
		}
		child = g.Child()
	}
	if host, ok := child.(ClipboardHost); ok {
		return host.FocusedClipboardTarget()
	}
	target, _ := child.(ClipboardTarget)
	return target
}

func (g *FocusGroup[T]) enter(i int, reverse bool) {
	g.selected = g.stops[i].ID
	g.Sync()
	if child, ok := g.stops[i].Control.(FocusEntrant); ok {
		child.FocusEntry(reverse)
	}
}

// FocusEntry implements FocusEntrant: it selects the first (or, reversed, the
// last) available stop and forwards the direction to it.
func (g *FocusGroup[T]) FocusEntry(reverse bool) {
	start, dir := 0, 1
	if reverse {
		start, dir = len(g.stops)-1, -1
	}
	for i := start; i >= 0 && i < len(g.stops); i += dir {
		if g.available(i) {
			g.enter(i, reverse)
			return
		}
	}
	g.Sync()
}

// HandleNavigation traverses only plain Tab/Backtab. Hosts can offer a Form
// the key first while reserving Tab to leave an embedded editor.
func (g *FocusGroup[T]) HandleNavigation(ev *tcell.EventKey) bool {
	dir := TabDirection(ev)
	if dir == 0 {
		return false
	}
	g.Sync()
	cur := g.index()
	if cur < 0 {
		return false
	}
	for i := cur + dir; i >= 0 && i < len(g.stops); i += dir {
		if g.available(i) {
			g.enter(i, dir < 0)
			return true
		}
	}
	g.FocusEntry(dir < 0)
	return g.Wrap
}

// HandleKey offers the actual child first, then the group's traversal.
func (g *FocusGroup[T]) HandleKey(ev *tcell.EventKey) bool {
	if child, ok := g.OverlayChild().(KeyHandler); ok {
		return child.HandleKey(ev)
	}
	g.Sync()
	if child, ok := g.Child().(KeyHandler); ok && child.HandleKey(ev) {
		return true
	}
	return g.HandleNavigation(ev)
}
