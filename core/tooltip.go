package core

import (
	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/theme"
)

// DrawTooltip draws a passive hint of already wrapped lines in a box below the
// pointer at (x, y), or above it where the screen ends, kept on screen.
func DrawTooltip(s tcell.Screen, x, y int, lines []string) {
	sw, sh := s.Size()
	if len(lines) == 0 || sw < 6 || sh < 5 {
		return
	}
	width := 0
	for _, line := range lines {
		width = max(width, DisplayWidthAtMost(line, sw-4))
	}
	width += 2
	height := len(lines) + 2
	top := y + 1
	if top+height > sh {
		top = y - height
	}
	rect := Rect{X: Clamp(x, 1, max(1, sw-width-1)), Y: Clamp(top, 0, sh-height), W: width, H: height}
	style := theme.StyleTooltip()
	FillRect(s, rect, ' ', style)
	DrawBox(s, rect, theme.StyleCellTooltipBorder())
	for i, line := range lines {
		DrawTextClipped(s, rect.X+1, rect.Y+1+i, width-2, style, line)
	}
}
