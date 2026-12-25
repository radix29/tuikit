package editor

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/theme"
	"github.com/radix29/tuikit/tuikittest"
)

// Commenting whole selected lines keeps the new prefix inside the selection: a
// host that runs the selection (goSSMS's F5) otherwise ran the first line, its
// "-- " left out.
func TestToggleLineCommentsKeepsPrefixSelected(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		text                   string
		ar, ac, cr, cc         int
		commented, uncommented string
	}{
		{"whole lines", "DELETE a\nDELETE b\nx", 0, 0, 2, 0, "-- DELETE a\n-- DELETE b\n", "DELETE a\nDELETE b\n"},
		{"backwards", "DELETE a\nDELETE b\nx", 2, 0, 0, 0, "-- DELETE a\n-- DELETE b\n", "DELETE a\nDELETE b\n"},
		{"from the text of an indented line", "  DELETE a", 0, 2, 0, 10, "-- DELETE a", "DELETE a"},
		{"from inside the indentation", "    DELETE a", 0, 1, 0, 12, "   -- DELETE a", "   DELETE a"},
		{"from inside the text", "DELETE a", 0, 3, 0, 8, "ETE a", "ETE a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor(tc.text)
			e.SetLineComment("--")
			e.SelectRange(tc.ar, tc.ac, tc.cr, tc.cc)
			e.ToggleLineComments()
			if got := e.SelectedText(); got != tc.commented {
				t.Errorf("after commenting selected %q, want %q", got, tc.commented)
			}
			e.ToggleLineComments()
			if got := e.SelectedText(); got != tc.uncommented {
				t.Errorf("after uncommenting selected %q, want %q", got, tc.uncommented)
			}
		})
	}
}

// With nothing selected the caret stays on its character, and a click's armed
// anchor goes with it rather than opening a selection.
func TestToggleLineCommentsCaretStaysOnItsText(t *testing.T) {
	for _, tc := range []struct{ col, commented, uncommented int }{
		{0, 0, 0}, {1, 1, 1}, {2, 5, 2}, {4, 7, 4},
	} {
		e := newTestEditor("  SELECT 1")
		e.SetLineComment("--")
		e.selecting = true
		e.cursorCol, e.selAnchorCol = tc.col, tc.col
		e.ToggleLineComments()
		if e.cursorCol != tc.commented || e.HasSelection() {
			t.Errorf("caret %d: commented to %d (selection %v), want %d", tc.col, e.cursorCol, e.HasSelection(), tc.commented)
		}
		e.ToggleLineComments()
		if e.cursorCol != tc.uncommented || e.HasSelection() {
			t.Errorf("caret %d: uncommented to %d (selection %v), want %d", tc.col, e.cursorCol, e.HasSelection(), tc.uncommented)
		}
	}
}

// Blank lines neither count towards whether a selection is already commented nor
// get a prefix: one between two commented lines had Ctrl+/ comment them again. A
// selection of nothing but blank lines is commented all the same.
func TestToggleLineCommentsIgnoresBlankLines(t *testing.T) {
	for _, tc := range []struct{ name, text, once, twice string }{
		{"commented", "-- a\n\n-- b", "a\n\nb", "-- a\n\n-- b"},
		{"uncommented", "a\n\nb", "-- a\n\n-- b", "a\n\nb"},
		{"whitespace only", "-- a\n   \n-- b", "a\n   \nb", "-- a\n   \n-- b"},
		{"mixed", "-- a\n\nb", "-- -- a\n\n-- b", "-- a\n\nb"},
		{"blank first and last", "\n-- a\n", "\na\n", "\n-- a\n"},
		{"one blank line", "", "-- ", ""},
		{"all blank", "\n  ", "-- \n  -- ", "\n  "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor(tc.text)
			e.SetLineComment("--")
			e.SelectAll()
			e.ToggleLineComments()
			if got := e.Text(); got != tc.once {
				t.Errorf("toggled once = %q, want %q", got, tc.once)
			}
			e.SelectAll()
			e.ToggleLineComments()
			if got := e.Text(); got != tc.twice {
				t.Errorf("toggled twice = %q, want %q", got, tc.twice)
			}
		})
	}
}

// A selected line whose end is scrolled off to the left shows no selected cell:
// its line break was drawn at the left edge of the view.
func TestScrolledPastLineEndDrawsNoSelectedCell(t *testing.T) {
	e := newTestEditor("ab\n0123456789012345678901234567890123456789\nab")
	e.SetGutterVisible(false)
	e.SetBounds(0, 0, 20, 5)
	e.SelectRange(0, 0, 2, 0)
	sel := theme.StyleSelected().GetBackground()
	for _, tc := range []struct {
		scroll int
		cells  int // selected cells on row 0
	}{{0, 3}, {1, 2}, {2, 1}, {3, 0}, {10, 0}} {
		e.scrollCol = tc.scroll
		s := tuikittest.NewScreen(20, 5)
		e.Draw(s)
		n := 0
		for x := range 20 {
			if _, st, _ := s.Get(x, 0); st.GetBackground() == sel {
				n++
			}
		}
		if n != tc.cells {
			t.Errorf("scrollCol %d: %d selected cells on the short line, want %d", tc.scroll, n, tc.cells)
		}
	}
}

// A block copy is still a block when the clipboard hands its line endings back
// as CRLF or CR.
func TestBlockPasteRecognisesOtherLineEndings(t *testing.T) {
	for _, clip := range []string{"ab\nef", "ab\r\nef", "ab\ref"} {
		e := newTestEditor("abcd\nefgh")
		e.selecting, e.selBlock = true, true
		e.selAnchorRow, e.selAnchorCol, e.cursorRow, e.cursorCol = 0, 0, 1, 2
		if got := e.SelectedText(); got != "ab\nef" {
			t.Fatalf("block text %q", got)
		}
		e.ClearSelection()
		e.cursorRow, e.cursorCol = 0, 4
		e.Paste(clip)
		if got := e.Text(); got != "abcdab\nefghef" {
			t.Errorf("Paste(%q) = %q, want a block", clip, got)
		}
		e.Undo()
		if got := e.Text(); got != "abcd\nefgh" {
			t.Errorf("Paste(%q) undone = %q", clip, got)
		}
	}
}

// Select All moves the caret off the word being completed, so the popup closes:
// left open it re-anchored at the document's end, for Enter to commit there.
func TestSelectAllClosesCompletion(t *testing.T) {
	for name, selectAll := range map[string]func(*Editor){
		"key":  func(e *Editor) { e.HandleKey(tcell.NewEventKey(tcell.KeyCtrlA, "", tcell.ModCtrl)) },
		"menu": (*Editor).SelectAll,
	} {
		e := newTestEditor("\nsel")
		e.SetCompletionProvider(func(CompletionRequest) ([]CompletionItem, int) {
			return []CompletionItem{{Text: "select", Label: "select"}}, 0
		})
		e.HandleKey(tcell.NewEventKey(tcell.KeyRune, "s", tcell.ModNone))
		if !e.OverlayActive() {
			t.Fatal("popup did not open")
		}
		selectAll(e)
		if e.OverlayActive() || e.SelectedText() != "s\nsel" {
			t.Errorf("%s: popup open %v, selected %q", name, e.OverlayActive(), e.SelectedText())
		}
	}
}

// Tab over whole selected lines keeps the first line's new indent selected:
// shifted past it, Ctrl+X left the spaces behind and the paste put line 1 back
// unindented.
func TestIndentLinesKeepsIndentSelected(t *testing.T) {
	const text = "a\nb\nc"
	for _, tc := range []struct {
		name                   string
		anchorRow, row         int
		anchorCol, col         int
		wantSelected, afterCut string
	}{
		{"forwards", 0, 2, 0, 0, "    a\n    b\n", "c"},
		{"backwards", 2, 0, 0, 0, "    a\n    b\n", "c"},
		{"from inside the text", 0, 1, 1, 1, "\n    b", "    a\nc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor(text)
			e.SelectRange(tc.anchorRow, tc.anchorCol, tc.row, tc.col)
			e.HandleKey(tuikittest.Key(tcell.KeyTab, tcell.ModNone))
			if got, want := e.Text(), "    a\n    b\nc"; got != want {
				t.Fatalf("text = %q, want %q", got, want)
			}
			if got := e.SelectedText(); got != tc.wantSelected {
				t.Fatalf("SelectedText() = %q, want %q", got, tc.wantSelected)
			}
			e.Cut()
			if got := e.Text(); got != tc.afterCut {
				t.Fatalf("after cut text = %q, want %q", got, tc.afterCut)
			}
		})
	}
}

// With nothing selected, the caret moves with its character, at column 0 too.
func TestIndentLinesCaretStaysOnItsText(t *testing.T) {
	for _, col := range []int{0, 1} {
		e := newTestEditor("ab")
		e.cursorCol = col
		e.IndentLines()
		if e.cursorCol != col+4 {
			t.Errorf("caret at %d moved to %d, want %d", col, e.cursorCol, col+4)
		}
	}
}
