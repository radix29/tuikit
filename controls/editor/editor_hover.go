package editor

import (
	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
)

// HoverProvider returns the hint for the text at rune col of line row, "" for
// none. It runs on the UI goroutine for each pointer move over the text.
type HoverProvider func(row, col int) string

type editorHover struct {
	provider HoverProvider
	text     string
	at       tripleKey // the cell, view and text the hint was made for
}

// SetHoverProvider installs p as the source of passive hints for the text
// under a resting pointer; nil (the default) disables them. A hint takes no
// focus or input and hides on a key, a button, a scroll or an edit.
func (e *Editor) SetHoverProvider(p HoverProvider) {
	e.hover = editorHover{provider: p}
}

// trackHover updates the hint for a buttonless event at the pointer.
func (e *Editor) trackHover(ev *tcell.EventMouse) {
	e.hover.text = ""
	if e.hover.provider == nil || e.completionOpen || ev.Buttons() != tcell.ButtonNone {
		return
	}
	mx, my := ev.Position()
	contentX := e.rect.X + e.gutterWidth()
	if !e.rect.Contains(mx, my) || mx < contentX || my-e.rect.Y >= e.contentH() {
		return
	}
	var row, col int
	if e.wrapMode {
		vls := e.buildVisualLines(e.wrapWidth())
		if e.scrollRow+my-e.rect.Y >= len(vls) {
			return
		}
		row, col = e.wrappedPosAt(vls, mx, my, contentX)
	} else {
		if row = e.scrollRow + my - e.rect.Y; row >= e.doc.Len() {
			return
		}
		col = e.runeColAtScreenX(row, mx-contentX)
	}
	if col >= len(e.doc.Line(row)) {
		return
	}
	e.hover.text, e.hover.at = e.hover.provider(row, col), e.tripleKeyAt(mx, my)
}

func (e *Editor) drawHover(s tcell.Screen) {
	at := e.hover.at
	if e.hover.text == "" || e.completionOpen || e.tripleKeyAt(at.x, at.y) != at {
		return
	}
	sw, sh := s.Size()
	core.DrawTooltip(s, at.x, at.y, core.WrapParagraphsLimit(e.hover.text, min(76, sw-4), min(12, sh-4)))
}
