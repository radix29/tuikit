package widgets

import (
	"slices"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/theme"
)

// InputField is a single-line text input control.
//
// value is indexed by rune but drawn in terminal columns (a CJK ideograph or
// emoji takes two, a combining mark none). cursor and selAnchor are rune indices,
// scroll is a column offset, and conversions go through core.ColumnOfRune or
// core.RuneIndexAtColumn: treating a rune index as a column puts the caret one
// column left of its character.
type InputField struct {
	rect     core.Rect
	value    []rune
	cursor   int // rune index
	scroll   int // terminal columns scrolled off to the left
	focused  bool
	password bool   // mask characters with *
	label    string // optional inline label drawn to the left

	// Selection (Shift+movement or the mouse), and Copy/Paste support.
	selecting     bool
	selAnchor     int
	mouseDragging bool

	// clicks pairs fresh Button1 presses on one rune index into the double-click
	// that selects a word.
	clicks core.ClickTracker[int]
	// dragWord is the word a double-click selected, while its button is held; the
	// drag extends from it by whole words (extendWordTo).
	dragWord fieldWord

	// disabled fields refuse input and draw greyed out. The zero value is
	// enabled.
	disabled bool

	// rightAligned draws a value that fits flush against the right bracket
	// (alignPad); a longer one scrolls exactly as a left-aligned field does.
	rightAligned bool

	// onToolbar draws the label on the toolbar ground instead of the dialog
	// one, for a field hosted on a toolbar row (a Find or Filter bar).
	onToolbar bool
	// toolbarGround, when set, replaces the toolbar ground under the label:
	// a bar that belongs to a selected tool cell takes that cell's look.
	toolbarGround    tcell.Style
	hasToolbarGround bool

	// kind restricts what typing and Paste may insert (SetInputKind). The zero
	// value, InputText, accepts anything.
	kind InputKind

	// history is what Undo and Redo walk (input_undo.go).
	history fieldHistory

	// OnChange fires after a key, Cut, Paste, Undo or Redo changes the value, with
	// the new value. SetValue never fires it: a host setting the value already knows.
	OnChange func(value string)
}

// NewInputField creates an InputField with an optional inline label.
// w is the visible width of the input area (excluding label and brackets).
func NewInputField(label string, w int, password bool) *InputField {
	return new(InputField{label: label, rect: core.Rect{W: w}, password: password})
}

// Label returns the inline label the field was created with, padded as the
// caller padded it. Fixed at construction.
func (f *InputField) Label() string { return f.label }

// SetBounds positions the widget. The label is drawn at (x,y); the input
// box starts immediately after the label.
func (f *InputField) SetBounds(x, y int) { f.rect.X, f.rect.Y = x, y }

// Bounds returns the drawn field: one row, label through the closing bracket.
// A caller positions related UI from it (an autocomplete list beneath the
// field); InputX is where the editable box starts.
func (f *InputField) Bounds() core.Rect {
	return core.Rect{X: f.rect.X, Y: f.rect.Y, W: f.inputX() - f.rect.X + f.rect.W + 2, H: 1}
}

// InputX returns the x coordinate of the input box itself (after the
// label), for positioning an overlay directly under the editable area
// rather than under the label.
func (f *InputField) InputX() int { return f.inputX() }

// Width returns the input box's visible width (excluding label and
// brackets), as passed to NewInputField or SetWidth.
func (f *InputField) Width() int { return f.rect.W }

// SetWidth changes the input box's visible width. It doesn't chase the caret
// as an edit does: a layout pass calling it per frame would undo ShowFromStart.
// A widened box only stops scrolling past the value's end.
func (f *InputField) SetWidth(w int) {
	if w = max(1, w); w == f.rect.W {
		return
	}
	f.rect.W = w
	runes := f.displayRunes()
	if last := core.ColumnOfRune(runes, len(runes)) - f.rect.W + 1; f.scroll > last {
		f.scroll = max(0, last)
	}
}

// HitTest reports whether (mx,my) falls within the input box (including
// brackets), useful for click-to-focus handling.
func (f *InputField) HitTest(mx, my int) bool {
	ix := f.inputX()
	return my == f.rect.Y && mx >= ix && mx <= ix+f.rect.W+1
}

// Value returns the current text content.
func (f *InputField) Value() string { return string(f.value) }

// SetValue sets the text and moves the cursor to the end. Any selection is
// dropped: a stale anchor past the end of a shorter new value paints the blanks
// beyond it as selected. The undo history is dropped too (see Undo).
func (f *InputField) SetValue(v string) {
	f.history = fieldHistory{}
	f.value = []rune(v)
	f.cursor = len(f.value)
	f.selecting = false
	f.selAnchor = f.cursor
	f.adjustScroll()
}

// ShowFromStart scrolls the view to the field's first column, leaving value and
// caret. A caller pre-filling a field uses it: SetValue leaves the view on the
// tail, right for a Destination path (the file name matters) but wrong for the
// server-name field, where users pick by the first few characters.
// The caret is off screen on a focused field until the first key
// (adjustScroll); the focus border still shows where input goes.
func (f *InputField) ShowFromStart() { f.scroll = 0 }

// Focus sets the focused state. A change ends the word being typed as an undo
// step; a host repeating the present state on each draw doesn't.
func (f *InputField) Focus(v bool) {
	if v != f.focused {
		f.history.run = fieldRun{}
	}
	f.focused = v
}

func (f *InputField) Focused() bool { return f.focused }

// SetEnabled toggles whether the field accepts input. A disabled field draws
// greyed and refuses keys and clicks (one that only stopped accepting input
// would look like a live field ignoring the user).
func (f *InputField) SetEnabled(v bool) { f.disabled = !v }

// Enabled reports whether the field accepts input.
func (f *InputField) Enabled() bool { return !f.disabled }

// SetRightAligned makes the field draw a value that fits against the right
// edge of the box, as a number column does; a value wider than the box scrolls
// as usual. Editing and the caret are unchanged: only the drawn position moves.
// A numeric SetInputKind turns it on.
func (f *InputField) SetRightAligned(v bool) { f.rightAligned = v }

// RightAligned reports whether SetRightAligned is on.
func (f *InputField) RightAligned() bool { return f.rightAligned }

// SetOnToolbar draws the label on the toolbar ground (MenuBar, Text) rather
// than the dialog one, for a field hosted on a toolbar row.
func (f *InputField) SetOnToolbar(v bool) { f.onToolbar = v }

// SetToolbarGround sets the label ground of an on-toolbar field, for a bar
// painted in something other than MenuBar (theme.StyleToolCellSelected under
// the cell that opened it). It implies SetOnToolbar(true).
func (f *InputField) SetToolbarGround(ground tcell.Style) {
	f.onToolbar = true
	f.toolbarGround, f.hasToolbarGround = ground, true
}

// alignPad is how many blank columns Draw puts before the value, and
// HandleMouse takes off a click's column, so the two agree on where each
// character sits. Zero unless right-aligned and the value fits. Focus doesn't
// change it: the value stays flush right, and the end-of-value caret is drawn
// on the closing bracket instead (endCaretCells).
func (f *InputField) alignPad(runes []rune) int {
	if !f.rightAligned {
		return 0
	}
	return max(f.rect.W-core.ColumnOfRune(runes, len(runes)), 0)
}

// endCaretCells is how many box columns the caret takes at the end of the
// value: one, a block past the last character, or none when right-aligned,
// where it sits on the closing bracket so the digits needn't move to make room.
func (f *InputField) endCaretCells() int {
	if f.rightAligned {
		return 0
	}
	return 1
}

// InputKind restricts which values typing and Paste can produce in an
// InputField. It is an input filter, not a validator: a partial entry such as
// "-" or "1." is let through (the user is mid-number), so a host still
// validates the final value (range, emptiness) as it would without it.
type InputKind int

const (
	// InputText accepts any text (the default).
	InputText InputKind = iota
	// InputDigits accepts only the digits 0-9: a non-negative whole number.
	InputDigits
	// InputInteger accepts digits with an optional leading '-'.
	InputInteger
	// InputDecimal accepts an optional leading '-', digits and one '.'.
	InputDecimal
)

// accepts reports whether v is a value (complete or partial) the kind allows.
// Only ASCII digits count: unicode.IsDigit would let Arabic-Indic or fullwidth
// digits in, which no number parser downstream accepts.
func (k InputKind) accepts(v []rune) bool {
	if k == InputText {
		return true
	}
	dot := false
	for i, r := range v {
		switch {
		case r >= '0' && r <= '9':
		case r == '-' && i == 0 && k != InputDigits:
		case r == '.' && !dot && k == InputDecimal:
			dot = true
		default:
			return false
		}
	}
	return true
}

// SetInputKind restricts what typing and Paste may insert. A keystroke whose
// result the kind refuses is swallowed (consumed, value unchanged), and so is a
// whole Paste: pasting half of "1,024" would enter a different number. SetValue
// is not filtered: the host owns what it sets. Changing the kind leaves the
// current value as it is, and drops the undo history: its values were typed
// under the old kind.
//
// A numeric kind also right-aligns the field (SetRightAligned), as a number
// column is: a host would otherwise have to remember the pair, and a number
// field left-aligned beside right-aligned ones reads as misplaced. Call
// SetRightAligned(false) afterwards to opt out. InputText leaves the alignment
// as it is.
func (f *InputField) SetInputKind(k InputKind) {
	if k != f.kind {
		f.history = fieldHistory{}
	}
	f.kind = k
	if k != InputText {
		f.rightAligned = true
	}
}

// InputKind returns the kind set by SetInputKind.
func (f *InputField) InputKind() InputKind { return f.kind }

// HasSelection reports whether there is a non-empty active selection.
func (f *InputField) HasSelection() bool {
	return f.selecting && f.selAnchor != f.cursor
}

// ClearSelection drops any active selection without affecting the cursor.
func (f *InputField) ClearSelection() { f.selecting = false }

// SelectAll selects the entire field contents.
func (f *InputField) SelectAll() {
	f.selecting = true
	f.selAnchor = 0
	f.cursor = len(f.value)
	f.adjustScroll()
}

// selectionBounds returns the selection endpoints ordered start <= end.
func (f *InputField) selectionBounds() (start, end int) {
	if f.selAnchor <= f.cursor {
		return f.selAnchor, f.cursor
	}
	return f.cursor, f.selAnchor
}

// SelectedText returns the currently selected text, or "" if none. A password
// field always returns "": the mask covers the drawing only, and handing the
// plaintext to Copy would put it on the OS clipboard (or, over SSH, through
// OSC 52 into the terminal). Desktop password boxes refuse Copy the same way.
func (f *InputField) SelectedText() string {
	if !f.HasSelection() || f.password {
		return ""
	}
	start, end := f.selectionBounds()
	start = core.Clamp(start, 0, len(f.value))
	end = core.Clamp(end, 0, len(f.value))
	return string(f.value[start:end])
}

// deleteSelection removes the selected text (if any) and moves the cursor
// to where the selection started.
func (f *InputField) deleteSelection() {
	if !f.HasSelection() {
		return
	}
	start, end := f.selectionBounds()
	start = core.Clamp(start, 0, len(f.value))
	end = core.Clamp(end, 0, len(f.value))
	f.value = append(f.value[:start], f.value[end:]...)
	f.cursor = start
	f.selecting = false
}

// Cut returns the selected text and removes it — Ctrl+X's copy-then-delete.
// Returns "" with nothing deleted if there is no selection, in a disabled field
// (which refuses every edit, as it refuses keys), or in a password field, which
// refuses Cut for the reason SelectedText refuses Copy (deleting text the
// clipboard never received would just lose it).
func (f *InputField) Cut() string {
	if !f.CanCut() {
		return ""
	}
	before := f.state()
	text := f.SelectedText()
	f.deleteSelection()
	// deleteSelection leaves the scroll alone (HandleKey adjusts once at its
	// end): cutting a tail the view sat on drew the field blank, caret off screen.
	f.adjustScroll()
	f.record(before, fieldRun{}, fieldEdit{})
	f.changed()
	return text
}

// firstNonBlankLine returns the first line of text holding a non-whitespace
// character, without its line break. A clipboard that opens with a blank line
// (a multi-line cell, a selection dragged from the line above) would otherwise
// paste its empty first line, i.e. nothing. A whitespace-only first line is
// skipped when a later line has content ("  \n x" pastes " x": decided, the
// rule is "skip lines with no content"). When no line has any, the first line
// is returned as it is, so pasting a lone space or tab still works.
func firstNonBlankLine(text string) string {
	first := text
	if nl := strings.IndexAny(text, "\r\n"); nl >= 0 {
		first = text[:nl]
	}
	for text != "" {
		line := text
		rest := ""
		if nl := strings.IndexAny(text, "\r\n"); nl >= 0 {
			line, rest = text[:nl], text[nl+1:]
		}
		if strings.TrimFunc(line, func(r rune) bool { return unicode.IsSpace(r) || isInvisible(r) }) != "" {
			return line
		}
		text = rest
	}
	return first
}

// isInvisible reports whether r is a character Paste drops for having no width
// and no meaning in a one-line value: the byte order mark and the zero-width
// space. U+200D is not one: emoji sequences are joined by it.
func isInvisible(r rune) bool { return r == '\ufeff' || r == '\u200b' }

// Paste inserts text at the cursor, replacing any selection. InputField is
// single-line, so only the first non-blank line of text is used (leading blank
// or whitespace-only lines are skipped). A TAB becomes one space
// (what DrawTextLine shows for it) and every other control character is
// dropped: typing cannot enter them, Draw skips them as zero-width, so kept
// they rode along invisibly in the value — a grid row pasted into a server
// name or a filter carried TABs the user could not see. So are the characters
// isInvisible names: a server name copied from a web page carried one and
// failed to connect. A disabled field takes nothing: it keeps its place in a
// focus ring, so Ctrl+V can reach it.
func (f *InputField) Paste(text string) {
	if f.disabled {
		return
	}
	text = firstNonBlankLine(text)
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r), isInvisible(r):
			return -1
		}
		return r
	}, text)
	if f.kind != InputText {
		// A number copied from a grid cell or a document often carries blanks.
		text = strings.TrimSpace(text)
	}
	if text == "" {
		return
	}
	if f.kind != InputText {
		start, end := f.cursor, f.cursor
		if f.HasSelection() {
			start, end = f.selectionBounds()
		}
		cand := slices.Concat(f.value[:start], []rune(text), f.value[end:])
		if !f.kind.accepts(cand) {
			return
		}
	}
	before := f.state()
	if f.HasSelection() {
		f.deleteSelection()
	}
	// A click leaves the selection armed with its anchor at the click point
	// (Shift+arrow extends from it). Left armed, moving the cursor past the paste
	// made the pasted text the selection, and the next key typed replaced it.
	f.selecting = false
	pasted := []rune(text)
	newVal := make([]rune, 0, len(f.value)+len(pasted))
	newVal = append(newVal, f.value[:f.cursor]...)
	newVal = append(newVal, pasted...)
	newVal = append(newVal, f.value[f.cursor:]...)
	f.value = newVal
	f.cursor += len(pasted)
	f.adjustScroll()
	if string(f.value) != before.value { // the selection pasted over itself is no edit
		f.record(before, fieldRun{}, fieldEdit{})
	}
	f.changed()
}

// CanCopy, CanCut and CanPaste implement core.ClipboardTarget. A disabled
// field can still be copied from (it is greyed, not hidden), never edited; a
// password field hands nothing over.
func (f *InputField) CanCopy() bool  { return f.HasSelection() && !f.password }
func (f *InputField) CanCut() bool   { return f.CanCopy() && !f.disabled }
func (f *InputField) CanPaste() bool { return !f.disabled }
func (f *InputField) CanSelectAll() bool {
	return len(f.value) > 0
}

// changed fires OnChange for an edit that did change the value (Cut and Paste
// always do).
func (f *InputField) changed() {
	if f.OnChange != nil {
		f.OnChange(string(f.value))
	}
}

// inputX returns the x coordinate of the input box (after label).
func (f *InputField) inputX() int {
	if f.label != "" {
		return f.rect.X + core.DisplayWidth(f.label) + 1
	}
	return f.rect.X
}

// Draw renders the label and input box.
func (f *InputField) Draw(s tcell.Screen) {
	p := theme.Active()
	inputStyle := theme.StyleInput()
	grounded := f.onToolbar && f.hasToolbarGround && !f.disabled
	if !f.focused {
		inputStyle = theme.StyleInputInactive()
	}
	if f.onToolbar {
		inputStyle = theme.StyleToolbarInput()
	}
	if grounded {
		// The box is part of the bar: its ground, set off only by the
		// brackets in the label's colour.
		inputStyle = f.toolbarGround.Bold(false)
	}
	if f.disabled {
		inputStyle = theme.StyleControlDisabled()
	}
	if f.label != "" {
		labelBg, labelFg := p.DialogBg, p.DialogText
		if f.onToolbar {
			labelBg, labelFg = p.MenuBar, p.Text
			if f.hasToolbarGround {
				labelBg, labelFg = f.toolbarGround.GetBackground(), f.toolbarGround.GetForeground()
			}
		}
		if f.disabled {
			labelFg = p.DialogTextDim
			if f.onToolbar {
				labelFg = p.TextDisabled
			}
		}
		label := theme.On(labelBg, labelFg)
		if grounded {
			label = f.toolbarGround
		}
		core.DrawText(s, f.rect.X, f.rect.Y, label, f.label)
	}
	ix := f.inputX()
	borderColor := p.InputBorder
	if f.onToolbar {
		// The toolbar ground can differ from the dialog InputBorder was chosen
		// for: the box's own text colour always reads on it.
		borderColor = inputStyle.GetForeground()
	}
	if f.focused && !f.disabled {
		borderColor = p.InputFocused
		if f.onToolbar {
			borderColor = p.BorderActive
		}
	}
	// The brackets share the box's ground, so "[ value ]" reads as one block
	// against whatever surface hosts the field.
	borderStyle := inputStyle.Foreground(borderColor)
	if grounded {
		// BorderActive can be the ground itself (mc's active tab): the
		// brackets keep the label's style, bold included, focused or not.
		borderStyle = f.toolbarGround
	}
	core.PutRune(s, ix, f.rect.Y, '[', borderStyle)
	core.PutRune(s, ix+f.rect.W+1, f.rect.Y, ']', borderStyle)

	runes := f.displayRunes()
	// A right-aligned field's end-of-value caret is past the box: the bracket.
	if f.rightAligned && f.focused && !f.disabled && f.cursor == len(runes) &&
		f.alignPad(runes)+core.ColumnOfRune(runes, len(runes))-f.scroll >= f.rect.W {
		core.PutRune(s, ix+f.rect.W+1, f.rect.Y, ']', theme.StyleInputCaret())
	}
	selStyle := theme.StyleInputSelected()
	cursorStyle := theme.StyleInputCaret()
	if grounded {
		// ActiveBlock can be the ground itself (mc): the caret inverts it.
		cursorStyle = theme.On(f.toolbarGround.GetForeground(), f.toolbarGround.GetBackground())
	}
	hasSel := f.HasSelection()
	selStart, selEnd := 0, 0
	if hasSel {
		selStart, selEnd = f.selectionBounds()
	}

	styleFor := func(i int) tcell.Style {
		if f.focused && !f.disabled && i == f.cursor {
			return cursorStyle
		}
		if hasSel && i >= selStart && i < selEnd {
			return selStyle
		}
		return inputStyle
	}

	// Walk grapheme clusters accumulating display width, not a column per rune: a
	// wide character shifts everything after it and a cluster's width isn't the sum
	// of its runes' ("❤️" is two runes, two columns). Dropping zero-width runes would
	// lose every combining mark. Each cluster is styled by its first rune.
	i, col := 0, 0
	for i < len(runes) {
		end, cw := core.GraphemeAt(runes, i)
		if col+cw > f.scroll {
			break
		}
		col += cw
		i = end
	}
	sx := 0
	// A right-aligned value that fits: blanks first. pad > 0 means the value
	// fits, so scroll is 0 and the straddle case below cannot arise.
	for pad := f.alignPad(runes); sx < pad; sx++ {
		core.PutRune(s, ix+1+sx, f.rect.Y, ' ', inputStyle)
	}
	// A wide cluster straddling the left edge shows only its right-hand cell, not a
	// glyph: blank it.
	if i < len(runes) && col < f.scroll {
		end, cw := core.GraphemeAt(runes, i)
		for c := f.scroll; c < col+cw && sx < f.rect.W; c++ {
			core.PutRune(s, ix+1+sx, f.rect.Y, ' ', styleFor(i))
			sx++
		}
		i = end
	}
	for sx < f.rect.W {
		st := styleFor(i)
		if i >= len(runes) {
			core.PutRune(s, ix+1+sx, f.rect.Y, ' ', st)
			sx++
			i++
			continue
		}
		j, cw := core.GraphemeAt(runes, i)
		if cw == 0 {
			// Combining marks with no base: no cell of their own.
			i = j
			continue
		}
		if sx+cw > f.rect.W {
			// Clipped by the right edge: blanks, never half a glyph (tcell owns both cells
			// of a double-width character).
			for ; sx < f.rect.W; sx++ {
				core.PutRune(s, ix+1+sx, f.rect.Y, ' ', st)
			}
			break
		}
		if j == i+1 {
			core.PutRune(s, ix+1+sx, f.rect.Y, runes[i], st)
		} else {
			// The whole cluster in one cell write, so the terminal joins it.
			s.Put(ix+1+sx, f.rect.Y, string(runes[i:j]), st)
		}
		sx += cw
		i = j
	}
}

// displayRunes is what Draw and click-to-position both measure: the value, or
// one '*' per rune in password mode (same rune count, so indices agree).
func (f *InputField) displayRunes() []rune {
	if f.password {
		return []rune(strings.Repeat("*", len(f.value)))
	}
	return f.value
}

// HandleKey processes keyboard input, returning true only for keys InputField
// acts on; Up/Down, Tab/Backtab, Esc, Enter and plain modifiers return false so
// a caller like propsheet.Form can cycle focus.
func (f *InputField) HandleKey(ev *tcell.EventKey) bool {
	ev = core.NormalizeKey(ev) // Ctrl+A/U/Y/Z match the KeyCtrlA..KeyCtrlZ form
	if !f.focused || f.disabled {
		return false
	}
	switch ev.Key() {
	case tcell.KeyCtrlZ:
		return f.historyKey(ev.Modifiers()&tcell.ModShift != 0)
	case tcell.KeyCtrlY:
		return f.historyKey(true)
	}
	hadSelection := f.HasSelection()
	// Compared after the key rather than flagged per edit, so a new binding
	// can't silently skip the undo history or OnChange.
	before := f.state()
	// edit is set by the keys whose edits join into one undo step.
	var edit fieldEdit

	mods := ev.Modifiers()
	ctrlHeld := mods&tcell.ModCtrl != 0
	shiftHeld := mods&tcell.ModShift != 0
	altHeld := mods&tcell.ModAlt != 0

	isMovementKey := false
	switch ev.Key() {
	case tcell.KeyLeft, tcell.KeyRight, tcell.KeyHome, tcell.KeyEnd:
		isMovementKey = true
	}
	extending := isMovementKey && shiftHeld
	if extending && !f.selecting {
		f.selecting = true
		f.selAnchor = f.cursor
	}
	// dropSelection decides, after the switch, whether to clear the selection. True
	// by default; cases managing the selection themselves clear it.
	dropSelection := !extending
	consumed := true

	switch ev.Key() {
	case tcell.KeyLeft:
		if ctrlHeld {
			f.cursor = f.wordLeft()
		} else if hadSelection && !shiftHeld {
			// Plain Left collapses a selection to its start rather than stepping.
			f.cursor, _ = f.selectionBounds()
		} else if f.cursor > 0 {
			f.cursor = core.PrevGrapheme(f.displayRunes(), f.cursor)
		}
	case tcell.KeyRight:
		if ctrlHeld {
			f.cursor = f.wordRight()
		} else if hadSelection && !shiftHeld {
			// Plain Right collapses a selection to its end rather than stepping.
			_, f.cursor = f.selectionBounds()
		} else if f.cursor < len(f.value) {
			f.cursor = core.NextGrapheme(f.displayRunes(), f.cursor)
		}
	case tcell.KeyHome:
		f.cursor = 0
	case tcell.KeyEnd:
		f.cursor = len(f.value)
	case tcell.KeyCtrlA:
		f.SelectAll()
		dropSelection = false
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		switch {
		case hadSelection:
			f.deleteSelection()
		case ctrlHeld:
			f.deleteWordLeft()
		case f.cursor > 0:
			// The whole cluster, as Left moves over it (see Editor.backspace).
			from := core.PrevGrapheme(f.displayRunes(), f.cursor)
			edit = fieldEdit{fieldRunBackspace, f.value[from], f.value[from]}
			f.value = append(f.value[:from], f.value[f.cursor:]...)
			f.cursor = from
		}
	case tcell.KeyDelete:
		switch {
		case hadSelection:
			f.deleteSelection()
		case ctrlHeld:
			f.deleteWordRight()
		case f.cursor < len(f.value):
			to := min(core.NextGrapheme(f.displayRunes(), f.cursor), len(f.value))
			edit = fieldEdit{fieldRunDelete, f.value[f.cursor], f.value[f.cursor]}
			f.value = append(f.value[:f.cursor], f.value[to:]...)
		}
	case tcell.KeyCtrlU:
		f.value = nil
		f.cursor = 0
	default:
		r := core.EvRune(ev)
		if r != 0 && !ctrlHeld && !altHeld {
			text := core.EvText(ev)
			if f.kind != InputText {
				start, end := f.cursor, f.cursor
				if hadSelection {
					start, end = f.selectionBounds()
				}
				if !f.kind.accepts(slices.Concat(f.value[:start], text, f.value[end:])) {
					// Swallowed, not passed on: a refused letter must not reach a
					// host shortcut, and the selection it would have replaced stays.
					return true
				}
			}
			if hadSelection {
				f.deleteSelection()
			}
			edit = fieldEdit{fieldRunType, text[0], text[len(text)-1]}
			newVal := make([]rune, 0, len(f.value)+len(text))
			newVal = append(newVal, f.value[:f.cursor]...)
			newVal = append(newVal, text...)
			f.value = append(newVal, f.value[f.cursor:]...)
			f.cursor += len(text)
		} else {
			consumed = false
		}
	}
	if !consumed {
		return false
	}
	if dropSelection {
		f.selecting = false
	}
	f.adjustScroll()
	run := f.history.run
	f.history.run = fieldRun{}
	if string(f.value) != before.value {
		if hadSelection {
			run = fieldRun{} // replacing a selection starts a step
		}
		f.record(before, run, edit)
		f.changed()
	}
	return true
}

// wordLeft and wordRight are the Ctrl+Left/Right (and Ctrl+Backspace/Delete)
// targets. A password field is one word: stopping at the hidden value's spaces
// and punctuation would reveal where they are.
func (f *InputField) wordLeft() int {
	if f.password {
		return 0
	}
	return core.WordBoundaryLeft(f.value, f.cursor)
}

func (f *InputField) wordRight() int {
	if f.password {
		return len(f.value)
	}
	return core.WordBoundaryRight(f.value, f.cursor)
}

// deleteWordLeft removes the word to the left of the cursor (Ctrl+
// Backspace).
func (f *InputField) deleteWordLeft() {
	left := f.wordLeft()
	f.value = append(f.value[:left], f.value[f.cursor:]...)
	f.cursor = left
}

// deleteWordRight removes the word to the right of the cursor (Ctrl+
// Delete).
func (f *InputField) deleteWordRight() {
	right := f.wordRight()
	f.value = append(f.value[:f.cursor], f.value[right:]...)
}

// fieldWord is the word [start, end) a double-click selected in value. The zero
// value is none.
type fieldWord struct {
	ok         bool
	start, end int
	value      string
}

// pressText is a fresh Button1 press at rune index col. A plain press places the
// cursor and arms the anchor there; Shift keeps the active anchor (or the cursor
// before the press) and moves only the cursor; a second plain press on the same
// character selects its word. The rules are Editor.pressText's.
func (f *InputField) pressText(col int, ev *tcell.EventMouse) {
	f.dragWord = fieldWord{}
	f.history.run = fieldRun{} // a click away and back must not rejoin it
	if ev.Modifiers() != tcell.ModNone {
		f.clicks.Record(col, ev.When())
	} else if f.clicks.Press(col, ev.When()) {
		f.selectWordAt(col)
		return
	}
	if ev.Modifiers()&tcell.ModShift == 0 {
		f.selAnchor = col
	} else if !f.selecting {
		f.selAnchor = f.cursor
	}
	f.selecting = true
	f.cursor = col
}

// wordAt returns the word at rune index col. A password field is one word, as
// for wordLeft.
func (f *InputField) wordAt(col int) (start, end int, ok bool) {
	if f.password {
		return 0, len(f.value), len(f.value) > 0
	}
	return core.WordBoundsAt(f.value, col)
}

// selectWordAt selects the word at col, or where there is none places the
// cursor with its anchor armed, as a single click does.
func (f *InputField) selectWordAt(col int) {
	f.selecting = true
	start, end, ok := f.wordAt(col)
	if !ok {
		f.selAnchor, f.cursor = col, col
		return
	}
	f.selAnchor, f.cursor = start, end
	f.dragWord = fieldWord{ok: true, start: start, end: end, value: string(f.value)}
}

// extendWordTo selects from the double-clicked word to col, taking the word
// under it whole: the clicked word stays selected whichever way the drag goes.
func (f *InputField) extendWordTo(col int) {
	w := f.dragWord
	before := col < w.start
	if start, end, ok := f.wordAt(col); ok && col >= start && col < end {
		if before {
			col = start
		} else {
			col = end
		}
	}
	if before {
		f.selAnchor, f.cursor = w.end, col
	} else {
		f.selAnchor, f.cursor = w.start, max(col, w.end)
	}
}

// HandleMouse handles click-to-position, Shift+click to extend, double-click to
// select a word, and the selection drag after each.
func (f *InputField) HandleMouse(ev *tcell.EventMouse) bool {
	// Refused before the release branch: a disabled field never latched a press,
	// so it has no drag to end.
	if f.disabled {
		return false
	}
	if ev.Buttons() == tcell.ButtonNone {
		wasDragging := f.mouseDragging
		f.mouseDragging = false
		return wasDragging
	}
	// Once the press is latched the gesture is this field's until release, so
	// motion is consumed wherever the pointer went; hit-testing would freeze the
	// selection when it leaves the box. Reachable only when the host forwards
	// off-rect motion here.
	if !f.mouseDragging && !f.HitTest(ev.Position()) {
		return false
	}
	if ev.Buttons() != tcell.Button1 {
		return false
	}
	mx, _ := ev.Position()
	ix := f.inputX()
	// mx-ix-1 is a column offset while the cursor is a rune index; converting keeps
	// a click on its character once the field holds a wide rune.
	// A click in a right-aligned field's leading blanks clamps to the start.
	runes := f.displayRunes()
	col := core.Clamp(core.RuneIndexAtColumn(runes, f.scroll+(mx-ix-1-f.alignPad(runes))), 0, len(f.value))
	switch {
	case !f.mouseDragging:
		f.mouseDragging = true
		f.pressText(col, ev)
	case f.dragWord.ok && f.dragWord.value == string(f.value):
		f.extendWordTo(col)
	default:
		// Also after an edit under a held word drag, which leaves the word's
		// indices meaningless.
		f.cursor = col
	}
	f.adjustScroll()
	return true
}

// CancelMouseDrag drops the drag latch without moving the cursor or touching
// the selection (core.DragCanceller). A press it
// cuts short can't be half of a double-click: a drag begun right after a resize
// or in a dialog's next showing selected the word. One already released still
// can: the propsheet rows call this after every release, and forgetting it there
// left their fields without a double-click.
func (f *InputField) CancelMouseDrag() {
	if f.mouseDragging {
		f.clicks.Reset()
	}
	f.mouseDragging = false
}

// adjustScroll keeps the caret inside the visible box, in display columns so a
// field of wide characters scrolls twice as far per caret step.
//
// The caret's whole cluster must fit, not just its first column: Draw blanks a
// double-width cluster that starts in the last column (tcell owns both cells),
// so the caret would sit on a blank cell and Delete would remove a character
// the user cannot see. At the end of the value the caret is a one-cell block.
func (f *InputField) adjustScroll() {
	runes := f.displayRunes()
	col := core.ColumnOfRune(runes, f.cursor)
	cw := f.endCaretCells()
	if f.cursor < len(runes) {
		_, cw = core.GraphemeAt(runes, f.cursor)
		cw = max(cw, 1)
	}
	if col+cw > f.scroll+f.rect.W {
		f.scroll = col + cw - f.rect.W
	}
	// A box narrower than the cluster shows its start, never scrolls past it.
	if col < f.scroll {
		f.scroll = col
	}
	// Keeping the caret visible isn't enough: replacing a long value with a short
	// one leaves the caret at the new end, and the rule above scrolls the window to
	// start exactly there, past every character, drawing blank over a set value.
	if last := core.ColumnOfRune(runes, len(runes)) - f.rect.W + f.endCaretCells(); f.scroll > last {
		f.scroll = last
	}
	f.scroll = max(f.scroll, 0)
}
