package editor

import (
	"slices"

	"github.com/radix29/gokit/slicex"
	"github.com/radix29/tuikit/core"
)

// ---------------------------------------------------------------------------
// Editor undo/redo
// ---------------------------------------------------------------------------

// editorState is one undo/redo step: the lines that occupied rows [row,
// row+len(old)) before an edit, how many rows occupy that place after it, and
// where the cursor was before and after it. bytes is the approximate heap cost of old, computed once
// so trimUndo never walks it again.
//
// A step is a delta rather than a whole-document snapshot because a step is pushed
// on every keystroke: copying the buffer costs 3.2 ms and 5 MB per character in a
// 20,000-line script to record a one-line change.
//
// newLen isn't knowable when the step is pushed (the edit hasn't run), so the
// newest step is left open and closed by finalizeStep. docLen is the document's
// line count at push time, which makes closing possible: an edit confined to the
// span can only have changed the count from inside it, so the span's new extent is
// its old one plus the document's net growth.
//
// A closed step's [row, row+newLen) must lie inside the document it is applied
// to, since applyStep slices by it unguarded. That holds only while every
// pushUndoSpan caller keeps its promise; a violated span surfaces as an
// out-of-range panic. TestEditorUndoRestoresEveryEditPath checks it per edit path.
type editorState struct {
	row    int
	old    [][]rune
	newLen int
	docLen int

	cursorRow int
	cursorCol int
	// afterRow, afterCol is the cursor the edit left (finalizeStep): where Redo puts
	// it. Taking the cursor from the moment of the undo instead sent Redo to
	// wherever the user had moved since the edit, the redone text off screen.
	afterRow int
	afterCol int
	bytes    int
}

// cloneLines deep-copies lines so an undo step never aliases the document:
// several edit paths rewrite a line's runes in place (transformSelection
// deliberately, backspace's append(line[:c-1], line[c:]...) incidentally), which
// would scribble over the step meant to undo them.
func cloneLines(lines [][]rune) [][]rune {
	return slicex.Map(lines, slices.Clone[[]rune])
}

// linesBytes is the approximate heap cost of lines.
func linesBytes(lines [][]rune) int {
	n := 0
	for _, l := range lines {
		n += len(l)*4 + sliceHeaderBytes
	}
	return n
}

// maxUndoSteps caps the undo stack; oldest steps are dropped first.
//
// The redo stack has no cap of its own and is bounded only in count: undo pushes
// one entry per pop, so redo never holds more entries than undo did, and a new
// edit clears it. Deliberately not bounded in bytes: applyStep's inverse carries
// the lines being replaced (the document as it is now), so on a document that
// grew over its history each inverse is larger than the step that produced it, and
// redo totals exceed undo totals. The undo stack's byte cap bounds how much
// history there is to walk back through, so the worst case is one document's
// worth over maxUndoBytes, not a multiple. A redoBytes cap would trade that for
// silently dropping the deepest redo.
const maxUndoSteps = 500

// maxUndoBytes caps the undo stack's total size, since a step count alone does
// not bound memory: a step covering the whole document copies the whole buffer,
// so 500 over a 20,000-line script is ~2.5 GB. Whichever cap binds first wins;
// the newest step is always kept even if it alone exceeds this.
const maxUndoBytes = 64 << 20

// sliceHeaderBytes is what one line's []rune header costs on a 64-bit build,
// counted per line so a document of many short lines isn't measured as nearly
// free.
const sliceHeaderBytes = 24

// pushUndoLocal records an undo step covering only the rows a keystroke-sized
// edit can reach; see editSpan.
func (e *Editor) pushUndoLocal() { e.pushUndoSpan(e.editSpan()) }

// pushUndoSpan records an undo step for an edit confined to rows [lo, hi). The
// caller promises to modify no line outside that range and to make any line-count
// change from inside it. A span narrower than the edit fails silently (undo
// restores a document that was never typed), so every call site is round-tripped
// by TestEditorUndoRestoresEveryEditPath.
func (e *Editor) pushUndoSpan(lo, hi int) {
	e.openStep(lo, hi)
	e.keepStep()
}

// undoable runs edit as one undo step over rows [lo, hi) (pushUndoSpan's
// promise), and leaves the history as it was when edit changed nothing: Backspace
// at the document's start, Shift+Tab on an unindented line. A step pushed for
// those made the next Ctrl+Z do nothing visible and threw the redo stack away.
func (e *Editor) undoable(lo, hi int, edit func()) {
	ver := e.doc.Version()
	e.openStep(lo, hi)
	edit()
	if e.doc.Version() != ver {
		e.keepStep()
		return
	}
	last := len(e.undoStack) - 1
	e.undoBytes -= e.undoStack[last].bytes
	e.undoStack[last] = editorState{}
	e.undoStack = e.undoStack[:last]
	e.stepOpen = false
}

// openStep puts an open step for rows [lo, hi) on the undo stack. keepStep
// commits it: only then are old steps trimmed and the redo stack dropped.
func (e *Editor) openStep(lo, hi int) {
	e.finalizeStep()
	st := editorState{
		row:       lo,
		old:       cloneLines(e.doc.Lines()[lo:hi]),
		docLen:    e.doc.Len(),
		cursorRow: e.cursorRow,
		cursorCol: e.cursorCol,
	}
	st.bytes = linesBytes(st.old)
	e.undoStack = append(e.undoStack, st)
	e.undoBytes += st.bytes
	e.stepOpen = true
}

func (e *Editor) keepStep() {
	e.trimUndo()
	e.redoStack = nil
}

// editSpan is the row range a keystroke-sized edit can touch: the rows the
// selection covers, or the cursor's row, widened by one either side because
// Backspace at column 0 joins onto the line above and Delete at end of line pulls
// the one below up. Widening costs two line copies per keystroke; too little
// corrupts a document on undo.
func (e *Editor) editSpan() (lo, hi int) {
	lo, hi = e.cursorRow, e.cursorRow+1
	if e.HasSelection() {
		sr, _, er, _ := e.selectionBounds()
		lo, hi = min(lo, sr), max(hi, er+1)
	}
	return core.Clamp(lo-1, 0, e.doc.Len()), core.Clamp(hi+1, 0, e.doc.Len())
}

// finalizeStep closes the newest undo step. A step is pushed before its edit
// runs, so it can't know how many rows ended up in its span; the edit is confined
// there, so the new extent is the old one plus the document's net growth. Called
// as soon as the edit is done (applyKey, settleCursor), while the cursor is still
// where the edit left it, and by everything that reads or replaces the stack.
func (e *Editor) finalizeStep() {
	if !e.stepOpen {
		return
	}
	e.stepOpen = false
	st := &e.undoStack[len(e.undoStack)-1]
	st.newLen = len(st.old) + e.doc.Len() - st.docLen
	st.afterRow, st.afterCol = e.cursorRow, e.cursorCol
}

// trimUndo drops the oldest steps until the stack is inside both caps,
// keeping at least one step.
func (e *Editor) trimUndo() {
	drop := 0
	for len(e.undoStack)-drop > 1 &&
		(len(e.undoStack)-drop > maxUndoSteps || e.undoBytes > maxUndoBytes) {
		e.undoBytes -= e.undoStack[drop].bytes
		drop++
	}
	if drop == 0 {
		return
	}
	// Shifted down in place, then the vacated tail cleared. Reslicing to
	// e.undoStack[drop:] would keep every dropped step's lines reachable behind the
	// slice header for the editor's life; copying into a fresh array avoids that but
	// leaves cap == len, so the next push reallocates the whole stack (38 KB per
	// keystroke once the step cap binds).
	kept := e.undoStack[:copy(e.undoStack, e.undoStack[drop:])]
	clear(e.undoStack[len(kept):])
	e.undoStack = kept
}

// applyStep puts st's saved lines back where they came from and returns the
// closed step that reverses it, so undo and redo are the same operation and a step
// pushed onto one stack by popping the other is always closed.
//
// The document takes ownership of st.old rather than a copy, sound only because
// every caller has already popped st and never applies a step twice: the reverse
// step is built from the lines being replaced, not from st. The slice below is
// deliberately unguarded (see editorState.newLen): clamping would turn a broken
// span promise, a document-corrupting bug, into an undo that quietly restores the
// wrong text.
func (e *Editor) applyStep(st editorState) editorState {
	inv := editorState{
		row:       st.row,
		old:       cloneLines(e.doc.Lines()[st.row : st.row+st.newLen]),
		newLen:    len(st.old),
		docLen:    e.doc.Len(),
		cursorRow: st.afterRow,
		cursorCol: st.afterCol,
		afterRow:  st.cursorRow,
		afterCol:  st.cursorCol,
	}
	inv.bytes = linesBytes(inv.old)
	e.doc.replaceRange(st.row, st.newLen, st.old)
	e.cursorRow, e.cursorCol = st.cursorRow, st.cursorCol
	e.clampCursor()
	// The selection goes: its anchor may name a row the step just removed, and the
	// next read of it (typing, SelectedText, Cut) indexed past the document. The key
	// path dropped it afterwards anyway; Undo/Redo from the Edit menu did not.
	// Clamping the anchor instead would keep a selection the user never made over
	// text that just changed.
	e.selecting, e.selBlock = false, false
	return inv
}

func (e *Editor) undo() {
	if e.readOnly {
		return
	}
	e.finalizeStep()
	if len(e.undoStack) == 0 {
		return
	}
	st := e.undoStack[len(e.undoStack)-1]
	e.undoStack = e.undoStack[:len(e.undoStack)-1]
	e.undoBytes -= st.bytes
	e.redoStack = append(e.redoStack, e.applyStep(st))
}

func (e *Editor) redo() {
	if e.readOnly {
		return
	}
	e.finalizeStep()
	if len(e.redoStack) == 0 {
		return
	}
	st := e.redoStack[len(e.redoStack)-1]
	e.redoStack = e.redoStack[:len(e.redoStack)-1]
	inv := e.applyStep(st)
	e.undoStack = append(e.undoStack, inv)
	e.undoBytes += inv.bytes
	e.trimUndo()
}
