package propsheet

import (
	"testing"

	"github.com/radix29/tuikit/tuikittest"
	"github.com/radix29/tuikit/widgets"
)

// A row ends each release with its field's CancelMouseDrag, which must not cost
// the field the click it pairs into a double-click.
func TestFormFieldsDoubleClickSelectsWord(t *testing.T) {
	build := func() *widgets.InputField {
		f := widgets.NewInputField("", 20, false)
		f.SetValue("one two three")
		return f
	}
	native, inRow := build(), build()
	text := Text("Name", "one two three", 20)
	for _, tc := range []struct {
		name  string
		row   Row
		field *widgets.InputField
	}{
		{"FieldRow", NewFieldRow(native), native},
		{"FieldsRow", NewFieldsRow("Name", 8, inRow), inRow},
		{"TextRow", text, text.field},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := NewForm(tc.row)
			form.SetBounds(0, 0, 60, 5)
			form.Focus(true)
			form.Draw(tuikittest.NewScreen(60, 5))
			x, y := tc.field.InputX()+1+5, tc.field.Bounds().Y
			for range 2 {
				form.HandleMouse(tuikittest.Press(x, y))
				form.HandleMouse(tuikittest.Release(x, y))
			}
			if got := tc.field.SelectedText(); got != "two" {
				t.Errorf("double-click selected %q, want %q", got, "two")
			}
		})
	}
}
