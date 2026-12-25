package theme

import (
	"math"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
)

// minTextContrast is WCAG AA's floor for body text.
const minTextContrast = 4.5

func TestRaisedStylePreservesTitleContrastAndDefaultColors(t *testing.T) {
	saved := *Active()
	t.Cleanup(func() { SetPalette(saved) })
	for _, p := range []Palette{Default, Light, Classic, MC, MCRetro, Norton} {
		SetPalette(p)
		for _, title := range []tcell.Style{StyleTitleActive(), StyleTitleInactive()} {
			raised := RaisedStyle(title)
			floor := min(4.5, contrastRatio(title.GetBackground(), title.GetForeground()))
			if contrastRatio(raised.GetBackground(), raised.GetForeground()) < floor ||
				raised.GetForeground() != title.GetForeground() || raised != raised.Bold(true) {
				t.Fatal("raised title action lost contrast, foreground or emphasis")
			}
		}
	}
	if got := RaisedStyle(tcell.StyleDefault); got != tcell.StyleDefault.Bold(true) {
		t.Fatal("terminal-default colors must keep their identity")
	}
}

// paletteFloor lowers the floor for a palette that reproduces a terminal's own
// colours. MC is mc in the Tango palette, where nothing dark is black: Tango's
// black on its green (mc's found-match pair) is 3.58:1 and on its cyan 3.59:1,
// so 4.5 is out of reach for any faithful mc skin there. The floor is still
// that pair, so a style reading worse than mc itself does — white on the cyan
// status bar, 3.52:1 — fails.
var paletteFloor = map[string]float64{
	"MC": contrastRatio(tangoColors.Black, tangoColors.Green),
}

// Retro intentionally matches MC's white-on-cyan menus (3.188:1). This fixed
// criterion applies only to these new menu pairs, never other text or palettes.
var paletteStyleFloor = map[[2]string]float64{
	{"MCRetro", "StyleMenuBarOpen"}:         3.18,
	{"MCRetro", "StylePopupMenu"}:           3.18,
	{"MCRetro", "StylePopupMenuShortcut"}:   3.18,
	{"MCRetro", "StyleContextMenu"}:         3.18,
	{"MCRetro", "StyleContextMenuShortcut"}: 3.18,
	// Classic reproduces SSMS 2012's white-on-#3399FF tree selection (2.94:1).
	{"Classic", "StyleTreeSelected"}:         2.9,
	{"Classic", "StyleTreeCurrentSelected"}:  2.9,
	{"Classic", "StyleSelected"}:             2.9,
	{"Classic", "StyleGridSelected"}:         2.9,
	{"Classic", "StyleDropDownListSelected"}: 2.9,
	{"Classic", "StyleDialogListSelected"}:   2.9,
	{"Classic", "StyleInputSelected"}:        2.9,
	// VS2010's own glyph grey on its command bar (3.38:1).
	{"Classic", "StyleMenuDim"}: 3.3,
	// Activity Monitor's black plot: the style's foreground only paints blanks,
	// while ChartAxis labels stay black on the white panel.
	{"Classic", "StyleChartPlot"}: 1,
	// Norton reproduces Norton Commander 5's VGA text colours: white on its
	// light grey dialogs (2.32:1), white on its cyan pull-downs (2.86:1), and
	// yellow headings and hotkeys on both (2.18:1, 2.69:1).
	{"Norton", "StyleDialog"}:              2.3,
	{"Norton", "StyleDialogList"}:          2.3,
	{"Norton", "StyleControlMark"}:         2.3,
	{"Norton", "StyleControlFocusLabel"}:   2.3,
	{"Norton", "StyleTitleWeight"}:         2.3,
	{"Norton", "StyleDialogAccent"}:        2.17,
	{"Norton", "StyleDialogHighlight"}:     2.17,
	{"Norton", "StylePopupMenu"}:           2.86,
	{"Norton", "StylePopupMenuShortcut"}:   2.86,
	{"Norton", "StyleContextMenu"}:         2.86,
	{"Norton", "StyleContextMenuShortcut"}: 2.86,
	{"Norton", "StyleDropDownList"}:        2.86,
	{"Norton", "StyleCompletion"}:          2.86,
	{"Norton", "StyleMenuBarEmphasis"}:     2.68,
	// NC's light grey title on its white chip (2.32:1), and white text in its
	// grey unfocused fields (2.32:1).
	{"Norton", "StyleDialogTitle"}:   2.3,
	{"Norton", "StyleInputInactive"}: 2.3,
	// NC's light grey button labels on white (2.32:1), yellow section
	// headings on light grey (2.18:1) and white help headings on cyan (2.86:1).
	{"Norton", "StyleButton"}:            2.3,
	{"Norton", "StyleDialogSection"}:     2.17,
	{"Norton", "StyleTextDialogHeading"}: 2.86,
	// NC's VGA red error text on its light grey dialogs (3.34:1).
	{"Norton", "StyleDialogError"}: 3.3,
}

// contrastExempt names the styles whose foreground is not text to be read, so
// the floor does not apply: disabled controls (WCAG exempts inactive UI),
// frame lines and the chart's dot grid, which recede on purpose.
var contrastExempt = map[string]bool{
	"StyleBorder":          true,
	"StyleActiveBorder":    true,
	"StyleDisabled":        true,
	"StyleControlDisabled": true,
	"StyleDialogLine":      true,
	"StyleMenuLine":        true,
	"StyleScrollThumb":     true,
	"StyleButtonDisabled":  true,
	// A modal dialog's disabled button, as StyleButtonDisabled.
	"StyleDialogButtonDisabled": true,
	"StyleChartGrid":            true,
	"StyleTooltipBorder":        true,
	// Popup frames, rules and disabled items, the splitter and the header
	// rule are lines and inactive UI, like their older namesakes above.
	"StylePopupMenuBorder":      true,
	"StylePopupMenuSeparator":   true,
	"StylePopupMenuDisabled":    true,
	"StyleContextMenuBorder":    true,
	"StyleContextMenuSeparator": true,
	"StyleContextMenuDisabled":  true,
	"StyleSplitter":             true,
	"StyleInnerSplitter":        true,
	"StyleCellTooltipBorder":    true,
	"StyleGridHeaderBorder":     true,
	"StyleDialogListBorder":     true,
	"StyleGridHeaderRule":       true,
	"StyleGridScrollTrack":      true,
	"StyleTextDialogBorder":     true,
	"StylePropertyPaneLine":     true,
	"StyleCompletionLine":       true,
	// A check box's or radio's brackets are its border, as a combo's.
	"StyleControlBracket": true,
	// A combo's brackets and arrow, and its open list's frame, are its border.
	"StyleDropDownField":      true,
	"StyleDropDownListBorder": true,
	// A focused check box's or radio's brackets mark focus; its label is text.
	"StyleControlFocusMark": true,
	// Line and row numbers, expanders and connectors are gutter glyphs, not
	// text: each palette's older line-number and TextDim colours, unchanged.
	"StyleEditorLineNum": true,
	"StyleGridRowNumber": true,
	"StyleTreeGlyph":     true,
	// A NULL keeps each older palette's TextDim on the row, unchanged (mc's
	// cyan on blue); Classic's is black on #FFFFE1.
	"StyleGridNull": true,
}

// styleFuncs is every Style* function, by name. A new one belongs here: the
// contrast test only checks what it is given.
var styleFuncs = map[string]func() tcell.Style{
	"StyleDefault":                    StyleDefault,
	"StylePanel":                      StylePanel,
	"StyleBorder":                     StyleBorder,
	"StyleActiveBorder":               StyleActiveBorder,
	"StyleMenuBar":                    StyleMenuBar,
	"StyleMenuBarOpen":                StyleMenuBarOpen,
	"StylePopupMenu":                  StylePopupMenu,
	"StylePopupMenuShortcut":          StylePopupMenuShortcut,
	"StyleDisabled":                   StyleDisabled,
	"StyleStatusBar":                  StyleStatusBar,
	"StyleStatusBarButton":            StyleStatusBarButton,
	"StyleSelected":                   StyleSelected,
	"StyleTreeSelected":               StyleTreeSelected,
	"StyleTreeCurrent":                StyleTreeCurrent,
	"StyleTreeCurrentSelected":        StyleTreeCurrentSelected,
	"StyleMenuSelected":               StyleMenuSelected,
	"StyleMenuBarEmphasis":            StyleMenuBarEmphasis,
	"StyleAlert":                      StyleAlert,
	"StyleSearchMatch":                StyleSearchMatch,
	"StyleEditorPair":                 StyleEditorPair,
	"StyleEditorInvisible":            StyleEditorInvisible,
	"StyleDialog":                     StyleDialog,
	"StyleDialogTitle":                func() tcell.Style { return StyleDialogTitle(StyleDialog()) },
	"StyleAlertDialog":                StyleAlertDialog,
	"StyleAlertDialogTitle":           StyleAlertDialogTitle,
	"StyleTextDialog":                 StyleTextDialog,
	"StyleTextDialogHeading":          StyleTextDialogHeading,
	"StyleTextDialogBorder":           StyleTextDialogBorder,
	"StyleDialogSection":              StyleDialogSection,
	"StyleTextDialogTitle":            StyleTextDialogTitle,
	"StylePropertyPane":               StylePropertyPane,
	"StylePropertyPaneLabel":          StylePropertyPaneLabel,
	"StylePropertyPaneSection":        StylePropertyPaneSection,
	"StylePropertyPaneLine":           StylePropertyPaneLine,
	"StyleCompletion":                 StyleCompletion,
	"StyleCompletionDim":              StyleCompletionDim,
	"StyleCompletionLine":             StyleCompletionLine,
	"StyleCompletionSelected":         StyleCompletionSelected,
	"StyleTreeCaption":                func() tcell.Style { return StyleTreeCaption(false) },
	"StyleTreeCaptionActive":          func() tcell.Style { return StyleTreeCaption(true) },
	"StyleInputInactive":              StyleInputInactive,
	"StyleButton":                     StyleButton,
	"StyleButtonActive":               StyleButtonActive,
	"StyleInput":                      StyleInput,
	"StyleToolbarInput":               StyleToolbarInput,
	"StyleControlDisabled":            StyleControlDisabled,
	"StyleDialogDim":                  StyleDialogDim,
	"StyleDialogLine":                 StyleDialogLine,
	"StyleDialogAccent":               StyleDialogAccent,
	"StyleDialogError":                StyleDialogError,
	"StyleMenuDim":                    StyleMenuDim,
	"StyleMenuLine":                   StyleMenuLine,
	"StyleActiveBlock":                StyleActiveBlock,
	"StyleScrollThumb":                StyleScrollThumb,
	"StyleButtonDisabled":             StyleButtonDisabled,
	"StyleDialogButtonDisabled":       StyleDialogButtonDisabled,
	"StyleGridHeader":                 StyleGridHeader,
	"StyleGridRow":                    StyleGridRow,
	"StyleGridRowAlt":                 StyleGridRowAlt,
	"StyleGridItem":                   StyleGridItem,
	"StyleGridEmphasis":               StyleGridEmphasis,
	"StyleGridSelected":               StyleGridSelected,
	"StyleGridInactiveSelected":       StyleGridInactiveSelected,
	"StyleEditorCurrentLine":          StyleEditorCurrentLine,
	"StyleGridStatus":                 StyleGridStatus,
	"StyleChartPlot":                  StyleChartPlot,
	"StyleChartGrid":                  StyleChartGrid,
	"StyleChartAxis":                  StyleChartAxis,
	"StyleTooltip":                    StyleTooltip,
	"StyleTooltipBorder":              StyleTooltipBorder,
	"StyleChartSection":               StyleChartSection,
	"StyleChartSectionText":           StyleChartSectionText,
	"StyleChartTitle":                 StyleChartTitle,
	"StyleTitleInactive":              StyleTitleInactive,
	"StyleButtonHint":                 StyleButtonHint,
	"StyleContent":                    StyleContent,
	"StylePopupMenuBorder":            StylePopupMenuBorder,
	"StylePopupMenuSeparator":         StylePopupMenuSeparator,
	"StylePopupMenuSelected":          StylePopupMenuSelected,
	"StylePopupMenuDisabled":          StylePopupMenuDisabled,
	"StyleContextMenu":                StyleContextMenu,
	"StyleContextMenuShortcut":        StyleContextMenuShortcut,
	"StyleContextMenuBorder":          StyleContextMenuBorder,
	"StyleContextMenuSeparator":       StyleContextMenuSeparator,
	"StyleContextMenuSelected":        StyleContextMenuSelected,
	"StyleContextMenuDisabled":        StyleContextMenuDisabled,
	"StyleMenuBarOpenTitle":           StyleMenuBarOpenTitle,
	"StyleTabWell":                    StyleTabWell,
	"StyleTabWellGlyph":               StyleTabWellGlyph,
	"StyleTabLastActive":              StyleTabLastActive,
	"StyleTabBar":                     StyleTabBar,
	"StyleTabBarActive":               StyleTabBarActive,
	"StyleInnerSplitter":              StyleInnerSplitter,
	"StyleCellTooltipBorder":          StyleCellTooltipBorder,
	"StyleGridHeaderBorder":           StyleGridHeaderBorder,
	"StyleEditorLineNum":              StyleEditorLineNum,
	"StyleEditorInactiveSelection":    StyleEditorInactiveSelection,
	"StyleTreeGlyph":                  func() tcell.Style { return StyleTreeGlyph(StylePanel()) },
	"StyleDialogList":                 StyleDialogList,
	"StyleDialogListBorder":           StyleDialogListBorder,
	"StyleDialogListInactiveSelected": StyleDialogListInactiveSelected,
	"StyleDialogListSelected":         StyleDialogListSelected,
	"StyleControlMark":                func() tcell.Style { return StyleControlMark(StyleDialog()) },
	"StyleControlFocusLabel":          StyleControlFocusLabel,
	"StyleDropDownField":              func() tcell.Style { return StyleDropDownField(active.InputBorder) },
	"StyleDropDownList":               StyleDropDownList,
	"StyleControlFocusMark":           StyleControlFocusMark,
	"StyleTabGroupBar":                StyleTabGroupBar,
	"StyleDropDownListSelected":       StyleDropDownListSelected,
	"StyleDropDownListBorder": func() tcell.Style {
		st, _ := StyleDropDownListBorder()
		if st == tcell.StyleDefault {
			return StyleDropDownList()
		}
		return st
	},
	"StyleTitleActive":      StyleTitleActive,
	"StylePanelTitle":       func() tcell.Style { return StylePanelTitle(false) },
	"StylePanelTitleActive": func() tcell.Style { return StylePanelTitle(true) },
	"StyleSplitter":         StyleSplitter,
	"StyleDialogWarning":    StyleDialogWarning,
	"StyleDialogHighlight":  StyleDialogHighlight,
	"StyleToolCellSelected": StyleToolCellSelected,
	"StyleInputSelected":    StyleInputSelected,
	"styleInfoBar":          styleInfoBar,
	"StyleGridHeaderRule":   StyleGridHeaderRule,
	"StyleGridScrollTrack":  StyleGridScrollTrack,
	"StyleKPIValue":         StyleKPIValue,
	"StyleControlBracket":   func() tcell.Style { return StyleControlBracket(StyleDialog()) },
	"StyleInputCaret":       StyleInputCaret,
	"StylePropertyRowFocus": StylePropertyRowFocus,
	"StyleTitleWeight":      func() tcell.Style { return StyleTitleWeight(StyleDialog()) },
	"StyleGridRowNumber":    func() tcell.Style { return StyleGridRowNumber(StyleGridRow()) },
	"StyleGridNull":         func() tcell.Style { return StyleGridNull(StyleGridRow(), false) },
	"StyleTreeInactiveSelected": func() tcell.Style {
		if st, ok := StyleTreeInactiveSelected(); ok {
			return st
		}
		return StylePanel()
	},
}

var palettes = map[string]Palette{"Default": Default, "Light": Light, "Classic": Classic, "MC": MC, "MCRetro": MCRetro, "Norton": Norton}

// relativeLuminance is WCAG 2's relative luminance of an RGB colour.
func relativeLuminance(c color.Color) float64 {
	r, g, b := c.RGB()
	lin := func(v int32) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// contrastRatio is WCAG 2's contrast ratio of two colours, 1 to 21.
func contrastRatio(a, b color.Color) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

func TestContrastRatioMatchesWCAG(t *testing.T) {
	black, white := tcell.NewRGBColor(0, 0, 0), tcell.NewRGBColor(255, 255, 255)
	if got := contrastRatio(black, white); math.Abs(got-21) > 0.01 {
		t.Errorf("black on white = %.2f, want 21", got)
	}
	// VGA cyan under white: B1 of the 2026-11-04 review.
	if got := contrastRatio(white, tcell.NewRGBColor(0, 170, 170)); math.Abs(got-2.9) > 0.05 {
		t.Errorf("white on VGA cyan = %.2f, want about 2.9", got)
	}
}

// Every text style, in every palette, must read: a foreground hard-coded
// instead of taken from the palette (white on the mc themes' cyan status bar,
// grid selection and active button) passes in Default and fails here.
func TestEveryStyleMeetsTheContrastFloor(t *testing.T) {
	saved := *Active()
	defer SetPalette(saved)

	for pname, p := range palettes {
		SetPalette(p)
		for sname, f := range styleFuncs {
			st := f()
			fg, bg := st.GetForeground(), st.GetBackground()
			if r, _, _ := fg.RGB(); r < 0 {
				t.Errorf("%s/%s: foreground %v has no RGB value", pname, sname, fg)
				continue
			}

			if r, _, _ := bg.RGB(); r < 0 {
				t.Errorf("%s/%s: background %v has no RGB value", pname, sname, bg)
				continue
			}
			if contrastExempt[sname] {
				continue
			}
			floor := minTextContrast
			if f, ok := paletteFloor[pname]; ok {
				floor = f
			}
			if f, ok := paletteStyleFloor[[2]string{pname, sname}]; ok {
				floor = f
			}
			got := contrastRatio(fg, bg)
			if got < floor {
				t.Errorf("%s/%s: contrast %.3f:1, want at least %.3f:1", pname, sname, got, floor)
			}
		}
	}
}

func TestStatusButtonFieldsContrastWithTheFooterBase(t *testing.T) {
	saved := *Active()
	defer SetPalette(saved)
	for name, p := range palettes {
		t.Run(name, func(t *testing.T) {
			SetPalette(p)
			base, button := StyleStatusBar(), StyleStatusBarButton()
			if got := contrastRatio(base.GetBackground(), button.GetBackground()); got < 3 {
				t.Fatalf("number and action fields merge: background contrast %.3f:1, want >=3:1", got)
			}
		})
	}
}
