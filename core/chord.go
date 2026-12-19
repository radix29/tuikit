package core

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
)

// Chord is one key combination, parsed from the text a menu shows beside an
// item ("Ctrl+S", "Shift+F3", "Alt+Shift+F", "Ctrl+Shift+Right"), so the label
// and the binding are one string.
//
// Key is tcell.KeyRune for a printable key (Rune holds it, lower-cased for a
// letter) and the named key otherwise; Ctrl+letter is held as KeyCtrlA..Z,
// as NormalizeKey delivers it. Mods holds every modifier the text names.
type Chord struct {
	Key  tcell.Key
	Rune rune
	Mods tcell.ModMask
}

// chordKeys are the named keys ParseChord accepts, matched case-insensitively.
var chordKeys = map[string]tcell.Key{
	"enter": tcell.KeyEnter, "return": tcell.KeyEnter,
	"tab": tcell.KeyTab, "backtab": tcell.KeyBacktab,
	"esc": tcell.KeyEscape, "escape": tcell.KeyEscape,
	"backspace": tcell.KeyBackspace,
	"up":        tcell.KeyUp, "down": tcell.KeyDown, "left": tcell.KeyLeft, "right": tcell.KeyRight,
	"home": tcell.KeyHome, "end": tcell.KeyEnd,
	"pgup": tcell.KeyPgUp, "pageup": tcell.KeyPgUp,
	"pgdn": tcell.KeyPgDn, "pagedown": tcell.KeyPgDn,
	"ins": tcell.KeyInsert, "insert": tcell.KeyInsert,
	"del": tcell.KeyDelete, "delete": tcell.KeyDelete,
}

// chordNames is the canonical spelling String uses for a named key.
var chordNames = map[tcell.Key]string{
	tcell.KeyEnter: "Enter", tcell.KeyTab: "Tab", tcell.KeyEscape: "Esc",
	tcell.KeyBackspace: "Backspace",
	tcell.KeyUp:        "Up", tcell.KeyDown: "Down", tcell.KeyLeft: "Left", tcell.KeyRight: "Right",
	tcell.KeyHome: "Home", tcell.KeyEnd: "End", tcell.KeyPgUp: "PgUp", tcell.KeyPgDn: "PgDn",
	tcell.KeyInsert: "Ins", tcell.KeyDelete: "Del",
}

// ctrlControlCodes are the punctuation keys a legacy terminal sends with Ctrl
// as a bare C0 control code (Ctrl+/ is 0x1F, US), which tcell reports as that
// Key; a modern protocol reports the rune with ModCtrl instead.
var ctrlControlCodes = map[rune]tcell.Key{
	'/': tcell.KeyUS, '_': tcell.KeyUS, ' ': tcell.KeyNUL, '@': tcell.KeyNUL,
	'\\': tcell.KeyFS, ']': tcell.KeyGS, '^': tcell.KeyRS,
}

// ParseChord parses "Mod+Mod+Key": modifiers Ctrl, Alt, Shift (and Meta),
// then one key — a single printable character, F1..F64, or a named key
// (Enter, Tab, Esc, Backspace, Up, Down, Left, Right, Home, End, PgUp, PgDn,
// Ins, Del). Names are case-insensitive; "Ctrl++" is Ctrl and the plus key.
// "Shift+Tab" and "Backtab" are the same chord.
func ParseChord(s string) (Chord, error) {
	var c Chord
	rest := s
	for {
		i := strings.IndexByte(rest, '+')
		if i <= 0 || i == len(rest)-1 { // no separator left, or "+" is the key
			break
		}
		switch strings.ToLower(rest[:i]) {
		case "ctrl", "control":
			c.Mods |= tcell.ModCtrl
		case "alt":
			c.Mods |= tcell.ModAlt
		case "shift":
			c.Mods |= tcell.ModShift
		case "meta", "cmd":
			c.Mods |= tcell.ModMeta
		default:
			return Chord{}, fmt.Errorf("chord %q: unknown modifier %q", s, rest[:i])
		}
		rest = rest[i+1:]
	}
	if rest == "" {
		return Chord{}, fmt.Errorf("chord %q: no key", s)
	}
	lower := strings.ToLower(rest)
	if k, ok := chordKeys[lower]; ok {
		c.Key = k
		if k == tcell.KeyBacktab {
			c.Key, c.Mods = tcell.KeyTab, c.Mods|tcell.ModShift
		}
		return c, nil
	}
	var n int
	if _, err := fmt.Sscanf(lower, "f%d", &n); err == nil && fmt.Sprintf("f%d", n) == lower && n >= 1 && n <= 64 {
		c.Key = tcell.KeyF1 + tcell.Key(n-1)
		return c, nil
	}
	r, size := utf8.DecodeRuneInString(rest)
	if size != len(rest) || !unicode.IsPrint(r) {
		return Chord{}, fmt.Errorf("chord %q: unknown key %q", s, rest)
	}
	r = unicode.ToLower(r)
	if c.Mods&tcell.ModCtrl != 0 && r >= 'a' && r <= 'z' {
		c.Key = tcell.KeyCtrlA + tcell.Key(r-'a')
		return c, nil
	}
	c.Key, c.Rune = tcell.KeyRune, r
	return c, nil
}

// MustParseChord is ParseChord for a literal known to be valid; it panics on
// an error.
func MustParseChord(s string) Chord {
	c, err := ParseChord(s)
	if err != nil {
		panic(err)
	}
	return c
}

// String spells c as ParseChord reads it, modifiers in Ctrl, Alt, Shift, Meta
// order and letters upper-cased ("Ctrl+Shift+U", "Alt+Z").
func (c Chord) String() string {
	var b strings.Builder
	for _, m := range []struct {
		mod  tcell.ModMask
		name string
	}{{tcell.ModCtrl, "Ctrl+"}, {tcell.ModAlt, "Alt+"}, {tcell.ModShift, "Shift+"}, {tcell.ModMeta, "Meta+"}} {
		if c.Mods&m.mod != 0 {
			b.WriteString(m.name)
		}
	}
	switch {
	case c.Key >= tcell.KeyCtrlA && c.Key <= tcell.KeyCtrlZ:
		b.WriteRune('A' + rune(c.Key-tcell.KeyCtrlA))
	case c.Key == tcell.KeyRune:
		b.WriteRune(unicode.ToUpper(c.Rune))
	case c.Key >= tcell.KeyF1 && c.Key <= tcell.KeyF64:
		fmt.Fprintf(&b, "F%d", c.Key-tcell.KeyF1+1)
	default:
		b.WriteString(chordNames[c.Key])
	}
	return b.String()
}

// Matches reports whether ev is c, folding the encodings one key can arrive
// in: Ctrl+letter under advanced key reporting and Ctrl+Shift+letter
// (NormalizeKey), Ctrl+Enter as a bare LF (IsCtrlEnter, so Ctrl+J matches
// it too), Shift+Tab as KeyBacktab or KeyTab with ModShift (TabDirection),
// and Ctrl+/ and its kin as C0 control codes. Modifiers must otherwise be
// exactly c's, so Ctrl+O does not fire on Ctrl+Shift+O.
//
// A printable letter without Ctrl ignores case and Shift: Caps Lock and
// legacy terminals (which send Alt+Shift+F as Alt plus 'F', no ModShift) make
// them unreliable, so Alt+Z and Alt+Shift+Z are one chord.
func (c Chord) Matches(ev *tcell.EventKey) bool {
	ev = NormalizeKey(ev)
	key, mods := ev.Key(), ev.Modifiers()
	if key == tcell.KeyBacktab {
		key, mods = tcell.KeyTab, mods|tcell.ModShift
	}
	if key >= tcell.KeyCtrlA && key <= tcell.KeyCtrlZ {
		mods |= tcell.ModCtrl // a synthesized KeyCtrlS may omit it
	}
	switch {
	case c.Key == tcell.KeyEnter && c.Mods&tcell.ModCtrl != 0 && key == tcell.KeyCtrlJ:
		return mods&^tcell.ModCtrl == c.Mods&^tcell.ModCtrl
	case c.Key == tcell.KeyRune && c.Mods&tcell.ModCtrl != 0 && key != tcell.KeyRune:
		code, ok := ctrlControlCodes[c.Rune]
		return ok && key == code && mods|tcell.ModCtrl == c.Mods
	case c.Key != key:
		return false
	case c.Key != tcell.KeyRune:
		return mods == c.Mods
	}
	r, size := utf8.DecodeRuneInString(ev.Str())
	if size == 0 || size != len(ev.Str()) {
		return false
	}
	want := c.Mods
	if unicode.IsLetter(c.Rune) && c.Mods&tcell.ModCtrl == 0 {
		r, mods, want = unicode.ToLower(r), mods&^tcell.ModShift, want&^tcell.ModShift
	}
	return r == c.Rune && mods == want
}
