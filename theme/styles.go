package theme

import "github.com/gdamore/tcell/v3"

// Functions, not vars, so they always reflect the live palette.

// On is the style with background bg and foreground fg: the one-off pair no
// named helper below covers, e.g. On(p.EditorBg, p.EditorKeyword).
func On(bg, fg tcell.Color) tcell.Style {
	return tcell.StyleDefault.Background(bg).Foreground(fg)
}

func StyleDefault() tcell.Style {
	return On(active.Background, or(active.BackgroundText, active.Text))
}

// StyleContent is a content pane drawn without a panel of its own (info pane,
// picture viewer, XEvent details).
func StyleContent() tcell.Style {
	return On(or(active.ContentBg, active.Background), or(active.ContentText, active.Text))
}
func StylePanel() tcell.Style {
	return On(active.PanelBg, active.Text)
}

// StyleBorder and StyleActiveBorder are window frames: panel and tool-window
// borders and their junctions, on FrameBg.
func StyleBorder() tcell.Style {
	return On(or(active.FrameBg, active.PanelBg), active.Border)
}
func StyleActiveBorder() tcell.Style {
	return On(or(active.FrameBg, active.PanelBg), or(active.BorderActiveLine, active.BorderActive))
}

// or is c, or fallback when c is unset (ColorDefault).
func or(c, fallback tcell.Color) tcell.Color {
	if c == tcell.ColorDefault {
		return fallback
	}
	return c
}
func StyleMenuBar() tcell.Style {
	return On(active.MenuBar, active.MenuText)
}

func StyleMenuBarOpen() tcell.Style {
	if active.MenuBarOpenText == tcell.ColorDefault {
		return StyleMenuBar()
	}
	return On(active.MenuBar, active.MenuBarOpenText)
}

// popupMenuBg is the ground of an open popup or context menu.
func popupMenuBg() tcell.Color { return or(active.PopupMenuBg, active.MenuBar) }

func StylePopupMenu() tcell.Style {
	return On(popupMenuBg(), or(active.PopupMenuText, active.MenuText))
}

func StylePopupMenuShortcut() tcell.Style {
	return On(popupMenuBg(), or(active.PopupMenuShortcutText, active.MenuTextDim))
}

// StylePopupMenuBorder is a popup menu's frame and scroll marks.
func StylePopupMenuBorder() tcell.Style {
	return On(popupMenuBg(), or(active.PopupMenuBorder, active.MenuLine))
}

// StylePopupMenuSeparator is a divider rule between popup menu items.
func StylePopupMenuSeparator() tcell.Style {
	return On(popupMenuBg(), or(active.PopupMenuSeparator, active.MenuLine))
}

// StylePopupMenuSelected is a popup menu's highlighted row.
func StylePopupMenuSelected() tcell.Style {
	return On(or(active.PopupMenuSelectedBg, active.MenuSelected), active.MenuSelectedText)
}

// StylePopupMenuDisabled is a disabled popup menu item.
func StylePopupMenuDisabled() tcell.Style {
	return On(popupMenuBg(), or(active.PopupMenuDisabledText, active.TextDisabled))
}

// contextMenuBg is the ground of a right-click menu (ContextMenuBg).
func contextMenuBg() tcell.Color { return or(active.ContextMenuBg, popupMenuBg()) }

// StyleContextMenu and the StyleContextMenu* helpers below are the
// StylePopupMenu* set for a right-click menu and its submenus.
func StyleContextMenu() tcell.Style {
	return On(contextMenuBg(), or(active.ContextMenuText, StylePopupMenu().GetForeground()))
}

func StyleContextMenuShortcut() tcell.Style {
	return On(contextMenuBg(), or(active.ContextMenuShortcutText, StylePopupMenuShortcut().GetForeground()))
}

func StyleContextMenuBorder() tcell.Style {
	return On(contextMenuBg(), or(active.ContextMenuBorder, StylePopupMenuBorder().GetForeground()))
}

func StyleContextMenuSeparator() tcell.Style {
	return On(contextMenuBg(), or(active.ContextMenuSeparator, StylePopupMenuSeparator().GetForeground()))
}

func StyleContextMenuSelected() tcell.Style {
	sel := StylePopupMenuSelected()
	return On(or(active.ContextMenuSelectedBg, sel.GetBackground()), or(active.ContextMenuSelectedText, sel.GetForeground()))
}

func StyleContextMenuDisabled() tcell.Style {
	return On(contextMenuBg(), or(active.ContextMenuDisabledText, StylePopupMenuDisabled().GetForeground()))
}

// StyleMenuBarOpenTitle is the title of the menu whose dropdown is open:
// StyleMenuSelected, or the popup ground under MenuBarOpenTitleOnPopup.
func StyleMenuBarOpenTitle() tcell.Style {
	if active.MenuBarOpenTitleOnPopup {
		return StylePopupMenu()
	}
	return StyleMenuSelected()
}

// StyleTabWell is a PanelManager's tab strip and its inactive tabs.
func StyleTabWell() tcell.Style {
	return On(or(active.TabWellBg, active.MenuBar), or(active.TabWellText, active.MenuText))
}

// StyleTabWellGlyph is an inactive tab's close mark and the strip's
// drop-down arrow.
func StyleTabWellGlyph() tcell.Style {
	return On(or(active.TabWellBg, active.MenuBar), or(active.TabWellGlyph, active.MenuTextDim))
}

// StyleTabLastActive is the selected tab of a framed PanelManager without
// focus.
func StyleTabLastActive() tcell.Style {
	in := StyleTitleInactive()
	return On(or(active.TabLastActiveBg, in.GetBackground()), or(active.TabLastActiveText, in.GetForeground()))
}

// StyleTabBar is a TabBar's ground and its unselected tabs.
func StyleTabBar() tcell.Style {
	return On(or(active.TabBarBg, active.MenuBar), or(active.TabBarText, active.MenuText))
}

// StyleTabBarActive is a TabBar's selected tab: StyleTitleActive in its
// own colours.
func StyleTabBarActive() tcell.Style {
	return On(or(active.TabBarActiveBg, active.BorderActive), or(active.TabBarActiveText, active.SelectedText)).
		Bold(!active.TitlesPlain)
}

// StyleMenuDim is secondary text on a MenuBar ground: shortcut hints, a tab's
// close mark, scroll arrows.
func StyleMenuDim() tcell.Style {
	return On(active.MenuBar, active.MenuTextDim)
}

// StyleMenuLine is a rule on the MenuBar ground: what popup frames and
// separators drew before they had their own roles.
func StyleMenuLine() tcell.Style {
	return On(active.MenuBar, active.MenuLine)
}

// StyleActiveBlock is selected text on a solid BorderActive block: the text
// caret, the active tab, a splitter bar being dragged.
func StyleActiveBlock() tcell.Style {
	return On(active.BorderActive, active.SelectedText)
}

// StyleScrollThumb is a scrollbar thumb: a solid cell in ScrollThumbBg, else
// BorderActive, whatever glyph it draws.
func StyleScrollThumb() tcell.Style {
	thumb := or(active.ScrollThumbBg, active.BorderActive)
	return On(thumb, thumb)
}

// StyleTitleActive is the focused panel's title bar and the active tab of a
// tab bar: StyleActiveBlock, bold unless the palette sets TitlesPlain.
func StyleTitleActive() tcell.Style {
	return StyleActiveBlock().Bold(!active.TitlesPlain)
}

// StyleTitleInactive is an unfocused panel's title bar: TitleInactiveBg/Text,
// else the MenuBar ground.
func StyleTitleInactive() tcell.Style {
	return On(or(active.TitleInactiveBg, active.MenuBar), or(active.TitleInactiveText, active.MenuText))
}

func StyleDisabled() tcell.Style {
	return On(active.MenuBar, active.TextDisabled)
}
func StyleStatusBar() tcell.Style {
	return On(active.StatusBar, active.StatusBarText)
}
func StyleStatusBarButton() tcell.Style {
	bg, fg := active.StatusBarButtonBg, active.StatusBarButtonText
	if bg == tcell.ColorDefault {
		bg = active.StatusBar
	}
	if fg == tcell.ColorDefault {
		fg = active.StatusBarText
	}
	return On(bg, fg)
}
func StyleSelected() tcell.Style {
	return On(active.TreeSelected, selectedRowText())
}

// selectedRowText is text on a selection ground: SelectedRowText, else the
// SelectedText shared with the active block.
func selectedRowText() tcell.Color {
	return or(active.SelectedRowText, active.SelectedText)
}

// StyleTreeSelected is an ordinary selected tree row, independent of other
// controls' selection colours.
func StyleTreeSelected() tcell.Style {
	bg, fg := active.TreeSelectedBg, active.TreeSelectedText
	if bg == tcell.ColorDefault {
		bg = active.TreeSelected
	}
	if fg == tcell.ColorDefault {
		fg = active.SelectedText
	}
	return On(bg, fg)
}

// StyleTreeCurrent is a tree row marked current (TreeNode.Emphasis) when not
// selected.
func StyleTreeCurrent() tcell.Style {
	return On(active.PanelBg, active.TreeCurrentText).Bold(true)
}

// StyleTreeInactiveSelected is a tree's selected row while the tree is
// unfocused; ok is false when the palette sets no TreeInactiveSelectedBg.
func StyleTreeInactiveSelected() (style tcell.Style, ok bool) {
	if active.TreeInactiveSelectedBg == tcell.ColorDefault {
		return tcell.StyleDefault, false
	}
	return On(active.TreeInactiveSelectedBg, or(active.TreeInactiveSelectedText, active.Text)), true
}

// StyleTreeCurrentSelected keeps a current tree row distinct when selected,
// using the palette's readable foreground on its selection ground.
func StyleTreeCurrentSelected() tcell.Style {
	return On(active.TreeCurrentSelectedBg, active.TreeCurrentSelectedText).Bold(true)
}

// StyleMenuSelected is the highlighted row of a list on a MenuBar ground (menu,
// dropdown list, panel switcher). Not StyleSelected: Midnight Commander's
// selection is the same cyan as its menus, so the row would vanish.
func StyleMenuSelected() tcell.Style {
	return On(active.MenuSelected, active.MenuSelectedText)
}

// StyleMenuBarEmphasis is an emphasised word on a MenuBar ground, such as the
// dashboard header's instance name. Bold, because in the mc themes the only
// readable colour on the cyan bar is MenuText's own black.
func StyleMenuBarEmphasis() tcell.Style {
	return On(active.MenuBar, active.MenuTextHighlight).Bold(true)
}

// StyleAlert is a status line that must not read as routine: the results
// status line when Max fetch rows cut a result short.
func StyleAlert() tcell.Style {
	return On(active.AlertBg, active.AlertText).Bold(true)
}
func StyleSearchMatch() tcell.Style {
	return On(active.EditorMatch, active.EditorMatchText)
}

// StyleEditorPair is the token at an editor's caret and its partner
// (editor.SetPairFinder): EditorPairBg/Text, else the editor's own colours
// swapped, which reads on any palette.
func StyleEditorPair() tcell.Style {
	if active.EditorPairBg == tcell.ColorDefault {
		return On(active.Text, active.EditorBg)
	}
	return On(active.EditorPairBg, or(active.EditorPairText, active.Text))
}

// StyleEditorInvisible is the mark standing for an invisible character in an
// editor (editor.SetMarkInvisibles): the alert pair, a solid cell, as a dot alone
// could be text.
func StyleEditorInvisible() tcell.Style {
	return On(active.AlertBg, active.AlertText)
}

func StyleDialog() tcell.Style {
	return On(active.DialogBg, active.DialogText)
}

// StyleDialogTitle is a modal's title over ground, the style its box is
// filled with (an alert's differs): DialogTitle on DialogTitleBg, or on
// ground's own background while the palette leaves DialogTitleBg unset.
func StyleDialogTitle(ground tcell.Style) tcell.Style {
	st := ground.Foreground(active.DialogTitle)
	if active.DialogTitleBg != tcell.ColorDefault {
		st = st.Background(active.DialogTitleBg)
	}
	return st
}

// StyleAlertDialog is an AlertDialog's ground and message.
func StyleAlertDialog() tcell.Style {
	return On(or(active.AlertDialogBg, active.DialogBg), or(active.AlertDialogText, active.DialogText))
}

// StyleAlertDialogTitle is an AlertDialog's title: StyleDialogTitle over the
// alert ground, in AlertDialogTitleText, else DialogTitle.
func StyleAlertDialogTitle() tcell.Style {
	return StyleDialogTitle(StyleAlertDialog()).Foreground(or(active.AlertDialogTitleText, active.DialogTitle))
}

// StyleTextDialog is a TextDialog's ground and body text.
func StyleTextDialog() tcell.Style {
	return On(or(active.TextDialogBg, active.DialogBg), or(active.TextDialogText, active.DialogText))
}

// StyleTextDialogHeading is a TextDialog's heading line.
func StyleTextDialogHeading() tcell.Style {
	return StyleTextDialog().Foreground(or(active.TextDialogHeading, active.DialogAccent))
}

// StyleTextDialogBorder is a TextDialog's frame.
func StyleTextDialogBorder() tcell.Style {
	return StyleTextDialog().Foreground(or(active.TextDialogBorder, active.DialogBorder))
}

// StyleTextDialogTitle is a TextDialog's title: StyleDialogTitle over the
// text dialog's ground, in TextDialogTitleText on TextDialogTitleBg where set.
func StyleTextDialogTitle() tcell.Style {
	st := StyleDialogTitle(StyleTextDialog()).Foreground(or(active.TextDialogTitleText, active.DialogTitle))
	if active.TextDialogTitleBg != tcell.ColorDefault {
		st = st.Background(active.TextDialogTitleBg)
	}
	return st
}

// propertyPaneBg is the ground of a property form drawn in a panel.
func propertyPaneBg() tcell.Color { return or(active.PropertyPaneBg, active.DialogBg) }

// StylePropertyPane is a panel property form's ground and values.
func StylePropertyPane() tcell.Style {
	return On(propertyPaneBg(), or(active.PropertyValueText, active.DialogText))
}

// StylePropertyPaneLabel is a panel property form's labels and notes.
func StylePropertyPaneLabel() tcell.Style {
	return On(propertyPaneBg(), or(active.PropertyLabelText, active.DialogTextDim))
}

// StylePropertyPaneSection is a panel property form's section heading.
func StylePropertyPaneSection() tcell.Style {
	return On(propertyPaneBg(), or(active.DialogSectionText, active.DialogText))
}

// StylePropertyPaneLine is a panel property form's rules and scrollbar track.
func StylePropertyPaneLine() tcell.Style {
	return On(propertyPaneBg(), active.DialogLine)
}

// completionBg is the ground of the editor's completion popup.
func completionBg() tcell.Color { return or(active.CompletionBg, active.DialogBg) }

// StyleCompletion is a completion popup's ground and items.
func StyleCompletion() tcell.Style {
	return On(completionBg(), or(active.CompletionText, active.DialogText))
}

// StyleCompletionDim is a completion item's detail and a placeholder row.
func StyleCompletionDim() tcell.Style {
	return On(completionBg(), active.DialogTextDim)
}

// StyleCompletionLine is a completion popup's scrollbar track.
func StyleCompletionLine() tcell.Style {
	return On(completionBg(), active.DialogLine)
}

// StyleCompletionSelected is a completion popup's highlighted item.
func StyleCompletionSelected() tcell.Style {
	return On(or(active.CompletionSelectedBg, active.TreeSelected), or(active.CompletionSelectedText, selectedRowText()))
}

// StyleDialogSection is a section heading over a rule
// (dialogs.DrawSectionHeading).
func StyleDialogSection() tcell.Style {
	return On(active.DialogBg, or(active.DialogSectionText, active.DialogText))
}

// StyleDialogDim is secondary dialog text: hints, notes, unfocused values.
func StyleDialogDim() tcell.Style {
	return On(active.DialogBg, active.DialogTextDim)
}

// StyleDialogLine is a dialog's separator rules and its scrollbar track.
func StyleDialogLine() tcell.Style {
	return On(active.DialogBg, active.DialogLine)
}

// StyleDialogAccent is an accented dialog word: a checked mark, a selected
// radio, a section or key label.
func StyleDialogAccent() tcell.Style {
	return On(active.DialogBg, active.DialogAccent)
}

// StyleDialogError is an error or validation message inside a dialog.
func StyleDialogError() tcell.Style {
	return On(active.DialogBg, active.DialogError)
}

// StyleDialogWarning is a dialog message that cautions rather than fails: a
// search with no match, a filter that can't apply yet.
func StyleDialogWarning() tcell.Style {
	return On(active.DialogBg, active.DialogWarning)
}

// StyleDialogHighlight is emphasised dialog text: a section title, the current
// entry of a list on a dialog ground.
func StyleDialogHighlight() tcell.Style {
	return On(active.DialogBg, active.DialogTextHighlight)
}
func StyleButton() tcell.Style {
	return On(active.ButtonBg, active.ButtonFg)
}
func StyleButtonActive() tcell.Style {
	return On(active.ButtonActive, active.ButtonActiveText)
}
func StyleInput() tcell.Style {
	return On(active.InputBg, active.InputFg)
}

// StyleInputInactive is a dialog's text field or closed drop-down while it
// does not have focus.
func StyleInputInactive() tcell.Style {
	return On(or(active.InputInactiveBg, active.InputBg), or(active.InputInactiveText, active.InputFg))
}

// StyleToolCellSelected is a selected ToolRow cell: the active tab's look on a
// ToolCellsAsTabs palette, else MenuSelected in bold. A bar a selected cell
// opened (a Find row) takes the same ground, so the two read as one.
func StyleToolCellSelected() tcell.Style {
	if active.ToolCellsAsTabs {
		return StyleTitleActive()
	}
	return StyleMenuSelected().Bold(true)
}

// StyleToolbarInput is a text field's box on a toolbar row: ToolbarInputBg/Fg,
// or the ordinary input colours when the palette leaves them unset.
func StyleToolbarInput() tcell.Style {
	bg, fg := active.ToolbarInputBg, active.ToolbarInputFg
	if bg == tcell.ColorDefault {
		bg = active.InputBg
	}
	if fg == tcell.ColorDefault {
		fg = active.InputFg
	}
	return On(bg, fg)
}

// StyleInputSelected keeps text selection visible when inputs share the
// generic selection background, without changing tree or grid selections.
func StyleInputSelected() tcell.Style {
	if active.TreeSelected == active.InputBg {
		return On(active.InputFg, active.InputBg)
	}
	return StyleSelected()
}

// StyleControlDisabled is a switched-off dialog control (text field, check box,
// radio group). It drops the background entirely, not just dims text, so live
// controls are obvious at a glance.
func StyleControlDisabled() tcell.Style {
	return On(active.DialogBg, active.DialogTextDim)
}

// StyleButtonDisabled keeps the button's ground — with no border, dropping it
// would leave nothing visible — and dims only the label.
func StyleButtonDisabled() tcell.Style {
	return On(active.ButtonBg, or(active.ButtonDisabledText, active.TextDim))
}

// StyleDialogButtonDisabled is a disabled button in a modal dialog's own
// button row: DialogButtonDisabledText, else TextDisabled, on ButtonBg.
func StyleDialogButtonDisabled() tcell.Style {
	return On(active.ButtonBg, or(active.DialogButtonDisabledText, active.TextDisabled))
}
func StyleGridHeader() tcell.Style {
	return On(active.GridHeader, active.GridHeaderText).Bold(!active.TitlesPlain)
}
func StyleGridRow() tcell.Style {
	return On(active.PanelBg, gridText())
}
func StyleGridRowAlt() tcell.Style {
	return On(active.GridRowAlt, gridText())
}
func StyleGridItem() tcell.Style {
	fg := active.GridItemText
	if fg == tcell.ColorDefault {
		fg = gridText()
	}
	return StyleGridRow().Foreground(fg)
}
func gridText() tcell.Color {
	if active.GridText == tcell.ColorDefault {
		return active.Text
	}
	return active.GridText
}
func StyleGridEmphasis() tcell.Style {
	fg := active.GridEmphasisText
	if fg == tcell.ColorDefault {
		fg = gridText()
	}
	return On(active.PanelBg, fg)
}
func StyleGridSelected() tcell.Style {
	return On(active.GridSelected, selectedRowText())
}

// StyleGridInactiveSelected is the selected cell or row of a grid without
// focus: GridInactiveSelectionText, else TextHighlight, on
// GridInactiveSelectionBg, else GridRowAlt.
func StyleGridInactiveSelected() tcell.Style {
	bg := active.GridInactiveSelectionBg
	if bg == tcell.ColorDefault {
		bg = active.GridRowAlt
	}
	return On(bg, or(active.GridInactiveSelectionText, active.TextHighlight))
}

func StyleEditorCurrentLine() tcell.Style {
	bg := active.EditorCurrentLineBg
	if bg == tcell.ColorDefault {
		bg = active.GridRowAlt
	}
	return On(bg, active.Text)
}

// StyleGridStatus is a results grid's status line, SSMS's yellow execution
// status bar; StyleButtonHint falls back to it.
func StyleGridStatus() tcell.Style {
	return On(active.GridStatusBg, active.GridStatusText)
}

// StyleButtonHint is a toolbar or title button's one-line hint:
// ButtonHintBg/Text, else the grid status colours.
func StyleButtonHint() tcell.Style {
	return On(or(active.ButtonHintBg, active.GridStatusBg), or(active.ButtonHintText, active.GridStatusText))
}

// StyleSplitter is a resting splitter bar and its label: SplitterText, else
// TextDim, on Splitter.
func StyleSplitter() tcell.Style {
	return On(active.Splitter, or(active.SplitterText, active.TextDim))
}

// StyleInnerSplitter is a Splitter marked SetInner, between two panes of one
// window.
func StyleInnerSplitter() tcell.Style {
	sp := StyleSplitter()
	return On(or(active.InnerSplitterBg, sp.GetBackground()), or(active.InnerSplitterText, sp.GetForeground()))
}

// StyleChartPlot is a chart's plot-area background; stacked columns' partial
// top cells blend against it.
func StyleChartPlot() tcell.Style {
	return On(active.ChartPlotBg, active.ChartAxis)
}

// StyleChartGrid is the muted `·` dot grid and `┆` time divisions.
func StyleChartGrid() tcell.Style {
	return On(active.ChartPlotBg, active.ChartGrid)
}

// StyleChartAxis is the Y-axis value and time labels.
func StyleChartAxis() tcell.Style {
	return On(active.PanelBg, active.ChartAxis)
}

// StyleTooltip is a popup readout's body, shared by toolbar buttons.
func StyleTooltip() tcell.Style {
	return On(active.TooltipBg, active.TooltipFg)
}

// StyleCellTooltipBorder is the box around a grid cell or form field tooltip.
func StyleCellTooltipBorder() tcell.Style {
	return On(active.TooltipBg, or(active.CellTooltipBorder, active.TooltipFg))
}

// StyleTooltipBorder is a tooltip's frame.
func StyleTooltipBorder() tcell.Style {
	return On(active.TooltipBg, active.TooltipBorder)
}

// StyleChartSection is a dashboard section's title strip.
func StyleChartSection() tcell.Style {
	return On(active.ChartSectionBg, active.ChartHeading)
}

// StyleChartSectionText is neutral text on a dashboard section strip.
func StyleChartSectionText() tcell.Style {
	return On(active.ChartSectionBg, active.ChartSectionText)
}

// StyleChartTitle is a chart panel's heading, e.g. "SQL SERVER WAITS".
func StyleChartTitle() tcell.Style {
	return On(active.PanelBg, active.ChartHeading)
}

// StyleTreeGlyph is a tree's expander and connector lines on an unselected
// row whose text style is row.
func StyleTreeGlyph(row tcell.Style) tcell.Style {
	return row.Foreground(or(active.TreeGlyphText, row.GetForeground()))
}

// StyleGridHeaderBorder is the column bars beside a grid's headings.
func StyleGridHeaderBorder() tcell.Style {
	return On(active.GridHeader, or(active.GridHeaderBorder, active.GridBorder))
}

// StyleGridHeaderRule is the rule under a grid's headings and its junctions
// with the column bars: GridHeaderRule, else StyleGridHeaderBorder.
func StyleGridHeaderRule() tcell.Style {
	if active.GridHeaderRule == tcell.ColorDefault {
		return StyleGridHeaderBorder()
	}
	return On(active.GridHeader, active.GridHeaderRule)
}

// StyleKPIValue is a KPI tile's value chip: KPIValueBg/Text, else the grid
// selection.
func StyleKPIValue() tcell.Style {
	return On(or(active.KPIValueBg, active.GridSelected), or(active.KPIValueText, selectedRowText()))
}

// StyleGridRowNumber is a grid's row-number cell on an unselected row whose
// style is row.
func StyleGridRowNumber(row tcell.Style) tcell.Style {
	st := row.Foreground(or(active.GridRowNumberText, active.TextDim))
	if active.GridRowNumberBg != tcell.ColorDefault {
		st = st.Background(active.GridRowNumberBg)
	}
	return st
}

// StyleGridNull is a NULL cell drawn over cell, its row or selection style:
// GridNullText (else TextDim), and GridNullBg unless the cell is selected.
func StyleGridNull(cell tcell.Style, selected bool) tcell.Style {
	st := cell.Foreground(or(active.GridNullText, active.TextDim))
	if !selected && active.GridNullBg != tcell.ColorDefault {
		st = st.Background(active.GridNullBg)
	}
	return st
}

// ScrollTrack returns the rune and style a scrollbar track draws with: track
// in style, or a blank on ScrollTrackBg when the palette sets one.
func ScrollTrack(track rune, style tcell.Style) (rune, tcell.Style) {
	if active.ScrollTrackBg == tcell.ColorDefault {
		return track, style
	}
	return ' ', style.Background(active.ScrollTrackBg)
}

// StyleGridScrollTrack is the scrollbar track of a grid-like surface (a data
// grid, a chart canvas): Border lines on the GridHeader ground. The track
// drawers pass it through ScrollTrack, so ScrollTrackBg replaces that ground
// where a palette sets one.
func StyleGridScrollTrack() tcell.Style {
	return On(active.GridHeader, active.Border)
}

// StyleEditorLineNum is the editor's line-number gutter.
func StyleEditorLineNum() tcell.Style {
	return On(or(active.EditorLineNumBg, active.EditorBg), active.EditorLineNum)
}

// StyleEditorInactiveSelection is the editor's selection while it does not
// have focus.
func StyleEditorInactiveSelection() tcell.Style {
	sel := StyleSelected()
	return On(or(active.EditorInactiveSelectionBg, sel.GetBackground()), or(active.EditorInactiveSelectionText, sel.GetForeground()))
}

// StyleDialogList is a dialog list box's rows (a property sheet's page list).
func StyleDialogList() tcell.Style {
	return On(or(active.DialogListBg, active.DialogBg), active.DialogText)
}

// StyleDialogListBorder is the line beside a dialog list box, on the dialog
// ground.
func StyleDialogListBorder() tcell.Style {
	return On(active.DialogBg, or(active.DialogListBorder, active.DialogLine))
}

// StyleDialogListInactiveSelected is a dialog list's selected row while the
// list does not have focus.
func StyleDialogListInactiveSelected() tcell.Style {
	return On(or(active.DialogListInactiveSelectedBg, active.DialogBg),
		or(active.DialogListInactiveSelectedText, active.DialogTextHighlight))
}

// StyleDialogListSelected is a dialog list's selected row while the list has
// focus: a page list, a file dialog's list, a list dialog.
func StyleDialogListSelected() tcell.Style {
	sel := StyleSelected()
	return On(or(active.DialogListSelectedBg, sel.GetBackground()), or(active.DialogListSelectedText, sel.GetForeground()))
}

// StyleControlMark is an enabled check box's or radio option's mark cell,
// between its brackets, whose brackets are drawn in st: DialogText on the
// palette's ControlMarkBg, focused or not, or st itself when the palette
// leaves ControlMarkBg unset.
func StyleControlMark(st tcell.Style) tcell.Style {
	if active.ControlMarkBg == tcell.ColorDefault {
		return st
	}
	return On(active.ControlMarkBg, active.DialogText)
}

// StyleControlBracket is an enabled, unfocused check box's or radio option's
// brackets, drawn otherwise in st: st in ControlBracket, or st itself when
// the palette leaves ControlBracket unset.
func StyleControlBracket(st tcell.Style) tcell.Style {
	if active.ControlBracket == tcell.ColorDefault {
		return st
	}
	return st.Foreground(active.ControlBracket)
}

// StyleInputCaret is a focused text field's caret cell: InputCaretBg/Text,
// else StyleActiveBlock.
func StyleInputCaret() tcell.Style {
	if active.InputCaretBg == tcell.ColorDefault {
		return StyleActiveBlock()
	}
	return On(active.InputCaretBg, or(active.InputCaretText, active.InputBg))
}

// StylePropertyRowFocus is a focused read-only property-sheet row:
// PropertyRowFocusBg/Text, else StyleSelected.
func StylePropertyRowFocus() tcell.Style {
	if active.PropertyRowFocusBg == tcell.ColorDefault {
		return StyleSelected()
	}
	return On(active.PropertyRowFocusBg, or(active.PropertyRowFocusText, active.DialogText))
}

// StyleTitleWeight is st in bold, the weight of a title or heading, or st
// itself in regular weight when the palette sets TitlesPlain.
func StyleTitleWeight(st tcell.Style) tcell.Style {
	return st.Bold(!active.TitlesPlain)
}

// StyleControlFocusLabel is a focused check box's or radio option's label.
func StyleControlFocusLabel() tcell.Style {
	return On(active.DialogBg, or(active.ControlFocusLabel, active.DialogAccent))
}

// StyleDropDownField is a closed DropDown's brackets and arrow, in border
// colour fg.
func StyleDropDownField(fg tcell.Color) tcell.Style {
	return On(or(active.DropDownFieldBg, active.DialogBg), fg)
}

// StyleDropDownList is an open DropDown's item list.
func StyleDropDownList() tcell.Style {
	return On(or(active.DropDownListBg, active.MenuBar), or(active.DropDownListText, active.MenuText))
}

// StyleDropDownListSelected is an open DropDown's highlighted item.
func StyleDropDownListSelected() tcell.Style {
	return On(or(active.DropDownListSelectedBg, active.MenuSelected), or(active.DropDownListSelectedText, active.MenuSelectedText))
}

// StyleDropDownListBorder frames an open DropDown's list; ok is false when the
// palette draws no frame.
func StyleDropDownListBorder() (st tcell.Style, ok bool) {
	if active.DropDownListBorder == tcell.ColorDefault {
		return tcell.StyleDefault, false
	}
	return On(or(active.DropDownListBg, active.MenuBar), active.DropDownListBorder), true
}

// PanelTitleIsStatic reports whether panel title rows are static information bars
// (InfoBarBg) rather than captions following focus.
func PanelTitleIsStatic() bool { return active.InfoBarBg != tcell.ColorDefault }

// styleInfoBar is a panel's title row drawn as an information bar. Without
// InfoBarBg it is StyleTitleInactive.
func styleInfoBar() tcell.Style {
	if !PanelTitleIsStatic() {
		return StyleTitleInactive()
	}
	return On(active.InfoBarBg, or(active.InfoBarText, active.Text))
}

// StyleTreeCaption is a TreeView's title on its top border, as drawn when
// TreeCaptionBar is off: TreeCaptionActiveBg/Text while the tree has focus,
// else TreeCaptionBg/Text; each falls back to TextHighlight on PanelBg.
func StyleTreeCaption(focused bool) tcell.Style {
	if focused {
		return On(or(active.TreeCaptionActiveBg, active.PanelBg), or(active.TreeCaptionActiveText, active.TextHighlight))
	}
	return On(or(active.TreeCaptionBg, active.PanelBg), or(active.TreeCaptionText, active.TextHighlight))
}

// StylePanelTitle is a panel's own title row: styleInfoBar when the palette
// sets InfoBarBg, else the active or inactive caption.
func StylePanelTitle(isActive bool) tcell.Style {
	switch {
	case PanelTitleIsStatic():
		return styleInfoBar()
	case isActive:
		return StyleTitleActive()
	}
	return StyleTitleInactive()
}

// StyleControlFocusMark is a focused check box's or radio option's brackets,
// and its mark unless StyleControlMark gives the mark its own cell.
func StyleControlFocusMark() tcell.Style {
	return On(active.DialogBg, or(active.ControlFocusMark, active.DialogAccent))
}

// StyleTabGroupBar is the ground of a titled TabGroup's tab row and of host
// chrome beside it (Activity Monitor's period row): the tab strip under
// TabGroupAsTabBar, else the chart-section strip.
func StyleTabGroupBar() tcell.Style {
	if active.TabGroupAsTabBar {
		return StyleTabBar()
	}
	return StyleChartSectionText()
}
