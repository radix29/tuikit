package controls

import (
	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/theme"
)

// TabGroupLayout partitions tab chrome and the hosted content rectangle.
// CaptionRows is a logical limit; MinContentRows determines how many of those
// rows actually fit (0 means 1: content keeps at least one row whenever the
// body has one, against caption and footer alike). HeaderRows yields to the
// tab itself in a tiny rectangle.
type TabGroupLayout struct {
	HeaderRows, CaptionRows, MinContentRows    int
	SpacerRows                                 int
	RuleRows, ToolsRows, ExtraRows, FooterRows int
	MinWidth, MinHeight                        int
	Hidden, KeepHeader                         bool
}

// TabGroupRects is a non-overlapping partition of a group's bounds.
type TabGroupRects struct {
	Header, Tabs, Rule, Caption, Tools, Extra, Body, Content, Footer core.Rect
}

// Split returns the chrome and remaining content rectangles. Unusable or
// hidden tab chrome leaves the body untouched; an optional footer still applies.
func (l TabGroupLayout) Split(bounds core.Rect) TabGroupRects {
	bounds.W, bounds.H = max(bounds.W, 0), max(bounds.H, 0)
	empty := core.Rect{X: bounds.X, Y: bounds.Y}
	r := TabGroupRects{
		Header: empty, Tabs: empty, Rule: empty, Caption: empty, Tools: empty, Extra: empty,
		Body: bounds, Content: bounds, Footer: empty,
	}
	minContent := max(l.MinContentRows, 1)
	if l.Hidden || bounds.W < max(l.MinWidth, 1) || bounds.H < max(l.MinHeight, 1) {
		return withFooter(r, l.footerRows(bounds.H, minContent))
	}
	header := min(max(l.HeaderRows, 0), bounds.H-1)
	if l.KeepHeader {
		header = min(max(l.HeaderRows, 0), bounds.H)
	}
	tabs := min(1, bounds.H-header)
	header += min(max(l.SpacerRows, 0), bounds.H-header-tabs)
	rule := min(max(l.RuleRows, 0), bounds.H-header-tabs)
	tools := min(max(l.ToolsRows, 0), bounds.H-header-tabs-rule)
	extra := min(max(l.ExtraRows, 0), bounds.H-header-tabs-rule-tools)
	available := bounds.H - header - tabs - rule - tools - extra
	// The footer is decided once, before the caption, from one content floor:
	// the caption yields to it, never the reverse.
	footer := l.footerRows(available, minContent)
	caption := min(max(l.CaptionRows, 0), max(available-footer-minContent, 0))
	r.Header = core.Rect{X: bounds.X, Y: bounds.Y, W: bounds.W, H: header}
	r.Tabs = core.Rect{X: bounds.X, Y: bounds.Y + header, W: bounds.W, H: tabs}
	r.Rule = core.Rect{X: bounds.X, Y: r.Tabs.Bottom(), W: bounds.W, H: rule}
	r.Caption = core.Rect{X: bounds.X, Y: r.Rule.Bottom(), W: bounds.W, H: caption}
	r.Tools = core.Rect{X: bounds.X, Y: r.Caption.Bottom(), W: bounds.W, H: tools}
	r.Extra = core.Rect{X: bounds.X, Y: r.Tools.Bottom(), W: bounds.W, H: extra}
	r.Body = core.Rect{X: bounds.X, Y: r.Extra.Bottom(), W: bounds.W, H: bounds.H - header - tabs - rule - caption - tools - extra}
	r.Content = r.Body
	return withFooter(r, footer)
}

// footerRows is the footer height that leaves minContent of available rows.
func (l TabGroupLayout) footerRows(available, minContent int) int {
	return min(max(l.FooterRows, 0), max(available-minContent, 0))
}

// withFooter carves an already-decided footer height off the body's bottom.
func withFooter(r TabGroupRects, height int) TabGroupRects {
	r.Content.H -= height
	r.Footer = core.Rect{X: r.Body.X, Y: r.Content.Bottom(), W: r.Body.W, H: height}
	return r
}

// TabNavigation opts into keyboard policies. Paging accepts Ctrl+PgUp/PgDn;
// Cycling wraps on plain Tab and either reverse-Tab encoding (core.TabDirection). Arrows accepts
// Left/Right/Home/End only while the group has focus. Paging clamps unless
// WrapPaging is set; arrows clamp. ConsumeBoundary explicitly keeps navigation
// with the group when an owned key cannot change the selection.
type TabNavigation struct {
	Paging, WrapPaging, Cycling, Arrows bool
	ConsumeBoundary                     bool
}

// TabGroup composes TabBar with optional caption/layout and keyboard policy,
// and can host persistent children through NewTabGroupWithPages.
// TabBar's indices remain the logical model even when ActiveSummary renders one
// ordinal label. In chrome-only mode the host owns content and can refresh
// Labels/Active before dispatch. With pages, use SetPages/SetActiveIndex instead:
// the group owns child geometry, focus and input; the host binds data and actions.
//
// A standalone group uses HandleMouse and receives the entire mouse stream.
// An integrated router uses HandleMouseWithFresh with its own freshness
// verdict, never both latches for the same gesture.
// Use BarView for rendered strip geometry, not the embedded TabBar's bounds.
// ActiveSummary needs navigation enabled to reach tabs hidden by the summary.
type TabGroup struct {
	TabBar
	Layout         TabGroupLayout
	Navigation     TabNavigation
	Caption        string
	CaptionStyle   tcell.Style
	FooterText     string // right-aligned on the last reserved footer row
	FooterStyle    tcell.Style
	ActiveSummary  bool
	Separator      bool
	SeparatorStyle tcell.Style
	// ContentFocusOnly leaves traversal to the child/parent and keeps strip
	// presses at the content stop, without changing who owns the group's Focus.
	ContentFocusOnly bool
	// OnFocus runs on a fresh strip press, including the active tab or blank
	// strip. Pages focus the strip first; the callback may choose content
	// instead. OnSelect remains TabBar's changed-selection callback.
	OnFocus func()
	// A title Header shares group focus and selected-tab styling. Header.Active
	// is ignored here; the host supplies data and calls Focus on the group.
	Header                 *HeaderBar
	Tools                  *ToolRow
	ToolsPrefix, ToolsText string
	ReserveToolsText       bool
	Menu                   MenuShower
	// SharedContent is the persistent child of pages without their own Content.
	// OnSelect may bind that child to the newly selected page's data.
	// Use SetSharedContent to replace it after layout/input has started.
	SharedContent TabContent

	rect           core.Rect
	press          core.PressLatch
	focused        bool
	pages          []TabPage
	contentFocused bool
	gesture        core.Gesture[int]
	retiredPage    core.MouseHandler
}

// NewTabGroup builds a page-tab composition from data and an activation handler.
// Nonempty intro text reserves a compact caption; callers may add a HeaderBar,
// ToolRow or footer without reimplementing their layout and drawing.
func NewTabGroup(intro string, labels []string, onSelect func(int)) *TabGroup {
	g := &TabGroup{
		TabBar:     TabBar{Labels: labels, Inset: 1, OnSelect: onSelect},
		Navigation: TabNavigation{Paging: true, ConsumeBoundary: true},
		Caption:    intro,
	}
	if intro != "" {
		g.Layout = TabGroupLayout{HeaderRows: 1, CaptionRows: 2, MinContentRows: 4}
	}
	return g
}

// SetBounds sets the group's full rectangle, including its content.
func (g *TabGroup) SetBounds(x, y, w, h int) {
	rect := core.Rect{X: x, Y: y, W: max(w, 0), H: max(h, 0)}
	if rect != g.rect {
		g.cancelPageGesture()
	}
	g.rect = rect
	r := g.Rects()
	g.layoutHeader(r.Header)
	if g.Tools != nil && r.Tools.H == 0 {
		g.LayoutTools()
	}
	g.layoutPage()
}

func (g *TabGroup) layoutHeader(r core.Rect) {
	if g.Header != nil {
		g.Header.SetBounds(r.X, r.Y, r.W, min(r.H, 1))
	}
}

func (g *TabGroup) headerView() HeaderBar {
	header := *g.Header
	if header.Title {
		header.Active = g.focused
	}
	return header
}

// Bounds returns the full group rectangle.
func (g *TabGroup) Bounds() core.Rect { return g.rect }

// Focus sets keyboard focus; only the host decides its focus ring.
func (g *TabGroup) Focus(v bool) {
	if g.focused && !v {
		g.cancelPageGesture()
	}
	g.focused = v
	g.focusPage()
}

// Focused reports the host's keyboard-focus state.
func (g *TabGroup) Focused() bool { return g.focused }

// Rects computes layout from the current settings and bounds.
func (g *TabGroup) Rects() TabGroupRects {
	layout := g.Layout
	if index := g.ActiveIndex(); index >= 0 && g.pages[index].HideFooter {
		layout.FooterRows = 0
	}
	if g.Separator {
		layout.RuleRows = 1
	}
	if g.Tools != nil {
		layout.ToolsRows = 1
	}
	return layout.Split(g.rect)
}

// LayoutTools places the shared ToolRow and returns its occupied right edge.
func (g *TabGroup) LayoutTools() int {
	if g.Tools == nil {
		return g.Rects().Tools.X
	}
	return g.Tools.LayoutWithText(g.Rects().Tools, g.ToolsPrefix, g.ToolsText, g.ReserveToolsText)
}

// BarView returns the rendered strip, without replacing the logical Bar model.
// Draw and hit-testing use this same view, including narrow ordinal summaries.
func (g *TabGroup) BarView() *TabBar {
	b, _ := g.barView()
	return b
}

// Segments reports the rendered strip, including an active ordinal summary.
func (g *TabGroup) Segments() [][]core.TabSegment { return g.BarView().Segments() }

// TabAt hit-tests the rendered strip; a summary is not a selectable model tab.
func (g *TabGroup) TabAt(x, y int) int {
	b, summary := g.barView()
	if summary {
		return -1
	}
	return b.TabAt(x, y)
}

// RightRect returns the rendered strip's host-owned right action rectangle.
func (g *TabGroup) RightRect() core.Rect { return g.BarView().RightRect() }

func (g *TabGroup) barView() (*TabBar, bool) {
	b := g.TabBar
	if g.Header != nil && g.Header.Title {
		header := g.headerView()
		b.selectedStyle, _, _ = header.styles()
		if b.BarStyle == (tcell.Style{}) {
			b.BarStyle = theme.StyleChartSectionText()
		}
	}
	r := g.Rects().Tabs
	width := r.W
	if r.H == 0 {
		width = 0
	}
	b.SetBounds(r.X, r.Y, width)
	if g.ActiveSummary {
		return b.SummaryView()
	}
	return &b, false
}

// CaptionLines reflows paragraphs into the available caption rows, marking
// omitted text with an ellipsis.
func (g *TabGroup) CaptionLines() []string {
	r := g.Rects().Caption
	return core.WrapParagraphsLimit(g.Caption, r.W, r.H)
}

// Draw paints chrome and any registered child, followed by its overlays.
func (g *TabGroup) Draw(s tcell.Screen) {
	g.DrawContent(s)
	g.DrawOverlay(s)
}

// DrawContent paints chrome and the active child without floating overlays.
// Without pages it retains the chrome-only contract.
func (g *TabGroup) DrawContent(s tcell.Screen) {
	g.layoutPage()
	r := g.Rects()
	g.layoutHeader(r.Header)
	if g.pages != nil {
		// Chrome paints its own regions; children may leave body space blank.
		padding := r.Rule
		padding.Y++
		padding.H = max(padding.H-1, 0)
		for _, blank := range []core.Rect{padding, r.Extra, r.Body} {
			core.FillRect(s, blank, ' ', theme.StyleGridRow())
		}
		if g.Tools == nil {
			core.FillRect(s, r.Tools, ' ', theme.StyleGridRow())
		}
	}
	b := g.BarView()
	header := r.Header
	if g.Header != nil {
		header.Y, header.H = header.Y+1, header.H-1
	}
	core.FillRect(s, header, ' ', b.barStyle())
	if g.Header != nil {
		view := g.headerView()
		view.Draw(s)
	}
	if r.Tabs.H > 0 {
		b.Draw(s)
	}
	if r.Rule.H > 0 {
		style := g.SeparatorStyle
		if style == (tcell.Style{}) {
			style = theme.StyleDialogLine()
		}
		core.DrawHLine(s, r.Rule.X, r.Rule.Y, r.Rule.W, style)
	}
	style := g.CaptionStyle
	if style == (tcell.Style{}) {
		style = theme.StyleMenuDim()
	}
	core.FillRect(s, r.Caption, ' ', style)
	lines := g.CaptionLines()
	for i := range min(len(lines), r.Caption.H) {
		core.DrawTextClipped(s, r.Caption.X, r.Caption.Y+i, r.Caption.W, style, lines[i])
	}
	if g.Tools != nil && r.Tools.H > 0 {
		g.Tools.DrawWithText(s, r.Tools, g.ToolsPrefix, g.ToolsText, g.ReserveToolsText)
	} else if g.Tools != nil {
		g.LayoutTools()
	}
	g.drawPage(s, r.Content)
	if r.Footer.H > 0 && g.FooterText != "" {
		style := g.FooterStyle
		if style == (tcell.Style{}) {
			style = theme.StyleGridStatus()
		}
		core.FillRect(s, r.Footer, ' ', style)
		core.DrawTextRight(s, r.Footer.X+1, r.Footer.Bottom()-1, r.Footer.W-2, style, g.FooterText)
	}
}

func (g *TabGroup) selectTab(index int) {
	if index < 0 || index >= len(g.Labels) || index == g.Active {
		return
	}
	g.cancelPageGesture()
	if child, ok := g.ActiveContent().(core.Focusable); ok {
		child.Focus(false)
	}
	g.Active = index
	if g.pages != nil {
		g.Caption = g.pages[index].Text
		g.layoutPage()
	}
	if g.OnSelect != nil {
		g.OnSelect(index)
	}
}

// Step requests a relative selection and reports whether any tabs exist.
// It does not repeat OnSelect at a boundary; HandleKey separately applies
// ConsumeBoundary. If the active tab disappeared, Step selects the first tab.
func (g *TabGroup) Step(delta int, wrap bool) bool {
	index, ok := stepTabIndex(g.Active, len(g.Labels), delta, wrap)
	if ok {
		g.selectTab(index)
	}
	return ok
}

func stepTabIndex(active, n, delta int, wrap bool) (int, bool) {
	if n <= 0 {
		return active, false
	}
	index := active
	if index < 0 || index >= n {
		return 0, true
	}
	if wrap {
		index += delta % n
		if index < 0 {
			index += n
		} else if index >= n {
			index -= n
		}
	} else if delta < -index {
		index = 0
	} else if delta > n-1-index {
		index = n - 1
	} else {
		index += delta
	}
	return index, true
}

// HandleKey applies opted-in navigation; unrelated keys remain the host's.
func (g *TabGroup) HandleKey(ev *tcell.EventKey) bool {
	if g.pages != nil {
		return g.handlePageKey(ev)
	}
	return g.HandleNavigation(ev)
}

// HandleNavigation applies only group navigation, leaving child input untouched.
// A parent may offer paging while a sibling control holds keyboard focus.
func (g *TabGroup) HandleNavigation(ev *tcell.EventKey) bool {
	focused := g.focused
	if g.pages != nil {
		focused = !g.ContentFocused() && g.Rects().Tabs.H > 0
	}
	return g.Navigation.HandleKey(ev, g.Active, len(g.Labels), focused, g.selectTab)
}

// HandleKey applies the policy to indices without constructing tab labels.
// Hosts with dynamically formatted labels can use this on their key hot path.
// selectTab is called only for a changed, valid selection.
func (n TabNavigation) HandleKey(ev *tcell.EventKey, active, count int, focused bool, selectTab func(int)) bool {
	if count <= 0 {
		return false
	}
	selectIndex := func(index int) {
		if index != active && selectTab != nil {
			selectTab(index)
		}
	}
	step := func(delta int, wrap bool) bool {
		index, ok := stepTabIndex(active, count, delta, wrap)
		if ok {
			selectIndex(index)
		}
		return ok && (index != active || n.ConsumeBoundary)
	}
	if n.Paging && ev.Modifiers()&tcell.ModCtrl != 0 {
		switch ev.Key() {
		case tcell.KeyPgUp:
			return step(-1, n.WrapPaging)
		case tcell.KeyPgDn:
			return step(1, n.WrapPaging)
		}
	}
	if n.Cycling {
		if dir := core.TabDirection(ev); dir != 0 {
			return step(dir, true)
		}
	}
	if n.Arrows && focused {
		switch ev.Key() {
		case tcell.KeyLeft:
			return step(-1, false)
		case tcell.KeyRight:
			return step(1, false)
		case tcell.KeyHome:
			selectIndex(0)
			return active != 0 || n.ConsumeBoundary
		case tcell.KeyEnd:
			selectIndex(count - 1)
			return active != count-1 || n.ConsumeBoundary
		}
	}
	return false
}

// HandleMouse uses a standalone latch, updated before positional routing.
// Releases outside the group reset it; outside-origin drags cannot activate it.
func (g *TabGroup) HandleMouse(ev *tcell.EventMouse) bool {
	if g.pages != nil {
		g.press.Release(ev)
		return g.handlePageMouse(ev, g.press.Fresh(ev))
	}
	if g.press.Release(ev) {
		return false
	}
	return g.HandleMouseWithFresh(ev, g.press.Fresh(ev))
}

// HandleMouseWithFresh uses the integrated router's sole freshness authority.
// Held Button1 on the strip is consumed without changing focus or selection.
// The host handles BarView().RightRect() first if the right cell is actionable.
func (g *TabGroup) HandleMouseWithFresh(ev *tcell.EventMouse, fresh bool) bool {
	if g.pages != nil {
		return g.handlePageMouse(ev, fresh)
	}
	return g.handleChromeMouse(ev, fresh)
}

func (g *TabGroup) handleChromeMouse(ev *tcell.EventMouse, fresh bool) bool {
	x, y := ev.Position()
	r := g.Rects()
	g.layoutHeader(r.Header)
	if g.Header != nil && g.Header.HandleMouseWithFresh(ev, fresh) {
		return true
	}
	if g.Tools != nil && r.Tools.Contains(x, y) && ev.Buttons() == tcell.Button1 {
		if fresh {
			if g.pages != nil {
				g.FocusContent(false)
			}
			g.Tools.Press(r.Tools, x, y, g.Menu, g.rect)
		}
		return true
	}
	if !r.Tabs.Contains(x, y) {
		return false
	}
	if ev.Buttons() == tcell.WheelUp || ev.Buttons() == tcell.WheelDown {
		return true
	}
	if ev.Buttons() != tcell.Button1 {
		return false
	}
	if fresh {
		if g.pages != nil {
			g.FocusContent(false)
		}
		if g.OnFocus != nil {
			g.OnFocus()
		}
		b, summary := g.barView()
		if !summary {
			g.selectTab(b.TabAt(x, y))
		}
	}
	return true
}

// CancelMouseDrag clears captured input when hidden or shown again.
func (g *TabGroup) CancelMouseDrag() {
	g.cancelPageGesture()
	g.gesture.Release()
	g.press.Clear()
}
