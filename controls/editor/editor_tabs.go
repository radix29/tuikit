package editor

import (
	"slices"

	"github.com/radix29/tuikit/core"
)

// ---------------------------------------------------------------------------
// Tabs: kept as text, drawn as blanks, and expanded only where they are code
// ---------------------------------------------------------------------------

// DataSpans returns the spans of document line row whose tabs are data, such as
// a string literal's or a quoted name's; every other tab on the line is code.
// The spans are in order and don't overlap. See SetTabExpansion.
type DataSpans func(doc *Document, row int) []LineSpan

// SetTabExpansion makes text entering the editor (SetText, Paste, a
// replacement, a completion) have its tabs replaced by IndentWidth spaces, except
// inside the spans data reports for the line they land on: there a tab is part of
// a value, and spaces would change it. nil, the default, keeps every tab: with no
// language to tell code from data, all of it is data.
//
// A kept tab is drawn as IndentWidth blank columns wherever it falls, not to a
// tab stop, so kept and expanded tabs look the same.
//
// Call it before SetText, as SetIndentWidth: text already in the editor stays.
func (e *Editor) SetTabExpansion(data DataSpans) { e.dataSpans = data }

// textSpan is a stretch of the document's text, from (row, col) up to (endRow,
// endCol).
type textSpan struct{ row, col, endRow, endCol int }

// colRange is the runes [lo, hi) of one line.
type colRange struct{ lo, hi int }

// expandTabsIn returns line row of doc with the code tabs in ranges, which are in
// order and don't overlap, replaced by the indent width's spaces, and whether
// there were any. Each range's hi (not its lo) is moved to where it is in the
// result. The line itself is returned, not a copy, when there is nothing to
// replace.
func (e *Editor) expandTabsIn(doc *Document, row int, ranges []colRange) (nl []rune, changed bool) {
	line := doc.Line(row)
	if e.dataSpans == nil || !slices.ContainsFunc(ranges, func(r colRange) bool {
		return slices.Contains(line[r.lo:r.hi], '\t')
	}) {
		return line, false
	}
	spans := e.dataSpans(doc, row)
	nl = make([]rune, 0, len(line)+e.indentWidth)
	for i, r := range line {
		for len(spans) > 0 && i >= spans[0].Start+spans[0].Len {
			spans = spans[1:]
		}
		for len(ranges) > 0 && i >= ranges[0].hi {
			ranges[0].hi = len(nl)
			ranges = ranges[1:]
		}
		if r != '\t' || len(ranges) == 0 || i < ranges[0].lo || (len(spans) > 0 && i >= spans[0].Start) {
			nl = append(nl, r)
			continue
		}
		for range e.indentWidth {
			nl = append(nl, ' ')
		}
		changed = true
	}
	for i := range ranges {
		ranges[i].hi = len(nl) // they end with the line
	}
	return nl, changed
}

// expandNewLines expands the code tabs of lines, which are about to replace the
// document's from row down, in place. The text above row decides what the first
// of them begins inside.
func (e *Editor) expandNewLines(row int, lines [][]rune) {
	if e.dataSpans == nil || !slices.ContainsFunc(lines, func(l []rune) bool { return slices.Contains(l, '\t') }) {
		return
	}
	// A scratch document, so replaceLines can still compare the result with what
	// is there before changing anything.
	doc := newDocument()
	doc.setLines(slices.Concat(e.doc.Lines()[:row], lines))
	for i := range lines {
		lines[i], _ = e.expandTabsIn(doc, row+i, []colRange{{0, len(lines[i])}})
	}
}

// expandInserted expands the code tabs of the text just inserted at spans, which
// are in order and don't overlap, and moves each span's end (not its start) to
// where it is afterwards. The caller's undo step must cover their rows.
func (e *Editor) expandInserted(spans []textSpan) {
	if e.dataSpans == nil {
		return
	}
	// All worked out before the first is stored, so the lexer states dataSpans
	// reads are computed once.
	top := spans[0].row
	with := slices.Clone(e.doc.Lines()[top : spans[len(spans)-1].endRow+1])
	changed := false
	var ranges []colRange
	for i, line := range with {
		row := top + i
		for spans[0].endRow < row {
			spans = spans[1:]
		}
		ranges = ranges[:0]
		for _, s := range spans {
			if s.row > row {
				break
			}
			r := colRange{0, len(line)}
			if s.row == row {
				r.lo = s.col
			}
			if s.endRow == row {
				r.hi = s.endCol
			}
			ranges = append(ranges, r)
		}
		nl, ch := e.expandTabsIn(e.doc, row, ranges)
		with[i] = nl
		changed = changed || ch
		for j, r := range ranges {
			if spans[j].endRow == row {
				spans[j].endCol = r.hi
			}
		}
	}
	switch {
	case !changed:
	case len(with) == 1:
		e.doc.setLine(top, with[0])
	default:
		e.doc.replaceRange(top, len(with), with)
	}
}

// expandInsertedAt is expandInserted for one stretch of text, and returns the
// column its end moved to.
func (e *Editor) expandInsertedAt(row, col, endRow, endCol int) int {
	span := []textSpan{{row, col, endRow, endCol}}
	e.expandInserted(span)
	return span[0].endCol
}

// tabCols is how many columns the characters core measures as none take: a tab,
// and under marks (SetMarkInvisibles) a zero-width invisible, drawn as a mark.
// Its methods are core's rune-index <-> column conversions for text that may hold
// them. None of them ever joins a grapheme cluster, so each method works from one
// to the next, with core measuring what lies between. Everything in this package
// that measures document text goes through them.
type tabCols struct {
	tab   int
	marks bool
}

// isInvisible reports whether SetMarkInvisibles marks r: a zero-width invisible,
// or the no-break space or its narrow form.
func isInvisible(r rune) bool { return r == '\u00A0' || r == '\u202F' || isZeroWidthInvisible(r) }

// isZeroWidthInvisible reports whether r is an invisible that core gives no
// column. The no-break spaces have one already. U+200C and U+200D are left out:
// scripts and emoji sequences need them, and U+200D joins a cluster.
func isZeroWidthInvisible(r rune) bool {
	switch {
	case r < 0x20:
		return r != '\t'
	case r < 0x7F:
		return false
	case r <= 0x9F: // DEL and the C1 controls
		return true
	}
	switch r {
	case '\u00AD', // soft hyphen
		'\u200B',           // zero-width space
		'\u200E', '\u200F', // direction marks
		'\u202A', '\u202B', '\u202C', '\u202D', '\u202E', // direction embeddings and overrides
		'\u2060',                               // word joiner
		'\u2066', '\u2067', '\u2068', '\u2069', // direction isolates
		'\uFEFF': // byte order mark
		return true
	}
	return false
}

// own reports whether r is measured here rather than by core.
func (t tabCols) own(r rune) bool { return r == '\t' || t.marks && isZeroWidthInvisible(r) }

// ownWidth is the columns r takes, for an r that own reports.
func (t tabCols) ownWidth(r rune) int {
	if r == '\t' {
		return t.tab
	}
	return 1
}

// nextOwn is the index of line's first rune that own reports, or -1.
func (t tabCols) nextOwn(line []rune) int {
	if !t.marks {
		return slices.Index(line, '\t')
	}
	return slices.IndexFunc(line, t.own)
}

// graphemeAt is core.GraphemeAt.
func (t tabCols) graphemeAt(line []rune, i int) (end, width int) {
	if i >= 0 && i < len(line) && t.own(line[i]) {
		return i + 1, t.ownWidth(line[i])
	}
	return core.GraphemeAt(line, i)
}

// runesWidth is core.RunesWidth.
func (t tabCols) runesWidth(line []rune) int {
	w := 0
	for {
		i := t.nextOwn(line)
		if i < 0 {
			return w + core.RunesWidth(line)
		}
		w += core.RunesWidth(line[:i]) + t.ownWidth(line[i])
		line = line[i+1:]
	}
}

// columnOfRune is core.ColumnOfRune.
func (t tabCols) columnOfRune(line []rune, idx int) int {
	col := 0
	for {
		i := t.nextOwn(line[:min(max(idx, 0), len(line))])
		if i < 0 {
			return col + core.ColumnOfRune(line, idx)
		}
		col += core.RunesWidth(line[:i]) + t.ownWidth(line[i])
		line, idx = line[i+1:], idx-i-1
	}
}

// runeIndexAtColumn is core.RuneIndexAtColumn.
func (t tabCols) runeIndexAtColumn(line []rune, col int) int {
	i, _ := t.clusterAtColumn(line, col)
	return i
}

// clusterAtColumn is core.ClusterAtColumn.
func (t tabCols) clusterAtColumn(line []rune, col int) (idx, start int) {
	// core counts them as nothing, so it answers at or past the right place: with
	// none up to there it is the right place, found without reading the rest of
	// a long line on every row drawn.
	if j, c := core.ClusterAtColumn(line, col); t.nextOwn(line[:min(j+1, len(line))]) < 0 {
		return j, c
	}
	for {
		i := t.nextOwn(line)
		if i < 0 {
			j, c := core.ClusterAtColumn(line, col-start)
			return idx + j, start + c
		}
		w := core.RunesWidth(line[:i])
		if col < start+w {
			j, c := core.ClusterAtColumn(line[:i], col-start)
			return idx + j, start + c
		}
		own := t.ownWidth(line[i])
		if col < start+w+own {
			return idx + i, start + w
		}
		idx, start = idx+i+1, start+w+own
		line = line[i+1:]
	}
}
