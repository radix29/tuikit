package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/radix29/tuikit/tuikittest"
)

// A resting pointer over text shows the provider's hint, nothing past a line's
// end, and any key, press, scroll or edit hides it.
func TestEditorHoverHint(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		e := numberedEditor(40, wrap)
		e.SetHoverProvider(func(row, col int) string { return fmt.Sprintf("hint r%d c%d", row, col) })
		x := e.rect.X + e.gutterWidth()
		shown := func() string {
			s := tuikittest.NewScreen(60, 20)
			e.DrawOverlay(s)
			if _, y, ok := s.Find("hint"); ok {
				return strings.TrimSpace(strings.Trim(strings.Split(s.Snapshot(), "\n")[y], "│ "))
			}
			return ""
		}
		for _, tt := range []struct {
			name string
			act  func()
			want string
		}{
			{"over text", func() { emouse(e, x+2, 1, tcell.ButtonNone) }, "hint r1 c2"},
			{"past the line end", func() { emouse(e, x+20, 1, tcell.ButtonNone) }, ""},
			{"key", func() { emouse(e, x+2, 1, tcell.ButtonNone); e.HandleKey(tuikittest.Key(tcell.KeyRight)) }, ""},
			{"press", func() { emouse(e, x+2, 1, tcell.ButtonNone); emouse(e, x+2, 1, tcell.Button1) }, ""},
			{"scroll", func() { emouse(e, x+2, 1, tcell.ButtonNone); e.scrollRow++ }, ""},
			{"edit", func() { emouse(e, x+2, 1, tcell.ButtonNone); e.SetText("line0\nline1") }, ""},
		} {
			e.scrollRow = 0
			tt.act()
			if got := shown(); got != tt.want {
				t.Errorf("wrap=%v %s: hint %q, want %q", wrap, tt.name, got, tt.want)
			}
		}
	}
}
