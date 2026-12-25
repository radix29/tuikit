package editor

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
)

// pressEnter puts the cursor at row/col and sends a plain Enter.
func pressEnter(e *Editor, row, col int) {
	e.cursorRow, e.cursorCol = row, col
	e.HandleKey(tuikittest.Key(tcell.KeyEnter, tcell.ModNone))
}

func TestAutoIndentAtEndOfIndentedLine(t *testing.T) {
	e := newTestEditor("SELECT 1\n    AND x = 1")
	pressEnter(e, 1, len("    AND x = 1"))

	if got, want := e.Text(), "SELECT 1\n    AND x = 1\n    "; got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
	if r, c := e.CursorPos(); r != 2 || c != 4 {
		t.Fatalf("cursor = (%d,%d), want (2,4) — after the copied indent", r, c)
	}
}

func TestAutoIndentSplitsMidLineWithoutDoubleIndenting(t *testing.T) {
	e := newTestEditor("    AND x = 1")
	pressEnter(e, 0, len("    AND "))

	if got, want := e.Text(), "    AND \n    x = 1"; got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
	if r, c := e.CursorPos(); r != 1 || c != 4 {
		t.Fatalf("cursor = (%d,%d), want (1,4)", r, c)
	}
}

func TestAutoIndentInsideLeadingWhitespaceClampsToCursor(t *testing.T) {
	e := newTestEditor("    AND x = 1")
	pressEnter(e, 0, 2) // inside the 4-space indent

	if got, want := e.Text(), "  \n    AND x = 1"; got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
	if r, c := e.CursorPos(); r != 1 || c != 2 {
		t.Fatalf("cursor = (%d,%d), want (1,2) — only the indent left of the cursor is copied", r, c)
	}
}

func TestAutoIndentLeavesUnindentedLineAlone(t *testing.T) {
	e := newTestEditor("SELECT 1")
	pressEnter(e, 0, len("SELECT 1"))

	if got, want := e.Text(), "SELECT 1\n"; got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
	if r, c := e.CursorPos(); r != 1 || c != 0 {
		t.Fatalf("cursor = (%d,%d), want (1,0)", r, c)
	}
}

// TestAutoIndentCopiesKeptTabs: an editor that keeps tabs gets the line's own
// leading whitespace back, not one space per tab. The indent rule's levels are
// spaces after it, and one Ctrl+Z undoes the lot.
func TestAutoIndentCopiesKeptTabs(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		col        int
		levels     int
		want       string
	}{
		{"tabs", "\t\tfoo", 5, 0, "\t\tfoo\n\t\t"},
		{"mixed", "\t  \tfoo", 7, 0, "\t  \tfoo\n\t  \t"},
		{"split", "\tfoo bar", 5, 0, "\tfoo \n\tbar"},
		{"inside the indent", "\t\tfoo", 1, 0, "\t\n\t\tfoo"},
		{"extra level", "\tfoo", 4, 1, "\tfoo\n\t    "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor(tc.text)
			e.SetIndentRule(func(string) int { return tc.levels })
			pressEnter(e, 0, tc.col)
			if got := e.Text(); got != tc.want {
				t.Fatalf("Text() = %q, want %q", got, tc.want)
			}
			e.HandleKey(tuikittest.Key(tcell.KeyCtrlZ, tcell.ModNone))
			if got := e.Text(); got != tc.text {
				t.Fatalf("after Ctrl+Z: Text() = %q, want %q", got, tc.text)
			}
		})
	}
}

func TestAutoIndentAfterDeletingSelection(t *testing.T) {
	e := newTestEditor("    one\n    two")
	// Select from row 0 col 7 through row 1 col 7, then Enter.
	e.selecting = true
	e.selAnchorRow, e.selAnchorCol = 0, 7
	e.cursorRow, e.cursorCol = 1, 7
	e.HandleKey(tuikittest.Key(tcell.KeyEnter, tcell.ModNone))

	if got, want := e.Text(), "    one\n    "; got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
}

func TestAutoIndentIsOneUndoStep(t *testing.T) {
	const before = "SELECT 1\n    AND x = 1"
	e := newTestEditor(before)
	pressEnter(e, 1, len("    AND x = 1"))
	if e.Text() == before {
		t.Fatal("Enter did nothing")
	}

	e.HandleKey(tuikittest.Key(tcell.KeyCtrlZ, tcell.ModNone))
	if got := e.Text(); got != before {
		t.Fatalf("after one Ctrl+Z: Text() = %q, want %q", got, before)
	}
}

func TestPasteOfIndentedScriptDoesNotStaircase(t *testing.T) {
	e := newTestEditor("")
	script := "SELECT 1\n    FROM t\n        WHERE x = 1"
	e.Paste(script)

	if got := e.Text(); got != script {
		t.Fatalf("Text() = %q, want %q — auto-indent must live in the key handler, not insertNewline", got, script)
	}
}

func TestAutoIndentSkippedInBlockEditing(t *testing.T) {
	e := newTestEditor("    aaaa\n    bbbb")
	blockSelect(e, 0, 6, 1, 6)
	e.HandleKey(tuikittest.Key(tcell.KeyEnter, tcell.ModNone))

	if got, want := e.Text(), "    aa\naa\n    bbbb"; got != want {
		t.Fatalf("Text() = %q, want %q — the block path keeps its plain split", got, want)
	}
}

func TestSetIndentWidthDrivesTabIndentAndDedent(t *testing.T) {
	e := NewEditor(nil)
	e.SetIndentWidth(2)
	e.SetText("SELECT 1")
	if got := e.IndentWidth(); got != 2 {
		t.Fatalf("IndentWidth() = %d, want 2", got)
	}

	e.cursorRow, e.cursorCol = 0, 0
	e.HandleKey(tuikittest.Key(tcell.KeyTab, tcell.ModNone))
	if got, want := e.Text(), "  SELECT 1"; got != want {
		t.Fatalf("Tab: Text() = %q, want %q", got, want)
	}

	e.IndentLines()
	if got, want := e.Text(), "    SELECT 1"; got != want {
		t.Fatalf("IndentLines: Text() = %q, want %q", got, want)
	}

	e.DedentLines()
	if got, want := e.Text(), "  SELECT 1"; got != want {
		t.Fatalf("DedentLines: Text() = %q, want %q", got, want)
	}

	e.HandleKey(tuikittest.Key(tcell.KeyBacktab, tcell.ModNone))
	if got, want := e.Text(), "SELECT 1"; got != want {
		t.Fatalf("Shift+Tab: Text() = %q, want %q", got, want)
	}
}

func TestSetIndentWidthDrivesTabExpansion(t *testing.T) {
	e := NewEditor(nil)
	e.SetIndentWidth(2)
	e.SetTabExpansion(quotedSpans)
	e.SetText("\tSELECT 1")
	if got, want := e.Text(), "  SELECT 1"; got != want {
		t.Fatalf("SetText: Text() = %q, want %q", got, want)
	}
}

func TestAutoIndentCopiesWhateverIsThereRegardlessOfWidth(t *testing.T) {
	e := NewEditor(nil)
	e.SetIndentWidth(2)
	e.SetText("      deep") // 6 spaces, not a multiple of the width
	pressEnter(e, 0, len("      deep"))

	if got, want := e.Text(), "      deep\n      "; got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
}

func TestSetIndentWidthRejectsOutOfRange(t *testing.T) {
	e := NewEditor(nil)
	for _, n := range []int{0, -1, MaxIndentWidth + 1} {
		e.SetIndentWidth(n)
		if got := e.IndentWidth(); got != DefaultIndentWidth {
			t.Fatalf("SetIndentWidth(%d): IndentWidth() = %d, want the default %d", n, got, DefaultIndentWidth)
		}
	}
}

func TestSetDefaultIndentWidthSeedsNewEditors(t *testing.T) {
	t.Cleanup(func() { defaultIndentWidth = DefaultIndentWidth })

	SetDefaultIndentWidth(2)
	if got := NewEditor(nil).IndentWidth(); got != 2 {
		t.Fatalf("new editor IndentWidth() = %d, want 2", got)
	}
	SetDefaultIndentWidth(0)
	if got := NewEditor(nil).IndentWidth(); got != 2 {
		t.Fatalf("out-of-range SetDefaultIndentWidth changed the default: got %d, want 2", got)
	}
}

func TestAutoIndentAcceptsCompletionWithoutExtraIndent(t *testing.T) {
	e := newTestEditor("")
	e.SetCompletionProvider(testCompletionProvider("SELECT"))
	e.HandleKey(tuikittest.Key(tcell.KeyTab, tcell.ModNone)) // one indent level
	typeString(e, "SEL")
	if !e.OverlayActive() {
		t.Fatal("expected the completion popup open after typing \"SEL\"")
	}

	e.HandleKey(tuikittest.Key(tcell.KeyEnter, tcell.ModNone))
	if got, want := e.Text(), "    SELECT"; got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
	if got := e.Text(); strings.Contains(got, "\n") {
		t.Fatalf("Enter committed the completion but also split the line: Text() = %q", got)
	}
}

// TestIndentRuleGetsTheTrimmedLeftAndAddsLevels: Enter hands the rule the text
// left of the cursor with trailing blanks trimmed, and indents by the levels it
// returns times the indent width, on top of the copied indentation. An empty
// left side never reaches the rule, and a negative answer adds nothing.
func TestIndentRuleGetsTheTrimmedLeftAndAddsLevels(t *testing.T) {
	var asked []string
	levels := 2
	e := NewEditor(nil)
	e.SetIndentRule(func(left string) int { asked = append(asked, left); return levels })
	e.SetText("  open:   tail")
	pressEnter(e, 0, len("  open:   "))
	if got, want := e.Text(), "  open:   \n          tail"; got != want {
		t.Fatalf("Text() = %q, want %q (2 copied + 2 levels of 4)", got, want)
	}
	if len(asked) != 1 || asked[0] != "  open:" {
		t.Fatalf("rule asked %q, want [\"  open:\"]", asked)
	}

	asked = nil
	e.SetText("   ")
	pressEnter(e, 0, 3)
	if len(asked) != 0 {
		t.Errorf("rule asked %q for a blank left side, want no call", asked)
	}

	levels = -3
	e.SetText("x")
	pressEnter(e, 0, 1)
	if got, want := e.Text(), "x\n"; got != want {
		t.Errorf("negative levels: Text() = %q, want %q", got, want)
	}
}

func TestSmartIndentUsesTheConfiguredWidth(t *testing.T) {
	e := NewEditor(nil)
	e.SetIndentRule(func(string) int { return 1 })
	e.SetIndentWidth(2)
	e.SetText("  SELECT")
	pressEnter(e, 0, len("  SELECT"))

	if got, want := e.Text(), "  SELECT\n    "; got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
}

// Off by default: a plain multi-line text box has no indent rule.
func TestSmartIndentOffByDefault(t *testing.T) {
	e := newTestEditor("SELECT")
	pressEnter(e, 0, len("SELECT"))

	if got, want := e.Text(), "SELECT\n"; got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
}

func TestTabGoesToTheNextIndentStop(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		col        int
		want       string
		wantCol    int
	}{
		{"column 0", "ab", 0, "    ab", 4},
		{"column 2", "  ab", 2, "    ab", 4},
		{"on a stop", "    ab", 4, "        ab", 8},
		{"inside text", "abcde", 3, "abc de", 4},
		{"after wide runes", "漢字x", 2, "漢字    x", 6},
		{"after a wide rune", "漢x", 1, "漢  x", 3},
		{"after a kept tab", "\t x", 2, "\t    x", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor(tc.text)
			e.cursorCol = tc.col
			e.HandleKey(tuikittest.Key(tcell.KeyTab, tcell.ModNone))
			if e.Text() != tc.want || e.cursorCol != tc.wantCol {
				t.Fatalf("got %q, caret %d; want %q, caret %d", e.Text(), e.cursorCol, tc.want, tc.wantCol)
			}
			e.undo()
			if e.Text() != tc.text {
				t.Fatalf("undo left %q, want %q", e.Text(), tc.text)
			}
		})
	}
}

func TestTabOverASelectionGoesToTheStopAfterItsStart(t *testing.T) {
	e := newTestEditor("abcdefgh")
	e.SelectRange(0, 1, 0, 6)
	e.HandleKey(tuikittest.Key(tcell.KeyTab, tcell.ModNone))
	if got, want := e.Text(), "a   gh"; got != want {
		t.Fatalf("Text() = %q, want %q", got, want)
	}
}

func TestBlockTabGoesToTheNextIndentStop(t *testing.T) {
	e := newTestEditor("abcdef\nabcdef")
	blockSelect(e, 0, 1, 1, 3)
	for _, want := range []string{"a   def\na   def", "a       def\na       def"} {
		e.HandleKey(tuikittest.Key(tcell.KeyTab, tcell.ModNone))
		if got := e.Text(); got != want {
			t.Fatalf("Text() = %q, want %q", got, want)
		}
	}
	e.undo()
	e.undo()
	if got, want := e.Text(), "abcdef\nabcdef"; got != want {
		t.Fatalf("undo left %q, want %q", got, want)
	}
}

func TestIndentAndDedentSnapToIndentStops(t *testing.T) {
	for _, tc := range []struct{ name, text, indented, dedented string }{
		{"off a stop", "      a", "        a", "    a"},
		{"on a stop", "    a", "        a", "a"},
		{"not indented", "a", "    a", "a"},
		{"lines keep their alignment", "        a,\n      , b", "            a,\n          , b", "    a,\n  , b"},
		{"the first line decides", "  a\n    b", "    a\n      b", "a\n  b"},
		{"an unindented first line stays", "a\n      b", "    a\n          b", "a\n    b"},
		{"a blank first line does not decide", "\n  a\n  b", "\n    a\n    b", "\na\nb"},
		{"an empty line between stays empty", "a\n\nb", "    a\n\n    b", "a\n\nb"},
		{"empty lines at both ends stay empty", "\na\n", "\n    a\n", "\na\n"},
		{"only empty lines", "\n", "    \n    ", "\n"},
		{"nor does one of blanks", "   \n  a", "     \n    a", " \na"},
		{"only blanks", "      ", "        ", "    "},
		{"a kept tab", "\ta", "    \ta", "a"},
		{"a tab before spaces survives", "\t  a", "  \t  a", "\ta"},
		{"a tab wider than the step", "  \ta", "    \ta", "    a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, op := range []struct {
				name string
				do   func(*Editor)
				want string
			}{
				{"IndentLines", (*Editor).IndentLines, tc.indented},
				{"DedentLines", (*Editor).DedentLines, tc.dedented},
			} {
				e := newTestEditor(tc.text)
				e.SelectAll()
				op.do(e)
				if got := e.Text(); got != op.want {
					t.Errorf("%s = %q, want %q", op.name, got, op.want)
				}
				if got := e.SelectedText(); got != op.want {
					t.Errorf("%s left %q selected, want all of %q", op.name, got, op.want)
				}
				e.undo()
				if got := e.Text(); got != tc.text {
					t.Errorf("%s: undo left %q, want %q", op.name, got, tc.text)
				}
			}
		})
	}
}
