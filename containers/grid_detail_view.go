package containers

import (
	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/controls"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/layout"
	"github.com/radix29/tuikit/widgets"
)

// GridDetailView hosts a toolbar, a grid and a passive readout separated by a
// splitter. Children are borrowed and fixed for its lifetime. Application data,
// commands and clipboard menus remain with the caller.
type GridDetailView struct {
	Grid     *controls.DataGrid
	Details  *InfoPane
	Splitter *layout.Splitter
	Tools    controls.ToolRow
	Field    *widgets.InputField
	Menu     *controls.ContextMenu

	ToolsDisabled func() bool
	OnFieldMenu   func(*widgets.InputField, int, int)
	// OnGridPress runs after an accepted left press, unless its callback replaced
	// the source or changed the layout. beforeRow is the previous selected row.
	OnGridPress func(x, beforeRow int)

	rect         core.Rect
	toolRect     core.Rect
	active       bool
	fieldFocused bool
	fieldVisible bool
	gesture      core.Gesture[viewZone]
	overlayGuard core.OverlayGuard[bool]
	epoch        uint64
}

type viewZone int

const (
	viewInert viewZone = iota
	viewGrid
	viewField
	viewSplitter
)

func NewGridDetailView(grid *controls.DataGrid, details *InfoPane, splitter *layout.Splitter) *GridDetailView {
	v := &GridDetailView{Grid: grid, Details: details, Splitter: splitter}
	selected := grid.OnSelectRow
	grid.OnSelectRow = func(row int) {
		details.Scroll = 0
		if selected != nil {
			selected(row)
		}
	}
	previous := grid.OnSourceChanging
	grid.OnSourceChanging = func() {
		v.CancelMouseDrag()
		details.Invalidate()
		if previous != nil {
			previous()
		}
	}
	return v
}

func (v *GridDetailView) Bounds() core.Rect { return v.rect }

func (v *GridDetailView) SetBounds(x, y, w, h int) {
	r := core.Rect{X: x, Y: y, W: max(0, w), H: max(0, h)}
	if r != v.rect {
		v.CancelMouseDrag()
	}
	v.rect = r
	v.toolRect = core.Rect{X: x, Y: y, W: r.W, H: min(r.H, 1)}
	v.Splitter.SetBounds(x, y+min(r.H, 1), r.W, max(0, r.H-1))
	v.layoutChildren()
	v.LayoutTools()
}

func (v *GridDetailView) layoutChildren() {
	r := v.Splitter.FirstRect()
	v.Grid.SetBounds(r.X, r.Y, max(0, r.W), max(0, r.H))
	r = v.Splitter.SecondRect()
	v.Details.SetBounds(r.X, r.Y, r.W, r.H)
}

// LayoutTools also retires a field gesture when changing labels moves or hides it.
func (v *GridDetailView) LayoutTools() {
	x := v.Tools.Layout(v.toolRect, "")
	visible := false
	if v.Field != nil {
		old := v.Field.Bounds()
		visible = v.toolRect.H > 0 && x+old.W <= v.toolRect.Right()
		if visible {
			v.Field.SetBounds(x, v.toolRect.Y)
		} else {
			v.Field.SetBounds(-1, -1)
		}
		if old != v.Field.Bounds() {
			v.CancelMouseDrag()
		}
	}
	v.fieldVisible = visible
	if !visible {
		v.SetFieldFocused(false)
	}
}

func (v *GridDetailView) FieldVisible() bool { return v.fieldVisible }
func (v *GridDetailView) FieldFocused() bool { return v.fieldFocused }
func (v *GridDetailView) Focused() bool      { return v.active }

func (v *GridDetailView) SetFieldFocused(on bool) {
	v.fieldFocused = on && v.fieldVisible
	v.Grid.Focus(v.active && !v.fieldFocused)
	if v.Field != nil {
		v.Field.Focus(v.active && v.fieldFocused)
	}
}

func (v *GridDetailView) Focus(on bool) {
	if !on {
		v.CancelMouseDrag()
	}
	v.active = on
	v.SetFieldFocused(v.fieldFocused)
	v.Splitter.Focus(on)
}

func (v *GridDetailView) CancelMouseDrag() {
	v.epoch++
	v.gesture.Cancel()
	v.Grid.CancelMouseDrag()
	v.Splitter.CancelMouseDrag()
	if v.Field != nil {
		v.Field.CancelMouseDrag()
	}
}

func (v *GridDetailView) Draw(s tcell.Screen) {
	v.DrawContent(s)
	v.DrawOverlay(s)
}

func (v *GridDetailView) DrawContent(s tcell.Screen) {
	v.LayoutTools()
	clip := core.NewClipScreen(s)
	clip.SetClip(v.rect)
	v.Tools.Draw(clip, v.toolRect, nil, v.ToolsDisabled != nil && v.ToolsDisabled())
	if v.fieldVisible {
		v.Field.Draw(clip)
	}
	v.Grid.Draw(clip)
	v.Splitter.Draw(clip)
	v.Details.Draw(clip)
}

func (v *GridDetailView) OverlayActive() bool        { return v.Grid.OverlayActive() }
func (v *GridDetailView) DrawOverlay(s tcell.Screen) { v.Grid.DrawOverlay(s) }

func (v *GridDetailView) HandleKey(ev *tcell.EventKey) bool {
	if v.OverlayActive() {
		return v.Grid.HandleKey(ev)
	}
	// Tab steps grid -> field -> out; reverse Tab undoes it, field -> grid -> out.
	switch core.TabDirection(ev) {
	case 1:
		if !v.fieldFocused && v.fieldVisible {
			v.SetFieldFocused(true)
			return true
		}
		v.SetFieldFocused(false)
		return false
	case -1:
		if v.fieldFocused {
			v.SetFieldFocused(false)
			return true
		}
		return false
	}
	if v.Details.HandleKey(ev) {
		return true
	}
	if v.Splitter.HandleKey(ev) {
		v.CancelMouseDrag()
		v.layoutChildren()
		return true
	}
	if v.fieldFocused {
		return v.Field.HandleKey(ev)
	}
	return v.Grid.HandleKey(ev)
}

// FocusedClipboardTarget prioritizes the owned value popup, then an active
// field. The host retains its ordinary raw-record clipboard policy.
func (v *GridDetailView) FocusedClipboardTarget() core.ClipboardTarget {
	if v.Grid.CanSelectAll() {
		return v.Grid
	}
	if v.active && v.fieldFocused && v.fieldVisible {
		return v.Field
	}
	return nil
}

func (v *GridDetailView) HandleMouse(ev *tcell.EventMouse) bool {
	if ev.Buttons() == tcell.ButtonNone {
		v.gesture.Release()
		children := []core.MouseHandler{v.Grid, v.Splitter}
		if v.Field != nil {
			children = append(children, v.Field)
		}
		return core.ReleaseMouse(ev, children...)
	}
	if v.gesture.Cancelled() {
		return true
	}
	_, held := v.gesture.Owner()
	if v.overlayGuard.Drop(ev, !held && ev.Buttons() == tcell.Button1, v.OverlayActive) {
		v.CancelMouseDrag()
		return true
	}
	if v.gesture.Route(ev, v.routeDrag) {
		return true
	}
	if v.OverlayActive() {
		v.gesture.ArmButton(ev, viewGrid, ev.Buttons())
		v.SetFieldFocused(false)
		return v.Grid.HandleMouse(ev)
	}
	x, y := ev.Position()
	v.gesture.ArmButton(ev, viewInert, ev.Buttons())
	if !v.rect.Contains(x, y) {
		return false
	}
	if v.Details.HandleMouse(ev) {
		return true
	}
	if v.Splitter.HandleMouse(ev) {
		v.gesture.Arm(ev, viewSplitter)
		v.layoutChildren()
		return true
	}
	if v.fieldVisible && v.Field.HitTest(x, y) {
		if ev.Buttons() == tcell.Button1 {
			v.gesture.Arm(ev, viewField)
			v.SetFieldFocused(true)
			return v.Field.HandleMouse(ev)
		}
		if ev.Buttons() == tcell.Button2 && v.OnFieldMenu != nil {
			v.SetFieldFocused(true)
			v.OnFieldMenu(v.Field, x, y)
			return true
		}
	}
	if ev.Buttons() == tcell.Button1 && v.toolRect.Contains(x, y) {
		var menu controls.MenuShower
		if v.Menu != nil {
			menu = v.Menu
		}
		v.Tools.Press(v.toolRect, x, y, menu, v.rect)
		return true
	}
	if ev.Buttons() == tcell.Button1 || ev.Buttons() == tcell.Button2 {
		v.gesture.ArmButton(ev, viewGrid, ev.Buttons())
		before, epoch := v.Grid.SelectedRow(), v.epoch
		if v.Grid.HandleMouse(ev) {
			if v.epoch == epoch {
				v.SetFieldFocused(false)
				if ev.Buttons() == tcell.Button1 && v.OnGridPress != nil {
					v.OnGridPress(x, before)
				}
			}
			return true
		}
		v.gesture.ArmButton(ev, viewInert, ev.Buttons())
		return false
	}
	return v.Grid.HandleMouse(ev)
}

func (v *GridDetailView) routeDrag(ev *tcell.EventMouse, zone viewZone) {
	switch zone {
	case viewSplitter:
		if v.Splitter.HandleMouse(ev) {
			v.layoutChildren()
		}
	case viewField:
		v.Field.HandleMouse(ev)
	case viewGrid:
		v.Grid.HandleMouse(ev)
	}
}
