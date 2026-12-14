package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
)

func (b Board) handleMouseMsg(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		return b.handleMouseWheel(msg)
	case tea.MouseButtonLeft:
		// Left-click is gated to normalMode and the action menu -- clicks
		// never leak into the other modals, unlike wheel scrolling which is
		// extended to all of them.
		if msg.Action != tea.MouseActionPress {
			return b, nil
		}
		switch b.mode {
		case normalMode:
			return b.handleMouseClick(msg)
		case actionMenuMode:
			return b.handleActionMenuClick(msg)
		}
	}
	return b, nil
}

// handleMouseWheel routes a wheel event by mode, mirroring each surface's
// keyboard navigation model: normalMode scrolls the card list/detail panel,
// the list modals move their row cursor (clamped, not wrapped, unlike their
// j/k handlers), filterMode skips header rows while clamping, helpMode
// scrolls its viewport, and every other mode (no scrollable content) is a
// no-op.
func (b Board) handleMouseWheel(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch b.mode {
	case normalMode:
		return b.handleMouseScroll(msg)
	case helpMode:
		return b.handleHelpWheel(msg)
	case prListMode:
		return b.handlePRListWheel(msg)
	case milestoneListMode:
		return b.handleMilestoneListWheel(msg)
	case agentListMode:
		return b.handleAgentListWheel(msg)
	case assignMode:
		return b.handleAssignWheel(msg)
	case gitPanelMode:
		return b.handleGitPanelWheel(msg)
	case actionMenuMode:
		b.actionMenu.cursor = clampActionMenuCursor(b.actionMenu.items, b.actionMenu.cursor, msg.Button == tea.MouseButtonWheelDown)
		return b, nil
	case prPickerMode:
		return b.handlePRPickerWheel(msg)
	case filterMode, filterSearchMode:
		b.filterCursor = clampCursor(b.filterCursor, len(b.visibleFilterItems()), msg.Button == tea.MouseButtonWheelDown)
		return b, nil
	}
	return b, nil
}

func (b Board) handleHelpWheel(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Button == tea.MouseButtonWheelDown {
		maxOffset := b.helpMaxScrollOffset()
		if b.helpScrollOffset < maxOffset {
			b.helpScrollOffset++
		}
	} else if b.helpScrollOffset > 0 {
		b.helpScrollOffset--
	}
	return b, nil
}

func (b Board) handlePRListWheel(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	b.prList.cursor = clampCursor(b.prList.cursor, len(b.prList.entries), msg.Button == tea.MouseButtonWheelDown)
	return b, nil
}

func (b Board) handleMilestoneListWheel(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	b.milestoneList.cursor = clampCursor(b.milestoneList.cursor, len(b.milestoneList.entries), msg.Button == tea.MouseButtonWheelDown)
	return b, nil
}

func (b Board) handleAgentListWheel(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Recompute live rather than using a cached length: agentListEntries()
	// reflects the current tmux/cenci state, which can change between
	// renders (see docs/list-cursor-invariants.md).
	entries := b.agentListEntries()
	b.agentList.cursor = clampCursor(b.agentList.cursor, len(entries), msg.Button == tea.MouseButtonWheelDown)
	b.statusBar.SetActionHints(b.agentRowHints(entries))
	return b, nil
}

func (b Board) handleAssignWheel(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	b.assign.cursor = clampCursor(b.assign.cursor, len(b.assign.items), msg.Button == tea.MouseButtonWheelDown)
	return b, nil
}

func (b Board) handleGitPanelWheel(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	b.gitPanel.cursor = clampCursor(b.gitPanel.cursor, len(b.gitPanel.items), msg.Button == tea.MouseButtonWheelDown)
	return b, nil
}

func (b Board) handlePRPickerWheel(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Read LinkedPRs live rather than a cached count: an async board refresh
	// can shrink the selected card's PRs while the picker is open, mirroring
	// the defensive clamp in handlePRPickerModeKey (mode_handlers.go).
	prCount := len(b.selectedCard().LinkedPRs)
	// prCount == 0 mirrors handlePRPickerModeKey: no valid index exists at
	// all, so close the picker instead of clamping to a nonexistent element.
	if prCount == 0 {
		b.closePRPickerNoPRs()
		return b, nil
	}
	b.prPickerIndex = clampCursor(b.prPickerIndex, prCount, msg.Button == tea.MouseButtonWheelDown)
	return b, nil
}

// handleActionMenuClick resolves a tap against the menu box exactly as the
// renderer drew it (the same content, box and origin). A tap on an item row
// puts the cursor there and runs it like Enter, so it goes through
// runActionMenuCommand and dispatchBinding; a tap on a separator, the title,
// the scroll indicators, the hints or the box's own border and padding does
// nothing; a tap outside the box closes the menu like the close command.
func (b Board) handleActionMenuClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if b.compact() {
		return b.handleActionMenuSheetClick(msg)
	}
	content, width := b.actionMenuContent()
	box := b.modalBox(content, width)
	x0, y0 := b.modalOrigin(box)
	if msg.X < x0 || msg.X >= x0+lipgloss.Width(box) || msg.Y < y0 || msg.Y >= y0+lipgloss.Height(box) {
		return b.runActionMenuCommand(keymap.CommandActionMenuClose)
	}

	col := msg.X - x0 - modalContentInsetX
	if col < 0 || col >= modalContentWidth(width) {
		return b, nil
	}
	layout := b.actionMenuRows()
	contentLine := msg.Y - y0 - modalContentInsetY
	item := layout.start + contentLine - layout.firstRowLine
	if contentLine < layout.firstRowLine || item >= layout.end || b.actionMenu.items[item].label == "" {
		return b, nil
	}
	b.actionMenu.cursor = item
	return b.runActionMenuCommand(keymap.CommandActionMenuRun)
}

// handleActionMenuSheetClick is handleActionMenuClick for the compact layout's
// bottom sheet. It resolves the tap through actionMenuSheet, the same lines the
// renderer drew: a tap on an item line, or on the blank spacer after it in the
// spaced form, runs that item like Enter; a tap above the sheet closes the menu;
// the rule, title, separators, scroll indicators, blank lines and hints do
// nothing.
func (b Board) handleActionMenuSheetClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	sheet := b.actionMenuSheet()
	if msg.Y < sheet.top {
		return b.runActionMenuCommand(keymap.CommandActionMenuClose)
	}
	item := sheet.itemAt(msg.Y)
	if item < 0 {
		return b, nil
	}
	b.actionMenu.cursor = item
	return b.runActionMenuCommand(keymap.CommandActionMenuRun)
}

// pane names the screen region a mouse event lands in.
type pane int

const (
	paneNone pane = iota
	paneList
	paneDetail
)

// paneAt is the one place the pane geometry lives, so wheel and click hit
// testing never keep a private copy of it. The compact layout shows one pane
// at a time, so the screen decides (compactShowsDetail), not x, and only the
// body rows belong to it. The two-pane layout splits at the left panel's 2/5
// width and, as before, treats every row as part of its pane.
func (b Board) paneAt(x, y int) pane {
	if b.compact() {
		rows := b.compactRows()
		switch {
		case y < rows.bodyY || y >= rows.bodyY+rows.bodyH:
			return paneNone
		case b.compactShowsDetail():
			return paneDetail
		}
		return paneList
	}
	if x <= (b.Width-2)*2/5 {
		return paneList
	}
	return paneDetail
}

func (b Board) handleMouseScroll(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch b.paneAt(msg.X, msg.Y) {
	case paneNone:
		return b, nil
	case paneList:
		// Left panel: scroll card list by moving cursor (like j/k).
		col := &b.Columns[b.ActiveTab]
		if len(col.Cards) == 0 {
			return b, nil
		}
		if msg.Button == tea.MouseButtonWheelDown {
			maxIdx := len(col.Cards) - 1
			if b.searchQuery != "" || b.hasActiveFilters() {
				maxIdx = len(b.filteredCards()) - 1
			}
			if col.Cursor < maxIdx {
				col.Cursor++
			}
		} else {
			if col.Cursor > 0 {
				col.Cursor--
			}
		}
		b.onCursorMoved()
	case paneDetail:
		// Right panel: scroll detail body.
		if msg.Button == tea.MouseButtonWheelDown {
			b.scrollDetailDown()
		} else {
			if b.detailScrollOffset > 0 {
				b.detailScrollOffset--
			}
		}
	}
	return b, nil
}

func (b Board) handleMouseClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if b.compact() {
		return b.handleCompactClick(msg)
	}

	// Row 0 = border title bar (tab labels).
	if msg.Y == 0 {
		return b.handleTabClick(msg)
	}

	// Left panel card click: content starts at Y=2 (row 0 = outer border
	// title, row 1 = panel top border).
	if b.paneAt(msg.X, msg.Y) == paneList {
		return b.handleCardClick(msg, 2, false)
	}

	return b, nil
}

func inZone(z tabZone, x int) bool {
	return x >= z.start && x < z.start+z.width
}

// handleCompactClick resolves a tap on the single-pane compact layout against
// the geometry its renderer used (compactRows, compactHeader, compactActionBar):
// the header's outer thirds switch column, a card row opens that card, a bar
// button dispatches its binding, and everything else is inert. Header and bar
// taps cancel any pending key sequence, as a cursor move already does.
func (b Board) handleCompactClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	rows := b.compactRows()
	mode := keymap.ModeNormal
	if b.compactShowsDetail() {
		mode = keymap.ModeDetail
	}
	switch {
	case msg.Y == rows.headerY && len(b.Columns) > 0:
		_, zones := b.compactHeader(b.Width)
		id := keymap.CommandNavColumnNext
		if inZone(zones.prev, msg.X) {
			id = keymap.CommandNavColumnPrev
		} else if !inZone(zones.next, msg.X) {
			return b, nil
		}
		b.cancelPendingInput()
		return b.dispatchBinding(mode, keymap.Binding{Kind: keymap.BindingCommand, Command: id}, false)
	case rows.barY >= 0 && msg.Y >= rows.barY && msg.Y < rows.barY+rows.barH:
		_, zones := b.compactActionBar(b.Width)
		for _, z := range zones {
			if inZone(z.tabZone, msg.X) && msg.Y >= rows.barY+z.row && msg.Y < rows.barY+z.row+z.height {
				b.cancelPendingInput()
				return b.dispatchBinding(mode, z.binding, false)
			}
		}
	case b.paneAt(msg.X, msg.Y) == paneList:
		return b.handleCardClick(msg, rows.bodyY, true)
	}
	return b, nil
}

// cancelPendingInput drops a pending key sequence or reference prompt and
// restores the focus hints, so a tap never leaves a stale which-key bar.
func (b *Board) cancelPendingInput() {
	b.clearPendingSeq()
	b.clearPendingRefs()
	b.restoreFocusHints()
}

func (b Board) handleTabClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	zones := borderTitleZones(b.Columns, b.Width, b.borderTitleCounts())
	for i, zone := range zones {
		if msg.X >= zone.start && msg.X < zone.start+zone.width {
			if i != b.ActiveTab {
				b.switchColumn(i)
			}
			return b, nil
		}
	}

	return b, nil
}

// handleCardClick selects the card whose rendered rows cover msg.Y, and with
// open also opens its detail (the compact layout, where selecting alone shows
// nothing). startY is the panel's first content row. Only cards the list
// renders in full are hittable: the walk stops where viewCardList does,
// reserving the row of the "more below" indicator, so neither indicator row
// maps to a card.
func (b Board) handleCardClick(msg tea.MouseMsg, startY int, open bool) (tea.Model, tea.Cmd) {
	if len(b.Columns) == 0 || b.ActiveTab >= len(b.Columns) {
		return b, nil
	}
	col := &b.Columns[b.ActiveTab]

	// Use filtered cards when search or a filter is active.
	cards := col.Cards
	if b.searchQuery != "" || b.hasActiveFilters() {
		cards = b.filteredCards()
	}
	if len(cards) == 0 {
		return b, nil
	}

	// Account for scroll offset and up-arrow indicator.
	panelHeight, leftContentWidth, _ := b.layoutDimensions()
	available := panelHeight
	currentY := startY
	if col.ScrollOffset > 0 {
		currentY++ // up-arrow indicator takes 1 row
		available--
	}

	columnNames := make([]string, len(b.Columns))
	for i, c := range b.Columns {
		columnNames[i] = c.Title
	}

	// Walk the cards viewCardList draws in full (visibleCardEnd is the shared
	// arithmetic, including the down indicator's row). The blank rows between
	// cards belong to no card, so a tap on one finds none.
	heights := b.cardHeights(cards, leftContentWidth, columnNames)
	end := b.visibleCardEnd(heights, col.ScrollOffset, available)
	for i := col.ScrollOffset; i < end; i++ {
		if i > col.ScrollOffset {
			currentY += b.cardGap()
		}
		if msg.Y >= currentY && msg.Y < currentY+heights[i] {
			col.Cursor = i
			b.onCursorMoved()
			if open {
				return b.runNormalCommand(keymap.CommandNavDetailFocus)
			}
			return b, nil
		}
		currentY += heights[i]
	}

	return b, nil
}
