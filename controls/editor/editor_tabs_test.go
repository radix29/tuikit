package editor

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/tuikittest"
)

type quotedKey struct{}

// quotedStep is whether a line starting in a '...' literal, or not, ends in one.
func quotedStep(line []rune, in bool) bool {
	for _, r := range line {
		if r == '\'' {
			in = !in
		}
	}
	return in
}

// quotedSpans is a DataSpans for a language of '...' literals, which may span
// lines, and nothing else.
func quotedSpans(doc *Document, row int) []LineSpan {
	in := LineStateAt(doc, quotedKey{}, row, false, quotedStep)
	line := doc.Line(row)
	var spans []LineSpan
	start := 0
	for i, r := range line {
		if r != '\'' {
			continue
		}
		if in {
			spans = append(spans, LineSpan{Start: start, Len: i - start})
		}
		in, start = !in, i
	}
	if in {
		spans = append(spans, LineSpan{Start: start, Len: len(line) - start})
	}
	return spans
}

func tabEditor(text string) *Editor {
	e := newTestEditor("")
	e.SetIndentWidth(4)
	e.SetTabExpansion(quotedSpans)
	e.SetText(text)
	return e
}

// With no SetTabExpansion the editor has no way to tell code from data, so what
// goes in comes out.
func TestTabsAreKeptByDefault(t *testing.T) {
	const text = "a\tb\n\t'c\td'\t"
	e := newTestEditor(text)
	if got := e.Text(); got != text {
		t.Errorf("SetText: Text() = %q, want %q", got, text)
	}
	e = newTestEditor("")
	e.Paste(text)
	if got := e.Text(); got != text {
		t.Errorf("Paste: Text() = %q, want %q", got, text)
	}
	b := NewLineBuffer(4)
	b.AppendText(text)
	e.SetLineBuffer(b)
	if got := e.Text(); got != text {
		t.Errorf("SetLineBuffer: Text() = %q, want %q", got, text)
	}
}

// Every way text gets in expands the tabs in code and keeps the ones in a
// literal, also where the literal began on an earlier line or before the text
// that was inserted.
func TestTabExpansionKeepsDataTabs(t *testing.T) {
	at := func(e *Editor, row, col int) { e.cursorRow, e.cursorCol = row, col }
	for _, tc := range []struct {
		name, text string
		do         func(e *Editor)
		want       string
		row, col   int // the caret afterwards
	}{
		{"SetText", "\ta 'b\tc'\td", func(*Editor) {}, "    a 'b\tc'    d", 0, 0},
		{"SetText, literal over lines", "'a\n\tb\n\t'\tc", func(*Editor) {}, "'a\n\tb\n\t'    c", 0, 0},
		{"Paste in code", "xy", func(e *Editor) { at(e, 0, 1); e.Paste("\t'\t'") }, "x    '\t'y", 0, 8},
		{"Paste in a literal", "'xy'", func(e *Editor) { at(e, 0, 2); e.Paste("\t") }, "'x\ty'", 0, 3},
		{"Paste lines in a literal", "'xy'", func(e *Editor) { at(e, 0, 2); e.Paste("\t1\n\t2'\t3") }, "'x\t1\n\t2'    3y'", 1, 8},
		{"Paste leaves the tabs around it", "'a\tb'", func(e *Editor) { at(e, 0, 0); e.Paste("'\t'\t") }, "'\t'    'a\tb'", 0, 7},
		{"block insert", "'a'\nb  ", func(e *Editor) {
			e.selecting, e.selBlock = true, true
			e.selAnchorRow, e.selAnchorCol = 0, 1
			at(e, 1, 1)
			e.Paste("\t")
		}, "'\ta'\nb      ", 1, 5},
		{"Replace All", "x 'x'", func(e *Editor) {
			e.SetSearch(SearchOptions{Query: "x", Replace: "\t."})
			e.ReplaceAll()
		}, "    . '\t.'", 0, 5},
		{"Replace All over lines", "x 'x'", func(e *Editor) {
			e.SetSearch(SearchOptions{Query: "x", Replace: "\n\t."})
			e.ReplaceAll()
		}, "\n    . '\n\t.'", 1, 5},
		{"ReplaceText", "x", func(e *Editor) { e.ReplaceText("\t'\t'") }, "    '\t'", 0, 0},
		{"ReplaceSelectedLines", "'a\nb\nc'", func(e *Editor) {
			e.selecting, e.selAnchorRow, e.selAnchorCol = true, 1, 0
			at(e, 1, 1)
			e.ReplaceSelectedLines("\tB")
		}, "'a\n\tB\nc'", 1, 2},
		{"PrependLines", "x", func(e *Editor) { e.PrependLines("\t'\t'", 0) }, "    '\t'\nx", 1, 0},
		{"SetLineBuffer", "x", func(e *Editor) {
			b := NewLineBuffer(4)
			b.AppendText("\t'\t'")
			e.SetLineBuffer(b)
		}, "    '\t'", 0, 0},
		{"completion", "ab", func(e *Editor) {
			e.SetCompletionProvider(func(CompletionRequest) ([]CompletionItem, int) {
				return []CompletionItem{{Text: "\t'\t'()", CursorOffset: -1}}, 0
			})
			at(e, 0, 2)
			e.HandleKey(tuikittest.Rune(' ', tcell.ModCtrl))
		}, "    '\t'()", 0, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := tabEditor(tc.text)
			before := e.Text()
			tc.do(e)
			if got := e.Text(); got != tc.want {
				t.Fatalf("Text() = %q, want %q", got, tc.want)
			}
			if e.cursorRow != tc.row || e.cursorCol != tc.col {
				t.Errorf("caret at (%d,%d), want (%d,%d)", e.cursorRow, e.cursorCol, tc.row, tc.col)
			}
			if len(e.undoStack) == 0 {
				return
			}
			e.Undo()
			if got := e.Text(); got != before {
				t.Errorf("after Undo: Text() = %q, want %q", got, before)
			}
			e.Redo()
			if got := e.Text(); got != tc.want {
				t.Errorf("after Redo: Text() = %q, want %q", got, tc.want)
			}
		})
	}
}

// Rewriting the lines with the same text, code tabs and all, changes nothing.
func TestReplaceTextWithTabsIsANoOpWhenEqual(t *testing.T) {
	const text = "\ta '\t'"
	e := tabEditor(text)
	v := e.doc.Version()
	if e.ReplaceText(text) || len(e.undoStack) != 0 || e.doc.Version() != v {
		t.Error("ReplaceText with the text loaded counted as a change")
	}
}

// A kept tab takes the indent width on screen, exactly as its expansion would:
// the same cells, caret and scrollbar width, wrapped or not.
func TestKeptTabDrawsAsItsExpansion(t *testing.T) {
	const w, h = 24, 6
	for _, wrap := range []bool{false, true} {
		for _, width := range []int{1, 3, 4} {
			frame := func(text string, col int) (string, int, int, int) {
				e := NewEditor(nil)
				e.SetIndentWidth(width)
				e.SetText(text)
				e.SetWrapMode(wrap)
				e.SetBounds(0, 0, w, h)
				e.Focus(true)
				e.cursorCol = col
				s := tuikittest.NewScreen(w, h)
				e.Draw(s)
				x, y := e.cursorScreenPos()
				out := ""
				for row := range h {
					for c := range w {
						str, _, _ := s.Get(c, row)
						out += str
					}
					out += "\n"
				}
				return out, x, y, e.doc.maxDisplayWidth()
			}
			spaces := ""
			for range width {
				spaces += " "
			}
			got, gx, gy, gw := frame("a\t日b\tc", 5)
			want, wx, wy, ww := frame("a"+spaces+"日b"+spaces+"c", 3+2*width)
			if got != want || gx != wx || gy != wy || gw != ww {
				t.Errorf("wrap %v, width %d: caret (%d,%d) width %d, want (%d,%d) %d\n%s\nwant\n%s",
					wrap, width, gx, gy, gw, wx, wy, ww, got, want)
			}
		}
	}
}

// Changing the indent width re-measures kept tabs, which it draws at that width.
func TestIndentWidthRemeasuresKeptTabs(t *testing.T) {
	e := newTestEditor("a\tb")
	e.SetIndentWidth(4)
	if got := e.doc.maxDisplayWidth(); got != 6 {
		t.Fatalf("width 4: maxDisplayWidth = %d, want 6", got)
	}
	e.SetIndentWidth(8)
	if got := e.doc.maxDisplayWidth(); got != 10 {
		t.Errorf("width 8: maxDisplayWidth = %d, want 10", got)
	}
	if got := e.Text(); got != "a\tb" {
		t.Errorf("Text() = %q, want it unchanged", got)
	}
}

// tabCols agrees with core on the text with its tabs written as spaces: a rune
// starts at the same column, and a column inside a tab belongs to that tab.
func TestTabColsMatchCoreOnExpandedText(t *testing.T) {
	tab := tabCols{tab: 3}
	for _, text := range []string{"", "\t", "a\tb", "\t\tx", "日\t👍🏽\té", "a\t", "e\u0301\t\u0301z"} {
		line := []rune(text)
		var flat []rune
		starts := make([]int, len(line)+1) // rune index in flat of each rune
		for i, r := range line {
			starts[i] = len(flat)
			if r == '\t' {
				flat = append(flat, ' ', ' ', ' ')
			} else {
				flat = append(flat, r)
			}
		}
		starts[len(line)] = len(flat)
		if text != "e\u0301\t\u0301z" { // there the mark joins the space, but no tab
			if got, want := tab.runesWidth(line), core.RunesWidth(flat); got != want {
				t.Errorf("%q: runesWidth = %d, want %d", text, got, want)
			}
			for i, at := range starts {
				if got, want := tab.columnOfRune(line, i), core.ColumnOfRune(flat, at); got != want {
					t.Errorf("%q: columnOfRune(%d) = %d, want %d", text, i, got, want)
				}
			}
		}
		w := tab.runesWidth(line)
		for col := range w + 3 {
			idx, start := tab.clusterAtColumn(line, col)
			if start > col || tab.columnOfRune(line, idx) != start {
				t.Errorf("%q: clusterAtColumn(%d) = (%d, %d), but that rune is at column %d",
					text, col, idx, start, tab.columnOfRune(line, idx))
			}
			if _, cw := tab.graphemeAt(line, idx); idx < len(line) && cw > 0 && col >= start+cw {
				t.Errorf("%q: clusterAtColumn(%d) = (%d, %d), %d wide, which ends before it", text, col, idx, start, cw)
			}
		}
	}
}
