package widgets

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/theme"
	"github.com/radix29/tuikit/tuikittest"
)

func newTestInputField(value string) *InputField {
	f := NewInputField("", 40, false)
	f.Focus(true)
	f.SetValue(value)
	return f
}

func TestInputFieldSelectAll(t *testing.T) {
	f := newTestInputField("hello")
	f.HandleKey(tuikittest.Key(tcell.KeyCtrlA, tcell.ModNone))
	if !f.HasSelection() {
		t.Fatal("Ctrl+A: expected a selection")
	}
	if got := f.SelectedText(); got != "hello" {
		t.Fatalf("SelectedText() = %q, want %q", got, "hello")
	}
}

func TestInputFieldSelectionContrastsWithInputAcrossPalettes(t *testing.T) {
	saved := *theme.Active()
	defer theme.SetPalette(saved)
	for _, password := range []bool{false, true} {
		f := NewInputField("", 12, password)
		f.Focus(true)
		f.SetValue("abcdef")
		f.HandleKey(tuikittest.Key(tcell.KeyHome))
		for range 3 {
			f.HandleKey(tuikittest.Key(tcell.KeyRight, tcell.ModShift))
		}
		for _, tc := range []struct {
			name    string
			palette theme.Palette
		}{
			{"Default", theme.Default},
			{"Light", theme.Light},
			{"MC", theme.MC},
			{"MCRetro", theme.MCRetro},
		} {
			theme.SetPalette(tc.palette)
			s := tuikittest.NewScreen(20, 2)
			f.Draw(s)
			selected, plain := s.StyleAt(1, 0), s.StyleAt(5, 0)
			if selected.GetBackground() == plain.GetBackground() ||
				selected.GetForeground() == selected.GetBackground() {
				t.Fatalf("%s password=%v: selected text has no readable contrast: %v / %v",
					tc.name, password, selected, plain)
			}
			want := 'a'
			if password {
				want = '*'
			}
			if s.RuneAt(1, 0) != want {
				t.Fatalf("%s password=%v: selection changed the displayed value", tc.name, password)
			}
			f.ClearSelection()
			f.Draw(s)
			if s.StyleAt(1, 0) != plain {
				t.Fatalf("%s: clearing selection did not restore the input style", tc.name)
			}
			f.HandleKey(tuikittest.Key(tcell.KeyHome))
			for range 3 {
				f.HandleKey(tuikittest.Key(tcell.KeyRight, tcell.ModShift))
			}
		}
	}
}

// A field without focus takes InputInactiveBg/Text (Norton's grey field), the
// focused one the input colours.
func TestInputFieldWithoutFocusTakesTheInactiveColours(t *testing.T) {
	saved := *theme.Active()
	defer theme.SetPalette(saved)
	theme.SetPalette(theme.Norton)
	f := NewInputField("Name: ", 8, false)
	s := tuikittest.NewScreen(30, 1)
	f.Draw(s)
	if got, want := s.StyleAt(f.InputX()+3, 0), theme.StyleInputInactive(); got != want || want == theme.StyleInput() {
		t.Errorf("unfocused field %v, want %v\n%s", got, want, s.Snapshot())
	}
	f.Focus(true)
	f.Draw(s)
	if got, want := s.StyleAt(f.InputX()+3, 0), theme.StyleInput(); got != want {
		t.Errorf("focused field %v, want %v\n%s", got, want, s.Snapshot())
	}
}

// The focused caret takes InputCaretBg/Text where a palette sets them
// (Classic: black block, white text) and the active block otherwise.
func TestInputFieldCaretFollowsThePalette(t *testing.T) {
	saved := *theme.Active()
	defer theme.SetPalette(saved)
	for _, p := range []theme.Palette{theme.Default, theme.Classic} {
		theme.SetPalette(p)
		f := NewInputField("Find: ", 8, false)
		f.Focus(true)
		s := tuikittest.NewScreen(30, 1)
		f.Draw(s)
		want := theme.StyleActiveBlock()
		if p.InputCaretBg != tcell.ColorDefault {
			want = theme.On(p.InputCaretBg, p.InputCaretText)
		}
		if got := s.StyleAt(f.InputX()+1, 0); got != want {
			t.Errorf("caret style %v, want %v\n%s", got, want, s.Snapshot())
		}
	}
}

func TestInputFieldBracketsShareBoxGroundAndToolbarLabel(t *testing.T) {
	saved := *theme.Active()
	defer theme.SetPalette(saved)
	for _, tc := range []struct {
		name    string
		palette theme.Palette
	}{{"Default", theme.Default}, {"Light", theme.Light}, {"MC", theme.MC}, {"MCRetro", theme.MCRetro}, {"Classic", theme.Classic}, {"Norton", theme.Norton}} {
		theme.SetPalette(tc.palette)
		p := theme.Active()
		for _, onToolbar := range []bool{false, true} {
			f := NewInputField("Find: ", 8, false)
			f.SetOnToolbar(onToolbar)
			s := tuikittest.NewScreen(30, 1)
			f.Draw(s)
			ix := f.InputX()
			box := theme.StyleInputInactive().GetBackground() // the field has no focus
			if onToolbar {
				box = theme.StyleToolbarInput().GetBackground()
				if box == p.MenuBar {
					t.Fatalf("%s: toolbar field box has the toolbar's own ground", tc.name)
				}
			}
			for _, x := range []int{ix, ix + 1, ix + f.Width() + 1} {
				if bg := s.StyleAt(x, 0).GetBackground(); bg != box {
					t.Fatalf("%s onToolbar=%v: cell %d background %v, want box %v", tc.name, onToolbar, x, bg, box)
				}
			}
			wantLabel := p.DialogBg
			if onToolbar {
				wantLabel = p.MenuBar
			}
			if bg := s.StyleAt(0, 0).GetBackground(); bg != wantLabel {
				t.Fatalf("%s onToolbar=%v: label background %v, want %v", tc.name, onToolbar, bg, wantLabel)
			}
		}
		// A bar opened by a selected tool cell: the label, the box and the
		// brackets all take that ground, the brackets the label's style.
		ground := theme.StyleToolCellSelected()
		f := NewInputField("Find: ", 8, false)
		f.SetToolbarGround(ground)
		f.Focus(true)
		s := tuikittest.NewScreen(30, 1)
		f.Draw(s)
		if got := s.StyleAt(0, 0); got != ground {
			t.Fatalf("%s: grounded label style %v, want %v", tc.name, got, ground)
		}
		if box := s.StyleAt(f.InputX()+2, 0).GetBackground(); box != ground.GetBackground() {
			t.Fatalf("%s: field box background %v, want the ground %v", tc.name, box, ground.GetBackground())
		}
		for _, x := range []int{f.InputX(), f.InputX() + f.Width() + 1} {
			if got := s.StyleAt(x, 0); got != ground {
				t.Fatalf("%s: focused bracket at %d style %v, want the label's %v", tc.name, x, got, ground)
			}
		}
		if caret := s.StyleAt(f.InputX()+1, 0).GetBackground(); caret == ground.GetBackground() {
			t.Fatalf("%s: caret is invisible on the ground %v", tc.name, caret)
		}
	}
}

func TestInputFieldWordNavigation(t *testing.T) {
	f := newTestInputField("foo.bar baz")
	f.cursor = 0

	want := []int{3, 4, 7, 11}
	for _, w := range want {
		f.HandleKey(tuikittest.Key(tcell.KeyRight, tcell.ModCtrl))
		if f.cursor != w {
			t.Fatalf("Ctrl+Right: cursor = %d, want %d", f.cursor, w)
		}
	}
	wantBack := []int{8, 4, 3, 0}
	for _, w := range wantBack {
		f.HandleKey(tuikittest.Key(tcell.KeyLeft, tcell.ModCtrl))
		if f.cursor != w {
			t.Fatalf("Ctrl+Left: cursor = %d, want %d", f.cursor, w)
		}
	}
}

func TestInputFieldWordDelete(t *testing.T) {
	f := newTestInputField("foo bar baz")
	f.cursor = len(f.value)
	f.HandleKey(tuikittest.Key(tcell.KeyBackspace, tcell.ModCtrl))
	if got := f.Value(); got != "foo bar " {
		t.Fatalf("Ctrl+Backspace = %q, want %q", got, "foo bar ")
	}

	f2 := newTestInputField("foo bar baz")
	f2.cursor = 0
	f2.HandleKey(tuikittest.Key(tcell.KeyDelete, tcell.ModCtrl))
	if got := f2.Value(); got != " bar baz" {
		t.Fatalf("Ctrl+Delete = %q, want %q", got, " bar baz")
	}
}

// TestInputFieldSelectionDeletedByBackspace is a regression test: selecting
// text then pressing Backspace/Delete must actually remove it (see the
// identical fix and rationale in editor.Editor).
func TestInputFieldSelectionDeletedByBackspace(t *testing.T) {
	f := newTestInputField("abcdef")
	f.cursor = 0
	for range 3 {
		f.HandleKey(tuikittest.Key(tcell.KeyRight, tcell.ModShift))
	}
	if !f.HasSelection() || f.SelectedText() != "abc" {
		t.Fatalf("setup: SelectedText() = %q, want %q", f.SelectedText(), "abc")
	}
	f.HandleKey(tuikittest.Key(tcell.KeyBackspace, tcell.ModNone))
	if got := f.Value(); got != "def" {
		t.Fatalf("Backspace over selection = %q, want %q", got, "def")
	}

	f2 := newTestInputField("abcdef")
	f2.cursor = 0
	for range 3 {
		f2.HandleKey(tuikittest.Key(tcell.KeyRight, tcell.ModShift))
	}
	f2.HandleKey(tuikittest.Key(tcell.KeyDelete, tcell.ModNone))
	if got := f2.Value(); got != "def" {
		t.Fatalf("Delete over selection = %q, want %q", got, "def")
	}
}

// TestInputFieldHandleKeyReportsUnhandledKeys pins down that a focused
// field doesn't swallow keys it doesn't act on (Up/Down, Tab/Backtab, Esc,
// Enter): a caller like propsheet.Form relies on the false return to fall
// through to focus-cycling, or the field becomes a keyboard trap.
func TestInputFieldHandleKeyReportsUnhandledKeys(t *testing.T) {
	f := newTestInputField("hello")
	for _, k := range []tcell.Key{tcell.KeyUp, tcell.KeyDown, tcell.KeyTab, tcell.KeyBacktab, tcell.KeyEscape, tcell.KeyEnter} {
		if f.HandleKey(tuikittest.Key(k, tcell.ModNone)) {
			t.Fatalf("HandleKey(%v) = true, want false (unhandled)", k)
		}
	}
	// Sanity check: keys it does act on are still consumed.
	for _, k := range []tcell.Key{tcell.KeyLeft, tcell.KeyRight, tcell.KeyHome, tcell.KeyEnd, tcell.KeyCtrlA, tcell.KeyBackspace} {
		if !f.HandleKey(tuikittest.Key(k, tcell.ModNone)) {
			t.Fatalf("HandleKey(%v) = false, want true (handled)", k)
		}
	}
}

func TestInputFieldCutPasteRoundTrip(t *testing.T) {
	f := newTestInputField("hello world")
	f.cursor = 0
	for range 5 {
		f.HandleKey(tuikittest.Key(tcell.KeyRight, tcell.ModShift))
	}
	cut := f.Cut()
	if cut != "hello" {
		t.Fatalf("Cut() = %q, want %q", cut, "hello")
	}
	if got := f.Value(); got != " world" {
		t.Fatalf("after Cut(): Value() = %q, want %q", got, " world")
	}
	f.Paste("hello")
	if got := f.Value(); got != "hello world" {
		t.Fatalf("after Paste(): Value() = %q, want %q", got, "hello world")
	}
}

// A drag belongs to the field that claimed its press, until the release.
// Hit-testing every motion instead froze the selection the moment the
// pointer left the box, so dragging past the end of a term stopped
// extending it.
func TestInputFieldDragContinuesOutsideTheBox(t *testing.T) {
	f := NewInputField("Find: ", 20, false)
	f.SetBounds(4, 6)
	f.SetValue("abcdefgh")

	ix, y := f.InputX(), 6
	press := tcell.NewEventMouse(ix+1, y, tcell.Button1, tcell.ModNone)
	if !f.HandleMouse(press) {
		t.Fatal("the press inside the box was refused — test premise is wrong")
	}

	// Two rows below the field, where HitTest fails.
	drag := tcell.NewEventMouse(ix+6, y+2, tcell.Button1, tcell.ModNone)
	if f.HitTest(ix+6, y+2) {
		t.Fatal("the drag point is still inside the box — test premise is wrong")
	}
	if !f.HandleMouse(drag) {
		t.Fatal("the field refused motion it owns the gesture for")
	}
	if got := f.SelectedText(); got != "abcde" {
		t.Errorf("SelectedText() = %q, want %q — the drag stopped at the box edge", got, "abcde")
	}

	// The release ends it, and the next off-rect press is refused again.
	f.HandleMouse(tcell.NewEventMouse(ix+6, y+2, tcell.ButtonNone, tcell.ModNone))
	if f.HandleMouse(drag) {
		t.Error("an off-rect press was accepted after the gesture ended")
	}
}

// A disabled field must refuse both keys and clicks, and must draw
// differently. Refusing input while looking identical to a live field is the
// worse of the two failures: the user gets no signal at all, only a box that
// ignores them.
func TestDisabledInputFieldRefusesInput(t *testing.T) {
	f := NewInputField("Schema: ", 20, false)
	f.SetBounds(4, 6)
	f.SetValue("dbo")
	f.Focus(true)
	f.SetEnabled(false)

	if f.Enabled() {
		t.Fatal("SetEnabled(false) did not take")
	}
	if f.HandleKey(tuikittest.Rune('x', tcell.ModNone)) {
		t.Error("a disabled field consumed a keypress")
	}
	if got := f.Value(); got != "dbo" {
		t.Errorf("Value() = %q, want %q — a disabled field was edited", got, "dbo")
	}

	ix, y := f.InputX(), 6
	if f.HandleMouse(tcell.NewEventMouse(ix+1, y, tcell.Button1, tcell.ModNone)) {
		t.Error("a disabled field claimed a press")
	}
	if f.HandleMouse(tcell.NewEventMouse(ix+1, y, tcell.ButtonNone, tcell.ModNone)) {
		t.Error("a disabled field reported handling a release it never latched")
	}

	// Re-enabling restores both halves.
	f.SetEnabled(true)
	if !f.HandleKey(tuikittest.Rune('x', tcell.ModNone)) {
		t.Error("a re-enabled field still refuses keys")
	}
	if got := f.Value(); got != "dbox" {
		t.Errorf("Value() = %q, want %q", got, "dbox")
	}
}

// The disabled look has to actually differ from the live one — the point of
// the flag is that it is visible.
func TestDisabledInputFieldDrawsDifferently(t *testing.T) {
	draw := func(enabled bool) *tuikittest.Screen {
		f := NewInputField("Schema: ", 8, false)
		f.SetBounds(0, 0)
		f.SetValue("dbo")
		f.SetEnabled(enabled)
		s := tuikittest.NewScreen(40, 3)
		f.Draw(s)
		return s
	}
	on, off := draw(true), draw(false)
	same := true
	for y := range 3 {
		for x := range 40 {
			if on.StyleAt(x, y) != off.StyleAt(x, y) {
				same = false
			}
		}
	}
	if same {
		t.Error("a disabled field drew exactly like an enabled one")
	}
}

// drawnText reads back the text the field actually painted into its box —
// what the user sees, as opposed to what Value() reports.
func drawnText(t *testing.T, f *InputField) string {
	t.Helper()
	s := tuikittest.NewScreen(120, 3)
	f.Draw(s)
	var b strings.Builder
	for x := f.InputX() + 1; x < f.InputX()+1+f.Width(); x++ {
		if r := s.RuneAt(x, 0); r != 0 {
			b.WriteRune(r)
		}
	}
	return strings.TrimRight(b.String(), " ")
}

// Replacing a long value with a short one must leave the short one visible.
// adjustScroll only ever kept the *caret* on screen, and SetValue puts the
// caret at the new end — so after a long path was replaced by a short one the
// window stayed scrolled past every character and the box drew empty while
// Value() was perfectly correct. Live symptom: picking C:\temp\aaa.bak in the
// Backup dialog's Browse blanked the Destination field, but Script still
// generated the right path.
func TestInputFieldSetValueShorterValueStaysVisible(t *testing.T) {
	f := NewInputField("Dest: ", 54, false)
	f.SetBounds(0, 0)

	f.SetValue(`C:\Program Files\Microsoft SQL Server\MSSQL17.MSSQLSERVER\MSSQL\Backup\backup_test_full.bak`)
	f.SetValue(`C:\temp\aaa.bak`)

	if got := drawnText(t, f); got != `C:\temp\aaa.bak` {
		t.Fatalf("drawn text = %q, want %q", got, `C:\temp\aaa.bak`)
	}
}

// The tail of a value too long for the box is what should stay visible, with
// the caret at the end — the behaviour the clamp above must not undo.
func TestInputFieldSetValueLongValueShowsItsTail(t *testing.T) {
	f := NewInputField("Dest: ", 10, false)
	f.SetBounds(0, 0)
	f.SetValue("abcdefghijklmnop")

	if got := drawnText(t, f); got != "hijklmnop" {
		t.Fatalf("drawn text = %q, want %q", got, "hijklmnop")
	}
}

// A selection is anchored in the text it was made in, so replacing that text
// drops it. A stale anchor past the end of a shorter new value painted the
// blanks beyond it as selected — the Connect dialog's Server Name field showed
// a highlight wider than the server name it had just been refilled with.
func TestInputFieldSetValueDropsTheSelection(t *testing.T) {
	f := NewInputField("", 20, false)
	f.Focus(true)
	f.SetValue("sql01.corp.example.com")
	f.SelectAll()
	if !f.HasSelection() {
		t.Fatal("SelectAll left no selection to drop")
	}
	f.SetValue("srv")
	if f.HasSelection() {
		t.Errorf("SetValue kept a selection: %q", f.SelectedText())
	}
	if start, end := f.selectionBounds(); start > len([]rune(f.Value())) || end > len([]rune(f.Value())) {
		t.Errorf("selection bounds %d..%d reach past the new value %q", start, end, f.Value())
	}
}

// ShowFromStart is the pre-fill counterpart to the tail rule above: a value
// the user picked rather than typed reads from its first column.
func TestInputFieldShowFromStart(t *testing.T) {
	f := NewInputField("Server Name ", 10, false)
	f.SetBounds(0, 0)
	f.SetValue("abcdefghijklmnop")
	f.ShowFromStart()

	if got := drawnText(t, f); got != "abcdefghij" {
		t.Fatalf("drawn text = %q, want %q", got, "abcdefghij")
	}
	if f.Value() != "abcdefghijklmnop" {
		t.Errorf("ShowFromStart changed the value to %q", f.Value())
	}
	// The caret is still at the end, so typing appends and the view follows it
	// back to the tail — one column short of ten, since the caret's own cell
	// past the last character is kept on screen too.
	f.Focus(true)
	f.HandleKey(tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModNone))
	if got := drawnText(t, f); got != "ijklmnopq" {
		t.Fatalf("drawn text after typing = %q, want the tail %q", got, "ijklmnopq")
	}
}

// A composed key — here e and a combining acute, as an IME or dead key commits
// it — inserts every rune it carries, not only the first (T66).
func TestInputFieldInsertsAComposedKeyWhole(t *testing.T) {
	f := newTestInputField("ab")
	f.HandleKey(tuikittest.Key(tcell.KeyLeft, tcell.ModNone))
	f.HandleKey(tcell.NewEventKey(tcell.KeyRune, "é", tcell.ModNone))
	f.HandleKey(tuikittest.Rune('x', tcell.ModNone))
	if got, want := f.Value(), "aéxb"; got != want {
		t.Errorf("Value() = %q, want %q", got, want)
	}
}

// TestPasswordFieldRefusesCopy: a password field's mask covers the drawing
// only, so SelectedText and Cut must not hand the plaintext to the clipboard,
// and Cut must not delete what the clipboard never received.
func TestPasswordFieldRefusesCopy(t *testing.T) {
	f := NewInputField("", 40, true)
	f.Focus(true)
	f.SetValue("hunter2 secret")
	f.HandleKey(tuikittest.Key(tcell.KeyCtrlA, tcell.ModNone))
	if !f.HasSelection() {
		t.Fatal("Ctrl+A: expected a selection (it still draws and is replaced by typing)")
	}
	if got := f.SelectedText(); got != "" {
		t.Errorf("SelectedText() = %q, want \"\"", got)
	}
	if got := f.Cut(); got != "" {
		t.Errorf("Cut() = %q, want \"\"", got)
	}
	if got := f.Value(); got != "hunter2 secret" {
		t.Errorf("after Cut(): Value() = %q, want it unchanged", got)
	}
}

// TestPasswordFieldWordJumpIsWholeField: word moves and word deletes treat a
// password as one word, so they can't reveal where its spaces and punctuation
// are.
func TestPasswordFieldWordJumpIsWholeField(t *testing.T) {
	newPw := func(cursor int) *InputField {
		f := NewInputField("", 40, true)
		f.Focus(true)
		f.SetValue("hunter2 se.cret")
		f.cursor = cursor
		return f
	}
	f := newPw(0)
	f.HandleKey(tuikittest.Key(tcell.KeyRight, tcell.ModCtrl))
	if f.cursor != 15 {
		t.Errorf("Ctrl+Right from 0: cursor = %d, want 15", f.cursor)
	}
	f = newPw(10)
	f.HandleKey(tuikittest.Key(tcell.KeyLeft, tcell.ModCtrl))
	if f.cursor != 0 {
		t.Errorf("Ctrl+Left from 10: cursor = %d, want 0", f.cursor)
	}
	f = newPw(10)
	f.HandleKey(tuikittest.Key(tcell.KeyBackspace, tcell.ModCtrl))
	if got := f.Value(); got != ".cret" || f.cursor != 0 {
		t.Errorf("Ctrl+Backspace from 10: Value() = %q cursor %d, want \".cret\" 0", got, f.cursor)
	}
	f = newPw(10)
	f.HandleKey(tuikittest.Key(tcell.KeyDelete, tcell.ModCtrl))
	if got := f.Value(); got != "hunter2 se" || f.cursor != 10 {
		t.Errorf("Ctrl+Delete from 10: Value() = %q cursor %d, want \"hunter2 se\" 10", got, f.cursor)
	}
}

// clickField sends one Button1 press and its release at rune column col of f.
func clickField(f *InputField, col int) {
	ix, y := f.InputX(), f.Bounds().Y
	f.HandleMouse(tcell.NewEventMouse(ix+1+col, y, tcell.Button1, tcell.ModNone))
	f.HandleMouse(tcell.NewEventMouse(ix+1+col, y, tcell.ButtonNone, tcell.ModNone))
}

// A click arms the selection with its anchor at the click point (so
// Shift+click and Shift+arrow extend from there). Paste moved the cursor
// without disarming it, so the pasted text became the selection and the next
// key typed replaced it.
func TestInputFieldPasteAfterClickLeavesNoSelection(t *testing.T) {
	for col := 0; col <= 3; col++ {
		f := newTestInputField("abc")
		f.SetBounds(0, 0)
		clickField(f, col)
		f.Paste("XYZ")
		if f.HasSelection() {
			t.Fatalf("click at %d then Paste: selection %q, want none", col, f.SelectedText())
		}
		f.HandleKey(tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModNone))
		if want := "abc"[:col] + "XYZq" + "abc"[col:]; f.Value() != want {
			t.Fatalf("click at %d, Paste, type q: value %q, want %q", col, f.Value(), want)
		}
	}
}

// The armed anchor a click leaves is what Shift+Right extends from; the paste
// fix must disarm at the insertion, not at the release.
func TestInputFieldShiftRightAfterClickExtendsFromClick(t *testing.T) {
	f := newTestInputField("abcd")
	f.SetBounds(0, 0)
	clickField(f, 1)
	f.HandleKey(tuikittest.Key(tcell.KeyRight, tcell.ModShift))
	if got := f.SelectedText(); got != "b" {
		t.Fatalf("click then Shift+Right: SelectedText() = %q, want %q", got, "b")
	}
}

// Cut deleted the selection but left the scroll where it was, so cutting the
// tail the view sat on scrolled the window past every remaining character: the
// field drew blank, caret off screen, over a value that was still there — read
// by the user as the whole value having been cut.
func TestInputFieldCutKeepsTheRestVisible(t *testing.T) {
	f := NewInputField("", 10, false)
	f.SetBounds(0, 0)
	f.Focus(true)
	f.Paste("0123456789ABCDEFGHIJ")
	for range 10 {
		f.HandleKey(tuikittest.Key(tcell.KeyLeft, tcell.ModShift))
	}
	if got := f.Cut(); got != "ABCDEFGHIJ" {
		t.Fatalf("Cut() = %q, want %q", got, "ABCDEFGHIJ")
	}
	// Ten characters and the caret's cell after them don't fit a 10-wide box,
	// so the view drops the first character, as SetValue's tail rule does.
	if f.scroll != 1 {
		t.Errorf("scroll = %d after Cut, want 1", f.scroll)
	}
	if got := drawnText(t, f); got != "123456789" {
		t.Errorf("drawn text = %q, want %q", got, "123456789")
	}
}

// The same with wide runes: the scroll is in columns, not runes.
func TestInputFieldCutKeepsWideRunesVisible(t *testing.T) {
	f := NewInputField("", 10, false)
	f.SetBounds(0, 0)
	f.Focus(true)
	f.Paste(strings.Repeat("漢", 10)) // 20 columns
	for range 5 {
		f.HandleKey(tuikittest.Key(tcell.KeyLeft, tcell.ModShift))
	}
	f.Cut() // 5 runes, 10 columns left
	if col := core.ColumnOfRune(f.value, f.cursor); col < f.scroll || col >= f.scroll+f.Width() {
		t.Errorf("caret column %d is outside [%d, %d)", col, f.scroll, f.scroll+f.Width())
	}
	if got := drawnText(t, f); !strings.Contains(got, "漢") {
		t.Errorf("drawn text = %q, want the remaining ideographs", got)
	}
}

// SelectAll moves the caret to the end; on a value longer than the box it has
// to scroll there too, or the caret sits off screen.
func TestInputFieldSelectAllKeepsTheCaretVisible(t *testing.T) {
	f := NewInputField("", 10, false)
	f.SetBounds(0, 0)
	f.Focus(true)
	f.SetValue(strings.Repeat("x", 30))
	f.ShowFromStart()
	f.SelectAll()
	if col := core.ColumnOfRune(f.value, f.cursor); col < f.scroll || col >= f.scroll+f.Width() {
		t.Errorf("caret column %d is outside [%d, %d)", col, f.scroll, f.scroll+f.Width())
	}
}

// TestDisabledInputFieldRefusesClipboardEdits: a disabled field keeps its place
// in a focus ring, so Ctrl+V and Ctrl+X can reach it; neither may change it.
// Copy still works — the value is greyed, not hidden.
func TestDisabledInputFieldRefusesClipboardEdits(t *testing.T) {
	f := NewInputField("", 20, false)
	f.SetValue("keep")
	f.SetEnabled(false)
	f.SelectAll()
	f.Paste("x")
	if got := f.Cut(); got != "" {
		t.Errorf("Cut on a disabled field returned %q", got)
	}
	if f.Value() != "keep" {
		t.Errorf("value = %q, want it unchanged", f.Value())
	}
	if !f.CanCopy() || f.CanCut() || f.CanPaste() {
		t.Errorf("CanCopy=%v CanCut=%v CanPaste=%v, want true false false", f.CanCopy(), f.CanCut(), f.CanPaste())
	}
	pw := NewInputField("", 20, true)
	pw.SetValue("s3cret")
	pw.SelectAll()
	if pw.CanCopy() || pw.CanCut() || !pw.CanPaste() {
		t.Errorf("password: CanCopy=%v CanCut=%v CanPaste=%v, want false false true", pw.CanCopy(), pw.CanCut(), pw.CanPaste())
	}
}

// A TAB pasted from a grid row becomes a space; ESC, BEL and the rest are
// dropped. Typing cannot enter them and Draw skips them, so kept they were
// invisible in the value and sent on with it.
func TestInputFieldPasteStripsControlCharacters(t *testing.T) {
	f := newTestInputField("")
	var changes []string
	f.OnChange = func(v string) { changes = append(changes, v) }
	f.Paste("a\tb\x1bc\x07d\x00e\u0085f")
	if want := "a bcdef"; f.Value() != want {
		t.Fatalf("Paste: value %q, want %q", f.Value(), want)
	}
	if len(changes) != 1 {
		t.Fatalf("OnChange fired %d times, want 1", len(changes))
	}
	f.Paste("\x1b\x07")
	if f.Value() != "a bcdef" || len(changes) != 1 {
		t.Fatalf("Paste of only control characters: value %q, %d OnChange, want unchanged and none", f.Value(), len(changes))
	}
}

// A server name copied from a web page carried a zero-width space or a byte
// order mark, and failed to connect with nothing to see. U+200D stays: an emoji
// sequence falls apart without it.
func TestInputFieldPasteStripsInvisibleCharacters(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind InputKind
		in   string
		want string
	}{
		{"BOM", InputText, "\ufeffsrv01", "srv01"},
		{"zero-width space", InputText, "srv\u200b01\u200b", "srv01"},
		{"only invisible", InputText, "\ufeff\u200b", ""},
		{"first line only invisible", InputText, "\ufeff\u200b \nsrv01", "srv01"},
		{"number", InputDecimal, "\u200b 12.5\ufeff", "12.5"},
		{"joiner kept", InputText, "\U0001F469\u200d\U0001F4BB", "\U0001F469\u200d\U0001F4BB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTestInputField("")
			f.SetInputKind(tc.kind)
			f.Paste(tc.in)
			if f.Value() != tc.want {
				t.Errorf("Paste(%+q): value %+q, want %+q", tc.in, f.Value(), tc.want)
			}
		})
	}
}

func TestInputFieldPasteSkipsLeadingBlankLines(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"\nfoo", "foo"},
		{"\r\nfoo", "foo"},
		{"\n\n", ""},
		{"  \nfoo", "foo"},
		{"foo\nbar", "foo"},
		{"\n\n  bar \nbaz", "  bar "},
	} {
		f := NewInputField("", 40, false)
		n := 0
		f.OnChange = func(string) { n++ }
		f.Paste(tc.in)
		if f.Value() != tc.want {
			t.Errorf("Paste(%q) = %q, want %q", tc.in, f.Value(), tc.want)
		}
		if wantN := map[bool]int{true: 1, false: 0}[tc.want != ""]; n != wantN {
			t.Errorf("Paste(%q): OnChange fired %d times, want %d", tc.in, n, wantN)
		}
	}
}

func TestInputFieldPasteWhitespaceOnly(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{" ", " "},
		{"   ", "   "},
		{"\t", " "},
		{"  \n x", " x"},
		{"", ""},
		{"\n", ""},
	} {
		f := NewInputField("", 40, false)
		f.Paste(tc.in)
		if f.Value() != tc.want {
			t.Errorf("Paste(%q) = %q, want %q", tc.in, f.Value(), tc.want)
		}
	}
	f := newTestInputField("abcdef")
	f.HandleKey(tuikittest.Key(tcell.KeyCtrlA, tcell.ModNone))
	f.Paste(" ")
	if f.Value() != " " {
		t.Errorf("whitespace paste over a selection = %q, want a single space", f.Value())
	}
}
