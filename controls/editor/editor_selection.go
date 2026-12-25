package editor

import (
	"strings"

	"github.com/radix29/tuikit/core"
)

// ---------------------------------------------------------------------------
// Selection and clipboard (Cut/Paste) for Editor
// ---------------------------------------------------------------------------

// HasSelection reports whether there is a non-empty active selection.
func (e *Editor) HasSelection() bool {
	if !e.selecting {
		return false
	}
	return e.selAnchorRow != e.cursorRow || e.selAnchorCol != e.cursorCol
}

// HasBlockSelection reports whether the active selection is a block (column)
// selection — one a line-oriented rewrite (ReplaceSelectedLines) refuses.
func (e *Editor) HasBlockSelection() bool { return e.HasSelection() && e.selBlock }

// SelectionTopRow returns the line SelectedText's first line comes from (a block
// selection's top row too), or the cursor's line with no selection. A host
// running the selection uses it to map a line of the text back to the document.
func (e *Editor) SelectionTopRow() int {
	if !e.HasSelection() {
		return e.cursorRow
	}
	return min(e.selAnchorRow, e.cursorRow)
}

// SelectionStartCol returns the rune column of row where SelectedText's part of
// that row begins: the start column on a stream selection's first row and 0 on
// its later rows; a block selection's left edge mapped onto row's own runes. ok
// is false when row holds no part of the selection. With SelectionTopRow it lets
// a host running the selection map a position in the text back to the document
// (a server error's character offset onto the editor's line and column).
func (e *Editor) SelectionStartCol(row int) (col int, ok bool) {
	start, _, ok := e.selectionRangeForLine(row)
	return start, ok
}

// ClearSelection drops any active selection without affecting the cursor.
func (e *Editor) ClearSelection() { e.selecting, e.selBlock = false, false }

// wordSpan is the word [start, end) of row a double-click selected, at the
// document version it did. The zero value is none.
type wordSpan struct {
	ok              bool
	row, start, end int
	version         uint64
}

// SetWordRune sets which runes make up a word picked whole: by a double-click,
// and by WordAtCursor. A language whose names hold '@' or '#' would otherwise
// have them cut. Ctrl+arrow and the whole-word search keep core.IsWordRune. nil,
// the default, is core.IsWordRune here too.
func (e *Editor) SetWordRune(is func(r rune) bool) { e.wordRune = is }

func (e *Editor) isWordRune(r rune) bool {
	if e.wordRune != nil {
		return e.wordRune(r)
	}
	return core.IsWordRune(r)
}

// wordBoundsAt is core.WordBoundsAt on line row, by the editor's word rule.
func (e *Editor) wordBoundsAt(row, col int) (start, end int, ok bool) {
	return core.WordBoundsBy(e.doc.Line(row), col, e.isWordRune)
}

// extendWordTo selects from the double-clicked word to (row, col), taking the
// word under it whole: the clicked word stays selected whichever way the drag
// goes, and a drag within it changes nothing.
func (e *Editor) extendWordTo(row, col int) {
	w := e.dragWord
	before := row < w.row || (row == w.row && col < w.start)
	if start, end, ok := e.wordBoundsAt(row, col); ok && col >= start && col < end {
		if before {
			col = start
		} else {
			col = end
		}
	}
	if before {
		e.selAnchorRow, e.selAnchorCol = w.row, w.end
	} else {
		e.selAnchorRow, e.selAnchorCol = w.row, w.start
		if row == w.row {
			col = max(col, w.end)
		}
	}
	e.cursorRow, e.cursorCol = row, col
}

// selectWordAt selects the word under (row, col), a double-click's result (see
// HandleMouse). A position with no word (whitespace between words, past the end
// of an empty line) just places the cursor there, its anchor armed as a single
// click arms it, so a drag from it selects.
func (e *Editor) selectWordAt(row, col int) {
	e.cursorRow, e.cursorCol = row, col
	e.selBlock = false
	start, end, ok := e.wordBoundsAt(row, col)
	e.selecting = true
	if !ok {
		e.selAnchorRow, e.selAnchorCol = row, col
		e.desiredCol = e.doc.tabs.columnOfRune(e.doc.Line(row), col)
		return
	}
	e.selAnchorRow, e.selAnchorCol = row, start
	e.dragWord = wordSpan{ok: true, row: row, start: start, end: end, version: e.doc.Version()}
	e.cursorCol = end
	e.desiredCol = e.doc.tabs.columnOfRune(e.doc.Line(row), end)
	e.ensureCursorVisible()
}

// selectLine selects row with its line break, the caret at the start of the next
// line; the last line, which has none, up to its end.
func (e *Editor) selectLine(row int) {
	if row+1 < e.doc.Len() {
		e.SelectRange(row, 0, row+1, 0)
	} else {
		e.SelectRange(row, 0, row, len(e.doc.Line(row)))
	}
}

// selectionBounds returns the selection endpoints ordered start <= end in
// document order (anchor and cursor can be either way round).
func (e *Editor) selectionBounds() (startRow, startCol, endRow, endCol int) {
	ar, ac := e.selAnchorRow, e.selAnchorCol
	cr, cc := e.cursorRow, e.cursorCol
	if ar < cr || (ar == cr && ac <= cc) {
		return ar, ac, cr, cc
	}
	return cr, cc, ar, ac
}

// blockXBounds returns the [loX, hiX) display-column range shared by every row
// of a block (column) selection, ordered lo <= hi. The corners are rune indices
// into their own rows, so each is converted on its own row: a block is a
// rectangle on screen, and slicing every row at the corners' rune indices drifts
// as soon as a row holds a wide (CJK, emoji) or zero-width (combining) rune.
// Unlike selectionBounds's document-order pairing, a block's row and column
// orders are independent: anchor (5,3), cursor (2,10) spans rows 2-5 at columns
// 3-10, not "backwards".
//
// A zero-width block left by a block edit is its stored column (blockCaret),
// never the corners' columns, which can disagree by a straddling wide glyph.
func (e *Editor) blockXBounds() (loX, hiX int) {
	if x, ok := e.blockCaretX(); ok {
		return x, x
	}
	a := e.doc.tabs.columnOfRune(e.doc.Line(e.selAnchorRow), e.selAnchorCol)
	c := e.doc.tabs.columnOfRune(e.doc.Line(e.cursorRow), e.cursorCol)
	return min(a, c), max(a, c)
}

// blockRuneRange maps the display range [loX, hiX) onto row's rune indices,
// cluster by cluster, clamped to the line. A wide cluster straddling either edge
// counts as inside, so a glyph is never half selected (the draw code's "never
// half a glyph" rule); a row shorter than loX yields lo == hi == len(line). An
// empty range (hiX <= loX) yields lo == hi.
func (e *Editor) blockRuneRange(row, loX, hiX int) (lo, hi int) {
	line := e.doc.Line(row)
	n := len(line)
	lo, _ = e.doc.tabs.clusterAtColumn(line, loX)
	lo = min(lo, n)
	if hiX <= loX {
		return lo, lo
	}
	hi, start := e.doc.tabs.clusterAtColumn(line, hiX)
	if hi < n && start < hiX {
		hi = core.NextGrapheme(line, hi)
	}
	return lo, min(hi, n)
}

// selectionRangeForLine returns the selected [startCol, endCol) column range for
// lineIdx, and whether that line participates at all.
//
// Linear (stream) selection: for every line but the last of a multi-line
// selection, endCol is len(line)+1, the extra column representing the line break
// so the highlight reads as continuous.
//
// Block (column) selection: every affected row covers the same display columns
// (blockXBounds), mapped onto its own runes by blockRuneRange; a row shorter than
// the block's left edge yields an empty (start==end) range with no special case.
func (e *Editor) selectionRangeForLine(lineIdx int) (startCol, endCol int, ok bool) {
	if !e.HasSelection() {
		return 0, 0, false
	}
	if e.selBlock {
		topRow, botRow := min(e.selAnchorRow, e.cursorRow), max(e.selAnchorRow, e.cursorRow)
		if lineIdx < topRow || lineIdx > botRow {
			return 0, 0, false
		}
		loX, hiX := e.blockXBounds()
		lo, hi := e.blockRuneRange(lineIdx, loX, hiX)
		return lo, hi, true
	}
	sr, sc, er, ec := e.selectionBounds()
	if lineIdx < sr || lineIdx > er {
		return 0, 0, false
	}
	start := 0
	if lineIdx == sr {
		start = sc
	}
	end := len(e.doc.Line(lineIdx)) + 1
	if lineIdx == er {
		end = ec
	}
	return start, end, true
}

// blockClip is the text most recently copied out of a block (column) selection,
// in any Editor (SelectedText). Paste compares its argument against it to tell a block copy that
// round-tripped through the OS clipboard from ordinary multi-line text, pasting it
// back rectangularly. Cleared by copying a non-block selection of the same text.
// Shared, as the clipboard is: kept per Editor, a column copied in one query tab
// pasted as plain lines in another. Package-level state with no lock, like
// defaultIndentWidth: UI goroutine only.
var blockClip string

// lineClip is the text of the line most recently taken whole (CopyLine, CutLine),
// in any Editor, kept and compared as blockClip is: Paste puts it back as a line
// above the caret's, not at the caret. Cleared by copying a selection of the same
// text.
var lineClip string

// SelectedText returns the selected text (SelectionText) for the clipboard: it
// also records a block selection's text in blockClip so a later Paste of the same
// text can put it back rectangularly. Every copy path (Edit > Copy, Ctrl+C, the
// context menu) passes through here. A host reading the selection for anything
// but a copy calls SelectionText: running a second column through this one made
// the column still on the clipboard paste as plain lines.
func (e *Editor) SelectedText() string {
	text := e.SelectionText()
	if text == lineClip {
		lineClip = ""
	}
	switch {
	case text == "":
	case e.selBlock:
		blockClip = text
	case text == blockClip:
		// The same text copied as plain lines. Any other text leaves the mark: the
		// block may still be on the clipboard, as not every host reading the
		// selection here copies it.
		blockClip = ""
	}
	return text
}

// SelectionText returns the selected text, or "" if none, without marking it as
// copied (SelectedText does): for a host that runs the selection or searches for
// it. For a block (column) selection each affected row's slice (blockRuneRange)
// is joined with "\n", as for a linear multi-line selection.
func (e *Editor) SelectionText() string {
	if !e.HasSelection() {
		return ""
	}
	if e.selBlock {
		topRow, botRow := min(e.selAnchorRow, e.cursorRow), max(e.selAnchorRow, e.cursorRow)
		loX, hiX := e.blockXBounds()
		if hiX == loX {
			// A zero-width block is the caret left behind by typing in column mode, not a
			// selection: it must not copy as a run of newlines.
			return ""
		}
		var sb strings.Builder
		for r := topRow; r <= botRow; r++ {
			if r > topRow {
				sb.WriteByte('\n')
			}
			lo, hi := e.blockRuneRange(r, loX, hiX)
			sb.WriteString(string(e.doc.Line(r)[lo:hi]))
		}
		return sb.String()
	}
	return e.streamText()
}

// streamText is SelectionText for a linear (stream) selection.
func (e *Editor) streamText() string {
	sr, sc, er, ec := e.selectionBounds()
	if sr == er {
		line := e.doc.Line(sr)
		sc = core.Clamp(sc, 0, len(line))
		ec = core.Clamp(ec, 0, len(line))
		return string(line[sc:ec])
	}
	first := e.doc.Line(sr)
	sc = core.Clamp(sc, 0, len(first))
	last := e.doc.Line(er)
	ec = core.Clamp(ec, 0, len(last))
	n := len(first) - sc + ec + er - sr
	for r := sr + 1; r < er; r++ {
		n += len(e.doc.Line(r))
	}
	var sb strings.Builder
	sb.Grow(n)
	writeRunes(&sb, first[sc:])
	for r := sr + 1; r < er; r++ {
		sb.WriteByte('\n')
		writeRunes(&sb, e.doc.Line(r))
	}
	sb.WriteByte('\n')
	writeRunes(&sb, last[:ec])
	return sb.String()
}

// deleteSelection removes the selected text (if any) and moves the cursor to
// where the selection started. No-op without a selection. Callers wanting the
// deletion undoable push a step covering the selection's rows first (editSpan
// does); this doesn't, since every caller does so as part of a larger edit.
func (e *Editor) deleteSelection() {
	if !e.HasSelection() {
		return
	}
	if e.selBlock {
		topRow, botRow := min(e.selAnchorRow, e.cursorRow), max(e.selAnchorRow, e.cursorRow)
		loX, hiX := e.blockXBounds()
		topLo := 0
		for r := topRow; r <= botRow; r++ {
			lo, hi := e.blockRuneRange(r, loX, hiX)
			if r == topRow {
				topLo = lo
			}
			line := e.doc.Line(r)
			e.doc.setLine(r, append(line[:lo], line[hi:]...))
		}
		e.cursorRow, e.cursorCol = topRow, topLo
		e.selecting = false
		e.selBlock = false
		return
	}
	sr, sc, er, ec := e.selectionBounds()
	sc = core.Clamp(sc, 0, len(e.doc.Line(sr)))
	ec = core.Clamp(ec, 0, len(e.doc.Line(er)))
	if sr == er {
		line := e.doc.Line(sr)
		e.doc.setLine(sr, append(line[:sc], line[ec:]...))
	} else {
		first, last := e.doc.Line(sr), e.doc.Line(er)
		merged := make([]rune, 0, sc+(len(last)-ec))
		merged = append(merged, first[:sc]...)
		merged = append(merged, last[ec:]...)
		e.doc.replaceRange(sr, er-sr+1, [][]rune{merged})
	}
	e.cursorRow, e.cursorCol = sr, sc
	e.selecting = false
}

// CanCopy, CanCut and CanPaste implement core.ClipboardTarget: a read-only
// editor (a results or message view) can be copied from, never cut or pasted
// into.
func (e *Editor) CanCopy() bool  { return e.HasSelection() }
func (e *Editor) CanCut() bool   { return !e.readOnly && e.HasSelection() }
func (e *Editor) CanPaste() bool { return !e.readOnly }
func (e *Editor) CanSelectAll() bool {
	return e.doc.Len() > 1 || len(e.doc.Line(0)) > 0
}

// Cut returns the selected text (like SelectedText) and removes it, pushing an
// undo step first: Ctrl+X's "copy then delete". Returns "" with nothing deleted
// and no undo step if there is no selection.
func (e *Editor) Cut() string {
	if e.readOnly || !e.HasSelection() {
		return ""
	}
	text := e.SelectedText()
	if text == "" {
		return "" // a zero-width block: the column caret, nothing to cut
	}
	e.pushUndoLocal() // deleteSelection stays inside the selection's rows
	e.deleteSelection()
	e.settleCursor()
	return text
}

// CopyLine and CutLine implement core.ClipboardLineTarget: the caret's line with
// its line break, for a Copy or Cut with nothing selected, as in SSMS. A blank
// line counts; an empty document has none. The selection is not looked at: the
// host asks for a line only without one. Separate from SelectedText and Cut, and
// so from CanCopy and CanCut, because the right-click menu reads those: the click
// leaves the caret where it was, so Cut there would take a line the user did not
// point at.
func (e *Editor) CopyLine() string {
	if !e.CanSelectAll() {
		return ""
	}
	lineClip = string(e.doc.Line(e.cursorRow)) + "\n"
	blockClip = "" // that column is off the clipboard now
	return lineClip
}

func (e *Editor) CutLine() string {
	if e.readOnly || !e.CanSelectAll() {
		return ""
	}
	e.selecting, e.selBlock = false, false
	text := e.CopyLine()
	e.DeleteLines()
	return text
}

// Paste inserts text at the cursor, replacing the selection if any. Embedded
// newlines produce multiple lines, as typing them would.
//
// It bypasses the completion popup entirely: it closes it and never re-queries the
// provider. Pasted text is finished text; offering (let alone committing)
// IntelliSense candidates against the token the paste ends on would silently
// rewrite pasted SQL.
//
// A single line pasted into a block (column) selection spanning several rows goes
// into every one of them, as typing it would and as SSMS does.
//
// Text from a block (column) selection, in this editor or another, goes in as a
// block, one line per row at the cursor's column (see blockPaste). A block copy is
// unmarked once it reaches the OS clipboard, so the only way to recognise it is the
// text matching blockClip.
//
// A line taken whole (CopyLine) goes in above the cursor's line, which the cursor
// stays on, unless there is a selection to replace. lineClip recognises it.
func (e *Editor) Paste(text string) {
	if e.readOnly || text == "" {
		return
	}
	e.closeCompletion()
	// Folded before the comparison: a clipboard may hand a block copy back with
	// CRLF line endings.
	text = normalizeEOL(text)
	if e.blockSpansRows() && !strings.Contains(text, "\n") {
		top, bot := e.blockRows()
		e.pushUndoSpan(top, bot+1)
		e.blockInsert([]rune(text))
		e.settleCursor()
		return
	}
	if blockClip != "" && text == blockClip {
		e.pushUndoSpan(e.blockPasteSpan(text))
		e.blockPaste(text)
		e.settleCursor()
		return
	}
	if lineClip != "" && text == lineClip && !e.HasSelection() {
		e.pushUndoLocal()
		e.selecting, e.selBlock = false, false
		col := e.cursorCol
		e.cursorCol = 0
		e.insertText(strings.Split(text, "\n"))
		e.cursorCol = col
		e.settleCursor()
		return
	}
	// The selection is deleted inside its own rows and the text then goes in at
	// its start, growing the document from that row: editSpan covers both.
	e.pushUndoLocal()
	if e.HasSelection() {
		e.deleteSelection()
	}
	// A click leaves the selection armed with its anchor at the click point
	// (Shift+arrow extends from it). Left armed, moving the cursor past the paste
	// made the pasted text the selection, and the next key typed replaced it. A
	// zero-width block caret stays armed, as it is block mode (blockEditing), but
	// its anchor moves past the paste with the cursor for the same reason.
	if !e.selBlock {
		e.selecting = false
	}
	e.insertText(strings.Split(text, "\n"))
	if e.selBlock {
		e.selAnchorRow, e.selAnchorCol = e.cursorRow, e.cursorCol
	}
	e.settleCursor()
}

// insertText puts parts (the text split at its newlines, so at least one
// element) in at the cursor with one replaceRange and leaves the cursor after
// the last of them. The first part joins the text left of the cursor, the last
// the text right of it.
//
// One splice, not insertRune per rune and insertNewline per line: those copy the
// cursor's line per rune and splice the document per line, so a 100,000-char
// line took 8.7 s and 5,000 lines atop a 50,000-line script 1.9 s, all on the
// UI goroutine.
func (e *Editor) insertText(parts []string) {
	if e.cursorRow >= e.doc.Len() {
		e.doc.edit(func(lines [][]rune) [][]rune { return append(lines, []rune{}) })
	}
	line := e.doc.Line(e.cursorRow)
	left, right := line[:e.cursorCol], line[e.cursorCol:]
	with := runeLines(parts)
	last := len(with) - 1
	endCol := len(with[last])
	if last == 0 {
		endCol += len(left)
	}
	// Fresh slices for the two joined ends: left and right alias the old line,
	// which an undo step may hold.
	with[0] = append(append(make([]rune, 0, len(left)+len(with[0])), left...), with[0]...)
	with[last] = append(with[last][:len(with[last]):len(with[last])], right...)
	row, col := e.cursorRow, e.cursorCol
	e.doc.replaceRange(row, 1, with)
	e.cursorRow += last
	e.cursorCol = e.expandInsertedAt(row, col, e.cursorRow, endCol)
}
