package widgets

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/tuikittest"
)

// mouseField is a focused field at (0,0) holding value, with the click helpers
// the tests below share. Text column c is at screen column c+1, past the '['.
type mouseField struct{ *InputField }

func newMouseField(value string, password bool) mouseField {
	f := NewInputField("", 30, password)
	f.SetBounds(0, 0)
	f.Focus(true)
	f.SetValue(value)
	return mouseField{f}
}

func (f mouseField) press(col int, mod ...tcell.ModMask) {
	f.HandleMouse(tuikittest.Mouse(col+1, 0, tcell.Button1, mod...))
}

func (f mouseField) click(col int, mod ...tcell.ModMask) {
	f.press(col, mod...)
	f.release()
}

func (f mouseField) release() { f.HandleMouse(tuikittest.Release(0, 0)) }

func (f mouseField) wantSelection(t *testing.T, what string, anchor, cursor int) {
	t.Helper()
	if !f.HasSelection() || f.selAnchor != anchor || f.cursor != cursor {
		t.Errorf("%s: selection %v, anchor %d, cursor %d; want anchor %d, cursor %d",
			what, f.HasSelection(), f.selAnchor, f.cursor, anchor, cursor)
	}
}

func TestInputFieldDoubleClickSelectsWord(t *testing.T) {
	f := newMouseField("one two.three four", false)
	f.click(5)
	if f.HasSelection() {
		t.Fatal("a single click selected something")
	}
	f.click(5)
	f.wantSelection(t, "double-click", 4, 7)
	if got := f.SelectedText(); got != "two" {
		t.Errorf("SelectedText = %q, want %q", got, "two")
	}
	// The double-click is consumed: a third press is an ordinary click.
	f.click(5)
	if f.HasSelection() || f.cursor != 5 {
		t.Errorf("third click: selection %v, cursor %d; want none, 5", f.HasSelection(), f.cursor)
	}
}

func TestInputFieldPressesThatAreNotADoubleClick(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(f mouseField)
	}{
		{"different characters", func(f mouseField) { f.click(5); f.click(6) }},
		{"a resend while held", func(f mouseField) { f.press(5); f.press(5); f.release() }},
		{"a cancelled press", func(f mouseField) { f.press(5); f.CancelMouseDrag(); f.click(5) }},
		{"too far apart", func(f mouseField) {
			f.click(5)
			f.clicks.Record(5, time.Now().Add(-2*core.DoubleClickInterval))
			f.click(5)
		}},
		{"a word-less blank", func(f mouseField) { f.SetValue("   x"); f.click(1); f.click(1) }},
	} {
		f := newMouseField("one two three", false)
		tc.do(f)
		if f.HasSelection() {
			t.Errorf("%s selected %q", tc.name, f.SelectedText())
		}
	}
}

// The drag takes whole words either way, and the clicked word stays selected.
func TestInputFieldDoubleClickDragExtendsByWords(t *testing.T) {
	f := newMouseField("one two three four", false)
	f.click(5)
	f.press(5)
	f.press(6)
	f.wantSelection(t, "drag inside the word", 4, 7)
	f.press(10)
	f.wantSelection(t, "drag right into three", 4, 13)
	f.press(1)
	f.wantSelection(t, "drag left into one", 7, 0)
	f.press(5)
	f.wantSelection(t, "drag back", 4, 7)
	f.release()

	// The word belongs to that gesture: the next drag goes by characters.
	f.press(9)
	f.press(11)
	f.release()
	f.wantSelection(t, "next drag", 9, 11)
}

// A value replaced under the held button leaves the word's indices meaningless.
func TestInputFieldValueChangedUnderWordDrag(t *testing.T) {
	f := newMouseField("one two three four", false)
	f.click(15)
	f.press(15)
	f.SetValue("ab")
	f.press(1)
	if f.cursor != 1 || f.selAnchor > len(f.value) {
		t.Errorf("cursor %d, anchor %d in a 2-rune value; want cursor 1", f.cursor, f.selAnchor)
	}
}

func TestInputFieldShiftClickExtends(t *testing.T) {
	f := newMouseField("one two three four", false)
	f.HandleKey(tuikittest.Key(tcell.KeyHome))
	f.click(7, tcell.ModShift)
	f.wantSelection(t, "from the caret", 0, 7)
	f.click(3, tcell.ModShift)
	f.wantSelection(t, "again, same anchor", 0, 3)
	f.press(9, tcell.ModShift)
	f.press(11, tcell.ModShift)
	f.release()
	f.wantSelection(t, "and dragged", 0, 11)

	f.click(5)
	f.click(9, tcell.ModShift)
	f.wantSelection(t, "from a click", 5, 9)

	// Two Shift+clicks on one spot are not a double-click.
	f.click(9, tcell.ModShift)
	f.wantSelection(t, "repeated", 5, 9)
}

// A word would show where the hidden value's spaces are.
func TestInputFieldPasswordDoubleClickSelectsAll(t *testing.T) {
	f := newMouseField("one two three", true)
	f.click(5)
	f.press(5)
	f.wantSelection(t, "double-click", 0, 13)
	f.press(1)
	f.wantSelection(t, "drag left", 0, 13)
	f.press(20)
	f.wantSelection(t, "drag right", 0, 13)
	f.release()
	if got := f.SelectedText(); got != "" {
		t.Errorf("SelectedText = %q, a password field hands nothing over", got)
	}
}
