package widgets

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
)

func (f mouseField) typeText(s string) {
	for _, r := range s {
		f.HandleKey(tuikittest.Rune(r))
	}
}

func (f mouseField) key(k tcell.Key, mod ...tcell.ModMask) bool {
	return f.HandleKey(tuikittest.Key(k, mod...))
}

func (f mouseField) undo() bool { return f.key(tcell.KeyCtrlZ, tcell.ModCtrl) }
func (f mouseField) redo() bool { return f.key(tcell.KeyCtrlY, tcell.ModCtrl) }

func (f mouseField) want(t *testing.T, what, value string, cursor int) {
	t.Helper()
	if f.Value() != value || f.cursor != cursor {
		t.Errorf("%s: %q, cursor %d; want %q, cursor %d", what, f.Value(), f.cursor, value, cursor)
	}
}

// Each edit is one step: undo gives back the text and caret from before it, redo
// those it left, wherever the caret has gone since.
func TestInputFieldUndoEveryEdit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		edit   func(f mouseField)
		value  string
		cursor int
	}{
		{"type", func(f mouseField) { f.typeText("xyz") }, "one xyztwo", 7},
		{"type over a selection", func(f mouseField) {
			f.key(tcell.KeyEnd, tcell.ModShift)
			f.typeText("xy")
		}, "one xy", 6},
		{"Backspace", func(f mouseField) { f.key(tcell.KeyBackspace) }, "onetwo", 3},
		{"Delete", func(f mouseField) { f.key(tcell.KeyDelete); f.key(tcell.KeyDelete) }, "one o", 4},
		{"Ctrl+Backspace", func(f mouseField) { f.key(tcell.KeyBackspace, tcell.ModCtrl) }, "two", 0},
		{"Ctrl+Delete", func(f mouseField) { f.key(tcell.KeyDelete, tcell.ModCtrl) }, "one ", 4},
		{"Ctrl+U", func(f mouseField) { f.key(tcell.KeyCtrlU, tcell.ModCtrl) }, "", 0},
		{"Paste", func(f mouseField) { f.Paste("a b c") }, "one a b ctwo", 9},
		{"Cut", func(f mouseField) { f.key(tcell.KeyEnd, tcell.ModShift); f.Cut() }, "one ", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMouseField("one two", false)
			f.click(4)
			var seen []string
			f.OnChange = func(v string) { seen = append(seen, v) }
			tc.edit(f)
			f.want(t, "edited", tc.value, tc.cursor)
			f.key(tcell.KeyHome)
			seen = nil
			f.undo()
			if f.Value() != "one two" {
				t.Errorf("undo: %q, want %q", f.Value(), "one two")
			}
			f.key(tcell.KeyHome)
			f.redo()
			f.want(t, "redo", tc.value, tc.cursor)
			if want := []string{"one two", tc.value}; strings.Join(seen, "|") != strings.Join(want, "|") {
				t.Errorf("OnChange saw %q, want %q", seen, want)
			}
		})
	}
}

func TestInputFieldUndoTakesAWordAtATime(t *testing.T) {
	f := newMouseField("", false)
	f.typeText("one two  three")
	for _, want := range []string{"one two  ", "one ", ""} {
		f.undo()
		f.want(t, "undo typing", want, len(want))
	}
	for _, want := range []string{"one ", "one two  ", "one two  three"} {
		f.redo()
		f.want(t, "redo typing", want, len(want))
	}
	for range len("two  three") {
		f.key(tcell.KeyBackspace)
	}
	for _, want := range []string{"one two  ", "one two  three"} {
		f.undo()
		f.want(t, "undo erasing", want, len(want))
	}
}

// Moving the caret away and back, by any means, starts a new step.
func TestInputFieldUndoRunEndsWhenTheCaretMoves(t *testing.T) {
	for name, move := range map[string]func(f mouseField){
		"keys":  func(f mouseField) { f.key(tcell.KeyLeft); f.key(tcell.KeyRight) },
		"click": func(f mouseField) { f.click(0); f.click(2) },
		"focus": func(f mouseField) { f.Focus(false); f.Focus(true) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newMouseField("", false)
			f.typeText("ab")
			move(f)
			f.typeText("cd")
			f.undo()
			f.want(t, "undo", "ab", 2)
		})
	}
	f := newMouseField("", false)
	for _, r := range "ab" {
		f.Focus(true) // a host repeating the state per draw
		f.typeText(string(r))
	}
	f.undo()
	f.want(t, "undo after a repeated Focus(true)", "", 0)
}

func TestInputFieldEditAfterUndoDropsRedo(t *testing.T) {
	f := newMouseField("", false)
	f.typeText("one two")
	f.undo()
	f.typeText("x")
	f.redo()
	f.want(t, "redo", "one x", 5)
	f.undo()
	f.want(t, "undo", "one ", 4)
	f.undo()
	f.want(t, "undo again", "", 0)
	f.redo()
	f.want(t, "redo after undoing all", "one ", 4)
}

// The number of undo steps must not tell where a password's spaces are.
func TestInputFieldPasswordUndoIsOneStep(t *testing.T) {
	f := newMouseField("", true)
	f.typeText("my pass word")
	f.undo()
	f.want(t, "undo", "", 0)
}

// An unedited field leaves Ctrl+Z to its host; an edited one keeps it even when
// used up, or one press too many would revert the property sheet around it.
func TestInputFieldClaimsUndoOnlyWithHistory(t *testing.T) {
	f := newMouseField("one", false)
	f.key(tcell.KeyLeft)
	if f.undo() || f.redo() {
		t.Error("an unedited field claimed Ctrl+Z or Ctrl+Y")
	}
	f.typeText("x")
	for range 3 {
		if !f.undo() {
			t.Error("an edited field declined Ctrl+Z")
		}
	}
	f.want(t, "undo", "one", 2)
	if !f.key(tcell.KeyCtrlZ, tcell.ModCtrl|tcell.ModShift) {
		t.Error("Ctrl+Shift+Z was declined")
	}
	f.want(t, "Ctrl+Shift+Z", "onxe", 3)

	f.SetEnabled(false)
	f.Undo()
	f.want(t, "Undo while disabled", "onxe", 3)
	f.SetEnabled(true)
	f.SetValue("onxe")
	if f.undo() {
		t.Error("SetValue kept the history")
	}
}

func TestInputFieldUndoHistoryIsBounded(t *testing.T) {
	f := newMouseField("", false)
	for range maxFieldSteps + 50 {
		f.Paste("x")
	}
	if n := len(f.history.steps); n != maxFieldSteps {
		t.Errorf("%d steps, want %d", n, maxFieldSteps)
	}
	f.undo()
	if got := len(f.Value()); got != maxFieldSteps+49 {
		t.Errorf("undo left %d characters, want %d", got, maxFieldSteps+49)
	}
	f.SetValue("")
	for range 5 {
		f.Paste(strings.Repeat("w", maxFieldHistoryBytes/4))
	}
	if n := len(f.history.steps); n < 1 || n > 2 {
		t.Errorf("%d steps of a megabyte and more kept, want 1 or 2", n)
	}
}

// CanUndo and CanRedo follow the history, and are false in a disabled field.
func TestInputFieldCanUndoAndCanRedo(t *testing.T) {
	f := NewInputField("", 20, false)
	check := func(when string, undo, redo bool) {
		t.Helper()
		if f.CanUndo() != undo || f.CanRedo() != redo {
			t.Errorf("%s: CanUndo %v, CanRedo %v; want %v, %v", when, f.CanUndo(), f.CanRedo(), undo, redo)
		}
	}
	f.SetValue("a")
	check("value set", false, false)
	f.Paste("b")
	f.Paste("c")
	check("edited", true, false)
	f.Undo()
	check("one of two undone", true, true)
	f.SetEnabled(false)
	check("disabled", false, false)
	f.SetEnabled(true)
	f.Undo()
	check("all undone", false, true)
}
