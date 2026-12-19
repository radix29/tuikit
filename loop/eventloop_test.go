package loop

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

// syncScreen is a fakeScreen that counts Sync calls.
type syncScreen struct {
	fakeScreen
	syncs int
}

func (s *syncScreen) Sync() { s.syncs++ }

// A drag is a burst of identical-mask motion events: a motion with more
// queued draws nothing (here the release behind them draws the burst's end),
// while the press, the release and every wheel notch draw each.
func TestEventLoopCoalescesQueuedMotionOnly(t *testing.T) {
	s := &syncScreen{fakeScreen: *newFake(16)}
	frames := 0
	l := EventLoop{Screen: s, Draw: func() { frames++ }}

	mouse := func(b tcell.ButtonMask) tcell.Event { return tcell.NewEventMouse(1, 1, b, 0) }
	evs := []tcell.Event{
		mouse(tcell.Button1),                                             // press: draws
		mouse(tcell.Button1), mouse(tcell.Button1), mouse(tcell.Button1), // motion: all queued behind more, none draw
		mouse(tcell.ButtonNone),                        // release: draws
		mouse(tcell.WheelDown), mouse(tcell.WheelDown), // two notches: each draws
	}
	for _, ev := range evs {
		s.q <- ev
	}
	close(s.q)
	if l.Run() {
		t.Fatal("Run reported a quit with no Key handler")
	}
	if want := 1 + 0 + 1 + 2; frames != want {
		t.Errorf("frames = %d, want %d", frames, want)
	}
}

// Dispatch drains the Poster before anything else, runs Before/After around
// the handler, and Syncs the screen ahead of Resize.
func TestEventLoopDispatchOrder(t *testing.T) {
	s := &syncScreen{fakeScreen: *newFake(1)}
	var p Poster
	var got []string
	p.Queue(func() { got = append(got, "drain") })
	l := EventLoop{
		Screen: s, Poster: &p,
		Before: func() { got = append(got, "before") },
		Resize: func() { got = append(got, "resize") },
		After:  func() { got = append(got, "after") },
	}
	if quit, need := l.Dispatch(tcell.NewEventResize(80, 25)); quit || need != DrawFrame {
		t.Fatalf("Dispatch(resize) = %v, %v; want false, DrawFrame", quit, need)
	}
	want := []string{"drain", "before", "resize", "after"}
	if len(got) != len(want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
	if s.syncs != 1 {
		t.Errorf("Sync calls = %d, want 1", s.syncs)
	}
}

// A filter's skip ends Dispatch with no frame and no After; consumed alone
// stops the dispatch but still runs After and draws.
func TestEventLoopFilter(t *testing.T) {
	var keys, afters int
	verdict := struct{ consumed, skip bool }{}
	l := EventLoop{
		Filter: func(tcell.Event) (bool, bool) { return verdict.consumed, verdict.skip },
		Key:    func(*tcell.EventKey) bool { keys++; return false },
		After:  func() { afters++ },
	}
	key := tcell.NewEventKey(tcell.KeyRune, "x", 0)

	verdict.consumed, verdict.skip = true, true
	if _, need := l.Dispatch(key); need != SkipFrame || keys != 0 || afters != 0 {
		t.Errorf("skip: need=%v keys=%d afters=%d, want SkipFrame 0 0", need, keys, afters)
	}
	verdict.consumed, verdict.skip = true, false
	if _, need := l.Dispatch(key); need != DrawFrame || keys != 0 || afters != 1 {
		t.Errorf("consumed: need=%v keys=%d afters=%d, want DrawFrame 0 1", need, keys, afters)
	}
	verdict.consumed = false
	if _, need := l.Dispatch(key); need != DrawFrame || keys != 1 || afters != 2 {
		t.Errorf("unfiltered: need=%v keys=%d afters=%d, want DrawFrame 1 2", need, keys, afters)
	}
}

// A quitting key ends Run with true, skips After, and draws nothing.
func TestEventLoopQuit(t *testing.T) {
	s := newFake(4)
	frames, afters := 0, 0
	l := EventLoop{
		Screen: s,
		Key:    func(e *tcell.EventKey) bool { return e.Key() == tcell.KeyCtrlQ },
		After:  func() { afters++ },
		Draw:   func() { frames++ },
	}
	s.q <- tcell.NewEventKey(tcell.KeyRune, "a", 0)
	s.q <- tcell.NewEventKey(tcell.KeyCtrlQ, "", 0)
	s.q <- tcell.NewEventKey(tcell.KeyRune, "b", 0)
	if !l.Run() {
		t.Fatal("Run did not report the quit")
	}
	if frames != 1 || afters != 1 {
		t.Errorf("frames=%d afters=%d, want 1 1 (the key before the quit only)", frames, afters)
	}
	if len(s.q) != 1 {
		t.Errorf("queue holds %d events, want the one after the quit unread", len(s.q))
	}
}

// Inside Mouse, LastButtons is the previous event's mask, so a handler can
// tell a resent held button from a fresh press.
func TestEventLoopLastButtonsDuringMouse(t *testing.T) {
	var seen []tcell.ButtonMask
	var l EventLoop
	l.Mouse = func(*tcell.EventMouse) { seen = append(seen, l.LastButtons()) }
	l.Dispatch(tcell.NewEventMouse(0, 0, tcell.Button2, 0))
	l.Dispatch(tcell.NewEventMouse(0, 0, tcell.Button2, 0))
	if len(seen) != 2 || seen[0] != tcell.ButtonNone || seen[1] != tcell.Button2 {
		t.Errorf("LastButtons inside Mouse = %v, want [None Button2]", seen)
	}
	l.SetLastButtons(tcell.ButtonNone)
	if _, need := l.Dispatch(tcell.NewEventMouse(0, 0, tcell.Button2, 0)); need != DrawFrame {
		t.Errorf("after SetLastButtons(None), a Button2 = %v, want DrawFrame (a press)", need)
	}
}

// An interrupt is a Poster wakeup and reaches no handler; any other event
// type reaches Event.
func TestEventLoopOtherEvents(t *testing.T) {
	var others []tcell.Event
	l := EventLoop{Event: func(ev tcell.Event) { others = append(others, ev) }}
	l.Dispatch(tcell.NewEventInterrupt(nil))
	focus := tcell.NewEventFocus(true)
	l.Dispatch(focus)
	if len(others) != 1 || others[0] != focus {
		t.Errorf("Event saw %v, want only the focus event", others)
	}
}

// The last motion of a burst, with nothing queued behind it, draws: the
// pointer's final position is always on screen.
func TestEventLoopDrawsTheLastQueuedMotion(t *testing.T) {
	s := newFake(8)
	frames := 0
	l := EventLoop{Screen: s, Draw: func() { frames++ }}
	for range 4 {
		s.q <- tcell.NewEventMouse(1, 1, tcell.Button1, 0)
	}
	close(s.q)
	l.Run()
	if frames != 2 {
		t.Errorf("frames = %d, want 2 (the press and the burst's last motion)", frames)
	}
}
