package propsheet

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
	"github.com/radix29/tuikit/widgets"
)

type criterionRow struct {
	op    *widgets.DropDown
	value *widgets.InputField
	row   *FieldsRow
}

// fieldsRowRig is a FormDialog of two criterion rows (an operator DropDown and
// a value InputField each) whose Enter default is the middle button.
func fieldsRowRig(t *testing.T) (*FormDialog, *tuikittest.Screen, []criterionRow, *int) {
	t.Helper()
	var rows []criterionRow
	var formRows []Row
	for _, label := range []string{"Name", "Schema"} {
		c := criterionRow{
			op:    widgets.NewDropDown("", []string{"Contains", "Equals", "Does not equal"}, 14),
			value: widgets.NewInputField("", 16, false),
		}
		c.row = NewFieldsRow(label, 10, c.op, c.value)
		rows = append(rows, c)
		formRows = append(formRows, c.row)
	}
	pressed := -1
	d := NewFormDialog("Criteria", 60, 14, NewForm(formRows...), []string{"Clear", "OK", "Cancel"})
	d.DefaultButton = 1
	d.OnButton = func(i int) { pressed = i }
	s := tuikittest.NewScreen(80, 28)
	d.SetScreen(s)
	d.Show()
	d.Draw(s)
	return d, s, rows, &pressed
}

// Tab and Down walk every field of every row and the button row as one flat
// ring; Backtab and Up walk it back, entering a row at its last field.
func TestFieldsRowIsAFlatRingInsideTheForm(t *testing.T) {
	d, _, rows, _ := fieldsRowRig(t)
	stops := []func() bool{
		rows[0].op.Focused, rows[0].value.Focused,
		rows[1].op.Focused, rows[1].value.Focused,
		func() bool { return d.FocusedButton() == 1 },
	}
	only := func(want int) {
		t.Helper()
		for i, focused := range stops {
			if focused() != (i == want) {
				t.Fatalf("stop %d focused %v, want only stop %d", i, focused(), want)
			}
		}
	}
	for i := range stops {
		only(i)
		k := tcell.KeyTab
		if i%2 == 1 {
			k = tcell.KeyDown
		}
		d.HandleKey(tuikittest.Key(k))
	}
	only(0)
	for i := len(stops) - 1; i >= 0; i-- {
		d.HandleKey(tuikittest.Key(tcell.KeyBacktab))
		only(i)
	}
	d.HandleKey(tuikittest.Key(tcell.KeyTab))
	d.HandleKey(tuikittest.Key(tcell.KeyTab))
	d.HandleKey(tuikittest.Key(tcell.KeyUp)) // back from row 2's operator
	only(1)
}

// Enter on a value field presses DefaultButton; on a closed operator it opens
// the list, and Escape then closes the list rather than the dialog.
func TestFieldsRowFieldsTakeKeysFirst(t *testing.T) {
	d, _, rows, pressed := fieldsRowRig(t)
	d.HandleKey(tuikittest.Key(tcell.KeyEnter))
	if !rows[0].op.OverlayActive() || *pressed != -1 {
		t.Fatalf("Enter on the operator: open %v, pressed %d", rows[0].op.OverlayActive(), *pressed)
	}
	d.HandleKey(tuikittest.Key(tcell.KeyEscape))
	if rows[0].op.OverlayActive() || !d.Visible() {
		t.Fatal("Escape did not close only the list")
	}
	d.HandleKey(tuikittest.Key(tcell.KeyTab))
	d.HandleKey(tuikittest.Key(tcell.KeyEnter))
	if *pressed != 1 {
		t.Fatalf("Enter on the value pressed %d, want the default button 1", *pressed)
	}
}

// Fields sit gap columns apart after the label column, and a click focuses
// the field under it: a DropDown keeps the list the click opened.
func TestFieldsRowLayoutAndClickFocus(t *testing.T) {
	d, s, rows, _ := fieldsRowRig(t)
	op, value := rows[1].op.Bounds(), rows[1].value.Bounds()
	if op.X != d.Form.Bounds().X+10 || value.X != op.Right()+1 || op.Y != value.Y {
		t.Fatalf("operator %+v, value %+v: want the label column then a one-column gap", op, value)
	}
	d.HandleMouse(tcell.NewEventMouse(value.X+2, value.Y, tcell.Button1, 0))
	d.HandleMouse(tcell.NewEventMouse(value.X+2, value.Y, tcell.ButtonNone, 0))
	if !rows[1].value.Focused() || rows[0].op.Focused() || rows[1].row.FocusedField() != 1 {
		t.Fatal("a click on the second row's value did not focus it alone")
	}
	d.HandleMouse(tcell.NewEventMouse(op.Right()-2, op.Y, tcell.Button1, 0))
	d.HandleMouse(tcell.NewEventMouse(op.Right()-2, op.Y, tcell.ButtonNone, 0))
	d.Draw(s)
	if !rows[1].op.Focused() || !rows[1].op.OverlayActive() {
		t.Fatal("a click on the operator did not leave it focused with its list open")
	}
}

// A selection drag that leaves the value field keeps feeding it, not the field
// or row under the pointer.
func TestFieldsRowHeldPressStaysWithItsField(t *testing.T) {
	d, _, rows, _ := fieldsRowRig(t)
	rows[0].value.SetValue("alpha")
	v := rows[0].value.Bounds()
	d.HandleMouse(tcell.NewEventMouse(v.X+1, v.Y, tcell.Button1, 0))
	d.HandleMouse(tcell.NewEventMouse(rows[1].op.Bounds().X+1, v.Y+1, tcell.Button1, 0))
	d.HandleMouse(tcell.NewEventMouse(v.Right()+5, v.Y+1, tcell.Button1, 0))
	d.HandleMouse(tcell.NewEventMouse(v.Right()+5, v.Y+1, tcell.ButtonNone, 0))
	if !rows[0].value.Focused() || rows[1].op.Focused() || rows[1].op.OverlayActive() {
		t.Fatal("the drag reached the field it drifted onto")
	}
	if got := rows[0].value.SelectedText(); got != "alpha" {
		t.Errorf("selected %q, want the drag to have followed the pointer to the end", got)
	}
}

// A right-click's click-to-focus picks the text field under it, never the
// DropDown beside it.
func TestFieldsRowClipboardFocusPicksTheTextField(t *testing.T) {
	d, _, rows, _ := fieldsRowRig(t)
	op, value := rows[1].op.Bounds(), rows[1].value.Bounds()
	if d.FocusClipboardTargetAt(op.X+1, op.Y) {
		t.Fatal("the operator DropDown took clipboard focus")
	}
	if !d.FocusClipboardTargetAt(value.X+1, value.Y) || d.FocusedClipboardTarget() != rows[1].value {
		t.Fatal("a right-click on the value field did not make it the target")
	}
}

// FormDialog.FocusField reaches a field borrowed by a FieldsRow, and the Form
// reports it as the focused field: validation focus names the widget at fault.
func TestFormDialogFocusFieldReachesAFieldsRowField(t *testing.T) {
	d, _, rows, _ := fieldsRowRig(t)
	d.HandleKey(tcell.NewEventKey(tcell.KeyBacktab, "", tcell.ModNone))
	if !d.ButtonsFocused() {
		t.Fatal("Backtab from the first field should reach the button row")
	}
	if !d.FocusField(rows[1].value) {
		t.Fatal("FocusField refused a FieldsRow field")
	}
	if d.ButtonsFocused() || !rows[1].value.Focused() || rows[0].op.Focused() {
		t.Fatal("FocusField did not move focus to the second row's value field")
	}
	if got := d.Form.FocusedField(); got != rows[1].value {
		t.Fatalf("FocusedField = %v, want the second row's value field", got)
	}
}
