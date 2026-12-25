package editor

import (
	"fmt"
	"math/rand/v2"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/tuikittest"
)

// The editor stress test drives one Editor through a seeded random sequence of
// keys, mouse events, resizes and public actions, checking after every step
// that Draw and DrawOverlay survive and the cursor (and any selection) is
// inside the document, that a vertical key or a click leaves the caret between
// clusters, and at the end that undoing everything restores the
// text it started with and redoing it all the text it ended with. It found the stale selection Undo()/Redo() left behind
// (a panic on the next key, reachable from gossms's Edit menu); unit tests
// written per feature never combine an API action with a key-made selection.
//
// A failure reports the seed and the last operations; runEditorMonkey(t, seed)
// replays that one seed.

const (
	editorMonkeySeeds = 300
	editorMonkeyOps   = 300
)

// monkeyText is the starting document: plain, wide (CJK), combining, emoji,
// tabs, an empty line and trailing spaces, so cursor and column math meet
// every kind of rune.
const monkeyText = "select a, b\n\tfrom t -- 注释\n\nwhere x = 'é' and y = '👍🏽'\n  é end  "

var monkeyRunes = []rune{'a', 'Z', ' ', '\t', '-', '/', '\'', '注', '漢', 'e', '́', '👍', 'é', '❤', '\uFE0F', '🇩', '🇪', '\u200B', '\u00A0', '\x00', '\u0085', '\u00AD', '\u200E', '\u202E', '\u2060', '\u2069', '\u202F'}

var monkeyKeys = []tcell.Key{
	tcell.KeyUp, tcell.KeyDown, tcell.KeyLeft, tcell.KeyRight,
	tcell.KeyHome, tcell.KeyEnd, tcell.KeyPgUp, tcell.KeyPgDn,
	tcell.KeyEnter, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete,
	tcell.KeyTab, tcell.KeyBacktab, tcell.KeyEscape, tcell.KeyInsert,
	tcell.KeyCtrlZ, tcell.KeyCtrlY,
}

var monkeyMods = []tcell.ModMask{
	tcell.ModNone, tcell.ModNone, tcell.ModNone,
	tcell.ModShift, tcell.ModShift,
	tcell.ModCtrl, tcell.ModAlt,
	tcell.ModCtrl | tcell.ModShift, tcell.ModAlt | tcell.ModShift,
}

var monkeyButtons = []tcell.ButtonMask{
	tcell.Button1, tcell.Button1, tcell.ButtonNone, tcell.Button2,
	tcell.WheelUp, tcell.WheelDown, tcell.WheelLeft, tcell.WheelRight,
}

var monkeySearches = []SearchOptions{
	{Query: "a", Replace: "AA"},
	{Query: "e", Replace: "E\nE"},
	{Query: "x", Replace: "p\nq\nr", InSelection: true},
	{Query: "e", Replace: "", MatchCase: true},
	{Query: "where", Replace: "WHERE", WholeWord: true},
	{Query: `\s+`, Replace: " ", Regexp: true},
	{Query: "注", Replace: "👍"},
	{Query: "x", Replace: "yy", InSelection: true},
	{Query: "a", Replace: "", InSelection: true},
}

func randomMonkeyText(r *rand.Rand) string {
	var b strings.Builder
	for range r.IntN(12) {
		if r.IntN(5) == 0 {
			b.WriteByte('\n')
		} else {
			b.WriteRune(monkeyRunes[r.IntN(len(monkeyRunes))])
		}
	}
	return b.String()
}

type editorMonkey struct {
	r   *rand.Rand
	e   *Editor
	s   *tuikittest.Screen
	ops []string
	// scope is the InSelection scope's text as of the last check, nil when none
	// is active.
	scope *scopeText
	// placed is set by a step that puts the caret at a screen position (a
	// vertical key, a plain press), which must be a cluster boundary. Others may
	// not: SelectRange and a search match take any rune index.
	placed bool
}

// scopeText splits the document at an InSelection scope's bounds.
type scopeText struct{ before, inside, after string }

// scopeSplit returns the document split at the editor's (synced) InSelection
// scope, nil when none is active, or an error when the bounds lie outside the
// document.
func scopeSplit(e *Editor) (*scopeText, error) {
	e.scanMatches() // syncs the scope; Draw doesn't reach it at a zero size
	s := &e.search
	if !s.opts.InSelection || !s.selValid {
		return nil, nil
	}
	n := e.doc.Len()
	if s.selStartRow < 0 || s.selEndRow >= n || s.selStartRow > s.selEndRow ||
		s.selStartCol < 0 || s.selStartCol > len(e.doc.Line(s.selStartRow)) ||
		s.selEndCol < 0 || s.selEndCol > len(e.doc.Line(s.selEndRow)) ||
		(s.selStartRow == s.selEndRow && s.selStartCol > s.selEndCol) {
		return nil, fmt.Errorf("search scope (%d,%d)-(%d,%d) outside the document (%d lines)",
			s.selStartRow, s.selStartCol, s.selEndRow, s.selEndCol, n)
	}
	var b strings.Builder
	off := func(row, col int) int {
		o := 0
		for r := range row {
			o += len(e.doc.Line(r)) + 1
		}
		return o + col
	}
	for i, line := range e.doc.Lines() {
		if i > 0 {
			b.WriteRune('\n')
		}
		b.WriteString(string(line))
	}
	text := []rune(b.String())
	lo, hi := off(s.selStartRow, s.selStartCol), off(s.selEndRow, s.selEndCol)
	return &scopeText{string(text[:lo]), string(text[lo:hi]), string(text[hi:])}, nil
}

// step performs one random operation and returns its description.
func (m *editorMonkey) step() string {
	r, e := m.r, m.e
	b := e.Bounds()
	row, col, ver := e.cursorRow, e.cursorCol, e.doc.Version()
	place := func() {
		m.placed = (e.cursorRow != row || e.cursorCol != col) && e.doc.Version() == ver
	}
	m.placed = false
	switch n := r.IntN(100); {
	case n < 35:
		k := monkeyKeys[r.IntN(len(monkeyKeys))]
		mod := monkeyMods[r.IntN(len(monkeyMods))]
		ev := tuikittest.Key(k, mod)
		e.HandleKey(ev)
		switch k {
		case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
			place()
		}
		return "key " + ev.Name()
	case n < 40:
		// A burst of one kind of edit: what an undo run is made of. Single random
		// keys almost never continue one.
		k := []tcell.Key{tcell.KeyRune, tcell.KeyBackspace, tcell.KeyDelete}[r.IntN(3)]
		c := 2 + r.IntN(8)
		for range c {
			if k == tcell.KeyRune {
				e.HandleKey(tuikittest.Rune(monkeyRunes[r.IntN(len(monkeyRunes))], tcell.ModNone))
			} else {
				e.HandleKey(tuikittest.Key(k, tcell.ModNone))
			}
		}
		return fmt.Sprintf("burst of %d, key %d", c, k)
	case n < 55:
		c := monkeyRunes[r.IntN(len(monkeyRunes))]
		mod := tcell.ModNone
		if r.IntN(6) == 0 {
			mod = monkeyMods[r.IntN(len(monkeyMods))]
		}
		ev := tuikittest.Rune(c, mod)
		e.HandleKey(ev)
		return fmt.Sprintf("rune %q (%s)", c, ev.Name())
	case n < 70:
		// Mostly inside the rect, sometimes just outside it (a drag leaving
		// the editor, a press on a neighbour).
		x := b.X - 2 + r.IntN(max(1, b.W+4))
		y := b.Y - 2 + r.IntN(max(1, b.H+4))
		btn := monkeyButtons[r.IntN(len(monkeyButtons))]
		mod := tcell.ModNone
		if r.IntN(4) == 0 {
			mod = monkeyMods[r.IntN(len(monkeyMods))]
		}
		e.HandleMouse(tuikittest.Mouse(x, y, btn, mod))
		if btn == tcell.Button1 && !e.HasSelection() {
			place()
		}
		return fmt.Sprintf("mouse %d,%d btn %v mod %v", x, y, btn, mod)
	case n < 74:
		w, h := r.IntN(30), r.IntN(10)
		e.SetBounds(r.IntN(3), r.IntN(3), w, h)
		return fmt.Sprintf("SetBounds %dx%d", w, h)
	case n < 76:
		v := !e.WrapMode()
		e.SetWrapMode(v)
		return fmt.Sprintf("SetWrapMode(%v)", v)
	case n < 80:
		t := randomMonkeyText(r)
		e.Paste(t)
		return fmt.Sprintf("Paste(%q)", t)
	case n < 82:
		if !e.HasSelection() {
			e.CutLine()
			return "CutLine"
		}
		e.Cut()
		return "Cut"
	case n < 85:
		opts := monkeySearches[r.IntN(len(monkeySearches))]
		if err := e.SetSearch(opts); err != nil {
			return fmt.Sprintf("SetSearch(%+v) err %v", opts, err)
		}
		// A fresh scope: the operation below is checked against it, not the old one.
		m.scope, _ = scopeSplit(e)
		switch r.IntN(4) {
		case 0:
			e.FindNext(1)
			return fmt.Sprintf("SetSearch(%+v) FindNext(1)", opts)
		case 1:
			e.FindNext(-1)
			return fmt.Sprintf("SetSearch(%+v) FindNext(-1)", opts)
		case 2:
			e.ReplaceCurrent()
			return fmt.Sprintf("SetSearch(%+v) ReplaceCurrent", opts)
		default:
			e.ReplaceAll()
			return fmt.Sprintf("SetSearch(%+v) ReplaceAll", opts)
		}
	default:
		return m.action()
	}
}

// action is one of the editor's public commands — what a host's menus call,
// bypassing HandleKey's own selection bookkeeping.
func (m *editorMonkey) action() string {
	r, e := m.r, m.e
	switch r.IntN(18) {
	case 0:
		e.Undo()
		return "Undo"
	case 1:
		e.Redo()
		return "Redo"
	case 2:
		e.DuplicateLines()
		return "DuplicateLines"
	case 3:
		e.DeleteLines()
		return "DeleteLines"
	case 4:
		e.MoveLinesUp()
		return "MoveLinesUp"
	case 5:
		e.MoveLinesDown()
		return "MoveLinesDown"
	case 6:
		e.IndentLines()
		return "IndentLines"
	case 7:
		e.DedentLines()
		return "DedentLines"
	case 8:
		e.ToggleLineComments()
		return "ToggleLineComments"
	case 9:
		e.UppercaseSelection()
		return "UppercaseSelection"
	case 10:
		e.LowercaseSelection()
		return "LowercaseSelection"
	case 11:
		t := randomMonkeyText(r)
		e.ReplaceText(t)
		return fmt.Sprintf("ReplaceText(%q)", t)
	case 12:
		t := randomMonkeyText(r)
		e.ReplaceSelectedLines(t)
		return fmt.Sprintf("ReplaceSelectedLines(%q)", t)
	case 13:
		row := r.IntN(e.doc.Len()+4) - 2
		e.GoToLine(row)
		return fmt.Sprintf("GoToLine(%d)", row)
	case 14:
		e.SelectAll()
		return "SelectAll"
	case 15:
		n := e.doc.Len()
		ar, rw := r.IntN(n+2)-1, r.IntN(n+2)-1
		ac, c := r.IntN(12)-1, r.IntN(12)-1
		e.SelectRange(ar, ac, rw, c)
		return fmt.Sprintf("SelectRange(%d,%d,%d,%d)", ar, ac, rw, c)
	case 16:
		e.ClearSearch()
		return "ClearSearch"
	default:
		e.ClearSelection()
		return "ClearSelection"
	}
}

// check is the per-step invariant: everything that reads the cursor or the
// selection survives, and both lie inside the document. An InSelection scope
// lies inside it too and still covers the text it covered: a step changed the
// text inside the scope or the text around it, never both, so a scope left
// behind by an edit around it (which then names other text, and Replace All
// rewrites what the user did not select) fails.
func (m *editorMonkey) check() error {
	e := m.e
	e.Draw(m.s)
	scope, err := scopeSplit(e)
	if err != nil {
		return err
	}
	if prev := m.scope; prev != nil && scope != nil && prev.inside != scope.inside &&
		(prev.before != scope.before || prev.after != scope.after) {
		return fmt.Errorf("search scope drifted: inside %q -> %q, before %q -> %q, after %q -> %q",
			prev.inside, scope.inside, prev.before, scope.before, prev.after, scope.after)
	}
	m.scope = scope
	e.DrawOverlay(m.s)
	_ = e.SelectedText()
	_, _ = e.SelectedLinesText()
	_ = e.WordAtCursor()
	if e.HasSelection() {
		_ = e.SelectionTopRow()
	}
	n := e.doc.Len()
	if n < 1 {
		return fmt.Errorf("document has %d lines", n)
	}
	if e.cursorRow < 0 || e.cursorRow >= n {
		return fmt.Errorf("cursor row %d outside [0,%d)", e.cursorRow, n)
	}
	if l := len(e.doc.Line(e.cursorRow)); e.cursorCol < 0 || e.cursorCol > l {
		return fmt.Errorf("cursor col %d outside [0,%d] on row %d", e.cursorCol, l, e.cursorRow)
	}
	if line := e.doc.Line(e.cursorRow); m.placed && !onClusterBoundary(line, e.cursorCol) {
		return fmt.Errorf("caret at col %d is inside a cluster of row %d %q", e.cursorCol, e.cursorRow, string(line))
	}
	if e.selecting {
		if e.selAnchorRow < 0 || e.selAnchorRow >= n {
			return fmt.Errorf("selection anchor row %d outside [0,%d)", e.selAnchorRow, n)
		}
		// A block selection is rune-indexed per row and may sit past a short
		// row's end (a ragged edge); only a linear anchor must be in its row.
		if l := len(e.doc.Line(e.selAnchorRow)); !e.selBlock && (e.selAnchorCol < 0 || e.selAnchorCol > l) {
			return fmt.Errorf("selection anchor col %d outside [0,%d] on row %d", e.selAnchorCol, l, e.selAnchorRow)
		}
	}
	if e.HasBlockSelection() {
		if err := checkBlockRectangular(e); err != nil {
			return err
		}
	}
	return nil
}

// onClusterBoundary reports whether col is the start of a grapheme cluster of
// line, or its end.
func onClusterBoundary(line []rune, col int) bool {
	i := 0
	for i < col {
		i = core.NextGrapheme(line, i)
	}
	return i == col
}

// checkBlockRectangular reports a block selection whose rows don't cover the
// same display columns: each row's span must reach the block's edges (clamped to
// the row's width) and pass them by at most a wide glyph or a tab straddling one. A
// zero-width block must be empty on every row.
func checkBlockRectangular(e *Editor) error {
	loX, hiX := e.blockXBounds()
	top, bot := e.blockRows()
	for row := top; row <= bot; row++ {
		lo, hi, ok := e.selectionRangeForLine(row)
		if !ok {
			return fmt.Errorf("block row %d not in the selection", row)
		}
		line := e.doc.Line(row)
		w := e.doc.tabs.runesWidth(line)
		sx, ex := e.doc.tabs.columnOfRune(line, lo), e.doc.tabs.columnOfRune(line, hi)
		// How far past an edge a straddling cluster reaches: a wide glyph, or a tab.
		over := max(1, e.doc.tabs.tab-1)
		if hiX == loX { // a zero-width caret: empty on every row, at its column or a straddling glyph's start
			if lo != hi || sx > min(loX, w) || sx < min(loX, w)-over {
				return fmt.Errorf("zero-width block row %d %q covers columns [%d,%d), caret is at %d", row, string(line), sx, ex, loX)
			}
			continue
		}
		if sx > min(loX, w) || ex < min(hiX, w) || sx < min(loX, w)-over || ex > max(hiX+over, sx) {
			return fmt.Errorf("block row %d %q covers columns [%d,%d), block is [%d,%d)", row, string(line), sx, ex, loX, hiX)
		}
	}
	return nil
}

func (m *editorMonkey) fail(t *testing.T, seed uint64, why any) {
	t.Helper()
	tail := m.ops[max(0, len(m.ops)-25):]
	t.Fatalf("seed %d, op %d: %v\nlast operations:\n  %s", seed, len(m.ops), why, strings.Join(tail, "\n  "))
}

func TestEditorSurvivesRandomOperations(t *testing.T) {
	seeds := uint64(editorMonkeySeeds)
	if testing.Short() {
		seeds /= 10
	}
	for seed := range seeds {
		runEditorMonkey(t, seed)
	}
}

func runEditorMonkey(t *testing.T, seed uint64) {
	t.Helper()
	m := &editorMonkey{
		r: rand.New(rand.NewPCG(seed, 0x6d6f6e6b6579)),
		e: NewEditor(nil),
		s: tuikittest.NewScreen(40, 14),
	}
	if seed%2 == 1 {
		m.e.SetTabExpansion(quotedSpans)
	}
	m.e.SetMarkInvisibles(seed%4 >= 2)
	m.e.SetText(monkeyText)
	m.e.SetLineComment("--")
	m.e.SetBounds(0, 0, 30, 10)
	m.e.Focus(true)
	initial := m.e.Text()

	var failure any
	func() {
		defer func() {
			if p := recover(); p != nil {
				failure = fmt.Sprintf("panic: %v\n%s", p, debug.Stack())
			}
		}()
		for range editorMonkeyOps {
			m.ops = append(m.ops, m.step())
			if err := m.check(); err != nil {
				failure = err
				return
			}
		}
		// Undo everything from the newest state, then redo it all.
		for len(m.e.redoStack) > 0 {
			m.e.Redo()
		}
		final, steps := m.e.Text(), len(m.e.undoStack)
		full := steps == maxUndoSteps // the oldest steps may be gone
		for range steps {
			m.e.Undo()
		}
		m.ops = append(m.ops, "Undo × all")
		if err := m.check(); err != nil {
			failure = err
		} else if got := m.e.Text(); !full && got != initial {
			failure = fmt.Errorf("undoing everything left %q, want %q", got, initial)
		}
		for range steps {
			m.e.Redo()
		}
		if got := m.e.Text(); failure == nil && got != final {
			failure = fmt.Errorf("redoing everything left %q, want %q", got, final)
		}
	}()
	if failure != nil {
		m.fail(t, seed, failure)
	}
}
