package editor

import "testing"

// CursorColumn counts what is drawn, not runes, and from the line's start even
// when the line has wrapped.
func TestCursorColumnCountsDrawnColumns(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		e := NewEditor(nil)
		e.SetIndentWidth(4)
		e.SetWrapMode(wrap)
		e.SetBounds(0, 0, 12, 5)
		e.SetText("\ta界b\n0123456789012345678901234")
		for _, tt := range []struct{ row, col, want int }{
			{0, 0, 0}, {0, 1, 4}, {0, 2, 5}, {0, 3, 7}, {0, 4, 8}, {1, 25, 25},
		} {
			e.SelectRange(tt.row, tt.col, tt.row, tt.col)
			if got := e.CursorColumn(); got != tt.want {
				t.Errorf("wrap %v, caret %d:%d: column %d, want %d", wrap, tt.row, tt.col, got, tt.want)
			}
		}
	}
}
