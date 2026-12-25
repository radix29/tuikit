package editor

import "testing"

// GoToLine(LineCount()-1) is the last line, trailing blank one included.
func TestEditorLineCountBoundsGoToLine(t *testing.T) {
	for text, want := range map[string]int{"": 1, "a": 1, "a\nb": 2, "a\n": 2} {
		e := newTestEditor(text)
		if got := e.LineCount(); got != want {
			t.Errorf("%q: LineCount = %d, want %d", text, got, want)
		}
		e.GoToLine(want)
		if row, _ := e.CursorPos(); row != want-1 {
			t.Errorf("%q: GoToLine past the end landed on row %d, want %d", text, row, want-1)
		}
	}
}
