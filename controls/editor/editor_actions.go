package editor

import (
	"slices"
	"strings"
	"unicode"

	"github.com/radix29/tuikit/core"
)

// ---------------------------------------------------------------------------
// Notepad++/Scintilla-style line and block actions for Editor. Every exported
// method here is self-contained (pushes its own undo step, leaves the cursor
// clamped and visible) because each is invoked from Editor.HandleKey and
// directly from a Menu action closure, which bypasses HandleKey. For the same
// reason each mutator returns early on a read-only editor itself: HandleKey's
// read-only filter never sees a menu or host call.
// ---------------------------------------------------------------------------

// affectedLineRange returns the row range a line/block action applies to: the
// selection's row span if any (selectionBounds' rows are min/max regardless of
// anchor vs. cursor, right for linear and block modes), else the cursor's line.
//
// A linear selection that ends at column 0 of a later row leaves that row out:
// Shift+Down from a line start, or a drag to the start of a line, selects up to
// the previous line's break and none of the row it stops on, so acting on that row
// would comment, indent, move or delete a line the user never selected (Visual
// Studio, SSMS and Notepad++ all exclude it).
func (e *Editor) affectedLineRange() (startRow, endRow int) {
	if e.HasSelection() {
		sr, _, er, ec := e.selectionBounds()
		if !e.selBlock && er > sr && ec == 0 {
			er--
		}
		return sr, er
	}
	return e.cursorRow, e.cursorRow
}

// SelectAll selects the entire buffer as a fresh linear selection. An open
// completion popup closes, as in settleCursor.
func (e *Editor) SelectAll() {
	e.closeCompletion()
	e.selecting = true
	e.selBlock = false
	e.selAnchorRow, e.selAnchorCol = 0, 0
	e.cursorRow = e.doc.Len() - 1
	e.cursorCol = len(e.doc.Line(e.cursorRow))
	e.desiredCol = e.cursorDisplayCol()
}

// SelectRange selects the stream from (anchorRow, anchorCol) to (row, col),
// leaving the cursor at the second end and scrolled into view, with the first end
// too when both fit: what a host's "select the statement at the cursor" command
// sets. Both ends are clamped to the buffer. An open completion popup closes, as in settleCursor.
func (e *Editor) SelectRange(anchorRow, anchorCol, row, col int) {
	e.closeCompletion()
	e.selecting = true
	e.selBlock = false
	e.selAnchorRow = core.Clamp(anchorRow, 0, e.doc.Len()-1)
	e.selAnchorCol = core.Clamp(anchorCol, 0, len(e.doc.Line(e.selAnchorRow)))
	e.BreakUndoRun()
	e.cursorRow, e.cursorCol = row, col
	e.clampCursor()
	e.desiredCol = e.cursorDisplayCol()
	e.revealSelection(false)
}

// Undo and Redo expose the undo/redo stack to callers outside this package (the
// Edit menu). They finish as Ctrl+Z/Ctrl+Y do: goal column re-anchored and the
// caret scrolled into view, which the step may have moved far from the viewport.
func (e *Editor) Undo() { e.undo(); e.settleCursor() }
func (e *Editor) Redo() { e.redo(); e.settleCursor() }

// CanUndo and CanRedo report whether Undo and Redo would do anything, for a
// host's menu to grey them. False while read-only, which keeps the history.
func (e *Editor) CanUndo() bool { return !e.readOnly && len(e.undoStack) > 0 }
func (e *Editor) CanRedo() bool { return !e.readOnly && len(e.redoStack) > 0 }

// settleCursor ends every action that moves the cursor outside HandleKey: cursor
// clamped, goal column re-anchored on it, scrolled into view. applyKey does the
// same for keys, but Cut, Paste and the Edit menu never pass through it; without
// the re-anchor, Down after a Paste aimed for the column the caret had before it.
// An open completion popup closes: its replace span is a column of the text and
// caret this action just moved, and committing it afterwards rewrote other text.
func (e *Editor) settleCursor() {
	e.closeCompletion()
	e.clampCursor()
	e.finalizeStep()
	e.desiredCol = e.cursorDisplayCol()
	if x, ok := e.blockCaretX(); ok {
		e.desiredCol = x // the block's column, as applyKey keeps it
	}
	e.ensureCursorVisible()
}

// DuplicateLines copies the current line (or every line spanned by the
// selection) below itself, moving the cursor into the copy. Any selection
// collapses.
func (e *Editor) DuplicateLines() {
	if e.readOnly {
		return
	}
	sr, er := e.affectedLineRange()
	// The copy goes in as an insertion of n rows below er, an empty span there:
	// the undo step holds no lines at all, however large the document.
	e.pushUndoSpan(er+1, er+1)
	e.selecting, e.selBlock = false, false
	n := er - sr + 1
	e.doc.replaceRange(er+1, 0, cloneLines(e.doc.Lines()[sr:er+1]))
	// min: a cursor on the row a column-0 selection end leaves out
	// (affectedLineRange) lands on the copy's last line, not past it.
	e.cursorRow = min(e.cursorRow, er) + n
	e.settleCursor()
}

// DeleteLines removes the current line (or every line spanned by the
// selection). Any active selection collapses. The caret keeps its column on the line
// that moves up, as far as that line goes.
func (e *Editor) DeleteLines() {
	if e.readOnly {
		return
	}
	if !e.CanSelectAll() {
		return // an empty document: nothing to delete, so no undo step
	}
	sr, er := e.affectedLineRange()
	x := e.cursorDisplayCol()
	e.pushUndoSpan(sr, er+1)
	e.selecting, e.selBlock = false, false
	var with [][]rune
	if er-sr+1 == e.doc.Len() {
		with = [][]rune{{}} // a document always keeps one line
	}
	e.doc.replaceRange(sr, er-sr+1, with)
	e.cursorRow = min(sr, e.doc.Len()-1)
	line := e.cursorLine()
	e.cursorCol = min(e.doc.tabs.runeIndexAtColumn(line, x), len(line))
	e.settleCursor()
}

// MoveLinesUp swaps the current line (or every line spanned by the selection)
// with the line above. No-op at the top. Any selection is preserved and shifts
// with the moved lines.
func (e *Editor) MoveLinesUp() {
	if e.readOnly {
		return
	}
	sr, er := e.affectedLineRange()
	if sr == 0 {
		return
	}
	e.pushUndoSpan(sr-1, er+1)
	lines := e.doc.Lines()
	moved := append(slices.Clone(lines[sr:er+1]), lines[sr-1])
	e.doc.replaceRange(sr-1, len(moved), moved)
	e.cursorRow--
	if e.selecting {
		e.selAnchorRow--
	}
	e.settleCursor()
}

// MoveLinesDown mirrors MoveLinesUp, swapping downward. No-op at the
// bottom of the buffer.
func (e *Editor) MoveLinesDown() {
	if e.readOnly {
		return
	}
	sr, er := e.affectedLineRange()
	if er >= e.doc.Len()-1 {
		return
	}
	e.pushUndoSpan(sr, er+2)
	lines := e.doc.Lines()
	moved := append([][]rune{lines[er+1]}, lines[sr:er+1]...)
	e.doc.replaceRange(sr, len(moved), moved)
	e.cursorRow++
	if e.selecting {
		e.selAnchorRow++
	}
	// A selection end at column 0 of the row below the block (affectedLineRange
	// leaves that row out) now sits past the buffer when the block reached the
	// bottom: pin it to the end of the moved block's last line instead, so the
	// selection still covers exactly the moved lines and the anchor stays in range.
	last := e.doc.Len() - 1
	if e.cursorRow > last {
		e.cursorRow, e.cursorCol = last, len(e.doc.Line(last))
	}
	if e.selecting && e.selAnchorRow > last {
		e.selAnchorRow, e.selAnchorCol = last, len(e.doc.Line(last))
	}
	e.settleCursor()
}

// DefaultIndentWidth is how many columns apart the indent stops of Tab, IndentLines
// and DedentLines are in an Editor whose width has not been set. The Tab key inserts
// spaces, never a tab. A tab already
// in the text is drawn this many columns wide. A host that keeps its own default indent width (e.g. in its
// configuration) must keep it equal to this one.
const DefaultIndentWidth = 4

// defaultIndentWidth is what NewEditor seeds e.indentWidth with, so editors built
// where the application config is out of reach (property-sheet T-SQL rows, the
// Agent job-step command box) still honour the user's indent size; editors that
// can reach the config call SetIndentWidth instead.
var defaultIndentWidth = DefaultIndentWidth

// SetDefaultIndentWidth sets the width newly created Editors start with. Values
// outside 1..MaxIndentWidth are ignored. Existing editors keep theirs; use
// SetIndentWidth. Package-level state with no lock: call it on the UI
// goroutine, before the editors it should apply to are created.
func SetDefaultIndentWidth(n int) {
	if n < 1 || n > MaxIndentWidth {
		return
	}
	defaultIndentWidth = n
}

// MaxIndentWidth is the sanity ceiling SetIndentWidth and SetDefaultIndentWidth
// enforce; a host's own setting should clamp to the same range.
const MaxIndentWidth = 16

// SetIndentWidth sets how many columns apart this editor's indent stops are (Tab,
// IndentLines, DedentLines), how many spaces tab expansion puts for a tab, and how
// many columns a kept tab is drawn as. Values outside 1..MaxIndentWidth are ignored.
//
// Call it at construction, before any SetText: SetText expands code tabs
// (SetTabExpansion) at the current width, and a caller that snapshots Text() afterwards to detect edits would
// read a later width change as a user edit. Changing the width at
// runtime deliberately does not re-expand existing text.
func (e *Editor) SetIndentWidth(n int) {
	if n < 1 || n > MaxIndentWidth {
		return
	}
	e.indentWidth = n
	e.doc.setTabWidth(n)
}

// IndentWidth returns the editor's indent width in spaces.
func (e *Editor) IndentWidth() int { return e.indentWidth }

// SetIndentRule sets a language's smart-indent rule: Enter calls rule with the
// text left of the cursor, trailing blanks trimmed and never empty, and indents
// the new line by that many extra levels (of IndentWidth) beyond the line's own
// leading whitespace. nil, the default, adds none: a plain multi-line text box
// keeps only the copied indentation.
func (e *Editor) SetIndentRule(rule func(left string) int) { e.indentRule = rule }

// smartIndentBonus reports the extra columns Enter adds beyond the line's own
// leading whitespace, from the indent rule (see SetIndentRule).
func (e *Editor) smartIndentBonus() int {
	if e.indentRule == nil || e.cursorRow < 0 || e.cursorRow >= e.doc.Len() {
		return 0
	}
	line := e.doc.Line(e.cursorRow)
	left := strings.TrimRight(string(line[:min(e.cursorCol, len(line))]), " \t")
	if left == "" {
		return 0
	}
	return max(e.indentRule(left), 0) * e.indentWidth
}

// leadingIndentForNewLine returns the whitespace the cursor's line starts with,
// clamped to the cursor column so splitting inside the indentation copies only
// what is left of the cursor (SSMS's smart indenting). It is the text itself, not
// a count: a kept tab (see SetTabExpansion) must be copied as a tab, not a space.
func (e *Editor) leadingIndentForNewLine() string {
	if e.cursorRow < 0 || e.cursorRow >= e.doc.Len() {
		return ""
	}
	line := e.doc.Line(e.cursorRow)
	return string(line[:min(e.cursorCol, leadingBlanks(line))])
}

// leadingBlanks returns how many runes of spaces and tabs line starts with. A
// blank carrying a combining mark is text: stopping after it would split it.
func leadingBlanks(line []rune) int {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') && isWrapSpace(line, n, core.NextGrapheme(line, n)) {
		n++
	}
	return n
}

// spacesToStop returns the spaces that take display column col to the next indent
// stop, a multiple of the indent width.
func (e *Editor) spacesToStop(col int) []rune {
	return slices.Repeat([]rune{' '}, e.indentWidth-col%e.indentWidth)
}

// indentCols returns how many display columns line's leading blanks take.
func (e *Editor) indentCols(line []rune) int {
	return e.doc.tabs.runesWidth(line[:leadingBlanks(line)])
}

// IndentLines indents the current line (or every line spanned by the selection)
// with spaces at column 0. The first line with text on it goes to the next indent
// stop, and the others move by as much: snapped each to its own stop, lines would
// lose their alignment with each other ("a," above a leading-comma ", b"). An empty
// line among lines with text stays empty: indenting it left trailing blanks.
//
// An active selection is preserved, its ends moving with their text, except that
// one at column 0 stays there and takes in the new indent: shifted past it, whole
// selected lines lost the first line's indent to the next Cut or Copy. A caret with
// nothing selected stays on its character.
func (e *Editor) IndentLines() {
	if e.readOnly {
		return
	}
	sr, er := e.affectedLineRange()
	ref, hasText := sr, false
	for r := sr; r <= er; r++ {
		if line := e.doc.Line(r); leadingBlanks(line) < len(line) {
			ref, hasText = r, true
			break
		}
	}
	ins := e.spacesToStop(e.indentCols(e.doc.Line(ref)))
	e.pushUndoSpan(sr, er+1)
	hadSelection := e.HasSelection()
	shift := func(col int) int {
		if col == 0 && hadSelection {
			return 0
		}
		return col + len(ins)
	}
	for r := sr; r <= er; r++ {
		line := e.doc.Line(r)
		if hasText && len(line) == 0 {
			continue // a selection end here is at column 0 already
		}
		e.doc.setLine(r, slices.Concat(ins, line))
		if r == e.cursorRow {
			e.cursorCol = shift(e.cursorCol)
		}
		if e.selecting && r == e.selAnchorRow {
			e.selAnchorCol = shift(e.selAnchorCol)
		}
	}
	e.settleCursor()
}

// DedentLines takes the current line (or the first indented line of those spanned
// by the selection) back to the previous indent stop, and the others by as much,
// or as far as their own indent goes (see IndentLines). An active selection is
// preserved, its columns shifted left by what was removed per row.
func (e *Editor) DedentLines() {
	if e.readOnly {
		return
	}
	sr, er := e.affectedLineRange()
	cols := e.dedentCols(sr, er)
	if cols == 0 {
		return
	}
	e.undoable(sr, er+1, func() {
		for r := sr; r <= er; r++ {
			line := e.doc.Line(r)
			nl := e.dedentLine(line, cols)
			removed := len(line) - len(nl)
			shift := func(col int) int {
				if col == 0 {
					return 0 // removed is negative where a tab became several spaces
				}
				return max(0, col-removed)
			}
			e.doc.setLine(r, nl)
			if r == e.cursorRow {
				e.cursorCol = shift(e.cursorCol)
			}
			if e.selecting && r == e.selAnchorRow {
				e.selAnchorCol = shift(e.selAnchorCol)
			}
		}
	})
	e.settleCursor()
}

// dedentCols is how many columns DedentLines takes off rows sr..er: what brings
// the first indented line back to the previous indent stop. A line of blanks only
// decides when no line with text is indented. 0 when none is.
func (e *Editor) dedentCols(sr, er int) int {
	blank := 0
	for r := sr; r <= er; r++ {
		line := e.doc.Line(r)
		w := e.indentCols(line)
		if w == 0 {
			continue
		}
		cols := (w-1)%e.indentWidth + 1
		if leadingBlanks(line) < len(line) {
			return cols
		}
		if blank == 0 {
			blank = cols
		}
	}
	return blank
}

// dedentLine returns line with up to cols columns of its leading blanks removed,
// taken from their right end so that a kept tab (see SetTabExpansion) before them
// survives. A tab wider than what is left to remove becomes the spaces that remain.
// The line itself is returned when it has no indent.
func (e *Editor) dedentLine(line []rune, cols int) []rune {
	lead := leadingBlanks(line)
	keep := lead
	for keep > 0 && cols > 0 {
		keep--
		cols -= e.doc.tabs.runesWidth(line[keep : keep+1])
	}
	if keep == lead {
		return line
	}
	return slices.Concat(line[:keep], slices.Repeat([]rune{' '}, max(-cols, 0)), line[lead:])
}

// SetLineComment sets the language's line-comment prefix ("--" for SQL, "//"
// for Go, "#" for a shell script) that ToggleLineComments (Ctrl+/) inserts and
// strips. Empty, the default, makes ToggleLineComments a no-op and leaves
// Ctrl+/ unclaimed: tuikit knows no language of its own.
func (e *Editor) SetLineComment(prefix string) { e.lineComment = []rune(prefix) }

// LineComment returns the prefix SetLineComment set ("" when none).
func (e *Editor) LineComment() string { return string(e.lineComment) }

// leadingSpace returns the index of line's first non-whitespace rune
// (len(line) for a blank line).
func leadingSpace(line []rune) int {
	i := 0
	for i < len(line) && unicode.IsSpace(line[i]) {
		i++
	}
	return i
}

// isCommentedLine reports whether line, after leading whitespace, starts with
// prefix.
func isCommentedLine(line, prefix []rune) bool {
	i := leadingSpace(line)
	return len(line)-i >= len(prefix) && slices.Equal(line[i:i+len(prefix)], prefix)
}

// commentLine inserts prefix and a space at line's first non-whitespace column
// (or appends them if the line is blank).
func commentLine(line, prefix []rune) []rune {
	i := leadingSpace(line)
	nl := make([]rune, 0, len(line)+len(prefix)+1)
	nl = append(nl, line[:i]...)
	nl = append(nl, prefix...)
	nl = append(nl, ' ')
	nl = append(nl, line[i:]...)
	return nl
}

// uncommentLine strips a leading prefix (and one following space) from line.
// No-op if line isn't commented.
func uncommentLine(line, prefix []rune) []rune {
	if !isCommentedLine(line, prefix) {
		return line
	}
	i := leadingSpace(line)
	j := i + len(prefix)
	if j < len(line) && line[j] == ' ' {
		j++
	}
	nl := make([]rune, 0, len(line)-(j-i))
	nl = append(nl, line[:i]...)
	nl = append(nl, line[j:]...)
	return nl
}

// ToggleLineComments comments or uncomments the current line (or every line
// spanned by the selection): uncomments only if every affected line is already
// commented, else comments every affected line. Blank lines are left out of both,
// unless there is nothing else: a blank line between two commented ones had them
// commented twice. The prefix is SetLineComment's; with none set this does nothing. An active selection is preserved and takes in a
// prefix inserted at its edge: shifted past it, whole selected lines lost the
// first line's prefix, and a host running the selection ran that line although
// it was commented out. A caret with nothing selected stays on its character.
func (e *Editor) ToggleLineComments() {
	if e.readOnly {
		return
	}
	prefix := e.lineComment
	if len(prefix) == 0 {
		return
	}
	sr, er := e.affectedLineRange()
	allBlank, allCommented := true, true
	for r := sr; r <= er; r++ {
		line := e.doc.Line(r)
		if leadingSpace(line) == len(line) {
			continue
		}
		allBlank = false
		if !isCommentedLine(line, prefix) {
			allCommented = false
			break
		}
	}
	allCommented = allCommented && !allBlank
	e.pushUndoSpan(sr, er+1)
	hadSelection := e.HasSelection()
	for r := sr; r <= er; r++ {
		line := e.doc.Line(r)
		at := leadingSpace(line)
		if at == len(line) && !allBlank {
			continue
		}
		nl := commentLine(line, prefix)
		if allCommented {
			nl = uncommentLine(line, prefix)
		}
		e.doc.setLine(r, nl)
		delta := len(nl) - len(line)
		// shift maps a column of the old line onto the new one.
		shift := func(col int) int {
			if col < at || (col == at && hadSelection) {
				return col
			}
			return max(at, col+delta)
		}
		if r == e.cursorRow {
			e.cursorCol = shift(e.cursorCol)
		}
		if e.selecting && r == e.selAnchorRow {
			e.selAnchorCol = shift(e.selAnchorCol)
		}
	}
	e.settleCursor()
}

// transformSelection applies fn to every rune in the selection, in place,
// branching on selBlock as SelectedText does. No-op with no selection. The
// rewritten lines go back through setLine even though the slice header is
// unchanged: the version counter tells the highlighters and wrap cache the text
// moved, and skipping it would leave an uppercased keyword in its old non-keyword
// colour until some unrelated edit bumped the version.
func (e *Editor) transformSelection(fn func(rune) rune) {
	if e.readOnly {
		return
	}
	if !e.HasSelection() {
		return
	}
	// selectionBounds' rows are the min/max of anchor and cursor in both modes.
	sr, _, er, _ := e.selectionBounds()
	e.undoable(sr, er+1, func() {
		apply := func(r, lo, hi int) {
			line := e.doc.Line(r)
			changed := false
			for i := lo; i < hi; i++ {
				if c := fn(line[i]); c != line[i] {
					line[i], changed = c, true
				}
			}
			if changed {
				e.doc.setLine(r, line)
			}
		}
		if e.selBlock {
			topRow, botRow := min(e.selAnchorRow, e.cursorRow), max(e.selAnchorRow, e.cursorRow)
			loX, hiX := e.blockXBounds()
			for r := topRow; r <= botRow; r++ {
				lo, hi := e.blockRuneRange(r, loX, hiX)
				apply(r, lo, hi)
			}
			return
		}
		_, sc, _, ec := e.selectionBounds()
		for r := sr; r <= er; r++ {
			n := len(e.doc.Line(r))
			lo, hi := 0, n
			if r == sr {
				lo = core.Clamp(sc, 0, n)
			}
			if r == er {
				hi = core.Clamp(ec, 0, n)
			}
			apply(r, lo, hi)
		}
	})
	e.finalizeStep()
}

// UppercaseSelection and LowercaseSelection convert the case of every rune in
// the selection, in place. No-op without a selection or on a read-only editor.
func (e *Editor) UppercaseSelection() { e.transformSelection(unicode.ToUpper) }
func (e *Editor) LowercaseSelection() { e.transformSelection(unicode.ToLower) }

// ReplaceText swaps the whole document for text as one undo step, which SetText
// can't be used for: it resets the history, so Ctrl+Z after Format Document would
// have nothing to restore. The cursor keeps its row and column, clamped into the
// new text; any selection collapses. Returns false, with no undo step, on a
// read-only editor or when text equals the current content.
func (e *Editor) ReplaceText(text string) bool {
	if e.readOnly {
		return false
	}
	lines := e.splitText(text)
	e.expandNewLines(0, lines)
	if !e.replaceLines(0, e.doc.Len(), lines) {
		return false
	}
	e.selecting, e.selBlock = false, false
	e.settleCursor()
	return true
}

// SelectedLineRange returns the rows, inclusive, that SelectedLinesText returns
// and ReplaceSelectedLines rewrites: a linear selection's row span, less the row a
// selection ending at column 0 stops on (affectedLineRange). ok is false where
// those two refuse: no selection, or a block (column) selection. It builds no
// text, so a host can cheaply check the selection still covers the rows it read
// (Format Document's background run, every event).
func (e *Editor) SelectedLineRange() (top, bottom int, ok bool) {
	if !e.HasSelection() || e.selBlock {
		return 0, 0, false
	}
	top, bottom = e.affectedLineRange()
	return top, bottom, true
}

// SelectedLinesText returns the whole lines a linear selection touches (the
// affectedLineRange rows, joined with "\n"): what a line-oriented rewrite such as
// Format Document operates on. ok is false with no selection or a block (column)
// selection, which has no line span to rewrite.
func (e *Editor) SelectedLinesText() (text string, ok bool) {
	sr, er, ok := e.SelectedLineRange()
	if !ok {
		return "", false
	}
	var sb strings.Builder
	for r := sr; r <= er; r++ {
		if r > sr {
			sb.WriteByte('\n')
		}
		sb.WriteString(string(e.doc.Line(r)))
	}
	return sb.String(), true
}

// ReplaceSelectedLines replaces the lines SelectedLinesText returns with text as
// one undo step, then selects the replacement's whole lines so the result is what
// a repeat of the command would act on. Returns false, changing nothing, where
// SelectedLinesText would report !ok, on a read-only editor, or when text equals
// those lines.
func (e *Editor) ReplaceSelectedLines(text string) bool {
	if e.readOnly || !e.HasSelection() || e.selBlock {
		return false
	}
	sr, er := e.affectedLineRange()
	lines := e.splitText(text)
	e.expandNewLines(sr, lines)
	if !e.replaceLines(sr, er-sr+1, lines) {
		return false
	}
	e.selecting, e.selBlock = true, false
	e.selAnchorRow, e.selAnchorCol = sr, 0
	e.cursorRow = sr + len(lines) - 1
	e.cursorCol = len(e.doc.Line(e.cursorRow))
	e.settleCursor()
	return true
}

// replaceLines splices lines over the n rows at row as one undo step, through
// replaceRange so caches before row survive. Returns false, pushing no step, when
// lines equal what is already there: an unchanged rewrite must not mark the
// document modified or leave a no-op entry on the undo stack.
func (e *Editor) replaceLines(row, n int, lines [][]rune) bool {
	if slices.EqualFunc(e.doc.Lines()[row:row+n], lines, slices.Equal) {
		return false
	}
	e.closeCompletion()
	e.pushUndoSpan(row, row+n)
	e.doc.replaceRange(row, n, lines)
	return true
}

// deleteWordLeft removes the word to the left of the cursor (Ctrl+Backspace), or
// merges with the previous line at column 0. The caller (HandleKey) pushes undo.
func (e *Editor) deleteWordLeft() {
	if e.cursorCol == 0 {
		if e.cursorRow > 0 {
			e.backspace()
		}
		return
	}
	line := e.doc.Line(e.cursorRow)
	left := core.WordBoundaryLeft(line, e.cursorCol)
	e.doc.setLine(e.cursorRow, append(line[:left], line[e.cursorCol:]...))
	e.cursorCol = left
}

// deleteWordRight removes the word to the right of the cursor (Ctrl+Delete), or
// merges with the next line at end-of-line. The caller (HandleKey) pushes undo.
func (e *Editor) deleteWordRight() {
	line := e.doc.Line(e.cursorRow)
	if e.cursorCol >= len(line) {
		if e.cursorRow < e.doc.Len()-1 {
			e.deleteChar()
		}
		return
	}
	right := core.WordBoundaryRight(line, e.cursorCol)
	e.doc.setLine(e.cursorRow, append(line[:e.cursorCol], line[right:]...))
}
