package editor

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/theme"
	"github.com/radix29/tuikit/tuikittest"
)

// screenRow returns row y's text and which of its cells are painted in style.
func screenRow(s *tuikittest.Screen, y, w int, style tcell.Style) (text, marks string) {
	for x := range w {
		str, st, _ := s.Get(x, y)
		text += str
		if st == style {
			marks += "^"
		} else {
			marks += "."
		}
	}
	return text, marks
}

func invisibleEditor(text string, wrap bool, w, h int) (*Editor, *tuikittest.Screen) {
	e := newTestEditor("")
	e.SetGutterVisible(false)
	e.SetMarkInvisibles(true)
	e.SetText(text)
	e.SetWrapMode(wrap)
	e.SetBounds(0, 0, w, h)
	e.Focus(true)
	return e, tuikittest.NewScreen(w, h)
}

// Each invisible takes one marked cell and the text after it moves along; a tab
// keeps its width, and the joiner inside an emoji is not one.
func TestInvisiblesAreMarked(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		e, s := invisibleEditor("\uFEFFa\u200Bb\u00A0c\td\u200B", wrap, 20, 3)
		e.Draw(s)
		text, marks := screenRow(s, 0, 14, theme.StyleEditorInvisible())
		if want := "·a·b·c    d·  "; text != want {
			t.Errorf("wrap %v: drew %q, want %q", wrap, text, want)
		}
		if want := "^.^.^......^.."; marks != want {
			t.Errorf("wrap %v: marked %s, want %s", wrap, marks, want)
		}
		if got := e.doc.maxDisplayWidth(); got != 12 {
			t.Errorf("wrap %v: line width = %d, want 12", wrap, got)
		}

		e, s = invisibleEditor("👩\u200D👧x", wrap, 20, 3)
		e.Draw(s)
		if _, marks := screenRow(s, 0, 14, theme.StyleEditorInvisible()); strings.Contains(marks, "^") {
			t.Errorf("wrap %v: marked %s in an emoji sequence", wrap, marks)
		}
	}
}

// Every invisible is marked in one cell, between letters and before text that
// clusters. The joiners are not: Persian and the Indic scripts are written with
// them, and emoji sequences are built from them. Nor are visible neighbours of
// the marked ranges.
func TestWhichCharactersAreMarked(t *testing.T) {
	marked := []rune{0x7F, 0xA0, 0xAD, 0x200B, 0x200E, 0x200F, 0x202A, 0x202B, 0x202C, 0x202D, 0x202E, 0x202F,
		0x2060, 0x2066, 0x2067, 0x2068, 0x2069, 0xFEFF}
	for r := rune(0); r < 0x20; r++ {
		if r != '\t' && r != '\n' && r != '\r' { // the last two end a line
			marked = append(marked, r)
		}
	}
	for r := rune(0x80); r <= 0x9F; r++ {
		marked = append(marked, r)
	}
	for _, r := range marked {
		for _, wrap := range []bool{false, true} {
			e, s := invisibleEditor("a"+string(r)+"b"+string(r)+"e\u0301", wrap, 20, 3)
			e.Draw(s)
			text, marks := screenRow(s, 0, 6, theme.StyleEditorInvisible())
			if text != "a·b·e\u0301 " || marks != ".^.^.." {
				t.Errorf("%U, wrap %v: drew %q marked %s", r, wrap, text, marks)
			}
			if got := e.doc.maxDisplayWidth(); got != 5 {
				t.Errorf("%U, wrap %v: line width = %d, want 5", r, wrap, got)
			}
		}
	}
	for _, r := range []rune{'\t', ' ', '~', '¡', '¬', '®', 0x200C, 0x200D, 0x2010, 0x2027, 0x2030} {
		e, s := invisibleEditor("a"+string(r)+"b", false, 20, 3)
		e.Draw(s)
		if text, marks := screenRow(s, 0, 8, theme.StyleEditorInvisible()); strings.Contains(marks, "^") {
			t.Errorf("%U: drew %q marked %s", r, text, marks)
		}
	}
}

// The caret steps over each mark, a click lands on it, and Backspace removes it.
func TestCaretStepsOverMarkedInvisibles(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		e, _ := invisibleEditor("a\u200B\uFEFFb", wrap, 20, 3)
		for want := range 5 {
			if x, _ := e.cursorScreenPos(); x != want {
				t.Errorf("wrap %v: caret after %d Rights at x %d", wrap, want, x)
			}
			e.HandleKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
		}
		e.HandleMouse(tcell.NewEventMouse(2, 0, tcell.Button1, tcell.ModNone))
		e.HandleMouse(tcell.NewEventMouse(2, 0, tcell.ButtonNone, tcell.ModNone))
		if e.cursorCol != 2 {
			t.Errorf("wrap %v: click on the second mark put the caret at %d", wrap, e.cursorCol)
		}
		e.HandleKey(tcell.NewEventKey(tcell.KeyBackspace, "", tcell.ModNone))
		if got := e.Text(); got != "a\uFEFFb" {
			t.Errorf("wrap %v: after Backspace = %q", wrap, got)
		}
	}
}

// A selection covers the marks, dots included, and copies the text as it is.
func TestSelectionOverMarkedInvisibles(t *testing.T) {
	const text = "a\u200Bb"
	e, s := invisibleEditor(text, false, 20, 3)
	e.SelectAll()
	e.Draw(s)
	if row, marks := screenRow(s, 0, 4, theme.StyleSelected()); row != "a·b " || marks != "^^^." {
		t.Errorf("drew %q selected %s", row, marks)
	}
	if got := e.SelectedText(); got != text {
		t.Errorf("SelectedText() = %q, want %q", got, text)
	}
}

// Off, the default, nothing is marked and the zero-width ones take no column;
// switching drops what was measured and wrapped the other way.
func TestMarkInvisiblesOffAndSwitched(t *testing.T) {
	e := newTestEditor("a\u200Bb\u00A0c")
	e.SetGutterVisible(false)
	e.SetBounds(0, 0, 5, 3)
	e.SetWrapMode(true) // 4 columns of text
	e.Focus(true)
	s := tuikittest.NewScreen(5, 3)
	e.Draw(s)
	if text, marks := screenRow(s, 0, 5, theme.StyleEditorInvisible()); strings.Contains(text, "·") || marks != "....." {
		t.Errorf("off: drew %q marked %s", text, marks)
	}
	if w, rows := e.doc.maxDisplayWidth(), len(e.buildVisualLines(4)); w != 4 || rows != 1 {
		t.Errorf("off: width %d in %d rows, want 4 in 1", w, rows)
	}
	e.SetMarkInvisibles(true)
	if w, rows := e.doc.maxDisplayWidth(), len(e.buildVisualLines(4)); w != 5 || rows != 2 {
		t.Errorf("on: width %d in %d rows, want 5 in 2", w, rows)
	}
	if e.Text() != "a\u200Bb\u00A0c" {
		t.Errorf("Text() = %q, changed", e.Text())
	}
}

// The conversions agree with each other cluster by cluster, marks and tabs mixed
// with wide and joined text.
func TestMarkedColumnsRoundTrip(t *testing.T) {
	m := tabCols{tab: 3, marks: true}
	for _, text := range []string{"", "\u200B", "a\u200B\tb", "日\uFEFF👍🏽\u200Be\u0301\u00A0", "\u200B\u200B日", "x\u200By",
		"\x00\u202E日\u2069e\u0301\u00AD\u202F"} {
		line := []rune(text)
		col := 0
		for i := 0; i < len(line); {
			end, w := m.graphemeAt(line, i)
			if got := m.columnOfRune(line, i); got != col {
				t.Errorf("%q: columnOfRune(%d) = %d, want %d", text, i, got, col)
			}
			for c := col; c < col+w; c++ {
				if idx, start := m.clusterAtColumn(line, c); idx != i || start != col {
					t.Errorf("%q: clusterAtColumn(%d) = (%d, %d), want (%d, %d)", text, c, idx, start, i, col)
				}
			}
			i, col = end, col+w
		}
		if got := m.runesWidth(line); got != col {
			t.Errorf("%q: runesWidth = %d, want %d", text, got, col)
		}
	}
}
