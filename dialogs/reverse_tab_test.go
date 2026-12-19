package dialogs

import (
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v3"
)

// reverseTabs are both encodings of Shift+Tab: legacy Backtab, and KeyTab with
// ModShift under advanced key reporting. A handler switching on raw KeyTab
// reads the second one as forward Tab.
func reverseTabs() map[string]*tcell.EventKey {
	return map[string]*tcell.EventKey{
		"Backtab":   tcell.NewEventKey(tcell.KeyBacktab, "", 0),
		"Tab+Shift": tcell.NewEventKeyEx(tcell.KeyTab, "", tcell.ModShift, true, 0, 1),
	}
}

func TestNativeDialogsStepBackOnBothReverseTabEncodings(t *testing.T) {
	for name, ev := range reverseTabs() {
		c := NewConfirmDialog()
		c.ShowConfirmCancel("Close Query", "Save?", func(ConfirmAnswer) {})
		want := (c.btnFocus + 2) % 3
		c.HandleKey(ev)
		if c.btnFocus != want {
			t.Errorf("confirm %s: btnFocus=%d, want %d", name, c.btnFocus, want)
		}

		p := showTestPrompt(nil)
		p.HandleKey(ev)
		if p.focus != promptFocusInput+2 {
			t.Errorf("prompt %s: focus=%d, want the last stop", name, p.focus)
		}

		tc := NewTypedConfirmDialog()
		tc.ShowTypedConfirm("Confirm", "Overwrite?", "Heal", func(bool) {})
		n := typedConfirmFocus(len(tc.buttons) + 1)
		tc.HandleKey(ev)
		if tc.focus != n-1 {
			t.Errorf("typed confirm %s: focus=%d, want %d", name, tc.focus, n-1)
		}
	}
}

// Shift+Tab out of the name field steps back without completing it: only a
// forward Tab completes, so reverse traversal never edits what it leaves.
func TestFileDialogReverseTabDoesNotComplete(t *testing.T) {
	for name, ev := range reverseTabs() {
		d, dir := newTestFileDialog(t)
		d.ShowSave("Save Query As", filepath.Join(dir, "REA"), nil)
		if d.focus != ffName || d.nameField.Value() != "REA" {
			t.Fatalf("setup: focus=%d name=%q", d.focus, d.nameField.Value())
		}
		d.HandleKey(ev)
		if d.focus != ffList {
			t.Errorf("%s: focus=%d, want ffList", name, d.focus)
		}
		if got := d.nameField.Value(); got != "REA" {
			t.Errorf("%s: reverse Tab completed the name to %q", name, got)
		}
	}
}
