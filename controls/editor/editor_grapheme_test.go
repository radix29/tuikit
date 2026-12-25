package editor

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
)

// ---------------------------------------------------------------------------
// Editor: grapheme clusters, measured as tcell measures them
// ---------------------------------------------------------------------------
//
// These draw on tcell's own mock screen rather than a tuikittest.Screen, because the
// bug lived in the disagreement between the editor's widths and tcell's: a
// cluster tcell draws two wide, which the editor had counted as one column,
// had its second cell overwritten by the next character.

// graphemeCases are clusters whose width is not the sum of their runes'.
var graphemeCases = []string{
	"❤️",    // heart + VS16: runes sum to 1, drawn 2
	"🇺🇸",    // regional indicators: runes sum to 4, drawn 2
	"👨‍👩‍👧", // ZWJ family: runes sum to 6, drawn 2
	"👍🏽",    // skin-tone modifier: runes sum to 4, drawn 2
}

func TestEditorDrawsAClusterAtTheWidthTcellGivesIt(t *testing.T) {
	for _, g := range graphemeCases {
		e := widthEditor("x"+g+"y", 20, 3)
		s := tuikittest.NewMockScreen(t, 20, 3)
		e.Draw(s)
		if str, _, w := s.Get(1, 0); str != g || w != 2 {
			t.Errorf("%q: cell 1 = %q (width %d), want the whole cluster, 2 wide", g, str, w)
		}
		if str, _, _ := s.Get(3, 0); str != "y" {
			t.Errorf("%q: cell 3 = %q, want \"y\" after the 2-wide cluster", g, str)
		}
	}
}

func TestEditorCursorStepsOverAClusterWhole(t *testing.T) {
	for _, g := range graphemeCases {
		n := len([]rune(g))
		e := widthEditor("x"+g+"y", 20, 3)
		e.Focus(true)
		e.cursorCol = 1
		e.HandleKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
		if e.cursorCol != 1+n {
			t.Errorf("%q: Right from before it = %d, want %d", g, e.cursorCol, 1+n)
		}
		s := tuikittest.NewScreen(20, 3)
		e.Draw(s)
		if cx, _, shown := s.Cursor(); !shown || cx != 3 {
			t.Errorf("%q: caret after it at x=%d (shown %v), want 3", g, cx, shown)
		}
		e.HandleKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone))
		if e.cursorCol != 1 {
			t.Errorf("%q: Left from after it = %d, want 1", g, e.cursorCol)
		}
		e.HandleKey(tcell.NewEventKey(tcell.KeyDelete, "", tcell.ModNone))
		if got := e.Text(); got != "xy" {
			t.Errorf("%q: Delete left %q, want \"xy\"", g, got)
		}
		e.SetText("x" + g + "y")
		e.cursorRow, e.cursorCol = 0, 1+n
		e.HandleKey(tcell.NewEventKey(tcell.KeyBackspace2, "", tcell.ModNone))
		if got := e.Text(); got != "xy" || e.cursorCol != 1 {
			t.Errorf("%q: Backspace left %q, cursor %d; want \"xy\", 1", g, got, e.cursorCol)
		}
	}
}

// TestEditorClickOnEitherHalfOfAClusterLandsBeforeIt, and the column after it
// on the next character.
func TestEditorClickOnEitherHalfOfAClusterLandsBeforeIt(t *testing.T) {
	g := "🇺🇸"
	for _, c := range []struct{ x, want int }{{1, 1}, {2, 1}, {3, 3}} {
		// A fresh editor per click: two quick clicks would be a double-click.
		e := widthEditor("x"+g+"y", 20, 3)
		e.HandleMouse(tcell.NewEventMouse(c.x, 0, tcell.Button1, tcell.ModNone))
		e.HandleMouse(tcell.NewEventMouse(c.x, 0, tcell.ButtonNone, tcell.ModNone))
		if e.cursorCol != c.want {
			t.Errorf("click at x=%d: cursor %d, want %d", c.x, e.cursorCol, c.want)
		}
	}
}

// TestWrapMeasuresClusters: "❤️" is two columns, though its runes sum to one,
// so at width 4 it cannot share a row with "abc" — rune widths fitted it there
// and the row overflowed. It moves to the next row whole.
func TestWrapMeasuresClusters(t *testing.T) {
	line := []rune("abc❤️")
	segs := wrapSegments(nil, line, 4, tabCols{tab: 4})
	if len(segs) != 2 || segs[0] != (wrapSegment{0, 3}) || segs[1] != (wrapSegment{3, 5}) {
		t.Fatalf("segments = %v, want [{0 3} {3 5}]", segs)
	}
}

// A wrapped row ending in a multi-rune cluster keeps the caret before that
// cluster, by Down or a click past the row's end: one rune short of the
// row's end was inside it, and the next character typed split it.
func TestWrapCaretStopsBeforeTheRowsLastCluster(t *testing.T) {
	for _, g := range graphemeCases {
		// Wrapped at 5: "abc"+g, then "defgh", then "i".
		line := "abc" + g + "defghi"
		for name, move := range map[string]func(e *Editor){
			"Down": func(e *Editor) {
				e.SelectRange(0, 5, 0, 5)
				e.HandleKey(tuikittest.Key(tcell.KeyDown, tcell.ModNone))
			},
			"click": func(e *Editor) {
				e.HandleMouse(tuikittest.Mouse(5, 1, tcell.Button1, tcell.ModNone))
				e.HandleMouse(tuikittest.Mouse(5, 1, tcell.ButtonNone, tcell.ModNone))
			},
		} {
			e := NewEditor(nil)
			e.SetGutterVisible(false)
			e.SetWrapMode(true)
			e.SetBounds(0, 0, 6, 6)
			e.SetText("01234\n" + line)
			e.Focus(true)
			if vls := e.buildVisualLines(e.wrapWidth()); vls[1].end != len([]rune("abc"+g)) {
				t.Fatalf("%q: setup: rows %v at width %d", g, vls, e.wrapWidth())
			}
			move(e)
			if row, col := e.CursorPos(); row != 1 || col != 3 {
				t.Errorf("%q: %s put the caret at (%d,%d), want (1,3), before the cluster", g, name, row, col)
			}
			e.HandleKey(tuikittest.Rune('x', tcell.ModNone))
			if got, want := e.Text(), "01234\nabcx"+g+"defghi"; got != want {
				t.Errorf("%q: typing after %s = %q, want %q", g, name, got, want)
			}
		}
	}
}
