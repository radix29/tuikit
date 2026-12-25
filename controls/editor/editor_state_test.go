package editor

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
)

// Regressions in the state an edit leaves behind it: the undo history, the goal
// column, the selection anchor a click arms.

func stateEditor(text string) *Editor {
	e := newTestEditor(text)
	e.SetGutterVisible(false)
	e.SetBounds(0, 0, 40, 10)
	return e
}

func press(e *Editor, k tcell.Key, mod tcell.ModMask) bool {
	return e.HandleKey(tuikittest.Key(k, mod))
}

// A key that changes nothing must leave both stacks alone: it used to push an
// empty undo step and drop everything redoable.
func TestNoOpEditKeepsHistory(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(*Editor)
	}{
		{"backspace at the start", func(e *Editor) { press(e, tcell.KeyBackspace, tcell.ModNone) }},
		{"ctrl+backspace at the start", func(e *Editor) { press(e, tcell.KeyBackspace, tcell.ModCtrl) }},
		{"delete at the end", func(e *Editor) {
			press(e, tcell.KeyEnd, tcell.ModCtrl)
			press(e, tcell.KeyDelete, tcell.ModNone)
		}},
		{"dedent with no indent", func(e *Editor) { e.DedentLines() }},
		{"lowercase of lowercase", func(e *Editor) { e.SelectAll(); e.LowercaseSelection() }},
		{"cut of a zero-width block", func(e *Editor) {
			press(e, tcell.KeyDown, tcell.ModAlt|tcell.ModShift)
			e.Cut()
		}},
		{"block backspace at column 0", func(e *Editor) {
			press(e, tcell.KeyDown, tcell.ModAlt|tcell.ModShift)
			press(e, tcell.KeyBackspace, tcell.ModNone)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := stateEditor("ab\ncd")
			e.HandleKey(tuikittest.Rune('x', tcell.ModNone))
			e.HandleKey(tuikittest.Rune('y', tcell.ModNone))
			e.Undo()
			e.Undo()
			e.Redo() // "xab": one step to undo, one to redo
			e.Undo()
			undo, redo, bytes := len(e.undoStack), len(e.redoStack), e.undoBytes
			tc.do(e)
			if len(e.undoStack) != undo || len(e.redoStack) != redo || e.undoBytes != bytes {
				t.Fatalf("undo %d->%d, redo %d->%d, bytes %d->%d", undo, len(e.undoStack), redo, len(e.redoStack), bytes, e.undoBytes)
			}
			e.Redo()
			e.Redo()
			if got := e.Text(); got != "xyab\ncd" {
				t.Fatalf("redo after the no-op left %q", got)
			}
		})
	}
	e := stateEditor("")
	e.DeleteLines()
	if len(e.undoStack) != 0 {
		t.Fatal("DeleteLines on an empty document pushed an undo step")
	}
}

// Actions that bypass HandleKey must re-anchor the goal column themselves.
func TestDirectActionsReanchorGoalColumn(t *testing.T) {
	const line = "abcdefghij"
	for _, tc := range []struct {
		name string
		do   func(*Editor)
		want int // column Down lands on
	}{
		{"paste", func(e *Editor) { e.Paste("12345") }, 5},
		{"cut", func(e *Editor) { e.SelectRange(0, 2, 0, 6); e.Cut() }, 2},
		{"set text", func(e *Editor) { press(e, tcell.KeyEnd, tcell.ModNone); e.SetText(line + "\n" + line) }, 0},
		{"delete lines", func(e *Editor) {
			e.Paste(line + "\n")
			press(e, tcell.KeyUp, tcell.ModNone)
			press(e, tcell.KeyEnd, tcell.ModNone)
			e.DeleteLines()
		}, 10},
		{"indent", func(e *Editor) { e.IndentLines() }, 4},
		{"unwrap", func(e *Editor) {
			press(e, tcell.KeyEnd, tcell.ModNone)
			e.SetWrapMode(true)
			e.cursorCol = 3 // as a wrapped vertical move leaves it: desiredCol untouched
			e.SetWrapMode(false)
		}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := stateEditor(line + "\n" + line)
			tc.do(e)
			row := e.cursorRow
			press(e, tcell.KeyDown, tcell.ModNone)
			if e.cursorRow != row+1 || e.cursorCol != tc.want {
				t.Fatalf("Down landed at (%d,%d), want (%d,%d)", e.cursorRow, e.cursorCol, row+1, tc.want)
			}
		})
	}
}

// A click arms a linear anchor; Alt+Shift+Arrow after it must still be a block.
func TestBlockSelectionStartsAfterClick(t *testing.T) {
	e := stateEditor("abcd\nabcd\nabcd")
	clickAt(e, 1, 0)
	press(e, tcell.KeyDown, tcell.ModAlt|tcell.ModShift)
	press(e, tcell.KeyRight, tcell.ModAlt|tcell.ModShift)
	if got := e.SelectedText(); !e.HasBlockSelection() || got != "b\nb" {
		t.Fatalf("selected %q (block %v), want the block %q", got, e.HasBlockSelection(), "b\nb")
	}
}

// Text inserted after a click must not become the selection, or the next key
// typed replaces it.
func TestInsertAfterClickLeavesNoSelection(t *testing.T) {
	complete := func(items ...string) func(e *Editor) {
		return func(e *Editor) {
			e.SetCompletionProvider(testCompletionProvider(items...))
			clickAt(e, 2, 0)
			e.HandleKey(tuikittest.Rune(' ', tcell.ModCtrl))
			if len(items) > 1 {
				press(e, tcell.KeyEnter, tcell.ModNone)
			}
		}
	}
	for _, tc := range []struct {
		name string
		do   func(*Editor)
		want string
	}{
		{"single completion", complete("select"), "select!"},
		{"completion from the popup", complete("select", "session"), "select!"},
		{"paste at an alt+click", func(e *Editor) {
			clickAtMod(e, 2, 0, tcell.ModAlt)
			e.Paste("lect")
		}, "select!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := stateEditor("se")
			tc.do(e)
			if e.HasSelection() {
				t.Errorf("selection %q left behind", e.SelectedText())
			}
			e.HandleKey(tuikittest.Rune('!', tcell.ModNone))
			if got := e.Text(); got != tc.want {
				t.Fatalf("text = %q, want %q", got, tc.want)
			}
		})
	}
}

// A match opening a wrapped row must not paint the padding of the row above.
func TestWrappedMatchDoesNotPaintPaddingAbove(t *testing.T) {
	e := styleEditor("aa bbbb", 7, 4)
	e.SetWrapMode(true)
	setSearch(t, e, SearchOptions{Query: "bbbb"})
	s := tuikittest.NewScreen(7, 4)
	e.Draw(s)
	if a, b := marks(s, 0, 7), marks(s, 1, 7); a != "......." || b != "mmmm..." {
		t.Fatalf("rows = %q, %q", a, b)
	}
}

// A drag after a double-click extends by whole words, either way, and never
// drops part of the word clicked.
func TestDoubleClickDragExtendsByWord(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		for _, tc := range []struct {
			x, y int
			want string
		}{
			{9, 0, "world"},        // inside the word
			{13, 0, "world again"}, // into the next word
			{11, 0, "world"},       // the space after it
			{2, 0, "hello world"},  // back over the previous word
			{1, 1, "world again\nsecond"},
		} {
			e := stateEditor("hello world again\nsecond line")
			e.SetWrapMode(wrap)
			clickAt(e, 8, 0)
			e.HandleMouse(tcell.NewEventMouse(8, 0, tcell.Button1, tcell.ModNone))
			e.HandleMouse(tcell.NewEventMouse(tc.x, tc.y, tcell.Button1, tcell.ModNone))
			if got := e.SelectedText(); got != tc.want {
				t.Errorf("wrap %v: drag to (%d,%d) selected %q, want %q", wrap, tc.x, tc.y, got, tc.want)
			}
			e.HandleMouse(tcell.NewEventMouse(tc.x, tc.y, tcell.ButtonNone, tcell.ModNone))
			// The next drag is an ordinary one again.
			e.HandleMouse(tcell.NewEventMouse(1, 0, tcell.Button1, tcell.ModNone))
			e.HandleMouse(tcell.NewEventMouse(3, 0, tcell.Button1, tcell.ModNone))
			if got := e.SelectedText(); got != "el" {
				t.Errorf("wrap %v: plain drag selected %q, want %q", wrap, got, "el")
			}
		}
	}
}

// A space after a word that fills the row stays on that row.
func TestWrapHangsSpaceAfterFullRow(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{"aaaa bbbb", "aaaa |bbbb"},
		{"aa a bb", "aa a |bb"},
		{"aa aa b", "aa |aa b"},
		{"aaaa ", "aaaa "},
		{"aaaaaa", "aaaa|aa"},
	} {
		line := []rune(tc.line)
		got := ""
		for i, s := range wrapSegments(nil, line, 4, tabCols{tab: 4}) {
			if i > 0 {
				got += "|"
			}
			got += string(line[s.start:s.end])
		}
		if got != tc.want {
			t.Errorf("%q wrapped as %q, want %q", tc.line, got, tc.want)
		}
	}
}
