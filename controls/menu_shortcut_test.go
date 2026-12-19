package controls

import (
	"slices"
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestMenuBarDispatchShortcutRunsGlobalItemsOnly(t *testing.T) {
	var ran []string
	on := true
	mb := NewMenuBar()
	mb.SetBounds(0, 0, 80)
	mb.SetMenus([]Menu{{Label: "File", Items: []MenuItem{
		{Label: "Save", Shortcut: "Ctrl+S", Global: true, Action: func() { ran = append(ran, "save") },
			Enabled: func() bool { return on }, Note: "nothing to save"},
		{Divider: true},
		{Label: "Copy", Shortcut: "Ctrl+C", Action: func() { ran = append(ran, "copy") }},
		{Label: "Format", Sub: []MenuItem{
			{Label: "Default", Shortcut: "Alt+Shift+F", Global: true, Action: func() { ran = append(ran, "format") }},
		}, Enabled: func() bool { return on }, Note: "read-only"},
	}}})
	var told [][]string
	var notes []string
	mb.OnShortcutDisabled = func(path []string, note string) { told = append(told, path); notes = append(notes, note) }
	rebuilds := 0
	mb.OnBeforeOpen = func() { rebuilds++ }

	ctrlS := tcell.NewEventKey(tcell.KeyCtrlS, "", tcell.ModCtrl)
	ctrlC := tcell.NewEventKey(tcell.KeyCtrlC, "", tcell.ModCtrl)
	altF := tcell.NewEventKey(tcell.KeyRune, "F", tcell.ModAlt)
	if !mb.DispatchShortcut(ctrlS) || !mb.DispatchShortcut(altF) {
		t.Fatal("Global shortcuts were not dispatched")
	}
	if mb.DispatchShortcut(ctrlC) {
		t.Fatal("a display-only Shortcut was dispatched; the focused control owns Ctrl+C")
	}
	if rebuilds != 2 {
		t.Fatalf("OnBeforeOpen ran %d times, want once per matched key (2)", rebuilds)
	}

	on = false
	if !mb.DispatchShortcut(ctrlS) || !mb.DispatchShortcut(altF) {
		t.Fatal("a disabled item's key must still be consumed")
	}
	if want := []string{"save", "format"}; !slices.Equal(ran, want) {
		t.Fatalf("ran %v, want %v", ran, want)
	}
	if len(told) != 2 || !slices.Equal(told[0], []string{"File", "Save"}) ||
		!slices.Equal(told[1], []string{"File", "Format", "Default"}) ||
		!slices.Equal(notes, []string{"nothing to save", "read-only"}) {
		t.Fatalf("OnShortcutDisabled got %v %q", told, notes)
	}

	mb.Open()
	if mb.DispatchShortcut(ctrlS) {
		t.Fatal("DispatchShortcut acted while a dropdown owns the keyboard")
	}
}
