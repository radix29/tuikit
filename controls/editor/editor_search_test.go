package editor

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
)

// setSearch compiles opts onto e, failing the test on a compile error.
func setSearch(t *testing.T, e *Editor, opts SearchOptions) {
	t.Helper()
	if err := e.SetSearch(opts); err != nil {
		t.Fatalf("SetSearch(%+v): %v", opts, err)
	}
}

// findAt runs FindNext and returns the selection it produced, as
// "row:startCol-endCol".
func findAt(t *testing.T, e *Editor, dir int) string {
	t.Helper()
	if !e.FindNext(dir) {
		return "none"
	}
	sr, sc, er, ec := e.selectionBounds()
	if sr != er {
		t.Fatalf("match spans rows %d..%d; matches must be within one line", sr, er)
	}
	return string(rune('0'+sr)) + ":" + itoa(sc) + "-" + itoa(ec)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestSearchFindNextWrapsAround(t *testing.T) {
	e := newTestEditor("select a from t\nselect b from t")
	setSearch(t, e, SearchOptions{Query: "select"})

	if got, want := findAt(t, e, 1), "0:0-6"; got != want {
		t.Fatalf("first find = %s, want %s", got, want)
	}
	if got, want := findAt(t, e, 1), "1:0-6"; got != want {
		t.Fatalf("second find = %s, want %s", got, want)
	}
	// Third find has nothing after it and must wrap to the top, not stall.
	if got, want := findAt(t, e, 1), "0:0-6"; got != want {
		t.Fatalf("wrapped find = %s, want %s", got, want)
	}

	if i, n := e.MatchPosition(); i != 1 || n != 2 {
		t.Fatalf("MatchPosition = %d of %d, want 1 of 2", i, n)
	}
}

func TestSearchFindPreviousWrapsBackwards(t *testing.T) {
	e := newTestEditor("aa\nbb aa\ncc")
	setSearch(t, e, SearchOptions{Query: "aa"})

	// Cursor starts at (0,0), before every match, so the first backwards
	// find wraps to the last one.
	if got, want := findAt(t, e, -1), "1:3-5"; got != want {
		t.Fatalf("first back = %s, want %s", got, want)
	}
	if got, want := findAt(t, e, -1), "0:0-2"; got != want {
		t.Fatalf("second back = %s, want %s", got, want)
	}
}

func TestSearchNoMatch(t *testing.T) {
	e := newTestEditor("select 1")
	setSearch(t, e, SearchOptions{Query: "nowhere"})
	if e.FindNext(1) {
		t.Fatal("FindNext reported a match for an absent term")
	}
	if n := e.MatchCount(); n != 0 {
		t.Fatalf("MatchCount = %d, want 0", n)
	}
}

func TestSearchMatchCaseAndWholeWord(t *testing.T) {
	e := newTestEditor("Order orders REORDER order")

	setSearch(t, e, SearchOptions{Query: "order"})
	if got, want := e.MatchCount(), 4; got != want {
		t.Fatalf("case-insensitive substring matches = %d, want %d", got, want)
	}

	setSearch(t, e, SearchOptions{Query: "order", MatchCase: true})
	if got, want := e.MatchCount(), 2; got != want {
		t.Fatalf("case-sensitive matches = %d, want %d", got, want)
	}

	setSearch(t, e, SearchOptions{Query: "order", WholeWord: true})
	if got, want := e.MatchCount(), 2; got != want {
		t.Fatalf("whole-word matches = %d, want %d", got, want)
	}

	setSearch(t, e, SearchOptions{Query: "order", WholeWord: true, MatchCase: true})
	if got, want := e.MatchCount(), 1; got != want {
		t.Fatalf("whole-word case-sensitive matches = %d, want %d", got, want)
	}
}

func TestSearchRegexpGroupReplacement(t *testing.T) {
	e := newTestEditor("dbo.Orders, dbo.Items")
	setSearch(t, e, SearchOptions{
		Query: `dbo\.(\w+)`, Replace: "sales.$1", Regexp: true,
	})
	if got, want := e.ReplaceAll(), 2; got != want {
		t.Fatalf("ReplaceAll = %d, want %d", got, want)
	}
	if got, want := e.Text(), "sales.Orders, sales.Items"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

// TestSearchRegexpReplacementReferences: `$` and digits is a group number
// whatever follows it, and a reference to a group the pattern does not have is
// literal text. regexp.Expand reads `$1_key` as a group named "1_key" and a
// missing group as empty, so Replace deleted the matched text.
func TestSearchRegexpReplacementReferences(t *testing.T) {
	const query = `(?P<word>[a-z]+)_id(x)?`
	for _, c := range []struct{ replace, want string }{
		{"$1_key", "order_key"},
		{"$1st", "orderst"},
		{"$1é", "orderé"},
		{"${1}_key", "order_key"},
		{"$01", "order"},
		{"$0!", "order_id!"},
		{"[$2]", "[]"}, // a group that exists but took no part in the match
		{"$3", "$3"},
		{"$5.00", "$5.00"},
		{"$10", "$10"},
		{"${3}", "${3}"},
		{"$99999999999999999999", "$99999999999999999999"},
		{"$word", "order"},
		{"${word}_key", "order_key"},
		{"$wordy", "$wordy"},
		{"${nope}", "${nope}"},
		{"$é${é}", "$é${é}"},
		{"$$1", "$1"},
		{"$$$1", "$order"},
		{"$", "$"},
		{"a$ ${ ${1", "a$ ${ ${1"},
	} {
		for _, viaSetReplacement := range []bool{false, true} {
			e := newTestEditor("order_id")
			opts := SearchOptions{Query: query, Replace: c.replace, Regexp: true}
			if viaSetReplacement {
				opts.Replace = "other"
			}
			setSearch(t, e, opts)
			if viaSetReplacement {
				e.SetReplacement(c.replace)
			}
			if got := e.SearchOpts().Replace; got != c.replace {
				t.Errorf("SearchOpts().Replace = %q, want %q as typed", got, c.replace)
			}
			if n := e.ReplaceAll(); n != 1 {
				t.Errorf("replace %q: ReplaceAll = %d, want 1", c.replace, n)
			}
			if got := e.Text(); got != c.want {
				t.Errorf("replace %q (SetReplacement %v): text = %q, want %q", c.replace, viaSetReplacement, got, c.want)
			}
		}
	}
}

// TestSearchRegexpReplacementEscapes: `\n`, `\r`, `\t` and `\\` are escapes in a
// regexp search's replacement only; any other backslash stays as typed.
func TestSearchRegexpReplacementEscapes(t *testing.T) {
	for _, c := range []struct {
		replace string
		literal bool
		want    string
	}{
		{replace: `,\n$2`, want: "a,\nb"},
		{replace: `,\r\n$2`, want: "a,\nb"}, // one line break, not two
		{replace: `,\r$2`, want: "a,\nb"},
		{replace: `\t$2`, want: "a\tb"},
		{replace: `$1\n$2`, want: "a,\nb"},
		{replace: `$\n`, want: "a$\n"},
		{replace: `\\n`, want: `a\n`},
		{replace: `\\\n`, want: "a\\\n"},
		{replace: `\\$2`, want: `a\b`},
		{replace: `\$2`, want: `a\b`},
		{replace: `\d\N\`, want: `a\d\N\`},
		{replace: `\n\t\\`, literal: true, want: `a\n\t\\`},
	} {
		e := newTestEditor("a, b")
		opts := SearchOptions{Query: `(,) (b)`, Replace: c.replace, Regexp: true}
		if c.literal {
			opts.Query, opts.Regexp = ", b", false
		}
		setSearch(t, e, opts)
		if got := e.SearchOpts().Replace; got != c.replace {
			t.Errorf("SearchOpts().Replace = %q, want %q as typed", got, c.replace)
		}
		if n := e.ReplaceAll(); n != 1 {
			t.Errorf("replace %q: ReplaceAll = %d, want 1", c.replace, n)
		}
		if got := e.Text(); got != c.want {
			t.Errorf("replace %q: text = %q, want %q", c.replace, got, c.want)
		}
	}
}

// TestSearchRegexpEscapesAreReadFromTheTemplateOnly: a backslash the group brings
// in is the document's text, not an escape.
func TestSearchRegexpEscapesAreReadFromTheTemplateOnly(t *testing.T) {
	e := newTestEditor(`C:\new`)
	setSearch(t, e, SearchOptions{Query: `(.+)`, Replace: `[$1]`, Regexp: true})
	e.ReplaceAll()
	if got, want := e.Text(), `[C:\new]`; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestSearchInvalidRegexpIsReported(t *testing.T) {
	e := newTestEditor("abc")
	if err := e.SetSearch(SearchOptions{Query: "(unclosed", Regexp: true}); err == nil {
		t.Fatal("SetSearch accepted an invalid regular expression")
	}
	if e.HasSearch() {
		t.Fatal("a failed SetSearch left a search active")
	}
	if n := e.MatchCount(); n != 0 {
		t.Fatalf("MatchCount = %d after a failed SetSearch, want 0", n)
	}
}

func TestSearchZeroWidthMatchesAreSkipped(t *testing.T) {
	e := newTestEditor("aaa\nbbb")
	setSearch(t, e, SearchOptions{Query: `x*`, Regexp: true})
	if n := e.MatchCount(); n != 0 {
		t.Fatalf("MatchCount = %d for a zero-width pattern, want 0", n)
	}
	// The real failure this guards: a zero-width match would be selectable,
	// and Find Next would then never advance past it.
	if e.FindNext(1) {
		t.Fatal("FindNext selected a zero-width match")
	}
}

func TestSearchWideRuneColumns(t *testing.T) {
	// 日本 are two columns each but one rune each: the match must be
	// reported in rune indices, or the selection lands mid-character.
	e := newTestEditor("-- 日本語 comment\nselect 日本 from t")
	setSearch(t, e, SearchOptions{Query: "日本"})
	if got, want := e.MatchCount(), 2; got != want {
		t.Fatalf("MatchCount = %d, want %d", got, want)
	}
	e.FindNext(1)
	sr, sc, _, ec := e.selectionBounds()
	if sr != 0 || sc != 3 || ec != 5 {
		t.Fatalf("first match at (%d,%d-%d), want (0,3-5)", sr, sc, ec)
	}
	if got := e.SelectedText(); got != "日本" {
		t.Fatalf("SelectedText = %q, want %q", got, "日本")
	}
}

func TestReplaceCurrentNeedsTheMatchSelected(t *testing.T) {
	e := newTestEditor("aa bb aa")
	setSearch(t, e, SearchOptions{Query: "aa", Replace: "zz"})

	// Nothing found yet: Replace must find rather than overwrite.
	if e.ReplaceCurrent() {
		t.Fatal("ReplaceCurrent replaced before anything was found")
	}
	if got := e.Text(); got != "aa bb aa" {
		t.Fatalf("text changed before a match was current: %q", got)
	}

	e.FindNext(1)
	if !e.ReplaceCurrent() {
		t.Fatal("ReplaceCurrent did not replace the current match")
	}
	if got, want := e.Text(), "zz bb aa"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	// It also advances, so a second press replaces the next one.
	if !e.ReplaceCurrent() {
		t.Fatal("ReplaceCurrent did not replace the match it advanced to")
	}
	if got, want := e.Text(), "zz bb zz"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

// The current match follows the text it is on. An index into the match list
// went stale when PrependLines inserted a match above it: MatchPosition kept the
// old ordinal, CurrentMatchPos named another line and ReplaceCurrent refused.
func TestCurrentMatchSurvivesPrependLines(t *testing.T) {
	e := newTestEditor("foo 1\nbar\nfoo 2\nfoo 3")
	setSearch(t, e, SearchOptions{Query: "foo", Replace: "baz"})
	e.FindNext(1)
	e.FindNext(1) // foo 2, line 3

	e.PrependLines("foo new", 0)
	if i, n := e.MatchPosition(); i != 3 || n != 4 {
		t.Fatalf("MatchPosition = %d of %d, want 3 of 4", i, n)
	}
	if line, col, ok := e.CurrentMatchPos(); !ok || line != 4 || col != 1 {
		t.Fatalf("CurrentMatchPos = %d,%d,%v, want 4,1,true", line, col, ok)
	}
	if !e.ReplaceCurrent() {
		t.Fatal("ReplaceCurrent refused the match the selection is on")
	}
	if got, want := e.Text(), "foo new\nfoo 1\nbar\nbaz 2\nfoo 3"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

// Alt+Up keeps the selection on the moved line. With the current match held as
// an index (or as a row and columns), it named the other "foo" now on the old
// row, ReplaceCurrent refused, and goSSMS's Replace fell back to Find Next and
// jumped past the match the user had selected.
func TestCurrentMatchSurvivesMoveLinesUp(t *testing.T) {
	e := newTestEditor("foo a\nfoo b")
	setSearch(t, e, SearchOptions{Query: "foo", Replace: "baz"})
	e.FindNext(1)
	e.FindNext(1) // foo b, line 2

	e.MoveLinesUp()
	if got, want := e.Text(), "foo b\nfoo a"; got != want {
		t.Fatalf("MoveLinesUp left %q, want %q", got, want)
	}
	if i, n := e.MatchPosition(); i != 1 || n != 2 {
		t.Fatalf("MatchPosition = %d of %d, want 1 of 2", i, n)
	}
	if line, col, ok := e.CurrentMatchPos(); !ok || line != 1 || col != 1 {
		t.Fatalf("CurrentMatchPos = %d,%d,%v, want 1,1,true", line, col, ok)
	}
	if !e.ReplaceCurrent() {
		t.Fatal("ReplaceCurrent refused the match the selection is on")
	}
	if got, want := e.Text(), "baz b\nfoo a"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

// An edit that drops the selection leaves no current match: MatchPosition reads
// "0 of n" and Replace finds again instead of replacing.
func TestNoCurrentMatchAfterSelectionDropped(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(e *Editor)
		n    int
	}{
		{"DuplicateLines", func(e *Editor) { e.DuplicateLines() }, 3},
		{"SetText", func(e *Editor) { e.SetText("foo x\nfoo y\nfoo z") }, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor("foo a\nfoo b")
			setSearch(t, e, SearchOptions{Query: "foo", Replace: "baz"})
			e.FindNext(1)
			tc.edit(e)
			before := e.Text()
			if i, n := e.MatchPosition(); i != 0 || n != tc.n {
				t.Fatalf("MatchPosition = %d of %d, want 0 of %d", i, n, tc.n)
			}
			if _, _, ok := e.CurrentMatchPos(); ok {
				t.Fatal("CurrentMatchPos reports a current match")
			}
			if e.ReplaceCurrent() {
				t.Fatal("ReplaceCurrent replaced with no match current")
			}
			if got := e.Text(); got != before {
				t.Fatalf("text changed to %q", got)
			}
			e.FindNext(1)
			if i, _ := e.MatchPosition(); i == 0 {
				t.Fatal("FindNext did not make a match current")
			}
		})
	}
}

func TestReplaceAllIsOneUndoStep(t *testing.T) {
	original := "a a a\na a a\na a a"
	e := newTestEditor(original)
	setSearch(t, e, SearchOptions{Query: "a", Replace: "b"})

	if got, want := e.ReplaceAll(), 9; got != want {
		t.Fatalf("ReplaceAll = %d, want %d", got, want)
	}
	if got, want := e.Text(), "b b b\nb b b\nb b b"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}

	e.Undo()
	if got := e.Text(); got != original {
		t.Fatalf("one Undo left %q, want the original %q", got, original)
	}
}

func TestReplaceAllLongerReplacementKeepsOffsets(t *testing.T) {
	// Replacing left-to-right with a longer string shifts the offsets of
	// the matches still to come on the same line; right-to-left doesn't.
	e := newTestEditor("x x x")
	setSearch(t, e, SearchOptions{Query: "x", Replace: "yyyy"})
	if got, want := e.ReplaceAll(), 3; got != want {
		t.Fatalf("ReplaceAll = %d, want %d", got, want)
	}
	if got, want := e.Text(), "yyyy yyyy yyyy"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestReplaceAllInSelection(t *testing.T) {
	e := newTestEditor("a one\na two\na three")
	// Select from (0,2) to (1,5): "one\na two".
	e.selecting = true
	e.selAnchorRow, e.selAnchorCol = 0, 2
	e.cursorRow, e.cursorCol = 1, 5

	setSearch(t, e, SearchOptions{Query: "a", Replace: "Z", InSelection: true})
	if got, want := e.ReplaceAll(), 1; got != want {
		t.Fatalf("ReplaceAll in selection = %d, want %d", got, want)
	}
	if got, want := e.Text(), "a one\nZ two\na three"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestReplaceAllInSelectionWithNoSelectionDoesNothing(t *testing.T) {
	// The dangerous failure mode: "Selection only" with nothing selected
	// falling back to replacing the whole document.
	e := newTestEditor("a a a")
	setSearch(t, e, SearchOptions{Query: "a", Replace: "Z", InSelection: true})
	if got := e.ReplaceAll(); got != 0 {
		t.Fatalf("ReplaceAll = %d with no selection, want 0", got)
	}
	if got, want := e.Text(), "a a a"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestSearchReadOnlyEditorRefusesReplacement(t *testing.T) {
	e := newTestEditor("a a")
	e.SetReadOnly(true)
	setSearch(t, e, SearchOptions{Query: "a", Replace: "b"})
	e.FindNext(1)
	if e.ReplaceCurrent() || e.ReplaceAll() != 0 {
		t.Fatal("a read-only editor was modified by find/replace")
	}
	if got, want := e.Text(), "a a"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestSearchRescansAfterEdit(t *testing.T) {
	e := newTestEditor("foo\nbar")
	setSearch(t, e, SearchOptions{Query: "foo"})
	if got := e.MatchCount(); got != 1 {
		t.Fatalf("MatchCount = %d, want 1", got)
	}
	e.SetText("foo foo\nfoo")
	if got := e.MatchCount(); got != 3 {
		t.Fatalf("MatchCount after edit = %d, want 3 — the match cache went stale", got)
	}
}

func TestSearchMatchSpansForLine(t *testing.T) {
	e := newTestEditor("x\nab ab\nx\nab")
	setSearch(t, e, SearchOptions{Query: "ab"})
	spans := e.matchSpansForLine(1)
	if len(spans) != 2 || spans[0].startCol != 0 || spans[1].startCol != 3 {
		t.Fatalf("row 1 spans = %+v, want two at cols 0 and 3", spans)
	}
	if got := e.matchSpansForLine(0); got != nil {
		t.Fatalf("row 0 spans = %+v, want none", got)
	}
	if got := e.matchSpansForLine(3); len(got) != 1 {
		t.Fatalf("row 3 spans = %+v, want one", got)
	}
}

func TestClearSearchDropsMatches(t *testing.T) {
	e := newTestEditor("a a a")
	setSearch(t, e, SearchOptions{Query: "a"})
	e.ClearSearch()
	if e.HasSearch() || e.MatchCount() != 0 || e.matchSpansForLine(0) != nil {
		t.Fatal("ClearSearch left search state behind")
	}
}

func TestSearchFindsInLongLineScrollsHorizontally(t *testing.T) {
	e := newTestEditor(strings.Repeat("x", 200) + "needle")
	e.SetBounds(0, 0, 40, 5)
	setSearch(t, e, SearchOptions{Query: "needle"})
	if !e.FindNext(1) {
		t.Fatal("FindNext found nothing")
	}
	if e.scrollCol == 0 {
		t.Fatal("a match past the right edge did not scroll into view")
	}
	if col := e.cursorDisplayCol(); col < e.scrollCol || col >= e.scrollCol+40 {
		t.Fatalf("cursor column %d outside the visible window [%d,%d)", col, e.scrollCol, e.scrollCol+40)
	}
}

// Match bounds are rune indices, not byte offsets. Every position Editor
// works in is a rune index, so a byte offset reaching one of them lands
// mid-character on the first non-ASCII line: the match would be reported
// short and a replacement would cut a rune in half.
func TestSearchReportsRuneIndicesOnNonASCIILines(t *testing.T) {
	// "héllo wörlo" — a two-byte rune before each match.
	e := newTestEditor("héllo wörlo")
	setSearch(t, e, SearchOptions{Query: "o"})
	spans := e.matchSpansForLine(0)
	if len(spans) != 2 {
		t.Fatalf("spans = %+v, want two", spans)
	}
	// Rune indices: h0 é1 l2 l3 o4 ' '5 w6 ö7 r8 l9 o10.
	if spans[0].startCol != 4 || spans[0].endCol != 5 {
		t.Errorf("first span = %+v, want cols 4-5", spans[0])
	}
	if spans[1].startCol != 10 || spans[1].endCol != 11 {
		t.Errorf("second span = %+v, want cols 10-11 — byte offsets leaked through", spans[1])
	}
}

// ASCII and non-ASCII lines take different paths through the offset
// conversion. A document mixing them must not carry one line's mapping into
// the next.
func TestSearchMixesASCIIAndNonASCIILines(t *testing.T) {
	e := newTestEditor("aXa\néXé\naXa")
	setSearch(t, e, SearchOptions{Query: "X"})
	for row := range 3 {
		spans := e.matchSpansForLine(row)
		if len(spans) != 1 || spans[0].startCol != 1 || spans[0].endCol != 2 {
			t.Errorf("row %d spans = %+v, want one at cols 1-2", row, spans)
		}
	}
}

// A replacement is applied at the reported bounds, so bounds that are off by
// the multi-byte prefix corrupt the line rather than merely mis-highlighting
// it.
func TestSearchReplacesCorrectlyOnNonASCIILines(t *testing.T) {
	e := newTestEditor("ééfooéé")
	setSearch(t, e, SearchOptions{Query: "foo", Replace: "bar"})
	if n := e.ReplaceAll(); n != 1 {
		t.Fatalf("ReplaceAll replaced %d, want 1", n)
	}
	if got, want := e.Text(), "éébaréé"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

// BenchmarkSearchScanASCII is the measurement behind skipping the byte-to-rune
// map for pure-ASCII lines: a full rescan of a large T-SQL script, which is
// what an edit forces on the next Draw. The mapping is the identity for every
// line here, and building it allocated len(line)+1 ints per line per scan.
func BenchmarkSearchScanASCII(b *testing.B) {
	e := NewEditor(nil)
	e.SetText(benchScript(5000))
	if err := e.SetSearch(SearchOptions{Query: "col1"}); err != nil {
		b.Fatalf("SetSearch: %v", err)
	}

	b.ResetTimer()
	for b.Loop() {
		e.search.scanned = false
		e.scanMatches()
	}
}

// The same scan over lines that do need the mapping, bounding what the
// non-ASCII path still costs.
func BenchmarkSearchScanNonASCII(b *testing.B) {
	e := NewEditor(nil)
	e.SetText(strings.ReplaceAll(benchScript(5000), "SomeTable", "TabelleÜber"))
	if err := e.SetSearch(SearchOptions{Query: "col1"}); err != nil {
		b.Fatalf("SetSearch: %v", err)
	}

	b.ResetTimer()
	for b.Loop() {
		e.search.scanned = false
		e.scanMatches()
	}
}

// TestSearchIncrementalScanMatchesFullScan is the reference-implementation
// check behind scanMatches' resume path, the shape
// TestPrefixStatesMatchFullScan uses for prefixStates: after every edit in a
// scripted series, the incrementally maintained match list must equal the one
// a from-scratch scan of the same text produces. A splice that leaves a stale
// entry, or that breaks the by-row ordering matchSpansForLine binary-searches,
// shows up here and nowhere else.
func TestSearchIncrementalScanMatchesFullScan(t *testing.T) {
	const script = "SELECT col1 FROM t\nWHERE col1 = col1\n-- nothing here\ncol1\n\nfinal col1 line"

	edits := []struct {
		name string
		do   func(e *Editor)
	}{
		{"type into a line with matches", func(e *Editor) {
			e.cursorRow, e.cursorCol = 1, 0
			e.insertRune('x')
		}},
		{"type into line 0", func(e *Editor) {
			e.cursorRow, e.cursorCol = 0, 0
			e.insertRune('y')
		}},
		{"type a match into an empty line", func(e *Editor) {
			e.cursorRow, e.cursorCol = 4, 0
			for _, r := range "col1 col1" {
				e.insertRune(r)
			}
		}},
		{"break a match apart", func(e *Editor) {
			e.cursorRow, e.cursorCol = 3, 3
			e.backspace()
		}},
		{"split a line in two", func(e *Editor) {
			e.cursorRow, e.cursorCol = 1, 6
			e.insertNewline()
		}},
		{"undo the split", func(e *Editor) { e.Undo() }},
		{"type on a non-ASCII line", func(e *Editor) {
			e.cursorRow, e.cursorCol = 2, 0
			for _, r := range "üü col1 " {
				e.insertRune(r)
			}
		}},
		{"type through HandleKey, deep in the document", func(e *Editor) {
			e.cursorRow, e.cursorCol = 5, 0
			e.HandleKey(tuikittest.Rune('z', tcell.ModNone))
		}},
		{"undo it", func(e *Editor) {
			// pushUndoLocal's span is the edited row plus one either side, so
			// this undo is a replaceRange of three lines that leaves the line
			// count alone and dirtyFrom above zero — the mutation a resume
			// keyed on dirtyFrom alone would mistake for a one-line edit.
			e.Undo()
		}},
		{"replace the current match", func(e *Editor) {
			e.cursorRow, e.cursorCol = 0, 0
			e.search.found = false
			e.FindNext(1)
			e.ReplaceCurrent()
		}},
	}

	e := newTestEditor(script)
	setSearch(t, e, SearchOptions{Query: "col1", Replace: "colN"})
	e.scanMatches()

	for _, edit := range edits {
		edit.do(e)
		got := slices.Clone(e.scanMatches())

		ref := newTestEditor(e.Text())
		setSearch(t, ref, SearchOptions{Query: "col1", Replace: "colN"})
		want := ref.scanMatches()

		if !slices.Equal(got, want) {
			t.Fatalf("after %s: matches = %v, want %v (text %q)", edit.name, got, want, e.Text())
		}
		if !slices.IsSortedFunc(got, func(a, b searchMatch) int { return a.row - b.row }) {
			t.Fatalf("after %s: match list is not sorted by row: %v", edit.name, got)
		}
	}
}

// TestSearchResumesOnEveryDescribableEdit pins the resume path itself: the
// differential test above passes whether or not an edit takes it, since the full
// scan is always correct. Row 0 is changed behind the Document's back, so only a
// full scan would drop its match; an edit below it, line count changed or not,
// must keep it (OP1: a full scan per Enter cost 132 ms at 20,000 lines).
func TestSearchResumesOnEveryDescribableEdit(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(e *Editor)
	}{
		{"type", func(e *Editor) { e.cursorRow, e.cursorCol = 2, 6; e.insertRune('x') }},
		{"Enter", func(e *Editor) { e.cursorRow, e.cursorCol = 2, 2; e.insertNewline() }},
		{"joining Backspace", func(e *Editor) { e.cursorRow, e.cursorCol = 3, 0; e.backspace() }},
		{"Enter, then undo", func(e *Editor) { e.cursorRow, e.cursorCol = 2, 2; e.insertNewline(); e.scanMatches(); e.Undo() }},
	} {
		e := newTestEditor("col1 a\ncol1 b\ncol1 c\ncol1 d")
		setSearch(t, e, SearchOptions{Query: "col1"})
		e.scanMatches()
		e.doc.lines[0] = []rune("zzzzzz") // unversioned: invisible to a resume
		tc.do(e)
		got := e.scanMatches()
		if len(got) == 0 || got[0].row != 0 {
			t.Errorf("%s: matches = %v, want the stale row-0 match kept (a full scan dropped it)", tc.name, got)
		}
		want := []int{0, 1}
		for row := range e.doc.Len() {
			if row > 1 {
				for range strings.Count(string(e.doc.Line(row)), "col1") {
					want = append(want, row)
				}
			}
		}
		var rows []int
		for _, m := range got {
			rows = append(rows, m.row)
		}
		if !slices.Equal(rows, want) {
			t.Errorf("%s: match rows = %v, want %v (text %q)", tc.name, rows, want, e.Text())
		}
	}
}

// BenchmarkSearchTypingWithMatches is the measurement behind the resume path:
// a keystroke with a search active, which is what every keystroke costs once
// the user has run a single Find — nothing clears the search when the dialog
// closes. Before the resume, this was a full regexp sweep of the document per
// character: 6.3 ms at 1,000 lines, 123 ms at 20,000.
func BenchmarkSearchTypingWithMatches(b *testing.B) {
	for _, n := range []int{1000, 5000, 20000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			e := NewEditor(nil)
			e.SetText(benchScript(n))
			if err := e.SetSearch(SearchOptions{Query: "col1"}); err != nil {
				b.Fatalf("SetSearch: %v", err)
			}
			e.scanMatches()

			// The caret moves down the document so no single line grows by one
			// rune per iteration, which would end up measuring a huge line.
			row := 0
			b.ResetTimer()
			for b.Loop() {
				e.cursorRow, e.cursorCol = row, 0
				e.insertRune('x')
				e.scanMatches()
				row++
				if row >= e.doc.Len() {
					row = 0
				}
			}
		})
	}
}

// BenchmarkSearchEnterWithMatches is BenchmarkSearchTypingWithMatches for a
// line-count change: Enter, then a joining Backspace, so the document keeps its
// size. Before the span resume, each was a full sweep (132 ms at 20,000 lines).
func BenchmarkSearchEnterWithMatches(b *testing.B) {
	for _, n := range []int{1000, 20000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			e := NewEditor(nil)
			e.SetText(benchScript(n))
			if err := e.SetSearch(SearchOptions{Query: "col1"}); err != nil {
				b.Fatalf("SetSearch: %v", err)
			}
			e.scanMatches()
			row := 0
			b.ResetTimer()
			for b.Loop() {
				e.cursorRow, e.cursorCol = row, 0
				e.insertNewline()
				e.scanMatches()
				e.backspace()
				e.scanMatches()
				row = (row + 1) % (e.doc.Len() - 1)
			}
		})
	}
}

// matchTexts returns every match of the active search as its text, in order.
func matchTexts(e *Editor) []string {
	var out []string
	for _, m := range e.scanMatches() {
		out = append(out, string(e.doc.Line(m.row)[m.startCol:m.endCol]))
	}
	return out
}

// Whole word is the editor's word definition (core.IsWordRune), not RE2's
// ASCII \b: wrapped in \b, a term starting with a sigil needed a *word* rune
// beside it, and one ending in a non-ASCII letter never had a boundary.
func TestSearchWholeWordSigilsAndNonASCII(t *testing.T) {
	for _, tc := range []struct {
		text, query string
		regexp      bool
		want        []string
	}{
		{"WHERE x = @id AND y=@id\n@id", "@id", false, []string{"@id", "@id", "@id"}},
		{"SELECT @identity, x@id", "@id", false, nil},
		{"FROM #tmp t JOIN (#tmp)", "#tmp", false, []string{"#tmp", "#tmp"}},
		{"SELECT @@ROWCOUNT;IF @@ROWCOUNT=0", "@@ROWCOUNT", false, []string{"@@ROWCOUNT", "@@ROWCOUNT"}},
		{"id identity xid id_x id", "id", false, []string{"id", "id"}},
		{"SELECT café FROM t WHERE cafés = 1", "café", false, []string{"café"}},
		{"Société, Sociétés", "société", false, []string{"Société"}},
		// The first candidate "ab" (followed by "c") is rejected; a FindAll walk
		// resumed after it and lost the valid overlapping "bc".
		{"abc", `ab|bc|b`, true, nil},
		{"abc-", `abc|bc`, true, []string{"abc"}},
		{"xabc-", `abc|bc`, true, nil},
		// "@abc" has a word rune before it; "abc" inside it has "@" before it.
		{"x@abc", `@abc|abc`, true, []string{"abc"}},
		{"-x@ab-", `x@ab|@ab`, true, []string{"x@ab"}},
		{"@id = @idx", `@\w+`, true, []string{"@id", "@idx"}},
		// Anchored: filtered FindAll, `^` never satisfied mid-line.
		{"GO GO", `^GO`, true, []string{"GO"}},
		{"GOX GO", `^GO`, true, nil},
		// A tail search resumed at the second "-" would see it at start of text.
		{"--", `^-`, true, []string{"-"}},
	} {
		e := newTestEditor(tc.text)
		setSearch(t, e, SearchOptions{Query: tc.query, Regexp: tc.regexp, WholeWord: true})
		if got := matchTexts(e); !slices.Equal(got, tc.want) {
			t.Errorf("whole-word %q in %q = %q, want %q", tc.query, tc.text, got, tc.want)
		}
	}
}

// A rejected candidate must not hide an overlapping whole-word match.
func TestSearchWholeWordRejectionResumesInsideTheCandidate(t *testing.T) {
	e := newTestEditor("xab-")
	setSearch(t, e, SearchOptions{Query: `xa|ab-|b`, Regexp: true, WholeWord: true})
	// "xa" is followed by "b" (rejected); "ab-" starts after a word rune
	// (rejected); "b" is after "a" (rejected). Nothing is whole-word here, but
	// the walk must reach "b" at all: an end-resume would skip from "xa" to "b-".
	if got := matchTexts(e); got != nil {
		t.Fatalf("matches = %q, want none", got)
	}

	e = newTestEditor("a-bc d")
	setSearch(t, e, SearchOptions{Query: `a-b|bc`, Regexp: true, WholeWord: true})
	// "a-b" is followed by "c": rejected. "bc" starts after "-": valid, and it
	// overlaps the rejected candidate.
	if got, want := matchTexts(e), []string{"bc"}; !slices.Equal(got, want) {
		t.Fatalf("matches = %q, want %q", got, want)
	}
}

func TestSearchRegexpReplaceUsesLineContext(t *testing.T) {
	for _, tc := range []struct {
		text, query, repl, want string
		n                       int
	}{
		{"running", `\Bing`, "ed", "runned", 1},
		{"mail bob@example now", `(\w+)@(\w+)`, "$2.$1", "mail example.bob now", 1},
		{"    SELECT 1", `^\s+`, "", "SELECT 1", 1},
		{"a@b, c@d", `(\w)@(\w)`, "$2@$1", "b@a, d@c", 2},
		// `$` sees the original line: replacing right to left must not let the
		// first match see the already-rewritten tail.
		{"ab ab", `ab$|ab`, "[$0]", "[ab] [ab]", 2},
		// An alternative matching inside the match text was substituted twice.
		{"aXa", `aXa|a`, "<$0>", "<aXa>", 1},
	} {
		e := newTestEditor(tc.text)
		setSearch(t, e, SearchOptions{Query: tc.query, Replace: tc.repl, Regexp: true})
		if n := e.ReplaceAll(); n != tc.n {
			t.Errorf("%q in %q: ReplaceAll = %d, want %d", tc.query, tc.text, n, tc.n)
		}
		if got := e.Text(); got != tc.want {
			t.Errorf("%q in %q: text = %q, want %q", tc.query, tc.text, got, tc.want)
		}
	}
}

func TestSearchRegexpReplaceCurrentUsesLineContext(t *testing.T) {
	e := newTestEditor("running")
	setSearch(t, e, SearchOptions{Query: `\Bing`, Replace: "ed", Regexp: true})
	e.FindNext(1)
	if !e.ReplaceCurrent() {
		t.Fatal("ReplaceCurrent reported nothing replaced")
	}
	if got, want := e.Text(), "runned"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

// A match that is not a match of its line any more is not replaced, and is not
// counted: the old path counted it, pushed an undo step and changed nothing.
func TestSearchRegexpReplaceOfANonMatchIsNotReplaced(t *testing.T) {
	e := newTestEditor("running")
	setSearch(t, e, SearchOptions{Query: `\Bing`, Replace: "ed", Regexp: true})
	stale := searchMatch{row: 0, startCol: 0, endCol: 3}
	if _, ok := e.search.replacementFor(stale, e.search.submatchesOf(e.doc.Line(0))); ok {
		t.Fatal("replacementFor accepted a span that is not a match of the line")
	}
}

// FindAtCursor selects the match under the caret — in the middle of it, just
// past its end, or under a selection of it — where FindNext(1) skipped that
// match and selected the next occurrence (Ctrl+F3 on a word landed on its
// second appearance).
func TestFindAtCursorSelectsTheMatchUnderTheCaret(t *testing.T) {
	sel := func(e *Editor) string {
		sr, sc, _, ec := e.selectionBounds()
		return strconv.Itoa(sr) + ":" + strconv.Itoa(sc) + "-" + strconv.Itoa(ec)
	}
	for _, tc := range []struct {
		name        string
		setup       func(e *Editor)
		want        string
		wantOrdinal int
	}{
		{"caret mid-word", func(e *Editor) { e.SelectRange(0, 9, 0, 9) }, "0:7-10", 2},
		{"caret just past the word", func(e *Editor) { e.SelectRange(0, 10, 0, 10) }, "0:7-10", 2},
		{"caret at the word's start", func(e *Editor) { e.SelectRange(0, 7, 0, 7) }, "0:7-10", 2},
		{"word selected", func(e *Editor) { e.SelectRange(0, 7, 0, 10) }, "0:7-10", 2},
		{"caret on no match", func(e *Editor) { e.SelectRange(0, 4, 0, 4) }, "0:7-10", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor("foo is foo\nfoo")
			tc.setup(e)
			setSearch(t, e, SearchOptions{Query: "foo", WholeWord: true})
			if !e.FindAtCursor() {
				t.Fatal("FindAtCursor found nothing")
			}
			if got := sel(e); got != tc.want {
				t.Errorf("selection = %s, want %s", got, tc.want)
			}
			if i, _ := e.MatchPosition(); i != tc.wantOrdinal {
				t.Errorf("match ordinal = %d, want %d", i, tc.wantOrdinal)
			}
		})
	}
}

// Two matches touching at the caret: the one containing it wins, as
// WordAtCursor takes the word to the caret's right.
func TestFindAtCursorPrefersTheMatchContainingTheCaret(t *testing.T) {
	e := newTestEditor("abab")
	e.SelectRange(0, 2, 0, 2)
	setSearch(t, e, SearchOptions{Query: "ab"})
	e.FindAtCursor()
	if sr, sc, _, ec := e.selectionBounds(); sr != 0 || sc != 2 || ec != 4 {
		t.Fatalf("selection = %d:%d-%d, want 0:2-4", sr, sc, ec)
	}
}

// FindSelected takes only a selection that is exactly a match, in scope, and
// otherwise leaves the selection alone.
func TestFindSelectedTakesOnlyAnExactMatch(t *testing.T) {
	for _, tc := range []struct {
		name           string
		sr, sc, er, ec int
		want           bool
	}{
		{"exact", 0, 4, 0, 7, true},
		{"exact, selected backwards", 0, 7, 0, 4, true},
		{"part of a match", 0, 4, 0, 6, false},
		{"more than a match", 0, 3, 0, 7, false},
		{"across lines", 0, 4, 1, 3, false},
		{"no selection", 0, 4, 0, 4, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor("foo foo\nfoo")
			e.SelectRange(tc.sr, tc.sc, tc.er, tc.ec)
			setSearch(t, e, SearchOptions{Query: "foo"})
			before := e.SelectedText()
			if got := e.FindSelected(); got != tc.want {
				t.Fatalf("FindSelected = %v, want %v", got, tc.want)
			}
			wantPos := 0
			if tc.want {
				wantPos = 2
			}
			if i, _ := e.MatchPosition(); i != wantPos {
				t.Errorf("match ordinal = %d, want %d", i, wantPos)
			}
			if got := e.SelectedText(); got != before {
				t.Errorf("selection = %q, want %q kept", got, before)
			}
		})
	}

	e := newTestEditor("foo foo\nfoo")
	e.SelectRange(0, 0, 0, 3)
	setSearch(t, e, SearchOptions{Query: "foo", InSelection: true})
	e.SelectRange(1, 0, 1, 3)
	if e.FindSelected() {
		t.Error("FindSelected took a match outside the search's scope")
	}
}

func TestSetReplacementKeepsMatchState(t *testing.T) {
	e := NewEditor(nil)
	e.SetBounds(0, 0, 80, 24)
	e.SetText("aa aa aa")
	if err := e.SetSearch(SearchOptions{Query: "aa", Replace: "X"}); err != nil {
		t.Fatal(err)
	}
	e.FindNext(1)
	i0, n0 := e.MatchPosition()
	e.SetReplacement("Y")
	if i, n := e.MatchPosition(); i != i0 || n != n0 || e.SelectedText() != "aa" {
		t.Fatalf("match state changed: %d/%d sel=%q", i, n, e.SelectedText())
	}
	if !e.ReplaceCurrent() || e.Text() != "Y aa aa" {
		t.Fatalf("text = %q", e.Text())
	}
}
