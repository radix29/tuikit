package editor

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
)

// Enter leaves no trailing blanks behind and pushes none ahead of the text it
// moves down, except where they are data or the rest of an indent.
func TestEnterTrimsBlanksAtTheBreak(t *testing.T) {
	for _, tt := range []struct {
		name, text string // ‸ is the caret
		data       DataSpans
		enters     int
		want       string
	}{
		{"twice", "    a‸", quotedSpans, 2, "    a\n\n    ‸"},
		{"before a blank", "    a,‸ b", quotedSpans, 1, "    a,\n    ‸b"},
		{"before trailing blanks", "a‸   ", quotedSpans, 1, "a\n‸"},
		{"at column 0 of an indented line", "‸    a", quotedSpans, 1, "\n‸    a"},
		{"inside an indent", "  ‸  a", quotedSpans, 1, "\n  ‸  a"},
		{"end of an indent", "    ‸a", quotedSpans, 1, "\n    ‸a"},
		{"in a literal", "x'a‸ b'", quotedSpans, 1, "x'a\n‸ b'"},
		{"blank line of a literal", "'a\n    ‸\n'", quotedSpans, 1, "'a\n    \n    ‸\n'"},
		{"after a literal", "'a'‸ b", quotedSpans, 1, "'a'\n‸b"},
		{"no language", "    ‸", nil, 1, "    \n    ‸"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before, after, _ := strings.Cut(tt.text, "‸")
			e := newTestEditor(before + after)
			e.SetTabExpansion(tt.data)
			row := strings.Count(before, "\n")
			e.SelectRange(row, 0, row, len([]rune(before[strings.LastIndex(before, "\n")+1:])))
			e.ClearSelection()
			for range tt.enters {
				press(e, tcell.KeyEnter, tcell.ModNone)
			}
			full := e.Text()
			e.pushUndoLocal()
			e.insertRune('‸')
			if got := e.Text(); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			e.Undo()
			if e.Text() != full {
				t.Fatal("the marker did not come out")
			}
			for range tt.enters {
				e.Undo()
			}
			if got := e.Text(); got != before+after {
				t.Fatalf("undo left %q", got)
			}
		})
	}
}

// Deleting or cutting a line keeps the caret's column, in display columns.
func TestDeleteLinesKeepsTheColumn(t *testing.T) {
	for _, tt := range []struct {
		text             string
		row, col         int
		wantRow, wantCol int
	}{
		{"abcdef\nghijkl\nmn", 0, 4, 0, 4},
		{"abcdef\nghijkl\nmn", 1, 4, 1, 2}, // a shorter line below
		{"abcdef\nghijkl", 1, 3, 0, 3},     // the last line
		{"abcdef\n界界界", 0, 4, 0, 2},
		{"abc", 0, 2, 0, 0},
	} {
		for _, cut := range []bool{false, true} {
			e := newTestEditor(tt.text)
			e.SelectRange(tt.row, tt.col, tt.row, tt.col)
			if cut {
				e.CutLine()
			} else {
				e.DeleteLines()
			}
			if e.cursorRow != tt.wantRow || e.cursorCol != tt.wantCol {
				t.Errorf("%q from %d:%d, cut %v: caret %d:%d, want %d:%d", tt.text, tt.row, tt.col, cut,
					e.cursorRow, e.cursorCol, tt.wantRow, tt.wantCol)
			}
		}
	}
}

// A host opening a pane below shrinks the editor: the caret must not end up
// under it, and a view scrolled off the caret must not jump to it.
func TestShrinkingTheHeightKeepsTheCaretInView(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		for _, focused := range []bool{false, true} {
			e := newTestEditor(strings.Repeat("aaaa bbbb cccc dddd\n", 60))
			e.SetWrapMode(wrap)
			e.Focus(focused)
			e.SetBounds(0, 0, 18, 40)
			e.GoToLine(15)
			e.SetBounds(0, 0, 18, 10)
			if !e.caretRowInView() {
				t.Errorf("wrap %v, focused %v: caret hidden, scroll %d", wrap, focused, e.scrollRow)
			}
			top := e.scrollRow
			e.SetBounds(0, 0, 18, 40)
			if e.scrollRow != top {
				t.Errorf("wrap %v: growing back moved the view from %d to %d", wrap, top, e.scrollRow)
			}

			e.scrollRow = 45
			if e.caretRowInView() {
				t.Fatal("the caret is still in view; the case tests nothing")
			}
			e.SetBounds(0, 0, 18, 10)
			if e.scrollRow != 45 {
				t.Errorf("wrap %v: a view scrolled off the caret jumped to %d", wrap, e.scrollRow)
			}
		}
	}
}

func TestSetWordRuneAppliesToDoubleClickAndWordAtCursor(t *testing.T) {
	e := newTestEditor("x = @id+1")
	if e.selectWordAt(0, 5); e.SelectionText() != "id" {
		t.Errorf("default: double-click took %q", e.SelectionText())
	}
	e.SetWordRune(func(r rune) bool { return r == '@' || r >= 'a' && r <= 'z' })
	for _, col := range []int{4, 5} {
		if e.selectWordAt(0, col); e.SelectionText() != "@id" {
			t.Errorf("double-click at %d took %q, want @id", col, e.SelectionText())
		}
		e.SelectRange(0, col, 0, col)
		if got := e.WordAtCursor(); got != "@id" {
			t.Errorf("WordAtCursor at %d = %q, want @id", col, got)
		}
	}
	press(e, tcell.KeyHome, tcell.ModNone)
	press(e, tcell.KeyRight, tcell.ModCtrl)
	press(e, tcell.KeyRight, tcell.ModCtrl)
	press(e, tcell.KeyRight, tcell.ModCtrl)
	if e.cursorCol != 5 {
		t.Errorf("Ctrl+Right stopped at %d, want 5: word motion keeps core's rule", e.cursorCol)
	}
}

func TestReplaceAllInsertsAtPositions(t *testing.T) {
	for _, tt := range []struct {
		name, query, repl, text, want string
		n                             int
		scope                         []int // SelectRange arguments
	}{
		{"line starts", "^", "-- ", "a\n\nb", "-- a\n-- \n-- b", 3, nil},
		{"line ends", "$", ",", "é\n\nb", "é,\n,\nb,", 3, nil},
		{"word edges", `\b`, "|", "ab c", "|ab| |c|", 4, nil},
		{"a line break", "$", `\n`, "a\nb", "a\n\nb\n", 2, nil},
		{"nothing to insert", "^", "", "a\nb", "a\nb", 0, nil},
		{"whole lines selected", "^", "x", "a\nb\nc", "xa\nxb\nc", 2, []int{0, 0, 2, 0}},
		{"part lines selected", "^", "x", "aa\nbb\ncc", "aa\nxbb\nxcc", 2, []int{0, 1, 2, 1}},
		{"not a position alone", "x*", "y", "ab", "ab", 0, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEditor(tt.text)
			if s := tt.scope; s != nil {
				e.SelectRange(s[0], s[1], s[2], s[3])
			}
			setSearch(t, e, SearchOptions{Query: tt.query, Replace: tt.repl, Regexp: true, InSelection: tt.scope != nil})
			if e.FindNext(1) {
				t.Error("Find stopped at a zero-width match")
			}
			if n := e.ReplaceAll(); n != tt.n || e.Text() != tt.want {
				t.Fatalf("replaced %d: %q, want %d: %q", n, e.Text(), tt.n, tt.want)
			}
			e.Undo()
			if e.Text() != tt.text {
				t.Fatalf("undo left %q", e.Text())
			}
		})
	}
}

func TestSearchWrapped(t *testing.T) {
	e := newTestEditor("a b a")
	setSearch(t, e, SearchOptions{Query: "a"})
	for i, tt := range []struct {
		dir  int
		want bool
	}{{1, false}, {1, false}, {1, true}, {-1, true}, {-1, false}} {
		e.FindNext(tt.dir)
		if got := e.SearchWrapped(); got != tt.want {
			t.Errorf("step %d (dir %d): wrapped = %v, want %v", i, tt.dir, got, tt.want)
		}
	}
	e.FindNext(-1)
	if e.FindAtCursor(); e.SearchWrapped() {
		t.Error("FindAtCursor on the match under the caret reports a wrap")
	}
}
