package controls

import (
	"slices"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/gokit/slicex"
	"github.com/radix29/tuikit/core"
)

// TabContent is a borrowed child. Input, focus and overlays are optional core
// capabilities; a container never closes a child's application resources.
type TabContent interface {
	core.Bounded
	SetBounds(x, y, w, h int)
	Draw(tcell.Screen)
}

// TabPage couples a label and its explanation with the actual child control.
type TabPage struct {
	Label, Text string
	Content     TabContent
	HideFooter  bool // the child supplies its own footer/status row
}

// NewTabGroupWithPages hosts persistent controls directly, including DataGrid.
// OnSelect binds activation to application data; drawing never requests data.
func NewTabGroupWithPages(pages []TabPage, onSelect func(int)) *TabGroup {
	g := NewTabGroup("", nil, onSelect)
	g.Layout = TabGroupLayout{HeaderRows: 1, CaptionRows: 2, MinContentRows: 4}
	g.Navigation = TabNavigation{Paging: true, WrapPaging: true, Arrows: true, ConsumeBoundary: true}
	g.ActiveSummary = true
	g.SetPages(pages)
	return g
}

// SetPages detaches the old controls after ending captured input. Labels and
// captions are derived from this snapshot, not maintained as parallel inputs.
func (g *TabGroup) SetPages(pages []TabPage) {
	g.cancelPageGesture()
	if child, ok := g.SharedContent.(core.Focusable); ok {
		child.Focus(false)
	}
	for _, page := range g.pages {
		if child, ok := page.Content.(core.Focusable); ok {
			child.Focus(false)
		}
		if page.Content != nil {
			page.Content.SetBounds(0, 0, 0, 0)
		}
	}
	g.pages = slices.Clone(pages)
	if g.pages == nil {
		g.pages = []TabPage{}
	}
	g.Labels = slicex.Map(pages, func(page TabPage) string { return page.Label })
	g.Active, g.Caption = 0, ""
	g.contentFocused = false
	if len(pages) > 0 {
		g.Caption = pages[0].Text
	}
	g.layoutPage()
}

// SetSharedContent retires the previous borrowed child's input, focus and bounds.
// Rebinding also ends a held gesture when the same control is supplied again.
func (g *TabGroup) SetSharedContent(content TabContent) {
	g.cancelPageGesture()
	if child, ok := g.SharedContent.(core.Focusable); ok {
		child.Focus(false)
	}
	if g.SharedContent != nil {
		g.SharedContent.SetBounds(0, 0, 0, 0)
	}
	g.SharedContent = content
	g.layoutPage()
}

// ActiveIndex returns the logical selected page, or -1 for no pages.
func (g *TabGroup) ActiveIndex() int {
	if g.Active < 0 || g.Active >= len(g.pages) {
		return -1
	}
	return g.Active
}

// SetActiveIndex selects a page and invokes OnSelect only when it changes.
func (g *TabGroup) SetActiveIndex(index int) { g.selectTab(index) }

// ActiveContent returns the actual selected control, not a proxy presenter.
func (g *TabGroup) ActiveContent() TabContent {
	return g.pageContent(g.Active)
}

func (g *TabGroup) pageContent(index int) TabContent {
	if index < 0 || index >= len(g.pages) {
		return nil
	}
	if child := g.pages[index].Content; child != nil {
		return child
	}
	return g.SharedContent
}

// SetPageText updates data-bound status/explanation without activating a page.
func (g *TabGroup) SetPageText(index int, text string) {
	if index >= 0 && index < len(g.pages) {
		g.pages[index].Text = text
		if index == g.Active {
			g.Caption = text
		}
	}
}

func (g *TabGroup) pageVisible() bool {
	r := g.Rects().Content
	return g.ActiveContent() != nil && r.W > 0 && r.H >= max(g.Layout.MinContentRows, 1)
}

func (g *TabGroup) layoutPage() {
	content := g.Rects().Content
	if child := g.ActiveContent(); child != nil && (child.Bounds() != content || !g.pageVisible()) {
		// Internal row changes can move a held child without resizing the group.
		g.cancelPageGesture()
	}
	for i, page := range g.pages {
		if page.Content == nil {
			continue
		}
		r := core.Rect{}
		if i == g.Active {
			r = content
		}
		page.Content.SetBounds(r.X, r.Y, r.W, r.H)
	}
	if g.SharedContent != nil {
		r := core.Rect{}
		if g.ActiveIndex() >= 0 && g.pages[g.Active].Content == nil {
			r = content
		}
		g.SharedContent.SetBounds(r.X, r.Y, r.W, r.H)
	}
	g.focusPage()
}

func (g *TabGroup) focusPage() {
	for i, page := range g.pages {
		if child, ok := page.Content.(core.Focusable); ok {
			child.Focus(g.focused && g.ContentFocused() && i == g.Active)
		}
	}
	if child, ok := g.SharedContent.(core.Focusable); ok {
		child.Focus(g.focused && g.ContentFocused() &&
			g.ActiveIndex() >= 0 && g.pages[g.Active].Content == nil)
	}
}

// FocusContent chooses the inner focus stop; the parent still owns Focus.
func (g *TabGroup) FocusContent(content bool) {
	g.contentFocused = (content || g.ContentFocusOnly || !g.stripVisible()) && g.pageVisible()
	g.focusPage()
}

// ContentFocused reports the visible inner focus stop independently of Focus.
func (g *TabGroup) ContentFocused() bool {
	return (g.contentFocused || g.ContentFocusOnly || !g.stripVisible()) && g.pageVisible()
}

func (g *TabGroup) stripVisible() bool {
	r := g.Rects().Tabs
	return r.W > 0 && r.H > 0
}

// FocusEntry enters at the first (strip) or last (content) visible stop.
func (g *TabGroup) FocusEntry(reverse bool) { g.FocusContent(reverse) }

// FocusedClipboardTarget keeps the actual child's clipboard semantics, including
// a DataGrid's cell-copy fallback in the host. Strip focus returns explicit nil.
func (g *TabGroup) FocusedClipboardTarget() core.ClipboardTarget {
	if !g.OverlayActive() && (!g.focused || !g.ContentFocused()) {
		return nil
	}
	if host, ok := g.ActiveContent().(core.ClipboardHost); ok {
		return host.FocusedClipboardTarget()
	}
	if child, ok := g.ActiveContent().(core.ClipboardTarget); ok {
		return child
	}
	return nil
}

func (g *TabGroup) drawPage(s tcell.Screen, r core.Rect) {
	child := g.ActiveContent()
	if child == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	clip := core.NewClipScreen(s)
	clip.SetClip(r)
	if layered, ok := child.(interface{ DrawContent(tcell.Screen) }); ok {
		layered.DrawContent(clip)
	} else {
		child.Draw(clip)
	}
}

// OverlayActive reports only the active page, even when resized to tiny bounds.
func (g *TabGroup) OverlayActive() bool {
	child, ok := g.ActiveContent().(core.Overlay)
	return ok && child.OverlayActive()
}

// DrawOverlay is the second rendering phase; inactive pages never draw.
func (g *TabGroup) DrawOverlay(s tcell.Screen) {
	if child, ok := g.ActiveContent().(core.Overlay); ok {
		child.DrawOverlay(s)
	}
}

func (g *TabGroup) handlePageKey(ev *tcell.EventKey) bool {
	g.layoutPage()
	g.checkOverlayOwner()
	child, _ := g.ActiveContent().(core.KeyHandler)
	if g.OverlayActive() {
		handled := child != nil && child.HandleKey(ev)
		g.checkOverlayOwner()
		return handled || g.OverlayActive()
	}
	if g.handleNavigation(ev, true) {
		return true
	}
	dir := core.TabDirection(ev)
	reverse := dir < 0
	if !g.ContentFocusOnly && g.stripVisible() && dir != 0 {
		if reverse && g.ContentFocused() {
			g.FocusContent(false)
			return true
		}
		if !reverse && !g.ContentFocused() && g.pageVisible() {
			g.FocusContent(true)
			return true
		}
		return false
	}
	if !g.ContentFocused() && ev.Modifiers() == 0 && (ev.Key() == tcell.KeyEnter || ev.Key() == tcell.KeyDown) {
		if g.pageVisible() {
			g.FocusContent(true)
			return true
		}
		return false
	}
	return g.ContentFocused() && child != nil && child.HandleKey(ev)
}

// CancelPageInput precedes replacing a child's rows. A held press is ended
// off-screen once, then discarded until its real release, never rearmed.
func (g *TabGroup) CancelPageInput(index int) {
	if owner, held := g.gesture.Owner(); held && owner == index {
		g.cancelPageGesture()
	}
}

// MouseCaptured reports input that must not transfer to a replacement owner.
func (g *TabGroup) MouseCaptured() bool {
	_, held := g.gesture.Owner()
	return held
}

func (g *TabGroup) cancelPageGesture() {
	if _, held := g.gesture.Owner(); !held {
		if child, ok := g.ActiveContent().(core.DragCanceller); ok {
			child.CancelMouseDrag()
		}
		return
	}
	if owner, cancelled := g.gesture.Cancel(); cancelled {
		// An overlay capture retires its actual recipient, not the page now at
		// its index, and keeps it for the release without displacing an older
		// pending retiredPage.
		if child := g.overlayChild; child != nil {
			if cancel, ok := child.(core.DragCanceller); ok {
				cancel.CancelMouseDrag()
			} else {
				child.HandleMouse(core.ReleaseNowhere(tcell.NewEventMouse(-1, -1, tcell.ButtonNone, 0)))
			}
			return
		}
		child := g.pageContent(owner)
		if cancel, ok := child.(core.DragCanceller); ok {
			g.retiredPage, _ = child.(core.MouseHandler)
			cancel.CancelMouseDrag()
		} else {
			g.sendPageMouse(owner, core.ReleaseNowhere(tcell.NewEventMouse(-1, -1, tcell.ButtonNone, 0)))
		}
	}
}

func (g *TabGroup) sendPageMouse(index int, ev *tcell.EventMouse) {
	if index < 0 || index >= len(g.pages) {
		return
	}
	if child, ok := g.pageContent(index).(core.MouseHandler); ok {
		child.HandleMouse(ev)
	}
}

func (g *TabGroup) handlePageMouse(ev *tcell.EventMouse, fresh, standalone bool) bool {
	if g.overlayChild != nil {
		return g.routeOverlayCapture(ev)
	}
	if ev.Buttons() == tcell.ButtonNone && g.retiredPage != nil {
		child := g.retiredPage
		var current core.MouseHandler
		if owner, held := g.gesture.Owner(); held && !g.gesture.Cancelled() {
			current, _ = g.pageContent(owner).(core.MouseHandler)
		}
		g.retiredPage = nil
		g.gesture.Release()
		// A hide/show reset can admit fresh input before the retired Form's
		// release. Deliver to both actual owners without cancelling the new one.
		if current == child {
			current.HandleMouse(ev)
		} else {
			child.HandleMouse(core.ReleaseNowhere(ev))
			if current != nil {
				current.HandleMouse(ev)
			}
		}
		return true
	}
	g.layoutPage()
	if g.gesture.Cancelled() {
		if ev.Buttons() == tcell.ButtonNone {
			g.gesture.Release()
		}
		return true
	}
	owner, held := g.gesture.Owner()
	if ev.Buttons() == tcell.ButtonNone && held {
		g.gesture.Release()
		g.sendPageMouse(owner, ev)
		return true
	}
	if held {
		g.sendPageMouse(owner, ev)
		return true
	}
	if g.OverlayActive() {
		if ev.Buttons() == tcell.Button1 && !fresh {
			return true
		}
		child, _ := g.ActiveContent().(core.MouseHandler)
		if child != nil && (ev.Buttons() == tcell.Button1 || ev.Buttons() == tcell.Button2) {
			if g.offerOverlay(ev, child) {
				return true
			}
			if !standalone || ev.Buttons() != tcell.Button1 {
				return false
			}
			// Standalone only: the closed overlay's fresh press routes once below.
		} else if (child != nil && child.HandleMouse(ev)) || g.OverlayActive() {
			return true
		}
	}
	x, y := ev.Position()
	// An un-owned release or plain motion outside Content still belongs to the
	// page: without this it never learns that an uncaptured press ended or
	// that the pointer left (its hover stays drawn). ReleaseNowhere, not the real
	// position, so nothing under the pointer lights up.
	if ev.Buttons() == tcell.ButtonNone && g.pageVisible() && !g.Rects().Content.Contains(x, y) {
		if child, ok := g.ActiveContent().(core.MouseHandler); ok {
			child.HandleMouse(core.ReleaseNowhere(ev))
		}
	}
	if ev.Buttons() == tcell.Button1 && !fresh {
		return g.rect.Contains(x, y)
	}
	if g.pageVisible() && g.Rects().Content.Contains(x, y) {
		if ev.Buttons() == tcell.Button1 || ev.Buttons() == tcell.Button2 {
			g.FocusContent(true)
		}
		switch ev.Buttons() {
		case tcell.Button1, tcell.Button2:
			g.gesture.ArmButton(ev, g.Active, ev.Buttons())
		}
		if child, ok := g.ActiveContent().(core.MouseHandler); ok {
			return child.HandleMouse(ev)
		}
	}
	// Arm before an action: its callback may replace pages or their data.
	g.gesture.Arm(ev, -1)
	if g.handleChromeMouse(ev, fresh) {
		return true
	}
	return ev.Buttons() != tcell.ButtonNone && g.rect.Contains(x, y)
}

// offerOverlay arms a provisional capture for child before its single offer
// and reports whether the event is spent. A reset or cancellation during the
// callback wins; only an unhandled, uncancelled offer that leaves no overlay
// open clears its own capture.
func (g *TabGroup) offerOverlay(ev *tcell.EventMouse, child core.MouseHandler) bool {
	resets := g.resets
	g.gesture.ArmButton(ev, g.Active, ev.Buttons())
	g.overlayChild = child
	handled := child.HandleMouse(ev)
	switch {
	case g.resets != resets || g.gesture.Cancelled():
		return true
	case handled || g.OverlayActive():
		g.checkOverlayOwner()
		return true
	}
	g.overlayChild = nil
	g.gesture.Release()
	return false
}

// overlayOwned reports whether the captured child still owns the open overlay.
func (g *TabGroup) overlayOwned() bool {
	return any(g.ActiveContent()) == any(g.overlayChild) && g.OverlayActive()
}

// checkOverlayOwner retires a live overlay capture that lost its overlay. A
// retired capture stays retired even if the same child reopens one.
func (g *TabGroup) checkOverlayOwner() {
	if g.overlayChild != nil && !g.gesture.Cancelled() && !g.overlayOwned() {
		g.cancelPageGesture()
	}
}

// routeOverlayCapture consumes every event of an overlay-origin press. While
// live, only the captured button's resends and wheel events reach the
// original recipient, regardless of freshness.
func (g *TabGroup) routeOverlayCapture(ev *tcell.EventMouse) bool {
	if ev.Buttons() == tcell.ButtonNone {
		g.releaseOverlayCapture(ev)
		return true
	}
	g.layoutPage()
	g.checkOverlayOwner()
	child := g.overlayChild
	if child == nil || g.gesture.Cancelled() {
		return true
	}
	routed := false
	g.gesture.Route(ev, func(ev *tcell.EventMouse, _ int) {
		routed = true
		child.HandleMouse(ev)
	})
	const wheels = tcell.WheelUp | tcell.WheelDown | tcell.WheelLeft | tcell.WheelRight
	if !routed && ev.Buttons()&wheels != 0 {
		child.HandleMouse(ev)
	}
	g.checkOverlayOwner()
	return true
}

// releaseOverlayCapture clears the capture before delivering its release once
// to the original recipient, a distinct current page and an older pending
// retiredPage. Only a still-live original sees the real coordinates.
func (g *TabGroup) releaseOverlayCapture(ev *tcell.EventMouse) {
	original := g.overlayChild
	live := !g.gesture.Cancelled() && g.overlayOwned()
	current, _ := g.ActiveContent().(core.MouseHandler)
	older := g.retiredPage
	g.overlayChild, g.retiredPage = nil, nil
	g.gesture.Release()
	nowhere := core.ReleaseNowhere(ev)
	if live {
		original.HandleMouse(ev)
	} else {
		original.HandleMouse(nowhere)
	}
	sent := []core.MouseHandler{original}
	for _, child := range []core.MouseHandler{current, older} {
		if child != nil && !slices.Contains(sent, child) {
			sent = append(sent, child)
			child.HandleMouse(nowhere)
		}
	}
}
