package controls

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/theme"
	"github.com/radix29/tuikit/tuikittest"
)

func TestMenuBarHostsRealToolbarLayoutAndDrawing(t *testing.T) {
	saved := *theme.Active()
	t.Cleanup(func() { theme.SetPalette(saved) })
	for _, palette := range []theme.Palette{theme.Default, theme.Light, theme.MC, theme.MCRetro} {
		theme.SetPalette(palette)
		bar := NewMenuBar()
		bar.SetMenus([]Menu{{Label: "File"}, {Label: "Edit"}})
		toolbar := NewToolbar()
		toolbar.SetButtons([]ToolbarButton{{Icon: "X"}})
		bar.SetToolbar(toolbar)
		for _, width := range []int{60, 14, 5, 0, 60} {
			bar.SetBounds(3, 2, width)
			s := tuikittest.NewScreen(70, 5)
			s.Fill('~', tcell.StyleDefault)
			bar.Draw(s)
			if toolbar.Bounds().Right() != bar.Bounds().Right() {
				t.Fatal("toolbar lost the menu row's right edge")
			}
			visible := toolbar.Bounds().W > 0
			if visible && toolbar.Bounds().X <= bar.LabelsEnd() {
				t.Fatal("toolbar overlaps menu labels")
			}
			if visible && (s.RuneAt(toolbar.Bounds().X+1, 2) != 'X' ||
				s.StyleAt(toolbar.Bounds().X+1, 2) != theme.StyleMenuBar()) {
				t.Fatal("MenuBar did not draw its real toolbar child")
			}
			for x := 0; x < 70; x++ {
				if (x < 3 || x >= 3+width) && s.RuneAt(x, 2) != '~' {
					t.Fatal("menu composition drew outside its bounds")
				}
			}
		}
		bar.SetBounds(3, 2, 14)
		bar.SetMenus([]Menu{{Label: "F"}})
		if toolbar.Bounds().W == 0 {
			t.Fatal("changing labels did not relayout the hosted toolbar")
		}
	}
}

func TestMenuBarToolbarSharesGestureAndOverlayOwnership(t *testing.T) {
	for _, integrated := range []bool{false, true} {
		t.Run(map[bool]string{false: "standalone", true: "integrated"}[integrated], func(t *testing.T) {
			bar := NewMenuBar()
			bar.SetMenus([]Menu{{Label: "File", Items: []MenuItem{{Label: "Action"}}}})
			calls := 0
			toolbar := NewToolbar()
			toolbar.SetButtons([]ToolbarButton{{Icon: "X", Action: func() { calls++ }}})
			bar.SetToolbar(toolbar)
			bar.SetBounds(0, 0, 60)
			var router core.PressLatch
			mouse := func(x, y int, button tcell.ButtonMask) bool {
				ev := tcell.NewEventMouse(x, y, button, tcell.ModNone)
				if integrated {
					router.Release(ev)
					return bar.HandleMouseWithFresh(ev, router.Fresh(ev))
				}
				return bar.HandleMouse(ev)
			}
			x := toolbar.Bounds().X + 1
			mouse(10, 5, tcell.Button1)
			mouse(x, 0, tcell.Button1)
			if calls != 0 {
				t.Fatal("a press starting outside transferred into the toolbar")
			}
			mouse(x, 0, tcell.ButtonNone)
			mouse(x, 0, tcell.Button1)
			mouse(2, 0, tcell.Button1)
			mouse(2, 0, tcell.WheelDown)
			if calls != 1 || bar.OverlayActive() {
				t.Fatal("toolbar's held gesture fired again or opened a menu")
			}
			mouse(2, 5, tcell.ButtonNone)
			mouse(2, 0, tcell.Button1)
			mouse(2, 0, tcell.ButtonNone)
			if !bar.OverlayActive() {
				t.Fatal("fresh menu press after toolbar release was lost")
			}
			mouse(x, 0, tcell.Button1)
			if bar.OverlayActive() || calls != 1 {
				t.Fatal("dismissing the menu also activated the covered toolbar")
			}
			mouse(x, 0, tcell.ButtonNone)
			mouse(x, 0, tcell.Button1)
			if calls != 2 {
				t.Fatal("first fresh toolbar press after menu dismissal was lost")
			}
		})
	}
}

func TestMenuBarToolbarReplacementRetiresOriginalHeldChild(t *testing.T) {
	bar := NewMenuBar()
	bar.SetMenus([]Menu{{Label: "File"}})
	bar.SetBounds(0, 0, 60)
	old, replacement := NewToolbar(), NewToolbar()
	calls := 0
	replacement.SetButtons([]ToolbarButton{{Icon: "New", Action: func() { calls++ }}})
	old.SetButtons([]ToolbarButton{{Icon: "Old", Action: func() { bar.SetToolbar(replacement) }}})
	bar.SetToolbar(old)
	bar.HandleMouse(tcell.NewEventMouse(old.Bounds().X+1, 0, tcell.Button1, 0))
	if old.Bounds().W != 0 || old.hover != -1 {
		t.Fatal("replaced child retained geometry or hover")
	}
	x := replacement.Bounds().X + 1
	bar.HandleMouse(tcell.NewEventMouse(x, 0, tcell.Button1, 0))
	bar.HandleMouse(tcell.NewEventMouse(x, 0, tcell.WheelDown, 0))
	if calls != 0 {
		t.Fatal("held input transferred to the replacement toolbar")
	}
	bar.HandleMouse(tcell.NewEventMouse(x, 0, tcell.ButtonNone, 0))
	bar.HandleMouse(tcell.NewEventMouse(x, 0, tcell.Button1, 0))
	if calls != 1 {
		t.Fatal("replacement refused the first fresh press after release")
	}
	bar.SetToolbar(nil)
	if replacement.Bounds().W != 0 {
		t.Fatal("detaching a toolbar retained its geometry")
	}
}

func TestMenuBarOwnsF10AndSuppressesCoveredToolbarHint(t *testing.T) {
	bar := NewMenuBar()
	opens := 0
	bar.SetMenus([]Menu{{Label: "File", Items: []MenuItem{{Label: "Action"}}}})
	bar.OnBeforeOpen = func() { opens++ }
	toolbar := NewToolbar()
	toolbar.SetButtons([]ToolbarButton{{Icon: "X", Tooltip: "TOOLBAR HINT"}})
	bar.SetToolbar(toolbar)
	bar.SetBounds(0, 0, 60)
	bar.HandleMouse(tcell.NewEventMouse(toolbar.Bounds().X+1, 0, tcell.ButtonNone, 0))
	s := tuikittest.NewScreen(60, 12)
	bar.DrawOverlay(s)
	if _, _, found := s.Find("TOOLBAR HINT"); !found {
		t.Fatal("hosted toolbar hint was not drawn")
	}

	if bar.HandleKey(tcell.NewEventKey(tcell.KeyF10, "", tcell.ModShift)) || bar.OverlayActive() {
		t.Fatal("Shift+F10 was stolen from the focused control")
	}
	if !bar.HandleKey(tcell.NewEventKey(tcell.KeyF10, "", 0)) || !bar.OverlayActive() || opens != 1 {
		t.Fatal("MenuBar did not own F10 activation")
	}
	s.Fill(' ', tcell.StyleDefault)
	s.ShowCursor(20, 6)
	bar.Draw(s)
	bar.DrawOverlay(s)
	if _, _, found := s.Find("TOOLBAR HINT"); found {
		t.Fatal("toolbar hint leaked above the active menu")
	}
	if _, _, visible := s.Cursor(); visible {
		t.Fatal("an active menu left the underlying editor caret visible")
	}
	bar.SetBounds(0, 0, 35)
	if !bar.OverlayActive() {
		t.Fatal("resize closed the active menu")
	}
	bar.HandleKey(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if bar.OverlayActive() {
		t.Fatal("Escape did not close the menu")
	}
}

func TestMenuBarKeyOpenRetiresOutsideHeldWheel(t *testing.T) {
	for _, integrated := range []bool{false, true} {
		t.Run(map[bool]string{false: "standalone", true: "integrated"}[integrated], func(t *testing.T) {
			bar := NewMenuBar()
			calls := 0
			items := make([]MenuItem, 24)
			for i := range items {
				items[i].Label = "Filler"
			}
			items[0] = MenuItem{Label: "KEY OPEN FIRST", Action: func() { calls++ }}
			bar.SetMenus([]Menu{{Label: "File", Items: items}})
			bar.SetBounds(0, 0, 50)
			var router core.PressLatch
			mouse := func(x, y int, buttons tcell.ButtonMask) bool {
				ev := tcell.NewEventMouse(x, y, buttons, 0)
				if integrated {
					router.Release(ev)
					return bar.HandleMouseWithFresh(ev, router.Fresh(ev))
				}
				return bar.HandleMouse(ev)
			}
			if mouse(10, 9, tcell.Button1) {
				t.Fatal("setup: closed bar claimed an outside press")
			}
			bar.HandleKey(tcell.NewEventKey(tcell.KeyF10, "", 0))
			s := tuikittest.NewScreen(50, 10)
			bar.DrawOverlay(s)
			x, y, found := s.Find("KEY OPEN FIRST")
			if !found || !bar.OverlayActive() {
				t.Fatal("setup: F10 did not open the populated menu")
			}
			mouse(x+1, y, tcell.WheelDown)
			s.Clear()
			bar.DrawOverlay(s)
			if _, _, found := s.Find("KEY OPEN FIRST"); !found || calls != 0 {
				t.Fatal("outside press's old wheel scrolled the keyboard-opened menu")
			}
			mouse(x+1, y, tcell.ButtonNone)
			mouse(x+1, y, tcell.WheelDown)
			s.Clear()
			bar.DrawOverlay(s)
			if _, _, found := s.Find("KEY OPEN FIRST"); found {
				t.Fatal("first independent menu wheel after release did not scroll")
			}
			mouse(x+1, y, tcell.WheelUp)
			mouse(x+1, y, tcell.Button1)
			if calls != 1 || bar.OverlayActive() {
				t.Fatal("first fresh menu action after release did not work")
			}
		})
	}
}

func TestMenuBarKeyOpenRetiresOutsideRightInput(t *testing.T) {
	for _, integrated := range []bool{false, true} {
		t.Run(map[bool]string{false: "standalone", true: "integrated"}[integrated], func(t *testing.T) {
			for _, tc := range []struct {
				name    string
				buttons tcell.ButtonMask
			}{
				{"outside motion", tcell.Button2},
				{"wheel only", tcell.WheelDown},
			} {
				t.Run(tc.name, func(t *testing.T) {
					bar := NewMenuBar()
					calls := 0
					items := make([]MenuItem, 24)
					for i := range items {
						items[i].Label = "Filler"
					}
					items[0] = MenuItem{Label: "RIGHT KEY FIRST", Action: func() { calls++ }}
					bar.SetMenus([]Menu{{Label: "File", Items: items}})
					bar.SetBounds(0, 0, 50)
					var router core.PressLatch
					mouse := func(x, y int, buttons tcell.ButtonMask) bool {
						ev := tcell.NewEventMouse(x, y, buttons, 0)
						if integrated {
							router.Release(ev)
							return bar.HandleMouseWithFresh(ev, router.Fresh(ev))
						}
						return bar.HandleMouse(ev)
					}
					if mouse(40, 9, tcell.Button2) {
						t.Fatal("closed bar claimed an outside right press")
					}
					bar.HandleKey(tcell.NewEventKey(tcell.KeyF10, "", 0))
					s := tuikittest.NewScreen(50, 10)
					bar.DrawOverlay(s)
					x, y, found := s.Find("RIGHT KEY FIRST")
					if !found || !bar.OverlayActive() {
						t.Fatal("setup: F10 did not open a populated menu")
					}
					mx, my := x+1, y
					if tc.buttons == tcell.Button2 {
						mx, my = 49, 9
					}
					mouse(mx, my, tc.buttons)
					s.Clear()
					bar.DrawOverlay(s)
					if _, _, found := s.Find("RIGHT KEY FIRST"); !found || !bar.OverlayActive() || calls != 0 {
						t.Fatal("old right input changed the keyboard-opened menu")
					}
					mouse(mx, my, tcell.ButtonNone)
					mouse(x+1, y, tcell.WheelDown)
					s.Clear()
					bar.DrawOverlay(s)
					if _, _, found := s.Find("RIGHT KEY FIRST"); found {
						t.Fatal("first independent wheel after release did not scroll")
					}
					mouse(x+1, y, tcell.WheelUp)
					mouse(x+1, y, tcell.Button1)
					if calls != 1 || bar.OverlayActive() {
						t.Fatal("first fresh action after release did not work")
					}
				})
			}
		})
	}
}

func TestMenuBarOutsideObservationDoesNotClaimClosedInput(t *testing.T) {
	for _, tc := range []struct {
		name    string
		buttons tcell.ButtonMask
	}{
		{"left", tcell.Button1},
		{"right", tcell.Button2},
	} {
		for _, integrated := range []bool{false, true} {
			t.Run(tc.name+"/"+map[bool]string{false: "standalone", true: "integrated"}[integrated], func(t *testing.T) {
				bar := NewMenuBar()
				menus := []Menu{{Label: "File", Items: []MenuItem{{Label: "Original"}}}}
				bar.SetMenus(menus)
				bar.SetBounds(0, 0, 50)
				var router core.PressLatch
				mouse := func(buttons tcell.ButtonMask) bool {
					ev := tcell.NewEventMouse(40, 9, buttons, 0)
					if integrated {
						router.Release(ev)
						return bar.HandleMouseWithFresh(ev, router.Fresh(ev))
					}
					return bar.HandleMouse(ev)
				}
				if mouse(tc.buttons) {
					t.Fatal("outside observation claimed the initial press")
				}
				bar.SetMenus(menus)
				for _, buttons := range []tcell.ButtonMask{tc.buttons, tcell.WheelDown} {
					if mouse(buttons) {
						t.Fatal("a closed source refresh stole input from the outside owner")
					}
				}
				bar.Open()
				bar.Close()
				for _, buttons := range []tcell.ButtonMask{tc.buttons, tcell.WheelDown} {
					if mouse(buttons) {
						t.Fatal("a closed keyboard menu stole input from the outside owner")
					}
				}
			})
		}
	}
}

func TestMenuBarHeaderKeyRetiresHeldDropdownInput(t *testing.T) {
	for _, integrated := range []bool{false, true} {
		t.Run(map[bool]string{false: "standalone", true: "integrated"}[integrated], func(t *testing.T) {
			bar := NewMenuBar()
			calls := 0
			items := make([]MenuItem, 20)
			for i := range items {
				items[i].Label = "Row"
			}
			bar.SetMenus([]Menu{
				{Label: "First", Items: []MenuItem{{
					Label: "Toggle", KeepOpen: true, Action: func() { calls++ },
				}}},
				{Label: "Second", Items: items},
			})
			bar.SetBounds(0, 0, 60)
			var router core.PressLatch
			mouse := func(x, y int, buttons tcell.ButtonMask) {
				ev := tcell.NewEventMouse(x, y, buttons, 0)
				if integrated {
					router.Release(ev)
					bar.HandleMouseWithFresh(ev, router.Fresh(ev))
				} else {
					bar.HandleMouse(ev)
				}
			}
			bar.Open()
			bar.DrawOverlay(tuikittest.NewScreen(60, 8))
			first := bar.dropdownRect()
			mouse(first.X+2, first.Y+1, tcell.Button1)
			if calls != 1 || !bar.OverlayActive() {
				t.Fatal("setup: the original dropdown did not retain its pressed toggle")
			}
			bar.HandleKey(tcell.NewEventKey(tcell.KeyRight, "", 0))
			bar.DrawOverlay(tuikittest.NewScreen(60, 8))
			second := bar.dropdownRect()
			mouse(second.X+2, second.Y+2, tcell.WheelDown)
			if bar.menu.root().top != 0 {
				t.Fatal("a held wheel transferred into the keyboard-selected dropdown")
			}
			mouse(-1, -1, tcell.ButtonNone)
			mouse(second.X+2, second.Y+2, tcell.WheelDown)
			if bar.menu.root().top != 1 || calls != 1 {
				t.Fatal("the first independent wheel after release was lost")
			}
		})
	}
}

// A held toolbar press that a keyboard-opened menu retired still lights the
// toolbar's hover as the pointer moves once the menu is closed again; it fires
// nothing, and while the menu is open the covered toolbar stays dark.
func TestMenuBarRetiredToolbarPressStillHovers(t *testing.T) {
	for _, integrated := range []bool{false, true} {
		t.Run(map[bool]string{false: "standalone", true: "integrated"}[integrated], func(t *testing.T) {
			bar := NewMenuBar()
			bar.SetMenus([]Menu{{Label: "File", Items: []MenuItem{{Label: "Action"}}}})
			calls := 0
			toolbar := NewToolbar()
			toolbar.SetButtons([]ToolbarButton{
				{Icon: "A", Action: func() { calls++ }},
				{Icon: "B", Action: func() { calls++ }},
			})
			bar.SetToolbar(toolbar)
			bar.SetBounds(0, 0, 60)
			var router core.PressLatch
			mouse := func(x, y int, button tcell.ButtonMask) bool {
				ev := tcell.NewEventMouse(x, y, button, tcell.ModNone)
				if integrated {
					router.Release(ev)
					return bar.HandleMouseWithFresh(ev, router.Fresh(ev))
				}
				return bar.HandleMouse(ev)
			}
			a := toolbar.Bounds().X
			b := a
			for toolbar.buttonAt(b) != 1 {
				b++
			}
			mouse(a, 0, tcell.Button1)
			if calls != 1 {
				t.Fatal("setup: the toolbar press did not act")
			}
			bar.HandleKey(tcell.NewEventKey(tcell.KeyF10, "", 0))
			if !mouse(b, 0, tcell.Button1) || toolbar.hover != -1 {
				t.Fatal("the toolbar hovered under the keyboard-opened menu")
			}
			bar.HandleKey(tcell.NewEventKey(tcell.KeyEscape, "", 0))
			if bar.OverlayActive() {
				t.Fatal("setup: Escape did not close the menu")
			}
			if !mouse(b, 0, tcell.Button1) || toolbar.hover != 1 {
				t.Fatalf("held motion after the menu closed left toolbar hover at %d", toolbar.hover)
			}
			if !mouse(2, 0, tcell.Button1) || toolbar.hover != -1 || bar.hoverMenu != -1 {
				t.Fatal("the retired press lit a menu label or kept toolbar hover off the toolbar")
			}
			mouse(b, 0, tcell.WheelDown)
			if calls != 1 || bar.OverlayActive() {
				t.Fatal("the retired press fired a button or opened a menu")
			}
			mouse(b, 0, tcell.ButtonNone)
			mouse(b, 0, tcell.Button1)
			if calls != 2 {
				t.Fatal("first fresh toolbar press after release was lost")
			}
		})
	}
}
