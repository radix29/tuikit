package controls

import (
	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/theme"
)

// ---------------------------------------------------------------------------
// MenuBar
// ---------------------------------------------------------------------------

// MenuBar is the horizontal application menu bar with drop-down menus: a strip
// of headers over a menuCascade, whose root box is the open menu's dropdown.
type MenuBar struct {
	rect      core.Rect
	menus     []Menu
	openMenu  int // -1 = closed
	hoverMenu int
	toolbar   *Toolbar
	gesture   core.Gesture[*Toolbar]

	// press distinguishes a fresh Button1 press, which toggles the header, from a
	// continued hold over it. Without it, all-motion tracking resends Button1 on
	// every motion while the button is down, so a click that twitches re-toggles
	// the header it just opened back closed.
	press core.PressLatch
	// Remember source presses without taking an outside UI owner's input.
	sourcePress core.Gesture[struct{}]

	// menu is the open dropdown (its root box) and any submenu levels under it,
	// replaced whenever the dropdown opens or switches menus. A dropdown hangs off
	// its own header and can't be shifted up as a ContextMenu can, so one taller
	// than the rows below the bar scrolls (Edit's 21 items need 23 rows; on a
	// 20-row terminal the last three would otherwise paint past the bottom edge,
	// invisible and unreachable). Capping the height alone would hide them behind
	// a tidy border, which is worse.
	menu menuCascade

	// OnBeforeOpen, when set, is called as a closed bar opens a dropdown, by
	// key or click, before the dropdown reads its items — the host's chance to
	// SetMenus afresh when an item's list (not just its enabled state, which
	// Enabled already answers live) depends on state that has moved since.
	OnBeforeOpen func()

	// OnShortcutDisabled, when set, is told when DispatchShortcut swallows a
	// Global item's key because the item (or a cascade above it) is disabled:
	// path is the labels from the menu header down to the item, note the
	// disabled note of the first disabled one on that path (MenuItem.Note),
	// possibly empty. It is the host's chance to say why nothing happened, as
	// the greyed row says in the open menu.
	OnShortcutDisabled func(path []string, note string)

	// shortcuts indexes the Global items' parsed Shortcuts (SetMenus), so a
	// key that is none of them costs a scan, not a parse or an Enabled call.
	shortcuts []menuShortcut
}

// dropdownMinW is a dropdown's narrowest box.
const dropdownMinW = 28

// NewMenuBar creates a MenuBar.
func NewMenuBar() *MenuBar {
	return new(MenuBar{openMenu: -1, hoverMenu: -1})
}

// SetBounds positions the menu bar.
func (mb *MenuBar) SetBounds(x, y, w int) {
	r := core.Rect{X: x, Y: y, W: w, H: 1}
	if mb.rect != r {
		mb.cancelMouse()
	}
	mb.rect = r
	mb.layoutToolbar()
}

// SetToolbar hosts a borrowed Toolbar in the same row. The bar owns its
// geometry, drawing and input; callers configure the actual Toolbar's buttons.
// Replacing it retires the old child's held input without closing resources.
func (mb *MenuBar) SetToolbar(toolbar *Toolbar) {
	if mb.toolbar != toolbar {
		mb.cancelMouse()
		if mb.toolbar != nil {
			mb.toolbar.SetBounds(0, 0, 0)
		}
		mb.toolbar = toolbar
		mb.layoutToolbar()
	}
}

func (mb *MenuBar) layoutToolbar() {
	if mb.toolbar != nil {
		x := min(mb.LabelsEnd()+1, mb.rect.Right())
		mb.toolbar.SetBounds(x, mb.rect.Y, max(0, mb.rect.Right()-x))
	}
}

func (mb *MenuBar) cancelMouse() {
	mb.gesture.Cancel()
	mb.sourcePress.Cancel()
	mb.hoverMenu = -1
	if mb.toolbar != nil {
		mb.toolbar.HandleMouseWithFresh(tcell.NewEventMouse(-1, -1, tcell.ButtonNone, tcell.ModNone), false)
	}
}

// LabelsEnd returns the column just past the last menu label — the left limit
// for anything sharing the bar's row, such as a right-aligned Toolbar.
func (mb *MenuBar) LabelsEnd() int { return mb.menuHeaderOffset(len(mb.menus)) }

// SetMenus replaces all menus. An open dropdown whose menu is gone closes; one
// that remains keeps its highlight when that row still exists and is
// selectable, else moves it to the first selectable row. Without this, fewer
// menus left openMenu past the end and the next key or mouse event indexed
// menus[openMenu].
func (mb *MenuBar) SetMenus(menus []Menu) {
	mb.cancelMouse()
	mb.menus = menus
	mb.indexShortcuts()
	mb.layoutToolbar()
	if mb.hoverMenu >= len(menus) {
		mb.hoverMenu = -1
	}
	if mb.openMenu < 0 {
		return
	}
	if mb.openMenu >= len(menus) {
		mb.Close()
		return
	}
	items := menus[mb.openMenu].Items
	root := mb.menu.root()
	root.items = items
	if root.hover < 0 || root.hover >= len(items) || menuItemSkippable(items[root.hover]) {
		root.hover = firstSelectableItem(items)
		mb.menu.reset()
	}
	mb.menu.sync(true)
}

// OverlayActive reports whether a dropdown is open (core.Overlay).
func (mb *MenuBar) OverlayActive() bool { return mb.openMenu >= 0 }

// Bounds returns the bar's row, as SetBounds last placed it. An open dropdown
// is outside it (DrawOverlay).
func (mb *MenuBar) Bounds() core.Rect { return mb.rect }

// Close closes any open dropdown and every submenu under it.
func (mb *MenuBar) Close() {
	mb.cancelMouse()
	mb.openMenu = -1
	clear(mb.menu.boxes)
	mb.menu.boxes = mb.menu.boxes[:0]
}

// openDropdown shows menu i's dropdown, highlighting its first selectable
// item, with the box seeded where it would draw (menuBox.rect).
func (mb *MenuBar) openDropdown(i int) {
	mb.cancelMouse()
	mb.openMenu = i
	mb.hoverMenu = i
	items := mb.menus[i].Items
	mb.menu.setRoot(items, firstSelectableItem(items))
	w := mb.menu.root().liveWidth(dropdownMinW)
	mb.menu.root().rect = core.Rect{X: mb.dropdownColumn(i, w), Y: mb.rect.Y + 1, W: w, H: len(items) + 2}
}

// Open opens the first menu without a mouse click — the F10 convention. Does
// nothing if there are no menus, or one is already open.
func (mb *MenuBar) Open() {
	if mb.openMenu < 0 && len(mb.menus) > 0 {
		mb.cancelMouse()
		if mb.OnBeforeOpen != nil {
			mb.OnBeforeOpen()
			if len(mb.menus) == 0 { // the hook may SetMenus
				return
			}
		}
		mb.openDropdown(0)
	}
}

// Draw renders just the menu bar row. Call DrawOverlay afterwards, once all
// other content has been drawn, to render any open dropdown on top: it extends
// below the bar into rows other panels draw into.
func (mb *MenuBar) Draw(s tcell.Screen) {
	barStyle := theme.StyleMenuBar()
	core.FillRect(s, mb.rect, ' ', barStyle)
	labelStyle := barStyle
	if mb.openMenu >= 0 {
		labelStyle = theme.StyleMenuBarOpen()
	}

	col := mb.rect.X + 1
	for i, m := range mb.menus {
		label := " " + m.Label + " "
		st := labelStyle
		if i == mb.openMenu || i == mb.hoverMenu {
			st = theme.StyleMenuSelected()
		}
		core.DrawTextClipped(s, col, mb.rect.Y, max(0, mb.rect.Right()-col), st, label)
		col += core.DisplayWidth(label)
	}
	if mb.toolbar != nil {
		mb.toolbar.Draw(s)
	}
}

// DrawOverlay renders the open dropdown or the hosted toolbar's hint. Call it
// after every other panel has drawn, so the overlay isn't painted over.
func (mb *MenuBar) DrawOverlay(s tcell.Screen) {
	if mb.openMenu < 0 || mb.openMenu >= len(mb.menus) {
		if mb.toolbar != nil {
			mb.toolbar.DrawOverlay(s)
		}
		return
	}
	s.HideCursor()
	root := mb.menu.root()
	w := root.measure(dropdownMinW)
	moved := root.place(s, mb.dropdownColumn(mb.openMenu, w), mb.rect.Y+1, w, true)
	if mb.menu.draw(s) || moved {
		mb.cancelMouse()
	}
}

// menuHeaderOffset returns the column where the dropdown for menu index idx
// should begin, measured by display width of the preceding menu headers.
func (mb *MenuBar) menuHeaderOffset(idx int) int {
	col := mb.rect.X + 1
	for i := range idx {
		col += core.DisplayWidth(" " + mb.menus[i].Label + " ")
	}
	return col
}

// dropdownRect returns the open dropdown's box as DrawOverlay last placed it.
func (mb *MenuBar) dropdownRect() core.Rect {
	if mb.openMenu < 0 {
		return core.Rect{}
	}
	return mb.menu.root().rect
}

// HandleKey opens the bar on F10 and processes an open dropdown.
// Shift+F10 remains available for the focused control's context menu.
func (mb *MenuBar) HandleKey(ev *tcell.EventKey) bool {
	if mb.openMenu < 0 {
		if ev.Key() == tcell.KeyF10 && ev.Modifiers()&tcell.ModShift == 0 {
			if mb.rect.W > 0 {
				mb.Open()
			}
			return true
		}
		return false
	}
	switch res, run := mb.menu.handleKey(ev); res {
	case menuKeyDismiss:
		mb.Close()
	case menuKeyRun:
		mb.Close()
		if run != nil {
			run()
		}
	case menuKeyKeep:
		if run != nil {
			run() // the host's SetMenus, if any, keeps the highlight
		}
	case menuKeyUnhandled:
		// Left and Right on the dropdown itself (Right only when the item has no
		// submenu to open) move between headers.
		switch ev.Key() {
		case tcell.KeyF10:
			mb.Close()
		case tcell.KeyLeft:
			mb.openDropdown((mb.openMenu - 1 + len(mb.menus)) % len(mb.menus))
		case tcell.KeyRight:
			mb.openDropdown((mb.openMenu + 1) % len(mb.menus))
		}
	}
	return true
}

// DispatchShortcut runs the Global item (MenuItem.Global) whose Shortcut ev
// matches (core.Chord.Matches), as a click on it would, and reports whether
// one did. Call it after HandleKey, once no dialog or overlay has taken the
// key, and before routing the key to the focused control. It does nothing
// while a dropdown is open: HandleKey owns the keyboard then.
//
// On a match OnBeforeOpen runs and the item is looked up again, so an item
// whose list depends on state that has moved since the last SetMenus (a
// cascade of the active document's styles) runs as freshly built. The key
// belongs to the item even while it, or a cascade above it, is disabled: it
// is consumed without running (OnShortcutDisabled is told), so it never
// reaches the focused control as something else depending on state. A Global
// item whose Shortcut does not parse never matches.
func (mb *MenuBar) DispatchShortcut(ev *tcell.EventKey) bool {
	if mb.openMenu >= 0 || mb.matchShortcut(ev) == nil {
		return false
	}
	if mb.OnBeforeOpen != nil {
		mb.OnBeforeOpen()
	}
	at := mb.matchShortcut(ev)
	if at == nil {
		return true // the rebuild dropped the item: still its key
	}
	m := mb.menus[at[0]]
	path, items, note := []string{m.Label}, m.Items, ""
	enabled := true
	var it MenuItem
	for _, i := range at[1:] {
		it, items = items[i], items[i].Sub
		path = append(path, it.Label)
		if enabled && !it.enabled() {
			enabled, note = false, it.disabledNote()
		}
	}
	switch {
	case enabled:
		if it.Action != nil {
			it.Action()
		}
	case mb.OnShortcutDisabled != nil:
		mb.OnShortcutDisabled(path, note)
	}
	return true
}

// menuShortcut is one Global item's parsed Shortcut and where it sits: the
// menu index, then the item index at each cascade level.
type menuShortcut struct {
	chord core.Chord
	at    []int
}

// matchShortcut returns where the first Global item ev matches sits, or nil.
func (mb *MenuBar) matchShortcut(ev *tcell.EventKey) []int {
	for _, sc := range mb.shortcuts {
		if sc.chord.Matches(ev) {
			return sc.at
		}
	}
	return nil
}

// indexShortcuts rebuilds mb.shortcuts from mb.menus, depth first.
func (mb *MenuBar) indexShortcuts() {
	mb.shortcuts = mb.shortcuts[:0]
	var walk func(items []MenuItem, at []int)
	walk = func(items []MenuItem, at []int) {
		for i, it := range items {
			here := append(at[:len(at):len(at)], i)
			switch {
			case it.Divider:
			case len(it.Sub) > 0:
				walk(it.Sub, here)
			case it.Global && it.Shortcut != "":
				if c, err := core.ParseChord(it.Shortcut); err == nil {
					mb.shortcuts = append(mb.shortcuts, menuShortcut{c, here})
				}
			}
		}
	}
	for i, m := range mb.menus {
		walk(m.Items, []int{i})
	}
}

// HandleMouse processes mouse events for the bar and any open dropdown. While a
// dropdown is open every event is swallowed, so nothing underneath can react or
// take focus; a hover outside never closes it, only a click does.
func (mb *MenuBar) HandleMouse(ev *tcell.EventMouse) bool {
	held := mb.press.Held()
	mb.press.Release(ev)
	return mb.handleMouse(ev, mb.press.Fresh(ev), held)
}

// HandleMouseWithFresh uses the router's existing verdict instead of
// reclassifying a held press as a new one.
func (mb *MenuBar) HandleMouseWithFresh(ev *tcell.EventMouse, fresh bool) bool {
	_, held := mb.gesture.Owner()
	mb.press.Release(ev)
	return mb.handleMouse(ev, fresh, held)
}

func (mb *MenuBar) handleMouse(ev *tcell.EventMouse, fresh, held bool) bool {
	mx, my := ev.Position()
	wasOpen := mb.openMenu >= 0
	released := ev.Buttons() == tcell.ButtonNone
	fresh = fresh && ev.Buttons() == tcell.Button1
	mb.hoverMenu = -1
	if released {
		mb.sourcePress.Release()
	} else if wasOpen && mb.sourcePress.Cancelled() {
		return true
	}
	mb.sourcePress.ArmButton(ev, struct{}{}, tcell.Button2)
	if fresh && !wasOpen && !mb.rect.Contains(mx, my) {
		mb.sourcePress.Arm(ev, struct{}{})
	}
	if released {
		mb.gesture.Release()
		if mb.toolbar != nil {
			childEv := ev
			if wasOpen {
				childEv = core.ReleaseNowhere(ev)
			}
			mb.toolbar.HandleMouseWithFresh(childEv, false)
		}
	} else if mb.gesture.Cancelled() {
		// The retired press still moves the hosted toolbar's hover once the
		// keyboard-opened menu that retired it has closed, as its own held
		// gesture does; never fresh, so nothing fires. An open menu covers it.
		if !wasOpen && mb.toolbar != nil && ev.Buttons() == tcell.Button1 {
			mb.toolbar.HandleMouseWithFresh(ev, false)
		}
		return true
	} else if owner, captured := mb.gesture.Owner(); captured && owner != nil {
		return mb.gesture.Route(ev, func(ev *tcell.EventMouse, toolbar *Toolbar) {
			toolbar.HandleMouseWithFresh(ev, false)
		})
	}
	if fresh && (wasOpen || mb.rect.Contains(mx, my)) {
		mb.gesture.Arm(ev, nil)
	}

	// Cleared off the bar's row as well, or a label stays lit after the pointer
	// leaves it downwards.
	if mb.rect.Contains(mx, my) {
		col := mb.rect.X + 1
		for i, m := range mb.menus {
			label := " " + m.Label + " "
			labelW := core.DisplayWidth(label)
			if mx >= col && mx < col+labelW {
				mb.hoverMenu = i
				if mb.toolbar != nil {
					mb.toolbar.HandleMouseWithFresh(core.ReleaseNowhere(ev), false)
				}
				if fresh {
					if mb.openMenu == i {
						mb.Close()
					} else {
						mb.Close()
						if mb.OnBeforeOpen != nil {
							mb.OnBeforeOpen()
							if i >= len(mb.menus) { // the hook may SetMenus
								return true
							}
						}
						mb.openDropdown(i)
					}
				}
				// Hover lights the label but is not claimed while every menu is
				// closed (core.MouseHandler).
				return !released || held || wasOpen
			}
			col += labelW
		}
		// On the bar row but off every label, over the toolbar say: a press
		// still dismisses an open menu. Only a right-click falls through
		// (outsideMenu).
		if !wasOpen {
			if mb.toolbar != nil {
				if !released {
					if fresh && mb.toolbar.Bounds().Contains(mx, my) {
						mb.gesture.Arm(ev, mb.toolbar)
					}
					return mb.toolbar.HandleMouseWithFresh(ev, fresh)
				}
				return held && mb.toolbar.Bounds().Contains(mx, my)
			}
			return false
		}
		dismiss, consumed := outsideMenu(ev, fresh)
		if dismiss {
			mb.Close()
		}
		return consumed || ev.Buttons() == tcell.ButtonNone
	}

	if wasOpen {
		level, item, inside := mb.menu.hit(mx, my)
		if !inside {
			// Motion outside is swallowed while the dropdown is open: the bar
			// owns the pointer until it closes.
			dismiss, consumed := outsideMenu(ev, fresh)
			if dismiss {
				mb.Close()
			}
			return consumed || ev.Buttons() == tcell.ButtonNone
		}
		dismiss, run := mb.menu.handleMouse(ev, level, item, fresh)
		if dismiss {
			mb.Close()
		}
		if run != nil {
			run()
		}
		return true
	}
	return false
}

// dropdownColumn returns where the dropdown for menu idx starts given its
// width w, shifted left to stay inside the bar; menuBox.place then clamps it
// to the screen.
func (mb *MenuBar) dropdownColumn(idx, w int) int {
	return min(mb.menuHeaderOffset(idx), mb.rect.X+mb.rect.W-w)
}
