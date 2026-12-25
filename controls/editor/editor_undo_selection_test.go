package editor

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
)

// selState is the selection a user sees: its corners as anchor and caret, and
// whether it is a column.
type selState struct {
	has, block     bool
	ar, ac, cr, cc int
}

func selStateOf(e *Editor) selState {
	return selState{e.HasSelection(), e.selBlock, e.selAnchorRow, e.selAnchorCol, e.cursorRow, e.cursorCol}
}

// Undo put a deleted or overtyped selection's text back unselected.
func TestUndoRestoresSelection(t *testing.T) {
	const doc = "SELECT one\nSELECT two\nSELECT three\nSELECT four"
	key := func(k tcell.Key, m tcell.ModMask) func(*Editor) {
		return func(e *Editor) { e.HandleKey(tuikittest.Key(k, m)) }
	}
	ctrlZ, menuUndo := key(tcell.KeyCtrlZ, tcell.ModCtrl), (*Editor).Undo
	forward := selState{true, false, 0, 7, 2, 6}
	backward := selState{true, false, 2, 6, 0, 7}
	block := selState{true, true, 0, 2, 2, 6}

	for _, tc := range []struct {
		name string
		sel  selState
		do   func(*Editor)
	}{
		{"backspace", forward, key(tcell.KeyBackspace, tcell.ModNone)},
		{"delete, selected backwards", backward, key(tcell.KeyDelete, tcell.ModNone)},
		{"type a word", forward, func(e *Editor) { typeString(e, "word") }},
		{"enter", backward, key(tcell.KeyEnter, tcell.ModNone)},
		{"tab over part of a line", selState{true, false, 1, 2, 1, 5}, key(tcell.KeyTab, tcell.ModNone)},
		{"cut", forward, func(e *Editor) { e.Cut() }},
		{"paste", forward, func(e *Editor) { e.Paste("a\nb") }},
		{"block delete", block, key(tcell.KeyDelete, tcell.ModNone)},
		{"block type", block, func(e *Editor) { typeString(e, "x") }},
		{"block cut", block, func(e *Editor) { e.Cut() }},
	} {
		for _, u := range []struct {
			name string
			undo func(*Editor)
		}{{"Ctrl+Z", ctrlZ}, {"menu", menuUndo}} {
			t.Run(tc.name+"/"+u.name, func(t *testing.T) {
				e := newTestEditor(doc)
				e.SetBounds(0, 0, 40, 10)
				s := tc.sel
				e.selecting, e.selBlock = true, s.block
				e.selAnchorRow, e.selAnchorCol, e.cursorRow, e.cursorCol = s.ar, s.ac, s.cr, s.cc
				text := e.SelectionText()

				tc.do(e)
				after := e.Text()
				check := func(when string) {
					t.Helper()
					if got := selStateOf(e); e.Text() != doc || got != s || e.SelectionText() != text {
						t.Fatalf("%s: text %q, selection %+v %q; want %+v %q", when, e.Text(), got, e.SelectionText(), s, text)
					}
				}
				u.undo(e)
				check("undo")
				e.Redo()
				if e.Text() != after || e.HasSelection() {
					t.Fatalf("redo: text %q, selected %v; want %q, none", e.Text(), e.HasSelection(), after)
				}
				u.undo(e)
				check("undo after redo")
				if u.undo(e); !e.HasSelection() {
					t.Error("an undo with no history left dropped the selection")
				}
				// The selection is live: the same edit replaces it again.
				tc.do(e)
				if e.Text() != after {
					t.Errorf("the edit repeated left %q, want %q", e.Text(), after)
				}
			})
		}
	}
}

// A step made with nothing selected restores no selection, whatever is selected
// when it is undone.
func TestUndoSelectsNothingForAnEditWithoutSelection(t *testing.T) {
	e := newTestEditor("abc")
	e.SetBounds(0, 0, 40, 10)
	e.HandleKey(tuikittest.Rune('x'))
	e.SelectAll()
	e.HandleKey(tuikittest.Key(tcell.KeyCtrlZ, tcell.ModCtrl))
	if e.Text() != "abc" || e.selecting {
		t.Errorf("text %q, selecting %v", e.Text(), e.selecting)
	}
}

// Undoing one of several characters typed down a column gives the column caret
// back zero-width, at its own column: rederived from the corners, one of them
// snapped to a wide glyph's start, it was a selection the next key deleted.
func TestUndoRestoresColumnCaret(t *testing.T) {
	const doc = "a世b\nabcd"
	e := newTestEditor(doc)
	e.SetBounds(0, 0, 40, 10)
	e.setBlockCaret(0, 1, 2) // the middle of 世 on row 0
	typeString(e, "x")
	want := e.Text()
	e.Undo()
	if x, ok := e.blockCaretX(); e.Text() != doc || !ok || x != 2 || e.desiredCol != 2 {
		t.Fatalf("undo: text %q, column %d %v, goal %d; want column 2", e.Text(), x, ok, e.desiredCol)
	}
	typeString(e, "x")
	if got := e.Text(); got != want {
		t.Errorf("typing again left %q, want %q", got, want)
	}
}

// Wrap mode has no column selection, so a step made before it was switched on
// restores none.
func TestUndoRestoresNoColumnInWrapMode(t *testing.T) {
	e := newTestEditor("abcd\nabcd")
	e.SetBounds(0, 0, 40, 10)
	e.selecting, e.selBlock = true, true
	e.selAnchorCol, e.cursorRow, e.cursorCol = 1, 1, 3
	e.HandleKey(tuikittest.Key(tcell.KeyDelete, tcell.ModNone))
	e.SetWrapMode(true)
	e.Undo()
	if e.Text() != "abcd\nabcd" || e.selecting || e.selBlock {
		t.Errorf("text %q, selecting %v, block %v", e.Text(), e.selecting, e.selBlock)
	}
}

// CanUndo and CanRedo follow the history, and are false on read-only text, which
// keeps it.
func TestCanUndoAndCanRedo(t *testing.T) {
	e := NewEditor(nil)
	check := func(when string, undo, redo bool) {
		t.Helper()
		if e.CanUndo() != undo || e.CanRedo() != redo {
			t.Errorf("%s: CanUndo %v, CanRedo %v; want %v, %v", when, e.CanUndo(), e.CanRedo(), undo, redo)
		}
	}
	e.SetText("a")
	check("text set", false, false)
	e.HandleKey(tuikittest.Key(tcell.KeyBackspace))
	check("a key that changed nothing", false, false)
	typeString(e, "b")
	check("typed", true, false)
	e.Undo()
	check("undone", false, true)
	e.SetReadOnly(true)
	check("undone, read-only", false, false)
	e.SetReadOnly(false)
	e.Redo()
	check("redone", true, false)
	e.SetReadOnly(true)
	check("redone, read-only", false, false)
}
