package editor

import (
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/gokit/slicex"
	"github.com/radix29/tuikit/core"
)

// ---------------------------------------------------------------------------
// Editor
// ---------------------------------------------------------------------------

// Highlighter receives the whole document and the index of the line to
// highlight, returning that line's ColorRun segments. The full buffer is passed
// so a highlighter needing cross-line state (a block comment spanning lines) can
// look at what precedes idx. nil disables highlighting.
//
// A highlighter caching such state must key the cache on doc.Version() and the
// *Document: the version says whether the text changed, the pointer whether it is
// the same document. Both built-in highlighters do.
type Highlighter func(doc *Document, idx int) []ColorRun

// ColorRun describes a coloured segment within an editor line. Start and Len are
// rune indices into the line, not terminal columns; Editor maps them when drawing.
type ColorRun struct {
	Start int
	Len   int
	Style tcell.Style
}

// Editor is a multi-line text editor.
//
// Positions inside the text (cursorCol, the selection anchor, ColorRun bounds,
// wrap segments) are rune indices. Everything on screen (scrollCol, the cursor's
// x, a click's x, the horizontal scrollbar) is a terminal column; they differ (a
// CJK ideograph or emoji takes two columns, a combining mark none). Convert only
// via core.ColumnOfRune or core.RuneIndexAtColumn; treating a rune index as a
// column shifts the rest of the line.
//
// Block (column) selection stores its corners as rune indices but covers the
// display columns between them on every row (blockXBounds), so it stays
// rectangular across wide runes and tabs.
type Editor struct {
	rect core.Rect

	// doc holds the text. A pointer because Highlighter is handed the same
	// *Document the Editor mutates, and both must see one version counter.
	doc *Document

	cursorRow int
	cursorCol int
	scrollRow int
	scrollCol int // terminal columns scrolled off to the left, not runes
	active    bool
	highlight Highlighter

	// Track only caret-retention scroll added by layout. An intervening offset
	// change invalidates it, so widening never undoes manual scrolling.
	resizeScrollCol   int
	resizeScrollAdded int
	resizeScrollWidth int

	// desiredCol is the "goal column" for vertical caret movement: Up/Down/PgUp/PgDn
	// keep aiming for it after a shorter line clamped cursorCol, so moving back onto
	// a longer line snaps to where the movement started. Any other cursor-moving
	// action resets it. A display column, not a rune index: rune indices drift from
	// the on-screen column once a line above contains a wide character.
	desiredCol int

	// wrapGoal is desiredCol's wrap-mode counterpart; see moveVisualRows.
	wrapGoal wrapGoal

	// OnRightClick, if set, is called with the click position on a Button2 press in
	// the content area; the app layer pops up a Cut/Copy/Paste menu. The editor
	// leaves cursor and selection untouched, so Copy/Cut act on the existing
	// selection.
	OnRightClick func(x, y int)

	// OnDoubleClick, if set, is offered a double-click on document line row before
	// the editor selects the word there; returning true claims it and the word is
	// not selected. A read-only view uses it to act on a line, as the Messages
	// pane jumps to an error's line.
	OnDoubleClick func(row int) bool

	// OnBlockClick, if set, is offered a triple-click on the text at (row, col)
	// and a double-click on line row's gutter (any of its rows when wrapped; col
	// at its first non-blank rune, where the line's own text starts): the two ways
	// to pick a whole block, whose extent the host decides (a SQL statement).
	// Returning true claims it. False, a triple-click places the cursor as a fresh
	// click does, and a gutter double-click leaves its line selected.
	//
	// Setting it also makes a single gutter press select its line, line break
	// included. Unset, the gutter ignores presses.
	OnBlockClick func(row, col int) bool

	// hideGutter suppresses the line-number gutter and reclaims its width. False by
	// default so the SQL query editor keeps its gutter; plain multi-line text boxes
	// opt out via SetGutterVisible(false).
	hideGutter bool

	// wrapMode enables word-wrap rendering, off by default: an opt-in for plain text
	// boxes, leaving the SQL editor's horizontal scrolling alone.
	wrapMode bool

	// readOnly rejects every mutating key while allowing cursor movement, selection
	// and copy (DataGrid's cell-content popup).
	readOnly bool

	// frameRight and frameBottom: see SetFrameEdges.
	frameRight, frameBottom bool

	// lineHighlight paints the cursor's line in EditorCurrentLineBg, as an
	// IDE marks the current line. Off by default: an opt-in for the SQL editor,
	// leaving read-only views and plain text boxes alone.
	lineHighlight bool

	// pairFinder names the tokens to mark for the caret's position, and pairs
	// caches its last answer; see editor_pairs.go.
	pairFinder PairFinder
	pairs      pairCache

	// underliner names the spans of a line to underline; see editor_underline.go.
	underliner Underliner

	// styleScratch is drawHighlighted's per-column style map, reused across calls:
	// Draw runs on every event and calls drawHighlighted per visible row. Valid only
	// within one call; nothing may retain it.
	styleScratch []tcell.Style

	// segRunScratch is drawWrapped's per-visual-row subset of a logical line's
	// highlighter runs (see runsInSpan). Valid only within one visual row.
	segRunScratch []ColorRun

	// vlScratch and segScratch are buildVisualLines' buffers. vlScratch is also its
	// cache: the flattening stays valid until the document or wrap width changes,
	// which the three fields below detect. vlSplice is rewrapSpan's buffer for an
	// edit's re-segmented lines.
	vlScratch  []visualLine
	segScratch []wrapSegment
	vlSplice   []visualLine

	vlCacheVersion uint64
	vlCacheWidth   int
	vlCacheValid   bool

	// Selection: selecting is true while a Shift+move or mouse-drag selection is
	// active; selAnchor{Row,Col} is the fixed end, cursorRow/cursorCol the moving
	// end, and anchor == cursor counts as empty.
	//
	// selBlock reinterprets the pair as a rectangular (column) selection: every row
	// between them over the same display columns (see blockXBounds; the corners stay
	// rune indices into their own rows, and blockRuneRange maps the columns onto each
	// row). Entered via Alt+Shift+Arrow or Alt+drag, never in wrapMode, which breaks
	// the fixed screen columns it assumes.
	selecting    bool
	selBlock     bool
	selAnchorRow int
	selAnchorCol int

	// blockCaret is the display column of the zero-width block every block edit
	// leaves behind (setBlockCaret), valid only while the block, its corners and
	// the document are exactly as that edit left them. Deriving the column from
	// the corners instead fails when a wide glyph straddles it on one corner row:
	// that corner snaps to the glyph's start, the other doesn't, and the caret
	// becomes a one-column selection the next keystroke deletes on every row.
	blockCaret blockCaretState

	// clicks pairs fresh Button1 presses on one {row, col} text position into the
	// double-click that selects a word, and those on one row's gutter (col
	// gutterCol) into the one OnBlockClick is offered.
	clicks core.ClickTracker[[2]int]
	// triples pairs a double-click with a third press on its screen cell into
	// the triple-click OnBlockClick is offered, at doublePos, the double-click's
	// text position. The cell, not the text: the word the double-click selected
	// may have scrolled the view under a pointer that did not move. The key also
	// holds the view and text as the double-click left them, so a scroll or an
	// edit in between makes the third press a fresh click on what is under it.
	triples   core.ClickTracker[tripleKey]
	doublePos [2]int
	// dragWord is the word a double-click selected, while its button is held; the
	// drag extends from it by whole words (dragText).
	dragWord wordSpan

	// gesture is the zone the held Button1 press began in (see editorZone): every
	// event until the release goes to it, wherever the pointer drifts, so a text
	// selection never turns into a scrollbar drag and a thumb keeps following the
	// pointer off the editor.
	gesture core.Gesture[editorZone]

	undoStack []editorState
	redoStack []editorState

	// undoBytes is the sum of undoStack's step sizes, maintained by every push and
	// pop so trimUndo never re-measures the stack.
	undoBytes int

	// stepOpen says the newest undo step is still missing its newLen because the
	// edit it covers has not run yet; see finalizeStep.
	stepOpen bool

	// undoRun is what the next keystroke must continue to join the newest step.
	undoRun undoRun

	// Completion: see editor_completion.go. completionProvider is nil for every
	// Editor but the SQL query editor; where nil, Ctrl+Space opens OnRightClick's
	// menu and no popup appears.
	completionProvider CompletionProvider
	completionOpen     bool
	completionItems    []CompletionItem
	completionSel      int // -1: nothing selected (see CompletionItem.Partial)
	completionScroll   int
	// completionClicks pairs presses on one popup row into the double-click that
	// commits it; a single click only selects. Reset whenever the items change,
	// so a press on the old list's row and one on the new list's never pair.
	completionClicks core.ClickTracker[int]
	completionFrom   int // column where the replaced span starts; valid only while completionOpen
	// completionLabelW/DetailW are the item columns' widths, measured once per
	// item set by setCompletionItems.
	completionLabelW, completionDetailW int
	// completionExplicit marks a popup opened by Ctrl+Space, which always keeps a
	// selection; cleared when it closes.
	completionExplicit bool
	// completionPicked marks a selection the user made (Up/Down, the wheel, a
	// click) at completionAt: Enter then commits even a Soft candidate.
	completionPicked bool
	// completionAt is the text and caret the provider last answered for. A repeat
	// query there (RefreshCompletion) keeps the user's pick; any other starts over
	// from the best match.
	completionAt completionPos

	// completionSuppressed, set by Escape, stops the popup reopening at the token it
	// was dismissed at; completionSuppressRow/Col pin that token's start. Moving off
	// it (a row change, or the start column shifting) or deleting it clears it
	// (endSuppressionOffToken), as in SSMS.
	completionSuppressed  bool
	completionSuppressRow int
	completionSuppressCol int

	// hover is the pointer's passive hint; see editor_hover.go.
	hover editorHover

	// search holds the active find/replace pattern and match list; zero means no
	// search.
	search editorSearch

	// indentWidth is how many spaces Tab, IndentLines, DedentLines, auto-indent and
	// tab expansion use. Seeded by NewEditor from defaultIndentWidth; see
	// SetIndentWidth for why it must be set before any SetText.
	indentWidth int

	// dataSpans tells which tabs are data, not code to expand; nil keeps them all
	// (see SetTabExpansion).
	dataSpans DataSpans

	// indentRule, if set, adds indent levels on Enter; see SetIndentRule.
	indentRule func(left string) int

	// wordStart and completionTrigger are the language's word rules for the
	// completion popup; nil means the defaults (see SetWordStart and
	// SetCompletionTrigger).
	wordStart         func(line []rune, col int) int
	completionTrigger func(line []rune, col int) bool

	// wordRune is the language's rule for a word picked whole; nil means
	// core.IsWordRune (see SetWordRune).
	wordRune func(r rune) bool

	// lineComment is the language's line-comment prefix ToggleLineComments
	// uses; empty disables it (see SetLineComment).
	lineComment []rune
}

// NewEditor creates an Editor. Pass a Highlighter or nil.
func NewEditor(h Highlighter) *Editor {
	return new(Editor{
		doc:         newDocument(),
		highlight:   h,
		indentWidth: defaultIndentWidth,
	})
}

// Document returns the editor's buffer, for reading text by line without
// rebuilding it from Text(). It is the same *Document the editor mutates, so its
// Version() moves under the caller; nothing outside this package can write
// through it.
func (e *Editor) Document() *Document { return e.doc }

// SetHighlighter replaces the syntax highlighter (e.g. SQL to XML for the file
// just opened); nil disables it. Pass one built for this Editor alone: both
// built-ins cache the previous line's end-of-line comment state, so sharing one
// between Editors lets one document's carried-over block comment colour the
// other's.
func (e *Editor) SetHighlighter(h Highlighter) { e.highlight = h }

// SetGutterVisible shows or hides the line-number gutter, visible by default.
// Pass false for plain multi-line text boxes.
func (e *Editor) SetGutterVisible(v bool) { e.hideGutter = !v }

// SetFrameEdges tells the editor which of its sides sit flush against a
// border line: right a frame's side (or a divider standing in for one),
// bottom a frame's bottom or a splitter bar below it. A scrollbar on such a
// side draws its track shaded (░) rather than as a line (│ or ─) beside the
// border's, which would read as a second line. The thumb is unchanged. Both
// false (the default) draws line tracks.
func (e *Editor) SetFrameEdges(right, bottom bool) {
	e.frameRight, e.frameBottom = right, bottom
}

// FrameEdges reports what SetFrameEdges last set, so a host adjusting one side
// (propsheet.EditorRow, as its form's scrollbar comes and goes) keeps the other.
func (e *Editor) FrameEdges() (right, bottom bool) { return e.frameRight, e.frameBottom }

// gutterWidth returns the line-number gutter's width, capped by the editor:
// 0 when hidden, else gutterW, widened to the last number plus a column each side
// beyond three digits (a fixed gutterW drew line 10,000 over the border).
func (e *Editor) gutterWidth() int {
	if e.hideGutter {
		return 0
	}
	return min(max(0, e.rect.W), max(gutterW, len(strconv.Itoa(e.doc.Len()))+2))
}

// wrapWidth is the width word-wrap mode segments lines at: the content area less
// its last column, reserved for the caret after a segment's last rune and for the
// scrollbar drawn over it. Wrapping at the full width put the caret one column
// past the area at the end of a full-width row. Every wrap-mode caller of
// buildVisualLines passes this, so draw, mouse and cursor movement agree.
func (e *Editor) wrapWidth() int {
	return max(1, e.rect.W-e.gutterWidth()-1)
}

// SetWrapMode enables word-wrap rendering: long lines soft-wrap at word
// boundaries instead of scrolling horizontally, and scrolling is vertical-only.
// Off by default; used by plain multi-line text boxes and toggled at runtime by
// the query editor's Word Wrap (Alt+Z). Display only: the document's lines are
// unchanged. The gutter numbers logical lines, on each one's first visual row.
//
// KeyUp/KeyDown/PgUp/PgDn move by wrapped visual rows; Left/Right/Home/End and
// Move Line (Ctrl+Shift+Up/Down) stay logical. A Highlighter applies too:
// drawWrapped fetches runs per logical line and resolves columns through styleAt.
//
// Switching mode keeps an ordinary selection, whose ends are document positions,
// and resets state the modes disagree about: a block selection assumes fixed
// rune columns (and only a fresh press would clear one left set, reading the
// wrapped rows as a rectangle until then), scrollCol applies only outside wrap mode, and scrollRow indexes visual
// rows in wrap mode, logical lines outside it. Setting the current mode is a
// no-op, so the construction-time call doesn't move the cursor. The cursor is
// kept and the view scrolls back to it once laid out; otherwise a runtime toggle
// deep in a long script lands on line 1 with the caret off-screen.
func (e *Editor) SetWrapMode(v bool) {
	if v == e.wrapMode {
		return
	}
	if e.selBlock || !e.HasSelection() {
		e.ClearSelection()
	}
	e.gesture.Release()
	e.scrollRow, e.scrollCol = 0, 0
	e.wrapMode = v
	e.desiredCol = e.cursorDisplayCol() // wrapped vertical moves keep wrapGoal instead
	if e.rect.H > 0 && e.rect.W > e.gutterWidth() {
		e.ensureCursorVisible()
	}
}

// WrapMode reports whether SetWrapMode is in force.
func (e *Editor) WrapMode() bool { return e.wrapMode }

// SetReadOnly makes the editor reject every mutating key (typed characters,
// Enter, Backspace/Delete, Tab/Backtab indent, undo/redo, the line/case/comment
// actions) while cursor movement, selection and Ctrl+A keep working. Off by
// default.
func (e *Editor) SetReadOnly(v bool) {
	e.readOnly = v
	if v {
		e.closeCompletion()
	}
}

// ReadOnly reports whether SetReadOnly is in force.
func (e *Editor) ReadOnly() bool { return e.readOnly }

// SetCurrentLineHighlight paints the background of the cursor's line (every
// visual row of it in wrap mode) in the palette's EditorCurrentLineBg, falling
// back to GridRowAlt. Selection and search matches still draw over it. Off by default.
func (e *Editor) SetCurrentLineHighlight(v bool) { e.lineHighlight = v }

// CurrentLineHighlight reports whether SetCurrentLineHighlight is in force.
func (e *Editor) CurrentLineHighlight() bool { return e.lineHighlight }

// SetMarkInvisibles draws the characters that can't be told from a space or from
// nothing (no-break and zero-width spaces, byte order mark, soft hyphen, control
// characters other than tab, direction marks) as a one-column dot in
// theme.StyleEditorInvisible, wherever they are, so that the caret visibly steps
// over them. The zero-width joiner and non-joiner are not marked: text needs them. A selection, match or paired token keeps its own colours, with
// the dot in them. The text is unchanged. Off by default: in a view of data they
// are not a mistake.
func (e *Editor) SetMarkInvisibles(v bool) { e.doc.setMarkInvisibles(v) }

// SetBounds positions the editor. The same rect again changes nothing; a new
// one keeps the scroll inside the content and never moves the cursor or the
// selection. Wrapped, scrollRow counts visual rows, whose number changes with
// the width: the top row keeps showing the text it showed (its logical line
// and the segment holding its first column), so a widened editor neither
// points past the end nor jumps to unrelated text. A visible focused caret
// stays in view if relayout shrinks its text width.
//
// A caret in view, focused or not, also stays in view when the height shrinks,
// as a host opening a pane below does: it was left hidden under the pane. One
// already scrolled out of view stays out.
func (e *Editor) SetBounds(x, y, w, h int) {
	r := core.Rect{X: x, Y: y, W: w, H: h}
	if r == e.rect {
		return
	}
	if e.wrapMode || e.scrollCol != e.resizeScrollCol {
		e.resizeScrollAdded = 0
	}
	oldWidth, caretCol, keepCaret := 0, 0, false
	if !e.wrapMode {
		oldWidth = e.textWidth(e.doc.Len())
		if e.active && e.cursorRow >= e.scrollRow && e.cursorRow < e.scrollRow+e.contentH() {
			caretCol = e.cursorDisplayCol()
			keepCaret = caretCol >= e.scrollCol && caretCol < e.scrollCol+oldWidth
		}
	}
	caretInView := e.rect.W > 0 && e.caretRowInView()
	topRow, topCol := -1, 0
	if e.wrapMode && e.rect.W > 0 {
		if vls := e.buildVisualLines(e.wrapWidth()); e.scrollRow >= 0 && e.scrollRow < len(vls) {
			topRow, topCol = vls[e.scrollRow].row, vls[e.scrollRow].start
		}
	}
	e.rect = r
	if topRow >= 0 {
		e.scrollRow = visualIndexForCursor(e.buildVisualLines(e.wrapWidth()), topRow, topCol)
	}
	e.scrollRow = core.Clamp(e.scrollRow, 0, max(0, e.scrollRows()-1))
	if caretInView && e.rect.W > 0 && e.contentH() > 0 {
		e.ensureRowVisible()
	}
	newWidth := e.textWidth(e.doc.Len())
	caretRowVisible := e.cursorRow >= e.scrollRow && e.cursorRow < e.scrollRow+e.contentH()
	if !e.wrapMode && caretRowVisible && newWidth > e.resizeScrollWidth {
		giveBack := min(e.resizeScrollAdded, newWidth-e.resizeScrollWidth, max(0, e.scrollCol))
		if giveBack > 0 && keepCaret {
			giveBack = min(giveBack, max(0, e.scrollCol+newWidth-caretCol-e.cursorClusterWidth(caretCol)))
		}
		e.scrollCol -= giveBack
		e.resizeScrollAdded -= giveBack
		e.resizeScrollWidth += giveBack
	}
	if keepCaret && newWidth < oldWidth && caretRowVisible {
		before := e.scrollCol
		budget := e.resizeScrollAdded
		e.ensureColumnVisible()
		if added := e.scrollCol - before; added > 0 {
			e.resizeScrollAdded = budget + added
			e.resizeScrollWidth = newWidth
		}
	}
	e.resizeScrollCol = e.scrollCol
}

// Bounds returns the editor's screen rect, so a caller outside the package can
// hit-test against it (e.g. a drag-and-drop drop-target check).
func (e *Editor) Bounds() core.Rect { return e.rect }

// CursorPos returns the caret's line and rune column, both zero-based.
func (e *Editor) CursorPos() (row, col int) { return e.cursorRow, e.cursorCol }

// CursorColumn returns the caret's zero-based terminal column within its line,
// scrolling and wrapping aside: a tab counts as the columns it is drawn as and a
// wide character as two, unlike CursorPos's rune column. For showing a position.
func (e *Editor) CursorColumn() int { return e.cursorDisplayCol() }

// LineCount returns the number of document lines, at least 1: the bound of what
// GoToLine takes.
func (e *Editor) LineCount() int { return e.doc.Len() }

// ScrollPos returns the topmost visible line and the horizontal scroll offset in
// terminal columns; see CursorPos.
func (e *Editor) ScrollPos() (row, col int) { return e.scrollRow, e.scrollCol }

// Focus sets focus state. Losing focus closes the completion popup, which
// would otherwise linger while keys route elsewhere.
func (e *Editor) Focus(v bool) {
	if !v && e.completionOpen {
		e.closeCompletion()
	}
	e.active = v
}

func (e *Editor) Focused() bool { return e.active }

// Text returns the editor content.
func (e *Editor) Text() string {
	lines := e.doc.Lines()
	n := len(lines) - 1
	for _, line := range lines {
		n += len(line)
	}
	var sb strings.Builder
	sb.Grow(n)
	for i, line := range lines {
		if i > 0 {
			sb.WriteByte('\n')
		}
		writeRunes(&sb, line)
	}
	return sb.String()
}

// writeRunes appends runes to sb without the intermediate string a
// string(runes) conversion allocates per line. Text and SelectedText size the
// builder by rune count first, which is exact for ASCII and grows once at most
// otherwise (BenchmarkEditorText20k).
func writeRunes(sb *strings.Builder, runes []rune) {
	for _, r := range runes {
		sb.WriteRune(r)
	}
}

// SetText replaces content, resetting the cursor, selection and undo/redo
// history, which would dangle: a stale selection anchor past the new end makes
// SelectedText panic, and a stale undo step restores text never typed into this
// document.
func (e *Editor) SetText(text string) {
	lines := e.splitText(text)
	e.expandNewLines(0, lines)
	e.doc.setLines(lines)
	e.resetForNewText()
}

// splitText turns text into document lines the way every whole-text entry point
// stores them: line endings folded (normalizeEOL), one []rune per line. Its
// callers then expand the code tabs (expandNewLines).
func (e *Editor) splitText(text string) [][]rune {
	return runeLines(strings.Split(normalizeEOL(text), "\n"))
}

// runeLines returns each of parts as a fresh rune line.
func runeLines(parts []string) [][]rune {
	return slicex.Map(parts, func(p string) []rune { return []rune(p) })
}

// SetLineBuffer is SetText for a document built off the UI goroutine: it
// installs b's lines and measured widths as they are, in O(1). See LineBuffer for
// what that saves and the sharing it implies. An empty buffer installs one empty
// line, as SetText("") does.
func (e *Editor) SetLineBuffer(b *LineBuffer) {
	if b.Len() == 0 {
		e.doc.setLines([][]rune{{}})
	} else {
		e.expandNewLines(0, b.lines)
		if e.dataSpans == nil && b.tabs == e.doc.tabs {
			e.doc.setMeasuredLines(b.lines, b.lineW, b.maxW)
		} else {
			e.doc.setLines(b.lines) // measured with other tabs or without marks
		}
	}
	e.resetForNewText()
}

// PrependLines inserts text's lines above line 0 and then, when keepMax > 0,
// drops lines from the bottom until at most keepMax remain: a newest-first log
// (a status history, a key trace) appending as it runs. Unlike SetText it keeps
// the view. Cursor, selection anchor and an InSelection search scope move down
// with the text they were on, so a selection still covers the same text and a
// Copy after the prepend copies what it would have before. The scroll position
// moves down too, unless it was at the top: a viewer who never scrolled keeps
// seeing the newest line. Anything the trim cut off is clamped to the new last
// line (a selection wholly inside the cut becomes empty), and a search scope
// the cut reaches into is emptied.
//
// Programmatic, so it works on a read-only editor. It records no undo step and
// clears the undo/redo history, whose row numbers it would invalidate; read-only
// viewers, its intended callers, keep none. An empty document (one empty line,
// as after SetText("")) is replaced rather than kept as a trailing blank line.
// Empty text is a no-op apart from the trim.
func (e *Editor) PrependLines(text string, keepMax int) {
	k := 0
	if text != "" {
		lines := e.splitText(text)
		e.expandNewLines(0, lines)
		k = len(lines)

		// Wrapped, scrollRow counts visual rows: pin the logical line and column
		// at the top of the view, as SetBounds does, and find it again after.
		topRow, topCol := -1, 0
		if e.wrapMode && e.scrollRow > 0 && e.rect.W > 0 {
			if vls := e.buildVisualLines(e.wrapWidth()); e.scrollRow < len(vls) {
				topRow, topCol = vls[e.scrollRow].row, vls[e.scrollRow].start
			}
		}

		replaced := 0
		if e.doc.Len() == 1 && len(e.doc.Line(0)) == 0 {
			// The blank line SetText("") leaves is not content to keep below the
			// new text. Nothing can be selected on it, so cursor and anchor stay
			// at (0, 0), on the newest line, as after SetText.
			replaced, k = 1, 0
		}
		e.doc.replaceRange(0, replaced, lines)

		e.cursorRow += k
		e.selAnchorRow += k
		// Synced per splice: left to the next Draw, changedSince would merge this
		// with the trim below into one span covering the whole scope.
		e.syncScope()
		switch {
		case topRow >= 0:
			e.scrollRow = visualIndexForCursor(e.buildVisualLines(e.wrapWidth()), topRow+k, topCol)
		case e.scrollRow > 0 && !e.wrapMode:
			e.scrollRow += k
		}
	}

	if keepMax > 0 && e.doc.Len() > keepMax {
		e.doc.replaceRange(keepMax, e.doc.Len()-keepMax, nil)
		last := e.doc.Len() - 1
		if e.selAnchorRow > last {
			e.selAnchorRow, e.selAnchorCol = last, len(e.doc.Line(last))
		}
		if e.cursorRow > last {
			e.cursorRow, e.cursorCol = last, len(e.doc.Line(last))
			e.desiredCol = e.cursorDisplayCol()
		}
		e.syncScope()
	}

	e.undoStack, e.redoStack, e.undoBytes, e.stepOpen = nil, nil, 0, false
	e.BreakUndoRun()
	e.closeCompletion()
	e.completionSuppressed = false
	e.scrollRow = core.Clamp(e.scrollRow, 0, max(0, e.scrollRows()-1))
}

// resetForNewText drops everything that referred to the previous document.
func (e *Editor) resetForNewText() {
	e.cursorRow, e.cursorCol, e.scrollRow, e.scrollCol = 0, 0, 0, 0
	e.desiredCol = 0
	e.resizeScrollCol, e.resizeScrollAdded, e.resizeScrollWidth = 0, 0, 0
	e.selecting, e.selBlock = false, false
	e.gesture.Release()
	e.undoStack, e.redoStack, e.undoBytes, e.stepOpen = nil, nil, 0, false
	e.BreakUndoRun()
	e.closeCompletion()
	e.completionSuppressed = false
}

// GoToLine moves the caret to the start of document line row (clamped), drops
// any selection and scrolls the line into view. An open completion popup closes,
// as in settleCursor.
func (e *Editor) GoToLine(row int) {
	e.closeCompletion()
	e.selecting, e.selBlock = false, false
	e.BreakUndoRun()
	e.cursorRow, e.cursorCol, e.desiredCol = row, 0, 0
	e.clampCursor()
	e.ensureCursorVisible()
}

func (e *Editor) clampCursor() {
	e.cursorRow = core.Clamp(e.cursorRow, 0, e.doc.Len()-1)
	// While a block (column) selection is active, cursorCol doubles as its virtual
	// column and may sit past a short row's length (the rectangular visual when the
	// selection started on a longer line). It self-heals when selBlock goes false,
	// before any insert or delete.
	if e.cursorRow < e.doc.Len() && !e.selBlock {
		e.cursorCol = core.Clamp(e.cursorCol, 0, len(e.doc.Line(e.cursorRow)))
	}
}

// cursorLine returns the cursor's line, or nil if the row is out of range
// (callers measure or index it, and nil measures to zero).
func (e *Editor) cursorLine() []rune {
	if e.cursorRow < 0 || e.cursorRow >= e.doc.Len() {
		return nil
	}
	return e.doc.Line(e.cursorRow)
}

// cursorDisplayCol is the terminal column of the caret within its line: what
// scrolling, the caret's x and desiredCol work in.
func (e *Editor) cursorDisplayCol() int {
	return e.doc.tabs.columnOfRune(e.cursorLine(), e.cursorCol)
}

func (e *Editor) cursorClusterWidth(col int) int {
	return e.clusterWidthAt(e.cursorLine(), e.cursorCol, col)
}

// clusterWidthAt is how many columns a caret at rune i of line, display column
// col, covers: its cluster's width, or one past the line's end.
func (e *Editor) clusterWidthAt(line []rune, i, col int) int {
	if i >= len(line) {
		return 1
	}
	start := e.doc.tabs.runeIndexAtColumn(line, col)
	_, width := e.doc.tabs.graphemeAt(line, start)
	return max(1, width)
}

// contentH is how many rows of text the editor shows: its height less the bottom
// row when that goes to the horizontal scrollbar. Everything asking "how many
// lines fit" uses this, not rect.H, or the last line scrolls under the bar and
// the cursor can sit on an undrawn row.
func (e *Editor) contentH() int {
	if e.hScrollbarVisible() {
		return e.rect.H - 1
	}
	return e.rect.H
}

func (e *Editor) ensureCursorVisible() {
	e.ensureRowVisible()
	e.ensureColumnVisible()
}

// caretVisualRow is the caret's row in what scrollRow counts: visual rows
// wrapped, logical lines otherwise.
func (e *Editor) caretVisualRow() int {
	if e.wrapMode {
		return visualIndexForCursor(e.buildVisualLines(e.wrapWidth()), e.cursorRow, e.cursorCol)
	}
	return e.cursorRow
}

func (e *Editor) caretRowInView() bool {
	row := e.caretVisualRow()
	return row >= e.scrollRow && row < e.scrollRow+e.contentH()
}

// ensureRowVisible scrolls vertically, the least that shows the caret's row.
func (e *Editor) ensureRowVisible() {
	row, contentH := e.caretVisualRow(), e.contentH()
	if row < e.scrollRow {
		e.scrollRow = row
	}
	if row >= e.scrollRow+contentH {
		e.scrollRow = row - contentH + 1
	}
	e.scrollRow = max(e.scrollRow, 0)
}

// insertRune inserts r at the cursor via setLine rather than edit when the line
// count is unchanged. This is the typing path, and edit drops every cached line
// width, re-measuring the whole buffer per keystroke.
func (e *Editor) insertRune(r rune) {
	if e.cursorRow >= e.doc.Len() {
		e.doc.edit(func(lines [][]rune) [][]rune { return append(lines, []rune{}) })
	}
	line := e.doc.Line(e.cursorRow)
	nl := make([]rune, len(line)+1)
	copy(nl, line[:e.cursorCol])
	nl[e.cursorCol] = r
	copy(nl[e.cursorCol+1:], line[e.cursorCol:])
	e.doc.setLine(e.cursorRow, nl)
	e.cursorCol++
}

// insertNewline splits the cursor's line in two. It and the joins in backspace
// and deleteChar splice through replaceRange rather than edit so the document's
// caches resume at the cursor's line; see replaceRange.
func (e *Editor) insertNewline() {
	if e.cursorRow >= e.doc.Len() {
		e.doc.edit(func(lines [][]rune) [][]rune { return append(lines, []rune{}) })
	}
	line := e.doc.Line(e.cursorRow)
	before := make([]rune, e.cursorCol)
	copy(before, line[:e.cursorCol])
	after := make([]rune, len(line)-e.cursorCol)
	copy(after, line[e.cursorCol:])
	e.doc.replaceRange(e.cursorRow, 1, [][]rune{before, after})
	e.cursorRow++
	e.cursorCol = 0
}

func (e *Editor) backspace() {
	if e.cursorRow == 0 && e.cursorCol == 0 {
		return
	}
	if e.cursorCol > 0 {
		// The whole cluster before the cursor, as Left moves over it: removing only its
		// last rune turns "❤️" into a narrower heart or a flag into a stray regional
		// indicator.
		line := e.doc.Line(e.cursorRow)
		from := core.PrevGrapheme(line, e.cursorCol)
		e.doc.setLine(e.cursorRow, append(line[:from], line[e.cursorCol:]...))
		e.cursorCol = from
		return
	}
	prev := e.doc.Line(e.cursorRow - 1)
	e.cursorCol = len(prev)
	e.doc.replaceRange(e.cursorRow-1, 2, [][]rune{append(prev, e.doc.Line(e.cursorRow)...)})
	e.cursorRow--
}

func (e *Editor) deleteChar() {
	if e.cursorRow >= e.doc.Len() {
		return
	}
	line := e.doc.Line(e.cursorRow)
	if e.cursorCol < len(line) {
		to := min(core.NextGrapheme(line, e.cursorCol), len(line))
		e.doc.setLine(e.cursorRow, append(line[:e.cursorCol], line[to:]...))
		return
	}
	if e.cursorRow < e.doc.Len()-1 {
		e.doc.replaceRange(e.cursorRow, 2, [][]rune{append(line, e.doc.Line(e.cursorRow+1)...)})
	}
}
