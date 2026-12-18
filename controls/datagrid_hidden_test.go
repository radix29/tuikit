package controls

import (
	"fmt"
	"testing"

	"github.com/gdamore/tcell/v3"
)

// hiddenChromeGrid is a grid with every header-row mouse target wired: a header
// click callback, the row-number gutter and its whole-grid menu.
func hiddenChromeGrid(h int, headerClicks *int) *DataGrid {
	g := NewDataGrid()
	g.SetData([]string{"Name", "Value"}, [][]string{{"a", "1"}, {"b", "2"}, {"c", "3"}, {"d", "4"}, {"e", "5"}})
	g.SetRowNumbers(true)
	g.OnHeaderClick = func(int) { *headerClicks++ }
	g.OnCopyRequest = func(string) {}
	g.SetBounds(0, 0, 40, h)
	return g
}

// Below three rows Draw paints only blank panel: no header, data or status.
// Mouse input must agree and find no header, gutter or row to act on — the
// grid still owns its rect, so the press is claimed, inertly. (The wheel still
// scrolls there: TestScrollOnAGridWithNoVisibleRowsStaysOnARow.)
func TestDataGridTooShortToDrawHasNoMouseTargets(t *testing.T) {
	for _, h := range []int{1, 2} {
		t.Run(fmt.Sprintf("H=%d", h), func(t *testing.T) {
			clicks := 0
			g := hiddenChromeGrid(h, &clicks)
			press := func(x, y int, b tcell.ButtonMask) bool {
				handled := g.HandleMouse(tcell.NewEventMouse(x, y, b, tcell.ModNone))
				g.HandleMouse(tcell.NewEventMouse(x, y, tcell.ButtonNone, tcell.ModNone))
				return handled
			}
			if !press(5, 0, tcell.Button1) {
				t.Error("a press inside the rect was not claimed")
			}
			if clicks != 0 {
				t.Errorf("header click fired %d times on a header Draw does not paint", clicks)
			}
			press(0, 0, tcell.Button2)
			if g.OverlayActive() {
				t.Error("right-click on the undrawn gutter opened the whole-grid menu")
			}
		})
	}
}

// The H=3 control: the header is drawn, so its targets answer.
func TestDataGridHeaderTargetsAtThreeRows(t *testing.T) {
	clicks := 0
	g := hiddenChromeGrid(3, &clicks)
	g.HandleMouse(tcell.NewEventMouse(5, 0, tcell.Button1, tcell.ModNone))
	g.HandleMouse(tcell.NewEventMouse(5, 0, tcell.ButtonNone, tcell.ModNone))
	if clicks != 1 {
		t.Fatalf("header click fired %d times at H=3, want 1", clicks)
	}
	g.HandleMouse(tcell.NewEventMouse(0, 0, tcell.Button2, tcell.ModNone))
	if !g.OverlayActive() {
		t.Error("right-click on the gutter header at H=3 opened no menu")
	}
}
