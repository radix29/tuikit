package propsheet

import (
	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/theme"
)

// FieldsRow borrows several native fields laid out on one line after a label:
// a criterion row's operator DropDown and value InputField, say. Like FieldRow
// it preserves each field's value, callbacks and clipboard identity and supplies
// no dirty tracking.
//
// The row is one Form stop holding a focus index of its own. Tab, Down,
// Backtab and Up the focused field declines walk the row's enabled fields and
// fall to the Form past either end, so the stops read as one flat ring; the
// Form enters the row at its first field going forward and its last going
// back (core.FocusEntrant). A press focuses the field under it and every event
// until the release stays with that field, wherever the pointer drifts.
//
// Fields keep the widths they were built with: Layout places them left to
// right, gap columns apart, from labelWidth past the row's left edge, and the
// row clips what overhangs its width.
type FieldsRow struct {
	label      string
	labelWidth int
	gap        int
	fields     []Field
	focus      int
	focused    bool
	held       int // field the held press began on, or -1
	rect       core.Rect
}

// NewFieldsRow borrows fields in Tab order. The label is clipped to one column
// short of labelWidth; an empty label with labelWidth 0 starts the first field
// at the row's edge.
func NewFieldsRow(label string, labelWidth int, fields ...Field) *FieldsRow {
	r := &FieldsRow{label: label, labelWidth: max(0, labelWidth), gap: 1, fields: fields, held: -1}
	r.focus = r.step(-1, +1)
	if r.focus < 0 {
		r.focus = 0
	}
	return r
}

// Fields returns the borrowed fields in Tab order.
func (r *FieldsRow) Fields() []Field { return r.fields }

// FocusedField returns the index of the field holding (or next to receive) the
// row's focus.
func (r *FieldsRow) FocusedField() int { return r.focus }

// FocusField makes field i the row's focus, reporting false for a disabled or
// out-of-range field. It changes which field the Form's focus lands on, not
// whether the row holds it (Form.FocusRow).
func (r *FieldsRow) FocusField(i int) bool {
	if !r.enabled(i) {
		return false
	}
	r.setFocus(i)
	return true
}

func (r *FieldsRow) enabled(i int) bool {
	if i < 0 || i >= len(r.fields) {
		return false
	}
	e, ok := r.fields[i].(core.Enabler)
	return !ok || e.Enabled()
}

// step is the next enabled field from i in dir, or -1 past either end.
func (r *FieldsRow) step(i, dir int) int {
	for j := i + dir; j >= 0 && j < len(r.fields); j += dir {
		if r.enabled(j) {
			return j
		}
	}
	return -1
}

func (r *FieldsRow) setFocus(i int) {
	r.focus = i
	r.applyFocus()
}

// applyFocus blurs every field but the focused one before focusing it, and
// never blurs the focused one: DropDown.Focus(false) closes its open list.
func (r *FieldsRow) applyFocus() {
	for i, f := range r.fields {
		if i != r.focus {
			f.Focus(false)
		}
	}
	if r.focus >= 0 && r.focus < len(r.fields) {
		r.fields[r.focus].Focus(r.focused && r.enabled(r.focus))
	}
}

func (r *FieldsRow) Height(int) int { return 1 }

func (r *FieldsRow) Layout(x, y, w int) {
	r.rect = core.Rect{X: x, Y: y, W: max(0, w), H: 1}
	cx := x + r.labelWidth
	for _, f := range r.fields {
		f.SetBounds(cx, y)
		cx = f.Bounds().Right() + r.gap
	}
}

func (r *FieldsRow) Focusable() bool { return r.step(-1, +1) >= 0 }

// Focus implements core.Focusable for the row's focused field.
func (r *FieldsRow) Focus(v bool) {
	r.focused = v
	if !r.enabled(r.focus) {
		if j := r.step(-1, +1); j >= 0 {
			r.focus = j
		}
	}
	r.applyFocus()
}

func (r *FieldsRow) Focused() bool { return r.focused }

// FocusEntry implements core.FocusEntrant: the first enabled field going
// forward, the last going back.
func (r *FieldsRow) FocusEntry(reverse bool) {
	j := r.step(-1, +1)
	if reverse {
		j = r.step(len(r.fields), -1)
	}
	if j >= 0 {
		r.setFocus(j)
	}
}

func (r *FieldsRow) Draw(s tcell.Screen, focused bool) {
	if r.focused != focused {
		r.Focus(focused)
	}
	clip := core.NewClipScreen(s)
	clip.SetClip(r.rect)
	if r.labelWidth > 0 {
		core.DrawTextClipped(clip, r.rect.X, r.rect.Y, r.labelWidth-1, theme.StyleDialog(), r.label)
	}
	for _, f := range r.fields {
		f.Draw(clip)
	}
}

// HandleKey gives the focused field first refusal, then walks the row.
func (r *FieldsRow) HandleKey(ev *tcell.EventKey) bool {
	if r.focus >= 0 && r.focus < len(r.fields) && r.fields[r.focus].HandleKey(ev) {
		return true
	}
	dir := core.TabDirection(ev)
	switch ev.Key() {
	case tcell.KeyDown:
		dir = +1
	case tcell.KeyUp:
		dir = -1
	}
	if dir == 0 {
		return false
	}
	if j := r.step(r.focus, dir); j >= 0 {
		r.setFocus(j)
		return true
	}
	return false
}

// hit reports whether (x, y) is on field i's editable region.
func (r *FieldsRow) hit(i, x, y int) bool {
	if h, ok := r.fields[i].(interface{ HitTest(int, int) bool }); ok {
		return h.HitTest(x, y)
	}
	return r.fields[i].Bounds().Contains(x, y)
}

// HandleMouse routes a held press to the field it began on, an open overlay
// to the focused field, and a fresh press to the field under it.
func (r *FieldsRow) HandleMouse(ev *tcell.EventMouse) bool {
	if ev.Buttons() == tcell.ButtonNone {
		claimed := false
		if r.held >= 0 {
			claimed = r.fields[r.held].HandleMouse(ev)
		}
		if r.focus != r.held && r.focus >= 0 && r.focus < len(r.fields) && r.fields[r.focus].HandleMouse(ev) {
			claimed = true
		}
		r.held = -1
		return claimed
	}
	if r.held >= 0 {
		return r.fields[r.held].HandleMouse(ev)
	}
	wheel := ev.Buttons()&(tcell.WheelUp|tcell.WheelDown|tcell.WheelLeft|tcell.WheelRight) != 0
	if !wheel && r.OverlayActive() {
		r.held = r.focus
		if r.fields[r.focus].HandleMouse(ev) {
			return true
		}
		r.held = -1
	}
	x, y := ev.Position()
	for i := range r.fields {
		if !r.enabled(i) || !r.hit(i, x, y) {
			continue
		}
		if wheel {
			return r.fields[i].HandleMouse(ev)
		}
		// Focus before forwarding: focusing after would blur a DropDown the
		// press has just opened.
		if ev.Buttons() == tcell.Button1 {
			r.setFocus(i)
		}
		r.held = i
		return r.fields[i].HandleMouse(ev)
	}
	return false
}

// CancelMouseDrag drops every field's capture without moving a caret.
func (r *FieldsRow) CancelMouseDrag() {
	r.held = -1
	for _, f := range r.fields {
		if c, ok := f.(core.DragCanceller); ok {
			c.CancelMouseDrag()
		} else {
			f.HandleMouse(tcell.NewEventMouse(-1, -1, tcell.ButtonNone, 0))
		}
	}
}

// OverlayActive reports whether the focused field has an open overlay.
func (r *FieldsRow) OverlayActive() bool {
	if r.focus < 0 || r.focus >= len(r.fields) {
		return false
	}
	o, ok := r.fields[r.focus].(core.Overlay)
	return ok && o.OverlayActive()
}

func (r *FieldsRow) DrawOverlay(s tcell.Screen) {
	for _, f := range r.fields {
		if o, ok := f.(core.Overlay); ok {
			o.DrawOverlay(s)
		}
	}
}

// FocusClipboardTargetAt implements core.ClipboardFocuser: a right-click on an
// enabled text field makes it the row's focus; Form.FocusCopyableAt focuses the
// row itself.
func (r *FieldsRow) FocusClipboardTargetAt(x, y int) bool {
	for i, f := range r.fields {
		if _, text := f.(core.ClipboardTarget); text && r.enabled(i) && r.hit(i, x, y) {
			r.setFocus(i)
			return true
		}
	}
	return false
}

// FocusedClipboardTarget returns the focused field when it is a text field.
func (r *FieldsRow) FocusedClipboardTarget() core.ClipboardTarget {
	if r.focus < 0 || r.focus >= len(r.fields) || !r.enabled(r.focus) {
		return nil
	}
	target, _ := r.fields[r.focus].(core.ClipboardTarget)
	return target
}
