package controls

import (
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/theme"
	"github.com/radix29/tuikit/tuikittest"
)

func TestTabGroupLayoutKeepsChromeAndContentInsideBounds(t *testing.T) {
	layout := TabGroupLayout{HeaderRows: 1, CaptionRows: 2, MinContentRows: 4}
	for _, width := range []int{0, 1, 25} {
		for height := range 11 {
			body := core.Rect{X: 3, Y: 2, W: width, H: height}
			r := layout.Split(body)
			for _, rect := range []core.Rect{r.Header, r.Tabs, r.Caption, r.Content} {
				if rect.W < 0 || rect.H < 0 || rect.X < body.X || rect.Y < body.Y ||
					rect.Right() > body.Right() || rect.Bottom() > body.Bottom() {
					t.Fatalf("%dx%d: rectangle outside body: %+v", width, height, rect)
				}
			}
			if r.Content.Bottom() != body.Bottom() {
				t.Fatalf("%dx%d: content lost bottom row", width, height)
			}
			if width == 0 || height == 0 {
				if r.Tabs.H != 0 {
					t.Fatal("empty bounds must not reserve a tab row")
				}
				continue
			}
			if r.Tabs.H != 1 || r.Tabs.Y != body.Y+min(1, height-1) {
				t.Fatalf("height %d: misplaced tabs: %+v", height, r.Tabs)
			}
			if r.Caption.H != min(2, max(height-6, 0)) {
				t.Fatalf("height %d: wrong caption height: %+v", height, r.Caption)
			}
		}
	}
}

// The footer is decided before the caption from one content floor, so a
// zero MinContentRows (meaning 1) can no longer let the caption take rows the
// footer was promised.
func TestTabGroupLayoutCaptionYieldsToFooter(t *testing.T) {
	for _, minContent := range []int{0, 1} {
		for height := 1; height <= 10; height++ {
			bounds := core.Rect{X: 2, Y: 1, W: 20, H: height}
			layout := TabGroupLayout{CaptionRows: 5, FooterRows: 2, MinContentRows: minContent}
			r := layout.Split(bounds)
			noCaption := layout
			noCaption.CaptionRows = 0
			if want := noCaption.Split(bounds).Footer.H; r.Footer.H != want {
				t.Fatalf("min %d height %d: footer %d depends on caption (%d without)",
					minContent, height, r.Footer.H, want)
			}
			bottom := bounds.Y
			for _, rect := range []core.Rect{r.Header, r.Tabs, r.Rule, r.Caption, r.Tools, r.Extra, r.Content, r.Footer} {
				if rect.H < 0 || rect.Y != bottom {
					t.Fatalf("min %d height %d: partition gap or overlap: %+v", minContent, height, r)
				}
				bottom = rect.Bottom()
			}
			if bottom != bounds.Bottom() || r.Body.H != r.Content.H+r.Footer.H {
				t.Fatalf("min %d height %d: partition does not tile bounds: %+v", minContent, height, r)
			}
			if r.Body.H >= 1 && r.Content.H < 1 {
				t.Fatalf("min %d height %d: content lost its last row: %+v", minContent, height, r)
			}
		}
	}
	r := (TabGroupLayout{CaptionRows: 5, FooterRows: 2}).Split(core.Rect{W: 20, H: 8})
	if r.Caption.H != 4 || r.Footer.H != 2 || r.Content.H != 1 {
		t.Fatalf("height 8: want caption 4, footer 2, content 1: %+v", r)
	}
}

func TestTabGroupLayoutCanLeaveTinyContentUntouched(t *testing.T) {
	layout := TabGroupLayout{MinHeight: 2, MinWidth: 4}
	for _, body := range []core.Rect{
		{X: 2, Y: 3, W: 10, H: 1},
		{X: 2, Y: 3, W: 3, H: 8},
	} {
		r := layout.Split(body)
		if r.Tabs.H != 0 || r.Content != body {
			t.Fatalf("tiny bounds consumed by chrome: %+v", r)
		}
	}
	layout.Hidden = true
	body := core.Rect{X: 2, Y: 3, W: 40, H: 10}
	if r := layout.Split(body); r.Content != body || r.Tabs.H != 0 {
		t.Fatal("hidden tabs must leave the content unchanged")
	}
}

func TestTabGroupCaptionReflowsToVisibleRows(t *testing.T) {
	g := &TabGroup{
		TabBar:  TabBar{Labels: []string{"General"}},
		Layout:  TabGroupLayout{HeaderRows: 1, CaptionRows: 2, MinContentRows: 4},
		Caption: "first\nsecond\nthird",
	}
	g.SetBounds(2, 1, 30, 7)
	s := tuikittest.NewScreen(36, 10)
	s.Fill('!', theme.StylePanel())
	g.Draw(s)
	if got := s.Row(3); !strings.Contains(got, "first second third") {
		t.Fatalf("one physical row must fold all available text: %q", got)
	}
	if !slices.Equal(g.CaptionLines(), []string{"first second third"}) {
		t.Fatalf("caption = %v", g.CaptionLines())
	}
	if s.Row(4) != strings.Repeat("!", 36) {
		t.Fatal("chrome painted into content")
	}
	g.SetBounds(2, 1, 30, 8)
	g.Draw(s)
	if !strings.Contains(s.Row(4), "second third") {
		t.Fatal("second caption row not restored after resize")
	}
	g.Caption = "Loading..."
	g.Draw(s)
	r := g.Rects().Caption
	for y := r.Y; y < r.Bottom(); y++ {
		for x := r.X; x < r.Right(); x++ {
			if _, style, _ := s.Get(x, y); style != theme.StyleMenuDim() {
				t.Fatalf("caption background missing at %d,%d", x, y)
			}
		}
	}
}

func TestTabGroupSummaryPreservesLogicalTabsAndKeyboardAccess(t *testing.T) {
	var selected []int
	g := &TabGroup{
		TabBar: TabBar{
			Labels: []string{"General", "Roles", "Permissions"}, Active: 2, Inset: 1,
			OnSelect: func(i int) { selected = append(selected, i) },
		},
		ActiveSummary: true,
		Navigation:    TabNavigation{Paging: true, WrapPaging: true},
	}
	g.SetBounds(0, 0, 22, 1)
	s := tuikittest.NewScreen(22, 1)
	g.Draw(s)
	if !strings.Contains(s.Row(0), "3/3 Permissions") {
		t.Fatalf("active tab hidden: %q", s.Row(0))
	}
	if len(g.Labels) != 3 || g.Active != 2 {
		t.Fatal("summary replaced the logical model")
	}
	g.HandleMouseWithFresh(tuikittest.Press(3, 0), true)
	if len(selected) != 0 {
		t.Fatal("summary press selected another logical tab")
	}
	if !g.HandleKey(tcell.NewEventKey(tcell.KeyPgDn, "", tcell.ModCtrl|tcell.ModShift)) ||
		!slices.Equal(selected, []int{0}) {
		t.Fatalf("hidden tabs unreachable by keyboard: %v", selected)
	}
	g.SetBounds(0, 0, 60, 1)
	if len(g.BarView().Segments()) != 3 {
		t.Fatal("widening did not restore full strip")
	}
}

func TestTabGroupNavigationPolicies(t *testing.T) {
	for _, tc := range []struct {
		name       string
		nav        TabNavigation
		focused    bool
		active     int
		key        tcell.Key
		mod        tcell.ModMask
		want       int
		handled    bool
		wantSelect bool
	}{
		{"paging wraps", TabNavigation{Paging: true, WrapPaging: true}, false, 2, tcell.KeyPgDn, tcell.ModCtrl, 0, true, true},
		{"paging clamps and releases", TabNavigation{Paging: true}, false, 2, tcell.KeyPgDn, tcell.ModCtrl, 2, false, false},
		{"owned paging boundary", TabNavigation{Paging: true, ConsumeBoundary: true}, false, 2, tcell.KeyPgDn, tcell.ModCtrl, 2, true, false},
		{"plain paging belongs to child", TabNavigation{Paging: true}, false, 1, tcell.KeyPgDn, 0, 1, false, false},
		{"focused arrow", TabNavigation{Arrows: true}, true, 1, tcell.KeyLeft, tcell.ModAlt, 0, true, true},
		{"unfocused arrow belongs to child", TabNavigation{Arrows: true}, false, 1, tcell.KeyLeft, 0, 1, false, false},
		{"arrow boundary releases", TabNavigation{Arrows: true}, true, 0, tcell.KeyLeft, 0, 0, false, false},
		{"owned arrow boundary", TabNavigation{Arrows: true, ConsumeBoundary: true}, true, 0, tcell.KeyLeft, 0, 0, true, false},
		{"home", TabNavigation{Arrows: true}, true, 2, tcell.KeyHome, 0, 0, true, true},
		{"end", TabNavigation{Arrows: true}, true, 0, tcell.KeyEnd, 0, 2, true, true},
		{"cycle wraps", TabNavigation{Cycling: true}, false, 2, tcell.KeyTab, 0, 0, true, true},
		{"modified Tab rejected", TabNavigation{Cycling: true}, false, 1, tcell.KeyTab, tcell.ModAlt, 1, false, false},
		{"Backtab accepts Shift", TabNavigation{Cycling: true}, false, 0, tcell.KeyBacktab, tcell.ModShift, 2, true, true},
		{"Ctrl Backtab belongs to host", TabNavigation{Cycling: true}, false, 1, tcell.KeyBacktab, tcell.ModCtrl, 1, false, false},
		{"missing active cycles to first", TabNavigation{Cycling: true}, false, -1, tcell.KeyBacktab, 0, 0, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var selected []int
			g := &TabGroup{
				TabBar: TabBar{Labels: []string{"A", "B", "C"}, Active: tc.active,
					OnSelect: func(i int) { selected = append(selected, i) }},
				Navigation: tc.nav,
			}
			g.Focus(tc.focused)
			if got := g.HandleKey(tcell.NewEventKey(tc.key, "", tc.mod)); got != tc.handled {
				t.Fatalf("handled = %v, want %v", got, tc.handled)
			}
			if g.Active != tc.want || len(selected) > 1 || (len(selected) > 0) != tc.wantSelect {
				t.Fatalf("active %d, selected %v; want %d, select %v", g.Active, selected, tc.want, tc.wantSelect)
			}
		})
	}
	g := &TabGroup{Navigation: TabNavigation{Paging: true, Cycling: true, Arrows: true}}
	g.Focus(true)
	if g.HandleKey(tcell.NewEventKey(tcell.KeyPgDn, "", tcell.ModCtrl)) ||
		g.HandleKey(tcell.NewEventKey(tcell.KeyTab, "", 0)) {
		t.Fatal("empty group must not consume navigation")
	}
}

// KeyTab+ModShift is how advanced key reporting sends Shift+Tab: cycling reverses
// on it as on Backtab, once ignored it. Ctrl+Shift+Tab stays the host's.
func TestTabGroupCyclingReversesOnShiftTab(t *testing.T) {
	for _, tc := range []struct {
		mod     tcell.ModMask
		want    int
		handled bool
	}{{tcell.ModShift, 2, true}, {tcell.ModCtrl | tcell.ModShift, 0, false}} {
		g := &TabGroup{TabBar: TabBar{Labels: []string{"A", "B", "C"}}, Navigation: TabNavigation{Cycling: true}}
		if got := g.HandleKey(tcell.NewEventKeyEx(tcell.KeyTab, "", tc.mod, true, 0, 1)); got != tc.handled || g.Active != tc.want {
			t.Errorf("mod %v: handled=%v active=%d, want %v, %d", tc.mod, got, g.Active, tc.handled, tc.want)
		}
	}
}

func TestTabGroupStandaloneAndIntegratedPressOwnership(t *testing.T) {
	var selected []int
	focused := 0
	g := &TabGroup{
		TabBar: TabBar{Labels: []string{"A", "B", "C"},
			OnSelect: func(i int) { selected = append(selected, i) }},
		OnFocus: func() { focused++ },
	}
	g.SetBounds(0, 0, 25, 1)
	segs := g.BarView().Segments()
	g.HandleMouse(tuikittest.Press(segs[1][0].X, 0))
	g.HandleMouse(tuikittest.Press(segs[2][0].X, 0))
	g.HandleMouse(tuikittest.Release(50, 50))
	g.HandleMouse(tuikittest.Press(segs[2][0].X, 0))
	g.HandleMouse(tuikittest.Release(50, 50))
	g.HandleMouse(tuikittest.Press(segs[2][0].X, 0))
	if !slices.Equal(selected, []int{1, 2}) || focused != 3 {
		t.Fatalf("held press reactivated, or active press lost focus: %v, focus %d", selected, focused)
	}
	g.HandleMouse(tuikittest.Release(50, 50))
	g.HandleMouse(tuikittest.Press(50, 50))
	g.HandleMouse(tuikittest.Press(segs[0][0].X, 0))
	if len(selected) != 2 {
		t.Fatal("outside-origin drag activated strip")
	}
	g.CancelMouseDrag()
	// An integrated router is the sole authority; this path must not consult
	// the standalone latch left held by another dispatch mode.
	g.HandleMouse(tuikittest.Press(50, 50))
	g.HandleMouseWithFresh(tuikittest.Press(segs[0][0].X, 0), true)
	g.HandleMouseWithFresh(tuikittest.Press(segs[1][0].X, 0), false)
	if !slices.Equal(selected, []int{1, 2, 0}) {
		t.Fatalf("integrated freshness ignored: %v", selected)
	}
}

func TestTabGroupKeepsRightCellAndResolvesLiveDefaultTheme(t *testing.T) {
	t.Cleanup(func() { theme.SetPalette(theme.Default) })
	g := &TabGroup{TabBar: TabBar{Labels: []string{"Plan", "Tree"}, Inset: 1, Right: "[ Expand ]"}}
	g.SetBounds(2, 1, 40, 1)
	for _, palette := range []theme.Palette{theme.Default, theme.Light} {
		theme.SetPalette(palette)
		s := tuikittest.NewScreen(45, 3)
		g.Draw(s)
		r := g.BarView().RightRect()
		if x, y, ok := s.Find("[ Expand ]"); !ok || x != r.X || y != r.Y {
			t.Fatal("right-cell draw and hit rectangle diverged")
		}
		if got := s.StyleAt(r.X, r.Y); got != theme.StyleMenuBar() {
			t.Fatal("retained group cached the previous palette")
		}
		g.HandleMouseWithFresh(tuikittest.Press(r.X, r.Y), true)
		if g.Active != 0 {
			t.Fatal("right-cell press selected a tab")
		}
	}
}

func TestTabGroupPartitionsToolsRulesExtrasAndFooterOnResize(t *testing.T) {
	for _, keepHeader := range []bool{false, true} {
		for _, hidden := range []bool{false, true} {
			for _, width := range []int{0, 1, 40} {
				for height := range 15 {
					bounds := core.Rect{X: 3, Y: 2, W: width, H: height}
					layout := TabGroupLayout{
						HeaderRows: 2, RuleRows: 1, CaptionRows: 2, MinContentRows: 2,
						ToolsRows: 1, ExtraRows: 1, FooterRows: 1,
						KeepHeader: keepHeader, Hidden: hidden,
					}
					r := layout.Split(bounds)
					bottom := bounds.Y
					for _, rect := range []core.Rect{r.Header, r.Tabs, r.Rule, r.Caption, r.Tools, r.Extra, r.Content, r.Footer} {
						if rect.H < 0 || rect.W < 0 || rect.Y < bottom ||
							rect.Right() > bounds.Right() || rect.Bottom() > bounds.Bottom() {
							t.Fatalf("%+v in %+v: invalid partition %+v", layout, bounds, r)
						}
						bottom = rect.Bottom()
					}
					if bottom != bounds.Bottom() || r.Body.H != r.Content.H+r.Footer.H {
						t.Fatalf("body/footer lost rows: %+v", r)
					}
					if r.Footer.H > 0 && r.Content.H < 1 {
						t.Fatal("footer displaced the final content row")
					}
					if keepHeader && !hidden && width > 0 && height <= 2 && r.Tabs.H != 0 {
						t.Fatal("tabs displaced the retained header")
					}
				}
			}
		}
	}
}

func TestTabGroupRendersAndDispatchesHeaderToolsAndSeparator(t *testing.T) {
	headerCalls, toolCalls := 0, 0
	g := NewTabGroup("", []string{"A", "B"}, nil)
	g.Layout.HeaderRows, g.Separator = 1, true
	g.Header = &HeaderBar{
		Title: true, Left: "Connection", Right: "12:34", ActionLabel: "[ Refresh ]",
		OnAction: func() { headerCalls++ },
	}
	g.Tools = &ToolRow{Cells: []ToolCell{{Label: "Pause", Action: func() { toolCalls++ }}}}
	g.ToolsPrefix, g.ToolsText = "Rate:", "Ready"
	g.SetBounds(2, 1, 65, 9)
	s := tuikittest.NewScreen(70, 12)
	g.Draw(s)
	r := g.Rects()
	if !strings.Contains(s.Row(r.Header.Y), "[ Refresh ]") ||
		!strings.Contains(s.Row(r.Tabs.Y), " A ") ||
		!strings.Contains(s.Row(r.Tabs.Y), " B ") ||
		!strings.Contains(s.Row(r.Tools.Y), "Rate:") ||
		!strings.Contains(s.Row(r.Tools.Y), "Ready") {
		t.Fatalf("composition did not draw its chrome: %v", []string{s.Row(r.Header.Y), s.Row(r.Tabs.Y), s.Row(r.Tools.Y)})
	}
	if !strings.Contains(s.Row(r.Rule.Y), "─") {
		t.Fatal("separator not painted in its reserved row")
	}
	action, tool := g.Header.ActionRect(), g.Tools.Cells[0].Rect
	for _, fresh := range []bool{true, false} {
		if !g.HandleMouseWithFresh(tuikittest.Press(action.X, action.Y), fresh) ||
			!g.HandleMouseWithFresh(tuikittest.Press(tool.X, tool.Y), fresh) {
			t.Fatal("drawn chrome did not own its hit targets")
		}
	}
	g.Header.ActionDisabled = true
	g.HandleMouseWithFresh(tuikittest.Press(action.X, action.Y), true)
	if headerCalls != 1 || toolCalls != 1 {
		t.Fatalf("held or disabled action fired: header=%d tool=%d", headerCalls, toolCalls)
	}
}

type headerDrawScreen struct {
	*tuikittest.Screen
	action                               core.Rect
	fills, actionWrites, fillsOverAction int
	fillRects                            []core.Rect
}

func (s *headerDrawScreen) FillArea(x, y, w, h int, ch rune, style tcell.Style) {
	s.fills++
	s.fillRects = append(s.fillRects, core.Rect{X: x, Y: y, W: w, H: h})
	if (core.Rect{X: x, Y: y, W: w, H: h}).Contains(s.action.X, s.action.Y) {
		s.fillsOverAction++
	}
	s.Screen.FillArea(x, y, w, h, ch, style)
}

func (s *headerDrawScreen) Put(x, y int, text string, style tcell.Style) (string, int) {
	if s.action.Contains(x, y) {
		s.actionWrites++
	}
	return s.Screen.Put(x, y, text, style)
}

func TestTabGroupLetsHeaderOwnItsRow(t *testing.T) {
	for _, tc := range []struct {
		name  string
		group *TabGroup
	}{
		{"chrome", NewTabGroup("", []string{"General"}, nil)},
		{"pages", NewTabGroupWithPages([]TabPage{{Label: "General", Content: NewDataGrid()}}, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			group := tc.group
			group.Header = &HeaderBar{Left: "Principal", Title: true, ActionLabel: "[ Go ]"}
			group.Focus(true)
			group.Layout = TabGroupLayout{HeaderRows: 1, SpacerRows: 1}
			group.SetBounds(2, 1, 24, 6)
			screen := &headerDrawScreen{Screen: tuikittest.NewScreen(30, 8), action: group.Header.ActionRect()}
			group.DrawContent(screen)
			if screen.fillsOverAction != 1 {
				t.Fatalf("container repainted the owned header row: %d fills", screen.fillsOverAction)
			}
			if screen.StyleAt(2, 1) != theme.StyleTitleActive() ||
				screen.StyleAt(2, 2) != theme.StyleChartSectionText() || screen.RuneAt(2, 2) != ' ' {
				t.Fatal("removing header overdraw changed its style or the spacer background")
			}
		})
	}
}

func TestTabGroupTitleAndSelectedTabShareFocus(t *testing.T) {
	saved := *theme.Active()
	t.Cleanup(func() { theme.SetPalette(saved) })
	for _, newGroup := range []func() *TabGroup{
		func() *TabGroup { return NewTabGroup("Explanation", []string{"First", "Second"}, nil) },
		func() *TabGroup {
			return NewTabGroupWithPages([]TabPage{{Label: "First"}, {Label: "Second"}}, nil)
		},
		func() *TabGroup {
			return NewGridTabs([]GridTab{{Label: "First"}, {Label: "Second"}}, GridTabsOptions{}).TabGroup
		},
	} {
		group := newGroup()
		group.ActiveSummary = true
		for _, palette := range []theme.Palette{theme.Default, theme.Light, theme.MC, theme.MCRetro} {
			theme.SetPalette(palette)
			for _, focused := range []bool{false, true, false} {
				group.Focus(focused)
				// Replacing a header must not replace the group's focus authority.
				group.Header = &HeaderBar{Left: "Account", Title: true, Active: !focused}
				for _, width := range []int{50, 12} {
					group.SetBounds(2, 1, width, 10)
					for selected := range 2 {
						if group.pages == nil {
							group.Active = selected
						} else {
							group.SetActiveIndex(selected)
						}
						screen := tuikittest.NewScreen(width+4, 12)
						group.DrawContent(screen)
						want := theme.StyleTitleInactive()
						if focused {
							want = theme.StyleTitleActive()
						}
						if screen.StyleAt(3, 1) != want {
							t.Fatalf("width=%d focused=%v: title does not follow group focus", width, focused)
						}
						bar := group.BarView()
						drawn := 0
						for i, segments := range bar.Segments() {
							if i == bar.Active {
								drawn++
								if screen.StyleAt(segments[0].X, bar.Bounds().Y) != want {
									t.Fatalf("width=%d focused=%v: selected tab and title differ", width, focused)
								}
							}
						}
						if drawn != 1 || group.Active != selected {
							t.Fatal("focus styling hid the selected tab or changed logical selection")
						}
					}
				}
			}
		}
	}
}

func TestTabGroupHostedChromeClearsOnlyUnownedRegions(t *testing.T) {
	for _, mode := range []string{"tools", "reserved-tools", "hidden"} {
		t.Run(mode, func(t *testing.T) {
			group := NewTabGroupWithPages([]TabPage{{Label: "General", Text: "Explanation"}}, nil)
			group.Header = &HeaderBar{Left: "Principal", Title: true}
			group.Layout = TabGroupLayout{
				HeaderRows: 1, SpacerRows: 1, CaptionRows: 2, MinContentRows: 1,
				RuleRows: 2, ToolsRows: 2, ExtraRows: 1, FooterRows: 1,
				Hidden: mode == "hidden",
			}
			if mode == "tools" {
				group.Tools = &ToolRow{Cells: []ToolCell{{Label: "Refresh"}}}
			}
			group.SetBounds(2, 1, 30, 15)
			screen := &headerDrawScreen{Screen: tuikittest.NewScreen(36, 18)}
			screen.Fill('!', theme.StylePanel())
			group.DrawContent(screen)
			r := group.Rects()
			owned := []core.Rect{r.Header, r.Tabs, r.Caption}
			unowned := []core.Rect{r.Extra, r.Body}
			if group.Tools != nil {
				owned = append(owned, r.Tools)
			} else {
				unowned = append(unowned, r.Tools)
			}
			for _, rect := range owned {
				if rect.W <= 0 || rect.H <= 0 {
					continue
				}
				fills := 0
				for _, fill := range screen.fillRects {
					if fill.Contains(rect.X, rect.Y) {
						fills++
					}
				}
				if fills != 1 {
					t.Fatalf("chrome at %+v received %d background fills", rect, fills)
				}
			}
			padding := r.Rule
			padding.Y++
			padding.H = max(padding.H-1, 0)
			unowned = append(unowned, padding)
			for _, rect := range unowned {
				for y := rect.Y; y < rect.Bottom(); y++ {
					for x := rect.X; x < rect.Right(); x++ {
						if screen.RuneAt(x, y) != ' ' || screen.StyleAt(x, y) != theme.StyleGridRow() {
							t.Fatalf("unowned region retained stale content at %d,%d", x, y)
						}
					}
				}
			}
			if screen.RuneAt(1, 1) != '!' || screen.RuneAt(2, 16) != '!' {
				t.Fatal("background clearing escaped the group")
			}
		})
	}
}

func TestTabGroupHeaderTracksConfigurationBetweenFrames(t *testing.T) {
	called := 0
	group := NewTabGroup("", []string{"General"}, nil)
	group.Header = &HeaderBar{Title: true, ActionLabel: "[ Go ]"}
	group.Layout.HeaderRows = 1
	group.SetBounds(2, 1, 30, 8)
	action := group.Header.ActionRect()
	group.Header = &HeaderBar{Title: true, ActionLabel: "[ Go ]", OnAction: func() { called++ }}
	group.Layout.HeaderRows = 0
	group.DrawContent(tuikittest.NewScreen(36, 12))
	if !group.Header.ActionRect().IsZero() {
		t.Fatal("drawing retained an action on a hidden replacement header")
	}
	group.Layout.HeaderRows = 2
	group.HandleMouseWithFresh(tuikittest.Press(action.X, action.Y), true)
	if group.Header.Bounds().H != 1 || group.Header.ActionRect() != action || called != 1 {
		t.Fatal("hit-testing did not lay out the replacement header from current configuration")
	}
}

func TestHeaderBarSharesTitleGeometryWithoutDoubleDrawing(t *testing.T) {
	for _, active := range []bool{false, true} {
		h := &HeaderBar{Left: "Principal", Title: true, Active: active, ActionLabel: "[ Go ]"}
		h.SetBounds(2, 1, 24, 1)
		screen := &headerDrawScreen{Screen: tuikittest.NewScreen(30, 4), action: h.ActionRect()}
		expected := tuikittest.NewScreen(30, 4)
		drawn := core.DrawTitleBar(expected, h.Bounds(), h.Left, active, h.ActionLabel)
		h.Draw(screen)
		if h.ActionRect() != drawn || screen.Snapshot() != expected.Snapshot() {
			t.Fatal("HeaderBar and the existing title helpers disagree on title/action geometry")
		}
		if screen.fills != 1 || screen.actionWrites != core.DisplayWidth(h.ActionLabel) {
			t.Fatalf("title/action painted twice: fills=%d action writes=%d", screen.fills, screen.actionWrites)
		}
	}
}

func TestHeaderBarFitsTextAndActionWithoutOverlap(t *testing.T) {
	h := &HeaderBar{Left: "a long connection name", Right: "Ready"}
	h.SetBounds(2, 1, 20, 1)
	s := tuikittest.NewScreen(30, 4)
	h.Draw(s)
	if got := s.Row(1); !strings.Contains(got, "a long conn") || !strings.Contains(got, " Ready ") {
		t.Fatalf("left text was not clipped clear of the right text: %q", got)
	}
	h.Title, h.ActionLabel = true, "[ Go ]"
	h.SetBounds(2, 1, 8, 0)
	if !h.ActionRect().IsZero() || h.HandleMouseWithFresh(tuikittest.Press(3, 1), true) {
		t.Fatal("zero-height header kept an action target")
	}
}

func TestTabGroupKeepsPaintedToolTargetsUntilNextFrame(t *testing.T) {
	called := 0
	tools := &ToolRow{Cells: []ToolCell{
		{Label: "Pause", KeepVisible: true, Action: func() { called++ }},
		{Label: "History"}, {Label: "Clear"},
	}}
	g := NewTabGroup("", []string{"Activity"}, nil)
	g.Tools, g.ReserveToolsText, g.ToolsText = tools, true, strings.Repeat("failure ", 15)
	g.SetBounds(2, 1, 45, 8)
	g.Draw(tuikittest.NewScreen(50, 12))
	painted := tools.Cells[0].Rect
	// Rebuilding host data between frames must not move the button being hit.
	g = NewTabGroup("", []string{"Activity"}, nil)
	g.Tools, g.ReserveToolsText = tools, true
	g.SetBounds(2, 1, 45, 8)
	if !g.HandleMouseWithFresh(tuikittest.Press(painted.X, painted.Y), true) ||
		called != 1 || tools.Cells[0].Rect != painted {
		t.Fatal("fresh status data relocated the already painted action")
	}
	g.Draw(tuikittest.NewScreen(50, 12))
	if tools.Cells[0].Rect == painted {
		t.Fatal("the next frame failed to update fitted placement")
	}
	g.SetBounds(2, 1, 45, 1)
	if !tools.Cells[0].Rect.IsZero() || !tools.More.Rect.IsZero() {
		t.Fatal("collapsed toolbar retained actionable cell rectangles")
	}
}

func TestTabGroupCaptionMinimumExcludesFooter(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		height, footer, caption, actual int
	}{
		{"content only", 6, 1, 0, 0},
		{"footer fits", 7, 1, 0, 1},
		{"partial caption", 8, 1, 1, 1},
		{"full caption", 9, 1, 2, 1},
		{"partial footer", 7, 2, 0, 1},
		{"two footer rows", 8, 2, 0, 2},
		{"two rows with caption", 9, 2, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := (TabGroupLayout{HeaderRows: 1, CaptionRows: 2, MinContentRows: 4, FooterRows: tc.footer}).
				Split(core.Rect{W: 40, H: tc.height})
			if r.Caption.H != tc.caption || r.Content.H != 4 || r.Footer.H != tc.actual {
				t.Fatalf("caption/footer consumed protected content: %+v", r)
			}
		})
	}
}

func TestTabGroupSummaryPreservesRightActionAndAvoidsBlankTab(t *testing.T) {
	g := NewTabGroup("", []string{"General", "Roles", "Permissions"}, nil)
	g.ActiveSummary, g.Active, g.Right = true, 2, "[ Go ]"
	g.SetBounds(0, 0, 24, 1)
	s := tuikittest.NewScreen(24, 1)
	g.Draw(s)
	if g.RightRect().IsZero() || !strings.Contains(s.Row(0), "[ Go ]") || !strings.Contains(s.Row(0), "3/3") {
		t.Fatalf("summary displaced right action: %q", s.Row(0))
	}
	g.Right = ""
	g.SetBounds(0, 0, 3, 1)
	if len(g.Segments()) != 0 {
		t.Fatal("summary rendered an empty highlighted tab")
	}
}

func TestTabGroupOverflowWithoutMenuIsConsumed(t *testing.T) {
	g := NewTabGroup("", []string{"Activity"}, nil)
	g.Tools = newTestToolRow("First action", "Second action", "Third action")
	g.SetBounds(0, 0, 14, 4)
	g.Draw(tuikittest.NewScreen(20, 6))
	r := g.Tools.More.Rect
	if r.IsZero() || !g.HandleMouseWithFresh(tuikittest.Press(r.X, r.Y), true) {
		t.Fatal("unconfigured menu press escaped the tools row")
	}
}

func TestHeaderBarStatusKeepsIdentificationAndSecondLineSeparate(t *testing.T) {
	for _, height := range []int{1, 2} {
		h := &HeaderBar{Left: strings.Repeat("L", 30), Right: "12:34", SecondLine: strings.Repeat("H", 30), Status: "Failure"}
		h.SetBounds(2, 1, 25, height)
		s := tuikittest.NewScreen(30, 5)
		h.Draw(s)
		row := s.Row(height)
		if !strings.Contains(row, " Failure ") || strings.Contains(row, "LFailure") || strings.Contains(row, "HFailure") {
			t.Fatalf("height %d: status overwrote adjoining text: %q", height, row)
		}
	}
}
