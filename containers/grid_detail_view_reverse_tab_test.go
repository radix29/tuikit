package containers

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

// Reverse Tab undoes Tab: field -> grid, then out. KeyTab+ModShift once read as
// forward Tab and moved into the field.
func TestGridDetailViewReverseTabStepsFieldToGridThenOut(t *testing.T) {
	for name, ev := range map[string]*tcell.EventKey{
		"Backtab":   tcell.NewEventKey(tcell.KeyBacktab, "", 0),
		"Tab+Shift": tcell.NewEventKeyEx(tcell.KeyTab, "", tcell.ModShift, true, 0, 1),
	} {
		v := testGridDetailView()
		if v.HandleKey(ev) || v.FieldFocused() || !v.Grid.Focused() {
			t.Errorf("%s from the grid: did not leave the composition", name)
		}
		v.SetFieldFocused(true)
		if !v.HandleKey(ev) || v.FieldFocused() || !v.Grid.Focused() {
			t.Errorf("%s from the field: did not return to the grid", name)
		}
	}
}
