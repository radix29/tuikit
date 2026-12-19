package core_test

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/controls"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/tuikittest"
	"github.com/radix29/tuikit/widgets"
)

var _ core.FocusEntrant = (*core.FocusGroup[int])(nil)

func boundGrid(x int, value string) *controls.DataGrid {
	g := controls.NewDataGrid()
	g.SetCellCursor(true)
	g.SetData([]string{"Value"}, [][]string{{value}, {"next record"}})
	g.SetBounds(x, 2, 35, 12)
	return g
}

func TestFocusGroupBindsActualPopupKeysDrawingAndClipboard(t *testing.T) {
	left, right := boundGrid(0, "left record"), boundGrid(40, "native popup content")
	var group core.FocusGroup[int]
	group.SetStops(core.FocusStop[int]{ID: 1, Control: left},
		core.FocusStop[int]{ID: 2, Control: right})
	group.Focus(true)
	group.Select(2)
	right.ShowValue()
	if group.OverlayChild() != right || !group.OverlayActive() {
		t.Fatal("the bound child did not supply the actual open popup")
	}
	screen := tuikittest.NewScreen(90, 30)
	group.DrawOverlay(screen)
	var frame strings.Builder
	for y := range 30 {
		frame.WriteString(screen.Row(y))
	}
	if !strings.Contains(frame.String(), "native popup content") {
		t.Fatal("the group's actual child popup was not drawn")
	}
	if group.FocusedClipboardTarget() != right {
		t.Fatal("the popup's clipboard target was replaced by the group")
	}
	if !group.HandleKey(tuikittest.Key(tcell.KeyEscape)) || group.OverlayActive() {
		t.Fatal("the bound popup did not receive Escape")
	}
	group.Select(1)
	if group.FocusedClipboardTarget() != left {
		t.Fatal("focus did not rebind the clipboard target")
	}
	group.Focus(false)
	if group.FocusedClipboardTarget() != nil {
		t.Fatal("an unfocused group exposed its retained clipboard preference")
	}
}

func TestFocusGroupReleaseAndCancelReachRegisteredChildren(t *testing.T) {
	grid := boundGrid(0, "first record")
	field := widgets.NewInputField("Filter:", 20, false)
	field.SetBounds(0, 20)
	var group core.FocusGroup[int]
	group.SetStops(core.FocusStop[int]{ID: 1, Control: grid},
		core.FocusStop[int]{ID: 2, Control: field})
	group.Focus(true)
	grid.HandleMouse(tuikittest.Press(4, 4))
	group.ReleaseMouse(tuikittest.Mouse(85, 29, tcell.ButtonNone))
	grid.HandleMouse(tuikittest.Press(4, 5))
	if grid.SelectedRow() != 1 {
		t.Fatal("off-bounds group release left the grid's original press latched")
	}
	group.CancelMouseDrag()
	if grid.SelectedRow() != 1 {
		t.Fatal("cancellation changed the borrowed child's selection")
	}
	group.ReleaseMouse(tuikittest.Mouse(85, 29, tcell.ButtonNone))
	grid.HandleMouse(tuikittest.Press(4, 4))
	if grid.SelectedRow() != 0 {
		t.Fatal("the first fresh action after cancellation failed")
	}
}

type clipboardHostField struct {
	*widgets.InputField
}

func (*clipboardHostField) FocusedClipboardTarget() core.ClipboardTarget { return nil }

func TestFocusGroupOpenPopupSurvivesFocusEligibilityChangeUntilDismissed(t *testing.T) {
	left, right := boundGrid(0, "left record"), boundGrid(40, "owned popup")
	var group core.FocusGroup[int]
	group.SetStops(core.FocusStop[int]{ID: 1, Control: left},
		core.FocusStop[int]{ID: 2, Control: right})
	group.Focus(true)
	group.Select(2)
	right.ShowValue()
	right.SetBounds(40, 2, 35, 0)
	group.Sync()
	if group.Child() != left || !right.OverlayActive() || group.OverlayChild() != right {
		t.Fatal("shrinking a focus stop stranded its still-open popup")
	}
	screen := tuikittest.NewScreen(90, 30)
	group.DrawOverlay(screen)
	var frame strings.Builder
	for y := range 30 {
		frame.WriteString(screen.Row(y))
	}
	if !strings.Contains(frame.String(), "owned popup") {
		t.Fatal("the popup disappeared when its keyboard stop became unavailable")
	}
	group.ReleaseMouse(tuikittest.Mouse(4, 4, tcell.ButtonNone))
	if !group.HandleKey(tuikittest.Key(tcell.KeyEscape)) || right.OverlayActive() {
		t.Fatal("Escape did not dismiss the size-hidden child's popup")
	}
	right.SetBounds(40, 2, 35, 12)
	group.Sync()
	if group.OverlayActive() {
		t.Fatal("enlarging restored the already-dismissed popup")
	}
	right.HandleMouse(tuikittest.Press(44, 5))
	if right.SelectedRow() != 1 {
		t.Fatal("the first fresh restored grid action failed")
	}
}

func TestFocusGroupDrawsOnlyTheInputOwningPopup(t *testing.T) {
	first, second := boundGrid(0, "first owned popup"), boundGrid(40, "second hidden popup")
	var group core.FocusGroup[int]
	group.SetStops(core.FocusStop[int]{ID: 1, Control: first},
		core.FocusStop[int]{ID: 2, Control: second})
	first.ShowValue()
	second.ShowValue()
	if !first.OverlayActive() || !second.OverlayActive() {
		t.Fatal("setup did not open both actual child popups")
	}
	screen := tuikittest.NewScreen(90, 30)
	group.DrawOverlay(screen)
	var frame strings.Builder
	for y := range 30 {
		frame.WriteString(screen.Row(y))
	}
	if !strings.Contains(frame.String(), "first owned popup") ||
		strings.Contains(frame.String(), "second hidden popup") {
		t.Fatal("popup painting disagreed with the group's input/release owner")
	}
}

func TestFocusGroupRespectsNestedClipboardRefusalAndRebinding(t *testing.T) {
	field := &clipboardHostField{widgets.NewInputField("Filter:", 20, false)}
	field.SetBounds(0, 2)
	var group core.FocusGroup[string]
	group.SetStops(core.FocusStop[string]{ID: "field", Control: field})
	group.Focus(true)
	if group.FocusedClipboardTarget() != nil {
		t.Fatal("a nested host's refusal fell through to its embedded target")
	}
	replacement := boundGrid(0, "replacement record")
	group.SetStops(core.FocusStop[string]{ID: "field", Control: replacement})
	if field.Focused() || group.FocusedClipboardTarget() != replacement {
		t.Fatal("replacement retained the old clipboard or focus binding")
	}
	group.SetStops()
	if group.OverlayActive() || group.FocusedClipboardTarget() != nil {
		t.Fatal("removing the child retained an input binding")
	}
}
