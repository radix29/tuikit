# Architecture

`README.md` maps the packages, their dependency direction and the design
principles. This file holds the long-form *why* behind the idioms a host must
follow, and the rules that the code doesn't make obvious. Each rule is a bug
that shipped in an application built on tuikit (goSSMS); the test named with
it is the one that fails when the rule is broken.

## Threading

tuikit does no locking. Every widget, and every package-level setting
(README § Design principles, "Package-level settings"), belongs to the host's one UI goroutine.
A background goroutine never touches a widget: it posts its result to the UI
goroutine, which applies it. A host on tcell v3 wakes its loop through the
screen's `EventQ()` channel — there is no `PostEvent`/`PollEvent` — and must
send that wakeup from the background goroutine itself, not from inside the
callback it posted: a wakeup queued inside a callback that runs only after a
wakeup never fires, and the result sits until an unrelated keypress.
`loop.Poster` is that protocol written once — post from any goroutine, one
coalesced non-blocking wakeup per burst, a drain at the top of every loop
iteration, and a close that orders `Fini()` against a wake in flight; a host
uses it rather than hand-rolling the queue (`loop/poster_test.go` holds the
races each rule answers).
A load that a newer one supersedes (a preview following the selection, a
tree node's children, search-as-you-type) goes through `loop.Latest`: its
token drops the superseded result *and* its cancel stops the superseded run,
so it releases its connection now rather than at its timeout — every copy
that shipped with only the token was a bug (`loop/latest_test.go`).
The background goroutine itself starts through `loop.Runner`. The UI
goroutine cannot recover a panic on another goroutine, so an unrecovered one
kills the process before the host's `Fini()` restores the terminal. `Go`
labels the goroutine (pprof `op`, which the traceback header prints) and hands
a recovered panic, with the stack captured where it happened, to the host's
`Report`; `GoRepair` first posts a repair for UI state the operation latched
(a dimmed toolbar, a "loading" flag) — before the report, so the status bar's
last word is the panic; `GoOnce` is `GoRepair` for a single-flight
button, owning its busy latch so a panic releases it too; `FanOut` is a bounded pool that recovers each item on
its own and fills its queue before any worker starts, so a dead worker cannot
block the producer; `Tick` is the redraw clock a spinner drawn from elapsed
time needs, stopped when the caller closes `done` (`loop/runner_test.go`). Like `Poster`, it is plumbing the
host calls, not a control: the rule below still holds.

**Async state is data, not goroutines.** No tuikit control spawns a goroutine
or owns a timer:

- `widgets.Spinner` is a function of elapsed time (`Frame(elapsed)`,
  `FrameSince(start)`), redrawn from the host's clock.
- `propsheet.PropertySheet` asks for a page with `OnLoadPage(page, seq)` and
  takes the answer through `SetPageForm`/`SetPageError`, both on the UI
  goroutine; a stale `seq` is ignored. While the host applies, the sheet
  locks its form (`formLocked`), so nothing writes a widget a pipeline
  goroutine is reading.
- `dialogs.FileDialog` is the one place that paints outside the draw cycle:
  `FileSystem` is synchronous, and for a `BlockingFileSystem` (a remote one)
  `showBusy` draws a "Listing ..." line and calls `Screen.Show()` before the
  call, because there is no frame between the keypress and the blocked call.
  An async `FileSystem` was deliberately not built: it turns Tab completion
  and the overwrite check into callback chains for a wait the indicator
  explains.
- `clipboard.Write`/`Read` block on a shell-out or the Win32 clipboard lock
  (bounded, about two seconds) and start no goroutine. The OSC 52 fallback
  (tcell's `SetClipboard`/`GetClipboard`) writes to the terminal, so it
  belongs on the UI goroutine. `clipboard.Dispatcher` encodes both: it runs
  Write/Read through the host's `Go`, returns through its `Post`
  (`loop.Poster.Post`), orders several copies in flight (newest wins), and
  is itself called only on the UI goroutine. A host calling Write/Read
  directly owns that ordering itself.
- `dialogs.ProgressDialog.Run` likewise starts nothing of its own: the work
  and the spinner's clock run on the host's `loop.Runner`, and every report
  and the result come back through its `loop.Poster`. Called on the UI
  goroutine; it refuses a second job while one holds the dialog (running the
  job's `Repair`, since the caller's latch would otherwise stay set), drops a
  report from a finished job, releases the dialog on a panic, and reports
  `cancelled` only when Cancel was pressed *and* the work failed — a write that
  completed before the cancel reached it is a success
  (`dialogs/progress_run_test.go`).

## Mouse gestures

tcell's all-motion tracking resends the held button on every motion event.
Everything below follows from that.

### Press latches

Any widget acting on `Button1` (toolbar button, menu label, tree toggle)
holds a `core.PressLatch`: set on the press, cleared on the matching
`ButtonNone`, or the action refires on every motion while the button is held.
It guards only a resend over the widget that armed it. `InputField` holds a
hand-rolled `mouseDragging` bool for the same purpose; the widgets with
several drag zones hold one `core.Gesture` instead (§ One owner per press
inside a widget).

### The dialog button row

`ModalDialog`'s button row sees the whole gesture: every event passes
`TrackPress` (via `ConsumeOutsideClick` and `ButtonClicked`), which calls
`Fresh` on every `Button1`, so only a gesture's first press can click a button
— a drag from the message, a list, a scrollbar, a checkbox or from outside the
box does not. A dialog that offers events to an open drop-down list ahead of
`ConsumeOutsideClick` calls `TrackPress` first, or the list's pick goes unseen
and its resends look fresh.

A dialog button closes the dialog on the *press*, so the release never reaches
its latch reset (the dialog is already hidden). The next showing then refused
its first click and looked frozen; `ModalDialog.Show()` clears both latches.

A row with a left group as well (a destructive button kept away from the
default, like goSSMS's Connect dialog's Delete) is one row, not two calls:
`DrawSplitButtons` and `SplitButtonClicked` share `SplitButtonLayout`, which
drops the left group to the row below when a clamped dialog cannot fit both
side by side, so the groups never overlap. Draw status between them in its
`GapX`/`GapW`, not at an offset of your own.

### Routers: a press claims the gesture

A positional router (the host's top-level mouse handler, a panel holding
several children) sees a drag that began elsewhere drift onto a latch-owning
widget as a fresh-looking `Button1`. So **a press claims the gesture**: the
router records the claiming region and replays every event to it until
release. That record is `core.Gesture[Z]`, one per router (`propsheet`'s sheet
holds one):

- `Release` on `ButtonNone`, beside forwarding the release to latch-bearing
  children;
- `Route(ev, routeDrag)` ahead of any bounds check;
- `Arm` at every claiming branch.

The router keeps only its zone enum and `routeDrag`'s `switch`. `Route`
swallows a mid-gesture wheel tick; a router whose grids take the wheel
mid-gesture reads `Owner()` instead. Regions that already acted swallow
repeats. `layout.Splitter` starts a resize only from a press on its bar, so a
selection drag crossing it doesn't grab it.

Two consequences:

- A host with an early `return` in `HandleMouse` forwards `ButtonNone` to its
  latch-bearing children first, or a drag ending outside leaves a child
  latched and swallowing its next press. A dialog driving a flat focus ring
  forwards it to its focused text field with
  `dialogs.ForwardReleaseToFocusedField`.
- A host that opens a dialog from a press (a context-menu item) drops the
  held `Button1` when its modal layer changes mid-gesture; otherwise
  twitching before release fires whatever dialog button is under the pointer.
  `core.OverlayGuard[S]` is that rule: the host's `S` is a comparable
  snapshot of its layers (top dialog, which menus are open), and
  `Drop(ev, fresh, snap)` (`snap` a func, read only for `Button1`), called before any routing with its router-level
  `PressLatch` verdict, records it on the fresh press and reports a held
  `Button1` taken under a different one. Releases always pass.
- A layer that must reset its latches on a release but must not see where it
  landed — the one under an open dialog or menu, a child the gesture left —
  gets `core.ReleaseNowhere(ev)` instead: `ButtonNone` at (-1, -1). Motion is
  `ButtonNone` too, so the real position would light hover behind the
  overlay.

### One owner per press inside a widget

A widget with several drag zones is a router too. `DataGrid` (cells, row
header, Ctrl+mark, both scrollbars, column separator, inert header/status),
`Editor` (text, both scrollbars, completion item and scrollbar), `TreeView`
(an acted-on row or title button, both scrollbars), `propsheet.Form` (a
row's index, its scrollbar) and `ValueViewer` (text, Close, inert border and
hint) each hold one `core.Gesture` over their own zone
type. Zones are hit-tested only on the fresh press; every later `Button1`
goes to the owner, routed ahead of the bounds test, and a release anywhere
ends it. One latch per zone, each branch testing only some of the others,
let a cell-selection drag resize a column, grab a scrollbar or re-sort on a
header. A press that acted or did nothing still arms a zone whose route does
nothing, so a drag from it never reaches a cell as a fresh press. Scrollbars
use `core.OnScrollbar`/`OnScrollbarH` for the press and
`ScrollOffsetForDrag` for every event; `HandleScrollbarDrag` stays for
widgets with a single bool latch, which pass it their fresh-press verdict
(`PressLatch`, `ModalDialog`'s `TrackPress`): only a fresh press on the bar
starts a drag, so a row press dragged onto the bar column never grabs it. A
view onto a canvas scrolled in both axes uses `core.Viewport`, whose
`HandleScrollbars` latches one bar on a fresh press and gives it every later
`Button1` until `Release`, so a drag crossing the other bar stays on its own.

A selection drag (DataGrid cells and row header, Editor text, both wrap
modes) that leaves the content clamps the pointer to the row or column just
beyond the view and scrolls one toward it per motion event: tuikit has no
timer, so a pointer resting outside does not keep scrolling. A toggle grid's
drag paints only cells under the pointer and never scrolls.

### core.Drag: carrying a payload between regions

A drag that drops something on another region (goSSMS's Object Explorer node
into a query editor) is a router-level gesture, not a widget's. `core.Drag[P]`
is armed on a fresh press from what the press hit, starts only once the
pointer is `Threshold` cells away (a press held still is a click), and hands
the payload back from `Release` only if it started. The host calls `Release`
on `ButtonNone` before `Route`, and `Route` ahead of its `Gesture`, menu row
and splitter, so an armed drag takes every event until the release; any
other button cancels it. Whether the drop is still valid (no modal opened
mid-drag) and what it does are the host's.

### dialogs.Stack: releases go to every open dialog

`Stack.HandleMouse` hands a release to every open dialog, not just the front
one. A dialog that opened a child from a button press never sees that release,
so its next press was refused as a continuation. Dialogs underneath only reset
latches; acting needs `Button1`.

### dialogs.FieldGesture

A click in a `widgets.InputField` starts a selection drag (as one in an
`Editor` does, or an item or thumb drag in a `ListBox`), and the dialog must
end it on release *wherever* the pointer lands, replay motion to the control
without hit-testing, and drop the latch on `Show`. `FieldGesture` holds any
`core.MouseHandler`; one that is also a `core.DragCanceller` (InputField,
ListBox, Editor) has its own latch dropped by `Clear`. Each call's placement
is non-local:

- `Release` at the very top of `HandleMouse`, **before**
  `ConsumeOutsideClick` and any mode early-return — both return without
  looking at the latch, and a release outside the dialog or after it switched
  to a progress view is exactly what strands it.
- `Replay` after `ConsumeOutsideClick`, before any hit-testing — hit-testing
  motion ends the selection when the pointer leaves the field, and lets a drag
  over the button row fire a button.
- `Claim` on the press in a field, so the press is routed through the gesture
  rather than the widget's own bounds check (which a stale latch skips).
- `Clear` in `Show`, which also drops the control's own latch
  (`CancelMouseDrag`): a dialog that reuses its fields and was
  dismissed mid-drag handed back a latched field whose next press armed no
  anchor.

Seven dialogs hand-rolled this; `FieldGesture` holds it once. Hand-rolled
copies dragged to the button row and pressed it — accepting a rename or a
typed confirmation. `TestFileDialogDragOutOfPathFieldKeepsExtending` fails on
a mutation of any of the three main calls.

A dialog whose whole surface is a flat focus ring (fields, checkboxes,
drop-downs, a button row) does not place these calls itself:
`dialogs.RingMouse` is its `HandleMouse`, `FieldRingKey`/`ButtonRowKey` its
keyboard. It fixes the order — `TrackPress`; on release the latch-bearing
members and `Release`; an open drop-down's first refusal; `ConsumeOutsideClick`;
`ForwardReleaseToFocusedField`; `Replay`; buttons; `Claim` on a drag-starting
member; the rest — which five hand-rolled copies had in five variants.
`TestRingMouse` has one subtest per step. `dialogs.FieldRing` bundles the
three with the state they share (focused stop, button focus, the gesture), so
such a dialog forwards to it rather than wiring them. A dialog with tabs, a
scrollable pane or a mode keeps its own `HandleMouse`.

### Not every mouse event draws

A host may skip the frame after motion-only events while more are queued (a
grid drag fell seconds behind otherwise). State a motion handler depends on is
set in the handler, never in `Draw`.

## Overlays

A widget whose open state floats outside its rect — `DropDown`'s list,
`DataGrid`'s cell menu and "Show Value" popup, `Editor`'s completion popup,
`MenuBar`'s dropdown, a `ContextMenu` — implements `core.Overlay`. The host:

- calls `DrawOverlay(s)` after everything sharing that space. A host drawing a
  `DataGrid` calls `grid.DrawOverlay(s)` after every grid; without it the menu
  opens invisibly and swallows keys until Escape. A host that cannot draw the
  overlay from the method that draws the grid exposes its own `DrawOverlay`
  for *its* host to call last (`propsheet.GridRow` does).
  A panel opts into `layout.LayeredPanel` (`DrawContent`/`DrawOverlay`) so
  `PanelManager` joins its frame before drawing the panel's overlays, then
  draws its tab combo above them. `Panel.Draw` still calls both phases for
  standalone callers; panels without this optional interface keep their
  legacy `Draw` path. A host joining further workspace frames calls
  `PanelManager.DrawContent`, joins those frames, then calls
  `PanelManager.DrawOverlay` exactly once, before higher application menus.
  Repainting an overlay is not a substitute: a `ValueViewer` dims its
  backdrop on each draw. Overlay drawing must tolerate empty content bounds
  after resize, because a screen-centred popup can still be visible there.
  Frame glyphs or styles cannot identify ownership after an overlay draws.
- offers every event to an `OverlayActive()` widget first in its own
  `HandleKey`/`HandleMouse` — the wheel included — before positional routing
  (`core.OpenOverlay(children...)` finds it among several). For the mouse,
  `core.RouteOverlay(o, ev)` is the whole test: the event is spent if `o`
  took it or is still open after it, so a declined event never leaks under
  an open menu, and a right-click that closed the menu falls through to
  open the next one where it landed.
  A `DropDown`'s open list is clamped to the *screen*, not the dialog, so a
  dialog routing one by hand offers it every event before
  `ConsumeOutsideClick`.
- passes that refusal up a level. A `layout.Panel` holding an overlay
  implements `layout.OverlayPanel`; `PanelManager.OverlayActive` then reports
  it (or its own tab drop-down), and `PanelManager.HandleMouse` hands the
  panel every event wherever it lands, so the application can offer the
  `PanelManager` a press over a sibling pane first and the overlay's own
  outside-press rule decides (`core.MouseHandler`).
- skips a timer-driven `SetData` while a grid's overlay is open: `SetData`
  closes the popup a user opened to read.

A hover hint (`Toolbar`, `TreeView`'s title button) is an `Overlay` whose
`OverlayActive` is always false: it draws last but takes no input.

## Dialogs

- **Clip contract.** A dialog clamped to a small terminal confines its content
  only when drawn on a `core.ClipScreen`; `Stack.Draw` supplies one, a host
  drawing dialogs itself must too. `DrawBase` resets the clip before narrowing
  it, so dialogs sharing one never inherit each other's
  (`TestADialogDoesNotInheritAnotherDialogsClip`).
- **A dialog-level scrollbar uses `DrawContentScrollbar`**, not
  `core.DrawScrollbar` at `Rect().Right()-1`: the border column is outside the
  clip. A child widget's own scrollbar needs nothing.
- **Content rows stop above `ButtonRowY()`** — derive the count from it, not
  from `InnerRect().H`. Rows drawn from `inner.Y+1` fit
  `ButtonRowY() - inner.Y - 1` (one fewer again above a `DrawSeparator`
  line); `inner.H - 2` ran one row onto the buttons and hid the last entry.
- **The button row is reachable with Tab**, never only through a function key
  or the mouse.
- **A dialog with a text field is a `core.ClipboardHost`** returning an
  *explicit* nil on a miss (a typed nil is not a nil interface); the host
  routes Copy/Cut/Paste to `Stack.ClipboardTarget`, never past the frontmost
  dialog. It is also a `core.ClipboardFocuser`: a right-click on one of its
  text fields focuses that field (caret and selection untouched) and the host
  opens `controls.ClipboardMenuItems` over it, so every field gets the same
  Cut/Copy/Paste/Select All menu without a per-field handler. A field reports
  what it can take through `core.ClipboardTarget`'s `Can*` methods (part of
  the interface, so a new target cannot be taken as editable by omission); a
  read-only one gets Copy and Select All only.
- **A dialog sized from the terminal re-decides its layout in `Show` and
  `Relayout`**, not only its constructor: `ModalDialog.Relayout` recentres at
  the last requested size, so override it to recompute and `SetSize`.
- **A tabbed dialog rebuilds its focus ring per tab** rather than skipping
  hidden controls in draw — hidden controls left in the ring take invisible
  keystrokes.

## Widgets and grids

- **Skip non-positive error columns when drawing grid chrome.** Error layout
  uses `rect.W - 2`, which can be zero or negative in a nearly hidden pane.
  Projecting that width into a header junction writes left of the grid.
  Preserve the plain line instead; test widths 0, 1 and 2 at a nonzero origin
  (`TestDataGridHeaderJunctionsClipErrorColumns`).
- **Connected tree prefixes share `core.AppendTreePrefix`.** It takes only
  visible-row continuation/marker state and geometry, not models or input.
  `TreeView.SetConnectedBranches` uses plain three-column branches beneath
  parent content, without a root prefix. `PrefixColumns` supplies drawing and
  hit-test geometry; click policy and existing gestures stay unchanged.
  Republish structural row edits through SetNodes; live state flags may change
  in place. Cached guides are reused, with stale-depth writes bounded at draw.
  Use `TreeModel.RebuildWithConnectedBranches` when changing mode and projected
  rows together; it publishes both before clamping horizontal scroll.
  Hosts with other row widths can use
  the same formatter without adopting TreeView's input policy.
- **Tree padding stays outside logical content.** `SetContentLeftPadding`
  defaults to zero; roots inherit it unless `SetRootContentLeftPadding`
  overrides it. Per-depth text rects drive drawing, horizontal scrolling,
  scrollbar gestures and menu anchors; row styling, selection and node drag
  hit-tests still include the gap. Padding cannot toggle or activate a node,
  even when scrolling brings its virtual column under a prefix or label.
  Scroll limits use the largest row overflow, accounting for roots' own width.
  `treeview_padding_test.go` covers both branch styles and every palette.
- **Read colours at draw time**, from `theme.Active()` or a `theme.Style*()`
  call — never once at construction: `theme.SetPalette` switches live, and a
  captured style keeps the old theme. Build a style with a `theme.Style*()`
  helper, or `theme.On(bg, fg)` for a pair no helper names; a new `Style*`
  function goes in `styleFuncs` (`theme/contrast_test.go`), so
  `TestEveryStyleMeetsTheContrastFloor` checks it in every palette.
- **Pick the foreground that belongs to the ground** — on `DialogBg` the
  `Dialog*` foregrounds, on `MenuBar` the `Menu*` ones; text on an accent
  ground is `SelectedText`, and a ground with its own text role uses it. Dark
  and Light set each pair equal, so a mismatch only shows in the mc palettes.
- **Fill a `core.Buffer` with a styled ground before rendering a chart onto
  it** — `NewBuffer` starts every cell colourless and `Blit` copies cells as
  they are, so an unpainted gutter shows the screen's default ground as a
  strip, and `core.DimArea` skips it.
- **Draw a cell with `core.PutRune` or `Screen.Put`, never `SetContent`**
  (two allocations per cell per frame); fill a rect with `core.FillRect`
  (`Screen.FillArea`: one lock, ~7x faster than a `Put` per cell). A test
  draws into a `tuikittest.Screen`, not a hand-written fake —
  `tuikittest.NewMockScreen` when it must see the cells as tcell does.
- **`HandleKey`/`HandleMouse` return `true` only for events acted on** —
  never "focused, so consumed". `propsheet.Form` falls back to its own
  Tab/Up/Down only on `false`, so an always-`true` widget is a keyboard trap.
  A key is acted on when it changed something the user can see (selection,
  cursor, scroll, text, an expanded node, a popup) or fired a callback: Up on
  the first row, PgDn on an empty grid and Enter on a read-only one are
  `false`. `DataGrid`, `Editor`, `TreeView` and `ListBox` compare their
  visible state around the key — detect, never predict — so `propsheet`'s
  `GridRow` and `EditorRow` forward the answer as it is. A control does not
  test its own focus: the host routes keys to the one it focused.
  (`widgets.InputField` does not follow this yet: it tests its focus and
  claims every key it binds.)
- **Ctrl+letter is matched in its `KeyCtrlA..KeyCtrlZ` form, after
  `core.NormalizeKey`.** tcell reports Ctrl+Shift+<letter>, and every
  Ctrl+<letter> under `tcell.OptAdvancedKeys(true)`, as `KeyRune`+`ModCtrl`.
  A widget that binds Ctrl+letter calls `core.NormalizeKey` at the top of its
  `HandleKey` (`InputField`, `Editor`, `PropertySheet` do), and a host that
  matches Ctrl+letter keys itself calls it once on each key before
  dispatching. It is idempotent, so both calling it costs nothing.
  Ctrl+Enter is matched with `core.IsCtrlEnter`, never `KeyEnter`+`ModCtrl`
  alone: a legacy terminal sends it as a bare LF (`KeyCtrlJ`).
- **Mouse return values follow one rule** (`core.MouseHandler`'s doc):
  plain motion is never claimed (hover may be tracked, but `true` only for a
  release ending the control's own gesture, or with an overlay open); a wheel
  tick over a control is claimed even at its limit; any press outside an open
  menu dismisses it, a right-click then falling through so the host can open
  the next menu there. A host moves keyboard focus on a *press* only, never
  on a claimed hover or wheel: `PropertySheet` once moved focus to its page
  list whenever the pointer crossed it. One tick scrolls `core.WheelRows`
  vertically and `core.WheelCells` sideways in every control (`DataGrid`
  sideways: one data column).
- **`SetBounds` does nothing when the rect hasn't changed** — hosts lay out in
  `Draw`, every frame; a `ListBox` re-running `ensureVisible` there snapped
  the wheel back to the selection. A changed rect pulls the scroll back inside
  the content and never moves the selection or cursor (`ListBox` and
  `TreeView` also scroll the selection into view); a wrapped `Editor` keeps
  its top line, as its visual-row count changes with the width.
  `TestContractSetBounds*` holds every control to it. A `DataGrid` host that changes cells in
  place calls `RefreshColumnWidths`; a setter that changes widths defers its
  recompute to `Draw`.
- **Never `DataGrid.SetData` on a grid being navigated** — it drops cursor,
  scroll and dragged widths; inside the grid's own `OnSelectRow` it undoes the
  move. Use `SetDataPreservingView`, which collapses a multi-row selection
  onto the cursor; `SetSourceKeepingSelection` keeps it, for a rebuild that
  leaves every row where it was.
- **A host acting on whole rows reads `DataGrid.SelectedRows()`**, never
  `SelectionBounds()`: bounds are a rectangle, so Ctrl+click rows 1 and 3
  covers row 2 too.
- **Setting a value programmatically drops the selection** — an anchor past a
  shorter new value paints blanks as selected. A new `SetXxx` clears the
  selection and re-anchors on the caret, as `SetValue` does.
- **Pre-filled fields read from their start**: `SetValue` leaves the caret at
  the end (right for a typed path); call `InputField.ShowFromStart()` after
  setting a picked value.
- **A disabled control keeps its place in the focus ring** — drawn greyed,
  refusing input, never removed (removal renumbers focus indexes).
  `propsheet.Form` is the exception: it skips a disabled row when moving
  focus, as it finds the next focusable row by walking its rows each time and
  holds no index a skip could break.
- **Don't rely on a mouse modifier, Shift especially**: VTE terminals take
  Shift+mouse for their own selection and forward nothing. A Shift+mouse
  gesture also accepts another modifier (`DataGrid` takes Shift or Alt) and a keyboard
  route.

## Editor

- **Call `SetIndentWidth` at construction, before any `SetText`** — `SetText`
  expands tabs at the current width, so a later change reads as an edit to a
  host comparing text. A runtime change doesn't re-expand existing text.
- **Auto-indent lives in the `KeyEnter` branch of `editor_input.go`, never in
  `insertNewline`** — `Paste` calls `insertNewline` per line, so indenting
  there staircases a paste. The branch reads `blockEditing()` *before*
  `deleteSelection`, and the spaces go under the Enter's own undo step. The
  host's `SetIndentRule` decides the extra level from the text left of the
  cursor.
- **`SetText` normalizes** (tabs, CRLF, invalid UTF-8 → U+FFFD): a host
  tracking "unsaved changes" seeds its baseline from `Text()` after
  `SetText`, never from the string it passed in.


## Reference moved from the README

The file-level package map and the long palette / DataGrid notes live here so the README stays short.

### File map

```
tuikit/
├── theme/      Colour palette + derived tcell.Style helpers — palette.go (built-ins: Default, Light, MC and MCRetro), styles.go (tree selection/current, menu, grid and editor-line styles included)
├── core/       Rect geometry, drawing primitives, string/int helpers
│             — geometry.go (Rect, SplitColumns: equal columns with a
│               gutter), screen.go, drawing.go, strutil.go (width, ClippedTextWidth,
│               truncate, wrap, pad; FormatThousands; FormatBytes: a
│               binary-unit size, unit chosen after rounding; FormatClock:
│               a truncating HH:MM:SS;
│               ParseFormattedNumber: their inverse, byte units scaled to
│               bytes; ParseClock: FormatClock's inverse, interval forms
│               too ("2 days 03:04:05.5"); MatchesAny:
│               a filter box's case-insensitive substring test), mathutil.go,
│               viewport.go (Viewport: 2-D scroll offset, clamp, wheel,
│               navigation keys (ScrollKey: End keeps the column), both
│               scrollbars and their drag latches),
│               linepane.go (LinePane: a read-only line pane's scroll
│               offset, clamp, inset draw, "more" hint and
│               LineWheel),
│               wrap_hanging.go (WrapHanging: wrap keeping spacing, hung
│               under a line's second column),
│               treeprefix.go (AppendTreePrefix: connected branches and
│               optional expansion markers; PrefixColumns: the shared
│               draw/hit-test geometry, including configurable level width),
│               runecol.go (rune index ↔ display column), wordutil.go (word
│               boundaries for Editor and InputField), clip_screen.go
│               (ClipScreen: a tcell.Screen that drops writes outside a clip
│               rect), clipboard.go (ClipboardTarget/ClipboardHost/
│               ClipboardFocuser — the Copy/Cut/Paste
│               contract every widget package shares),
│               control.go (Focusable/Enabler/Bounded/KeyHandler/
│               MouseHandler/Overlay — the control contract hosts assert on;
│               OpenOverlay: which of a host's children has its overlay open;
│               RouteOverlay: an open overlay's first refusal of a mouse
│               event), overlay_guard.go (OverlayGuard: drop a held press
│               once the host's overlay layers changed under it),
│               gesture.go (Gesture: which zone of a host claimed the held
│               Button1 press, routed to until release),
│               drag.go (Drag: a drag-and-drop payload armed on a press,
│               started past a threshold, dropped on release; its ghost),
│               click.go (ClickTracker: pairs fresh presses into a
│               double-click; DoubleClickInterval, the one speed),
│               buffer.go (Buffer: an off-screen cell grid satisfying
│               tcell.Screen's drawing half — charts render into it and blit,
│               tests draw into it and read it back),
│               tabstrip.go (TabStripSegments/TabLabelWidth: the one tab-bar
│               column layout, shared by draw and hit-test code),
│               keys.go (NormalizeKey: the Ctrl+letter fold;
│               IsCtrlEnter: both Ctrl+Enter encodings), mouse.go
│               (MouseEventName: "Shift+Button1", tcell's missing
│               EventMouse.Name; ReleaseNowhere: a release that resets
│               latches without lighting hover)
├── widgets/    InputField, DropDown, CheckBox, Button, RadioBox, Spinner — one file each;
│               progress_bar.go (DrawProgressBar: a determinate █/░ bar
│               with a trailing percentage, negative = indeterminate)
├── layout/     Panel interface, PanelManager (tabs), Splitter — panel.go,
│               panel_manager.go, splitter.go, title_bar.go (DrawTitleBar:
│               a panel's one-row title, active/inactive, optional
│               right-aligned cell)
│               PanelManager.SetFramed opts into one continuous border sharing
│               the tab row; default false preserves the unframed layout.
│               Framed children lose two columns and one additional row.
│               Focus/Focused control the frame, not panel activation;
│               hosts synchronize their own workspace focus separately.
│               splitter_join.go: Splitter.SetJoinedFrames, where two
│               framed panes share the bar as one border and Draw (called
│               after both) joins their lines on it — ┬ ┴ ├ ┤ ┼.
├── dialogs/    ModalDialog (focus trap), Stack (the open dialogs, z-ordered), Properties/Alert/Message
│             (styled lines over the host's own buttons)/Confirm/TypedConfirm
│             (retype-to-confirm)/Prompt (one-line input)/Progress (Run: a
│             worker's lifecycle behind it, on the host's loop.Runner)/List (pick a
│             row, then a button)/Log (read-only newest-first log in a
│             selectable Editor; Record from any goroutine)/Text (scrollable
│             reference text, hanging-indent wrap)/FindReplace (Find and
│             Replace over an editor.Editor's search; MatchStatus, the
│             readout a host's F3 shares)/KeyDiagnostics (a Log of the
│             key and mouse events tcell decodes)/FileDialog
│             — FileDialog (every file-path prompt) is file_dialog.go (state),
│               _draw, _input, _complete (path completion), and file_system.go:
│               the FileSystem it browses (LocalFileSystem by default; Windows/
│               Posix path rules for a remote one — see ShowOpenOn/ShowSaveOn,
│               and BlockingFileSystem for the "Listing ..." repaint);
│               field_gesture.go (FieldGesture: a dialog's drag latch for a
│               gesture begun in one of its controls), focus_ring.go
│               (SetFocusIn, NextFocus, RingStep, FieldRingKey,
│               ButtonRowKey, ButtonsKey, StepButtonWrap, RingMouse,
│               ClipboardFieldAt,
│               ForwardReleaseToFocusedField …: the operations over a host
│               dialog's flat []core.Focusable ring; RingMouse is its whole
│               HandleMouse, in the one order § Mouse gestures allows),
│               field_ring.go (FieldRing: such a dialog's focus/button
│               state and its Key/Mouse/clipboard wiring in one value),
│               section_heading.go (DrawSectionHeading: a bold title over a
│               rule — propsheet's Section rows and page titles use it too),
│               task_progress.go (DrawTaskProgress: a loop.Task's bar,
│               elapsed/remaining times and message, the message wrapped over
│               every row left; TaskMessage, its default wording)
├── controls/   MenuBar+ContextMenu, Toolbar, ToolRow, TabBar, TreeView, DataGrid, ListBox
│             — menu_bar.go, context_menu.go, menu_item.go (shared types;
│               MenuItem.Checked: a toggle drawn with MenuTick at draw time),
│               clipboard_menu.go (ClipboardMenuItems: the standard
│               Cut/Copy/Paste/Select All right-click menu),
│               choice_items.go (ChoiceItems: a pick-one selector's menu,
│               the value in force marked with ChoiceMark),
│               check_items.go (CheckItems: a pick-many checklist's
│               KeepOpen rows, ticked with CheckMark; ContextMenu.SetRefresh
│               redraws them in place),
│               menu_box.go (one box per menu level, root and submenus:
│               draw, scroll, hit-test, keys for both hosts),
│               toolbar.go (ToolbarButton.On: a toggle painted selected
│               while on, at a fixed width), tool_row.go (a panel's text toolbar: layout,
│               hit-test, "More ▾", KeepVisible priority, MaxVisible positions and MinWidth; hidden-cell
│               menus anchor under More; drawn by the host), tab_bar.go (TabBar:
│               a one-row strip of plain tabs plus an optional right-aligned
│               cell, draw and hit-test over TabStripSegments), treeview.go (with an
│               optional top-border action, SetTitleButton, and SetCloseButton;
│               TreeNode.IconText grapheme icons, TreeNode.Emphasis current row;
│               its mouse handling, by zone, in treeview_mouse.go; SetConnectedBranches opts into connected
│               branches),
│               treemodel.go (TreeModel: a lazily loaded tree projected
│               into a TreeView; host nodes embed TreeItem), listbox.go;
│               DataGrid: datagrid.go (state/source/widths), _draw, _input,
│               _overlay (right-click menu, "Show Value"),
│               _tooltip (opt-in passive clipped-cell previews), _parent (optional
│               parent row in the separator slot), _sort (a host's
│               column sort: PermutedSource, SetSourceReordered, SortMenuItems),
│               _textcell (a pre-rendered text cell read for sorting and
│               SetAutoAlign: TextCellKey, CompareTextCells, ClassifyTextCell);
│               value_viewer.go (ValueViewer: the modal read-only popup
│               "Show Value" opens; a host can hold its own)
│   └── editor/ Editor — document.go (the one text-mutation chokepoint; its
│               version counter keys the syntax/wrap/width caches),
│               line_buffer.go (builds a document off the UI goroutine for an
│               O(1) SetLineBuffer), log_feed.go (LogFeed: a newest-first
│               capped log for a read-only Editor, synced by PrependLines so
│               the reader keeps their selection), editor.go (state/options),
│               editor_undo.go (span deltas, capped by steps and bytes),
│               editor_search.go (the
│               one regexp engine for Find/Replace/Replace All), editor_block.go
│               (column selection + rectangular clipboard), editor_selection.go,
│               _draw, _wrap, _input, _actions, editor_completion.go (popup;
│               word rule and trigger are the host's: SetWordStart,
│               SetCompletionTrigger); xml_highlighter.go (planview XML tab),
│               json_highlighter.go (JSON cell panel; stateless per line). A
│               host language's highlighter keeps its line states on the
│               Document through LineStateAt; Enter's extra indent is
│               SetIndentRule's
├── charts/     Terminal charts from generic series data
│             — rendered into a core.Buffer, then blitted/scrolled; scale.go (nice-number
│               scales, ticks, formatting), glyph.go (eighth-block ramps),
│               axis.go, legend.go, common.go (Series, stacked-run composition),
│               history.go, stacked_history.go, barchart.go, stacked_bar.go,
│               vbar.go, kpi.go, panel_title.go (a chart panel's heading row),
│               section_bar.go (a dashboard section's title strip with
│               right-aligned KPIs), plot_hit.go (PlotHit: map a click on a
│               drawn plot back to a bucket and the value drawn there),
│               readout.go (the box a click on a chart pins: size, placement,
│               draw; DrawAxisCallout names its moment on the time axis; Pin.DrawFitted
│               shortens captions to fit), axis.go also takes an AgeUnit,
│               pin.go (Pin: the pinned readout's life — pin a bucket, not a
│               column; follow it as samples push it left; close on prune)
├── clipboard/  The system clipboard behind a host's Copy/Paste — native.go
│               (Write/Read through pbcopy, wl-copy, xclip or xsel),
│               native_windows.go (the Win32 CF_UNICODETEXT path; tuikit's one
│               GOOS-suffixed file), terminal.go (TerminalLikely: did an OSC 52
│               write probably land), paste.go (PasteBuffer: a bracketed
│               paste's keys as one text; StripBOMs), dispatcher.go
│               (Dispatcher: Copy/Paste/HandleEvent over the above —
│               newest copy wins, a paste aimed once, bracketed paste as one
│               edit, the OSC 52 reply). Write/Read are synchronous; the
│               Dispatcher runs them through the host's Go and Post
├── loop/       Async plumbing (UI-goroutine and background sides) — poster.go (Poster: Post a
│               callback from any goroutine and wake the event loop through
│               EventQ(); Drain at the top of every iteration; Close orders the
│               screen's Fini against a wake in flight), latest.go (Latest:
│               a latest-only load's token + cancel — Begin supersedes and
│               cancels the run in flight, Done drops a stale result),
│               runner.go (Runner: the background side — Go/GoRepair/Recover
│               start or guard a goroutine so a panic is reported, not fatal;
│               GoOnce a single-flight run whose latch a panic releases;
│               FanOut is a bounded pool recovering per item; Tick a
│               spinner's redraw clock, stopped by closing done),
│               tasks.go (Tasks/Task: non-modal background tasks — Start
│               a task and its context, Progress/Done post from the worker,
│               Finish settles it with the cancelled-vs-failed rule
│               ProgressDialog.Run also keeps; ErrTaskPanicked; Keep caps
│               the history, never evicting a running task).
│               ARCHITECTURE.md § Threading
├── tuikittest/ Test kit, imported by _test files only — screen.go (Screen: a
│               core.Buffer with Find/RowOf/Snapshot/SetSize),
│               mockscreen.go (NewMockScreen: tcell's own screen on a mock
│               terminal), events.go (Key/Rune/Mouse/Press/Release builders)
├── propsheet/  PropertySheet — multi-page editable properties dialog framework
│             — doc.go, common.go, rows.go (Section/Note/Hint/Static),
│               textrow.go, choicerows.go (Check/Select/Radio),
│               preservingselect.go (SelectPreserving/PreservingItems: a
│               Select that shows a value its list lacks, with a stand-in
│               for none that never reads back as a value), buttonsrow.go,
│               gridrow.go, editorrow.go, togglegrid.go, griddetail.go
│               (BindGridDetail: detail rows following a grid's selection),
│               listeditor.go (ListEditor: BindGridDetail + Add/Remove),
│               pendingedits.go (PendingEdits: the rows as loaded and as
│               edited behind a ListEditor — add/remove/restore/swap,
│               dirty, revert, name checks under the host's equality), celltoggle.go
│               (BindCellToggle/NewCellToggleGrid: activate a cell to change
│               its row), filterindex.go (FilterIndex: a filter box's
│               view over a grid's list — rows map through it; its
│               FilterRow's onFilter is where the host clears the detail
│               on an empty result), staticblock.go (StaticBlock: detail rows filled
│               from a selection, cleared as one), form.go; sheet.go
│               (state/pages), sheet_draw.go, sheet_input.go, sheet_clipboard.go
└── examples/   Runnable programs, not library packages (nothing imports them)
    └── spindemo/  every widgets.Spinner animated side by side, for picking
                   one by eye — go run ./examples/spindemo
```

### DataGrid sources

**Row data behind an interface.** `controls.DataGrid` takes a `RowSource`
(`Len()`, `Row(i)`); `SetData` wraps `SetSource` with a `SliceRowSource`.
Column widths sample only the first `colWidthSampleRows`, so large or streamed
sources scale. A source may also implement `RowKindSource` to mark rows as
group headers (`RowGroup` — cell 0 a label from the left edge, unscrolled and
not sampled for widths, spilling across empty cells up to the first non-empty
one, which draws in its column like an ordinary cell; expanding one is the
host's rebuild) or marked rows (`RowMarked`, bookmarks), and `NullSource`
(`IsNull(row, col)`) to mark SQL NULL cells, which draw dimmed and skip
`OnShowValue`. The grid never reads NULL from the text: a cell reading "NULL"
may be the string. goSSMS's query result set is a `RowSource` and a
`NullSource`, streamed in as rows arrive. A host's column sort (the grid draws
the arrow and reports the header click, never sorts) shows its order through
`PermutedSource` and swaps it in with `SetSourceReordered`, which keeps the
cursor on its row, not its index.

`CellPrefixSource` adds display-only prefixes to ordinary data cells. Prefixes
participate in column sizing, but `Row`, copy, Show Value and numeric
classification use raw text; headers and group rows are unchanged. Call
`RefreshColumnWidths` when prefixes change, just as for backfilled cell content.
`PermutedSource` forwards prefixes with their rows. Measurement and rendering
join only a bounded preview of decorated cells, retaining grapheme boundaries
at the prefix/text junction without copying undisplayed large-cell tails.
The joining helper is `core.PrefixTextLine`; indivisible Unicode clusters may
require a longer preview.

`CellTooltipSource` supplies semantic hover text after the host opts into
`SetCellTooltips(true)`, including for cells that fit. Empty hints fall back
to clipped-cell previews; `PermutedSource` forwards hints with their rows.
Hints are recomputed while drawing so asynchronous enrichment can update them
without another mouse move. `ShowText(title, text)` opens the existing
read-only ValueViewer for host-provided text, with the same input/clipboard
routing as Show Value and without changing cell data.

`CellForegroundSource` optionally overrides ordinary unselected cell foregrounds.
`tcell.ColorDefault` preserves the row's color. Emphasis is applied afterward;
selection, NULL, marked rows, group rows and headers retain their existing styles.
`PermutedSource` forwards this capability through the same row mapping.

`DataGrid.SetTrailingSeparator(false)` hides the bar after the last data
column without changing column widths or header resize handles. The default
keeps it visible; all remaining bars use the live palette's separator glyph.
`SetLeadingSeparator(true)` adds a bar before the first visible column when
there is no row-number gutter, using the existing left padding.
Hosts can apply `Palette.ShowGridLeadingSeparator` and
`Palette.ShowGridTrailingSeparator` at draw time for live theme-dependent edges.
These affect only the outer edges, not separators between columns.

### Palette roles

`Palette.StatusBar` and `StatusBarText` own the base status-row colors.
`StatusBarButtonBg` and `StatusBarButtonText` optionally override action-field
colors; unset roles inherit their corresponding base status colors.
`ToolRow.DrawStatus` reads these live, retaining the button background when dimmed
or selected. `ToolRow.Numbered` adds clickable position numbers on the base
background directly against their labels; `RunPosition` lets hosts bind keys to
that visible order (including More), retaining the click gates.
Numbered overflow items keep their original cell numbers; Alt+1..9 and Alt+0
(the tenth) activate those items only while their menu box is open.
`Uniform` divides the row into one equal slot per cell, as Midnight Commander's
function-key bar, whenever each cell's `Label` or one of its `Shorts` fits (each
slot draws its own longest that fits); an empty-Label
cell is a blank slot there and is neither placed nor overflowed otherwise, though
it keeps its number (a packed function-key bar still ends in `10Quit`). A row
too narrow for that takes the ordinary packed layout with More (`Uniformed`). `MenuItem.AltKey` opts a menu item
into an exact Alt-rune binding; `Shortcut` alone remains display-only.
`KeepFirst` leaves the first cell before More; paired with `KeepVisible` on that
cell, a host can retain a leading Help action while other cells overflow.
`OverflowAbove` opens More above a bottom row.
Both options are opt-in; existing toolbars retain their appearance and behavior.
MC Retro uses a black status base with cyan fields and black action text.
Dark uses a dark neutral base with light-gray fields; Light uses a light neutral
base with dark fields. MC uses its dark ground with cyan fields. All built-in
palettes separate action numbers from labels by at least 3:1 background contrast.

`Palette.MenuBarOpenText`, `PopupMenuText` and `PopupMenuShortcutText` override
plain open-bar labels and popup labels/shortcuts. Unset (`tcell.ColorDefault`)
roles inherit the live `MenuText`/`MenuTextDim`, including terminal defaults;
selected/disabled rows and closed-bar labels retain their existing styles.
MC Retro sets these overrides to white; the other built-ins leave them unset.
Customize by copying a built-in or using keyed palette literals.

`Palette.GridVerticalSeparatorRune` sets DataGrid and PropertiesDialog column
separators. Glyphs must be valid, printable, one-cell runes; unset or invalid
values retain ASCII `|`. MC Retro uses `│`. The value is read live between draws.

`Palette.GridHeaderJunctionRune` joins visible column bars to the horizontal
line below DataGrid headings. All built-ins use `┼`; set `+` for an ASCII junction.
Zero or invalid (non-printable or non-single-cell) runes keep the plain line,
allowing custom palettes to opt out. Junctions follow scrolling, clipping, the row-number
gutter and the widget's edge-separator settings. Parent navigation rows are
not horizontal lines and remain unchanged.

`Palette.GridFolderPrefix` is a host-consumed string for identified folder cells,
usually through `CellPrefixSource`: `/` in MC Retro, empty in the other built-ins.
Custom palettes may use any prefix without a theme-name check.

`Palette.GridText` sets ordinary grid text independently of panel/tree text.
MC Retro uses pure white (`#FFFFFF`); unset inherits the live `Text`, preserving
the other built-ins and legacy custom palettes. Selection, NULL, marked-row and
heading foregrounds keep their existing roles.

`Palette.GridItemText` is an optional host-applied item tone, exposed by the live
`StyleGridItem`. Unset inherits `GridText`, then `Text`; it never changes plain grids.
MC Retro uses light gray (`#CCCCCC`) for items. A host can opt individual cells in
through `CellForegroundSource`, retaining white fixed folders and orange emphasis.

`Palette.GridEmphasisText` colors important cells identified by a
`CellEmphasisSource`, independently of cursor selection. MC Retro uses readable
orange (`#FFB440`); other built-ins use their ordinary text color. Unset inherits
`GridText`, then `Text`. The foreground changes only on ordinary unselected data
cells; NULL, marked-row, header, group and selection styles retain priority. Raw rows,
copying and sorting stay unchanged; `PermutedSource` forwards emphasis flags.

`Palette.GridShowParentRow` replaces DataGrid's header separator with a parent
row only when the host wires `OnParentClick`. MC Retro alone enables it by
default; any palette can opt in. The first column always shows `/..`; two or more
columns add `UP--DIR`, then blank cells, independent of headings. Only a
double-click in the first cell activates navigation; a navigable single click
only focuses its chrome.
`CanNavigateParent` gates that action (nil permits it), not the display, so a
root may keep the row with an inert click. The row follows horizontal columns
but stays above scrolling data; it is never copied, sorted or counted as data.
Its default width includes the labels, with existing caps and dragged overrides
preserved. Held parent presses survive source resets until release. Pending
double-clicks are cleared when the data source changes.
When this row is visible, plain Up from the first data row gives it keyboard
focus; Enter invokes the parent action and Down returns to the first data row.
The remembered data cursor is separate: `SelectedRow`, `SelectedCell` and
`SelectionBounds` report -1 while parent-focused, and selected-row/copy APIs
report no data selection. Plain source replacement and explicit data-selection
setters clear parent focus; preserving/reorder updates keep it while visible.
Separator-mode grids retain their existing key behavior.
An empty source automatically selects visible parent chrome; Enter needs no Up.
This fallback is not preserved as deliberate focus when rows arrive: a fresh
populated view starts on its first data row.
Hosts preserving view state across reloads use `CursorCell` for the remembered
data position even while the parent has focus. It does not imply a data
selection or an existing row; clipboard and object actions still use the
selected-row APIs.
`SetCursorCell` restores that position without dropping visible parent focus;
`SetSelectedCell` still explicitly selects data and leaves the parent.
`ParentRowAt` shares the visible chrome hit area with the host. Hosts consuming
an intervening key or fresh press outside the grid call `ResetParentClickPair`;
it cancels pairing without releasing physical gesture ownership.

`Palette.EditorCurrentLineBg` and `GridInactiveSelectionBg` separately control
the editor's current-line background and selected grid cells/rows after focus
leaves the grid. Unset roles inherit the live `GridRowAlt`. MC Retro retains
its darker shade for both highlights while ordinary grid rows share `PanelBg`.
Text selection and focused grid selection keep their existing styles.

## Design-principle detail moved from the README

The README keeps one line per principle; the longer text is here.

**Geometry via `core.Rect`.** Widgets store a `core.Rect` and expose
`SetBounds(x, y, w, h)`; containers (`PanelManager`, `Splitter`) compute child
rects and hand them down. Two shapes differ, both one row high: the
`widgets` leaf inputs (`Button`, `CheckBox`, `DropDown`, `InputField`,
`RadioBox`) take `SetBounds(x, y)`, their width fixed by their label or by
`SetWidth`; `MenuBar` and `Toolbar` take `SetBounds(x, y, w)`.
**An animation is a function of elapsed time, not a timer.** `widgets.Spinner`
(catalogue: `SpinnerBraille`, `SpinnerCodex`, …; `widgets.Spinners`,
`SpinnerByName`) has no start time or goroutine: `Frame(elapsed)`/
`FrameSince(start)`, redrawn from the host's clock. All frames of a Spinner
share one display width, or a narrower frame leaves the previous one's tail
(`TestSpinnerFramesAreUniformWidth`). `go run ./examples/spindemo`
shows them all.
**Optional capability interfaces.** `layout.Panel` requires only `SetBounds`,
`Draw`, `HandleKey`, `HandleMouse`, `Title`. `layout.Activatable`
(`SetActive(bool)`) is called by `PanelManager` on every switch if
implemented; `layout.Disposable` (`Close()`) is called by the host before
`RemovePanel` for panels owning a read or connection. `layout.LayeredPanel`
(`DrawContent`/`DrawOverlay`) lets frame composition finish before floating
overlays; its ordinary `Draw` still renders both phases for standalone callers.
**Row data behind an interface.** `controls.DataGrid` takes a `RowSource` (`Len()`, `Row(i)`); `SetData` wraps it with a `SliceRowSource`. Optional source interfaces mark group/marked rows, SQL NULL cells, display prefixes and host-side sorting; the grid never sorts or reads NULL from text. See `ARCHITECTURE.md` § DataGrid sources.

`DataGrid.SetCellTooltips(true)` opts into hover previews for clipped data cells,
limited to 400 characters and six wrapped lines. Hints draw through `DrawOverlay`
without taking focus or input; full values remain available through Show Value.

An optional `CellTooltipSource` supplies explanatory hints even when a value
fits; an empty hint retains the clipped-text fallback. `DataGrid.ShowText`
opens the same read-only, copyable viewer for host-supplied text without
changing the selected cell or its data.
`CanShowCellTooltip` can suppress hints for individual cells without disabling
the grid's other hints.
**Display width, not bytes or runes.** `core.DisplayWidth(s)` (via
`clipperhouse/displaywidth`) is the one answer to "how many columns", handling
wide CJK and grapheme clusters; `core.DrawText`, `DrawTextClipped`,
`DrawTextRight`, `Truncate`, `TruncateLeft` (keeps the tail, for paths),
`PadRight` build on it. Anything positioned after a label uses
`core.DisplayWidth(label)`, never `len(label)`, or drawing and
hit-testing desync. Rune-indexed text (`Editor`, `InputField` cursors,
selections, wrap segments) converts via `core/runecol.go` only — `RunesWidth`,
`ColumnOfRune`, `RuneIndexAtColumn`/`ClusterAtColumn`, and `GraphemeAt`,
`NextGrapheme`, `PrevGrapheme` for drawing and cursor steps. They measure by
grapheme cluster, as tcell does: summing rune widths made `❤️` one column, a
flag four and a ZWJ family six, so the glyph overwrote the next cell. Draw a
cluster in one `Put`, move the cursor over it whole, and never
size text with `RuneWidth` alone — it is right only for a lone rune.
**Async state as data, not goroutines — `propsheet.PropertySheet`.** A
multi-page dialog (page list, a `Form` of `Row`s, OK/Cancel/Apply/Script
Changes) whose pages load lazily. It never spawns a goroutine: it calls
`OnLoadPage(page, seq)`; the host fetches and replies with
`SetPageForm(page, seq, form)`/`SetPageError(page, seq, err)`. `seq` is
sheet-wide, monotonic, never reset by `SetPages`; a stale `seq` is ignored
(`SetPageForm` returns false). **Both must be called on the UI goroutine** —
no locking. Rows share a small `Row` interface plus optional capabilities
(`Editable`, `Copyable`, `KeyHandler`, … — `propsheet/common.go`), so a new
row kind never touches `Form`. **A row that draws a control also implements
`ReadOnlyDrawer`**: under `Form.SetReadOnly`, a row still drawing `[value]` or
`[ ]` looks like a field refusing input. **A read-only form still lets its
`Browsable` rows (grids) take focus and clicks** — they go browse-only
(`DataGrid.SetBrowseOnly`: select, scroll, copy, never `OnActivateCell`), so
detail rows that follow a selection stay readable; the form is never `Dirty()`.
**Package-level settings belong to the UI goroutine.** None has a lock; set
each before the first Draw (or, for a runtime change, between frames):

- `theme.SetPalette` — the palette every `Style*` and `Active()` reads.
- `editor.SetDefaultIndentWidth` — the width new Editors start with.
- `propsheet.ApplyingSpinner` — the button-row busy indicator.
- `controls.Strings`, `dialogs.Strings`, `propsheet.Strings` — the library's
  own UI text (button labels, default dialog titles, FileDialog's labels and
  columns, DataGrid's status and menu, ToolRow's "More", the sheet's hints,
  page states and `Int` validator). Controls dispatch on IDs or positions, never on this text,
  so a host may translate it. App-specific text is a field instead:
  `layout.PanelManager.EmptyText`, `dialogs.ProgressDialog.CancellingText`
  (seeded from `dialogs.Strings`), `PropertySheet.SetHints`.
`TreeView.SetContentLeftPadding` opts into a fixed inner gap, independent of
horizontal scrolling and branch style. The library default is zero.
`SetRootContentLeftPadding` optionally overrides the gap for depth-zero rows.
