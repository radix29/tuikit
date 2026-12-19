package containers

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/layout"
	"github.com/radix29/tuikit/tuikittest"
)

// A host's Tab-entry assertion finds Panes (through its FocusGroup).
var _ core.FocusEntrant = (*Panes[int])(nil)

// fakePane records the mouse events and cancellations it receives.
type fakePane struct {
	rect      core.Rect
	focused   bool
	events    []tcell.ButtonMask
	cancelled int
	overlay   bool
}

func (c *fakePane) Focus(on bool)                  { c.focused = on }
func (c *fakePane) Focused() bool                  { return c.focused }
func (c *fakePane) Bounds() core.Rect              { return c.rect }
func (c *fakePane) CancelMouseDrag()               { c.cancelled++ }
func (c *fakePane) OverlayActive() bool            { return c.overlay }
func (c *fakePane) HandleKey(*tcell.EventKey) bool { return false }
func (c *fakePane) HandleMouse(ev *tcell.EventMouse) bool {
	c.events = append(c.events, ev.Buttons())
	return true
}

// newPaneFixture lays out top (rows 0-9) and bottom (rows 11-19) children of a
// 40x20 host either side of a stack splitter at row 10.
func newPaneFixture() (*Panes[int], *fakePane, *fakePane, *layout.Splitter) {
	top, bottom := &fakePane{}, &fakePane{}
	split := layout.NewStackSplitter("")
	p := &Panes[int]{}
	p.SetStops(core.FocusStop[int]{ID: 0, Control: top}, core.FocusStop[int]{ID: 1, Control: bottom})
	p.SetSplitters(split)
	place := func() {
		top.rect, bottom.rect = split.FirstRect(), split.SecondRect()
	}
	p.OnLayout = place
	p.SetBounds(0, 0, 40, 20)
	split.SetBounds(0, 0, 40, 20)
	place()
	p.Focus(true)
	return p, top, bottom, split
}

func TestPanesPressOwnsTheGestureUntilRelease(t *testing.T) {
	p, top, bottom, _ := newPaneFixture()
	py := bottom.rect.Y + 1
	if !p.HandleMouse(tuikittest.Press(2, py)) || p.Selected() != 1 || !bottom.focused || top.focused {
		t.Fatal("a press on the bottom child did not route and focus it")
	}
	// Dragged over the top child and out of the host: still the bottom's.
	p.HandleMouse(tuikittest.Press(2, 1))
	p.HandleMouse(tuikittest.Press(60, 40))
	if len(top.events) != 0 || len(bottom.events) != 3 {
		t.Fatalf("held input left its owner: top %v, bottom %v", top.events, bottom.events)
	}
	// A wheel mid-gesture is swallowed.
	p.HandleMouse(tuikittest.Mouse(2, 1, tcell.WheelDown))
	if len(top.events) != 0 || len(bottom.events) != 3 {
		t.Fatal("a held-gesture wheel was routed")
	}
	// The release reaches both children wherever it lands.
	p.HandleMouse(tuikittest.Release(60, 40))
	if len(top.events) != 1 || len(bottom.events) != 4 || p.Held() {
		t.Fatalf("release did not reach every child: top %v, bottom %v", top.events, bottom.events)
	}
}

func TestPanesWheelToOwner(t *testing.T) {
	p, top, bottom, _ := newPaneFixture()
	p.WheelToOwner = true
	p.HandleMouse(tuikittest.Press(2, bottom.rect.Y+1))
	p.HandleMouse(tuikittest.Mouse(2, 1, tcell.WheelDown))
	if len(top.events) != 0 || len(bottom.events) != 2 {
		t.Fatalf("held wheel did not go to its owner: top %v, bottom %v", top.events, bottom.events)
	}
	p.HandleMouse(tuikittest.Release(2, 1))
	// Without a gesture the wheel goes to the child under the pointer, focus unchanged.
	p.HandleMouse(tuikittest.Mouse(2, 1, tcell.WheelDown))
	if len(top.events) != 2 || p.Selected() != 1 {
		t.Fatal("free wheel did not reach the child under it without moving focus")
	}
}

func TestPanesSplitterDragOwnsTheGesture(t *testing.T) {
	p, top, bottom, split := newPaneFixture()
	y := split.SplitPos()
	p.HandleMouse(tuikittest.Press(2, y))
	p.HandleMouse(tuikittest.Press(2, y+3))
	if split.SplitPos() != y+3 || top.rect.H != y+3 {
		t.Fatalf("splitter drag did not move and relayout: pos %d, top %v", split.SplitPos(), top.rect)
	}
	if len(top.events)+len(bottom.events) != 0 {
		t.Fatal("a splitter drag reached a child")
	}
	p.HandleMouse(tuikittest.Release(2, y+3))
}

func TestPanesClaimedChromeSwallowsRepeats(t *testing.T) {
	p, top, _, _ := newPaneFixture()
	ev := tuikittest.Press(2, 1)
	p.Claim(ev)
	if _, done := p.Intercept(tuikittest.Press(2, 2)); !done {
		t.Fatal("a claimed chrome press did not keep its repeats")
	}
	if len(top.events) != 0 {
		t.Fatal("a chrome repeat reached the child under it")
	}
}

func TestPanesRetireTheHeldGesture(t *testing.T) {
	for _, action := range []string{"blur", "resize", "splitter-key"} {
		t.Run(action, func(t *testing.T) {
			p, top, bottom, split := newPaneFixture()
			p.HandleMouse(tuikittest.Press(2, 1))
			switch action {
			case "blur":
				p.Focus(false)
				p.Focus(true)
			case "resize":
				p.SetBounds(0, 0, 39, 20)
			case "splitter-key":
				if !p.HandleKey(tuikittest.Key(tcell.KeyDown, tcell.ModCtrl)) {
					t.Fatal("splitter key not taken")
				}
			}
			if top.cancelled == 0 || bottom.cancelled == 0 {
				t.Fatal("retirement did not cancel the children's own capture")
			}
			pos := split.SplitPos()
			p.HandleMouse(tuikittest.Press(2, 2))
			p.HandleMouse(tuikittest.Press(2, pos))
			if len(top.events) != 1 || len(bottom.events) != 0 || split.SplitPos() != pos {
				t.Fatal("held input after retirement reached an owner")
			}
			// Nor an overlay that opened after it: the press is retired, not
			// transferred.
			top.overlay = true
			p.HandleMouse(tuikittest.Press(2, 3))
			p.HandleMouse(tuikittest.Mouse(2, 3, tcell.WheelDown))
			top.overlay = false
			if len(top.events) != 1 {
				t.Fatal("a retired press reached an overlay opened after it")
			}
			p.HandleMouse(tuikittest.Release(2, 2))
			p.HandleMouse(tuikittest.Press(2, bottom.rect.Y+1))
			if len(bottom.events) != 2 {
				t.Fatal("the first fresh press after the release was lost")
			}
		})
	}
}

func TestPanesOverlayOutranksPositionAndDropsAChangedPress(t *testing.T) {
	p, top, bottom, _ := newPaneFixture()
	// The press opens the top child's overlay; the held repeat is dropped.
	p.HandleMouse(tuikittest.Press(2, 1))
	top.overlay = true
	if !p.HandleMouse(tuikittest.Press(2, 2)) || len(top.events) != 1 {
		t.Fatal("a held press survived the overlay it opened")
	}
	p.HandleMouse(tuikittest.Release(2, 2))
	// A fresh press over the bottom child goes to the overlay's owner.
	p.HandleMouse(tuikittest.Press(2, bottom.rect.Y+1))
	if len(top.events) != 3 || len(bottom.events) != 1 {
		t.Fatalf("overlay did not outrank position: top %v, bottom %v", top.events, bottom.events)
	}
	if p.OverlayChild() != top {
		t.Fatal("OverlayChild is not the overlay's owner")
	}
}

func TestPanesWheelFocusFocusesTheScrolledChild(t *testing.T) {
	for _, on := range []bool{false, true} {
		p, top, _, _ := newPaneFixture()
		p.WheelFocus = on
		p.Select(1)
		p.HandleMouse(tuikittest.Mouse(2, 1, tcell.WheelDown))
		if len(top.events) != 1 || (p.Selected() == 0) != on {
			t.Fatalf("WheelFocus=%v: wheel reached top %d times, focus %d", on, len(top.events), p.Selected())
		}
	}
}

func TestPanesHeldWheelNeverReachesAPopupOpenedSinceThePress(t *testing.T) {
	p, top, bottom, _ := newPaneFixture()
	p.WheelToOwner = true
	p.HandleMouse(tuikittest.Press(2, bottom.rect.Y+1))
	top.overlay = true
	p.HandleMouse(tuikittest.Mouse(2, 1, tcell.WheelDown))
	if len(top.events) != 0 || len(bottom.events) != 1 {
		t.Fatalf("held wheel crossed an overlay change: top %v, bottom %v", top.events, bottom.events)
	}
}
