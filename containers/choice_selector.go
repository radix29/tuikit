package containers

import (
	"errors"
	"reflect"
	"slices"

	"github.com/radix29/gokit/slicex"
	"github.com/radix29/tuikit/controls"
	"github.com/radix29/tuikit/core"
)

// ChoiceConfig binds a single accepted value to inline cells and popup choices.
// Getters only read UI state. A nil Current means absent, not the zero value.
// Context optionally returns a comparable source identity, not a draw counter.
type ChoiceConfig[T comparable] struct {
	Values  func() []T
	Current func() (T, bool)
	Label   func(T) string
	Enabled func(T) bool
	Reason  func(T) string
	Choose  func(T)
	Context func() any

	Prefix    string
	Indicator string
	Text      func(T, bool) string
}

type choiceTicket struct {
	binding *byte
	context any
	menu    *byte
}

// popupCloser is the part of *controls.ContextMenu that lets an owner close only
// its own showing. Another MenuShower need not have it, and is then left open.
type popupCloser interface {
	Showing() int
	Hide()
}

// passSetter is the part of *controls.ContextMenu that brackets a draw or key.
// Another MenuShower need not have it: its items then read Values one by one.
type passSetter interface {
	SetPass(begin, end func())
}

// choiceOffer is one validated reading of Values.
type choiceOffer[T comparable] struct {
	values []T
	set    map[T]struct{}
	err    error
}

// ChoiceSelector composes real ToolRow cells and ContextMenu items. Accepted
// state stays in Current. SetConfig retires actions without choosing a value.
// Keep the instance persistent and do not copy it after binding.
type ChoiceSelector[T comparable] struct {
	config  ChoiceConfig[T]
	binding *byte
	menu    *byte

	// The popup last opened, and its Showing value: the menu is shared.
	popup   popupCloser
	showing int

	inline      *controls.ToolRow
	inlineStart int
	inlineCount int
}

func (c *ChoiceSelector[T]) SetConfig(config ChoiceConfig[T]) {
	c.config = config
	c.Invalidate()
	c.inline = nil
}

// Invalidate retires captured actions without changing configuration or accepted
// state. Call it when the owner leaves a source, even if it can return later.
func (c *ChoiceSelector[T]) Invalidate() {
	c.binding = new(byte)
	c.menu = nil
}

func (c *ChoiceSelector[T]) context() (any, error) {
	if c.config.Context == nil {
		return nil, nil
	}
	key := c.config.Context()
	if v := reflect.ValueOf(key); v.IsValid() && !v.Comparable() {
		return nil, errors.New("choice: context must be comparable")
	}
	return key, nil
}

func (c *ChoiceSelector[T]) offer() choiceOffer[T] {
	var values []T
	if c.config.Values != nil {
		values = c.config.Values()
	}
	if len(values) > 0 && c.config.Label == nil {
		return choiceOffer[T]{err: errors.New("choice: nonempty values require labels")}
	}
	seen := make(map[T]struct{}, len(values))
	for _, value := range values {
		if _, exists := seen[value]; exists {
			return choiceOffer[T]{err: errors.New("choice: duplicate value")}
		}
		seen[value] = struct{}{}
	}
	return choiceOffer[T]{values: values, set: seen}
}

func (c *ChoiceSelector[T]) read() (choiceOffer[T], T, bool, choiceTicket, error) {
	var current T
	context, err := c.context()
	ticket := choiceTicket{binding: c.binding, context: context}
	if err != nil {
		return choiceOffer[T]{}, current, false, ticket, err
	}
	offer := c.offer()
	if offer.err != nil {
		return offer, current, false, ticket, offer.err
	}
	present := false
	if c.config.Current != nil {
		current, present = c.config.Current()
	}
	return offer, current, present, ticket, nil
}

func (c *ChoiceSelector[T]) valid(ticket choiceTicket) bool {
	if ticket.binding != c.binding || ticket.menu != nil && ticket.menu != c.menu {
		return false
	}
	context, err := c.context()
	return err == nil && context == ticket.context
}

// permitted checks value against a fresh reading of Values.
func (c *ChoiceSelector[T]) permitted(ticket choiceTicket, value T) (bool, string) {
	return c.permittedIn(nil, ticket, value)
}

// permittedIn checks value against offer, or a fresh reading when it is nil.
// Only Values comes from offer; the source, Enabled and Reason are always live.
func (c *ChoiceSelector[T]) permittedIn(offer *choiceOffer[T], ticket choiceTicket, value T) (bool, string) {
	if !c.valid(ticket) {
		return false, ""
	}
	if offer == nil {
		offer = new(c.offer())
	}
	if offer.err != nil {
		return false, offer.err.Error()
	}
	if _, offered := offer.set[value]; !offered || c.config.Choose == nil {
		return false, ""
	}
	if c.config.Enabled != nil && !c.config.Enabled(value) {
		if c.config.Reason != nil {
			return false, c.config.Reason(value)
		}
		return false, ""
	}
	return true, ""
}

func (c *ChoiceSelector[T]) choose(ticket choiceTicket, value T) {
	if allowed, _ := c.permitted(ticket, value); allowed {
		c.config.Choose(value)
	}
}

// InlineCells snapshots presentation, but keeps activation and gates bound to
// typed values and their source. It reads Current once and never chooses.
func (c *ChoiceSelector[T]) InlineCells() ([]controls.ToolCell, error) {
	offer, current, present, ticket, err := c.read()
	if err != nil {
		return nil, err
	}
	cells := slicex.Map(offer.values, func(value T) controls.ToolCell {
		return controls.ToolCell{
			Label:    c.config.Label(value),
			Selected: present && value == current,
			Gate:     func() (bool, string) { return c.permitted(ticket, value) },
			Action:   func() { c.choose(ticket, value) },
		}
	})
	return cells, nil
}

// AppendInline binds one span in an existing row. RefreshInline updates that
// span without replacing surrounding ordinary actions.
func (c *ChoiceSelector[T]) AppendInline(row *controls.ToolRow) error {
	cells, err := c.InlineCells()
	if err != nil {
		return err
	}
	c.inline, c.inlineStart, c.inlineCount = row, len(row.Cells), len(cells)
	row.Cells = append(row.Cells, cells...)
	return nil
}

// RefreshInline silently refreshes the bound span before the parent's layout.
func (c *ChoiceSelector[T]) RefreshInline() error {
	if c.inline == nil {
		return nil
	}
	cells, err := c.InlineCells()
	if err != nil {
		return err
	}
	end := c.inlineStart + c.inlineCount
	if end > len(c.inline.Cells) {
		return errors.New("choice: inline binding was replaced")
	}
	c.inline.Cells = slices.Replace(c.inline.Cells, c.inlineStart, end, cells...)
	c.inlineCount = len(cells)
	return nil
}

func (c *ChoiceSelector[T]) text(value T, present bool) string {
	if c.config.Text != nil {
		return c.config.Text(value, present)
	}
	if present && c.config.Label != nil {
		return c.config.Label(value)
	}
	return ""
}

func (c *ChoiceSelector[T]) indicator() string {
	if c.config.Indicator != "" {
		return c.config.Indicator
	}
	return "\u25be"
}

func (c *ChoiceSelector[T]) caption(text string) string {
	if text != "" {
		text += " "
	}
	if c.config.Prefix != "" {
		text = c.config.Prefix + " " + text
	}
	return text + c.indicator()
}

// Button binds a selector cell to its actual row. The popup anchor is resolved
// on activation, including when the button is currently folded into More.
func (c *ChoiceSelector[T]) Button(row *controls.ToolRow, index int, menu controls.MenuShower, fallback func() core.Rect) controls.ToolCell {
	_, current, present, ticket, err := c.read()
	if err != nil {
		return controls.ToolCell{Label: c.caption(""), Disabled: true, Reason: err.Error()}
	}
	return c.button(c.caption(c.text(current, present)), ticket, row, index, menu, fallback)
}

func (c *ChoiceSelector[T]) button(label string, ticket choiceTicket, row *controls.ToolRow, index int, menu controls.MenuShower, fallback func() core.Rect) controls.ToolCell {
	return controls.ToolCell{
		Label: label,
		Gate: func() (bool, string) {
			if !c.valid(ticket) {
				return false, ""
			}
			offer := c.offer()
			if offer.err != nil {
				return false, offer.err.Error()
			}
			return len(offer.values) > 0 && c.config.Choose != nil, ""
		},
		Action: func() {
			if !c.valid(ticket) {
				return
			}
			var bounds core.Rect
			if fallback != nil {
				bounds = fallback()
			}
			x, y := row.MenuAnchor(index, bounds)
			if err := c.Show(menu, x, y); err != nil && row.Status != nil {
				row.Status(err.Error())
			}
		},
	}
}

// Show validates before replacing menu. Opening again retires older popup
// actions, but does not invalidate inline cells from the same binding.
//
// Values is read once here and once per draw or key of the menu, not once per
// item. No reading outlives its pass, and choosing always takes a fresh one, so
// a withdrawn value neither stays enabled nor runs.
func (c *ChoiceSelector[T]) Show(menu controls.MenuShower, x, y int) error {
	opened, current, present, ticket, err := c.read()
	if err != nil {
		return err
	}
	if menu == nil {
		return nil
	}
	c.menu = new(byte)
	ticket.menu = c.menu
	pass := &opened // the current pass's reading, nil between passes
	items := make([]controls.MenuItem, 0, len(opened.values))
	for _, value := range opened.values {
		label := c.config.Label(value)
		if present && value == current {
			label = controls.ChoiceMark + label
		}
		allowed, reason := c.permittedIn(pass, ticket, value)
		if allowed {
			reason = ""
		}
		items = append(items, controls.MenuItem{
			Label:   label,
			Enabled: func() bool { allowed, _ := c.permittedIn(pass, ticket, value); return allowed },
			Note:    reason,
			NoteText: func() string {
				_, why := c.permittedIn(pass, ticket, value)
				return why
			},
			Action: func() { c.choose(ticket, value) },
		})
	}
	menu.Show(x, y, items)
	pass = nil
	if menu, ok := menu.(passSetter); ok {
		menu.SetPass(func() {
			if c.valid(ticket) {
				pass = new(c.offer())
			}
		}, func() { pass = nil })
	}
	c.popup, c.showing = nil, 0
	if popup, ok := menu.(popupCloser); ok {
		c.popup, c.showing = popup, popup.Showing()
	}
	return nil
}

// closePopup hides the popup Show opened, unless it was dismissed or replaced.
func (c *ChoiceSelector[T]) closePopup() {
	if c.popup != nil && c.showing != 0 && c.popup.Showing() == c.showing {
		c.popup.Hide()
	}
	c.popup, c.showing = nil, 0
}
