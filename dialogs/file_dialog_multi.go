package dialogs

import (
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/gokit/slicex"
	"github.com/radix29/tuikit/core"
)

// selectAllChord marks every file of the listing in a multi-select Open.
var selectAllChord = core.MustParseChord("Ctrl+A")

// ShowOpenMulti is ShowOpen picking one or more existing files: Ctrl+click
// or Space toggles a file, Shift+click or Shift with an arrow, PgUp/PgDn or
// Home/End marks the files from the anchor (the last plain click, toggle or
// cursor move) to this row, Ctrl with those keys moves the cursor and keeps
// the marks, so Space can add files apart from them, and Ctrl+A marks every
// file. Several marked files show in the name field as
// "a.sql" "b.sql", which can also be typed. onChoose gets the chosen paths,
// one at least: marked files in listing order, a typed list as typed.
// OnChoose, which a single choice still runs, passes it on as a list of one.
func (d *FileDialog) ShowOpenMulti(title, startPath string, onChoose func(paths []string)) {
	d.ShowOpenMultiOn(LocalFileSystem{}, title, startPath, onChoose)
}

// ShowOpenMultiOn is ShowOpenMulti against fs instead of the local machine.
func (d *FileDialog) ShowOpenMultiOn(fs FileSystem, title, startPath string, onChoose func(paths []string)) {
	d.mode = FileDialogOpen
	d.fs = fs
	d.SetTitle(title)
	d.OnChoose = func(path string) { onChoose([]string{path}) }
	d.onChooseMany = onChoose
	d.start(startPath, ffList)
}

// multi reports whether this showing picks several files.
func (d *FileDialog) multi() bool { return d.onChooseMany != nil }

// markedFiles returns the marked rows' indexes in listing order.
func (d *FileDialog) markedFiles() []int {
	var idx []int
	for i := range d.entries {
		if d.marked[i] {
			idx = append(idx, i)
		}
	}
	return idx
}

// highlighted reports whether row idx draws as selected: a marked row while
// a multi-selection is in force (even one Ctrl+click emptied), otherwise the
// cursor's.
func (d *FileDialog) highlighted(idx int) bool {
	if d.marked != nil {
		return d.marked[idx]
	}
	return idx == d.sel
}

// chooseMarked opens the marked files, as Enter in the list does while a
// multi-selection is in force: those files, never the cursor's row (which a
// Ctrl+click may just have unpicked), and nothing when none are left. The
// names come from the listing, not the name field's quoted text, which a
// name holding a quote would not survive; the Open button and Enter in the
// name field come here too while the field shows just the marked files.
func (d *FileDialog) chooseMarked() {
	idx := d.markedFiles()
	if len(idx) == 0 {
		return
	}
	// Marked rows are distinct files of this listing already: no directory
	// probe or duplicate check, each of which would scan the listing per row.
	fs := d.FileSystem()
	paths := slicex.Map(idx, func(i int) string { return fs.Join(d.dir, d.entries[i].Name) })
	d.Hide()
	d.onChooseMany(paths)
}

// clearMarks drops the multi-selection; the next Shift range starts at idx.
func (d *FileDialog) clearMarks(idx int) {
	d.marked = nil
	d.anchor = idx
}

// toggleMark adds the file at idx to the marked set or takes it out, as a
// Ctrl+click or Space does. The first toggle folds in the file the cursor
// was on, drawn as picked already: Ctrl+clicking a second file picks both,
// and toggling that file itself unpicks it. Directories are never marked.
func (d *FileDialog) toggleMark(idx int) {
	if !d.isFileRow(idx) {
		return
	}
	if d.marked == nil {
		d.marked = map[int]bool{}
		if d.isFileRow(d.sel) {
			d.marked[d.sel] = true
		}
	}
	if d.marked[idx] {
		delete(d.marked, idx)
	} else {
		d.marked[idx] = true
	}
	d.sel, d.anchor = idx, idx
	d.ensureVisible()
	d.syncNameFromSelection()
}

// cursorTarget is the row a cursor key (an arrow, PgUp/PgDn, Home/End) moves
// the list's cursor to, as handleListKey moves it; false for any other key.
func (d *FileDialog) cursorTarget(k tcell.Key) (int, bool) {
	last := len(d.entries) - 1
	switch k {
	case tcell.KeyUp:
		return max(0, d.sel-1), true
	case tcell.KeyDown:
		return min(last, d.sel+1), true
	case tcell.KeyPgUp:
		return max(0, d.sel-fileListRows), true
	case tcell.KeyPgDn:
		return min(last, d.sel+fileListRows), true
	case tcell.KeyHome:
		return 0, true
	case tcell.KeyEnd:
		return last, true
	}
	return 0, false
}

// isFileRow reports whether row idx is a file, not a folder or "..".
func (d *FileDialog) isFileRow(idx int) bool {
	return idx >= 0 && idx < len(d.entries) && !d.entries[idx].IsDir
}

// moveKeepingMarks moves the cursor to idx and leaves the marks, the anchor
// and the name field alone, as Ctrl with a cursor key does, so Space can add
// files apart from the marked ones. The cursor's file, drawn picked while
// nothing is marked, stays picked.
func (d *FileDialog) moveKeepingMarks(idx int) {
	if d.marked == nil {
		d.marked = map[int]bool{d.sel: true}
	}
	d.typeahead = ""
	d.sel = idx
	d.ensureVisible()
}

// markRange marks the files from the anchor to idx, as a Shift+click or
// Shift with a cursor key does, and moves the cursor to idx.
func (d *FileDialog) markRange(idx int) {
	idx = core.Clamp(idx, 0, len(d.entries)-1)
	d.anchor = core.Clamp(d.anchor, 0, len(d.entries)-1)
	d.marked = map[int]bool{}
	for i := min(d.anchor, idx); i <= max(d.anchor, idx); i++ {
		if !d.entries[i].IsDir {
			d.marked[i] = true
		}
	}
	if len(d.marked) == 0 {
		d.marked = nil // a range of folders marks nothing: the cursor's row stands
	}
	d.sel = idx
	d.ensureVisible()
	d.syncNameFromSelection()
}

// markAll marks every file of the listing.
func (d *FileDialog) markAll() {
	d.marked = map[int]bool{}
	for i, e := range d.entries {
		if !e.IsDir {
			d.marked[i] = true
		}
	}
	if len(d.marked) == 0 {
		d.marked = nil // no files to mark: the cursor's row stands
	}
	d.syncNameFromSelection()
}

// handleMultiListKey is a multi-select Open's list keys: Space, Ctrl+A and
// the cursor keys with Shift (mark a range) or Ctrl (move, keeping the
// marks) here; every other key goes to handleListKey. One that moves the
// cursor drops the marks (the next Shift range starts there); one that does
// not leaves the marks and the name field alone.
func (d *FileDialog) handleMultiListKey(ev *tcell.EventKey) bool {
	if len(d.entries) == 0 {
		return d.handleListKey(ev)
	}
	mods := ev.Modifiers()
	to, cursorKey := d.cursorTarget(ev.Key())
	switch {
	case selectAllChord.Matches(ev):
		d.markAll()
	case core.EvRune(ev) == ' ' && mods&(tcell.ModCtrl|tcell.ModAlt) == 0:
		d.typeahead = ""
		d.toggleMark(d.sel)
	case cursorKey && mods&tcell.ModShift != 0:
		d.typeahead = ""
		d.markRange(to)
	case cursorKey && mods&tcell.ModCtrl != 0 && (d.marked != nil || d.isFileRow(d.sel)):
		d.moveKeepingMarks(to)
	default:
		// Only a key that moves the cursor drops the marks and resyncs the
		// name field (to the cursor's file; a folder leaves it, as a single
		// Open does). One that does not (Right, Down on the last row, a
		// typeahead matching nothing, a key left to the host) changes
		// neither: not the marks, nor a name the user typed.
		prev, sel, typed := d.marked, d.sel, d.nameField.Value()
		d.marked = nil
		handled := d.handleListKey(ev)
		if d.sel == sel {
			d.marked = prev
			d.nameField.SetValue(typed)
			return handled
		}
		d.anchor = d.sel
		d.syncNameFromSelection()
		return handled
	}
	return true
}

// clickMulti applies a multi-select Open's click on row idx: Ctrl toggles,
// Shift marks the range, a plain click selects just that row. It reports
// whether the click was a modified one, which never opens anything.
func (d *FileDialog) clickMulti(idx int, mods tcell.ModMask) bool {
	switch {
	case mods&tcell.ModCtrl != 0:
		d.toggleMark(idx)
	case mods&tcell.ModShift != 0:
		d.markRange(idx)
	default:
		d.clearMarks(idx)
		return false
	}
	return true
}

// markedText is the name field's text for the marked files: several
// quoted, one bare, none empty.
func (d *FileDialog) markedText() string {
	idx := d.markedFiles()
	switch len(idx) {
	case 0:
		return ""
	case 1:
		return d.entries[idx[0]].Name
	}
	names := slicex.Map(idx, func(i int) string { return `"` + d.entries[i].Name + `"` })
	return strings.Join(names, " ")
}

// quotedNames splits a name field holding "a.sql" "b.sql" into its names; a
// last name whose closing quote was never typed ("a.sql" "b.sql) counts too.
// It reports false when the text is not such a list, which is then one name.
func quotedNames(text string) ([]string, bool) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, `"`) {
		return nil, false
	}
	var names []string
	for text != "" {
		rest, ok := strings.CutPrefix(text, `"`)
		if !ok {
			return nil, false
		}
		name, after, _ := strings.Cut(rest, `"`)
		// Taken as quoted, spaces and all: a name may start with a space.
		if strings.TrimSpace(name) != "" {
			names = append(names, name)
		}
		text = strings.TrimSpace(after)
	}
	return names, len(names) > 0
}

// confirmMany chooses every file of a quoted list, each relative to the
// listed directory unless absolute, once each (ignoring case where the
// filesystem does). Directories, ".." included, are not files: they are
// left out, and a list naming nothing but directories opens the first.
func (d *FileDialog) confirmMany(names []string) {
	fs := d.FileSystem()
	paths := make([]string, 0, len(names))
	seen := map[string]bool{}
	var dirs []string
	for _, n := range names {
		path := n
		if !fs.IsAbs(path) {
			path = fs.Join(d.dir, path)
		}
		if n == ".." {
			dirs = append(dirs, fs.Parent(d.dir))
			continue
		}
		if d.isDirPath(n, path) {
			dirs = append(dirs, path)
			continue
		}
		key := path
		if fs.FoldsCase() {
			key = strings.ToLower(strings.ToUpper(path))
		}
		if !seen[key] {
			seen[key] = true
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		if len(dirs) > 0 {
			d.enterDir(dirs[0])
		}
		return
	}
	d.Hide()
	d.onChooseMany(paths)
}
