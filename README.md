# tuikit

Widgets, dialogs, layout and charts for terminal applications on
[tcell](https://github.com/gdamore/tcell) v3: an editor, a data grid, a tree,
menus, toolbars, modal dialogs (file dialog included), a multi-page property
sheet and terminal charts. It knows no application domain and no language.
Extracted from [goSSMS](https://github.com/radix29/gossms), its first user.

```sh
go get github.com/radix29/tuikit
```

Go 1.27+. Dependencies: tcell v3, clipperhouse/displaywidth and gokit's
`slicex` and `textenc` — nothing else (`TestTuikitImportsOnlyItsDeclaredDependencies`).
`ARCHITECTURE.md` has the long-form *why*: the mouse-gesture protocol, the
dialog stack, and the rules that each came from a shipped bug.

## Package map

File-level detail: `ARCHITECTURE.md` § File map.

| Package | Purpose |
|---|---|
| `theme` | Colour palette (Default, Light, Classic, MC, MCRetro, Norton), `tcell.Style` helpers and `RaisedStyle` |
| `core` | `Rect`, drawing primitives, display-width helpers, viewport/scroll, control interfaces, `FocusGroup`, `Buffer`, gesture/drag/click helpers, key `Chord`s |
| `widgets` | `InputField`, `DropDown`/`RadioBox` with [typed bindings](ARCHITECTURE.md#dialog-dropdown-bindings), `CheckBox`, `Button`/`ButtonGroup`, `Spinner`, passive `StateRegion`, `PassiveTable`/`FactList` [readouts](ARCHITECTURE.md#widgets-and-grids), progress bar |
| `layout` | `Panel`, `PanelManager` (tabs), `Splitter`, title bar, `TitleFrame` (optional title row or host header + clipped body) |
| `containers` | [ReportRegions](ARCHITECTURE.md#borrowed-report-regions): borrowed sectional reports; `GridDetailView`: real toolbar/grid/readout/splitter children; `Panes`: multi-child/splitter input composition; cached passive `InfoPane`; controlled `ChoiceSelector`/`ChoicePicker`, live/staged `ChecklistSelector`; measured `ChartSections` |
| `dialogs` | `ModalDialog`, `Stack`, Alert/Confirm/Prompt/Progress/List/Log/Text/FindReplace, `FileDialog` |
| `controls` | `MenuBar`, `ContextMenu`, `Toolbar`, `ToolRow`, `TabBar`, `TabGroup`, `GridTabs`, `HeaderBar`, `TreeView`/`TreeModel`, `HierarchyProjection`, `GridGroupBinding`, `DataGrid`, `ListBox` |
| `controls/editor` | Text editor: search, undo, block selection, completion, XML/JSON highlighters |
| `charts` | Terminal charts (history, bar, stacked, KPI), titled `Panel` composition, cached `ChartCanvas` with viewport/input and readout hooks |
| `clipboard` | System clipboard (native, Win32, OSC 52) and paste handling |
| `loop` | Async plumbing: `Poster`, `Latest`, `RunLatest`, `Runner`, `Tasks`; the `EventLoop` that drains, dispatches and draws |
| `propsheet` | Multi-page `PropertySheet`, single-page `FormDialog`, reusable `Form` rows, typed `FilterGrid`, grid/detail bindings and `StatusAction` button feedback |
| `tuikittest` | Test kit for `_test` files only |
| `examples/` | Runnable programs (`spindemo`) |

## Dependency direction

One-way; nothing imports upward, nothing imports an application. Each package
imports `core` and `theme` (`core` only `theme`, `theme` only `tcell`), plus:

```
widgets          —
charts           —
controls/editor  —
controls         → controls/editor
layout           —
containers       → controls, layout, widgets, charts
dialogs          → widgets, controls/editor, loop
propsheet        → dialogs, controls, controls/editor, widgets
clipboard        imports no tuikit package, not even core/theme (tcell only)
loop             imports no tuikit package, not even core/theme (tcell only)
examples/*       → whatever they demonstrate; nothing imports them
```

- `clipboard` and `loop` are host plumbing outside the widget graph: widgets
  hand text over through `core.ClipboardTarget`, and none posts or spawns a
  goroutine. `dialogs` uses `loop` only via `ProgressDialog.Run`'s arguments.
- No language lives here: a host's language plugs into `Editor` hooks
  (`LineStateAt`, `SetIndentRule`, `SetWordStart`, `SetCompletionTrigger`,
  `SetLineComment`, `SetPairFinder`, `SetUnderliner`,
  `SetTabExpansion`, `SetMarkInvisibles`).

## Design principles

One line each; the detail is in `ARCHITECTURE.md` § Design-principle detail.

- **No upward calls.** Controls talk outward via callbacks (`OnExpand`, `OnSelect`, `OnClick`, `OnConfirm`, …).
- **Geometry via `core.Rect`**, set with `SetBounds`; containers compute child rects. Leaf inputs take `SetBounds(x, y)`; `MenuBar`/`Toolbar` take `(x, y, w)`.
  Use `MenuBar.SetToolbar` for a [shared menu row](ARCHITECTURE.md#shared-menu-row); place, draw and route only the MenuBar.
- **Self-contained state**, read through getters; a host never pushes into private fields.
- **Animation is a function of elapsed time** (`widgets.Spinner.Frame(elapsed)`), not a timer; all frames share one width.
- **One control contract**, small interfaces in `core/control.go` (`Focusable`, `Enabler`, `Bounded`, `KeyHandler`, `MouseHandler`, `Overlay`, `ClipboardTarget`); hosts type-assert instead of switching on widget types. `OnChange` fires on user edits only, never from setters.
- **Optional capabilities** (`layout.Activatable`, `Disposable`, `LayeredPanel`) keep `layout.Panel` minimal.
- **Row data behind an interface**: `DataGrid` takes a `RowSource`; sorting, NULLs and tooltips come from optional source interfaces.
- **Display width, not bytes or runes**: `core.DisplayWidth`, and `core/runecol.go` for rune-indexed text, by grapheme cluster.
- **Async state as data**: `propsheet.PropertySheet` never spawns a goroutine; the host answers `OnLoadPage(page, seq)` on the UI goroutine, stale `seq` ignored.
- **Overlays draw last and get first refusal of input** (`core.Overlay`: `DrawOverlay`, `OverlayActive`).
- **Theming is global but swappable**: read `theme.Active()`, reskin with `theme.SetPalette`.
- **Package-level settings belong to the UI goroutine**, set before the first Draw: `theme.SetPalette`, `editor.SetDefaultIndentWidth`, `propsheet.ApplyingSpinner`, and the translatable `controls.Strings`, `dialogs.Strings`, `propsheet.Strings`.

## Using it

`widgets.StateRegion` presents host-owned status snapshots with wrapping,
clipping, severity and optional elapsed/spinner output. It owns no timer or
operation. Supply `StateOptions.State` directly or use `Frame` for live snapshots.
`controls.HeaderBar.RightContent` measures and places a passive child
without overlapping its title, caption or action.
`propsheet.FormDialog` can reserve wrapped status rows or temporarily host
a running task's percentage progress.

Resolve Copy with `core.ClipboardCopyText(target)` and menu availability with
`core.ClipboardCanCopy(target)`. DataGrid supplies `core.ClipboardCopySource`
without changing its existing viewer-only clipboard methods.
Form's focused StaticRow also copies its full value, including an empty value,
without claiming a text selection or permitting edits.

GridTabs can mix owned grids with actual borrowed `GridTab.Content` children,
such as Forms. `Form.SetRows` replaces data while retaining positional focus,
scroll and configuration, and retires the previous rows' input ([contracts](ARCHITECTURE.md)).

The host defines its domain types, wires controls with callbacks, embeds
`dialogs.ModalDialog` in its dialogs, implements `layout.Panel` for its panes,
and owns the event loop and the one UI goroutine (`ARCHITECTURE.md` §
Threading). A tree is a `controls.TreeView` over `[]controls.TreeNode`, or a
`controls.TreeModel` for lazy loading.

`ChartSections` stacks chart groups and returns their actual plot hits;
`ChartSection.NarrowPanel` selects the readable fallback without reordering wide rows;
[`ChartSidePanel` and snapshot panels](ARCHITECTURE.md#borrowed-report-regions) handle compact side plots and proportional bars.

A dialog embeds `dialogs.ModalDialog`:

```go
type MyDialog struct{ dialogs.ModalDialog }

func NewMyDialog() *MyDialog {
    d := &MyDialog{}
    d.InitModal("My Dialog", 50, 12) // no screen: the Stack gives it one
    return d
}

func (d *MyDialog) Draw(s tcell.Screen) {
    if !d.Visible() { return }
    d.DrawBase(s) // overlay + box + title
    // ...draw inside d.InnerRect()...
    d.DrawSeparator(s)
    d.DrawButtons(s, []string{"OK", "Cancel"}, activeIdx)
}

func (d *MyDialog) HandleMouse(ev *tcell.EventMouse) bool {
    if !d.Visible() { return false }
    if d.ConsumeOutsideClick(ev) { return true } // focus trap
    if i := d.ButtonClicked(ev, []string{"OK", "Cancel"}); i >= 0 { /* button i */ }
    return true
}
```

Give a `dialogs.Stack` the screen once (`SetScreen`), register each dialog
(`dialogs.Lazy` builds on first use), then call `Sync`, `Draw`, `Relayout`,
`HandleKey`/`HandleMouse` and `ClipboardTarget`. Draw dialogs on a
`core.ClipScreen` (`Stack.Draw` does) or small terminals overflow. `FileDialog`
reaches disk only through its `FileSystem` interface, so a host can point it
at another machine. Dialogs with a text field follow `ARCHITECTURE.md` §
dialogs.FieldGesture.

`TabBar` is strip-only; `TabGroup` hosts arbitrary page controls, and
`GridTabs` composes owned DataGrids with their optional native sorting/keyed refresh.
Usage and input/reset contracts: [Tabbed children](ARCHITECTURE.md#tabbed-children).

`ToolRow` owns placed-cell keyboard focus, cursor and overflow activation.
Set its `Menu`, then use `Focus` and `HandleKey` with the existing layout/draw API.
Use `LayoutCompact` for coordinated `Shorts` fitting before overflow; supplied
labels and alternatives remain intact for later resizing.
Number fields preserve blank-slot and uniform positions even with a visible cap.

`core.FocusGroup` binds nonmodal child traversal, focus, overlays and clipboard;
binding and boundary policy: [Nonmodal child focus](ARCHITECTURE.md#nonmodal-child-focus).

## Adding a control

1. Pick the package: leaf input → `widgets`; layout → `layout`; modal → `dialogs`; stateful/scrolling → `controls`.
2. Depend only on `core` and `theme`. A new package or edge goes in § Dependency direction and `tuikitLayers` (`core/imports_test.go`).
3. Expose `SetBounds`, `Bounds`, `Draw`, `HandleKey`, `HandleMouse`, `Focus`/`Focused`; add it to its package's `control_test.go`.
4. If it can be disabled: `SetEnabled`/`Enabled` with `InputField`'s contract — greyed **and** refuses input, keeps its focus slot, own setters still work.
5. Never import an application package.

## Versioning and development

`CHANGELOG.md` is the history and migration guide; `RELEASE.md` is the current
release. Before v1.0 a minor release may break the API.

`go build ./... && go vet ./... && go test ./...`; `staticcheck ./...` stays
clean (`deadcode` lists exported API a library keeps, so it is not a cleanup
list). goSSMS builds against a sibling checkout, so drive a change in its
built binary before calling it done.

## Co-Author

[Jovan Popovic](https://www.linkedin.com/in/jovan-popovic/) is co-author of
this library, alongside goSSMS and its sibling libraries.
