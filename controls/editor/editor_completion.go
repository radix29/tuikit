package editor

import (
	"slices"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/core"
	"github.com/radix29/tuikit/theme"
)

// ---------------------------------------------------------------------------
// Completion ("IntelliSense") popup for Editor. The provider decides what to
// offer: Editor calls it after every buffer- or cursor-affecting key and draws
// what comes back, and without one this is a no-op. Where a word starts and which
// keystrokes open the popup are the language's (SetWordStart,
// SetCompletionTrigger); the defaults treat letters, digits and '_' as a word.
// ---------------------------------------------------------------------------

// CompletionItem is one candidate offered by a CompletionProvider.
type CompletionItem struct {
	// Text is what gets inserted on commit, replacing the span the provider
	// reported via replaceFrom. Newlines (\n, \r\n, \r) and tabs go in as
	// typing or pasting them would: a newline starts a new line, a tab expands
	// to IndentWidth spaces.
	Text string
	// ReplaceBefore extends the replaced span before replaceFrom by this many
	// runes, counting newlines. Negative values are ignored; document start clamps it.
	ReplaceBefore int
	// ReplaceAfter extends the replaced span by this many runes after the
	// cursor, counting newlines. Negative values are ignored; EOF clamps it.
	ReplaceAfter int
	// AppendSpace adds a separator after Text and leaves the cursor past it.
	// A space already at the end of the replaced span is reused.
	AppendSpace bool
	// CursorOffset moves the cursor by this many runes from the end of the
	// inserted text (after tab expansion and AppendSpace), across lines if
	// needed, clamped to document bounds.
	// Negative values position it inside inserted text, e.g. -1 for "AVG()".
	CursorOffset int
	// Label is the left column shown in the popup: usually Text, but a provider may
	// show something more readable (a plain Label for a bracket-quoted Text).
	Label string
	// Detail is an optional right-aligned, dimmed column ("table", "int, not
	// null").
	Detail string
	// Icon, if non-zero, is drawn as a single-column glyph before Label. Editor
	// assigns it no meaning.
	Icon rune
	// Placeholder marks a row shown but not navigable or committable — a
	// "Loading suggestions..." entry while a provider's data isn't ready.
	Placeholder bool
	// Partial marks a candidate that matched the typed text somewhere other than its
	// start ("ord" in CustomerOrders). A popup the user didn't ask for with
	// Ctrl+Space, holding only partial matches, opens with nothing selected: Enter
	// and Tab keep their plain meaning, so a keyword typed in full ("BY", "AND") is
	// never swapped for a column that merely contains it (CreatedBy, BrandName).
	// Up/Down select one as usual.
	Partial bool
	// Soft marks a candidate that may equally be the start of a new name the
	// user is inventing (an alias "o" that OUTER APPLY also starts with). When
	// the popup preselects it on its own, Tab commits it but Enter keeps its
	// plain meaning and closes the popup — Visual Studio's suggestion mode. A
	// selection made with Up/Down, or in a popup opened by Ctrl+Space, commits
	// on Enter as usual.
	Soft bool
	// Reopen asks the provider again once the candidate is committed, opening
	// the popup on what it offers there: a qualifier ("dbo.") whose committed
	// text is only the start of the name, the rest of which the popup lists.
	Reopen bool
}

// TextRevision identifies the revision of the text a CompletionRequest carries,
// so a provider caching across calls can tell whether it may resume. Keyed like
// prefixStates: Doc pins which buffer the version counts (two buffers number
// versions independently from zero). DirtyFrom describes one mutation only, so a
// cache more than one version behind must start over, and it bounds only the
// unchanged prefix, not where the change ends: enough for a cache of that prefix,
// not for one that stops where a rescan converges. Doc is opaque: a provider
// compares it for identity only.
type TextRevision struct {
	// Doc identifies the buffer. Compare it, don't dereference it.
	Doc any
	// Version is the buffer's mutation counter.
	Version uint64
	// DirtyFrom is the lowest line index the last mutation could have changed the
	// meaning of. Meaningful only when Version is exactly one ahead of what the
	// provider last saw for the same Doc.
	DirtyFrom int
}

// CompletionRequest is what Editor tells a provider about where and what to
// complete.
type CompletionRequest struct {
	// Lines is the whole buffer. Read-only: Editor keeps using these slices.
	Lines [][]rune
	// Row, Col is the cursor.
	Row, Col int
	// Text identifies this revision of Lines — see TextRevision.
	Text TextRevision
}

// CompletionProvider returns the candidates for the identifier being typed at
// (Row, Col) in Lines, and the column that identifier starts at (the span
// [replaceFrom, Col) is replaced when an item commits). An empty items slice
// means nothing to offer here (inside a string literal or comment), and Editor
// closes any open popup.
//
// Called after every key that could affect the result. A provider may answer each
// call from scratch; one that caches must key the cache on req.Text and rebuild
// whenever that key cannot justify a resume.
type CompletionProvider func(req CompletionRequest) (items []CompletionItem, replaceFrom int)

// maxCompletionRows caps the popup's visible height; more candidates scroll.
const maxCompletionRows = 10

// maxCompletionLabelW and maxCompletionDetailW cap each column's width, so a
// long identifier or detail can't blow the popup up.
const (
	maxCompletionLabelW  = 40
	maxCompletionDetailW = 24
)

// SetCompletionProvider installs p as the source of candidates. nil (the
// default) disables completion, and Ctrl+Space then opens OnRightClick's menu.
func (e *Editor) SetCompletionProvider(p CompletionProvider) {
	e.completionProvider = p
	e.closeCompletion()
}

// OverlayActive reports whether the completion popup is open (core.Overlay). A
// host laying the editor out beside another focusable widget must give it first
// refusal of every key and mouse event while true.
func (e *Editor) OverlayActive() bool { return e.completionOpen }

// RefreshCompletion re-queries the provider at the cursor if the popup is open,
// for a caller whose backing data arrived asynchronously and wants an open
// "Loading..." placeholder replaced. No-op while closed.
func (e *Editor) RefreshCompletion() {
	if e.completionOpen {
		e.updateCompletion()
	}
}

// CloseCompletion closes the popup, for a host action that is not a completion
// gesture (e.g. running the script). A later RefreshCompletion leaves it closed;
// unlike Escape it doesn't suppress the token, so typing reopens it.
func (e *Editor) CloseCompletion() { e.closeCompletion() }

// closeCompletion hides the popup, if open. Safe to call unconditionally.
func (e *Editor) closeCompletion() {
	e.completionOpen = false
	e.completionExplicit = false
	e.completionPicked = false
	e.setCompletionItems(nil, 0)
	e.completionSel = 0
	e.completionScroll = 0
	e.completionClicks.Reset()
}

// completionRequest packages the cursor position and the buffer's revision for a
// provider call. Both call sites use it so they can't disagree about which
// revision the lines belong to.
func (e *Editor) completionRequest() CompletionRequest {
	return CompletionRequest{
		Lines: e.doc.Lines(),
		Row:   e.cursorRow,
		Col:   e.cursorCol,
		Text: TextRevision{
			Doc:       e.doc,
			Version:   e.doc.Version(),
			DirtyFrom: e.doc.dirtyFrom,
		},
	}
}

// completionPos is a text revision and the caret in it (Editor.completionAt).
type completionPos struct {
	version  uint64
	row, col int
}

func (e *Editor) completionPosNow() completionPos {
	return completionPos{e.doc.Version(), e.cursorRow, e.cursorCol}
}

// pickedCompletionIn returns the index in items of the candidate the user picked,
// or -1 with no pick, one made for other text or another caret, or one items no
// longer offers.
func (e *Editor) pickedCompletionIn(items []CompletionItem) int {
	if !e.completionOpen || !e.completionPicked || e.completionAt != e.completionPosNow() ||
		e.completionSel < 0 || e.completionSel >= len(e.completionItems) {
		return -1
	}
	return slices.Index(items, e.completionItems[e.completionSel])
}

// updateCompletion re-queries the provider at the cursor and opens, refreshes or
// closes the popup to match. Called after every key that reached Editor's normal
// handling, keeping the popup in sync without per-key special-casing.
//
// The selection goes back to the best match whenever the text or caret moved. Its
// index used to stay instead: Down twice and another letter left the third row of
// the narrowed list selected, a candidate nobody chose, for Enter to commit.
func (e *Editor) updateCompletion() {
	if e.completionProvider == nil || e.readOnly || e.completionSuppressed {
		return
	}
	if e.blockSpansRows() {
		e.closeCompletion()
		return
	}
	items, from := e.completionProvider(e.completionRequest())
	if len(items) == 0 {
		e.closeCompletion()
		return
	}
	picked := e.pickedCompletionIn(items)
	e.setCompletionItems(items, from)
	e.completionClicks.Reset()
	e.completionPicked = picked >= 0
	e.completionAt = e.completionPosNow()
	switch {
	case picked >= 0:
		e.completionSel = picked
	case !e.completionExplicit && !hasPrefixCompletion(items):
		e.completionSel = -1
		e.completionScroll = 0
	default:
		e.completionSel = e.firstSelectableCompletion(0, 1)
		e.completionScroll = 0
	}
	e.completionOpen = true
	e.ensureCompletionVisible()
}

// hasPrefixCompletion reports whether items holds a selectable candidate that
// matched at its start — see CompletionItem.Partial.
func hasPrefixCompletion(items []CompletionItem) bool {
	return slices.ContainsFunc(items, func(it CompletionItem) bool { return !it.Placeholder && !it.Partial })
}

// SetWordStart sets the language's word rule: start(line, col) returns where the
// word ending at col begins, or col when none does. Editor uses it to recognise
// that the cursor is still on the word Escape dismissed the popup at, and the
// default completion trigger uses it to find the word being typed. nil restores
// the default, DefaultWordStart.
func (e *Editor) SetWordStart(start func(line []rune, col int) int) { e.wordStart = start }

// SetCompletionTrigger sets the gate a typed character must pass to open the
// completion popup from closed: trigger(line, col) is asked with the cursor
// just after the character, and reports whether a name may be starting there.
// A provider with nothing to offer closes the popup on the same keystroke, so a
// trigger only decides that a name may be starting; Ctrl+Space opens the popup
// regardless. nil restores the default: the word touching the cursor (by the
// editor's word rule) starts with a letter or '_', so a space, '.', a digit
// starting a numeric literal or an empty line never opens it.
func (e *Editor) SetCompletionTrigger(trigger func(line []rune, col int) bool) {
	e.completionTrigger = trigger
}

// DefaultWordStart is the word rule an Editor uses until SetWordStart: a word is
// a run of letters, digits and '_', and never starts with a digit.
func DefaultWordStart(line []rune, col int) int {
	start := col
	for start > 0 && isDefaultWordRune(line[start-1]) {
		start--
	}
	for start < col && unicode.IsDigit(line[start]) {
		start++
	}
	return start
}

func isDefaultWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// wordStartAt applies the word rule (SetWordStart) to line at col.
func (e *Editor) wordStartAt(line []rune, col int) int {
	if e.wordStart != nil {
		return e.wordStart(line, col)
	}
	return DefaultWordStart(line, col)
}

// canAutoOpenCompletion reports whether a typed character may open the popup
// from closed: the gate HandleKey applies, with typedChar. See
// SetCompletionTrigger.
func (e *Editor) canAutoOpenCompletion() bool {
	if e.cursorRow >= e.doc.Len() || e.cursorCol <= 0 {
		return false
	}
	line := e.doc.Line(e.cursorRow)
	if e.cursorCol > len(line) {
		return false
	}
	if e.completionTrigger != nil {
		return e.completionTrigger(line, e.cursorCol)
	}
	start := e.wordStartAt(line, e.cursorCol)
	return start < e.cursorCol && (line[start] == '_' || unicode.IsLetter(line[start]))
}

// currentTokenStart returns the column where the word touching the cursor
// begins, used only to recognise that the cursor is still on the token Escape was
// pressed at. A commit's replace span comes from the provider.
func (e *Editor) currentTokenStart() int {
	if e.cursorRow >= e.doc.Len() {
		return e.cursorCol
	}
	line := e.doc.Line(e.cursorRow)
	return e.wordStartAt(line, core.Clamp(e.cursorCol, 0, len(line)))
}

// triggerCompletionExplicit is Ctrl+Space: query immediately and, if a word has
// been started and exactly one real candidate matches it at its start, commit it
// instead of opening the popup (SSMS's "complete word"). With nothing typed the
// popup always opens, even over a single candidate. The popup stays explicit until
// it closes, so partial matches keep a selection while typing narrows it.
func (e *Editor) triggerCompletionExplicit() {
	if e.completionProvider == nil || e.readOnly || e.blockSpansRows() {
		return
	}
	e.completionSuppressed = false
	items, from := e.completionProvider(e.completionRequest())
	real := 0
	realIdx := -1
	for i, it := range items {
		if !it.Placeholder {
			real++
			realIdx = i
		}
	}
	if real == 1 && from < e.cursorCol && !items[realIdx].Partial {
		e.commitCompletionItem(items[realIdx], from)
		e.closeCompletion()
		if items[realIdx].Reopen {
			e.updateCompletion()
		}
		return
	}
	if len(items) == 0 {
		e.closeCompletion()
		return
	}
	e.setCompletionItems(items, from)
	e.completionClicks.Reset()
	e.completionOpen = true
	e.completionExplicit = true
	e.completionPicked = false
	e.completionAt = e.completionPosNow()
	e.completionSel = e.firstSelectableCompletion(0, 1)
	e.completionScroll = 0
	e.ensureCompletionVisible()
}

// firstSelectableCompletion scans completionItems from start in direction dir for
// the first non-Placeholder row, wrapping once. Returns start unchanged when every
// item is a placeholder.
func (e *Editor) firstSelectableCompletion(start, dir int) int {
	n := len(e.completionItems)
	if n == 0 {
		return 0
	}
	i := core.Clamp(start, 0, n-1)
	for range n {
		if !e.completionItems[i].Placeholder {
			return i
		}
		i += dir
		if i < 0 {
			i = n - 1
		} else if i >= n {
			i = 0
		}
	}
	return start
}

// commitCompletionItem replaces the provider's span — [from, cursorCol) on the
// cursor's row, widened by ReplaceBefore/ReplaceAfter — with item.Text as one
// undo step it pushes itself, then applies AppendSpace and CursorOffset.
//
// Text is split at its newlines (normalizeEOL) with its tabs expanded, exactly
// as Paste does: spliced raw into the row, a "\n" in Text became one document
// line holding a newline, which row numbering, the highlighter, search and
// drawing all disagreed with.
func (e *Editor) commitCompletionItem(item CompletionItem, from int) {
	if item.Placeholder {
		return
	}
	row := e.cursorRow
	if row >= e.doc.Len() {
		return
	}
	line := e.doc.Line(row)
	from = core.Clamp(from, 0, len(line))
	to := core.Clamp(e.cursorCol, from, len(line))
	endRow := row
	remaining := max(0, item.ReplaceAfter)
	for endRow+1 < e.doc.Len() && remaining > len(e.doc.Line(endRow))-to {
		remaining -= len(e.doc.Line(endRow)) - to + 1
		endRow++
		to = 0
	}
	endLine := e.doc.Line(endRow)
	to += min(remaining, len(endLine)-to)
	startRow := row
	remaining = max(0, item.ReplaceBefore)
	for startRow > 0 && remaining > from {
		remaining -= from + 1
		startRow--
		from = len(e.doc.Line(startRow))
	}
	from -= min(remaining, from)
	line = e.doc.Line(startRow)
	parts := strings.Split(normalizeEOL(item.Text), "\n")
	if item.AppendSpace {
		if to < len(endLine) && endLine[to] == ' ' {
			to++
		}
		parts[len(parts)-1] += " "
	}
	with := runeLines(parts)
	with[0] = append(append(make([]rune, 0, from+len(with[0])), line[:from]...), with[0]...)
	last := len(with) - 1
	endCol := len(with[last])
	with[last] = append(with[last], endLine[to:]...)
	e.pushUndoSpan(startRow, endRow+1)
	if startRow == endRow && last == 0 {
		e.doc.setLine(startRow, with[0])
	} else {
		e.doc.replaceRange(startRow, endRow-startRow+1, with)
	}
	target := e.expandInsertedAt(startRow, from, startRow+last, endCol) + item.CursorOffset
	// The selection goes, as for a typed key. A click leaves its anchor armed, and
	// moving the cursor past the inserted text made that text's tail the selection,
	// which the next key typed replaced.
	e.selecting, e.selBlock = false, false
	row = startRow + last
	for target < 0 && row > 0 {
		row--
		target += len(e.doc.Line(row)) + 1
	}
	for row+1 < e.doc.Len() && target > len(e.doc.Line(row)) {
		target -= len(e.doc.Line(row)) + 1
		row++
	}
	e.cursorRow = row
	e.cursorCol = core.Clamp(target, 0, len(e.doc.Line(row)))
	e.finalizeStep()
	e.desiredCol = e.cursorDisplayCol()
	e.ensureCursorVisible()
}

// commitSelectedCompletion pushes one undo step, commits the selected candidate
// and closes the popup. No-op on a Placeholder row.
func (e *Editor) commitSelectedCompletion() {
	if e.completionSel < 0 || e.completionSel >= len(e.completionItems) {
		e.closeCompletion()
		return
	}
	item := e.completionItems[e.completionSel]
	if item.Placeholder {
		return
	}
	e.commitCompletionItem(item, e.completionFrom)
	e.closeCompletion()
	if item.Reopen {
		e.updateCompletion()
	}
}

// dismissCompletion closes the popup and stops it reopening at the same token
// until the cursor moves off it (Escape).
func (e *Editor) dismissCompletion() {
	e.completionSuppressed = true
	e.completionSuppressRow = e.cursorRow
	e.completionSuppressCol = e.currentTokenStart()
	e.closeCompletion()
}

// endSuppressionOffToken lifts Escape's suppression once the cursor is off the
// token it was pressed at, or that token has been deleted. Run after every key,
// not only one that queries the provider: otherwise a word deleted and retyped, or
// a cursor that left the row and came back, still counted as the dismissed token.
func (e *Editor) endSuppressionOffToken() {
	if !e.completionSuppressed {
		return
	}
	start := e.currentTokenStart()
	if e.cursorRow != e.completionSuppressRow || start != e.completionSuppressCol || e.cursorCol <= start {
		e.completionSuppressed = false
	}
}

// handleCompletionKey gives the open popup first refusal of a key: list
// navigation, commit and dismiss are consumed here; everything else falls through
// to HandleKey, which calls updateCompletion after.
func (e *Editor) handleCompletionKey(ev *tcell.EventKey) bool {
	// A modified key is never popup navigation: Ctrl+Up/Down resize the host's
	// panels, Ctrl+Shift+Up/Down move lines, Shift+arrows extend a selection.
	if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModShift) != 0 {
		return false
	}
	switch ev.Key() {
	case tcell.KeyUp:
		e.moveCompletionSel(-1)
		return true
	case tcell.KeyDown:
		e.moveCompletionSel(1)
		return true
	case tcell.KeyPgUp:
		e.moveCompletionSel(-maxCompletionRows)
		return true
	case tcell.KeyPgDn:
		e.moveCompletionSel(maxCompletionRows)
		return true
	case tcell.KeyTab, tcell.KeyEnter:
		if ev.Key() == tcell.KeyEnter && e.softCompletionSelected() {
			// Suggestion mode (CompletionItem.Soft): Enter is a newline.
			e.closeCompletion()
			return false
		}
		if e.completionSel < 0 {
			// Nothing selected (see CompletionItem.Partial): the key keeps its plain
			// meaning, and the popup closes rather than re-anchoring on the new line.
			e.closeCompletion()
			return false
		}
		e.commitSelectedCompletion()
		return true
	case tcell.KeyEscape:
		e.dismissCompletion()
		return true
	}
	return false
}

// moveCompletionSel moves the selection by delta rows, skipping Placeholder rows
// and clamping at either end, as ListBox and DropDown do.
func (e *Editor) moveCompletionSel(delta int) {
	n := len(e.completionItems)
	if n == 0 {
		return
	}
	dir := 1
	if delta < 0 {
		dir = -1
	}
	i := core.Clamp(e.completionSel+delta, 0, n-1)
	for i >= 0 && i < n && e.completionItems[i].Placeholder {
		i += dir
	}
	if i < 0 || i >= n {
		i = e.firstSelectableCompletion(core.Clamp(e.completionSel+delta, 0, n-1), -dir)
	}
	e.completionSel = i
	e.completionPicked = true
	e.ensureCompletionVisible()
}

// softCompletionSelected reports whether the selection is a Soft candidate the
// popup preselected on its own, which Enter does not commit.
func (e *Editor) softCompletionSelected() bool {
	return !e.completionExplicit && !e.completionPicked &&
		e.completionSel >= 0 && e.completionSel < len(e.completionItems) &&
		e.completionItems[e.completionSel].Soft
}

func (e *Editor) ensureCompletionVisible() {
	if e.completionSel < 0 {
		e.completionScroll = 0
		return
	}
	e.completionScroll = min(e.completionSel, e.completionScroll,
		max(0, len(e.completionItems)-maxCompletionRows))
	if e.completionSel >= e.completionScroll+maxCompletionRows {
		e.completionScroll = e.completionSel - maxCompletionRows + 1
	}
}

// ---------------------------------------------------------------------------
// Mouse
// ---------------------------------------------------------------------------

// handleCompletionMouse gives the open popup first refusal of a mouse event
// that is not part of a held gesture (HandleMouse routes those), so every
// Button1 here is a fresh press. A click outside closes it but returns false, so
// the click still reaches what is underneath, as widgets.DropDown does.
func (e *Editor) handleCompletionMouse(ev *tcell.EventMouse) bool {
	rect := e.completionRect()
	mx, my := ev.Position()

	// Scrollbar drag/click outranks item hit-testing: the bar is drawn over the
	// rightmost popup column and would read as a click on the item in that row.
	if ev.Buttons() == tcell.Button1 && core.OnScrollbar(mx, my, rect.Right()-1, rect.Y, rect.H, len(e.completionItems)) {
		e.dragCompletionScrollbar(my)
		e.completionClicks.Reset() // a bar press is never half of an item's double-click
		e.gesture.Arm(ev, editorPopupBar)
		return true
	}

	switch ev.Buttons() {
	case tcell.WheelUp:
		if rect.Contains(mx, my) {
			e.moveCompletionSel(-1)
			return true
		}
		// Wheel outside the popup scrolls the editor; close first so the popup doesn't
		// ride along anchored to a cursor scrolling out of view.
		e.closeCompletion()
	case tcell.WheelDown:
		if rect.Contains(mx, my) {
			e.moveCompletionSel(1)
			return true
		}
		e.closeCompletion()
	case tcell.Button2:
		// Right-click: close the popup and let the click fall through to the context
		// menu rather than stacking one overlay on the other.
		e.closeCompletion()
	case tcell.Button1:
		if !rect.Contains(mx, my) {
			e.closeCompletion()
			return false
		}
		// The resends while held are the gesture's, so one click commits once.
		e.gesture.Arm(ev, editorPopupItem)
		idx := e.completionScroll + (my - rect.Y)
		if idx < 0 || idx >= len(e.completionItems) || e.completionItems[idx].Placeholder {
			return true
		}
		// A click selects and a double-click commits, as in SSMS, whichever row
		// was selected: committing on a click on the selected row made one click
		// commit on the preselected first row and only select on any other.
		e.completionSel = idx
		e.completionPicked = true
		if e.completionClicks.Press(idx, ev.When()) {
			e.commitSelectedCompletion()
		}
		return true
	}
	return false
}

// dragCompletionScrollbar points the popup's list at the track position of
// screen row my, while the popup is open.
func (e *Editor) dragCompletionScrollbar(my int) {
	if !e.completionOpen {
		return
	}
	rect := e.completionRect()
	if n := len(e.completionItems); rect.H > 0 && n > rect.H {
		e.completionScroll = core.ScrollOffsetForDrag(my-rect.Y, rect.H, n, rect.H)
	}
}

// ---------------------------------------------------------------------------
// Draw
// ---------------------------------------------------------------------------

// setCompletionItems installs a provider's answer and measures its columns
// once: completionRect runs on every draw and every popup mouse event, and
// measuring each label and detail there cost three sweeps per frame.
func (e *Editor) setCompletionItems(items []CompletionItem, from int) {
	e.completionItems = items
	e.completionFrom = from
	labelW, detailW := 0, 0
	for _, it := range items {
		labelW = max(labelW, core.DisplayWidth(it.Label))
		detailW = max(detailW, core.DisplayWidth(it.Detail))
	}
	e.completionLabelW = min(labelW, maxCompletionLabelW)
	e.completionDetailW = min(detailW, maxCompletionDetailW)
}

// completionColumnWidths is the label and detail column widths
// setCompletionItems measured, shared by completionRect and DrawOverlay so they
// agree on the space detail got.
func (e *Editor) completionColumnWidths() (labelW, detailW int) {
	return e.completionLabelW, e.completionDetailW
}

// completionRect computes the popup's on-screen rect, anchored under the start
// of the token being completed, or above it when there is no room below.
func (e *Editor) completionRect() core.Rect {
	if !e.completionOpen {
		return core.Rect{}
	}
	labelW, detailW := e.completionColumnWidths()

	w := 2 + labelW // icon column + space, then label
	if detailW > 0 {
		w += 2 + detailW // gap + detail
	}
	rowCount := min(len(e.completionItems), maxCompletionRows)
	if len(e.completionItems) > maxCompletionRows {
		w++ // scrollbar column
	}
	h := rowCount

	x, cy := e.cursorLineScreenPos(e.completionFrom)
	// Keep the popup horizontally inside the editor's rect: a token start scrolled
	// off to the left, or near the right edge, must not put it over the gutter or
	// off-screen.
	x = max(e.rect.X, min(x, e.rect.Right()-w))
	y := cy + 1

	// Flip above the cursor line when there isn't room below.
	if y+h > e.rect.Y+e.rect.H {
		above := cy - h
		if above >= 0 {
			y = above
		}
	}
	return core.Rect{X: x, Y: y, W: w, H: h}
}

// DrawOverlay renders the open popup, or else the hover hint, if any. It floats
// independently of the editor's rect, so a host laying the editor out beside
// another widget must draw this last, as with DataGrid.DrawOverlay.
func (e *Editor) DrawOverlay(s tcell.Screen) {
	if !e.completionOpen {
		e.drawHover(s)
		return
	}
	rect := e.completionRect()
	base := theme.StyleCompletion()
	core.FillRect(s, rect, ' ', base)

	labelW, detailW := e.completionColumnWidths()

	for row := range rect.H {
		idx := e.completionScroll + row
		if idx >= len(e.completionItems) {
			break
		}
		item := e.completionItems[idx]
		y := rect.Y + row
		st := base
		switch {
		case item.Placeholder:
			st = theme.StyleCompletionDim()
		case idx == e.completionSel:
			st = theme.StyleCompletionSelected()
		}
		core.FillRect(s, core.Rect{X: rect.X, Y: y, W: rect.W, H: 1}, ' ', st)

		x := rect.X
		if item.Icon != 0 {
			core.PutRune(s, x, y, item.Icon, st)
		}
		x += 2
		core.DrawTextClipped(s, x, y, labelW, st, item.Label)
		if detailW > 0 && item.Detail != "" {
			detailSt := st
			if idx != e.completionSel {
				detailSt = theme.StyleCompletionDim()
			}
			core.DrawTextClipped(s, x+labelW+2, y, detailW, detailSt, item.Detail)
		}
	}

	if len(e.completionItems) > rect.H {
		sbStyle := theme.StyleCompletionLine()
		sbThumb := theme.StyleScrollThumb()
		core.DrawScrollbar(s, rect.Right()-1, rect.Y, rect.H, len(e.completionItems), rect.H, e.completionScroll, sbStyle, sbThumb)
	}
}
