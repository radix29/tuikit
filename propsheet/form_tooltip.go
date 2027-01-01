package propsheet

import (
	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
)

type staticRowTooltip struct {
	row   *StaticRow
	value string
	x, y  int
}

func (f *Form) trackStaticTooltip(ev *tcell.EventMouse) {
	f.staticTip.row = nil
	if ev.Buttons() != tcell.ButtonNone {
		return
	}
	if _, held := f.gesture.Owner(); held {
		return
	}
	x, y := ev.Position()
	if r := f.clippedStaticAt(x, y); r != nil {
		f.staticTip = staticRowTooltip{row: r, value: r.value, x: x, y: y}
	}
}

func (f *Form) clippedStaticAt(x, y int) *StaticRow {
	if !f.rect.Contains(x, y) || f.OverlayActive() {
		return nil
	}
	for _, b := range f.bands {
		if y < b.y || y >= b.y+b.h {
			continue
		}
		r, ok := f.rows[b.row].(*StaticRow)
		if !ok {
			return nil
		}
		label, gap := r.columns(r.w)
		column := label + gap
		if x < r.x+column || x >= r.x+r.w {
			return nil
		}
		lines := flatLinesAt(r.value, r.w, column)
		if len(lines) > b.h {
			return r
		}
		for _, line := range lines {
			// A single wide grapheme can exceed even the wrapped column.
			if core.DisplayWidth(line) > r.w-column {
				return r
			}
		}
		return nil
	}
	return nil
}

func (f *Form) staticTooltipText() string {
	tip := f.staticTip
	if tip.row == nil || tip.row.value != tip.value || f.clippedStaticAt(tip.x, tip.y) != tip.row {
		return ""
	}
	count := 0
	for at := range tip.value {
		if count == 300 {
			return tip.value[:at] + "…"
		}
		count++
	}
	return tip.value
}

func (f *Form) drawStaticTooltip(s tcell.Screen) {
	text := f.staticTooltipText()
	if text == "" {
		return
	}
	sw, sh := s.Size()
	core.DrawTooltip(s, f.staticTip.x, f.staticTip.y, core.WrapParagraphsLimit(text, min(76, sw-4), min(8, sh-4)))
}
