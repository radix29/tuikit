package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
)

// The tests here pin editorKeys' traits and each binding's selection outcome
// where no other test does: a wrong trait or outcome in the table still
// compiles and moves the cursor, so only behaviour catches it.

func TestEditorPgDnKeepsTheGoalColumn(t *testing.T) {
	e := newTestEditor("SELECT column_one\nx\nshort\nFROM some_long_table_name")
	e.SetBounds(0, 0, 60, 2) // PgDn moves two rows: 0 -> 2
	e.cursorRow, e.cursorCol, e.desiredCol = 0, 10, 10

	e.HandleKey(tuikittest.Key(tcell.KeyPgDn, tcell.ModNone))
	if e.cursorRow != 2 || e.cursorCol != len("short") {
		t.Fatalf("PgDn: cursor (%d,%d), want (2,5)", e.cursorRow, e.cursorCol)
	}
	e.HandleKey(tuikittest.Key(tcell.KeyDown, tcell.ModNone))
	if e.cursorCol != 10 {
		t.Fatalf("after PgDn then Down onto a long line: col %d, want 10 — PgDn re-anchored the goal column", e.cursorCol)
	}
}

// PgUp and PgDn scroll the view a page and keep the caret on its screen row.
// Only the caret moved, so the first PgDn from the top scrolled one line. The
// last page stays full, and the caret still goes on to the last line.
func TestEditorPageKeysScrollByAPage(t *testing.T) {
	type step struct {
		key            tcell.Key
		mod            tcell.ModMask
		scroll, cursor int
	}
	const up, down = tcell.KeyPgUp, tcell.KeyPgDn
	for _, tc := range []struct {
		name           string
		scroll, cursor int
		steps          []step
	}{
		{"from the top", 0, 0, []step{{down, 0, 10, 10}, {down, 0, 20, 20}, {down, 0, 25, 30}, {down, 0, 25, 34}, {up, 0, 15, 24}, {up, 0, 5, 14}, {up, 0, 0, 4}, {up, 0, 0, 0}}},
		{"mid-screen", 3, 7, []step{{down, 0, 13, 17}, {up, 0, 3, 7}}},
		{"extending", 0, 2, []step{{down, tcell.ModShift, 10, 12}, {down, tcell.ModShift, 20, 22}}},
		{"wheeled past the last page", 30, 31, []step{{down, 0, 30, 34}, {up, 0, 20, 24}}},
		{"caret wheeled out of view", 20, 0, []step{{down, 0, 10, 10}}},
	} {
		for _, wrap := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/wrap=%v", tc.name, wrap), func(t *testing.T) {
				// 35 screen rows either way: wrapped, seven lines of five rows each.
				text := strings.TrimSuffix(strings.Repeat("aaaa\n", 35), "\n")
				if wrap {
					text = strings.TrimSuffix(strings.Repeat("aaaa bbbb cccc dddd eeee\n", 7), "\n")
				}
				e := newWrappedTestEditor(text, 5, 10)
				e.SetWrapMode(wrap)
				rowOf := func() int {
					if !wrap {
						return e.cursorRow
					}
					return visualIndexForCursor(e.buildVisualLines(e.wrapWidth()), e.cursorRow, e.cursorCol)
				}
				if n := e.scrollRows(); n != 35 {
					t.Fatalf("precondition: %d rows, want 35", n)
				}
				if wrap {
					vl := e.buildVisualLines(e.wrapWidth())[tc.cursor]
					e.cursorRow, e.cursorCol = vl.row, vl.start
				} else {
					e.cursorRow = tc.cursor
				}
				e.scrollRow = tc.scroll
				for i, st := range tc.steps {
					e.HandleKey(tuikittest.Key(st.key, st.mod))
					if e.scrollRow != st.scroll || rowOf() != st.cursor {
						t.Fatalf("step %d: scroll %d, caret row %d; want %d, %d", i+1, e.scrollRow, rowOf(), st.scroll, st.cursor)
					}
					if e.HasSelection() != (st.mod != 0) {
						t.Fatalf("step %d: HasSelection = %v", i+1, e.HasSelection())
					}
				}
			})
		}
	}
}

// TestEditorRawDelDoesNotOpenCompletion: a terminal sending 0x7f decodes to a
// Backspace key that keeps Str "\x7f", which would read as a typed character without
// traitNotTyped and pop completion open on every Backspace.
func TestEditorRawDelDoesNotOpenCompletion(t *testing.T) {
	e := newTestEditor("Cust")
	e.SetCompletionProvider(testCompletionProvider("Customers"))
	e.cursorCol = 4

	ev := tcell.NewEventKey(tcell.KeyRune, "\x7f", tcell.ModNone)
	if (ev.Key() != tcell.KeyBackspace && ev.Key() != tcell.KeyBackspace2) || ev.Str() == "" {
		t.Fatalf("precondition: 0x7f decodes to key %v str %q", ev.Key(), ev.Str())
	}
	e.HandleKey(ev)
	if e.Text() != "Cus" {
		t.Fatalf("Backspace: text %q, want %q", e.Text(), "Cus")
	}
	if e.OverlayActive() {
		t.Fatal("Backspace opened the completion popup")
	}
}

func TestEditorShiftHomeExtendsTheSelection(t *testing.T) {
	e := newTestEditor("hello")
	e.cursorCol = 5
	e.HandleKey(tuikittest.Key(tcell.KeyHome, tcell.ModShift))
	if got := e.SelectedText(); got != "hello" {
		t.Fatalf("Shift+Home selected %q, want %q", got, "hello")
	}
}

// TestEditorKeysThatKeepTheSelection covers the bindings that leave the
// selection alone rather than dropping it as a plain key does.
func TestEditorKeysThatKeepTheSelection(t *testing.T) {
	for name, tc := range map[string]struct {
		ev    *tcell.EventKey
		setup func(*Editor)
	}{
		// Unbound while no comment prefix is set: the key is declined, so it must
		// not touch anything, the selection included.
		"Ctrl+/ without a prefix": {ev: tuikittest.Rune('/', tcell.ModCtrl)},
		// Neither a completion provider nor OnRightClick: nothing to fire.
		"Ctrl+Space with nothing installed": {ev: tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModCtrl)},
		"Ctrl+Shift+Down (Move Line)":       {ev: tuikittest.Key(tcell.KeyDown, tcell.ModCtrl|tcell.ModShift)},
	} {
		t.Run(name, func(t *testing.T) {
			e := newTestEditor("one\ntwo\nthree")
			e.HandleKey(tuikittest.Key(tcell.KeyDown, tcell.ModShift))
			if !e.HasSelection() {
				t.Fatal("precondition: Shift+Down made no selection")
			}
			e.HandleKey(tc.ev)
			if !e.HasSelection() {
				t.Fatal("the key dropped the selection")
			}
		})
	}
}

// A key the editor has no binding for keeps a linear or column selection, wrapped
// or not; Escape, unbound too, ends it. Neither counts as handled.
func TestEditorUnboundKeysKeepTheSelection(t *testing.T) {
	for name, tc := range map[string]struct {
		ev    *tcell.EventKey
		drops bool
	}{
		"F2":     {ev: tuikittest.Key(tcell.KeyF2, tcell.ModNone)},
		"Insert": {ev: tuikittest.Key(tcell.KeyInsert, tcell.ModNone)},
		"Ctrl+B": {ev: tuikittest.Key(tcell.KeyCtrlB, tcell.ModCtrl)},
		"Ctrl+K": {ev: tuikittest.Rune('k', tcell.ModCtrl)},
		"Alt+X":  {ev: tuikittest.Rune('x', tcell.ModAlt)},
		"Escape": {ev: tuikittest.Key(tcell.KeyEscape, tcell.ModNone), drops: true},
	} {
		for _, sel := range []struct {
			name        string
			mod         tcell.ModMask
			block, wrap bool
		}{
			{name: "linear", mod: tcell.ModShift},
			{name: "linear wrapped", mod: tcell.ModShift, wrap: true},
			{name: "column", mod: tcell.ModAlt | tcell.ModShift, block: true},
		} {
			t.Run(name+"/"+sel.name, func(t *testing.T) {
				e := newTestEditor("one\ntwo\nthree")
				e.SetWrapMode(sel.wrap)
				e.HandleKey(tuikittest.Key(tcell.KeyDown, sel.mod))
				e.HandleKey(tuikittest.Key(tcell.KeyRight, sel.mod))
				before := e.keyState()
				if !before.hasSel || before.selBlock != sel.block {
					t.Fatalf("precondition: hasSel %v, selBlock %v", before.hasSel, before.selBlock)
				}
				if e.HandleKey(tc.ev) {
					t.Error("HandleKey reported the key as handled")
				}
				if tc.drops {
					if e.HasSelection() || e.selBlock {
						t.Errorf("still selected: %v, column mode: %v", e.HasSelection(), e.selBlock)
					}
				} else if got := e.keyState(); got != before {
					t.Errorf("state %+v, want %+v", got, before)
				}
			})
		}
	}
}

// TestEditorHomeTogglesFirstNonBlank: Home goes to the line's first non-blank
// character, and to column 0 when already there, as in SSMS.
func TestEditorHomeTogglesFirstNonBlank(t *testing.T) {
	for name, tc := range map[string]struct {
		text  string
		col   int
		mod   tcell.ModMask
		wants []int // the cursor column after each Home
	}{
		"from the end":           {text: "    SELECT", col: 10, wants: []int{4, 0, 4}},
		"from the indent":        {text: "    SELECT", col: 2, wants: []int{4, 0}},
		"kept tabs":              {text: "\t\tSELECT", col: 5, wants: []int{2, 0}},
		"no indent":              {text: "SELECT", col: 3, wants: []int{0, 0}},
		"blank line":             {text: "    ", col: 3, wants: []int{0, 0}},
		"empty line":             {text: "", col: 0, wants: []int{0}},
		"marked blank is text":   {text: "  \u0301x", col: 4, wants: []int{1, 0}},
		"Ctrl+Home is the start": {text: "    SELECT", col: 10, mod: tcell.ModCtrl, wants: []int{0, 0}},
	} {
		for _, wrap := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/wrap=%v", name, wrap), func(t *testing.T) {
				e := newTestEditor(tc.text)
				e.SetBounds(0, 0, 12, 5) // narrow: the longer lines wrap
				e.SetWrapMode(wrap)
				e.cursorCol = tc.col
				for i, want := range tc.wants {
					e.HandleKey(tuikittest.Key(tcell.KeyHome, tc.mod))
					if e.cursorCol != want {
						t.Fatalf("Home %d: col %d, want %d", i+1, e.cursorCol, want)
					}
				}
			})
		}
	}
}

func TestEditorShiftHomeTogglesTheSelectionEnd(t *testing.T) {
	e := newTestEditor("    hello")
	e.cursorCol = 9
	for i, want := range []string{"hello", "    hello"} {
		e.HandleKey(tuikittest.Key(tcell.KeyHome, tcell.ModShift))
		if got := e.SelectedText(); got != want {
			t.Fatalf("Shift+Home %d selected %q, want %q", i+1, got, want)
		}
	}
}

// TestEditorHomeShowsTheIndent: stopping at the first non-blank must not leave a
// scrolled view with the indent cut off, unless the indent is wider than the view.
func TestEditorHomeShowsTheIndent(t *testing.T) {
	for _, tc := range []struct {
		indent  int
		scrolls bool
	}{{4, false}, {60, true}} {
		e := newTestEditor(strings.Repeat(" ", tc.indent) + strings.Repeat("x", 100))
		e.SetBounds(0, 0, 40, 5)
		e.HandleKey(tuikittest.Key(tcell.KeyEnd, tcell.ModNone))
		if e.scrollCol == 0 {
			t.Fatal("precondition: End did not scroll")
		}
		e.HandleKey(tuikittest.Key(tcell.KeyHome, tcell.ModNone))
		if e.cursorCol != tc.indent || (e.scrollCol > 0) != tc.scrolls {
			t.Fatalf("indent %d: Home at col %d, scrollCol %d, want scrolled %v", tc.indent, e.cursorCol, e.scrollCol, tc.scrolls)
		}
	}
}
