package widgets

import "unicode"

// fieldState is what one end of an undo step restores.
type fieldState struct {
	value  string
	cursor int
}

// fieldStep is one undo step: the field before the edit and after it. Undo puts
// the caret back where the edit began and Redo where it ended, not where the
// user has moved it since.
type fieldStep struct{ before, after fieldState }

// maxFieldSteps and maxFieldHistoryBytes cap a field's history, oldest steps
// dropped first. A step holds whole values, small in a field, but nothing stops
// a paste of a megabyte line: the byte cap keeps a run of those bounded. The
// newest step is always kept.
const (
	maxFieldSteps        = 200
	maxFieldHistoryBytes = 4 << 20
)

// fieldRunKind is the kind of edit a fieldRun is made of.
type fieldRunKind uint8

const (
	fieldRunNone fieldRunKind = iota
	fieldRunType
	fieldRunBackspace
	fieldRunDelete
)

// fieldRun says the newest step may take in the next keystroke, so that a word
// typed or erased is one step, as in the editor (editor's undoRun). Whatever
// moves the caret or edits another way clears it.
type fieldRun struct {
	kind fieldRunKind
	// space says the last rune typed or erased was white space.
	space bool
}

// fieldHistory is a field's undo history: steps[:done] can be undone,
// steps[done:] redone.
type fieldHistory struct {
	steps []fieldStep
	done  int
	run   fieldRun
}

func (f *InputField) state() fieldState {
	return fieldState{value: string(f.value), cursor: f.cursor}
}

// fieldEdit describes a one-keystroke edit to record: its kind, and the first
// and last rune it typed or erased. The zero value is an edit that is a step of
// its own (Paste, Cut, Ctrl+U, a selection replaced).
type fieldEdit struct {
	kind        fieldRunKind
	first, last rune
}

// record adds the edit that turned before into the present state to the
// history, joining it to the newest step when it continues run, the run the
// previous key left. A run breaks at each word start, in either direction. A
// password's never does: the number of steps would tell where its spaces are.
func (f *InputField) record(before fieldState, run fieldRun, ed fieldEdit) {
	h := &f.history
	space := func(r rune) bool { return !f.password && unicode.IsSpace(r) }
	atWordStart := run.space && !space(ed.first)
	if ed.kind == fieldRunBackspace {
		atWordStart = !run.space && space(ed.first)
	}
	if ed.kind != fieldRunNone && ed.kind == run.kind && !atWordStart && h.done > 0 {
		h.steps[h.done-1].after = f.state()
	} else {
		h.steps = append(h.steps[:h.done], fieldStep{before: before, after: f.state()})
	}
	h.trim()
	h.done = len(h.steps)
	h.run = fieldRun{kind: ed.kind, space: space(ed.last)}
}

// trim drops the oldest steps until the history is inside both caps.
func (h *fieldHistory) trim() {
	size := 0
	for i := len(h.steps) - 1; i >= 0; i-- {
		size += len(h.steps[i].before.value) + len(h.steps[i].after.value)
		if n := len(h.steps) - i; n > 1 && (n > maxFieldSteps || size > maxFieldHistoryBytes) {
			kept := copy(h.steps, h.steps[i+1:])
			clear(h.steps[kept:]) // or the dropped values stay reachable
			h.steps = h.steps[:kept]
			return
		}
	}
}

// Undo takes back the last edit the user made (a word typed or erased is one)
// and fires OnChange. It does nothing in a disabled field or with nothing left
// to undo. SetValue drops the history: a field re-aimed at another record must
// not bring back the last one's text.
func (f *InputField) Undo() {
	if !f.CanUndo() {
		return
	}
	h := &f.history
	h.done--
	f.restore(h.steps[h.done].before)
}

// Redo puts back the edit the last Undo took.
func (f *InputField) Redo() {
	if !f.CanRedo() {
		return
	}
	h := &f.history
	h.done++
	f.restore(h.steps[h.done-1].after)
}

func (f *InputField) restore(st fieldState) {
	f.history.run = fieldRun{}
	f.value = []rune(st.value)
	f.cursor = min(st.cursor, len(f.value))
	f.selecting = false
	f.adjustScroll()
	f.changed()
}

// historyKey is Ctrl+Z, Ctrl+Y or Ctrl+Shift+Z. A field with no history
// declines the key, so a host's own Ctrl+Z (a property sheet's page revert)
// works from a field nobody edited. One with any claims it, even with nothing
// left in that direction: one Ctrl+Z too many must not discard the whole page.
func (f *InputField) historyKey(redo bool) bool {
	if len(f.history.steps) == 0 {
		return false
	}
	if redo {
		f.Redo()
	} else {
		f.Undo()
	}
	return true
}

// CanUndo and CanRedo report whether Undo and Redo would do anything, for a
// host's menu to grey them.
func (f *InputField) CanUndo() bool { return !f.disabled && f.history.done > 0 }
func (f *InputField) CanRedo() bool { return !f.disabled && f.history.done < len(f.history.steps) }
