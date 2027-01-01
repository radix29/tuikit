package controls

import (
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
)

type gridCellTooltip struct {
	enabled, visible bool
	x, y             int
}

// CellTooltipSource supplies explanatory hints, including for values that fit.
// An empty hint uses the ordinary clipped-cell preview instead.
type CellTooltipSource interface {
	CellTooltip(row, col int) string
}

// CellAltText declares a cell's passive hint, without hover or geometry state.
// IfClipped shows it only when the rendered cell loses content; an empty Text
// then previews the cell value. Otherwise an empty Text suppresses the hint.
type CellAltText struct {
	Text      string
	IfClipped bool
	MaxChars  int // <= 0 uses 300 Unicode characters; Copy and Show Value stay complete
}

// CellAltTextSource overrides a cell's hint when the second result is true.
// False retains CellTooltipSource and the ordinary clipped-value preview.
// SetCellTooltips still controls the grid-wide opt-in.
type CellAltTextSource interface {
	CellAltText(row, col int) (CellAltText, bool)
}

// SetCellTooltips opts into passive previews for clipped data cells.
// Hints draw through DrawOverlay without taking focus, selection or input.
func (g *DataGrid) SetCellTooltips(enabled bool) {
	g.cellTip.enabled = enabled
	g.ClearCellTooltip()
}

// ClearCellTooltip hides the current hint, for example when its host hides a tab.
func (g *DataGrid) ClearCellTooltip() {
	g.cellTip.visible = false
}

// CellTooltipShown reports whether a hint is on screen, for a host that replaces
// the rows on a timer and holds them while one is being read: a new source
// hides it.
func (g *DataGrid) CellTooltipShown() bool { return g.cellTooltipText() != "" }

func (g *DataGrid) trackCellTooltip(ev *tcell.EventMouse) {
	g.ClearCellTooltip()
	if !g.cellTip.enabled || ev.Buttons() != tcell.ButtonNone || g.OverlayActive() {
		return
	}
	if _, held := g.gesture.Owner(); held {
		return
	}
	if _, held := g.parentPress.Owner(); held {
		return
	}
	x, y := ev.Position()
	if !g.rect.Contains(x, y) {
		return
	}
	g.cellTip.x, g.cellTip.y, g.cellTip.visible = x, y, true
}

func (g *DataGrid) cellTooltipText() string {
	if !g.cellTip.enabled || !g.cellTip.visible || g.OverlayActive() || g.errorMode {
		return ""
	}
	row := g.rowAtY(g.cellTip.y)
	col, ok := g.colAt(g.cellTip.x)
	if row < 0 || !ok || g.RowKindAt(row) == RowGroup || g.IsNull(row, col) {
		return ""
	}
	cells := g.Row(row)
	if col >= len(cells) {
		return ""
	}
	if g.CanShowCellTooltip != nil && !g.CanShowCellTooltip(row, col) {
		return ""
	}
	x := g.rect.X + g.gutterWidth()
	for i := g.scrollCol; i < col; i++ {
		x += g.colWidths[i]
	}
	width := min(g.colWidths[col], g.rect.Right()-x)
	if g.cellTip.x <= x || g.cellTip.x >= x+width-1 {
		return ""
	}
	// Text-only sources retain their existing preview limit.
	hint := CellAltText{IfClipped: true, MaxChars: 400}
	declared := false
	if source, ok := g.rows.(CellAltTextSource); ok {
		if alt, supplied := source.CellAltText(row, col); supplied {
			hint, declared = alt, true
		}
	}
	if !declared {
		if source, ok := g.rows.(CellTooltipSource); ok {
			if text := source.CellTooltip(row, col); text != "" {
				hint.Text, hint.IfClipped = text, false
			}
		}
	}
	if hint.Text == "" && !hint.IfClipped {
		return ""
	}
	if hint.IfClipped {
		text := cells[col]
		display := g.displayCell(row, col, text, g.colWidths[col]-1)
		available := max(0, width-2-g.cellTextPadding(col, display))
		if !strings.ContainsAny(text, "\r\n\t") && core.DisplayWidthAtMost(display, available+1) <= available {
			return ""
		}
	}
	if hint.Text == "" {
		hint.Text = cells[col]
	}
	limit := hint.MaxChars
	if limit <= 0 {
		limit = 300
	}
	count := 0
	for at := range hint.Text {
		if count == limit {
			return hint.Text[:at] + "…"
		}
		count++
	}
	return hint.Text
}

func (g *DataGrid) drawCellTooltip(s tcell.Screen) {
	text := g.cellTooltipText()
	if text == "" {
		return
	}
	sw, sh := s.Size()
	if sw < 6 || sh < 5 {
		return
	}
	innerWidth := min(76, sw-4)
	lines := core.WrapParagraphs(text, innerWidth)
	if limit := min(6, sh-4); len(lines) > limit {
		lines = lines[:limit]
		lines[limit-1] = core.Truncate(lines[limit-1]+" …", innerWidth)
	}
	if len(lines) == 0 {
		return
	}
	core.DrawTooltip(s, g.cellTip.x, g.cellTip.y, lines)
}
