package loop

import "github.com/gdamore/tcell/v3"

// Frame is whether the event EventLoop.Dispatch just handled needs a frame.
type Frame int

const (
	// DrawFrame: the event may have changed the screen; draw.
	DrawFrame Frame = iota
	// FrameUnlessQueued: pointer motion, skippable while more events are
	// queued — the queued one will draw, and the last of a burst always does.
	FrameUnlessQueued
	// SkipFrame: nothing on screen changed (a buffered paste key, a quit).
	SkipFrame
)

// WheelButtons is every wheel direction in a tcell.ButtonMask. Wheel notches
// arrive as repeated identical masks, but each is a discrete scroll, not
// motion, so EventLoop never coalesces one.
const WheelButtons = tcell.WheelUp | tcell.WheelDown | tcell.WheelLeft | tcell.WheelRight

// EventLoop is a tcell v3 host's event loop: it drains the Poster, gives the
// host's filter first refusal, dispatches keys, mouse events and resizes to
// the host's handlers, and draws — skipping the frame for pointer motion with
// more already queued. Every field is optional; set them before Run, on the UI
// goroutine. Every handler runs on that goroutine.
//
// The host draws its first frame itself, before Run: Run draws only after an
// event.
//
//	l := loop.EventLoop{Screen: s, Poster: &p, Key: h.key, Mouse: h.mouse,
//		Resize: h.layout, Draw: h.draw}
//	h.draw()
//	l.Run()
//
// Why motion is coalesced: all-motion tracking sends an event per cell the
// pointer crosses, and a frame over a large grid costs milliseconds — a
// 400-event drag in goSSMS drew 406 frames and left the screen 2.2 s behind
// the pointer. Presses, releases and wheel notches still draw each, so a
// widget that lays itself out in Draw (a menu just opened by the press) is on
// screen before the next event is hit-tested against it.
type EventLoop struct {
	// Screen is what Run reads events from and Dispatch Syncs on a resize. A
	// nil Screen (a screenless test calling Dispatch) skips the Sync.
	Screen tcell.Screen

	// Poster is drained at the top of every Dispatch, whatever the event —
	// its own wakeup, a key, a resize — so a post racing this instant still
	// gets its own wake (Poster.Drain).
	Poster *Poster

	// Before runs after the drain and before the event is looked at (sync an
	// overlay stack the drained callbacks may have changed, so routing sees
	// it).
	Before func()

	// Filter gets every event first. consumed means it was handled and is not
	// dispatched; skip means also that it needs no frame, which ends Dispatch
	// before After. A bracketed paste is the case: its markers and every key
	// between them are pasted content, not typing, and a frame per buffered
	// key made a 170 KB paste in goSSMS take minutes — only the buffered keys
	// should skip, so a lost end marker never freezes the screen.
	Filter func(ev tcell.Event) (consumed, skip bool)

	// Resize runs after Screen.Sync on a *tcell.EventResize: lay out again.
	Resize func()

	// Key handles a key and reports whether the loop should quit. A quitting
	// Dispatch skips After and the frame.
	Key func(ev *tcell.EventKey) (quit bool)

	// Mouse handles a mouse event. During it, LastButtons is still the
	// previous mouse event's mask, so the handler can tell a resent held
	// button from a fresh press.
	Mouse func(ev *tcell.EventMouse)

	// Event handles every other event type, except *tcell.EventInterrupt —
	// a Poster wakeup, whose work the drain already did.
	Event func(ev tcell.Event)

	// After runs once the event is handled, before the frame (re-sync what the
	// event may have opened or closed, since Draw renders from it).
	After func()

	// Draw renders a frame; Run calls it, Dispatch never does.
	Draw func()

	lastButtons tcell.ButtonMask
}

// Run reads Screen's EventQ() until a Key handler quits (true) or the channel
// closes (Fini; false), dispatching each event and drawing the frames it
// needs. Screen must be set.
func (l *EventLoop) Run() (quit bool) {
	for ev := range l.Screen.EventQ() {
		quit, need := l.Dispatch(ev)
		if quit {
			return true
		}
		if need == SkipFrame || need == FrameUnlessQueued && len(l.Screen.EventQ()) > 0 {
			continue
		}
		if l.Draw != nil {
			l.Draw()
		}
	}
	return false
}

// Dispatch handles one event and reports whether the loop should quit and
// whether the event needs a frame. It never draws, so a test can feed events
// and count the frames Run would draw.
func (l *EventLoop) Dispatch(ev tcell.Event) (quit bool, need Frame) {
	if l.Poster != nil {
		l.Poster.Drain()
	}
	if l.Before != nil {
		l.Before()
	}

	consumed := false
	if l.Filter != nil {
		var skip bool
		if consumed, skip = l.Filter(ev); skip {
			return false, SkipFrame
		}
	}
	if !consumed {
		switch e := ev.(type) {
		case *tcell.EventResize:
			if l.Screen != nil {
				l.Screen.Sync()
			}
			if l.Resize != nil {
				l.Resize()
			}
		case *tcell.EventInterrupt:
			// A Poster wakeup: the drain above did its work.
		case *tcell.EventKey:
			if l.Key != nil && l.Key(e) {
				return true, SkipFrame
			}
		case *tcell.EventMouse:
			if l.Mouse != nil {
				l.Mouse(e)
			}
			// A press, a release and every wheel notch change the button
			// state; motion alone repeats it. Only motion is coalesced.
			btns := e.Buttons()
			if btns == l.lastButtons && btns&WheelButtons == 0 {
				need = FrameUnlessQueued
			}
			l.lastButtons = btns
		default:
			if l.Event != nil {
				l.Event(ev)
			}
		}
	}

	if l.After != nil {
		l.After()
	}
	return false, need
}

// LastButtons is the button mask of the last mouse event Dispatch handled —
// inside a Mouse handler, the event before the current one.
func (l *EventLoop) LastButtons() tcell.ButtonMask { return l.lastButtons }

// SetLastButtons records b as the last mouse event's mask, for a host that
// delivers a mouse event outside Dispatch (a synthesized release, a test
// calling its Mouse handler directly) and wants the next Dispatch to compare
// against it.
func (l *EventLoop) SetLastButtons(b tcell.ButtonMask) { l.lastButtons = b }
