package core

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestParseChordRoundTrips(t *testing.T) {
	for in, want := range map[string]string{
		"Ctrl+S": "Ctrl+S", "ctrl+shift+u": "Ctrl+Shift+U", "Shift+F3": "Shift+F3",
		"Alt+Shift+F": "Alt+Shift+F", "Ctrl+Shift+Right": "Ctrl+Shift+Right",
		"Ctrl+Enter": "Ctrl+Enter", "Ctrl+/": "Ctrl+/", "F12": "F12", "Backtab": "Shift+Tab",
		"Ctrl++": "Ctrl++", "Alt+7": "Alt+7", "PageDown": "PgDn", "Enter": "Enter",
	} {
		c, err := ParseChord(in)
		if err != nil {
			t.Fatalf("ParseChord(%q): %v", in, err)
		}
		if got := c.String(); got != want {
			t.Errorf("ParseChord(%q).String() = %q, want %q", in, got, want)
		}
	}
}

func TestParseChordRejects(t *testing.T) {
	for _, in := range []string{"", "Ctrl+", "Hyper+S", "Ctrl+Foo", "F0", "F65", "Alt+"} {
		if c, err := ParseChord(in); err == nil {
			t.Errorf("ParseChord(%q) = %v, want an error", in, c)
		}
	}
}

func TestChordMatchesEveryEncoding(t *testing.T) {
	key := func(k tcell.Key, s string, m tcell.ModMask) *tcell.EventKey { return tcell.NewEventKey(k, s, m) }
	cases := []struct {
		chord string
		ev    *tcell.EventKey
		want  bool
	}{
		{"Ctrl+S", key(tcell.KeyCtrlS, "", tcell.ModCtrl), true},
		{"Ctrl+S", key(tcell.KeyCtrlS, "", tcell.ModNone), true},                             // synthesized
		{"Ctrl+S", tcell.NewEventKeyEx(tcell.KeyRune, "s", tcell.ModCtrl, true, 0, 1), true}, // advanced keys
		{"Ctrl+O", key(tcell.KeyRune, "O", tcell.ModCtrl|tcell.ModShift), false},             // Ctrl+Shift+O
		{"Ctrl+Shift+U", key(tcell.KeyRune, "u", tcell.ModCtrl|tcell.ModShift), true},
		{"Ctrl+U", key(tcell.KeyRune, "u", tcell.ModCtrl|tcell.ModShift), false},
		{"Ctrl+Enter", key(tcell.KeyCtrlJ, "", tcell.ModCtrl), true},
		{"Ctrl+Enter", key(tcell.KeyEnter, "", tcell.ModCtrl), true},
		{"Ctrl+Enter", key(tcell.KeyEnter, "", tcell.ModNone), false},
		{"Shift+Tab", key(tcell.KeyBacktab, "", tcell.ModNone), true},
		{"Shift+Tab", tcell.NewEventKeyEx(tcell.KeyTab, "", tcell.ModShift, true, 0, 1), true},
		{"Ctrl+Shift+Tab", tcell.NewEventKeyEx(tcell.KeyTab, "", tcell.ModCtrl|tcell.ModShift, true, 0, 1), true},
		{"Tab", key(tcell.KeyBacktab, "", tcell.ModNone), false},
		{"Ctrl+/", key(tcell.KeyUS, "", tcell.ModCtrl), true},
		{"Ctrl+/", key(tcell.KeyRune, "/", tcell.ModCtrl), true},
		{"Alt+Z", key(tcell.KeyRune, "z", tcell.ModAlt), true},
		{"Alt+Z", key(tcell.KeyRune, "Z", tcell.ModAlt), true},                // Caps Lock, legacy Alt+Shift+Z
		{"Alt+Z", key(tcell.KeyRune, "z", tcell.ModAlt|tcell.ModShift), true}, // advanced Alt+Shift+Z
		{"Alt+Shift+F", key(tcell.KeyRune, "f", tcell.ModAlt), true},          // letters ignore Shift
		{"Alt+Z", key(tcell.KeyRune, "z", tcell.ModNone), false},
		{"Alt+Z", key(tcell.KeyRune, "z", tcell.ModAlt|tcell.ModCtrl), false},
		{"Alt+7", key(tcell.KeyRune, "7", tcell.ModAlt), true},
		{"F3", key(tcell.KeyF3, "", tcell.ModNone), true},
		{"F3", key(tcell.KeyF3, "", tcell.ModShift), false},
		{"Shift+F3", key(tcell.KeyF3, "", tcell.ModShift), true},
		{"Ctrl+Shift+Right", key(tcell.KeyRight, "", tcell.ModCtrl|tcell.ModShift), true},
		{"Ctrl+Shift+Right", key(tcell.KeyRight, "", tcell.ModCtrl), false},
	}
	for _, tc := range cases {
		if got := MustParseChord(tc.chord).Matches(tc.ev); got != tc.want {
			t.Errorf("%s.Matches(key %v %q mods %v) = %v, want %v",
				tc.chord, tc.ev.Key(), tc.ev.Str(), tc.ev.Modifiers(), got, tc.want)
		}
	}
}
