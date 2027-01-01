# Architecture

`README.md` maps the packages, their dependency direction and the design
principles. This file holds the long-form *why* behind the idioms a host must
follow, and the rules that the code doesn't make obvious. Each rule is a bug
that shipped in an application built on tuikit (goSSMS); the test named with
it is the one that fails when the rule is broken.

## Borrowed grid/detail composition

`containers.GridDetailView` places, clips, draws and routes its persistent
DataGrid, ToolRow, Splitter, InfoPane and optional InputField. Configure grid
callbacks before constructing it: it chains selection notification and source
cancellation, resets the readout on user selection, and guards reentrant presses.
Releases reach every child before overlay dispatch. Source replacement, resize
and deactivation retire captures until physical release; overlays do not acquire
an earlier child's held press. Route the captured gesture before overlay dispatch,
after transition guarding, so a held wheel cannot scroll a newly opened popup.
The clipboard target is the visible focused field
or explicit nil, never an inferred grid policy.
The toolbar's cells are placed first and the field takes what is left;
`ReserveField` keeps the field's width while the row is at least twice as wide,
folding cells behind More instead.

## Multi-child panel composition

`containers.Panes[T]` routes input across a host's borrowed children (its
embedded `FocusGroup` stops) and the splitters between them. A press claims
the gesture for the splitter or child under it (the child takes focus), or for
host chrome through `Claim`; held input returns to that owner until the
physical release, which reaches every child and splitter. The held gesture is
routed before overlay dispatch, after `DropWithHeld`, so a popup opened since
the press gets neither its button nor its wheel. Blur, a `SetBounds` change and
a keyboard splitter move retire the press without transferring it. Hosts with
chrome call `Intercept`, their chrome, then `Dispatch`; the rest call
`HandleMouse`. Geometry stays the host's (`OnLayout`); `WheelToOwner` and
`WheelFocus` opt into the held/free wheel following the grid.
`TestPanesRetireTheHeldGesture` and
`TestPanesHeldWheelNeverReachesAPopupOpenedSinceThePress` pin the rules.

InfoPane owns the LinePane viewport and text cache keyed by comparable record
identity and width. Its pure line provider keeps domain formatting outside.
Invalidate when a record changes in place; styles resolve on every Draw. Empty
content for a present record is distinct from no record.

`controls.HierarchyProjection` owns expansion, visible typed rows, ancestry and
nearest-visible-ancestor resolution over a replayable borrowed forest. Capture a
stable key before mutating a source, rebuild, then resolve; no hidden TreeView,
lazy-load lifecycle or all-record identity index is introduced. DataGrid still
owns rendering and keyed column refresh, and the host chooses selection collapse
versus preservation, append/eviction and follow-tail policy.

## Borrowed report regions

`containers.ReportRegions[T]` hosts a fixed tree of `ReportNode` sections over
actual borrowed children. Existing Splitters, fixed rows, measured first-section
heights and footer reservations determine one top-down layout. Every child gets
one SetBounds per pass, including anchored empty bounds. Section titles and
content are clipped separately; Draw never resizes children or fetches data.
Layered children use DrawContent, so a nested TabGroup's popup is painted only
in the final overlay phase.
ToolRow labels may change between layouts; native drawing refreshes their spans.

Typed `ReportStop` registrations use one `core.FocusGroup` for focus, boundary
entry/exit, eligibility, overlays and clipboard. Node bounds exclude hidden
stops even when a child has no Bounds method. Overlay input precedes domain
`BeforeKey` commands; splitter keys precede ordinary child navigation.
One `core.Gesture` retains the actual node through held input. Release reaches
all children, including hidden ones, with overlay-safe coordinates. Resize,
deactivation and content relayout moving an owner retire its gesture until
physical release; an internal splitter drag preserves its owner.

`FocusOnWheel`, `ForwardHeldWheel` and `Wrap` express the report's local policy,
not the outer application's routing policy. Held-wheel forwarding targets the
captured content child, never a splitter drag. Callback slots supply passive
header/chart/hint content or one fresh action, never an old child router.
ToolRow owns its action gates; ReportNode.Disabled is whole-row presentation.
SQL, loading, row meaning, timers and Close remain with the host. A report
does not dispose borrowed resources or replace its tree while in use.

## Controlled checklists

`containers.ChecklistSelector` binds typed identities to the existing CheckItems
and ContextMenu. Live checked/order state stays host-controlled, including toggle
refusals. Staged requests seed once per Show, refresh without reseeding and commit
an independent copy only through the gated closing action. Missing offered refs
remain in the draft; even an empty offered set must not hide a nonempty request.
SetConfig and a new Show retire captured actions. The host resolves the existing
menu anchor and retains data acquisition, domain validation and persistence;
there is no second renderer, input router or loading lifecycle.

## Property action feedback

`propsheet.StatusAction` binds an ordinary Button and optional StaticRow.
It reads the host's busy predicate, sets busy text before Run and formats
accepted completion feedback. Run returns acceptance; a refusal clears busy
text, while a missing Run leaves the row untouched. The host owns the latch,
execution, showing guards and write side effects; call Complete on the UI
goroutine only after accepting the result. No worker, timer or second latch
lives in the binding.

## Controlled single choices

`containers.ChoiceSelector` binds typed values to existing ToolRow cells and
ContextMenu items. The host supplies offered values, accepted state, labels,
eligibility, reasons and handlers. Absence is distinct from a zero value.
Draw, resize and programmatic refresh do not choose a value.

SetConfig replaces the binding. Invalidate retires captured actions when the
owner leaves a source, including a later return to that same source.
A ChoicePicker that loses its row also closes its popup, only while
ContextMenu.Showing says the shared menu is still the one it opened.
An open popup reads offered values once per open, draw or key, bracketed by
ContextMenu.SetPass; no reading outlives its pass.
Activation rechecks offered values, source identity and eligibility. A new
Show retires earlier popup actions without retiring current inline actions.
ToolCell.Gate keeps More eligibility bound to the captured value. MenuItem.NoteText
resolves current disabled reasons without another menu renderer.

`containers.ChoicePicker` hosts a persistent ToolRow and owns prefix/value
clipping, indicator space and hit geometry. Only one-row, positive-width bounds
are visible. Hiding retires captured actions. The parent supplies allocation,
the shared menu and already-fresh presses. Refresh inline spans before painting
and layout, not during input against previously painted geometry.

## Dialog dropdown bindings

`widgets.BindDropDown` binds typed options and a label function to an existing
`DropDown`. Keep that actual child in the form or focus ring. The binding owns
its items and `OnChange`; do not overwrite either independently. It snapshots
offered values and maps the child's sole selected index back to typed identity.
`Selected` distinguishes an empty list from a zero-valued option; `Select`
silently selects the first matching value and leaves a missing value unchanged.
`SetValues` silently resets to the first option and closes the old popup.
`RefreshLabels` silently rebuilds labels for the same offered values, preserving
the actual child's selected index and closing its old popup. It retains the
child's original held-press latch, so a held click cannot reopen the refresh.

`OnChange` follows native immediate arrow-browsing semantics, not an accepted
toolbar state: Escape closes without rolling back. The child retains rendering,
focus, overlay geometry and gesture ownership. Offered values, unavailable-value
fallbacks, validation and persistence belong to the host.

`widgets.BindRadioBox` uses the same private `valueBinding` translation core:
snapshotted values, labels, first-match selection and live typed callbacks.
Both public bindings keep their own `OnChange` field; selection remains solely
in the actual child. Radio option replacement clears per-option eligibility
without changing group enablement, focus or the held press. Typed eligibility
does not choose a fallback or prevent a silent programmatic selection. Popup
retirement and labels-only refresh remain specific to DropDown.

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
`loop.EventLoop` is the loop around them: each `Dispatch` drains the
`Poster` first, gives the host's `Filter` (a bracketed paste) first refusal,
then routes the event to the host's handlers; `Run` draws after each event
except a pointer motion with more already queued, so an all-motion drag costs
one frame per burst rather than one per cell (`loop/eventloop_test.go`).

`loop.RunLatest` composes Latest and Runner for one result, including errors.
Call it on the UI goroutine with a request snapshot. Work runs in the
background; acceptance, application and optional panic repair run through Post.
The current context is released before acceptance, including rejected results
and panics without a repair. Superseded completions and repairs do nothing.
Cancel permits a queued result; Abandon rejects it. The host retains loading
indicators, source lifetime, domain errors and reporting. No control starts work.

**Async state is data, not goroutines.** No tuikit control spawns a goroutine
or owns a timer:

- `widgets.Spinner` is a function of elapsed time (`Frame(elapsed)`,
  `DrawSince(…, start)`), redrawn from the host's clock.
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
  (`dialogs/progress_run_test.go`). The work context is released before posting
  completion, so `done` cannot overtake cleanup; panic still releases it.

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

`widgets.ButtonGroup` owns stable action IDs, selected action, layout, drawing
and dispatch. It reuses Button presentation and the pure split-row layout and
step helpers in `button_layout.go`. Borrowed Buttons retain their live gates
and handlers, with focus derived from the group. Form rows retain left wrapping,
oversized-button overflow and their different read-only/disabled styles.
The enclosing Form still owns its content clip.

Bind a retained modal group with `ModalDialog.SetButtonGroup`, draw it with
`DrawButtonGroup` and route mouse input through `HandleButtonGroupMouse`.
`ModalButtonOptions` supplies field/footer traversal or wrapping buttons-only
navigation. Hosts supply handlers, gates, mode changes and default/cancel policy.
Split groups share one focus/ID space and report their actual status gap.
Clipped modal button portions cannot receive input. Existing index-based modal
APIs remain available and reuse the same geometry, renderer and stepping.
FormDialog uses the group internally while preserving its index-based callbacks.

Action replacement, resizing and cancellation retire held input. The modal
consumes a hit before callbacks, including callbacks that replace or reopen it;
reentry cannot activate another group with the same press. New independent
showings reset input, and outside releases restore the first fresh action.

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

An embedded component uses `ModalDialog.FreshPress(ev)` to read the existing
idempotent TrackPress verdict, rather than holding a second latch. A standalone
TabGroup needs the complete stream; if a popup consumes its release, the host
calls CancelMouseDrag when ownership changes or the group is shown again.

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

Consequences:

- A host with an early `return` in `HandleMouse` forwards `ButtonNone` to its
  latch-bearing children first, or a drag ending outside leaves a child
  latched and swallowing its next press. A dialog driving a flat focus ring
  forwards it to its focused text field with
  `dialogs.ForwardReleaseToFocusedField`.
  Flat child compositions use `core.ReleaseMouse`, with children ordered by
  overlay priority. It snapshots the open popup before delivery, gives only
  that child the real position, and resets every sibling off-screen. A popup
  closing during delivery cannot expose siblings to hover from the same event.
  Hidden children still need an explicit off-screen release, outside the
  visible composition.
- A host that opens a dialog from a press (a context-menu item) drops the
  held `Button1` when its modal layer changes mid-gesture; otherwise
  twitching before release fires whatever dialog button is under the pointer.
  `core.OverlayGuard[S]` is that rule: the host's `S` is a comparable
  snapshot of its layers (top dialog, which menus are open), and
  `Drop(ev, fresh, snap)` (`snap` a func, read only for `Button1`), called before any routing with its router-level
  `PressLatch` verdict, records it on the fresh press and reports a held
  `Button1` taken under a different one. Releases always pass.
  Routers that also track a held press use
  `DropWithHeld(ev, fresh, held, snap)` to reject its wheel events across the
  change too. Both verdicts come from the existing `PressLatch`; independent
  wheel events pass without reading the snapshot.
- ContextMenu uses that same guard with its source generation. Replacing a
  visible menu, or showing one from its own input callbacks, retires the old
  held press and wheel until release. A later Show after a closed menu still
  resets its latch when the hidden release was not delivered.
  An integrating router passes its existing fresh/held verdicts through
  HandleMouseWithFresh, so even a deferred new showing cannot mistake the
  router's still-held input for a new press.
  A native Gesture also observes right presses, which the primary PressLatch
  cannot describe; source/layout changes retire it until physical release.
- MenuBar separates actual menu/toolbar capture from observed source presses.
  Both retire when a new dropdown opens, so old input cannot transfer to it.
  Both mouse APIs observe outside primary and right presses; the integrated
  API uses the router's existing fresh verdict, not a second classifier.
  An integrating router forwards the outside-row stream even while the bar is
  closed. Observation never claims that outside owner's input while no
  dropdown is open.
- Menu placement reports changes to actual root and submenu rectangles, not
  just the bar's row. Height-only terminal resizing retires MenuBar capture
  and ContextMenu's existing input/callback generation too, so old input
  cannot scroll a newly clamped menu. Real release restores independent input.
- DataGrid passes its existing press verdicts to its context menu and snapshots
  its two native overlay children before routing. Switching from the context
  menu to the value viewer cannot close or scroll that new child with the old
  held input, even though the host still sees one active grid overlay.
  Its existing Gesture captures the right context-source press too, before
  callbacks; inert input routes before overlays and its release clears capture
  before a child can consume it. Source/mode changes retire capture, and source
  replacement invalidates the existing in-flight input dispatch. A menu callback
  calling ShowValue/ShowText keeps that capture until the physical release.
  Cell/gutter/keyboard menu builders also check that dispatch before Show, so a
  callback's replacement source is not covered by the obsolete menu afterward.
  The default value popup likewise yields to a source-changing OnShowValue,
  even when the hook returns false or supplies its own replacement viewer.
- ValueViewer retires its own captured gesture when visible text is replaced,
  so standalone and hosted viewers both reject old motion and wheel input.
  A later closed showing resets the gesture, accepting its first click when
  the press-close's hidden release was not routed. DataGrid preserves a known
  held parent press when its menu callback reopens the viewer, including via
  ShowText: Escape and keyboard menu actions can roundtrip to the same visible
  child without an intervening mouse event to record its temporary absence.
- A layer that must reset its latches on a release but must not see where it
  landed — the one under an open dialog or menu, a child the gesture left —
  gets `core.ReleaseNowhere(ev)` instead: `ButtonNone` at (-1, -1). Motion is
  `ButtonNone` too, so the real position would light hover behind the
  overlay.
- A container owes its child **every** release and hover-leave, not only the
  end of a `Button1` gesture it armed: `Gesture.Arm` latches `Button1` alone, so a
  right-press latch or a hover outlives a pointer that left. `TabGroup` gives
  its page `ReleaseNowhere` for any un-owned `ButtonNone` outside Content (a
  plan view's right-click menu once opened only every other time, and its
  Details preview stayed drawn).

`Gesture.ArmButton` explicitly captures another physical button without changing
`Arm`'s left-button contract. PanelManager and hosted TabGroup pages capture
right presses too. Switching or replacing their child retires held input until
release, so a release on another page cannot strand the original child's latch.

An overlay-origin press (Button1/Button2 while a child's popup is open) in
ReportRegions or a paged TabGroup arms a provisional capture for the
actual recipient *before* its single offer; only an unhandled offer that leaves
no overlay open clears it. Until release, that capture consumes every event:
the captured button's resends and wheel ticks reach only that recipient. A
capture whose recipient loses its overlay retires (cancel/ReleaseNowhere) and
stays retired until `ButtonNone`, even if the same child reopens one. On
release only a still-live original recipient gets the real coordinates; every
other child gets `ReleaseNowhere`. `TabGroup.CancelMouseDrag` is the explicit
reset of such a capture. A standalone `TabGroup.HandleMouse` re-routes a fresh
`Button1` declined by the overlay once, in the same call, to the page below;
`HandleMouseWithFresh` leaves that to its host.

### One owner per press inside a widget

A widget with several drag zones is a router too. `DataGrid` (cells, row
header, Ctrl+mark, both scrollbars, column separator, inert header/status),
`Editor` (text, both scrollbars, completion item and scrollbar, inert line or
block picked by a gutter press or triple-click), `TreeView`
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

`charts.ChartCanvas[K comparable]` composes that viewport with `core.Buffer`.
It owns canvas sizing, a cache keyed by the host's accepted render key, render
dimensions and live palette, hit replacement, blitting, scrollbars and canvas
input. `DrawChart` receives the accepted key and returns the actual `PlotHit`s;
`Readout` runs after rendering, hit replacement, pan/clamp, blit and bars, with
a flag saying whether this Draw rebuilt the buffer. Its buffer and hit getters
are borrowed presentation state. `Invalidate` releases both while keeping offsets.
Providers do not load data; source identity, projection and pin policy stay with
the host. Standalone mouse handling owns its latch; `HandleMouseWithFresh`
uses the enclosing router's fresh/held verdicts. Both need outside releases;
resize/cancellation discards continued held input until release.

Passive reports compose `containers.ChartSections` over the actual `HeaderBar`,
`charts.Panel` and chart/widget renderers. Sections own stacking, bottom clipping
and readable equal-width panel fallback. `ChartSection.NarrowPanel` chooses the
single retained panel without changing wide-layout order; an invalid index
keeps the first panel. Optional `ChartSidePanel` reserves its preferred width,
capped at half the body, or disappears below its minimum; ordinary panels use
the remainder. `VBarChart.PreferredPanelWidth` supplies nominal labelled-slot
sizing, not a dynamic-axis measurement. `Panel.PaddingX` insets titleless plots
without inventing a title row; it adds to title padding when both are supplied.
`StackedBar.Panel(title, rowsDivisor)` computes proportional bar rows from its
clipped allocation, including the title, and returns the actual snapshot hit.
Nonpositive divisors retain the bar's explicit `Rows`.
`Height` uses the same body measurement
as drawing: a panel's `ContentRows` reserves its title, external legend and
advisory too, so growing content does not hide a following section. Panels
return the actual chart's `DrawHit` geometry; no assumed plot/time-row offsets.
Snapshot hits and refreshed pins retain the selected `StackedBar.Index`,
with zero as the default.
`widgets.PassiveTable` owns fixed columns, headings, cell clipping, numeric
alignment and empty text. It requests only visible formatted rows and adds no
focus, selection, input or viewport. Hosts retain data, units, ranking and caps.
`widgets.FactList` supplies the distinct column-major label/value layout, with
fixed pair/label widths, trailing blank cells and symmetric horizontal padding.
Both clear retired content and resolve styles from the current palette.

`DataGrid.CancelMouseDrag` releases grid and actual viewer/menu child capture
without changing cursor, selection, scroll or widths, or dismissing overlays.
It also clears passive tooltip and interrupted click-pairing state. A cancellation
inside a callback retires the remainder of that dispatch: it cannot rearm the
gesture, activate another cell or open a stale menu. The host still discards
continued held input until physical release; ordinary release and hover-leave
events keep their normal routing.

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

`FieldGesture.Cancel` instead retires the captured original control through
`core.Gesture`, swallowing held motion and wheel until its physical release.
Bind the actual capture to `ModalDialog.FieldGesture`; effective frame changes
and Hide cancel it. `RingMouse` binds its supplied capture automatically.
Clipping changes count even when the child field's logical bounds do not move.
An unchanged layout preserves selection dragging. Keep `Clear` for a new
showing: using it for resize would admit the old press as a new click.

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

`propsheet.FormDialog` handles the scrollable single-Form case: it hosts the
actual Form and modal footer, owns their geometry, focus and captured input,
and forwards the clipboard target to the native row. Optional status text stays
above the footer. The caller retains values, validation, actions and initial
focus. Hide, resize and keys retire held input without resetting row state;
Show starts a new interaction, including when a callback reopens the dialog.
With `Buttons == nil`, SetButtonGroup supplies actual stable-ID actions and
their default, cancel and leave policies. The legacy label/index API remains.
FooterRows reserves caller-owned content. StatusRows reserves a wrapped,
bottom-aligned status from StatusFrame above it; the legacy StatusLine remains
available. Custom modal bodies can use the same status layout and rendering.
DrawContent and DrawOverlay keep normal footer content below open popups.
ShowTaskProgress temporarily replaces the form with a percentage task view
and owns its Hide/Cancel/Close actions and input until dismissal. The caller
starts and tracks the task; hiding never cancels it. The modal owns the
attachment, so moving the view restores the old modal's regular footer.
SetButtonGroup during progress sets the footer to restore when progress ends.
`DefaultButton` picks the legacy default: what Enter on a field presses and
where the footer starts. `FocusRow`, like `FocusField`, takes focus back from
the footer for a validation failure.
Form.CancelMouseDrag also serves non-modal hosts without resetting focus or
scroll. It drops capture for reuse when the old release cannot arrive; the
outer host rejects continued held input. Inside a row callback the current
press remains retired until release. Form clips normal drawing to Bounds;
DrawOverlay stays separate.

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
  A `DropDown`'s open list is clamped to the *screen*, not the dialog, and
  draws past the dialog's `ClipScreen` to match, so a dialog routing one by
  hand offers it every event before `ConsumeOutsideClick`.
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
A standalone Toolbar retires its hint when relayout moves or hides the actual
hovered button, but keeps it when only a logical left limit changes.

### Shared menu row

`MenuBar.SetToolbar` hosts a borrowed, persistent `Toolbar`. Configure its
buttons directly, but place, draw and route only the MenuBar. It owns label
clipping, the toolbar's remaining width, dropdowns and passive hints.
`DrawOverlay` draws the hint only while the menu is closed.

`HandleKey` opens the bar on F10 and leaves Shift+F10 to the focused control
when closed. `DispatchShortcut`, called next (before the focused control),
runs a `Global` item whose `Shortcut` the key matches (`core.Chord`), so the
menu row is the binding and its gate: a disabled item's key is consumed
without running and reported through `OnShortcutDisabled`. It runs
`OnBeforeOpen` on a match, so an item built from moving state is fresh.
Leave `Global` off where the focused control owns the key (Copy, Undo). Integrated mouse routers use `HandleMouseWithFresh` with their
existing fresh-press verdict. Continue routing the row's held input and outside
releases: the native owner clears hover and prevents repeated or transferred
actions. Replacement and resize retire captured input until physical release.
Live-disabled cascade parents retire their children before drawing or input;
replaced child items keep only a valid selectable highlight.
An empty or wholly unavailable source also acquires a visible selection when
its replacement first offers a selectable row.
Input validation never retargets an action when its live eligibility changes.
Held Button1 motion outside a KeepOpen popup is consumed, not treated as a new
outside click; release and the next fresh dismissal retain their normal policy.
A context refresh also discards its returned items if its callback showed a
replacement or dismissed the menu; detached source callbacks are not evaluated.

Menu cascades clear retired boxes when replacing or shortening their storage.
Invisible submenu callbacks must not retain data after their source is replaced.
Hiding a menu still preserves its reusable root items.

An open `ValueViewer` clamps its popup, editor and Close hit box to the terminal
on every draw. Unusably small screens clear its geometry but retain text,
selection and Escape. Hosts do not compensate with their own popup geometry.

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
  read-only one gets Copy and Select All only. A target copied whole embeds
  `core.CopyOnly` for the refusing methods.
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
- **Tree navigation keys share `core.TreeNav`.** Up, Down, PgUp, PgDn, Home,
  End, Right and Left/Backspace map to select, expand or collapse on a
  flattened row list. `TreeView.HandleKey` and any host that draws its own tree
  rows call it, so the keys mean the same thing in every tree. Report
  `Expanded` only for a row with children.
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
  `Dialog*` foregrounds, on `MenuBar` the `Menu*` ones; text on the active
  block is `SelectedText`, text on a selection ground `SelectedRowText`
  (falling back to `SelectedText`), and a ground with its own text role uses it. Dark
  and Light set each pair equal, so a mismatch only shows in the mc palettes,
  Norton and Classic.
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
- **A `RadioBox`'s arrows move a cursor, not the choice.** Space (or Enter off
  the choice) chooses; a click chooses directly. A Form steps through its rows
  with the same ↑/↓, and when they chose, walking past a group changed it. The
  cursor returns to the choice at each focus and at each `SetSelected`.
- **`InputField` has undo** (`input_undo.go`): Ctrl+Z, Ctrl+Y/Ctrl+Shift+Z,
  `Undo`/`Redo`. A word typed or erased is one step, in a password field the
  whole run. A field with no history declines the keys, so a `PropertySheet`
  reverts the page from it; one with any claims them even when used up, so one
  press too many can't revert the page. `SetValue` drops the history.
  `CanUndo`/`CanRedo` (`Editor` has them too) are for greying a host's menu.
- **Ctrl+letter is matched in its `KeyCtrlA..KeyCtrlZ` form, after
  `core.NormalizeKey`.** tcell reports Ctrl+Shift+<letter>, and every
  Ctrl+<letter> under `tcell.OptAdvancedKeys(true)`, as `KeyRune`+`ModCtrl`.
  A widget that binds Ctrl+letter calls `core.NormalizeKey` at the top of its
  `HandleKey` (`InputField`, `Editor`, `PropertySheet` do), and a host that
  matches Ctrl+letter keys itself calls it once on each key before
  dispatching. It is idempotent, so both calling it costs nothing.
  Ctrl+Enter is matched with `core.IsCtrlEnter`, never `KeyEnter`+`ModCtrl`
  alone: a legacy terminal sends it as a bare LF (`KeyCtrlJ`). A binding
  written as text ("Ctrl+Shift+Right") is `core.ParseChord` plus
  `Chord.Matches`, which folds all of these and both reverse-Tab encodings.
- **Dialog and Form traversal use `core.TabDirection`.** Backtab and
  Tab+Shift both move backward; Ctrl/Alt chords are not plain traversal.
  Keep the focused child's first refusal and the enclosing modal boundary.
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
- **Input text selection uses `theme.StyleInputSelected`.** When the input
  shares the generic selection background, invert its own readable pair.
  Tree and grid selection roles stay unchanged.
- **A disabled control keeps its place in the focus ring** — drawn greyed,
  refusing input, never removed (removal renumbers focus indexes).
  `propsheet.Form` is the exception: it skips a disabled row when moving
  focus, as it finds the next focusable row by walking its rows each time and
  holds no index a skip could break.
- **Don't rely on a mouse modifier, Shift especially**: VTE terminals take
  Shift+mouse for their own selection and forward nothing. A Shift+mouse
  gesture also accepts another modifier (`DataGrid` takes Shift or Alt) and a keyboard
  route.

## Nonmodal child focus

`core.FocusGroup[T]` binds stable stop identities to actual Focusable children.
It synchronizes focus on activation, selection, rebinding and eligibility
changes, without waiting for Draw. Zero-extent Bounded children are skipped;
Available adds host visibility policy. Rebinding blurs removed controls.
There is no layout, content drawing, data acquisition or application lifetime
ownership.

The same registrations bind OverlayChild, DrawOverlay, ReleaseMouse,
CancelMouseDrag and FocusedClipboardTarget. Additional latch-bearing children,
such as splitters, can join ReleaseMouse without becoming focus stops.
Release and cancellation reach all registered children, including unavailable
ones. An already-open popup retains input and drawing ownership even when its
keyboard stop becomes unavailable; passive overlays use eligible children.
Only the input-owning popup draws above the composition. Clipboard resolution
prioritizes the open popup, then an outer-focused child, and honors a nested
ClipboardHost's nil answer without falling back to an embedded target.
Hosts retain their gesture owner and wheel policy.

HandleKey offers an open popup first, then the actual child. HandleNavigation only traverses plain
Tab/Backtab, so a host can let Form traverse rows but reserve Tab to leave an
editor. Both use `core.TabDirection`, including advanced Tab+Shift reporting,
without taking Ctrl/Alt chords. FocusEntry (`core.FocusEntrant`, which hosts
assert on for Tab arriving from outside) enters the first/last eligible stop
and forwards the direction to a child supporting FocusEntry; Form uses its
first/last enabled row. Boundaries prepare the opposite entry and return false
unless Wrap is set. Modal FieldRing keeps its button-row and consumption policy.

## Tabbed children

With a title HeaderBar, TabGroup derives the header and selected-tab styles
from group focus. Header.Active is ignored within that composition. The host
supplies the title and calls Focus, without separate palette or active-state
bindings. An unset BarStyle uses `theme.StyleTabGroupBar()` for the remaining
strip: the chart-section role, or under the palette's `TabGroupAsTabBar`
(Classic) the TabBar's own ground — and then the selected tab keeps the
TabBar's selected style instead of following the title, like SSMS's
Results/Messages tabs. Explicit overrides, non-title headers and standalone
TabBar retain their styles.

`TabGroup.SharedContent` optionally hosts one persistent child for pages without
their own Content. Configure it before the first layout; OnSelect rebinds its
data without replacing the control. SetSharedContent retires the previous
borrowed child's held input, focus and geometry before binding a replacement.
Explicit page controls still take precedence.
Retirement calls the original child's DragCanceller when supported, rather
than treating cancellation as an ordinary release. The group retains that
actual child's MouseHandler until physical release, including a Form cancelled
inside a borrowed row callback. Held input cannot transfer to a replacement.
Page changes and blur also clear an already released pending click pair.
CancelMouseDrag retains its explicit hide/show reset contract; enclosing routers
still own discarding their retired held stream.
The group owns shared-child placement, focus, drawing, overlays and captured
input exactly as for independent children. CancelPageInput must precede changing
that child's source identity; hosts still reject stale data completions and own
resource cleanup. Clearing the pages removes its geometry and focus, not its
application resources. This supports data-bound source tabs without constructing
a complete application browser per page.

TabPage.HideFooter leaves a child's own status row inside its full content
bounds; other pages use the group's FooterRows partition. FooterText and
FooterStyle paint a right-aligned status on the last reserved footer row, with
the current grid-status theme role as the default. The content floor still wins
at tiny sizes. ContentFocusOnly preserves a parent/child focus ring without an
extra strip stop: Tab/Backtab reach the child or parent and strip presses keep
content focus. Defaults retain the two-stop strip/content traversal.
Hidden or size-hidden strips do not add an invisible focus stop.
HandleNavigation offers the group's keyboard policy without dispatching
unrelated keys to a child, including when a sibling holds keyboard focus.
Replacing pages also removes the old explicit controls' focus and geometry;
their application resources remain borrowed.

`GridTabs` specializes the composition below for read-only DataGrids, with
optional actual borrowed GridTab.Content children for mixed pages.
GridTab descriptors supply labels/captions and remembered GridSort values;
GridTabsOptions supplies shared alignment/copy/value/activation/sort callbacks
and an optional HeaderBar. A supplied header keeps its title and spacer at tiny
sizes without application layout flags.
Without Content it constructs real DataGrids, not another renderer or input router. Grid(index)
exposes the actual control: call its SetView, SetError, SetStatus and Data rather
than mirroring those APIs on the container. A borrowed-content page has no
hidden grid and Grid(index) returns nil. The host updates that actual child's
data/status and calls CancelPageInput before replacing its source.
The source-change hook and
InvalidatePage own cancellation/dismissal before changing source identity.
Programmatic page switches still retain their page's popup.
SetPages replaces the owned presentation controls and dismisses old overlays;
it never invokes activation or closes application resources.

`DataGrid.SetView(GridData)` opts into native presentation and sort state;
DataGrid stays non-generic. There is no separate GridView/presenter object.
GridData borrows RowSource and an optional stable RowKey callback in source
order; keys are opaque comparable values, not formatted by the grid.
Refresh captures only the cursor's old key, preserves same-column view
state and restores that identity; blocks/marks collapse as in DataGrid refresh.
Explicit sorting instead uses SetSourceReordered to preserve marked rows.
SortedGridSource uses the original source for no order, and PermutedSource for
an active order, keeping source decorations without copying cell/row slices.
GridData.Compare optionally gives a column its own ascending comparison (a
version is not a decimal); nil, for the view or the column, is CompareTextCells.
Blanks sort last either way, and the exported SortedGridSource never uses it.
Native header sorting is the default only for a sortable SetView binding;
OnHeaderClick still overrides it. Native cell-menu sort actions supplement
OnMenuItems, separated from application actions by a divider. CanSort gates
native user requests, including captured menu actions, without disabling
programmatic SetSort or dropping readable data. SourceRow maps a displayed
row to the supplied source index; invalid/error rows return -1. Plain source
setters use identity indices into their supplied source, not a recursive unwrap
of a host-provided PermutedSource.
OnSortRequest optionally replaces user-requested text comparison with a
host-computed order. SetView/SetSort still compute their default text order;
SetSortedView installs a fresh prepared view, while
SetSortedViewPreservingView refreshes one without text comparison. With matching
headers and a native binding, it restores the cursor by stable key (or clamped
index), widths and scroll; changed headers or a retired binding reset the view.
Blocks/marks collapse, pending requests retire, and OnSourceChanging runs once
before replacement. ApplySort installs a completed permutation on the same
source while preserving cursor, marks, scroll, widths and decorations.
These setters do not notify sort callbacks. Permutations are borrowed, complete
source-row indices; nil means source order. The host rejects obsolete source/request completions
and posts them to the UI goroutine; DataGrid starts no workers. SetPendingSort
restores an in-flight direction after view reinstallation without changing the
applied order, indicator or source. Header toggling includes that pending
direction; menu availability still reflects the applied order.
GridSort.Unnamed distinguishes an empty header from GridSort{}, which clears
sorting; Occurrence also disambiguates repeated empty headers.
Existing SetData/SetSource/preserving/reordering/error setters
remain valid: they clear the native binding/permutation, retain its remembered
order, dismiss stale menus/viewers and invoke OnSourceChanging before mutation.
GridTabs wires that hook to CancelPageInput, including direct raw-grid setters,
and detaches old hooks on SetPages. Data reports only a live native binding.
The host retains I/O, cache/retry/invalidation policy and the meaning of keys.
GridTabs does not constrain generic TabGroup children to tables: Messages,
editors and plan controls can use the existing arbitrary-child contract.

HeaderBar and the published layout title helpers share core.TitleBarRightRect,
including hidden/narrow hit geometry. HeaderBar draws its richer metadata and
raised action itself, once; it does not first redraw an empty simple title bar.
Raised action colors still come from theme.RaisedStyle, not another toolbar.
Hosted groups clear only the space their chrome leaves unpainted, including the
body/footer and reserved gaps. HeaderBar, TabBar and ToolRow paint their own
regions without a preceding whole-group fill. Header placement shares one
private path across resize, drawing and mouse dispatch; replacing the header or
changing layout data between frames still updates its action geometry.

ToolRow owns missing-menu handling: overflow mouse/key presses remain consumed
without opening a popup, and ordinary actions still run. TabGroup delegates
without inspecting More's rectangle. Existing local rectangles are reused for
header/tool visibility, strip hit-testing and content clipping; no persistent
layout cache or equal-bounds child-placement shortcut is involved.

Persistent ToolRows also own keyboard cell focus, spatial navigation, cursor
drawing and activation through the existing gates. Layout moves a hidden
keyboard cell to More, or to the first placed cell when More is absent.
`Menu` supplies the existing popup host, which retains overlay routing/lifetime.
FocusFirst/FocusLast select entry cells without taking the parent's focus slot.
Overflow callbacks retain the row's cell binding when the host rebinds its Cells.
A More item for a cell with `ToolCell.ID` acts on the live cell of that ID (its
own slot while that keeps the ID, else the first), asks the row's current
Disabled and Reason, and is inert, without its shortcut, while none has it.
An item without an ID stays positional, as before IDs (`OverflowMenu`).
`RunID(id)` runs the first cell with the ID through RunCell.
`ToolCell.LiveID` computes the ID at each use, for a cell whose target changes
in place. A press or Enter runs the command last drawn there by the same IDs, so
a change that lands before the next frame cannot swap the command under it.
A menu row clips a note, and draws a shortcut or ▸ only with one column of
gap after the label.
`ShowMenu(menu, cell, fallback, items)` pops a cell's own menu at `MenuAnchor`.
Selection styling remains action state, not a second keyboard focus authority.

Form.DismissPreview clears only passive value previews when a composition handles
a key outside the Form. It preserves row focus, scroll, popups and capture.
PropertySheet applies it before routing keys to its page list or footer too.

`TabBar` owns only strip rendering/hit-testing and selection notification.
`TabBar.SummaryView` supplies the optional narrow ordinal display copy. It keeps
logical labels/selection untouched and reserves the right action; a summary never
selects a page. TabGroup delegates to this same presentation.
`TabGroup` composes it rather than copying tab segmentation. Chrome-only
NewTabGroup callers keep their existing API. NewTabGroupWithPages accepts
TabPage label/text/borrowed TabContent entries; an ordinary DataGrid plugs in
directly. SetPages snapshots these entries. Use SetActiveIndex, not independent
Labels/Active assignments, in page mode. Selection invokes OnSelect only when
changed; initial data binding is explicit, never an effect of Draw.

Captions reflow paragraphs into the actual reserved rows through
core.WrapParagraphsLimit, including ellipsis when text is omitted. Their
background fills the entire caption rectangle, including blank rows.

The group owns active-child placement, clipping, strip/content focus, navigation,
overlays and captured mouse input. HeaderBar/ToolRow remain compositions;
SpacerRows yields to the header and tab at tiny sizes. MinContentRows also gates
child input, so a tiny grid has no invisible targets. FocusEntry enters at the
first/last visible stop; Tab beyond a stop boundary is unhandled for the host.
Ctrl-paging precedes ordinary child keys, but a child's overlay gets exclusive
first refusal before any navigation. Draw composes DrawContent and DrawOverlay;
layered parents call those two phases themselves, each once.

Fresh strip presses, including active tabs, blank space and summaries, choose
strip focus without repeating activation. OnFocus runs afterward and may choose
content instead for whole-page navigation; the host still owns outer focus.
Before drawing or child input, the existing page layout applies current settings.
If the active child's content bounds change or its input becomes unavailable,
captured input is retired before placing it, even with unchanged outer bounds.
Unchanged layout passes retain gestures and do not reflow painted tool targets.

Programmatic selection retains an old child's popup on its own page, without
drawing it or sending it input while inactive. Resize retains the active popup,
even with no content area. A data binding instead calls CancelPageInput(index)
and DataGrid.DismissOverlay before replacing rows or invalidating them. Captured
input receives one off-screen release, then all held motion/wheel is discarded
until the real release. Selection, resize and SetPages use this same cancellation
mechanism. MouseCaptured lets a parent prevent a held gesture transferring to
an entirely replaced group. It is not a second fresh-press authority.

FocusedClipboardTarget returns the concrete focused child (or its ClipboardHost
target), including a DataGrid so the host can retain its cell-copy fallback.
Strip focus returns nil unless the active child has an overlay. Data loading,
cache/retry policy, row identity, cancellation tokens and resource lifetime stay
in the application.

TabGroup is neither a specialization of PanelManager nor its owner; neither
container embeds the other. PanelManager owns document close/dirty/combo/frame
policy and requires Panel.Title; TabGroup owns inner-page caption/navigation
and strip/content focus over ordinary controls. Applications may nest them.
A framed PanelManager synchronizes its selected caption and active child's
Activatable state with workspace focus, including first insertion and selection
changes while blurred. Focus does not change the selected document. Unframed
managers retain selection-based activation.
PanelManager's ClipboardHost follows its keyboard owner: an open tab dropdown
returns explicit nil; otherwise the active panel resolves its focused target.
The host still decides workspace eligibility; OverlayActive alone does not grant
clipboard access to a child hidden behind the container's own chrome.
Both reuse core.Gesture.Cancel: cancellation retains the first owner, cannot
rearm before Release, and is idempotent. TabGroup immediately releases the old
child once and swallows the remaining held input, including wheel. PanelManager
instead releases its original panel when physical release arrives and preserves
its existing document wheel routing. This replaces its own held/stranded state
and TabGroup's separate discard flag, without a new host or dependency edge.

## Editor

- **Read-only applies at mutation boundaries, not only key dispatch.**
  Host/menu Undo and Redo must leave text and pending history untouched while
  locked. `SetReadOnly(true)` closes completion before its Enter/Tab route
  can commit an old offer; unlocking still permits fresh completion and history.
  `editor_readonly_regression_test.go` covers both paths.
- **A word typed or erased is one undo step** (`undoRun` in `editor_undo.go`):
  a keystroke joins the newest step only at the document version and caret the
  previous one left. Code that moves the caret without going through a key calls
  `BreakUndoRun`; so does a host on saving, or Undo skips the saved text.
- **Undo restores the selection its step was pushed with** (`stepSelection`):
  push the step before dropping the selection. Redo selects nothing.
- **Call `SetIndentWidth` at construction, before any `SetText`** — `SetText`
  expands tabs at the current width, so a later change reads as an edit to a
  host comparing text. A runtime change doesn't re-expand existing text.
- **Auto-indent lives in the `KeyEnter` branch of `editor_input.go`, never in
  `insertNewline`** — pasted text carries its own indentation, so indenting
  inserted lines staircases a paste. The branch reads `blockEditing()` *before*
  `deleteSelection`, and the indent goes under the Enter's own undo step. It
  copies the line's leading whitespace as is, tabs included. The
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
├── theme/      Colour palette + derived tcell.Style helpers — palette.go (built-ins: Default, Light, Classic, MC, MCRetro and Norton), styles.go (tree selection/current, menu, grid and editor-line styles included), raised.go (contrast-preserving action tint)
├── core/       Rect geometry, drawing primitives, string/int helpers
│             — geometry.go (Rect, SplitColumns: equal columns with a
│               gutter), screen.go, drawing.go, tooltip.go (DrawTooltip: the
│               passive hint box grid, form and editor hovers share), box.go (BoxArms/BoxRune/
│               BoxArmsOf: light box-drawing lines joined in one cell),
│               strutil.go (width, ClippedTextWidth,
│               truncate, wrap, pad; FormatThousands; FormatBytes: a
│               binary-unit size, unit chosen after rounding; FormatClock:
│               a truncating HH:MM:SS;
│               ParseFormattedNumber: their inverse, byte units scaled to
│               bytes; ParseClock: FormatClock's inverse, interval forms
│               too ("2 days 03:04:05.5"); MatchesAny:
│               a filter box's case-insensitive substring test), mathutil.go,
│               focus_group.go (FocusGroup: nonmodal child traversal, focus,
│               overlays and clipboard), context_menu_key.go
│               (IsContextMenuKey: Shift+F10, Menu, Ctrl+Space), press.go
│               (PressLatch: fresh press against a resent hold),
│               viewport.go (Viewport: 2-D scroll offset, clamp, wheel,
│               navigation keys (ScrollKey: End keeps the column), both
│               scrollbars and their drag latches),
│               linepane.go (LinePane: a read-only line pane's scroll
│               offset, clamp, inset draw, "more" hint, optional omitted-record
│               formatter and
│               LineWheel),
│               wrap_hanging.go (WrapHanging: wrap keeping spacing, hung
│               under a line's second column),
│               treeprefix.go (AppendTreePrefix: connected branches and
│               optional expansion markers; PrefixColumns: the shared
│               draw/hit-test geometry, including configurable level width),
│               tree_nav.go (TreeNav: the navigation keys of a flattened
│               tree, shared by TreeView and hosts that draw their own rows),
│               runecol.go (rune index ↔ display column), wordutil.go (word
│               boundaries for Editor and InputField), clip_screen.go
│               (ClipScreen: a tcell.Screen that drops writes outside a clip
│               rect), clipboard.go (ClipboardTarget/ClipboardHost/
│               ClipboardFocuser/CopyOnly — the Copy/Cut/Paste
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
│               title_bar.go (shared title drawing/right-action geometry;
│               layout's public title helpers delegate here),
│               tabstrip.go (TabStripSegments/TabLabelWidth: the one tab-bar
│               column layout, shared by draw and hit-test code),
│               keys.go (NormalizeKey: the Ctrl+letter fold;
│               IsCtrlEnter: both Ctrl+Enter encodings), chord.go
│               (ParseChord/Chord.Matches: "Ctrl+S" as a binding), mouse.go
│               (MouseEventName: "Shift+Button1", tcell's missing
│               EventMouse.Name; ReleaseNowhere: a release that resets
│               latches without lighting hover)
├── widgets/    InputField, DropDown, CheckBox, Button, RadioBox, Spinner — one file each;
│               input_undo.go (InputField's undo history);
│               button_group.go (owned/borrowed action groups), button_layout.go
│               (shared widths, split-row geometry and clamped/wrapping stepping);
│               value_binding.go, dropdown_binding.go, radiobox_binding.go
│               (typed option bindings over DropDown and RadioBox);
│               state_region.go (passive StateRegion: one host snapshot per
│               draw/measure/query, wrapping, clipping, live severity styles
│               and elapsed/spinner output; host owns background and timers);
│               passive_table.go, fact_list.go (formatted passive tables and
│               column-major label/value readouts; no input or viewport);
│               progress_bar.go (DrawProgressBar: a determinate █/░ bar
│               with a trailing percentage, negative = indeterminate;
│               DrawProgressBarStyled: done, rest and label styles)
├── layout/     Panel interface, PanelManager (tabs), Splitter — panel.go,
│               panel_manager.go, splitter.go, title_bar.go (DrawTitleBar:
│               a panel's one-row title, active/inactive, optional
│               right-aligned cell), title_frame.go (TitleFrame: an optional
│               title row above one child — the plain title bar, or a host
│               TitleFrameHeader such as controls.HeaderBar, satisfied without
│               an import; the child gets the clamped body rect and a clipped
│               content draw, its overlay unclipped; Focus is forwarded only to
│               children that implement it; SetTitleRow relayouts at once;
│               HandleHeaderMouse gives a press to a header that implements
│               HandleMouseWithFresh, such as HeaderBar's action, only while
│               the title row shows)
│               PanelManager.SetFramed opts into one continuous border sharing
│               the tab row; default false preserves the unframed layout.
│               Framed children lose two columns and one additional row.
│               Focus/Focused control the frame and, when framed, the
│               active panel's Activatable state and tab style.
│               panel_manager_preview.go: the tab drop-down's hover preview
│               (ListPreviewer, at most 10 lines × 50 columns beside the
│               list); a ListTitled panel's row shows ListTitle, not Title,
│               and a label wider than the list widens it (comboGeom);
│               a row that still clips it repeats it whole atop the preview,
│               which moves over the list when there is no room beside it.
│               splitter_join.go: Splitter.SetJoinedFrames, where two
│               framed panes share the bar as one border and Draw (called
│               after both) joins their lines on it — ┬ ┴ ├ ┤ ┼ (core.BoxRune).
├── containers/ GridDetailView — grid_detail_view.go (borrowed toolbar, grid,
│               field, readout and splitter; layout, focus, clipping and original
│               gesture-owner routing), info_pane.go (InfoPane: LinePane control,
│               identity/width cache, passive drawing and shared scroll bounds),
│               chart_section.go (ChartSections: measured section/panel stacking,
│               readable columns, clipping and actual plot-hit aggregation),
│               report_regions.go/report_layout.go (ReportRegions: actual borrowed
│               report children, recursive sections, focus, overlays and capture),
│               choice_selector.go (controlled typed inline/popup binding),
│               choice_picker.go (persistent ToolRow picker and value clipping),
│               checklist_selector.go (controlled live/staged checklist over
│               CheckItems and ContextMenu),
│               panes.go (Panes: multi-child/splitter gesture, overlay, focus
│               and retirement routing over a FocusGroup)
├── dialogs/    ModalDialog (focus trap), Stack (the open dialogs, z-ordered), Properties/Alert/Message
│             (styled lines over the host's own buttons)/Confirm/TypedConfirm
│             (retype-to-confirm)/Prompt (one-line input)/Progress (Run: a
│             worker's lifecycle behind it, on the host's loop.Runner)/List (pick a
│             row, then a button)/Log (read-only newest-first log in a
│             selectable Editor; Record from any goroutine)/Text (scrollable
│             reference text, hanging-indent wrap)/Tree (a TreeDialogView —
│             controls.TreeView, through an interface — above a button row;
│             fits the tree up to 90% of the screen)/FindReplace (Find and
│             Replace over an editor.Editor's search; MatchStatus, the
│             readout a host's F3 shares)/KeyDiagnostics (a Log of the
│             key and mouse events tcell decodes)/FileDialog
│             — modal_resize.go: ModalDialog's opt-in user resize
│               (EnableUserResize, ResizeDrag on the ◢ grip, FitSize);
│               FileDialog (every file-path prompt) is file_dialog.go (state),
│               modal_buttons.go (retained native action-group binding and
│               modal keyboard presets),
│               _draw, _input, _complete (path completion), _multi (ShowOpenMulti:
│               Ctrl/Shift+click, Space, Shift+cursor keys, Ctrl+A mark files,
│               Ctrl+cursor keys move keeping the marks; listed quoted in the
│               name field, whose last open name Tab completes), ShowFolder
│               (directory-only browsing), native_picker.go (ShowNativeOpen/
│               OpenMulti/Save/Folder: the desktop's own picker on the host's
│               Runner, one at a time, falling back to this dialog), and
│               file_system.go:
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
│               rule — propsheet's Section rows and page titles use it too;
│               DrawSectionRule is the distinct one-row caption-in-rule shape),
│               task_progress.go (DrawTaskProgress: a loop.Task's bar,
│               elapsed/remaining times and message, the message wrapped over
│               every row left; TaskMessage, its default wording)
├── controls/   MenuBar+ContextMenu, Toolbar, ToolRow, TabBar, TabGroup, HeaderBar, TreeView, DataGrid, ListBox
│             — menu_bar.go, context_menu.go, menu_item.go (shared types;
│               MenuItem.Checked: a toggle drawn with MenuTick at draw time;
│               MenuItem.Global + MenuBar.DispatchShortcut: app-wide keys),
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
│               cell, draw and hit-test over TabStripSegments),
│               tab_group.go (TabBar composition: header/spacer, separator,
│               caption, toolbar, extra/body/content/footer geometry,
│               navigation and single-authority press dispatch),
│               tab_group_pages.go (borrowed child hosting, focus, overlays
│               and original-owner gesture cancellation),
│               grid_tabs.go (owned read-only DataGrids and source-change
│               cleanup over TabGroup),
│               header_bar.go (data-driven identification/status/title and
│               raised action, with shared draw/hit geometry; RightContent
│               measures and places a passive child without an upward import),
│               treeview.go (with an
│               optional top-border action, SetTitleButton, and SetCloseButton;
│               TreeNode.IconText grapheme icons, TreeNode.Emphasis current row;
│               TreeNode.Bold bold label, colours kept;
│               its mouse handling, by zone, in treeview_mouse.go; SetConnectedBranches opts into connected
│               branches; PreferredWidth/RowCount size a host; treeview_copy.go:
│               CopyText and its copy-only CopyTarget),
│               treemodel.go (TreeModel: a lazily loaded tree projected
│               into a TreeView; host nodes embed TreeItem),
│               value_tree.go (ShowValueTree: any hierarchical ValueNode
│               as a TreeModel, children produced per expand; sources
│               value_tree_json.go JSONValue, value_tree_xml.go XMLValue),
│               hierarchy_projection.go (borrowed forest projection, expansion,
│               stable-key and visible-ancestor resolution),
│               grid_group_binding.go (borrowed RowGroup disclosure labels,
│               keyboard expansion and accepted-press hit testing), listbox.go;
│               DataGrid: datagrid.go (state/source/widths), _draw, _input,
│               _overlay (right-click menu, "Show Value"),
│               _tooltip (opt-in passive clipped-cell previews), _parent (optional
│               parent row in the separator slot), _sort (a host's
│               column sort: PermutedSource, SetSourceReordered, SortMenuItems),
│               _view (opt-in native sorting, borrowed-source presentation and
│               stable-key refresh; ordinary source setters retire its metadata),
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
│               SetIndentRule's; editor_pairs.go (SetPairFinder: the token
│               at the caret and its partner, found by the host);
│               editor_underline.go (SetUnderliner: spans the host questions);
│               editor_hover.go (SetHoverProvider: a passive hint for the
│               text under a resting pointer, found by the host);
│               editor_tabs.go (SetTabExpansion: tabs in code become spaces,
│               tabs in the spans the host calls data stay; the width helpers
│               all document text is measured with, marked invisibles
│               (SetMarkInvisibles) included)
├── charts/     Terminal charts from generic series data
│             — chart_canvas.go (ChartCanvas: typed render cache, viewport,
│               hit replacement, scrollbars/input and ordered readout callback),
│               scale.go (nice-number scales, ticks, formatting),
│               glyph.go (eighth-block ramps),
│               axis.go, legend.go, common.go (Series, stacked-run composition),
│               history.go, stacked_history.go, barchart.go, stacked_bar.go,
│               vbar.go, kpi.go, panel_title.go (a chart panel's heading row),
│               panel.go (Panel: title, external legend, advisory and measured
│               content; chart DrawHit adapters retain actual frame geometry),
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
│               latest_run.go (RunLatest: one-result Latest/Runner/Post binding,
│               host acceptance and current panic repair),
│               runner.go (Runner: the background side — Go/GoRepair/Recover
│               start or guard a goroutine so a panic is reported, not fatal;
│               GoOnce a single-flight run whose latch a panic releases;
│               FanOut is a bounded pool recovering per item; Tick a
│               spinner's redraw clock, stopped by closing done),
│               tasks.go (Tasks/Task: non-modal background tasks — Start
│               a task and its context, Progress/Done post from the worker,
│               Finish settles it with the cancelled-vs-failed rule
│               ProgressDialog.Run also keeps; ErrTaskPanicked; Keep caps
│               the history, never evicting a running task),
│               eventloop.go (EventLoop: drain, filter, dispatch, draw;
│               queued pointer motion skips its frame).
│               ARCHITECTURE.md § Threading
├── tuikittest/ Test kit, imported by _test files only — screen.go (Screen: a
│               core.Buffer with Find/RowOf/Snapshot/SetSize),
│               mockscreen.go (NewMockScreen: tcell's own screen on a mock
│               terminal), events.go (Key/Rune/Mouse/Press/Release builders)
├── propsheet/  PropertySheet — multi-page editable properties dialog framework
│             — doc.go, common.go, rows.go (Section/Note/Label/Hint/Static),
│               textrow.go, choicerows.go (Check/Select/Radio),
│               preservingselect.go (SelectPreserving/PreservingItems: a
│               Select that shows a value its list lacks, with a stand-in
│               for none that never reads back as a value), buttonsrow.go,
│               status_action.go (StatusAction: host-controlled button feedback),
│               fieldrow.go, fieldsrow.go (borrowed native widgets hosted as
│               form rows, one or several to a line),
│               gridrow.go, editorrow.go, togglegrid.go, griddetail.go
│               (BindGridSelection: source-aware read-only selection binding;
│               BindGridDetail: editable detail rows following a grid's selection;
│               BindGridMove: commit, bounded typed move and preserving reselect),
│               listeditor.go (ListEditor: BindGridDetail + Add/Remove),
│               pendingedits.go (PendingEdits: the rows as loaded and as
│               edited behind a ListEditor — add/remove/restore/swap,
│               dirty, revert, name checks under the host's equality), celltoggle.go
│               (BindCellToggle/NewCellToggleGrid: activate a cell to change
│               its row), filterindex.go (FilterIndex: a filter box's
│               view over a grid's list — rows map through it; its
│               FilterRow's onFilter is where the host clears the detail
│               on an empty result), filtergrid.go (FilterGrid: actual filter/grid
│               rows, typed visible selection and no-selection binding),
│               staticblock.go (StaticBlock: detail rows filled from a selection,
│               cleared as one; BindGrid follows native source-row selection), form.go,
│               columnsrow.go (responsive columns of actual child Forms;
│               declined popup clicks continue to their actual destination,
│               while handled and cancelled captures keep their original owner),
│               form_dialog.go (FormDialog: retained single-form modal with a
│               shared footer/status layout, focus, capture and clipboard routing),
│               form_tooltip.go (default passive previews for clipped static values,
│               limited to 300 characters; fully visible wrapping needs no preview); sheet.go
│               (state/pages), sheet_draw.go, sheet_input.go, sheet_clipboard.go
└── examples/   Runnable programs, not library packages (nothing imports them)
    └── spindemo/  every widgets.Spinner animated side by side, for picking
                   one by eye — go run ./examples/spindemo
```

### DataGrid sources

**Row data behind an interface.** `controls.DataGrid` takes a `RowSource`
(`Len()`, `Row(i)`); `SetData` wraps `SetSource` with a `SliceRowSource`.
Column widths sample only the first `colWidthSampleRows`, so large or streamed
sources scale; `Draw` then measures later rows as they scroll into view, which
only widens columns, never one the user sized, and never while a button is
held. A source may also implement `RowKindSource` to mark rows as
group headers (`RowGroup` — cell 0 a label from the left edge, unscrolled and
not sampled for widths, spilling across empty cells up to the first non-empty
one, which draws in its column like an ordinary cell; expanding one is the
host's rebuild) or marked rows (`RowMarked`, bookmarks), and `NullSource`
(`IsNull(row, col)`) to mark SQL NULL cells, which draw dimmed and skip
`OnShowValue`. The grid never reads NULL from the text: a cell reading "NULL"
may be the string. goSSMS's query result set is a `RowSource` and a
`NullSource`, streamed in as rows arrive. Hosts may own typed comparison and
show their order through `PermutedSource`/`SetSourceReordered`, or opt into
native text sorting and keyed refresh with `SetView` (see Tabbed children).
Both retain source decoration and keep a reordered cursor on its row, not
its index.

`GridGroupBinding` uses supplied-source indices for labels, state and expansion.
It maps displayed input through `SourceRow`; disclosure hit tests retain displayed geometry.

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
MC Retro sets these overrides to white; Norton keeps its white popup labels
with a black open-bar title; Classic sets the popup shortcut colour; Default,
Light and MC leave them unset.
Customize by copying a built-in or using keyed palette literals.

`Palette.ContextMenu*` colour a right-click menu: `ContextMenu.MarkContext`,
called after `Show` (which clears it), draws that menu and its submenus in
`StyleContextMenu*` instead of `StylePopupMenu*`; unset roles fall back to the
popup ones. DataGrid marks its own cell and gutter menus.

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
At H=3, only parent chrome fits: DataGrid normalizes keyboard focus to it and
allows only plain Enter, without moving the remembered data cursor. Open menus
and value viewers take priority; dismissal does not establish parent focus.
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
leaves the grid. Unset roles inherit the live `GridRowAlt`.
`GridInactiveSelectionText` is that selection's text (`TextHighlight` when
unset); only Norton differs, in bright cyan. MC Retro retains
its darker shade for both highlights while ordinary grid rows share `PanelBg`.
Text selection and focused grid selection keep their existing styles.
`EditorPairBg`/`EditorPairText` mark the tokens a host's `SetPairFinder` pairs
with the caret; an unset ground swaps `EditorBg` and `Text`. Selection and
search hits draw over them.

Dialog sub-roles let a theme recolour one kind of dialog surface without
touching the rest: `DialogTitleBg` (title chip), `Container*` (a
`ModalDialog.SetContainer` dialog's twins of the dialog, field, list and tab
roles, swapped in by `dialogs.Stack` when no dialog lies beneath it: Norton's
cyan dialog that hosts grey ones), `AlertDialog*` (an
`AlertDialog`'s ground, text and title), `TextDialog*` (a `TextDialog`'s ground,
text, headings, frame and title chip), `DialogSectionText`, `InputInactive*`
(unfocused fields), `TreeCaption*` (tree title chip), `Completion*` (the
editor's completion popup), `DialogButtonDisabledText` (a disabled button in
`ModalDialog`'s own button row or a `ButtonStyleModal` group; `TextDisabled`
when unset) and
`PropertyPane*` (a `propsheet.Form` set with
`SetPane(true)`: its ground, Static/Note/Section rows and scroll track; other
rows and the focused row keep the dialog styles). Every built-in pins each to
the colours it drew before the role existed; unset roles fall back to the
dialog/panel ones. Norton and Classic are the palettes that differ.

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
`DrawSince(…, start)`, redrawn from the host's clock. All frames of a Spinner
share one display width, or a narrower frame leaves the previous one's tail
(`TestSpinnerFramesAreUniformWidth`). `go run ./examples/spindemo`
shows them all.
**Optional capability interfaces.** `layout.Panel` requires only `SetBounds`,
`Draw`, `HandleKey`, `HandleMouse`, `Title`. `layout.Activatable`
(`SetActive(bool)`) follows selection in unframed managers and workspace focus
in framed managers; `layout.Disposable` (`Close()`) is called by the host before
`RemovePanel` for panels owning a read or connection. `layout.LayeredPanel`
(`DrawContent`/`DrawOverlay`) lets frame composition finish before floating
overlays; its ordinary `Draw` still renders both phases for standalone callers.
**Row data behind an interface.** `controls.DataGrid` takes a `RowSource`
(`Len()`, `Row(i)`); `SetData` wraps it with a `SliceRowSource`. Optional source
interfaces mark group/marked rows, SQL NULL cells and display prefixes.
Sorting is explicit: native `SetView`, or a host-supplied order. The grid never
infers NULL from text. See `ARCHITECTURE.md` § DataGrid sources.

`DataGrid.SetCellTooltips(true)` opts into hover previews for clipped data cells,
limited to 400 characters and six wrapped lines. Hints draw through `DrawOverlay`
without taking focus or input; full values remain available through Show Value.

An optional `CellTooltipSource` supplies explanatory hints even when a value
fits; an empty hint retains the clipped-text fallback. `DataGrid.ShowText`
opens the same read-only, copyable viewer for host-supplied text without
changing the selected cell or its data.
`CanShowCellTooltip` can suppress hints for individual cells without disabling
the grid's other hints.
A new source hides the hint, so a host refreshing on a timer asks
`CellTooltipShown` and holds its rows meanwhile.

`DataGrid.SetRowSelect(true)` highlights and copies whole rows on a read-only
cell-cursor grid while keeping its menu, Show Value on the clicked cell included.
`OnSelectedRowClick` reports a click on the row already selected, for a host
whose selection is a switch; on the release, since the press may start a drag.

`DataGrid.SetView` refreshes in place: a cursor in view is followed to its row's
new position, one the user scrolled away from is not scrolled back to.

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
row kind never touches `Form`. **A PropertySheet row that draws a control also implements
`ReadOnlyDrawer`**: under `Form.SetReadOnly`, a row still drawing `[value]` or
`[ ]` looks like a field refusing input. **A read-only form still lets its
`Browsable` rows (grids) take focus and clicks** — they go browse-only
(`DataGrid.SetBrowseOnly`: select, scroll, copy, never `OnActivateCell`), so
detail rows that follow a selection stay readable; the form is never `Dirty()`.
Ordinary Forms borrow native widgets through `FieldRow`, including widgets
that report a multiline Height.
The adapter preserves widget values, callbacks, clipboard identity and hit
testing; Form supplies immediate native focus, row scrolling and capture.
When its bounds change, a focused Form reveals its current row; unchanged
bounds leave wheel scrolling alone. Hosts do not repeat this resize handling.
`Form.Reset` releases all retained rows and clears interaction state for a new
showing without replacing rows, values, callbacks or configuration.
`Form.SetRows` instead replaces rows, retaining borrowed field identity when
present, otherwise positional focus, scroll and configuration.
Removed positions clamp even while unfocused. It releases old
rows and retires a held gesture until release. Call Reset first for a different
record identity. StaticRow implements read-only ClipboardTarget and
ClipboardCopySource, so a standalone focused Form can copy the full field value,
including an empty value, without pretending to have a text selection.
Passive content retains an inert left press until release, and an open overlay blocks
click-through even when its native handler declines a button.
Native row adapters forward focus and releases even while offscreen or gated.
A Reset from a mouse callback retires that press until physical release.
Reset also invalidates the enclosing dispatch regardless of mouse button.
PropertySheet grants Form focus before dispatching a press into it, so a first
click opens its native popup instead of immediately blurring it.
Field drawing is clipped, while overlays retain their separate drawing pass.
Use property rows for PropertySheet dirty tracking and read-only value presentation;
FieldRow deliberately supplies neither.
`Columns` hosts actual persistent child Forms, not drawing callbacks.
Fixed and flexible widths share space; columns stack below their combined
minimum width. Each Form owns its scrolling, field eligibility and overlays.
Column minimum heights preserve non-shrinkable controls before outer scrolling.
Below that physical minimum, the selected stacked column receives the viewport.
Keep borrowed FieldRows across conditional declarations to retain requested widths.
FocusField and FocusedField address the actual widget through nested columns.
A fresh left press establishes child focus before dispatch.
`FieldsRow` borrows several such fields on one line after a label column (a
criterion's operator DropDown and value InputField). It is one Form stop with
its own field index: keys a field declines walk the row's enabled fields, then
fall to the Form, which enters a `core.FocusEntrant` row at its first field
going forward and its last going back, so the stops read as one flat ring. A
press focuses the field under it before forwarding (focusing after would blur
the DropDown it opened) and stays with that field until release; a
right-click's clipboard focus (`core.ClipboardFocuser`, which Form.FocusCopyableAt
defers to) picks the text field under it.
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
