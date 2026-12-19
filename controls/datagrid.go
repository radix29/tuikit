package controls

import (
	"fmt"
	"slices"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
)

// ---------------------------------------------------------------------------
// RowSource
// ---------------------------------------------------------------------------

// RowSource supplies the grid's rows. SetData wraps a materialized [][]string;
// a paged or streaming result implements this and uses SetSource.
type RowSource interface {
	// Len returns the number of rows.
	Len() int
	// Row returns row i's cells. i is always in [0, Len()).
	Row(i int) []string
}

// SliceRowSource adapts a plain [][]string to RowSource.
type SliceRowSource [][]string

func (s SliceRowSource) Len() int           { return len(s) }
func (s SliceRowSource) Row(i int) []string { return s[i] }

// RowKind says how the grid draws one row.
type RowKind int

const (
	// RowNormal is an ordinary row of cells.
	RowNormal RowKind = iota
	// RowGroup is a group header, in the header style: its first cell is a label
	// drawn from the grid's left edge whatever the horizontal scroll, spilling
	// across the empty cells to its right and clipped at the first non-empty one on
	// screen; later cells (a host's aggregates) draw as an ordinary row's, scrolled
	// with their columns. The label is left out of column-width sampling (a label
	// sized to the row would widen the first column to the cap); the other cells are
	// sampled like any. The row is highlighted whole when selected. What
	// expanding or collapsing it does is the host's: it rebuilds its rows.
	RowGroup
	// RowMarked is an ordinary row the host has marked (a bookmark), drawn
	// in the warning colour.
	RowMarked
)

// RowKindSource is an optional RowSource capability: a source implementing
// it sets rows apart as group headers or marked rows. A source without it is
// all RowNormal.
type RowKindSource interface {
	RowKind(i int) RowKind
}

// NullSource is an optional RowSource capability: a source implementing it marks
// the cells that hold a SQL NULL, which the grid draws dimmed and whose Show
// Value it keeps from OnShowValue. Without it a source has no NULLs, whatever
// its text says (a cell reading "NULL" may be the string 'NULL').
type NullSource interface {
	IsNull(row, col int) bool
}

// CellPrefixSource optionally decorates ordinary data cells at draw/measure
// time. Row, copying, Show Value and numeric classification retain raw text.
// A changed prefix requires RefreshColumnWidths, like changed row content.
type CellPrefixSource interface {
	CellPrefix(row, col int) string
}

// CellEmphasisSource marks important ordinary data cells independently of selection.
// Only their foreground changes; selection, NULL and marked-row styles take priority.
type CellEmphasisSource interface {
	CellEmphasis(row, col int) bool
}

// CellForegroundSource optionally overrides ordinary unselected data-cell text.
// tcell.ColorDefault keeps the row foreground; emphasis, NULL and selection take priority.
type CellForegroundSource interface {
	CellForeground(row, col int) tcell.Color
}

// colWidthSampleRows caps how many rows computeColWidths inspects, so sizing
// columns never scans a million-row source.
const colWidthSampleRows = 200

// defaultMaxCellWidth caps the width a column is *given* unless SetMaxCellWidth
// overrides it (only the query-results grid does, from the Options dialog's
// "max default cell length"). A separator drag may still widen a column past
// it.
const defaultMaxCellWidth = 40

// minResizeWidth is the narrowest a column can be dragged to: a padding column
// each side of the text plus the separator.
const minResizeWidth = 4

// ---------------------------------------------------------------------------
// DataGrid
// ---------------------------------------------------------------------------

// DataGrid renders a scrollable, column-aligned tabular dataset.
type DataGrid struct {
	rect    core.Rect
	columns []string
	// colKeys is each column's identity as a keyed setter gave it (see
	// SetSourcePreservingViewKeyed), nil when the columns are known by header
	// text alone. Cleared with the columns it describes (resetView).
	colKeys   []string
	rows      RowSource
	colWidths []int
	// naturalWidths is each column's measured width before the clamp, overrides
	// and fill — computeColWidths's sampling, kept so reapplyColWidths can
	// redo the rest without rescanning rows.
	naturalWidths []int

	// widthsDirty defers a RefreshColumnWidths request to the next Draw.
	widthsDirty bool

	// errorMode is set by SetError and cleared by SetSource: the one error
	// column spans the rect instead of being sized from its content, so
	// computeColWidths must not clamp it back to defaultMaxCellWidth on the
	// next resize.
	errorMode bool

	selRow    int
	scrollRow int
	scrollCol int

	// revealPending is a SetSelectedRow/SetSelectedCell made while the grid
	// had no data rows to show (before its first SetBounds, as a property
	// page builds its form): it could not scroll then, so the first SetBounds
	// with room scrolls the selection into view. Without it a sheet opened on
	// row 240 of 400 showed the top rows, the selection off-screen. An
	// explicit SetScroll drops it; after SetData it reveals row 0, a no-op.
	revealPending bool

	status string
	active bool

	// statusStyle, when set, overrides the status bar's default
	// GridHeader/TextDim look — the query-results grid's yellow bar. A func,
	// called at draw time, so the bar follows a live theme switch.
	statusStyle func() tcell.Style

	// cellCursor is opt-in. Disabled (the default), Left/Right scroll wide
	// grids horizontally and whole rows highlight; enabled, they move selCol
	// and Draw highlights that one cell — property-sheet toggle grids
	// (permission Grant/Deny, role-membership checkboxes) use it.
	cellCursor bool
	selCol     int

	// selAnchorRow/selAnchorCol mark the fixed corner of a block selection,
	// selRow/selCol the moving one. blockSelecting is set by Shift+Arrow or a
	// drag, cleared by a plain arrow or a fresh non-Shift click. Cell-cursor
	// mode only, and only on a read-only grid (OnActivateCell == nil), so an
	// editable toggle grid's click-drag keeps painting the cells it crosses.
	blockSelecting             bool
	selAnchorRow, selAnchorCol int

	// markLo..markHi and markFlips are the discontiguous selection Ctrl+click
	// builds — the rows picked out one at a time, which no anchor/cursor
	// rectangle can describe. A row is marked when it is inside the inclusive
	// base run markLo..markHi (empty when markLo > markHi) XOR in markFlips. The
	// base run is the selection the first Ctrl+click folded in; storing it as a
	// run, not as a set of its rows, keeps that click O(1) after a Shift-select
	// of a million-row result, where a set cost a ~300 ms stall and ~80 MB.
	// marking says the grid is in that mode, and is not the same as "some row
	// is marked": a Ctrl+click that unpicks the last row leaves an empty
	// selection, which is a selection of nothing rather than a fall back to the
	// cursor's row. Cleared by anything that is not a Ctrl+click, as a file
	// manager's list does — a plain or Shift+click, an arrow key, a new row set.
	markLo, markHi int
	markFlips      map[int]struct{}
	marking        bool

	// gesture is the zone the held Button1 press began in (see gridZone). Every
	// event until the release goes to that zone, wherever the pointer drifts:
	// with one latch per zone, each branch tested only some of the others, and a
	// cell-selection drag crossing a separator resized the column, reaching the
	// right edge grabbed the scrollbar, and crossing a sortable header re-sorted.
	gesture core.Gesture[gridZone]
	// Cancellation in a callback must also retire the rest of that dispatch.
	mouseGeneration uint64
	// Parent presses survive source resets until the physical release.
	parentPress  core.Gesture[gridZone]
	parentLayout bool
	// A data press reset by SetData is not fresh on new rows or parent chrome.
	parentMousePress core.PressLatch
	// The host sees one grid overlay; protect transitions between its children.
	overlayPress core.OverlayGuard[[2]bool]
	parentClicks core.ClickTracker[int]
	// Explicit focus only; empty-source focus is derived in parentRowFocused.
	parentFocused bool

	// resizeCol/StartX/StartW record a gridResize gesture's grab point and the
	// width there, so each motion resolves against the original grab instead of
	// accumulating.
	resizeCol    int
	resizeStartX int
	resizeStartW int

	// sepClicks pairs presses on one column's separator into the
	// default-width-restoring double-click.
	sepClicks core.ClickTracker[int]

	// toggleRow/toggleCol record the last cell a toggle grid's click-drag
	// activated, so tcell's Button1 resends at the same cell don't re-fire
	// OnActivateCell. A drag onto another cell still activates it.
	toggleRow, toggleCol int

	// showRowNumbers prepends a non-selectable, unlabelled row-number column —
	// used by the query-results grid.
	showRowNumbers bool

	showLeadingSeparator  bool
	hideTrailingSeparator bool
	frameLeft, frameRight bool // see SetFrameEdges
	frameBottom           bool // see SetFrameBottom

	// maxCellWidth overrides defaultMaxCellWidth for computeColWidths's upper
	// clamp; 0 means "use the default".
	maxCellWidth int

	// aligns is each column's SetColumnAlignments alignment; a column past its
	// end is AlignLeft. Cleared with the columns it describes (resetView).
	aligns []ColumnAlign

	// autoAlign is SetAutoAlign's classifier, kept across row sets like
	// maxCellWidth; autoAligns is what computeColWidths last derived with it,
	// used for every column while aligns is nil.
	autoAlign  func(columns []string) func(cell string) CellClass
	autoAligns []ColumnAlign

	// colWidthOverride holds each column's dragged width, or 0 for the computed
	// default. It survives computeColWidths, so a resized column keeps its
	// width across a bounds change or a backfill's RefreshColumnWidths, and
	// bypasses maxCellWidthOrDefault, which caps only the width a column is
	// *given*.
	colWidthOverride []int

	// fillLastColumn stretches the last column past its content width (and past
	// maxCellWidthOrDefault) to consume the rect's remaining width.
	fillLastColumn bool

	// ctxMenu is the right-click "Show Value" menu — offered on any cell whose
	// grid doesn't define OnActivateCell, never on an editable one.
	ctxMenu ContextMenu

	// viewer is the "full cell content" popup opened by ctxMenu's "Show Value"
	// (or ShowValue) when the host's OnShowValue doesn't claim the value.
	viewer  ValueViewer
	cellTip gridCellTooltip

	// sortCol and sortDesc are the header's indicator, independent of the
	// optional native SetView order so externally managed sorting still works.
	sortCol  int
	sortDesc bool

	baseRows    RowSource
	rowKey      func(int) any
	sortable    bool
	order       GridSort
	perm        []int
	pendingSort *GridSort

	// rowClicks pairs fresh presses on one data row for OnRowDoubleClick; a new
	// row set resets it.
	rowClicks core.ClickTracker[int]

	// browseOnly makes an editable grid behave as a read-only one for the
	// moment: OnActivateCell is never called, and the grid gets the read-only
	// grid's block selection and Copy / Show Value menu instead. See
	// SetBrowseOnly.
	browseOnly bool

	// OnSelectRow fires whenever the selected row changes (keyboard or click).
	// OnActivateCell fires on Enter/Space, or a cell click, while cell-cursor
	// mode is enabled. Leave it nil for a read-only grid — right-click then
	// offers the built-in content viewer instead.
	OnSelectRow    func(row int)
	OnActivateCell func(row, col int)

	// OnRowDoubleClick fires on a plain (unmodified) double-click on a data row of a
	// read-only grid, after the first press has selected it: the mouse spelling of
	// a host's Enter, which the host handles itself because Enter on a read-only
	// grid is otherwise unbound. Never on an editable grid, where each click already
	// activates a cell, nor on an error grid.
	OnRowDoubleClick func(row int)

	// OnCopyRequest receives clipboard-ready text from the menu's "Copy", "Copy
	// All" and "Copy All with Headers". controls may not reach the OS
	// clipboard, so the host wires it; nil hides those items.
	OnCopyRequest func(text string)

	// OnShowValue gets first refusal of "Show Value", handed the cell's column
	// index, name and full text; true means the host displayed it and the
	// built-in popup stays closed, false or nil opens the popup. A NULL cell
	// (NullSource) never reaches it. The index
	// disambiguates duplicate column names, e.g. for a host that looks up the
	// column's declared type to open an XML cell in an editor of its own.
	OnShowValue func(col int, column, value string) bool

	// CanShowCellTooltip gates both explanatory and clipped-cell hints. Nil permits them.
	CanShowCellTooltip func(row, col int) bool

	// OnMenuItems contributes the host's own entries to the cell context menu,
	// appended below a divider after the built-in Copy / Show Value ones. It is
	// asked each time the menu opens, so an item can be built from — and gated
	// on — whatever the selection is at that moment. A grid the host has given
	// no actions leaves it nil. SetView's native sort actions are built in.
	OnMenuItems func() []MenuItem

	// OnGridMenuItems contributes the host's whole-grid entries (an Export
	// cascade, say) to the menu a right-click on the row-number gutter's
	// header cell opens, below a divider after Copy All / Copy All with
	// Headers. Asked each time the menu opens, like OnMenuItems; ignored while
	// the grid is browse-only.
	OnGridMenuItems func() []MenuItem

	// OnHeaderClick fires once per Button1 press on a column's header cell (not
	// its separator, which resizes the column), handed the column index. It
	// overrides native SetView sorting; nil sorts only a sortable native view.
	OnHeaderClick func(col int)
	// OnSortRequest replaces user-requested text sorting with a host's custom sort.
	// It runs on the UI goroutine; an asynchronous host posts ApplySort back
	// there after checking that its source and request are still current.
	// Use SetSortedView to reinstall a host-computed order after data changes.
	OnSortRequest func(column int, descending bool)
	// OnSortChanged reports native text-sort user changes, not SetSort/ApplySort
	// or requests delegated to OnSortRequest.
	OnSortChanged func(GridSort)
	// CanSort gates user changes to a native order without discarding its rows.
	// Nil permits sorting. SetSort still restores programmatic orders.
	CanSort func() bool
	// OnSourceChanging lets a container retire captured input before any
	// source/error setter mutates rows. It is not a data-loading callback.
	OnSourceChanging func()
	// OnParentClick enables the palette's optional parent row. Only its first
	// cell activates on double-click, or Enter while the parent row is focused.
	// The row is not part of the source or data selection.
	OnParentClick func()
	// CanNavigateParent gates the action, not the display. Nil permits it.
	CanNavigateParent func() bool
}

// NewDataGrid creates a DataGrid.
func NewDataGrid() *DataGrid {
	return new(DataGrid{status: Strings.Ready, rows: SliceRowSource(nil), sortCol: -1})
}

// SetBrowseOnly lets the grid be looked at but not edited: navigation,
// selection, OnSelectRow, Copy and Show Value still work, but Enter, Space and a
// cell click no longer reach OnActivateCell, and the host's OnMenuItems entries
// are left off the menu (the grid can't tell which of them edit). Paste and Cut
// never edit a grid. A property page gated read-only uses it (propsheet.GridRow)
// so its grids can be browsed while the page can never become dirty.
func (g *DataGrid) SetBrowseOnly(v bool) {
	g.browseOnly = v
	g.gesture.Cancel()
}

// BrowseOnly reports whether SetBrowseOnly is in force.
func (g *DataGrid) BrowseOnly() bool { return g.browseOnly }

// editable reports whether the grid's cells can be activated now: it has an
// OnActivateCell and is not browse-only. Every path choosing between editing and
// selecting a cell asks this, never OnActivateCell directly, so the browse-only
// gate has one place to hold.
func (g *DataGrid) editable() bool { return g.OnActivateCell != nil && !g.browseOnly }

// SetBounds positions the grid and recomputes column widths, so a fillLastColumn
// grid's last column tracks the new width. Content-based widths don't depend on
// rect.W, so every other grid gets the same ones back.
//
// An unchanged rect returns at once: hosts lay out every frame, and the
// recompute rescans up to colWidthSampleRows rows (through a RowSource that may
// build each one) for the same answer. Content changed in place reaches the
// widths through RefreshColumnWidths, never a relayout.
//
// A real change re-clamps the scroll as SetScroll does: a view grown taller
// after End kept its old top row and drew blank rows under the last one.
func (g *DataGrid) SetBounds(x, y, w, h int) {
	r := core.Rect{X: x, Y: y, W: w, H: h}
	if r == g.rect {
		return
	}
	g.ClearCellTooltip()
	g.rect = r
	g.computeColWidths()
	reveal := g.revealPending
	g.SetScroll(g.scrollRow, g.scrollCol)
	if reveal {
		g.revealPending = g.dataRows() == 0
		g.ensureVisible(g.dataRows())
	}
}

// Bounds is the rectangle SetBounds last placed the grid at — what a
// container that splits its area between the grid and something else needs
// to know where the split actually landed.
func (g *DataGrid) Bounds() core.Rect { return g.rect }

// dataRows is how many data rows the viewport shows: the rect less the header,
// its separator and the status row, and 0 for a rect under three rows. It was
// once negative there, and PgDn on a one-row grid paged by -2: selRow went to
// -2, the next ensureVisible on a grown grid copied it into scrollRow, and Draw
// reached rows.Row(-1). Callers still treat 0 as "no rows visible".
func (g *DataGrid) dataRows() int { return max(0, g.rect.H-3) }

// drawn reports whether Draw paints the grid at all: under three rows (header,
// separator, status) it leaves blank panel, and HandleMouse must then find no
// header, gutter or row to act on — a height-2 grid once sorted on a click on
// the header it had not drawn.
func (g *DataGrid) drawn() bool { return g.rect.W > 0 && g.rect.H >= 3 }

// showsVScrollbar reports whether Draw paints the vertical scrollbar, which
// overdraws the rightmost column: hScrollbar must agree, or a scroll that fits
// the last column into the full width still hides its right edge.
// A one-cell track cannot represent an absolute scroll position.
func (g *DataGrid) showsVScrollbar() bool {
	dataH := g.dataRows()
	return g.rect.W > 0 && dataH > 1 && g.rows.Len() > dataH
}

// SetData populates the grid from a fully materialized slice of rows — a thin
// wrapper over SetSource for callers with no custom RowSource.
func (g *DataGrid) SetData(columns []string, rows [][]string) {
	g.SetSource(columns, SliceRowSource(rows))
}

// SetSource populates the grid from any RowSource, e.g. a paged or streamed
// result that doesn't hold every row in memory at once.
func (g *DataGrid) SetSource(columns []string, rows RowSource) {
	g.resetView(columns, rows, false)
	g.status = fmt.Sprintf(Strings.Rows, rows.Len())
}

// resetView installs a new row set and forgets everything the view held about
// the old one — SetSource's and SetError's shared reset.
func (g *DataGrid) resetView(columns []string, rows RowSource, errorMode bool) {
	g.mouseGeneration++
	if g.OnSourceChanging != nil {
		g.OnSourceChanging()
	}
	g.DismissOverlay()
	g.baseRows, g.rowKey, g.sortable, g.perm = nil, nil, false, nil
	g.pendingSort = nil
	g.columns = columns
	g.colKeys = nil
	g.rows = rows
	g.errorMode = errorMode
	g.selRow, g.selCol, g.scrollRow, g.scrollCol = 0, 0, 0, 0
	g.blockSelecting = false
	// A press on the old set's row 3 and one on the new set's are not a double-click,
	// and a drag in progress refers to the old rows and columns.
	g.gesture.Cancel()
	g.rowClicks.Reset()
	g.parentClicks.Reset()
	g.parentFocused = false
	// The indicator names a column of the old set; a host that sorted re-sets it.
	g.sortCol, g.sortDesc = -1, false
	// Alignments, like the indicator, describe the old set's columns.
	g.aligns = nil
	// Row indices from the old set name different objects in this one.
	g.ClearMarkedRows()
	// The dragged widths belong to the old columns; this result set's column 2
	// is unrelated to the last one's.
	g.colWidthOverride = nil
	g.computeColWidths()
}

// SetDataPreservingView is SetData for a change that leaves the row set alone (a
// cell toggled, an edit reverted) where the grid must not jump under the user:
// cell cursor, scroll position and dragged column widths go back where they
// were. SetData discards all three, right only for a fresh result set.
//
// The order is load-bearing. Widths first, because ensureVisibleCol picks the
// horizontal offset by walking colWidths and would otherwise walk the recomputed
// defaults. Scroll before the selection, because SetSelectedCell ends in
// ensureVisible: from the restored scroll it has nothing to do, from the zero
// SetSource left behind it drags the selected row to the viewport edge.
func (g *DataGrid) SetDataPreservingView(columns []string, rows [][]string) {
	g.SetSourcePreservingView(columns, SliceRowSource(rows))
}

// SetSourcePreservingView is SetDataPreservingView for a RowSource — a live
// view whose rows grow in place and whose column set changes as new ones
// appear.
//
// Column state follows its column by header text, not its index: a column
// inserted or removed ahead of a dragged width, an alignment, the sort
// indicator or the cursor leaves each on the column it was on. A column that
// is gone takes its state with it, and the cursor moves to the nearest
// surviving column to its left. A duplicated header pairs its n-th occurrence
// with the n-th. Rows keep their indices.
//
// The selection collapses onto the restored cursor: a Shift-extended block
// and Ctrl+click marks are dropped. A host that does not know whether its
// rebuild kept the rows in place (a filter, a re-run query, a resume after
// eviction) then cannot copy rows the user never selected. A host that knows
// the rows are identical uses SetSourceKeepingSelection.
func (g *DataGrid) SetSourcePreservingView(columns []string, rows RowSource) {
	g.setSourcePreserving(columns, nil, rows, false)
}

// SetSourcePreservingViewKeyed is SetSourcePreservingView with each column's
// identity given apart from its header: keys[i] names columns[i], and column
// state follows the key, so a column whose header changes keeps its state. A
// host whose header text depends on the rest of the column set needs it — a
// live view that suffixes a column's header once another of the same name
// appears, where by header text the old header went to the newcomer and the
// renamed column lost its dragged width.
//
// State follows keys only when both the previous set and this one are keyed;
// otherwise it follows header text, as the unkeyed setters do. keys must be as
// long as columns, or they are ignored. Keys are compared like headers: a
// duplicated key pairs its n-th occurrence with the n-th.
func (g *DataGrid) SetSourcePreservingViewKeyed(columns, keys []string, rows RowSource) {
	g.setSourcePreserving(columns, keys, rows, false)
}

// SetSourceKeepingSelection is SetSourcePreservingView for a rebuild that
// leaves the rows where they were — only the column set changed, or rows were
// appended after the last one.
//
// "The same rows" is the contract, so the selection survives too: a
// Shift-extended block keeps its anchor (its rows clamped into the new
// shape; it collapses when a column it spanned is gone or a new one falls
// inside it), and Ctrl+click marks are kept while every marked row still exists.
// A live view rebuilt because an event brought a new column wiped a
// multi-row selection the user was about to copy. Called on rows that did
// move, the kept selection covers other rows and a copy takes rows the user
// never picked.
func (g *DataGrid) SetSourceKeepingSelection(columns []string, rows RowSource) {
	g.setSourcePreserving(columns, nil, rows, true)
}

// SetSourceKeepingSelectionKeyed is SetSourceKeepingSelection with column
// keys, as SetSourcePreservingViewKeyed takes them.
func (g *DataGrid) SetSourceKeepingSelectionKeyed(columns, keys []string, rows RowSource) {
	g.setSourcePreserving(columns, keys, rows, true)
}

// setSourcePreserving carries the column state (dragged widths, alignments,
// the sort indicator, the cursor's and a block's columns) across the change by
// column, through columnMap, and the row state (scroll, cursor row, marks) by
// index. Kept by index, a live view whose new field arrived ahead of an action
// column moved the action's dragged width and the cursor onto the new field,
// and a block then copied cells of a column the user never selected.
//
// keys, when non-nil and as long as columns, are the columns' identities; the
// map uses them when the old set was keyed too, header text otherwise. Unkeyed
// with the same headers as before (SetSourceReordered), the old keys carry
// over: the columns are the same ones.
func (g *DataGrid) setSourcePreserving(columns, keys []string, rows RowSource, keepSelection bool) {
	if len(keys) != len(columns) {
		keys = nil
	}
	if keys == nil && slices.Equal(columns, g.columns) {
		keys = g.colKeys
	}
	var cm []int
	if keys != nil && g.colKeys != nil {
		cm = columnMap(g.colKeys, keys)
	} else {
		cm = columnMap(g.columns, columns)
	}
	selRow, selCol := g.CursorCell()
	parentFocused := g.parentFocused && g.parentRowVisible()
	block, anchorRow, anchorCol := g.blockSelecting, g.selAnchorRow, g.selAnchorCol
	marking, markLo, markHi, markFlips := g.marking, g.markLo, g.markHi, g.markFlips
	scrollRow, scrollCol := g.scrollRow, g.scrollCol
	widths := g.ColumnWidthOverrides()
	sortCol, sortDesc := g.sortCol, g.sortDesc
	aligns := g.aligns
	g.SetSource(columns, rows)
	g.colKeys = slices.Clone(keys)
	if c := mappedCol(cm, sortCol); c >= 0 {
		g.sortCol, g.sortDesc = c, sortDesc
	}
	if aligns != nil {
		g.aligns = make([]ColumnAlign, len(columns))
		for i, a := range aligns {
			if c := mappedCol(cm, i); c >= 0 {
				g.aligns[c] = a
			}
		}
	}
	moved := make([]int, len(columns))
	for i, w := range widths {
		if c := mappedCol(cm, i); c >= 0 {
			moved[c] = w
		}
	}
	g.restoreOverrideWidths(moved)
	g.SetScroll(scrollRow, survivingCol(cm, scrollCol))
	g.SetSelectedCell(selRow, survivingCol(cm, selCol))
	g.restoreParentFocus(parentFocused)
	if !keepSelection {
		return
	}
	n := g.rows.Len()
	if block && n > 0 && blockColumnsKept(cm, anchorCol, selCol) {
		g.selAnchorRow = core.Clamp(anchorRow, 0, n-1)
		g.selAnchorCol = mappedCol(cm, anchorCol)
		g.blockSelecting = g.selRow != g.selAnchorRow || g.selCol != g.selAnchorCol
	}
	if marking && marksFit(markHi, markFlips, n) {
		g.markLo, g.markHi, g.markFlips, g.marking = markLo, markHi, markFlips, true
	}
}

// columnMap maps each of old's columns to its index in cur by header text (or
// by key, handed keys), the n-th occurrence of a name to its n-th occurrence (a
// result can repeat a name), -1 for one cur lacks. A renamed column is a
// different column.
func columnMap(old, cur []string) []int {
	m := make([]int, len(old))
	if slices.Equal(old, cur) { // the common case, a host redrawing on every keystroke
		for i := range m {
			m[i] = i
		}
		return m
	}
	at := make(map[string][]int, len(cur))
	for j, c := range cur {
		at[c] = append(at[c], j)
	}
	for i, c := range old {
		m[i] = -1
		if js := at[c]; len(js) > 0 {
			m[i], at[c] = js[0], js[1:]
		}
	}
	return m
}

// mappedCol is old column i's index in the new set, -1 when it is gone or i
// was not a column.
func mappedCol(cm []int, i int) int {
	if i < 0 || i >= len(cm) {
		return -1
	}
	return cm[i]
}

// survivingCol is where a cursor on old column i lands: on that column, or
// when it is gone on the nearest surviving column to its left, else column 0.
func survivingCol(cm []int, i int) int {
	for k := min(i, len(cm)-1); k >= 0; k-- {
		if cm[k] >= 0 {
			return cm[k]
		}
	}
	return 0
}

// blockColumnsKept reports whether a block spanning old columns a..b spans the
// same columns in the new set: each survives, and no new column falls between
// them. Otherwise its Copy would leave out a selected column or take cells of
// one the user never selected, so the block collapses.
func blockColumnsKept(cm []int, a, b int) bool {
	lo, hi := min(a, b), max(a, b)
	nlo, nhi := mappedCol(cm, a), mappedCol(cm, b)
	if lo < 0 || nlo < 0 || nhi < 0 {
		return false
	}
	nlo, nhi = min(nlo, nhi), max(nlo, nhi)
	if nhi-nlo != hi-lo {
		return false
	}
	for k := lo; k <= hi; k++ {
		if c := mappedCol(cm, k); c < nlo || c > nhi {
			return false
		}
	}
	return true
}

// marksFit reports whether every row a Ctrl+click selection names (the base
// run up to markHi and each flip) is below n, so the marks still name rows.
func marksFit(markHi int, flips map[int]struct{}, n int) bool {
	if markHi >= n {
		return false
	}
	for r := range flips {
		if r >= n {
			return false
		}
	}
	return true
}

// RefreshColumnWidths recomputes column widths without resetting scroll or
// selection, unlike SetData/SetSource. Call it after mutating row cells in place
// (a progressive backfill, where SetData on every update would throw the user's
// scroll away). Deferred to the next Draw, the first moment the widths matter:
// recomputing on the spot rescans up to colWidthSampleRows rows per call, where
// a burst of rows between two frames needs one rescan.
func (g *DataGrid) RefreshColumnWidths() {
	g.widthsDirty = true
}

// SetError shows an error row.
//
// It resets the same view state SetSource does (resetView), scrollCol included: the error is
// one column at index 0, so a grid left scrolled right draws nothing at all
// (drawRow starts at scrollCol and never reaches column 0). Every caller (the
// Detail Browser, both Query Store grids, the Log File Viewer) is a wide grid
// the user can have scrolled.
//
// The column spans the rect, not its content: errorMode keeps later
// computeColWidths (a resize, a queued RefreshColumnWidths) from clamping the
// message back to defaultMaxCellWidth.
func (g *DataGrid) SetError(err error) {
	g.resetView([]string{Strings.Error}, SliceRowSource{{err.Error()}}, true)
	g.status = Strings.Error
}

// SetStatus sets the status bar text.
func (g *DataGrid) SetStatus(msg string) { g.status = msg }

// Status returns the current status bar text.
func (g *DataGrid) Status() string { return g.status }

// SetStatusStyle overrides the status bar's background/foreground in place of
// the theme's default GridHeader/TextDim look, for this grid only. Draw calls
// style each time, so pass a function such as theme.StyleGridStatus, not a
// style computed once: that would keep the palette of its moment.
func (g *DataGrid) SetStatusStyle(style func() tcell.Style) {
	g.statusStyle = style
}

// SelectedRow returns the selected data row, or -1 if empty or parent-focused.
func (g *DataGrid) SelectedRow() int {
	if g.rows.Len() == 0 || g.parentRowFocused() {
		return -1
	}
	return g.selRow
}

// ScrollRow returns the index of the topmost visible data row — view state a
// host reads rather than drives, so it can tell whether an event it meant to
// swallow reached the grid (e.g. a wheel tick it routes elsewhere mid-drag).
func (g *DataGrid) ScrollRow() int { return g.scrollRow }

// ScrollCol returns the index of the leftmost visible column. A grid without a
// cell cursor reports nothing through SelectedCell, so this is how a host tells
// a Left/Right that scrolled the grid from one it ignored — see
// propsheet.GridRow.HandleKey.
func (g *DataGrid) ScrollCol() int { return g.scrollCol }

// SetScroll restores the scroll position (both clamped) after a SetData/
// SetSource that deliberately discarded it: the scroll half of what
// SetDataPreservingView puts back, called from there alone.
//
// Not for driving the view: scrolling is the grid's own response to a wheel, a
// drag, or a selection moving out of sight, and ensureVisible undoes anything a
// host sets on the next selection change. SetSelectedRow/SetSelectedCell are how
// a host asks for a row to be shown. Call it before restoring the selection (see
// SetDataPreservingView for why).
func (g *DataGrid) SetScroll(row, col int) {
	g.ClearCellTooltip()
	// Bounded by the last row that can sit at the top of the viewport, the bound the
	// wheel uses, not the last row: clamping to rows.Len()-1 would let a redraw that
	// shrank the list leave a two-row grid scrolled one row down, blank line above
	// its only visible row. Columns keep scrollColBy's bound: varying widths give no
	// "last column that fits". The viewport counts as at least one row: on a grid
	// too short for a data row the bound was rows.Len(), past the last row, and
	// the grid drew blank once it grew until a key moved the selection.
	g.revealPending = false
	g.scrollRow = core.Clamp(row, 0, max(0, g.rows.Len()-max(1, g.dataRows())))
	g.scrollCol = core.Clamp(col, 0, max(0, len(g.columns)-1))
}

// SetSelectedRow sets the selected row (clamped) and scrolls it into view.
// Does not fire OnSelectRow.
//
// It collapses any Shift-extended block onto the new cursor and drops
// Ctrl+click marks (collapseSelection): setting a value programmatically drops
// the selection. Moving only the cursor end of a block re-shaped it silently,
// so a live view's cursor move after old rows fell off drifted the selection
// onto other rows and Copy copied rows the user never picked. A host that
// removed leading rows and wants the selection to stay on them calls
// DropLeadingRows instead.
func (g *DataGrid) SetSelectedRow(i int) {
	defer g.collapseSelection()
	if g.rows.Len() == 0 {
		return
	}
	g.selRow = core.Clamp(i, 0, g.rows.Len()-1)
	g.ensureVisible(g.dataRows())
	g.revealPending = g.dataRows() == 0
}

// SetSelectedCell sets the selected row and column (both clamped) and scrolls
// them into view — the cell-cursor analogue of SetSelectedRow, for a caller
// (e.g. ToggleGridRow.activateCell) that rebuilt the rows via SetData/SetSource
// and lost selCol with them. Does not fire OnSelectRow. Like SetSelectedRow it
// collapses the selection onto the new cursor.
func (g *DataGrid) SetSelectedCell(row, col int) {
	defer g.collapseSelection()
	if g.rows.Len() == 0 {
		return
	}
	g.selRow = core.Clamp(row, 0, g.rows.Len()-1)
	g.selCol = core.Clamp(col, 0, max(0, len(g.columns)-1))
	g.ensureVisible(g.dataRows())
	g.ensureVisibleCol()
	g.revealPending = g.dataRows() == 0
}

// SetCursorCell restores the data cursor like SetSelectedCell, but keeps visible
// parent chrome focused instead of turning the remembered cursor into selection.
func (g *DataGrid) SetCursorCell(row, col int) {
	parentFocused := g.parentFocused && g.parentRowVisible()
	g.SetSelectedCell(row, col)
	g.restoreParentFocus(parentFocused)
}

// Focus sets the focused state, dimming the selection highlight when false.
func (g *DataGrid) Focus(v bool) {
	if g.active && !v {
		g.ClearCellTooltip()
	}
	g.active = v
}

func (g *DataGrid) Focused() bool { return g.active }

// SetCellCursor enables or disables per-cell (rather than whole-row)
// selection. See the cellCursor field doc for what changes.
func (g *DataGrid) SetCellCursor(enabled bool) {
	g.cellCursor = enabled
	if enabled {
		g.selCol = core.Clamp(g.selCol, 0, max(0, len(g.columns)-1))
	}
}

// SelectedCell returns the selected row and column. col is only meaningful
// when cell-cursor mode is enabled. Both are -1 while the parent row has focus.
func (g *DataGrid) SelectedCell() (row, col int) {
	if g.parentRowFocused() {
		return -1, -1
	}
	return g.CursorCell()
}

// CursorCell returns the remembered data cursor for preserving view state,
// including while the parent row has focus. Unlike SelectedCell, it does not
// imply a data selection or that the indexed row exists.
func (g *DataGrid) CursorCell() (row, col int) {
	return g.selRow, g.selCol
}

// CellCursorEnabled reports whether cell-cursor mode is on.
func (g *DataGrid) CellCursorEnabled() bool { return g.cellCursor }

// SetRowNumbers shows or hides a non-selectable, unlabelled row-number column
// pinned left of the data columns. Off by default.
//
// The gutter narrows what a fillLastColumn grid's last column fills, so the
// widths are recomputed on the next Draw.
func (g *DataGrid) SetRowNumbers(v bool) {
	g.showRowNumbers = v
	g.widthsDirty = true
}

// SetLeadingSeparator shows or hides a bar before the first visible data column.
// Hidden by default. A row-number gutter already supplies its own leading bar.
func (g *DataGrid) SetLeadingSeparator(v bool) {
	g.showLeadingSeparator = v
}

// SetTrailingSeparator shows or hides the bar after the last data column.
// Shown by default. Column widths and header resize handles are unchanged.
func (g *DataGrid) SetTrailingSeparator(v bool) {
	g.hideTrailingSeparator = !v
}

// SetFrameEdges tells the grid which of its sides sit flush against a frame
// border, which then is the grid's outer edge there: no column bar is drawn
// on that side's outermost column, where it would double the frame's line —
// a leading separator on the left; on the right, a column's closing bar its
// width puts on the last column, while one ending a narrower table still
// draws — and with right set the vertical scrollbar's track is shaded rather
// than a │ beside the frame's. Both false (the default) draws every bar.
func (g *DataGrid) SetFrameEdges(left, right bool) {
	g.frameLeft, g.frameRight = left, right
}

// FrameEdges reports what SetFrameEdges last set, so a host adjusting one side
// (propsheet.Form, as its own scrollbar comes and goes) keeps the other.
func (g *DataGrid) FrameEdges() (left, right bool) { return g.frameLeft, g.frameRight }

// SetFrameBottom tells the grid its last row (the status row, which the
// horizontal scrollbar shares) sits directly above a border line: a frame's
// bottom or a splitter bar. The horizontal scrollbar's track is then shaded
// (░) rather than a ─ above the border's, which would read as a second line.
// False (the default) draws a ─ track. The SetFrameEdges counterpart for the
// bottom side, where only the scrollbar meets the border.
func (g *DataGrid) SetFrameBottom(v bool) { g.frameBottom = v }

// leadingBar reports whether a bar is drawn before the first visible column.
func (g *DataGrid) leadingBar() bool {
	return g.showLeadingSeparator && !g.frameLeft
}

// barAfter reports whether column i's closing bar is drawn at screen column x.
func (g *DataGrid) barAfter(i, x int) bool {
	if g.hideTrailingSeparator && i == len(g.colWidths)-1 {
		return false
	}
	return !g.frameRight || x != g.rect.Right()-1
}

// SetMaxCellWidth overrides the bound computeColWidths clamps every column's
// default width to: a cap on how wide content alone may make a column, not on the
// column, which a separator drag widens past it. n counts display columns
// including the padding either side, so a maxCellLength-character content cap
// passes maxCellLength+2. n <= 0 restores defaultMaxCellWidth. Takes effect on
// the next Draw (SetBounds doesn't recompute on an unchanged rect).
func (g *DataGrid) SetMaxCellWidth(n int) {
	g.maxCellWidth = n
	g.widthsDirty = true
}

// SetFillLastColumn stretches the last column to fill the grid's remaining
// width — for a two-column Property/Value view, where a content-clamped Value
// column wastes most of a wide panel. Off by default, since on a grid of
// similarly-important columns it gives the last one outsized width.
func (g *DataGrid) SetFillLastColumn(v bool) {
	g.fillLastColumn = v
	g.reapplyColWidths()
}

// maxCellWidthOrDefault returns the effective column-width clamp.
func (g *DataGrid) maxCellWidthOrDefault() int {
	if g.maxCellWidth > 0 {
		return g.maxCellWidth
	}
	return defaultMaxCellWidth
}

// Row returns row i's raw cells, or nil if i is out of range — the data behind
// a selection rather than what is rendered.
func (g *DataGrid) Row(i int) []string {
	if i < 0 || i >= g.rows.Len() {
		return nil
	}
	return g.rows.Row(i)
}

// RowKindAt is row i's kind: what the source says when it implements
// RowKindSource, RowNormal otherwise or when i is out of range.
func (g *DataGrid) RowKindAt(i int) RowKind {
	ks, ok := g.rows.(RowKindSource)
	if !ok || i < 0 || i >= g.rows.Len() {
		return RowNormal
	}
	return ks.RowKind(i)
}

// IsNull reports whether cell (row, col) holds a SQL NULL: what the source
// says when it implements NullSource, false otherwise or out of range.
func (g *DataGrid) IsNull(row, col int) bool {
	ns, ok := g.rows.(NullSource)
	if !ok || row < 0 || row >= g.rows.Len() {
		return false
	}
	return ns.IsNull(row, col)
}

// ColumnIndex returns the position of the column named name, or -1. For a host
// addressing a cell by column name: the grids are built from whatever a loader
// returned, so an index is right only by coincidence.
func (g *DataGrid) ColumnIndex(name string) int {
	return slices.Index(g.columns, name)
}

// sortAscGlyph and sortDescGlyph follow the sorted column's header label.
const (
	sortAscGlyph  = " ▲"
	sortDescGlyph = " ▼"
)

// SetSortIndicator draws an ascending or descending arrow after column col's
// header label; col -1 (or out of range) removes it. It draws only: the host
// sorts the rows it hands SetData. SetData and SetSource clear it, as it names a
// column of the old set; SetDataPreservingView keeps it.
func (g *DataGrid) SetSortIndicator(col int, desc bool) {
	if col < 0 || col >= len(g.columns) {
		col, desc = -1, false
	}
	g.sortCol, g.sortDesc = col, desc
	// The arrow widens the header label, which may widen the column.
	g.widthsDirty = true
}

// SortIndicator is the column SetSortIndicator marked and its direction, col -1
// for none.
func (g *DataGrid) SortIndicator() (col int, desc bool) { return g.sortCol, g.sortDesc }

// headerLabel is column i's header as drawn: its name, plus the sort arrow on
// the sorted column.
func (g *DataGrid) headerLabel(i int) string {
	if i != g.sortCol {
		return g.columns[i]
	}
	if g.sortDesc {
		return g.columns[i] + sortDescGlyph
	}
	return g.columns[i] + sortAscGlyph
}

// headerCells is the header row as drawn (see headerLabel). The column names
// themselves are returned while nothing is sorted, so an unsorted grid's frame
// allocates nothing for it.
func (g *DataGrid) headerCells() []string {
	if g.sortCol < 0 || g.sortCol >= len(g.columns) {
		return g.columns
	}
	cells := slices.Clone(g.columns)
	cells[g.sortCol] = g.headerLabel(g.sortCol)
	return cells
}
