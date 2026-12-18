package propsheet

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

// Both Shift+Tab encodings walk the sheet's zones backwards. KeyTab+ModShift
// (advanced key reporting) once matched the raw KeyTab cases and went forward.
func TestSheetZonesStepBackOnBothReverseTabEncodings(t *testing.T) {
	for name, ev := range map[string]*tcell.EventKey{
		"Backtab":   tcell.NewEventKey(tcell.KeyBacktab, "", 0),
		"Tab+Shift": tcell.NewEventKeyEx(tcell.KeyTab, "", tcell.ModShift, true, 0, 1),
	} {
		p, _ := dirtySheet(t)
		for _, step := range []struct{ from, want focusZone }{
			{zonePages, zoneButtons},
			{zoneButtons, zoneForm},
			{zoneForm, zonePages},
		} {
			p.setZone(step.from)
			if !p.HandleKey(ev) || p.zone != step.want {
				t.Errorf("%s from zone %v: zone=%v, want %v", name, step.from, p.zone, step.want)
			}
		}
	}
}
