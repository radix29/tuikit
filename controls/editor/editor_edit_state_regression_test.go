package editor

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
)

// Redo puts the caret where the edit left it, and a second Undo back where the
// edit began, wherever the user had moved before the first Undo.
func TestEditorRedoReturnsToTheEdit(t *testing.T) {
	for name, edit := range map[string]func(e *Editor){
		"typing": func(e *Editor) { typeString(e, "q") },
		"enter":  func(e *Editor) { press(e, tcell.KeyEnter, tcell.ModNone) },
		"paste":  func(e *Editor) { e.Paste("one\ntwo") },
		"replace": func(e *Editor) {
			if err := e.SetSearch(SearchOptions{Query: "b", Replace: "zz"}); err != nil {
				t.Fatal(err)
			}
			e.FindNext(1)
			e.cursorRow, e.cursorCol, e.selAnchorRow, e.selAnchorCol = 0, 2, 0, 1
			if !e.ReplaceCurrent() {
				t.Fatal("nothing replaced")
			}
			e.GoToLine(0)
			e.cursorCol = 3
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := stateEditor(strings.Repeat("abc\n", 50))
			e.cursorCol = 1
			edit(e)
			row, col := e.CursorPos()
			press(e, tcell.KeyEnd, tcell.ModCtrl)
			e.Undo()
			e.Redo()
			if r, c := e.CursorPos(); r != row || c != col {
				t.Errorf("after Redo the caret is at %d,%d, want %d,%d", r, c, row, col)
			}
			press(e, tcell.KeyEnd, tcell.ModCtrl)
			e.Undo()
			if r, _ := e.CursorPos(); r != 0 {
				t.Errorf("after the second Undo the caret is on row %d, want 0", r)
			}
		})
	}
}

// Escape dismisses the popup for one token: deleting it, or leaving its row and
// coming back, ends that.
func TestEditorCompletionSuppressionEndsWithItsToken(t *testing.T) {
	for name, leave := range map[string]func(e *Editor){
		"deleted": func(e *Editor) {
			press(e, tcell.KeyBackspace2, tcell.ModNone)
			press(e, tcell.KeyBackspace2, tcell.ModNone)
		},
		"left the row": func(e *Editor) {
			press(e, tcell.KeyDown, tcell.ModNone)
			press(e, tcell.KeyUp, tcell.ModNone)
			press(e, tcell.KeyEnd, tcell.ModNone)
		},
	} {
		e := newTestEditor("\nx")
		e.SetCompletionProvider(func(CompletionRequest) ([]CompletionItem, int) {
			return []CompletionItem{{Text: "Customers", Label: "Customers"}}, 0
		})
		typeString(e, "Cu")
		press(e, tcell.KeyEscape, tcell.ModNone)
		leave(e)
		typeString(e, "C")
		if !e.OverlayActive() {
			t.Errorf("%s: the popup stayed suppressed", name)
		}
	}
}

// Column editing over several rows offers no completion: a commit rewrote the
// word on the cursor's row only.
func TestEditorCompletionOffInMultiRowBlock(t *testing.T) {
	e := newTestEditor("a\nb\nc")
	e.SetCompletionProvider(testCompletionProvider("select", "set"))
	press(e, tcell.KeyDown, tcell.ModAlt|tcell.ModShift)
	press(e, tcell.KeyDown, tcell.ModAlt|tcell.ModShift)
	typeString(e, "s")
	if e.OverlayActive() {
		t.Error("typing into a block opened the popup")
	}
	e.HandleKey(tuikittest.Rune(' ', tcell.ModCtrl))
	if e.OverlayActive() {
		t.Error("Ctrl+Space in a block opened the popup")
	}
	if got := e.Text(); got != "sa\nsb\nsc" {
		t.Errorf("Text() = %q", got)
	}
}

func TestEditorShiftEnterClosesCompletion(t *testing.T) {
	e := newTestEditor("")
	e.SetCompletionProvider(func(CompletionRequest) ([]CompletionItem, int) {
		return []CompletionItem{{Text: "select", Label: "select"}}, 0
	})
	typeString(e, "se")
	press(e, tcell.KeyEnter, tcell.ModShift)
	if e.OverlayActive() || e.Text() != "se\n" {
		t.Errorf("popup open = %v, text %q", e.OverlayActive(), e.Text())
	}
}

// A host reads the selection to run it, not only to copy it: that must not turn
// a block still on the clipboard into plain lines.
func TestEditorBlockPasteSurvivesReadingAnotherSelection(t *testing.T) {
	e := newTestEditor("ab\ncd\nlinear")
	press(e, tcell.KeyDown, tcell.ModAlt|tcell.ModShift)
	press(e, tcell.KeyRight, tcell.ModAlt|tcell.ModShift)
	clip := e.SelectedText()
	if clip != "a\nc" {
		t.Fatalf("setup: block copy %q", clip)
	}
	e.SelectRange(2, 0, 2, 6)
	_ = e.SelectedText()
	e.GoToLine(0)
	e.Paste(clip)
	if got := e.Text(); got != "aab\nccd\nlinear" {
		t.Errorf("Text() = %q, want the block pasted as a column", got)
	}

	// The same text copied as plain lines pastes as lines.
	e.SetText("a\nc")
	e.SelectAll()
	clip = e.SelectedText()
	e.GoToLine(0)
	e.Paste(clip)
	if got := e.Text(); got != "a\nca\nc" {
		t.Errorf("Text() = %q, want lines", got)
	}
}

// SelectionText returns what SelectedText does and leaves the column mark alone:
// reading another block does not take it, reading the same text as plain lines
// does not clear it, and reading a block does not set it.
func TestEditorSelectionTextLeavesTheColumnMark(t *testing.T) {
	block := tcell.ModAlt | tcell.ModShift
	e := newTestEditor("ab\ncd\na\nc")
	press(e, tcell.KeyDown, block)
	press(e, tcell.KeyRight, block)
	if got := e.SelectionText(); got != "a\nc" || blockClip != "" {
		t.Fatalf("SelectionText() = %q, mark %q; want the block, unmarked", got, blockClip)
	}
	clip := e.SelectedText()

	e.GoToLine(0)
	press(e, tcell.KeyRight, 0)
	press(e, tcell.KeyDown, block)
	press(e, tcell.KeyRight, block)
	if got := e.SelectionText(); got != "b\nd" {
		t.Fatalf("SelectionText() = %q, want the second block", got)
	}
	e.SelectRange(2, 0, 3, 1)
	if got := e.SelectionText(); got != clip {
		t.Fatalf("SelectionText() = %q, want %q", got, clip)
	}
	e.GoToLine(0)
	e.Paste(clip)
	if got := e.Text(); got != "aab\nccd\na\nc" {
		t.Errorf("Text() = %q, want the first block pasted as a column", got)
	}
}

// A block copied in one editor pastes as a block in another (two query tabs),
// and a plain copy of the same text made in any editor since pastes as lines.
func TestEditorBlockCopyPastesAsBlockInAnotherEditor(t *testing.T) {
	// All built before the copy: newTestEditor forgets it.
	src, dst, plain := newTestEditor("ab\ncd"), newTestEditor("12\n34"), newTestEditor("a\nc")
	press(src, tcell.KeyDown, tcell.ModAlt|tcell.ModShift)
	press(src, tcell.KeyRight, tcell.ModAlt|tcell.ModShift)
	clip := src.SelectedText()
	if clip != "a\nc" {
		t.Fatalf("setup: block copy %q", clip)
	}
	dst.Paste(clip)
	if got := dst.Text(); got != "a12\nc34" {
		t.Errorf("Text() = %q, want the block pasted as a column", got)
	}

	plain.SelectAll()
	dst.SetText("12\n34")
	dst.Paste(plain.SelectedText())
	if got := dst.Text(); got != "a\nc12\n34" {
		t.Errorf("Text() = %q, want lines", got)
	}
}

// A single line pasted into a multi-row block goes into every row, replacing the
// block's contents and padding short rows, as one undo step; the block stays
// armed, so typing carries on after it.
func TestEditorSingleLinePasteFillsBlockRows(t *testing.T) {
	for _, tc := range []struct {
		name, text, want string
		right            int // columns the block is widened by
	}{
		{"zero-width", "ab\ncd\nef", "XY!ab\nXY!cd\nXY!ef", 0},
		{"over a selection", "ab\ncd\nef", "XY!b\nXY!d\nXY!f", 1},
		{"own one-row block copy", "XYab\ncd\nef", "XY!XYab\nXY!cd\nXY!ef", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor(tc.text)
			if tc.name == "own one-row block copy" {
				blockClip = "XY"
			}
			press(e, tcell.KeyDown, tcell.ModAlt|tcell.ModShift)
			press(e, tcell.KeyDown, tcell.ModAlt|tcell.ModShift)
			for range tc.right {
				press(e, tcell.KeyRight, tcell.ModAlt|tcell.ModShift)
			}
			e.Paste("XY")
			typeString(e, "!")
			if got := e.Text(); got != tc.want {
				t.Fatalf("Text() = %q, want %q", got, tc.want)
			}
			e.Undo()
			e.Undo()
			if got := e.Text(); got != tc.text {
				t.Errorf("after undo Text() = %q, want %q", got, tc.text)
			}
		})
	}

	// A row ending left of the column is padded to it.
	e := newTestEditor("abcd\nx\nefgh")
	e.selecting, e.selBlock = true, true
	e.selAnchorRow, e.selAnchorCol, e.cursorRow, e.cursorCol = 0, 3, 2, 3
	e.Paste("-")
	if got := e.Text(); got != "abc-d\nx  -\nefg-h" {
		t.Errorf("Text() = %q", got)
	}

	// Several lines still go in as text, not once per row.
	e = newTestEditor("ab\ncd")
	press(e, tcell.KeyDown, tcell.ModAlt|tcell.ModShift)
	e.Paste("1\n2")
	if got := e.Text(); got != "1\n2ab\ncd" {
		t.Errorf("multi-line paste: Text() = %q", got)
	}
}
