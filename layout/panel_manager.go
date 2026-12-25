package layout

import (
	"github.com/gdamore/tcell/v3"
	"github.com/radix29/gokit/slicex"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/theme"
)

// ---------------------------------------------------------------------------
// PanelManager
// ---------------------------------------------------------------------------

// tabCloseGlyph is the per-tab close button drawn after each tab's label.
const tabCloseGlyph = "[x]"

// PanelClosable reports whether p's tab should get a close button — true unless
// p implements Closable and returns false.
func PanelClosable(p Panel) bool {
	c, ok := p.(Closable)
	return !ok || c.Closable()
}

// tabTitleMin is the width tab titles are shortened down to, at most, before
// the strip starts scrolling tabs out of sight (see tabStrip).
const tabTitleMin = 20

// tabLabelText returns a panel's tab-bar title: truncated to limit columns
// (none when limit <= 0), with a trailing "*" when the panel implements Dirty
// and reports unsaved changes.
func tabLabelText(p Panel, limit int) string {
	title := p.Title()
	if limit > 0 {
		title = core.Truncate(title, limit)
	}
	if dp, ok := p.(Dirty); ok && dp.Dirty() {
		title += "*"
	}
	return title
}

// PanelManager manages a stack of overlapping Panels displayed one at a time.
// A tab bar at the top lets the user switch between panels; a drop-down combo
// arrow shows when there are more tabs than fit, and the strip scrolls to keep
// the active tab visible.
type PanelManager struct {
	rect      core.Rect
	panels    []Panel
	active    int
	comboOpen bool
	framed    bool
	focused   bool

	// tabFirst is the first panel the tab strip shows; tabStrip moves it to keep
	// the active tab on screen.
	tabFirst int

	// tabLimit is the width tabStrip last cut tab titles to, 0 for none.
	tabLimit int

	// comboScroll is the drop-down's first visible row; the list is capped to the
	// rows that fit below the tab bar.
	comboScroll int

	// press separates a fresh Button1 press on the tabs, combo arrow or scrollbar
	// from a resent hold (all-motion tracking), which would otherwise toggle the
	// combo or fire OnCloseTab twice. It is the chrome's latch only: a Button1
	// event with a gesture held and press unheld belongs to the active panel's drag.
	press core.PressLatch

	// comboSbDragging latches a drag of the drop-down's scrollbar. Not
	// press: sharing it would let the press that opened the combo satisfy
	// HandleScrollbarDrag's "already dragging" test.
	comboSbDragging bool

	// comboHover is the panel whose drop-down row the mouse last moved over,
	// nil for none; Draw shows its ListPreview beside the list.
	comboHover Panel

	// gesture captures the panel active at the press, including chrome presses.
	// Switching cancels it without replacing the original owner. Resends are
	// swallowed and its physical release reaches that owner off-screen.
	// Without this, an "[ Expand ]" press-and-drag in gossms delivered the
	// motion to the plan panel it had just opened, as a press that panel never
	// saw begin, and the opener kept its press latch until its next click.
	gesture core.Gesture[Panel]

	// OnCloseTab, if set, replaces RemovePanel on a tab's [x] click so the
	// application decides whether to close (e.g. prompt to save a Dirty panel).
	OnCloseTab func(i int)

	// EmptyText is what the tab bar shows with no panel open; a host can name
	// the key that opens one.
	EmptyText string
}

// NewPanelManager creates an empty PanelManager.
func NewPanelManager() *PanelManager {
	return new(PanelManager{active: -1, EmptyText: "(no panels open)"})
}

// switchTo changes the active panel index, notifying the old and new
// active panels via the Activatable interface if they implement it, then
// relaying out the newly active panel.
func (pm *PanelManager) switchTo(i int) {
	if i == pm.active {
		pm.relayout()
		return
	}
	if old := pm.ActivePanel(); old != nil {
		pm.gesture.Cancel()
		if a, ok := old.(Activatable); ok {
			a.SetActive(false)
		}
	}
	pm.active = i
	pm.syncActiveFocus()
	pm.relayout()
}

func (pm *PanelManager) syncActiveFocus() {
	if panel, ok := pm.ActivePanel().(Activatable); ok {
		panel.SetActive(!pm.framed || pm.focused)
	}
}

// AddPanel appends a panel and returns its index.
func (pm *PanelManager) AddPanel(p Panel) int {
	pm.panels = append(pm.panels, p)
	if pm.active < 0 {
		pm.switchTo(0)
	}
	pm.scrollComboToActive()
	return len(pm.panels) - 1
}

// RemovePanel removes the panel at index i.
func (pm *PanelManager) RemovePanel(i int) {
	if i < 0 || i >= len(pm.panels) {
		return
	}
	wasActive := i == pm.active
	if wasActive {
		pm.gesture.Cancel()
	}
	if pm.comboHover == pm.panels[i] {
		pm.comboHover = nil
	}
	pm.panels = append(pm.panels[:i], pm.panels[i+1:]...)
	// Removing a panel left of the active one shifts later indices down; adjust
	// pm.active to keep pointing at the same panel.
	if i < pm.active {
		pm.active--
	}
	pm.active = core.Clamp(pm.active, 0, len(pm.panels)-1)
	// If the removed panel was active, fire the new occupant's Activatable hook.
	if wasActive {
		pm.syncActiveFocus()
	}
	// Removing the last panel while the drop-down is open (OnCloseTab, a host
	// command) would leave it open over nothing; see setComboOpen.
	if len(pm.panels) == 0 {
		pm.setComboOpen(false)
	}
	pm.scrollComboToActive()
	pm.relayout()
}

// SetActiveIndex switches the visible panel to index i. (Not SetActive: that
// is Activatable's, which a PanelManager nested as a panel would need.)
func (pm *PanelManager) SetActiveIndex(i int) {
	if i >= 0 && i < len(pm.panels) {
		pm.switchTo(i)
		pm.scrollComboToActive()
	}
}

// ActiveIndex returns the index of the currently visible panel.
func (pm *PanelManager) ActiveIndex() int { return pm.active }

// ActivePanel returns the visible Panel, or nil.
func (pm *PanelManager) ActivePanel() Panel {
	if pm.active >= 0 && pm.active < len(pm.panels) {
		return pm.panels[pm.active]
	}
	return nil
}

// Count returns the number of managed panels.
func (pm *PanelManager) Count() int { return len(pm.panels) }

// PanelAt returns the panel at index i, or nil if out of range — for a caller
// inspecting every panel rather than only the active one.
func (pm *PanelManager) PanelAt(i int) Panel {
	if i < 0 || i >= len(pm.panels) {
		return nil
	}
	return pm.panels[i]
}

// FindIndex returns the index of the first panel for which predicate returns
// true, or -1 if none match — typically a type assertion, such as finding the
// single DetailBrowser panel.
func (pm *PanelManager) FindIndex(predicate func(Panel) bool) int {
	for i, p := range pm.panels {
		if predicate(p) {
			return i
		}
	}
	return -1
}

// Next cycles to the next panel.
func (pm *PanelManager) Next() {
	if len(pm.panels) > 0 {
		pm.switchTo((pm.active + 1) % len(pm.panels))
		pm.scrollComboToActive()
	}
}

// Prev cycles to the previous panel.
func (pm *PanelManager) Prev() {
	if len(pm.panels) > 0 {
		pm.switchTo((pm.active - 1 + len(pm.panels)) % len(pm.panels))
		pm.scrollComboToActive()
	}
}

// SetBounds updates the layout geometry.
func (pm *PanelManager) SetBounds(x, y, w, h int) {
	_, _, oldListH := pm.comboGeom()
	pm.rect = core.Rect{X: x, Y: y, W: w, H: h}
	_, listW, listH := pm.comboGeom()
	if listW <= 0 || listH <= 0 || pm.framed && pm.arrowRect().W == 0 {
		pm.setComboOpen(false)
	}
	pm.relayout()
	if listH != oldListH {
		pm.scrollComboToActive()
	}
}

// SetFramed opts into a shared border whose top row also holds the tabs.
// The default is false; changing it immediately relays out the active panel.
func (pm *PanelManager) SetFramed(v bool) {
	if pm.framed != v {
		pm.framed = v
		pm.SetBounds(pm.rect.X, pm.rect.Y, pm.rect.W, pm.rect.H)
		pm.scrollComboToActive()
		pm.syncActiveFocus()
	}
}

// Focus sets the framed workspace's focus and dismisses its combo on blur,
// without changing tabs.
func (pm *PanelManager) Focus(v bool) {
	pm.focused = v
	if !v {
		pm.setComboOpen(false)
	}
	if pm.framed {
		pm.syncActiveFocus()
	}
}

func (pm *PanelManager) Focused() bool { return pm.focused }

// Bounds returns the rect SetBounds last gave the manager: tab bar and content.
func (pm *PanelManager) Bounds() core.Rect { return pm.rect }

func (pm *PanelManager) contentRect() core.Rect {
	r := pm.rect
	r.Y++
	r.H--
	if pm.framed {
		r.X++
		r.W, r.H = max(0, r.W-2), max(0, r.H-1)
	}
	return r
}

func (pm *PanelManager) contentY() int { return pm.contentRect().Y }
func (pm *PanelManager) contentH() int { return pm.contentRect().H }

func (pm *PanelManager) tabRect() core.Rect {
	r := core.Rect{X: pm.rect.X + 1, Y: pm.rect.Y, W: max(0, pm.rect.W-1), H: 1}
	if pm.framed {
		r.W = max(0, pm.rect.W-2)
		if pm.rect.W < 2 || pm.rect.H < 2 {
			r.W, r.H = 0, 0
		}
	}
	return r
}

func (pm *PanelManager) arrowRect() core.Rect {
	if pm.framed {
		tabs := pm.tabRect()
		if tabs.W < 4 || tabs.H == 0 {
			return core.Rect{}
		}
		return core.Rect{X: tabs.Right() - 4, Y: tabs.Y, W: 4, H: 1}
	}
	return core.Rect{X: pm.rect.Right() - 4, Y: pm.rect.Y, W: 4, H: 1}
}

func (pm *PanelManager) relayout() {
	if p := pm.ActivePanel(); p != nil {
		r := pm.contentRect()
		p.SetBounds(r.X, r.Y, r.W, r.H)
	}
}

// tabMaxX returns the first column the tab row must not draw into, short of the
// combo arrow at the right edge.
func (pm *PanelManager) tabMaxX() int {
	if pm.framed {
		if arrow := pm.arrowRect(); arrow.W > 0 {
			return arrow.X
		}
		return pm.tabRect().Right()
	}
	return pm.rect.Right() - 5
}

// comboGeom returns the drop-down's origin column, width, and usable rows. Draw
// and HandleMouse share it so a click lands on the entry drawn under it. Height
// is what fits below the tab bar, never the panel count: one row per panel runs
// off-screen past ~20 panels, leaving the rest unreachable. The list widens
// past comboMinW for a label that needs it (a long file name told apart only
// near its end), up to the content width.
func (pm *PanelManager) comboGeom() (x, w, h int) {
	r := pm.contentRect()
	h = max(0, min(len(pm.panels), r.H))
	w = comboMinW
	bar := 0
	if pm.comboScrollbarVisible(h) {
		bar = 1
	}
	// Labels are measured only while the list shows: closed, only whether
	// it has room matters, and comboMinW answers that.
	if pm.comboOpen {
		for _, p := range pm.panels {
			w = max(w, core.DisplayWidth(panelListTitle(p))+3+bar)
		}
	}
	w = min(w, r.W)
	x = max(r.X, r.Right()-w-2)
	return x, w, h
}

// comboMinW is the drop-down's width while every label fits it.
const comboMinW = 28

func (pm *PanelManager) comboScrollbarVisible(h int) bool {
	return len(pm.panels) > h && (!pm.framed || h > 1)
}

// comboScrollMax is the largest comboScroll that still fills the list.
func (pm *PanelManager) comboScrollMax(h int) int { return max(0, len(pm.panels)-h) }

// setComboOpen owns the drop-down's open/closed transition, so nothing a
// transition must do can be forgotten at one call site.
//
// It clears comboSbDragging: a close while the scrollbar is held (Escape or
// Enter mid-drag, a tab click) would leave the latch set, and the first Button1
// after the next open would jump the scroll. This is the "a latch must not
// survive into the widget's next showing" rule ModalDialog.Show enforces;
// PanelManager has no Show, so the transition carries it.
//
// press is deliberately not cleared: it belongs to the press that claimed
// the gesture (tab row and combo arrow set it too), and clearing it on close
// would release a held press to the panel underneath.
//
// It refuses to open without drawable list space: Draw skips the list then, so an open
// combo would be invisible yet still swallow every key (HandleKey) and claim
// every mouse event (OverlayActive), with nothing on screen to explain it.
func (pm *PanelManager) setComboOpen(v bool) {
	_, w, h := pm.comboGeom()
	pm.comboOpen = v && w > 0 && h > 0 && (!pm.framed || pm.arrowRect().W > 0)
	pm.comboSbDragging = false
	pm.comboHover = nil
	if v {
		pm.scrollComboToActive()
	}
}

// scrollComboToActive brings the active row into the drop-down's window by the
// least movement and clamps the offset. Called on open, after each Up/Down, and
// from every mutator that can move the active index or resize the list while
// open (SetActiveIndex, Next, Prev, AddPanel, RemovePanel): global keys a host
// consumes itself reach those without the combo seeing them. A no-op
// while closed.
func (pm *PanelManager) scrollComboToActive() {
	if !pm.comboOpen {
		return
	}
	_, _, h := pm.comboGeom()
	if h <= 0 {
		pm.comboScroll = 0
		return
	}
	if pm.active < pm.comboScroll {
		pm.comboScroll = pm.active
	} else if pm.active >= pm.comboScroll+h {
		pm.comboScroll = pm.active - h + 1
	}
	pm.comboScroll = core.Clamp(pm.comboScroll, 0, pm.comboScrollMax(h))
}

// moveComboSelection moves the highlighted row by delta, clamped (Next/Prev
// wrap because Ctrl+Tab is a cycle; a visible list stops at its ends), and
// brings it into view. The move takes effect immediately: the drop-down
// previews the panel rather than waiting for Enter.
func (pm *PanelManager) moveComboSelection(delta int) {
	if len(pm.panels) == 0 {
		return
	}
	i := core.Clamp(pm.active+delta, 0, len(pm.panels)-1)
	if i == pm.active {
		return
	}
	pm.switchTo(i)
	pm.scrollComboToActive()
	// The keyboard has the list now; a scroll may have moved another panel
	// under the mouse, so the next move says what it hovers.
	pm.comboHover = nil
}

// scrollCombo moves the visible window by delta rows without changing the
// active panel: the wheel scrolls the list, it doesn't pick from it.
func (pm *PanelManager) scrollCombo(delta int) {
	_, _, h := pm.comboGeom()
	pm.comboScroll = core.Clamp(pm.comboScroll+delta, 0, pm.comboScrollMax(h))
	// The row under the mouse now holds another panel; the next move says which.
	pm.comboHover = nil
}

// tabLayout lays the tabs out from panel first on, titles cut to limit (see
// tabLabelText): segment 0 the label, segment 1 the close glyph (zero-width if
// not closable). It stops at the first tab that does not fit, so segment i
// belongs to panel first+i.
func (pm *PanelManager) tabLayout(first, limit int) [][]core.TabSegment {
	widths := slicex.Map(pm.panels[first:], func(panel Panel) []int {
		closeW := 0
		if PanelClosable(panel) {
			closeW = core.DisplayWidth(tabCloseGlyph)
		}
		return []int{core.TabLabelWidth(tabLabelText(panel, limit)), closeW}
	})
	return core.TabStripSegments(pm.tabRect().X, widths, pm.tabMaxX())
}

// fitTabLimit picks how far tab titles are cut: not at all while every tab
// fits with its whole title; otherwise the widest limit at which every tab
// still fits, shortening only the longest titles; and once even tabTitleMin
// doesn't fit them all, tabTitleMin, leaving the rest to scrolling.
func (pm *PanelManager) fitTabLimit() int {
	n := len(pm.panels)
	if len(pm.tabLayout(0, 0)) == n {
		return 0
	}
	longest := 0
	for _, p := range pm.panels {
		longest = max(longest, core.DisplayWidth(p.Title()))
	}
	for limit := longest - 1; limit > tabTitleMin; limit-- {
		if len(pm.tabLayout(0, limit)) == n {
			return limit
		}
	}
	return tabTitleMin
}

// tabStrip returns the index of the first panel the strip shows and the layout
// from it (segment i is panel first+i). It first settles how far titles are
// cut (fitTabLimit, kept in tabLimit for Draw), then moves tabFirst so the active
// tab is drawn, and no further than that: the strip follows the selection
// rather than the other way round. Draw and HandleMouse share it, and since the
// scroll is settled here a changed width, title or panel count needs no hook.
func (pm *PanelManager) tabStrip() (int, [][]core.TabSegment) {
	n := len(pm.panels)
	if n == 0 {
		pm.tabFirst, pm.tabLimit = 0, 0
		return 0, nil
	}
	limit := pm.fitTabLimit()
	pm.tabLimit = limit
	first := core.Clamp(pm.tabFirst, 0, n-1)
	if pm.active >= 0 && pm.active < first {
		first = pm.active
	}
	segs := pm.tabLayout(first, limit)
	for pm.active >= first+len(segs) && first < pm.active {
		first++
		segs = pm.tabLayout(first, limit)
	}
	// Room to spare after the last tab (a widened bar, a removed panel): pull
	// the strip back left rather than leave hidden tabs beside a gap.
	for first > 0 {
		prev := pm.tabLayout(first-1, limit)
		if len(prev) != n-(first-1) {
			break
		}
		first--
		segs = prev
	}
	pm.tabFirst = first
	return first, segs
}

// Draw renders the tab bar and the active panel.
func (pm *PanelManager) Draw(s tcell.Screen) {
	pm.DrawContent(s)
	pm.DrawOverlay(s)
}

// DrawContent renders the frame, tabs and active panel content. A LayeredPanel's
// overlays are deferred to DrawOverlay; other panels retain their legacy Draw.
// Call DrawOverlay once after any further frame composition.
func (pm *PanelManager) DrawContent(s tcell.Screen) {
	barStyle := theme.StyleTabWell()
	if pm.framed {
		if pm.rect.W <= 0 || pm.rect.H <= 0 {
			pm.drawActivePanel(s)
			return
		}
		core.FillRect(s, pm.rect, ' ', theme.StylePanel())
		border := theme.StyleBorder()
		if pm.focused {
			border = theme.StyleActiveBorder()
		}
		switch {
		case pm.rect.H == 1:
			core.DrawHLine(s, pm.rect.X, pm.rect.Y, pm.rect.W, border)
			pm.drawActivePanel(s)
			return
		case pm.rect.W == 1:
			core.DrawVLine(s, pm.rect.X, pm.rect.Y, pm.rect.H, border)
			pm.drawActivePanel(s)
			return
		default:
			core.DrawBox(s, pm.rect, border)
			if theme.Active().TabWellFillsRow && pm.rect.W > 2 {
				core.FillRect(s, core.Rect{X: pm.rect.X + 1, Y: pm.rect.Y, W: pm.rect.W - 2, H: 1}, ' ', barStyle)
			}
		}
	} else {
		core.FillRect(s, core.Rect{X: pm.rect.X, Y: pm.rect.Y, W: pm.rect.W, H: 1}, ' ', barStyle)
	}

	if len(pm.panels) == 0 {
		tabs := pm.tabRect()
		if pm.framed {
			core.DrawTextClipped(s, tabs.X, tabs.Y, tabs.W, barStyle, pm.EmptyText)
		} else {
			core.DrawText(s, tabs.X, tabs.Y, barStyle, pm.EmptyText)
		}
	} else {
		first, segs := pm.tabStrip()
		for k, seg := range segs {
			i := first + k
			panel := pm.panels[i]
			tabStyle := barStyle
			if i == pm.active {
				tabStyle = theme.StyleTitleActive()
				if pm.framed && !pm.focused {
					tabStyle = theme.StyleTabLastActive()
				}
			}
			label := " " + tabLabelText(panel, pm.tabLimit) + " "
			core.DrawText(s, seg[0].X, pm.rect.Y, tabStyle, label)
			if seg[1].W > 0 {
				closeStyle := tabStyle
				if i != pm.active {
					closeStyle = theme.StyleTabWellGlyph()
				}
				core.DrawText(s, seg[1].X, pm.rect.Y, closeStyle, tabCloseGlyph)
			}
		}
		// Combo arrow
		arrowStyle := theme.StyleTabWellGlyph()
		if arrow := pm.arrowRect(); arrow.W > 0 {
			core.DrawText(s, arrow.X, arrow.Y, arrowStyle, " [v]")
		}
	}

	pm.drawActivePanel(s)
}

// DrawOverlay draws a LayeredPanel's overlays, then the tab drop-down above
// them. Legacy panels already drew their overlays in DrawContent.
func (pm *PanelManager) DrawOverlay(s tcell.Screen) {
	if panel, ok := pm.ActivePanel().(LayeredPanel); ok {
		panel.DrawOverlay(s)
	}
	if pm.framed && (pm.rect.W <= 1 || pm.rect.H <= 1) {
		return
	}
	// Drop-down list — drawn after the active panel, whose content occupies the
	// same rows.
	if pm.comboOpen && len(pm.panels) > 0 {
		listX, listW, listH := pm.comboGeom()
		// A resize can leave the scroll offset out of range.
		pm.comboScroll = core.Clamp(pm.comboScroll, 0, pm.comboScrollMax(listH))
		listStyle := theme.StyleMenuBar()
		// The scrollbar takes the list's last column, so labels get one less.
		barW := 0
		if pm.comboScrollbarVisible(listH) {
			barW = 1
		}
		labelX, labelW := listX+1, listW-3-barW
		if pm.framed {
			// Keep a wide prefix plus ellipsis without shrinking on widen.
			labelW = min(listW-barW, max(3, labelW))
			labelX = listX + min(1, listW-barW-labelW)
		}
		for row := range listH {
			i := row + pm.comboScroll
			y := pm.contentY() + row
			st := listStyle
			if i == pm.active {
				st = theme.StyleMenuSelected()
			}
			core.FillRect(s, core.Rect{X: listX, Y: y, W: listW, H: 1}, ' ', st)
			core.DrawTextClipped(s, labelX, y, labelW, st,
				core.Truncate(panelListTitle(pm.panels[i]), labelW))
		}
		if barW > 0 {
			core.DrawScrollbar(s, listX+listW-1, pm.contentY(), listH,
				len(pm.panels), listH, pm.comboScroll, listStyle, theme.StyleMenuSelected())
		}
		pm.drawComboPreview(s, listX, listW, listH, labelW)
	}
}

func (pm *PanelManager) drawActivePanel(s tcell.Screen) {
	if panel := pm.ActivePanel(); panel != nil {
		// A live popup still draws outside an empty content rect after resize.
		if r := pm.contentRect(); !pm.framed || r.W > 0 && r.H > 0 || panelOverlayActive(panel) {
			if layered, ok := panel.(LayeredPanel); ok {
				layered.DrawContent(s)
			} else {
				panel.Draw(s)
			}
		}
		// A separator the panel draws across its whole width meets the frame
		// as a tee rather than stopping short of a plain edge.
		if pm.framed && pm.rect.W >= 3 && pm.rect.H >= 3 {
			teeFrameEdge(s, pm.rect.X, pm.rect.Y, pm.rect.H, 1)
			teeFrameEdge(s, pm.rect.Right()-1, pm.rect.Y, pm.rect.H, -1)
		}
	}
}

// HandleKey routes keyboard events to the combo (if open) or active panel.
func (pm *PanelManager) HandleKey(ev *tcell.EventKey) bool {
	if pm.comboOpen {
		switch ev.Key() {
		case tcell.KeyEscape:
			pm.setComboOpen(false)
		case tcell.KeyUp:
			pm.moveComboSelection(-1)
		case tcell.KeyDown:
			pm.moveComboSelection(1)
		case tcell.KeyPgUp:
			_, _, h := pm.comboGeom()
			pm.moveComboSelection(-max(1, h))
		case tcell.KeyPgDn:
			_, _, h := pm.comboGeom()
			pm.moveComboSelection(max(1, h))
		case tcell.KeyHome:
			pm.moveComboSelection(-len(pm.panels))
		case tcell.KeyEnd:
			pm.moveComboSelection(len(pm.panels))
		case tcell.KeyEnter:
			pm.setComboOpen(false)
		}
		return true
	}
	if p := pm.ActivePanel(); p != nil {
		return p.HandleKey(ev)
	}
	return false
}

// FocusedClipboardTarget follows keyboard ownership: the tab dropdown has no
// text target; otherwise the active panel resolves its own focused child.
func (pm *PanelManager) FocusedClipboardTarget() core.ClipboardTarget {
	if pm.comboOpen {
		return nil
	}
	if host, ok := pm.ActivePanel().(core.ClipboardHost); ok {
		return host.FocusedClipboardTarget()
	}
	return nil
}

// OverlayActive reports whether the tab drop-down or the active panel's own
// overlay (OverlayPanel) is open. While it is, a host gives the PanelManager
// first refusal of every mouse event, wherever it lands (core.Overlay): the
// overlay decides what dismisses it.
func (pm *PanelManager) OverlayActive() bool {
	return pm.comboOpen || panelOverlayActive(pm.ActivePanel())
}

// panelOverlayActive reports whether p implements OverlayPanel and has its
// overlay open; false for a nil p.
func panelOverlayActive(p Panel) bool {
	o, ok := p.(OverlayPanel)
	return ok && o.OverlayActive()
}

// HandleMouse routes mouse events to the tab bar or active panel. The zones are
// tried in priority order, and an earlier zone's early return is what keeps a
// later one from seeing the event: the order below is the routing, so a new
// zone is placed by what it must win over and lose to.
func (pm *PanelManager) HandleMouse(ev *tcell.EventMouse) bool {
	_, wasHeld := pm.gesture.Owner()

	// Releases can land outside our bounds (e.g. a splitter drag inside the active
	// panel), so always forward them to end drags cleanly.
	if pm.press.Release(ev) {
		if pm.comboOpen {
			// A bare move tracks the row whose preview shows (ListPreviewer).
			pm.hoverCombo(ev.Position())
		}
		return pm.mouseRelease(ev)
	}
	if ev.Buttons() == tcell.Button1 && !wasHeld {
		pm.gesture.Arm(ev, pm.ActivePanel())
	}
	if ev.Buttons() == tcell.Button2 && !wasHeld {
		mx, my := ev.Position()
		if pm.contentRect().Contains(mx, my) || panelOverlayActive(pm.ActivePanel()) {
			pm.gesture.ArmButton(ev, pm.ActivePanel(), tcell.Button2)
		}
	}
	// A Button1 event with a press already down that the chrome's latch does
	// not hold: the press began in a panel (or was stranded with one), so this
	// is its drag, never a fresh press on the tab row, arrow or drop-down.
	foreign := wasHeld && (ev.Buttons() == tcell.Button2 && pm.gesture.Cancelled() ||
		ev.Buttons() == tcell.Button1 && !pm.press.Held() && !pm.comboSbDragging)

	if pm.mouseComboScrollbar(ev, !wasHeld) {
		return true
	}
	if foreign {
		return pm.mouseForeign(ev)
	}
	if pm.press.Held() && ev.Buttons() == tcell.Button1 {
		return true
	}

	mx, my := ev.Position()
	// Previewing a tab can restore a retained popup beneath the open combo.
	// The combo is painted above it, so it takes input first as well.
	if pm.comboOpen {
		if mx >= pm.rect.X && mx < pm.rect.Right() {
			if pm.mouseTabRow(ev, mx, my) || pm.mouseCombo(ev, mx, my) {
				return true
			}
		} else if ev.Buttons() == tcell.Button1 {
			pm.setComboOpen(false)
		}
	}

	// The active panel's overlay gets first refusal wherever the event lands:
	// a press outside it dismisses it and falls through (core.MouseHandler),
	// which a host routing by position would otherwise never deliver.
	if p := pm.ActivePanel(); p != nil && panelOverlayActive(p) {
		if p.HandleMouse(ev) {
			return true
		}
		mx, my := ev.Position()
		if !pm.framed || ev.Buttons() != tcell.Button1 || !pm.rect.Contains(mx, my) ||
			pm.contentRect().Contains(mx, my) || panelOverlayActive(p) {
			return false
		}
		// A dismissed popup must not strand a fresh press aimed at the frame.
	}

	if mx < pm.rect.X || mx >= pm.rect.X+pm.rect.W {
		// A press outside closes the drop-down and falls through, as one
		// outside its list does in mouseCombo.
		if pm.comboOpen && ev.Buttons() == tcell.Button1 {
			pm.setComboOpen(false)
		}
		return false
	}

	// The tab row goes ahead of the drop-down: a click on the arrow of an open
	// combo is a toggle, not a click outside the list that closes it first.
	if pm.mouseTabRow(ev, mx, my) || pm.mouseCombo(ev, mx, my) {
		return true
	}
	if pm.framed && pm.rect.Contains(mx, my) && !pm.contentRect().Contains(mx, my) &&
		ev.Buttons() == tcell.Button1 {
		pm.press.Fresh(ev)
		return true
	}
	return pm.mousePanel(ev, mx, my)
}

// mouseRelease ends every latch on a release and forwards it: to the stranded
// panel off-screen, so its press latch resets, and to the active panel
// wherever it lands.
func (pm *PanelManager) mouseRelease(ev *tcell.EventMouse) bool {
	pm.comboSbDragging = false
	owner, _ := pm.gesture.Owner()
	cancelled := pm.gesture.Cancelled()
	pm.gesture.Release()
	if cancelled && owner != nil {
		owner.HandleMouse(core.ReleaseNowhere(ev))
	}
	if p := pm.ActivePanel(); p != nil {
		return p.HandleMouse(ev)
	}
	return false
}

// mouseComboScrollbar handles the drop-down's scrollbar. It goes ahead of the
// bounds check (a latched drag owns the mouse until release) and of the list
// hit-test (the bar occupies the list's last column). Writes nothing and
// returns false when the combo is closed or no bar is needed. fresh is whether
// Button1 was up before ev: a press that began elsewhere (a panel's drag, the
// tab row) and wanders onto the bar does not grab it.
func (pm *PanelManager) mouseComboScrollbar(ev *tcell.EventMouse, fresh bool) bool {
	if !pm.comboOpen {
		return false
	}
	listX, listW, listH := pm.comboGeom()
	if !pm.comboScrollbarVisible(listH) {
		return false
	}
	handled := core.HandleScrollbarDrag(ev, listX+listW-1, pm.contentY(), listH,
		len(pm.panels), fresh, &pm.comboSbDragging, &pm.comboScroll)
	if handled {
		// Keep chrome ownership if resize closes the combo before release.
		pm.press.Fresh(ev)
	}
	return handled
}

// mouseForeign routes a drag whose press a panel took. The panel that took the
// press keeps its drag wherever it goes, so a selection drag can leave our rect
// or cross the tab row and still auto-scroll. A stranded panel owns it instead;
// the new one never saw it begin.
func (pm *PanelManager) mouseForeign(ev *tcell.EventMouse) bool {
	if pm.gesture.Cancelled() {
		return true
	}
	if p := pm.ActivePanel(); p != nil {
		return p.HandleMouse(ev)
	}
	return false
}

// mouseTabRow handles Button1 on the combo arrow and the tabs, reporting
// whether it consumed the event.
func (pm *PanelManager) mouseTabRow(ev *tcell.EventMouse, mx, my int) bool {
	if my != pm.rect.Y || ev.Buttons() != tcell.Button1 {
		return false
	}
	if pm.framed && !pm.tabRect().Contains(mx, my) {
		return false
	}
	// Combo toggle arrow. Draw shows it only when there are panels; with none,
	// the click falls through as one elsewhere on the empty bar does.
	if len(pm.panels) > 0 && pm.arrowRect().Contains(mx, my) {
		if !pm.press.Fresh(ev) {
			// Same physical press; don't re-toggle on resent motion.
			return true
		}
		pm.setComboOpen(!pm.comboOpen)
		return true
	}

	// Tab row click; segments come from tabStrip, as in Draw.
	if !pm.press.Fresh(ev) {
		// Same physical press; don't re-fire OnCloseTab (it may prompt to save).
		return true
	}
	first, segs := pm.tabStrip()
	for k, seg := range segs {
		i := first + k
		closeSeg := seg[1]
		if closeSeg.W > 0 && mx >= closeSeg.X && mx < closeSeg.X+closeSeg.W {
			if pm.OnCloseTab != nil {
				pm.OnCloseTab(i)
			}
			pm.setComboOpen(false)
			return true
		}
		labelSeg := seg[0]
		if mx >= labelSeg.X && mx < labelSeg.X+labelSeg.W {
			pm.switchTo(i)
			pm.setComboOpen(false)
			return true
		}
	}
	return false
}

// mouseCombo handles the open drop-down's wheel and list, reporting whether it
// consumed the event. Button1 outside the list closes it and is not consumed.
func (pm *PanelManager) mouseCombo(ev *tcell.EventMouse, mx, my int) bool {
	if !pm.comboOpen {
		return false
	}
	// An open drop-down is an overlay and gets first refusal of the wheel, as
	// HandleKey does for keys; otherwise the wheel scrolls the editor under it.
	switch ev.Buttons() {
	case tcell.WheelUp:
		pm.scrollCombo(-core.WheelRows)
		return true
	case tcell.WheelDown:
		pm.scrollCombo(core.WheelRows)
		return true
	case tcell.Button1:
	default:
		return false
	}

	listX, listW, listH := pm.comboGeom()
	row := my - pm.contentY()
	if mx >= listX && mx < listX+listW && row >= 0 && row < listH {
		if !pm.press.Fresh(ev) {
			return true
		}
		if i := row + pm.comboScroll; i >= 0 && i < len(pm.panels) {
			pm.switchTo(i)
		}
		pm.setComboOpen(false)
		return true
	}
	// Close on a click outside the list, then fall through so the click also does
	// what it was aimed at (as widgets.DropDown does).
	pm.setComboOpen(false)
	return false
}

// mousePanel is the last zone: the active panel's content area.
func (pm *PanelManager) mousePanel(ev *tcell.EventMouse, mx, my int) bool {
	// A press claimed above owns the gesture until release, so held-Button1
	// resends must not reach the panel underneath. The zones above return early
	// only while their latch still matches: selecting from the drop-down closes it,
	// leaving nothing to match, and the held press would hit the newly active panel.
	// Likewise a press the previous panel took before the switch (stranded).
	if (pm.press.Held() || pm.gesture.Cancelled()) && ev.Buttons() == tcell.Button1 {
		return true
	}

	if p := pm.ActivePanel(); p != nil {
		if pm.framed && pm.contentRect().Contains(mx, my) || !pm.framed && my >= pm.contentY() {
			return p.HandleMouse(ev)
		}
	}
	return false
}
