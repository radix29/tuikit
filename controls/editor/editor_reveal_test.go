package editor

import (
	"strings"
	"testing"
)

// revealEditor is an unwrapped editor over text showing exactly w text columns
// and h rows (one more of each goes to the scrollbars, so text must be larger).
func revealEditor(t *testing.T, text string, w, h int) *Editor {
	t.Helper()
	e := newTestEditor(text)
	e.SetBounds(0, 0, 80, h+1) // the gutter is zero before a first layout
	e.SetBounds(0, 0, e.gutterWidth()+w+1, h+1)
	if got := e.textWidth(e.doc.Len()); got != w || e.contentH() != h {
		t.Fatalf("text area is %dx%d, want %dx%d", got, e.contentH(), w, h)
	}
	return e
}

// Find Next left of a view scrolled right stopped with the caret, at the
// match's end, in the first column: the match itself was hidden.
func TestFindShowsTheWholeMatch(t *testing.T) {
	pad := strings.Repeat("x", 100)
	long := strings.Repeat("n", 30)
	cases := []struct {
		name       string
		text, find string
		from, want int // scrollCol before and after
	}{
		{"left of the view", "select needle " + pad, "needle", 60, 7},
		{"half hidden on the left", "select needle " + pad, "needle", 10, 7},
		{"already visible", "select needle " + pad, "needle", 5, 5},
		{"right of the view", pad + " needle " + pad, "needle", 0, 107 + 1 - 20},
		{"wider than the view, from the left", pad + " " + long + " " + pad, long, 0, 101},
		{"wider than the view, from the right", pad + " " + long + " " + pad, long, 150, 101},
		{"wide characters", "日本語日本語 " + pad, "本語日", 60, 2},
		{"at the line's end", pad + " needle", "needle", 0, 107 + 1 - 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := revealEditor(t, c.text+strings.Repeat("\n", 10), 20, 5)
			if err := e.SetSearch(SearchOptions{Query: c.find}); err != nil {
				t.Fatal(err)
			}
			e.scrollCol = c.from
			if !e.FindNext(1) {
				t.Fatal("no match")
			}
			if e.scrollCol != c.want {
				t.Errorf("scrollCol = %d, want %d", e.scrollCol, c.want)
			}
		})
	}
}

// Wrapped, a match across rows shows the row it starts on, also when it has more
// rows than the view.
func TestFindShowsTheMatchStartWrapped(t *testing.T) {
	for _, rows := range []int{2, 8} {
		find := strings.Repeat("n", 20*rows-5)
		e := newTestEditor("a\n" + find + "\n" + strings.Repeat("b\n", 40))
		e.SetWrapMode(true)
		e.SetBounds(0, 0, 30, 4)
		if err := e.SetSearch(SearchOptions{Query: find}); err != nil {
			t.Fatal(err)
		}
		e.scrollRow = 30
		if !e.FindNext(1) {
			t.Fatal("no match")
		}
		if e.scrollRow != 1 {
			t.Errorf("%d rows: scrollRow = %d, want 1, the match's first row", rows, e.scrollRow)
		}
	}
}

// SelectRange on a statement ending on a short line hid all of it to the left;
// a range too large for the view keeps the caret's end in it.
func TestSelectRangeShowsBothEndsWhenTheyFit(t *testing.T) {
	text := strings.Repeat(strings.Repeat("x", 100)+"\nab\n", 20)
	cases := []struct {
		name             string
		ar, ac, r, c     int
		row, col         int
		wantRow, wantCol int
	}{
		{"ends on a short line", 0, 0, 1, 2, 0, 60, 0, 0},
		{"starts above the view", 4, 0, 7, 2, 6, 0, 4, 0},
		{"already visible", 6, 5, 7, 2, 5, 1, 5, 1},
		{"backwards", 7, 2, 4, 0, 20, 60, 4, 0},
		{"starts right of its end", 4, 15, 5, 2, 4, 60, 4, 2},
		{"taller than the view", 0, 0, 19, 2, 0, 60, 15, 0},
		{"wider than the view", 4, 0, 4, 90, 4, 0, 4, 71},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := revealEditor(t, text, 20, 5)
			e.scrollRow, e.scrollCol = c.row, c.col
			e.SelectRange(c.ar, c.ac, c.r, c.c)
			if e.scrollRow != c.wantRow || e.scrollCol != c.wantCol {
				t.Errorf("view at %d,%d, want %d,%d", e.scrollRow, e.scrollCol, c.wantRow, c.wantCol)
			}
		})
	}
}
