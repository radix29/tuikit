package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
)

// undoTexts undoes everything and returns the text after each step.
func undoTexts(e *Editor) []string {
	var out []string
	for len(e.undoStack) > 0 {
		e.undo()
		out = append(out, e.Text())
	}
	return out
}

func pressKeys(e *Editor, k tcell.Key, n int) {
	for range n {
		e.HandleKey(tuikittest.Key(k, tcell.ModNone))
	}
}

// With a step per character, 700 typed characters left 200 that Undo could not
// reach.
func TestEditorUndoReachesPastMaxUndoStepsCharacters(t *testing.T) {
	e := newTestEditor("")
	text := strings.Repeat("select ", 100)
	typeString(e, text)
	if got := e.Text(); got != text {
		t.Fatalf("typed %q", got)
	}
	if n := len(e.undoStack); n != 100 {
		t.Errorf("100 words made %d steps", n)
	}
	undoTexts(e)
	if got := e.Text(); got != "" {
		t.Errorf("undoing everything left %d characters", len(got))
	}
}

// On a long line the byte cap binds, so a run must copy the line once only.
func TestEditorUndoRunCopiesTheLineOnce(t *testing.T) {
	e := newTestEditor(strings.Repeat("x", 100_000))
	typeString(e, strings.Repeat("y", 300))
	if limit := 2 * 100_000 * 4; e.undoBytes > limit {
		t.Errorf("undo holds %d bytes for one word, want under %d", e.undoBytes, limit)
	}
}

func TestEditorUndoRuns(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		row, col   int
		do         func(*Editor)
		want       []string // the text after each undo
	}{
		{"words", "", 0, 0, func(e *Editor) { typeString(e, "ab  cd e") },
			[]string{"ab  cd ", "ab  ", ""}},
		{"backspace", "ab cd ef", 0, 8, func(e *Editor) { pressKeys(e, tcell.KeyBackspace, 8) },
			[]string{"ab ", "ab cd ", "ab cd ef"}},
		{"delete", "ab cd ef", 0, 0, func(e *Editor) { pressKeys(e, tcell.KeyDelete, 8) },
			[]string{"ef", "cd ef", "ab cd ef"}},
		{"backspace joining lines", "ab\ncd", 1, 1, func(e *Editor) { pressKeys(e, tcell.KeyBackspace, 3) },
			[]string{"abd", "ab\nd", "ab\ncd"}},
		{"delete joining lines", "ab\ncd", 0, 1, func(e *Editor) { pressKeys(e, tcell.KeyDelete, 3) },
			[]string{"acd", "a\ncd", "ab\ncd"}},
		{"typing then erasing", "", 0, 0, func(e *Editor) {
			typeString(e, "abc")
			pressKeys(e, tcell.KeyBackspace, 2)
			typeString(e, "xy")
		}, []string{"a", "abc", ""}},
		{"enter", "", 0, 0, func(e *Editor) {
			typeString(e, "ab")
			pressKeys(e, tcell.KeyEnter, 1)
			typeString(e, "cd")
		}, []string{"ab\n", "ab", ""}},
		{"paste", "", 0, 0, func(e *Editor) {
			typeString(e, "ab")
			e.Paste("cd")
			typeString(e, "ef")
		}, []string{"abcd", "ab", ""}},
		{"caret away and back by key", "", 0, 0, func(e *Editor) {
			typeString(e, "ab")
			pressKeys(e, tcell.KeyLeft, 1)
			pressKeys(e, tcell.KeyRight, 1)
			typeString(e, "cd")
		}, []string{"ab", ""}},
		{"caret away and back by a command", "", 0, 0, func(e *Editor) {
			typeString(e, "ab")
			e.GoToLine(0)
			e.SelectRange(0, 2, 0, 2)
			typeString(e, "cd")
		}, []string{"ab", ""}},
		{"click at the caret", "", 0, 0, func(e *Editor) {
			typeString(e, "ab")
			x, y := e.cursorScreenPos()
			e.HandleMouse(tuikittest.Mouse(x, y, tcell.Button1, tcell.ModNone))
			e.HandleMouse(tuikittest.Mouse(x, y, tcell.ButtonNone, tcell.ModNone))
			typeString(e, "cd")
		}, []string{"ab", ""}},
		{"save", "", 0, 0, func(e *Editor) {
			typeString(e, "ab")
			e.BreakUndoRun()
			typeString(e, "cd")
		}, []string{"ab", ""}},
		{"typing over a selection", "one\ntwo\nthree", 0, 0, func(e *Editor) {
			e.SelectRange(0, 1, 1, 2)
			typeString(e, "xyz")
		}, []string{"one\ntwo\nthree"}},
		{"undo then type", "", 0, 0, func(e *Editor) {
			typeString(e, "ab cd")
			e.undo()
			typeString(e, "ef")
		}, []string{"ab ", ""}},
		{"redo then type", "", 0, 0, func(e *Editor) {
			typeString(e, "ab")
			e.undo()
			e.redo()
			typeString(e, "cd")
		}, []string{"ab", ""}},
	} {
		for _, wrap := range []bool{false, true} {
			e := newTestEditor(tc.text)
			e.SetBounds(0, 0, 40, 10)
			e.SetWrapMode(wrap)
			e.cursorRow, e.cursorCol = tc.row, tc.col
			tc.do(e)
			after := e.Text()
			steps := len(e.undoStack)
			if got := undoTexts(e); !slices.Equal(got, tc.want) {
				t.Errorf("%s (wrap %v): undo gave %q, want %q", tc.name, wrap, got, tc.want)
			}
			for range steps {
				e.redo()
			}
			if got := e.Text(); got != after {
				t.Errorf("%s (wrap %v): redo gave %q, want %q", tc.name, wrap, got, after)
			}
		}
	}
}

// A new document's versions start over, so a run must not survive into it.
func TestEditorUndoRunEndsWithTheDocument(t *testing.T) {
	e := newTestEditor("")
	typeString(e, "ab")
	e.SetText("")
	if e.undoRun != (undoRun{}) {
		t.Errorf("run %+v survived SetText", e.undoRun)
	}
}
