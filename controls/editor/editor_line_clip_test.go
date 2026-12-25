package editor

import "testing"

// A copied or cut line goes back in as a line, above the caret's, which stays
// on its text; a cut and a paste are one undo step each.
func TestEditorLineCopyAndCut(t *testing.T) {
	for _, tc := range []struct {
		name, text       string
		row, col         int
		clip, cut, paste string // paste: the copy pasted at row, col
	}{
		{"middle", "aa\nbbb\ncc", 1, 2, "bbb\n", "aa\ncc", "aa\nbbb\nbbb\ncc"},
		{"last", "aa\nbbb", 1, 0, "bbb\n", "aa", "aa\nbbb\nbbb"},
		{"only", "aa", 0, 1, "aa\n", "", "aa\naa"},
		{"blank", "aa\n\ncc", 1, 0, "\n", "aa\ncc", "aa\n\n\ncc"},
		{"empty document", "", 0, 0, "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor(tc.text)
			e.SelectRange(tc.row, tc.col, tc.row, tc.col)
			if got := e.CopyLine(); got != tc.clip || e.Text() != tc.text || e.HasSelection() {
				t.Fatalf("CopyLine() = %q, text %q; want %q and nothing changed", got, e.Text(), tc.clip)
			}
			e.Paste(tc.clip)
			if got := e.Text(); got != tc.paste {
				t.Errorf("pasted: %q, want %q", got, tc.paste)
			}
			if row, col := e.CursorPos(); tc.clip != "" && (row != tc.row+1 || col != tc.col) {
				t.Errorf("caret %d,%d after the paste, want %d,%d", row, col, tc.row+1, tc.col)
			}
			e.Undo()
			if got := e.Text(); got != tc.text {
				t.Errorf("paste undone: %q, want %q", got, tc.text)
			}
			if got := e.CutLine(); got != tc.clip || e.Text() != tc.cut {
				t.Errorf("CutLine() = %q, text %q; want %q, %q", got, e.Text(), tc.clip, tc.cut)
			}
			e.Undo()
			if got := e.Text(); got != tc.text {
				t.Errorf("cut undone: %q, want %q", got, tc.text)
			}
		})
	}
}

// Read-only text gives its line up to a copy, never to a cut.
func TestEditorReadOnlyLineCopy(t *testing.T) {
	e := newTestEditor("aa\nbb")
	e.SetReadOnly(true)
	if got := e.CutLine(); got != "" || e.Text() != "aa\nbb" {
		t.Errorf("CutLine() = %q, text %q", got, e.Text())
	}
	if got := e.CopyLine(); got != "aa\n" {
		t.Errorf("CopyLine() = %q", got)
	}
}

// Only a line copy pastes above: the same text copied as a selection goes in at
// the caret, and a line pasted over a selection replaces it.
func TestEditorLinePasteOnlyAfterALineCopy(t *testing.T) {
	e := newTestEditor("aa\nbb")
	clip := e.CopyLine()
	e.SelectRange(0, 0, 1, 0)
	if got := e.SelectedText(); got != clip {
		t.Fatalf("setup: selection %q, want %q", got, clip)
	}
	e.SelectRange(1, 1, 1, 1)
	e.Paste(clip)
	if got := e.Text(); got != "aa\nbaa\nb" {
		t.Errorf("selection copy: %q, want it at the caret", got)
	}

	e = newTestEditor("aa\nbb")
	clip = e.CopyLine()
	e.SelectRange(1, 0, 1, 1)
	e.Paste(clip)
	if got := e.Text(); got != "aa\naa\nb" {
		t.Errorf("over a selection: %q", got)
	}

	// The clipboard may hand it back with CRLF, and to another editor.
	src, dst := newTestEditor("aa"), newTestEditor("12\n34")
	src.CopyLine()
	dst.SelectRange(1, 1, 1, 1)
	dst.Paste("aa\r\n")
	if got := dst.Text(); got != "12\naa\n34" {
		t.Errorf("CRLF, another editor: %q", got)
	}
}

// A block copy of the same text as the line copied before it is still a block,
// and a line copied after a block of the same text is a line.
func TestEditorLineAndBlockCopyMarks(t *testing.T) {
	e := newTestEditor("a\n\nxy")
	line := e.CopyLine()
	e.selecting, e.selBlock = true, true
	e.selAnchorRow, e.selAnchorCol = 0, 1
	e.cursorRow, e.cursorCol = 1, 0
	if got := e.SelectedText(); got != line {
		t.Fatalf("setup: block %q, want %q", got, line)
	}
	if lineClip != "" || blockClip != line {
		t.Errorf("after a block copy: lineClip %q, blockClip %q", lineClip, blockClip)
	}
	e.SelectRange(0, 0, 0, 0)
	e.CopyLine()
	if lineClip != line || blockClip != "" {
		t.Errorf("after a line copy: lineClip %q, blockClip %q", lineClip, blockClip)
	}
}
