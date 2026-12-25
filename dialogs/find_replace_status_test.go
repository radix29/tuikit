package dialogs

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/controls/editor"
	"github.com/radix29/tuikit/tuikittest"
)

// A column selection cannot scope a Replace; saying there were no matches in it
// was wrong when it held some.
func TestReplaceInAColumnSelectionSaysSo(t *testing.T) {
	d, e := newFindTest(t, "aa aa\naa aa")
	e.HandleKey(tuikittest.Key(tcell.KeyDown, tcell.ModAlt|tcell.ModShift))
	e.HandleKey(tuikittest.Key(tcell.KeyRight, tcell.ModAlt|tcell.ModShift))
	if !e.HasBlockSelection() {
		t.Fatal("no column selection to test with")
	}
	d.fFind.SetValue("aa")
	d.cbSel.SetChecked(true)
	d.ShowReplace(e)
	for name, press := range map[string]func(){"Replace": d.doReplace, "Replace All": d.doReplaceAll} {
		press()
		if msg, isErr := d.Status(); msg != Strings.NoColumnSelection || !isErr {
			t.Errorf("%s: status %q (error %v)", name, msg, isErr)
		}
	}
	if e.Text() != "aa aa\naa aa" {
		t.Errorf("text changed to %q", e.Text())
	}
}

func TestMatchStatusSaysWhenTheSearchWrapped(t *testing.T) {
	_, e := newFindTest(t, "a a")
	if err := e.SetSearch(editor.SearchOptions{Query: "a"}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{false, false, true, false} {
		e.FindNext(1)
		if got := strings.HasSuffix(MatchStatus(e), Strings.Wrapped); got != want {
			t.Errorf("find %d: status %q, want wrapped %v", i+1, MatchStatus(e), want)
		}
	}
}
