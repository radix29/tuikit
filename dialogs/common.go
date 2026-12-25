package dialogs

import (
	"github.com/radix29/tuikit/core"
)

// Strings is the text this package's dialogs draw on their own: buttons,
// default titles, column headers, field labels and status messages. A host may
// replace any of it (to translate it, say) on the UI goroutine before the
// first Draw. Every dialog answers by the button's position, never its text. A
// ConfirmDialog or TypedConfirmDialog reads its buttons when shown; each
// dialog reads its default title, and FileDialog its field labels, when
// created; the rest is read when drawn or set.
var Strings = struct {
	OK, Cancel, Yes, No, Close, Confirm, Script, Open, Save string

	// Default titles, until the host's Show call or SetTitle names one.
	AlertTitle, ConfirmTitle, PromptTitle, WorkingTitle string
	PropertiesTitle, OpenFileTitle                      string

	EnterValue    string // PromptDialog, on OK with an empty value
	TextMismatch  string // TypedConfirmDialog, on Confirm with the wrong text
	TypeToConfirm string // TypedConfirmDialog's prompt; %s is the required text

	Elapsed, Cancelling string // ProgressDialog's ElapsedText and CancellingText defaults

	// DrawTaskProgress: the label over the bar, the time rows' labels (padded
	// to line up), the remaining time before there is an estimate, and
	// TaskMessage's wording (TaskFailed: %s is the error).
	TaskProgress, TaskElapsed, TaskRemaining, TaskNoEstimate string
	TaskStarting, TaskCancelled, TaskFailed, TaskCompleted   string
	TaskHide                                                 string

	// FileDialog: field labels, column headers, a folder's size cell, and the
	// busy line while a folder lists (%s is the folder).
	PathLabel, FileLabel     string
	NameCol, SizeCol, ModCol string
	DirSize, Listing         string
	PropertyCol, ValueCol    string // PropertiesDialog's column headers

	// FindReplaceDialog: titles, field and option labels, the buttons Close
	// doesn't cover, and its status line — MatchCount (%d matches), MatchAt
	// (match %d of %d, line %d, col %d; also MatchStatus), NoMatches (%q the
	// term), Replaced (%d replacements), InvalidRegex (%s the compile error),
	// Wrapped (added to MatchAt when the search went round).
	FindTitle, ReplaceTitle                                       string
	FindWhat, ReplaceWith                                         string
	MatchCase, MatchWholeWord, RegularExpression, InSelectionOnly string
	FindNext, FindPrevious, ReplaceButton, ReplaceAll             string
	EnterSearchTerm, NoMatchesInSelection, NoColumnSelection      string
	MatchCount, MatchAt, NoMatches, Replaced, InvalidRegex        string
	Wrapped                                                       string

	// KeyDiagnosticsDialog: title, the line shown while the log is empty, and
	// its Copy button.
	KeyDiagnosticsTitle, KeyDiagnosticsEmpty, Copy string
}{
	OK:      "OK",
	Cancel:  "Cancel",
	Yes:     "Yes",
	No:      "No",
	Close:   "Close",
	Confirm: "Confirm",
	Script:  "Script",
	Open:    "Open",
	Save:    "Save",

	AlertTitle:      "Alert",
	ConfirmTitle:    "Confirm",
	PromptTitle:     "Prompt",
	WorkingTitle:    "Working",
	PropertiesTitle: "Properties",
	OpenFileTitle:   "Open File",

	EnterValue:    "Enter a value.",
	TextMismatch:  "Text doesn't match — action not confirmed.",
	TypeToConfirm: "Type \"%s\" to confirm:",

	Elapsed:    "Elapsed",
	Cancelling: "Cancelling — waiting for the operation to stop",

	TaskProgress:   "Progress:",
	TaskElapsed:    "Elapsed  :",
	TaskRemaining:  "Remaining:",
	TaskNoEstimate: "--:--:--",
	TaskStarting:   "Starting...",
	TaskCancelled:  "Cancelled.",
	TaskFailed:     "Failed: %s",
	TaskCompleted:  "Completed successfully.",
	TaskHide:       "Hide",

	PathLabel:   "Path:",
	FileLabel:   "File:",
	NameCol:     "Name",
	SizeCol:     "Size",
	ModCol:      "Modified",
	DirSize:     "DIR",
	Listing:     "Listing %s ...",
	PropertyCol: "Property",
	ValueCol:    "Value",

	FindTitle:            "Find",
	ReplaceTitle:         "Replace",
	FindWhat:             "Find what:",
	ReplaceWith:          "Replace with:",
	MatchCase:            "Match case",
	MatchWholeWord:       "Match whole word",
	RegularExpression:    "Regular expression",
	InSelectionOnly:      "In selection only",
	FindNext:             "Find Next",
	FindPrevious:         "Find Previous",
	ReplaceButton:        "Replace",
	ReplaceAll:           "Replace All",
	EnterSearchTerm:      "Enter something to find",
	NoMatchesInSelection: "No matches inside the selection",
	NoColumnSelection:    "In selection only: not available for a column selection",
	Wrapped:              " (wrapped)",
	MatchCount:           "%d match(es)",
	MatchAt:              "Match %d of %d — line %d, col %d",
	NoMatches:            "No matches for %q",
	Replaced:             "Replaced %d occurrence(s)",
	InvalidRegex:         "Invalid regex: %s",

	KeyDiagnosticsTitle: "Key Diagnostics",
	KeyDiagnosticsEmpty: "Press any key to see how it was decoded...",
	Copy:                "Copy",
}

// messageBoxOverhead is how much narrower a message's wrapped content is than
// the dialog: DrawBase's 1-cell border each side plus the 1-cell margin every
// message-driven dialog leaves (text starts at inner.X+1, clipped to inner.W-2).
const messageBoxOverhead = 4

// maxMessageWidthNum/maxMessageWidthDen cap a text-driven dialog at 2/3 of the
// screen width: roomy for most messages, never edge-to-edge for one long
// sentence.
const maxMessageWidthNum, maxMessageWidthDen = 2, 3

// fitMessage sizes a dialog to its message: wide enough for one line when that
// fits within 2/3 of the screen width, else word-wrapped onto more lines. minW is
// the width floor (room for title and button row); baseH is the total height with
// a one-line message. Line breaks are kept: each line is a paragraph wrapped on
// its own, and the width is the widest one's. The line count is capped so the
// dialog never exceeds the screen height (recentre would clamp rect.H without
// shrinking the message, drawing a long message's tail over the separator/button
// row); surplus lines are dropped and the last kept one ellipsized. Returns the
// size for SetSize and the lines to draw one per row.
func (d *ModalDialog) fitMessage(message string, minW, baseH int) (w, h int, lines []string) {
	w = max(minW, core.ParagraphsWidth(message)+messageBoxOverhead)
	if d.screen != nil {
		if sw, _ := d.screen.Size(); sw > 0 {
			if maxW := sw * maxMessageWidthNum / maxMessageWidthDen; w > maxW {
				w = max(minW, maxW)
			}
		}
	}
	contentW := w - messageBoxOverhead
	maxLines := 0
	if d.screen != nil {
		if _, sh := d.screen.Size(); sh > 0 {
			maxLines = max(1, sh-baseH+1)
		}
	}
	// WrapParagraphsLimit is WrapParagraphs for a message that already fits in
	// maxLines, so the cap needs no second wrap; it has no unlimited form, which the
	// screenless branch falls back to. Paragraph-aware, not WrapText: a "\n\n" is
	// the gap between a question and its consequence, which strings.Fields would
	// fold into one run-on paragraph.
	if maxLines > 0 && contentW > 0 {
		lines = core.WrapParagraphsLimit(message, contentW, maxLines)
	} else {
		lines = core.WrapParagraphs(message, contentW)
	}
	return w, baseH + len(lines) - 1, lines
}
