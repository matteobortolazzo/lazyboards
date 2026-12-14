package main

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/cenciwatch"
	"github.com/matteobortolazzo/lazyboards/internal/config"
	"github.com/matteobortolazzo/lazyboards/internal/debuglog"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
)

// Package-level glamour renderer cache.
// Safe because BubbleTea is single-threaded (all View/Update calls on main goroutine).
var (
	cachedGlamourRenderer      *glamour.TermRenderer
	cachedGlamourRendererWidth int
)

func (b Board) View() string {
	// Persist the stack of any panic during rendering before BubbleTea's
	// recovery restores the terminal and wipes it. See Board.Update.
	defer debuglog.RecoverCrash("View")

	if b.Width == 0 {
		return ""
	}

	if b.mode == loadingMode {
		loadingText := b.spinner.View() + " Loading board..."
		return lipgloss.Place(b.Width, b.Height, lipgloss.Center, lipgloss.Center, loadingText)
	}

	if b.mode == errorMode {
		errorText := "Error: " + b.loadErr + "\n\n" + b.statusBar.View(b.Width, 0, 0)
		return lipgloss.Place(b.Width, b.Height, lipgloss.Center, lipgloss.Center, errorText)
	}

	if b.mode == configMode {
		return b.viewConfigModal()
	}

	if b.mode == trustConfirmMode {
		// Rendered as its own standalone, centered screen (mirroring
		// loadingMode/errorMode above) rather than spliced into the board
		// panels' helpBar the way closeConfirmMode/labelConfirmMode are:
		// trustConfirmMode is entered by main.go before the first board
		// fetch ever runs (Init() returns nil for it), so b.Columns is
		// still empty here -- the len(b.Columns) == 0 guard below would
		// render a blank screen if this prompt tried to reuse the
		// board-panels-plus-helpBar shape.
		return b.viewTrustConfirmPrompt()
	}

	if len(b.Columns) == 0 {
		return ""
	}

	// Outer border consumes 2 chars width, 2 lines height. The compact layout
	// has no outer border.
	innerWidth := b.Width - 2
	if b.compact() {
		innerWidth = b.Width
	}

	col := b.Columns[b.ActiveTab]
	// When a search query or global filter is active, display only filtered cards.
	// Compute filtered cards once and reuse throughout View().
	displayCol := col
	var filtered []Card
	if b.searchQuery != "" || b.hasActiveFilters() {
		filtered = b.filteredCards()
		cursor := col.Cursor
		if len(filtered) == 0 {
			cursor = 0
		} else if cursor >= len(filtered) {
			cursor = len(filtered) - 1
		}
		displayCol = Column{
			Title:        col.Title,
			Cards:        filtered,
			Cursor:       cursor,
			ScrollOffset: col.ScrollOffset,
		}
	}

	helpBar := b.boardStatus(innerWidth, b.compactBarShown())
	if b.refreshing {
		helpBar = b.spinner.View() + " Refreshing..."
	}
	if b.mode == labelConfirmMode && b.labelConfirm.currentIdx < len(b.labelConfirm.unknownLabels) {
		label := b.labelConfirm.unknownLabels[b.labelConfirm.currentIdx]
		suffix := promptParenthetical(b.keys.Entries(keymap.ModeLabelConfirm, ""), keymap.CommandLabelConfirmCreate, keymap.CommandLabelConfirmCancel)
		chrome := lipgloss.Width(fmt.Sprintf(labelConfirmPromptFmt, "", suffix))
		helpBar = fmt.Sprintf(labelConfirmPromptFmt, fitQuotedTitle(label, innerWidth, chrome), suffix)
	}
	if b.mode == closeConfirmMode {
		card := b.closeConfirm.card
		suffix := promptParenthetical(b.keys.Entries(keymap.ModeCloseConfirm, ""), keymap.CommandCloseConfirmConfirm, keymap.CommandCloseConfirmCancel)
		chrome := lipgloss.Width(fmt.Sprintf(closeConfirmPromptFmt, card.Number, "", suffix))
		helpBar = fmt.Sprintf(closeConfirmPromptFmt, card.Number, fitQuotedTitle(card.Title, innerWidth, chrome), suffix)
	}

	if b.mode == createMode || b.mode == creatingMode {
		return b.viewCreateModal()
	}

	if b.mode == prPickerMode {
		return b.viewPRPickerModal()
	}

	if b.mode == helpMode {
		return b.viewHelpModal()
	}

	if b.mode == commentMode {
		return b.viewCommentModal()
	}

	if b.mode == deleteMode {
		return b.viewDeleteModal()
	}

	if b.mode == filterMode || b.mode == filterSearchMode {
		return b.viewFilterModal()
	}

	if b.mode == assignMode {
		return b.viewAssignModal()
	}

	if b.mode == gitPanelMode {
		return b.viewGitPanelModal()
	}

	if b.mode == actionMenuMode && !b.compact() {
		return b.viewActionMenuModal()
	}

	if b.mode == prListMode {
		return b.viewPRListModal()
	}

	if b.mode == milestoneListMode {
		return b.viewMilestoneListModal()
	}

	if b.mode == agentListMode {
		return b.viewAgentListModal()
	}

	if b.mode == dispatchMode {
		return b.viewDispatchModal()
	}

	if b.focusResultOnly() {
		if lipgloss.Height(helpBar) > b.Height {
			return renderLevelMessage("", ansi.Hardwrap(b.statusBar.focusLocator, b.Width, true), b.statusBar.level)
		}
		return helpBar
	}

	if b.compact() {
		view := b.viewCompact(displayCol, helpBar)
		if b.mode == actionMenuMode {
			// The action menu is a sheet rising from the bottom of the board,
			// not a centered box (action_menu_sheet.go).
			return b.viewActionMenuSheet(view)
		}
		return view
	}

	// Panel dimensions.
	panelHeight, leftContentWidth, rightContentWidth := b.layoutDimensions()

	// Set panel border styles based on detail focus.
	var leftStyle, rightStyle lipgloss.Style
	if b.detailFocused {
		leftStyle = leftPanelStyle.BorderForeground(lipgloss.Color("240"))
		rightStyle = rightPanelStyle.BorderForeground(lipgloss.Color("15"))
	} else {
		leftStyle = leftPanelStyle
		rightStyle = rightPanelStyle
	}
	leftPanel := b.viewCardList(displayCol, panelHeight, leftContentWidth, leftStyle)
	rightPanel := b.viewCardDetail(displayCol, rightContentWidth, panelHeight, rightStyle)
	panels := lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)

	// Assemble inner content.
	inner := lipgloss.JoinVertical(lipgloss.Left, panels, helpBar)

	// Render with normal outer border, then replace the top line with the border title.
	rendered := outerStyle.Width(innerWidth).Render(inner)
	borderTitle := buildBorderTitle(b.Columns, b.ActiveTab, b.Width, b.borderTitleCounts())
	lines := strings.SplitN(rendered, "\n", 2)
	if len(lines) == 2 {
		return borderTitle + "\n" + lines[1]
	}
	return rendered
}

// The counts stay visible alongside a focus result, even if the address
// takes a second line. Measure exactly the same text for mouse hit testing.
func (b Board) boardStatus(width int, hideHints bool) string {
	running, needInput, done, failed, stopped, idle := b.agentCounts()
	bar := b.statusBar
	bar.prGlyph, bar.hideHints = b.glyphs().linkedPR, hideHints
	line := bar.View(width, running, needInput, b.prIndicatorCount(), done, failed, stopped, idle)
	if bar.focusLocator != "" && width > 0 {
		return ansi.Wrap(line, width, "")
	}
	return line
}

func (b Board) extraStatusRows(width int) int {
	if b.statusBar.focusLocator == "" || b.refreshing || b.mode == labelConfirmMode || b.mode == closeConfirmMode {
		return 0
	}
	// Timed messages replace hints. Asking about action buttons here would
	// recurse into compactRows while it computes their position.
	return lipgloss.Height(b.boardStatus(width, false)) - 1
}

// Keep the full address visible if the result and even one board row
// cannot coexist. The hidden board has no mouse targets.
func (b Board) focusResultOnly() bool {
	if b.statusBar.focusLocator == "" || b.mode != normalMode || b.refreshing {
		return false
	}
	if b.compact() {
		return b.Height < 3+b.extraStatusRows(b.Width)
	}
	return b.Height < 8+b.extraStatusRows(b.Width-2)
}

// tabZone describes one column's rendered tab-bar label: its text (exactly
// as buildBorderTitle rendered it, at whatever truncation rung the ladder
// selected) and its cell-position/width within the rendered border-title
// line. It is the single source of truth shared by buildBorderTitle
// (rendering) and handleTabClick (hit-testing) so the two can never disagree
// about label text or geometry (#519).
type tabZone struct {
	label string
	start int
	width int
}

// columnCountSuffix is the count token after a column title, shared by the tab
// bar and the compact header: "(filtered/total) ●" when fc[i] >= 0 (a filter or
// search is active), "(total)" otherwise.
func columnCountSuffix(fc []int, i, total int) string {
	if fc != nil && i < len(fc) && fc[i] >= 0 {
		return fmt.Sprintf("(%d/%d) ●", fc[i], total)
	}
	return fmt.Sprintf("(%d)", total)
}

// borderTitleZones runs the same progressive-truncation ladder buildBorderTitle
// uses and returns one zone per column with the label text it chose and that
// label's cell start/width within the rendered border-title line (measured
// from the left edge, i.e. including the "prefix" glyphs). Returns nil if the
// ladder drops labels entirely (even numbers-only doesn't fit) or if columns
// is empty. filteredCounts is optional: when non-nil, filteredCounts[i] >= 0
// means show "filteredCounts[i]/len(col.Cards)" instead of "(len(col.Cards))"
// for column i.
func borderTitleZones(columns []Column, totalWidth int, filteredCounts ...[]int) []tabZone {
	if len(columns) == 0 {
		return nil
	}

	var fc []int
	if len(filteredCounts) > 0 {
		fc = filteredCounts[0]
	}
	borderStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	prefixWidth := lipgloss.Width(borderStyle.Render("╭─ "))
	suffixWidth := lipgloss.Width(borderStyle.Render("╮"))
	sepWidth := lipgloss.Width(borderStyle.Render(" ─ "))

	// Minimum fill is 2 cells visual.
	minFillWidth := 2
	availableForLabels := totalWidth - prefixWidth - suffixWidth - minFillWidth

	widthOf := func(texts []string) int {
		w := 0
		for i, text := range texts {
			if i > 0 {
				w += sepWidth
			}
			w += lipgloss.Width(text)
		}
		return w
	}

	countSuffix := func(i int, total int) string {
		return columnCountSuffix(fc, i, total)
	}

	// Try 1: Full titles.
	// col.Title comes from the repo-local, untrusted .lazyboards.yml config,
	// so it is sanitized here (before composition/truncation) and reused
	// below wherever the raw title would otherwise be rendered (#500).
	sanitizedTitles := make([]string, len(columns))
	for i, col := range columns {
		sanitizedTitles[i] = sanitizeSingleLine(col.Title)
	}
	texts := make([]string, len(columns))
	for i, col := range columns {
		texts[i] = fmt.Sprintf("[%d] %s %s", i+1, sanitizedTitles[i], countSuffix(i, len(col.Cards)))
	}
	textsWidth := widthOf(texts)

	if textsWidth > availableForLabels {
		// Try 2: Truncated titles.
		// Compute how much space separators take.
		totalSepWidth := 0
		if len(columns) > 1 {
			totalSepWidth = sepWidth * (len(columns) - 1)
		}
		perLabel := (availableForLabels - totalSepWidth) / len(columns)
		// Each label has "[N] " prefix overhead (4 cells for single-digit, 5 for double-digit).
		// Find max title cells after subtracting prefix overhead.
		truncTexts := make([]string, len(columns))
		canTruncate := true
		for i, col := range columns {
			numPrefix := fmt.Sprintf("[%d] ", i+1)
			prefixCells := lipgloss.Width(numPrefix)
			cntSuffix := " " + countSuffix(i, len(col.Cards))
			suffixCells := lipgloss.Width(cntSuffix)
			maxTitleCells := perLabel - prefixCells - suffixCells
			if maxTitleCells < 1 {
				canTruncate = false
				break
			}
			truncTexts[i] = numPrefix + ansi.Truncate(sanitizedTitles[i], maxTitleCells, "…") + cntSuffix
		}

		if canTruncate {
			texts = truncTexts
			textsWidth = widthOf(texts)
		}

		// Try 3: Numbers only.
		if !canTruncate || textsWidth > availableForLabels {
			numTexts := make([]string, len(columns))
			for i, col := range columns {
				numTexts[i] = fmt.Sprintf("[%d] %s", i+1, countSuffix(i, len(col.Cards)))
			}
			texts = numTexts
			textsWidth = widthOf(texts)
		}

		// Try 4: If even numbers-only exceeds available space, drop labels entirely.
		if textsWidth > availableForLabels {
			return nil
		}
	}

	zones := make([]tabZone, len(texts))
	pos := prefixWidth
	for i, text := range texts {
		if i > 0 {
			pos += sepWidth
		}
		w := lipgloss.Width(text)
		zones[i] = tabZone{label: text, start: pos, width: w}
		pos += w
	}
	return zones
}

// buildBorderTitle constructs the top border line with embedded column names.
// Format: prefix [1] Name sep [2] Name sep...fill suffix.
// When the terminal is too narrow, titles are progressively truncated.
// If even truncated titles don't fit, falls back to just [N] per column.
// filteredCounts is optional: when non-nil, filteredCounts[i] >= 0 means show
// "filteredCounts[i]/len(col.Cards)" instead of "(len(col.Cards))" for column i.
func buildBorderTitle(columns []Column, activeTab, totalWidth int, filteredCounts ...[]int) string {
	borderFg := lipgloss.Color("240")
	borderStyle := lipgloss.NewStyle().Foreground(borderFg)

	prefixStr := borderStyle.Render("╭─ ")
	suffixChar := borderStyle.Render("╮")
	prefixWidth := lipgloss.Width(prefixStr)
	suffixWidth := lipgloss.Width(suffixChar)

	// renderLabels builds styled labels from text strings and joins them.
	renderLabels := func(texts []string) (string, int) {
		separator := borderStyle.Render(" ─ ")
		var styled []string
		for i, text := range texts {
			if i == activeTab {
				styled = append(styled, activeBorderTitleStyle.Render(text))
			} else {
				styled = append(styled, inactiveBorderTitleStyle.Render(text))
			}
		}
		joined := strings.Join(styled, separator)
		return joined, lipgloss.Width(joined)
	}

	zones := borderTitleZones(columns, totalWidth, filteredCounts...)
	texts := make([]string, len(zones))
	for i, z := range zones {
		texts[i] = z.label
	}
	joined, joinedWidth := renderLabels(texts)

	// Fill remaining width with ─.
	fillWidth := totalWidth - prefixWidth - joinedWidth - suffixWidth - 1
	if fillWidth < 1 {
		fillWidth = 1
	}
	fill := borderStyle.Render(" " + strings.Repeat("─", fillWidth))

	return prefixStr + joined + fill + suffixChar
}

// borderTitleCounts derives the filteredCounts override passed to
// buildBorderTitle for the tab bar's "(N)"/"(f/N)" count suffix. When a
// search query is active, every column gets its own filter+search count
// (via b.filteredCardsIn, the same matching implementation b.filteredCards
// uses for the active tab, with the board-wide search seeds computed once
// and reused across columns) since the query persists across tab switches
// and every column's count stays meaningful. Otherwise, when a global
// filter is active (and no search), every column gets its own filtered
// count via b.filteredCardsForColumn. When neither is active, returns nil
// so buildBorderTitle falls back to its plain "(total)" rung.
func (b *Board) borderTitleCounts() []int {
	if b.searchQuery != "" {
		q := normalizeSearchQuery(b.searchQuery)
		seeds := collectSearchSeeds(b.Columns, q)
		fc := make([]int, len(b.Columns))
		for i := range b.Columns {
			fc[i] = len(b.filteredCardsIn(i, seeds, true))
		}
		return fc
	}
	if b.hasActiveFilters() {
		fc := make([]int, len(b.Columns))
		for i := range b.Columns {
			fc[i] = b.filteredCardsForColumn(i)
		}
		return fc
	}
	return nil
}

// headerZones are the compact header's tap targets: the outer thirds, because
// a one-cell arrow is not a tappable target. Both are zero-width when there is
// a single column. The middle third is inert.
type headerZones struct{ prev, next tabZone }

// compactHeader renders the compact layout's one-row column header,
// "< <title> <count>  <i>/<n> >", centered between the arrows, and returns the
// tap zones it implies. It measures and truncates in cells (never runes) and
// degrades title -> count and position -> position only, so the position
// survives the narrowest terminals. A single column has no arrows or position.
func (b Board) compactHeader(width int) (string, headerZones) {
	col := b.Columns[b.ActiveTab]
	multi := len(b.Columns) > 1
	count := columnCountSuffix(b.borderTitleCounts(), b.ActiveTab, len(col.Cards))
	title := sanitizeSingleLine(col.Title)

	inner, budget := width, width
	tail := " " + count
	pos := ""
	var zones headerZones
	if multi {
		pos = fmt.Sprintf("%d/%d", b.ActiveTab+1, len(b.Columns))
		tail += "  " + pos
		inner = width - 2  // the arrows
		budget = inner - 2 // a one-cell margin either side
		zones = headerZones{
			prev: tabZone{start: 0, width: width / 3},
			next: tabZone{start: width - width/3, width: width / 3},
		}
	}

	titlePart, rest := "", tail
	switch tw := budget - lipgloss.Width(tail); {
	case tw >= 1 && title != "":
		titlePart = ansi.Truncate(title, tw, "…")
	case lipgloss.Width(strings.TrimLeft(tail, " ")) <= budget:
		rest = strings.TrimLeft(tail, " ")
	case multi:
		rest = pos
	}
	rest = truncateCell(rest, inner-lipgloss.Width(titlePart))

	text := activeBorderTitleStyle.Render(titlePart) + inactiveBorderTitleStyle.Render(rest)
	left := max(0, (inner-lipgloss.Width(titlePart)-lipgloss.Width(rest))/2)
	right := max(0, inner-lipgloss.Width(titlePart)-lipgloss.Width(rest)-left)
	line := strings.Repeat(" ", left) + text + strings.Repeat(" ", right)
	if multi {
		line = inactiveBorderTitleStyle.Render("<") + line + inactiveBorderTitleStyle.Render(">")
	}
	return line, zones
}

// compactListBarSpecs and compactDetailBarSpecs curate the compact action bar's
// buttons for the list and detail screens, in the same curated-label convention
// as normalHintSpecs: the label is fixed, the command id decides whether the
// button exists (it is bound) and what a tap dispatches.
var compactListBarSpecs = []hintSpec{
	{desc: "Menu", commands: []keymap.CommandID{keymap.CommandViewActionMenu}},
	{desc: "Search", commands: []keymap.CommandID{keymap.CommandBoardSearch}},
	{desc: "Filter", commands: []keymap.CommandID{keymap.CommandBoardFilter}},
	{desc: "Refresh", commands: []keymap.CommandID{keymap.CommandBoardRefresh}},
	{desc: "Help", commands: []keymap.CommandID{keymap.CommandHelp}},
}

var compactDetailBarSpecs = []hintSpec{
	{desc: "Back", commands: []keymap.CommandID{keymap.CommandDetailBlur}},
	{desc: "Menu", commands: []keymap.CommandID{keymap.CommandViewActionMenu}},
	{desc: "Edit", commands: []keymap.CommandID{keymap.CommandCardEdit}},
	{desc: "Open", commands: []keymap.CommandID{keymap.CommandCardOpenTicket}},
}

// barZone is one tappable action-bar button: its cells (brackets included in the
// one-row form, the whole block in the tall form), the rows of the bar it covers
// and the binding a tap dispatches.
type barZone struct {
	tabZone
	binding     keymap.Binding
	row, height int // first bar row of the block and how many rows it spans
}

// barButton is a bar button that exists: its fixed label and the binding a tap
// runs.
type barButton struct {
	desc    string
	binding keymap.Binding
}

// compactActionBar renders the compact layout's tappable button rows and returns
// the zones it drew, so hit-testing and rendering share one source. A button
// exists only when its command is bound (detail table first, then the normal
// table, on the detail screen), so a tap can never be a no-op; buttons that do
// not fit are dropped whole from the right. The row map decides the form
// (compactRows): one row of [Label] buttons, or compactTallBarRows rows of
// full-width blocks. Outside normal mode taps are ignored, so the rows stay
// reserved but blank rather than advertise buttons that do nothing.
func (b Board) compactActionBar(width int) (string, []barZone) {
	rows := b.compactRows()
	if rows.barY < 0 || b.mode != normalMode {
		return "", nil
	}
	specs := compactListBarSpecs
	if b.compactShowsDetail() {
		specs = compactDetailBarSpecs
	}
	var buttons []barButton
	for _, spec := range specs {
		if binding, ok := b.barBinding(spec.commands[0]); ok {
			buttons = append(buttons, barButton{desc: spec.desc, binding: binding})
		}
	}
	if rows.barH == 1 {
		return oneRowBar(buttons, width)
	}
	return tallBar(buttons, width, rows.barH)
}

// compactBarShown reports whether the compact layout is drawing action bar
// buttons, in which case the status bar gives its key hints up (the buttons
// replace them). The hints stay while no button is drawn (no mouse support, a
// terminal too short or narrow, every command unbound, or any mode but normal,
// whose own hints have no buttons) and while a key sequence or reference prompt
// is pending, because the status bar is then the only list of what can complete
// it.
func (b Board) compactBarShown() bool {
	if !b.compact() || b.pendingSeq != "" || len(b.pendingRefs) > 0 {
		return false
	}
	_, zones := b.compactActionBar(b.Width)
	return len(zones) > 0
}

// oneRowBar lays the buttons out left to right as [Label] with one space
// between them, dropping those that do not fit.
func oneRowBar(buttons []barButton, width int) (string, []barZone) {
	var sb strings.Builder
	var zones []barZone
	x := 0
	for _, btn := range buttons {
		label := "[" + btn.desc + "]"
		gap := 0
		if x > 0 {
			gap = 1
		}
		w := lipgloss.Width(label)
		if x+gap+w > width {
			break
		}
		sb.WriteString(strings.Repeat(" ", gap) + hintKeyStyle.Render(label))
		zones = append(zones, barZone{tabZone: tabZone{label: label, start: x + gap, width: w}, binding: btn.binding, row: 0, height: 1})
		x += gap + w
	}
	return sb.String(), zones
}

// tallBarWidths divides width among the buttons: every button is at least its
// label plus 2 cells of padding, and the widths differ by at most one cell
// unless a long label needs more. A leftover cell goes to a button that needs it
// first, then to the earliest buttons. It keeps the longest prefix of buttons
// that can all fit and returns nil when not even the first one does.
func tallBarWidths(buttons []barButton, width int) []int {
	for n := len(buttons); n >= 1; n-- {
		base, spare := width/n, width%n
		widths := make([]int, n)
		fits := true
		for i, btn := range buttons[:n] {
			widths[i] = base
			if need := lipgloss.Width(btn.desc) + 2 - base; need > 0 {
				if need > spare {
					fits = false
					break
				}
				widths[i] += need
				spare -= need
			}
		}
		if !fits {
			continue
		}
		for i := 0; spare > 0 && i < n; i, spare = i+1, spare-1 {
			widths[i]++
		}
		return widths
	}
	return nil
}

// tallBar renders the buttons as full-width blocks h rows high, each label
// centered on the middle row, alternating between the two barButtonStyles so
// neighbours are visibly separate. Every cell of the bar belongs to a block, so
// the zones tile the width.
func tallBar(buttons []barButton, width, h int) (string, []barZone) {
	widths := tallBarWidths(buttons, width)
	if widths == nil {
		return "", nil
	}
	lines := make([]strings.Builder, h)
	zones := make([]barZone, 0, len(widths))
	x := 0
	for i, w := range widths {
		btn := buttons[i]
		style := barButtonStyles[i%len(barButtonStyles)]
		left := (w - lipgloss.Width(btn.desc)) / 2
		middle := strings.Repeat(" ", left) + btn.desc + strings.Repeat(" ", w-left-lipgloss.Width(btn.desc))
		for r := range lines {
			cell := strings.Repeat(" ", w)
			if r == h/2 {
				cell = middle
			}
			lines[r].WriteString(style.Render(cell))
		}
		zones = append(zones, barZone{tabZone: tabZone{label: btn.desc, start: x, width: w}, binding: btn.binding, row: 0, height: h})
		x += w
	}
	out := make([]string, h)
	for r := range lines {
		out[r] = lines[r].String()
	}
	return strings.Join(out, "\n"), zones
}

// barBinding finds the binding of command id in the active (column-overlaid)
// tables the compact screen dispatches against: the detail table first, then
// the normal table, on the detail screen; the normal table alone otherwise.
func (b Board) barBinding(id keymap.CommandID) (keymap.Binding, bool) {
	modes := []keymap.Mode{keymap.ModeNormal}
	if b.compactShowsDetail() {
		modes = []keymap.Mode{keymap.ModeDetail, keymap.ModeNormal}
	}
	for _, mode := range modes {
		for _, e := range b.keys.Entries(mode, b.activeColumnTitle()) {
			if e.Binding.Kind == keymap.BindingCommand && e.Binding.Command == id {
				return e.Binding, true
			}
		}
	}
	return keymap.Binding{}, false
}

// viewCompact assembles the single-pane layout: header row, then the card list
// or the card detail (compactShowsDetail), then the status bar and, when the row
// map reserves it, the action bar. col is the filter/search-adjusted active
// column View() already computed.
func (b Board) viewCompact(col Column, helpBar string) string {
	rows := b.compactRows()
	header, _ := b.compactHeader(b.Width)
	plain := lipgloss.NewStyle()
	var body string
	if b.compactShowsDetail() {
		body = b.viewCardDetail(col, b.Width, rows.bodyH, plain)
	} else {
		body = b.viewCardList(col, rows.bodyH, b.Width, plain)
	}
	parts := []string{header, body, helpBar}
	if rows.barY >= 0 {
		bar, _ := b.compactActionBar(b.Width)
		// A blank bar (outside normal mode) still holds its rows.
		bar += strings.Repeat("\n", max(0, rows.barH-1-strings.Count(bar, "\n")))
		parts = append(parts, bar)
	}
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// isHiddenLabel returns true if a label should be hidden from the colored dot display.
// The configured working label (case-insensitive) and any label matching a column name are hidden.
func isHiddenLabel(label string, columnNames []string, workingLabel string) bool {
	if workingLabel != "" && strings.EqualFold(label, workingLabel) {
		return true
	}
	for _, col := range columnNames {
		if strings.EqualFold(label, col) {
			return true
		}
	}
	return false
}

// agentBadgeKindWidth is the fixed cell width the agent kind is padded/
// truncated to, so badges align across cards regardless of agent-name
// length.
const agentBadgeKindWidth = 6

// agentStatusSymbol maps a cenci window status to its badge symbol.
// Returns "" for idle and any unknown status (no badge).
func agentStatusSymbol(status string) string {
	switch status {
	case "running":
		return "▶" // ▶
	case "done":
		return "✓" // ✓
	case "stopped":
		return "■" // ■
	case "need-input":
		return "!" // ! (single mark, consistent with the other statuses)
	case "failed":
		return "✗" // ✗
	default:
		return ""
	}
}

// agentBadgeText returns the fixed-width badge text "<kind> <symbol>" for a
// window status/agent, or "" when the status has no badge. When agent is empty
// the symbol is returned alone. The kind is truncated/space-padded to a stable
// cell width via truncateCell/padCell (per docs/terminal-rendering.md) so a
// CJK kind — whose runes are each 2 cells wide — occupies the same fixed
// cell width as an ASCII kind, keeping badges aligned across cards.
//
// Unlike sanitizeSingleLine (built for natural-language single-line fields,
// where an embedded newline is replaced with a space to preserve word
// boundaries), agent is a compact kind token (e.g. "claude", "codex") that
// never legitimately contains internal whitespace, so embedded
// whitespace/control runs are stripped entirely here rather than replaced
// with a space -- otherwise the synthetic separator space would itself
// consume one cell of the fixed agentBadgeKindWidth budget, truncating real
// content that would otherwise fit.
func agentBadgeText(status, agent string) string {
	symbol := agentStatusSymbol(status)
	if symbol == "" {
		return ""
	}
	agent = strings.Join(strings.Fields(sanitizeControlSequences(agent)), "")
	agent = strings.Map(func(r rune) rune {
		if isBidiOrZeroWidthRune(r) {
			return -1
		}
		return r
	}, agent)
	if agent == "" {
		return symbol
	}
	kind := padCell(truncateCell(agent, agentBadgeKindWidth), agentBadgeKindWidth)
	return kind + " " + symbol
}

// agentBadgeStyle maps a cenci window status to its badge style.
func agentBadgeStyle(status string) lipgloss.Style {
	switch status {
	case "running":
		return agentRunningStyle
	case "done":
		return agentDoneStyle
	case "stopped":
		return agentStoppedStyle
	case "need-input":
		return agentNeedInputStyle
	case "failed":
		return agentFailedStyle
	default:
		return lipgloss.NewStyle()
	}
}

// prStatus derives a single-PR status from GitHub's raw isDraft/mergeable/
// mergeStateStatus fields: one of "draft", "mergeable", "conflicting",
// "blocked", "unstable", or "unknown".
//
// Mergeable == "UNKNOWN" short-circuits to "unknown" before the draft/blocked
// checks -- an unresolved mergeability calculation must never be misreported
// as draft/blocked just because the PR also happens to match one of those
// signals. Draft is derived from IsDraft (not mergeStateStatus == "DRAFT")
// per the ticket, and is checked before mergeStateStatus's blocked-family
// values so a draft PR always reports as draft regardless of its
// mergeStateStatus.
func prStatus(pr LinkedPR) string {
	if pr.Mergeable == "UNKNOWN" {
		return "unknown"
	}
	if pr.IsDraft {
		return "draft"
	}
	if pr.Mergeable == "CONFLICTING" {
		return "conflicting"
	}
	switch pr.MergeStateStatus {
	case "BLOCKED", "BEHIND":
		return "blocked"
	case "UNSTABLE":
		return "unstable"
	case "DIRTY":
		// DIRTY means "the merge commit cannot be cleanly created" -- the
		// same real-world condition as Mergeable == "CONFLICTING" above.
		// Checked explicitly here (not left to fall through to Mergeable)
		// so conflict detection doesn't silently depend on Mergeable and
		// MergeStateStatus agreeing -- GitHub-side staleness/propagation
		// lag can leave Mergeable == "MERGEABLE" while MergeStateStatus
		// has already moved to DIRTY.
		return "conflicting"
	}
	// HAS_HOOKS ("mergeable with passing status and pre-receive hooks") and
	// CLEAN intentionally fall through to the Mergeable check below.
	if pr.Mergeable == "MERGEABLE" {
		return "mergeable"
	}
	return "unknown"
}

// prStatusSymbol maps a prStatus value to its badge glyph. Returns "" for
// "unknown" and any other unrecognized status (no glyph), mirroring
// agentStatusSymbol's blank-for-idle convention.
func prStatusSymbol(status string) string {
	switch status {
	case "draft":
		return "●" // ●
	case "mergeable":
		return "✓" // ✓
	case "conflicting":
		return "✗" // ✗
	case "blocked":
		return "!"
	case "unstable":
		return "●"
	default:
		return ""
	}
}

// prStatusStyle maps a prStatus value to its badge style.
func prStatusStyle(status string) lipgloss.Style {
	switch status {
	case "draft":
		return prDraftStyle
	case "mergeable":
		return prMergeableStyle
	case "conflicting":
		return prConflictingStyle
	case "blocked", "unstable":
		return prBlockedStyle
	default:
		return prIndicatorStyle
	}
}

// prStatusSymbolWidth is the rendered cell width of every known-status
// glyph (●, ✓, ✗, !) -- all single-width per go-runewidth.
const prStatusSymbolWidth = 1

// prStatusPrefix renders the fixed-width prefix column for a PR list row:
// the purple linked-PR marker (g.linkedPR) followed by the status glyph, padded to a
// fixed rendered width (prStatusSymbolWidth + a separator space) so
// unknown-status rows (no glyph) occupy exactly the same column width as
// known-status rows -- otherwise the "#NN" column jitters left/right
// depending on whether that row's status is known. Width is measured with
// lipgloss.Width, not len(), per docs/terminal-rendering.md.
//
// This is the single choke point used by both viewPRListModal and
// cardStatusLines, so the purple marker prefixes every PR row/line for all
// statuses, including "unknown".
//
// The prefix keeps its purple marker and status color on every row,
// selected or not (#493): the glyph is the at-a-glance signal
// for "this ticket has a linked PR, in this state", so it is deliberately
// exempt from the non-selected muting convention that grays plain row text
// (see selectedRowStyle).
func prStatusPrefix(g glyphSet, status string) string {
	symbol := prStatusSymbol(status)
	pad := prStatusSymbolWidth - lipgloss.Width(symbol)
	if pad < 0 {
		pad = 0
	}
	statusColumn := strings.Repeat(" ", pad) + prStatusStyle(status).Render(symbol) + " "
	return prIndicatorStyle.Render(g.linkedPR) + " " + statusColumn
}

// renderProgressBar renders a `▓▓▓░░` style progress bar of the given cell
// width for the given percentage. A complete (100%), non-muted bar renders
// in success green (progressCompleteStyle); every other case renders in the
// existing muted gray (mutedRowStyle), matching prStatusPrefix's convention
// of baking color in at construction time rather than via an outer wrap.
// Returns "" for a non-positive width.
func renderProgressBar(percentage float64, width int, muted bool) string {
	if width <= 0 {
		return ""
	}
	if percentage < 0 {
		percentage = 0
	} else if percentage > 100 {
		percentage = 100
	}
	fill := int(math.Round(percentage / 100 * float64(width)))
	if fill < 0 {
		fill = 0
	} else if fill > width {
		fill = width
	}
	bar := strings.Repeat("▓", fill) + strings.Repeat("░", width-fill)
	style := mutedRowStyle
	if !muted && percentage == 100 {
		style = progressCompleteStyle
	}
	return style.Render(bar)
}

// cardDisplayText builds the raw display text for a card's title line:
// "#N title [Working icon] [label dots]". Agent status and linked-PR status
// no longer render inline here -- they render as separate lines beneath the
// title via cardStatusLines (#439).
// Returns the assembled text and the rune-length of the number prefix (for wrap indentation).
// columnNames controls which labels are hidden from the dot display.
// workingLabel is the configured label name that triggers the spinner icon,
// drawn from the active glyph set g.
func cardDisplayText(card Card, columnNames []string, workingLabel string, g glyphSet) (string, int) {
	prefix := fmt.Sprintf("#%d ", card.Number)
	text := prefix + sanitizeSingleLine(card.Title)
	// Spinner icon uses case-insensitive match against the configured working label.
	for _, label := range card.Labels {
		if workingLabel != "" && strings.EqualFold(label.Name, workingLabel) {
			text += " " + g.working
			break
		}
	}
	for _, label := range card.Labels {
		if !isHiddenLabel(label.Name, columnNames, workingLabel) {
			text += " \u25cf"
		}
	}
	return text, len([]rune(prefix))
}

// filterRowGlyph returns the card glyph (from the active set g) shown before a
// Hierarchy or Dependencies filter row in the picker, or "" for any other row
// (#663). Render-time only: the stored row value and the status-bar segment
// stay glyph-free. Unblocked and Leaves have no card-side glyph, so they
// render plain.
func filterRowGlyph(g glyphSet, item filterItem) string {
	switch item.itemType {
	case filterByHierarchy:
		switch {
		case strings.EqualFold(item.value, hierarchyParentsValue):
			return g.subIssueParent
		case strings.EqualFold(item.value, hierarchySubIssuesValue):
			return g.subIssueChild
		}
	case filterByDependency:
		if strings.EqualFold(item.value, dependencyBlockedValue) {
			return g.blockedBy
		}
	}
	return ""
}

// openBlockers filters card's Blockers to the open ones, preserving
// GitHub's returned order. State is compared case-insensitively against
// "OPEN" (provider.go documents the enum string carried verbatim).
func openBlockers(card Card) []Blocker {
	var open []Blocker
	for _, blocker := range card.Blockers {
		if strings.EqualFold(blocker.State, "OPEN") {
			open = append(open, blocker)
		}
	}
	return open
}

// blockerLabel renders a single blocker as a bare "#N" when it belongs to
// the board's own configured repo, or "owner/repo#N" when it is
// cross-repo. It defaults to the same-repo bare form whenever the board's
// own repo is unknown (empty repoOwner/repoName -- an unconfigured/test-only
// state) or the blocker carries no RepoNameWithOwner. The comparison is
// case-insensitive (GitHub repo slugs are case-insensitive). A hostile
// RepoNameWithOwner is routed through sanitizeSingleLine before being
// composed into the label.
func (b Board) blockerLabel(blocker Blocker) string {
	suffix := fmt.Sprintf("#%d", blocker.Number)
	if b.repoOwner == "" || b.repoName == "" || blocker.RepoNameWithOwner == "" {
		return suffix
	}
	if strings.EqualFold(blocker.RepoNameWithOwner, b.repoOwner+"/"+b.repoName) {
		return suffix
	}
	return sanitizeSingleLine(blocker.RepoNameWithOwner) + suffix
}

// composeBlockedLine joins the blocked-by glyph, each named blocker's label
// (in order, via blockerLabel), and a "+N" remainder when non-zero, into a
// single plain (unstyled) string. named=nil composes the degenerate k=0
// form ("<glyph> +N").
func (b Board) composeBlockedLine(named []Blocker, remainder int) string {
	parts := make([]string, 0, len(named)+2)
	parts = append(parts, b.glyphs().blockedBy)
	for _, blocker := range named {
		parts = append(parts, b.blockerLabel(blocker))
	}
	if remainder > 0 {
		parts = append(parts, fmt.Sprintf("+%d", remainder))
	}
	return strings.Join(parts, " ")
}

// blockedByLine returns the fully rendered (indented + styled) blocked-by
// status row for card, or "" when card has no open blockers
// (BlockedByCount <= 0 -- the summary's open count is the display
// authority, per AC1; a non-positive count, whether zero or a
// malformed/negative value from a hostile or buggy GraphQL-compatible
// host, renders no line). Its text is blockedByText fitted to
// contentWidth-indentWidth.
func (b Board) blockedByLine(card Card, indentWidth, contentWidth int) string {
	if card.BlockedByCount <= 0 {
		return ""
	}
	return strings.Repeat(" ", indentWidth) + prBlockedStyle.Render(b.blockedByText(card, contentWidth-indentWidth))
}

// blockedByText is the plain (unstyled) blocked-by content fitted to budget
// cells, or "" when card has no open blockers. It is fitted via a
// descending-fit loop: starting from up to 3 named open blockers, it drops
// one name at a time (rolling it into the "+N" remainder) until the text
// fits the budget, degrading to "<glyph> +N" (bounded by construction) when
// nothing else fits -- that degenerate form is itself truncated via
// truncateCell so it can never exceed budget either, since it is otherwise
// unbounded by N's digit count. A non-positive budget (including
// contentWidth == 0, the pre-WindowSizeMsg state, or an indent that alone
// consumes the width) skips the fit loop entirely and falls straight to the
// bounded degenerate form -- never the unbounded up-to-3-named form, which
// could carry arbitrarily long untrusted owner/repo#N labels with no width
// bound at all. Fitting changes text only, never line count -- the text
// always occupies exactly one physical row. Shared by blockedByLine and the
// compact layout's merged metadata line (cardMetaLine), so both fit through
// this one loop.
func (b Board) blockedByText(card Card, budget int) string {
	if card.BlockedByCount <= 0 {
		return ""
	}
	open := openBlockers(card)
	named := len(open)
	if named > 3 {
		named = 3
	}
	if named > card.BlockedByCount {
		named = card.BlockedByCount
	}
	if named < 0 {
		// Defense in depth: the BlockedByCount <= 0 gate above already
		// makes this unreachable, but never let a malformed/negative count
		// drive a negative slice index into open[:named].
		named = 0
	}
	remainderFor := func(k int) int {
		remainder := card.BlockedByCount - k
		if remainder < 0 {
			remainder = 0
		}
		return remainder
	}

	if budget <= 0 {
		return truncateCell(b.composeBlockedLine(nil, card.BlockedByCount), budget)
	}
	for k := named; k > 0; k-- {
		content := b.composeBlockedLine(open[:k], remainderFor(k))
		if lipgloss.Width(content) <= budget {
			return content
		}
	}
	return truncateCell(b.composeBlockedLine(nil, card.BlockedByCount), budget)
}

// blockingLine returns the fully rendered (indented + styled) blocking
// status row for card, or "" when the card blocks nothing open
// (BlockingCount <= 0 -- the summary's open count is the display
// authority, so a card whose blocked dependents have all closed shows no
// line; a malformed/negative value from a hostile or buggy
// GraphQL-compatible host is treated as "none" rather than composing a
// "<glyph> -1" row).
//
// Unlike the blocked-by line this one needs no width *fitting*: "<glyph> N"
// is bounded by construction, with nothing to drop. It is still clamped to
// the payload budget via truncateCell so a pathologically narrow column
// cannot spill it onto a second physical row, which would desync
// cardLineCount from viewCardList (docs/list-cursor-invariants.md) -- the
// same hardening blockedByLine's degenerate "<glyph> +N" form carries. A
// non-positive budget (contentWidth == 0, the pre-WindowSizeMsg state, or
// an indent that alone consumes the width) clamps the payload away
// entirely, leaving the indent: still exactly one row, never zero.
func (b Board) blockingLine(card Card, indentWidth, contentWidth int) string {
	if card.BlockingCount <= 0 {
		return ""
	}
	content := fmt.Sprintf("%s %d", b.glyphs().blocking, card.BlockingCount)
	return strings.Repeat(" ", indentWidth) + subIssueStyle.Render(truncateCell(content, contentWidth-indentWidth))
}

// cardStatusLines returns the status lines rendered under a card's title:
// the blocked-by line first (#631, PR 1/2 -- width-fitted, see
// blockedByLine), then the blocking line (#631, PR 2/2 -- see
// blockingLine), then sub-issue relationship lines (parent line, then
// child line -- #460, structural context takes precedence per CLAUDE.md's
// state-struct precedence rule), then one line per non-idle agent window
// joined to the card (agent lines), then one line per linked PR (PR lines
// last), each prefixed with indentWidth spaces to align under the title
// text -- the same continuation indent wrapTitle uses for the "#N " prefix.
// Dependency state leads because it is the strongest "can I work on this?"
// signal, ahead of structure and then activity. Idle/badge-less agent
// windows and a card with neither sub-issue relationship nor any open
// dependency in either direction are skipped entirely (no line, no
// vertical cost).
//
// Status lines keep their own colors on every card, focused or not
// (#493): agent badges and PR glyphs are what make "this
// ticket has an agent / a linked PR" readable at a glance across the whole
// board, so they are deliberately exempt from the non-selected muting
// convention that grays plain row text (see selectedRowStyle). Sub-issue
// lines render in their own muted gray on every card, as they always have.
// The blocked-by line is likewise exempt, keeping its hue-215 warning color
// on every card regardless of focus.
func (b Board) cardStatusLines(card Card, indentWidth, contentWidth int) []string {
	g := b.glyphs()
	indent := strings.Repeat(" ", indentWidth)
	var lines []string
	if b.compact() {
		// One row per card is worth more than up to four on a phone: the
		// dependency and sub-issue parts share a single line.
		if line, ok := b.cardMetaLine(card, indentWidth, contentWidth); ok {
			lines = append(lines, line)
		}
	} else {
		if line := b.blockedByLine(card, indentWidth, contentWidth); line != "" {
			lines = append(lines, line)
		}
		if line := b.blockingLine(card, indentWidth, contentWidth); line != "" {
			lines = append(lines, line)
		}
		if part := b.subIssueParentPart(card); part != "" {
			lines = append(lines, indent+part)
		}
		if part := b.subIssueChildPart(card); part != "" {
			lines = append(lines, indent+part)
		}
	}
	for _, w := range b.cardAgentWindows(card.Number) {
		badge := agentBadgeText(w.Status, w.Agent)
		if badge == "" {
			continue
		}
		if w.Core != nil {
			space := contentWidth - indentWidth
			badge = truncateCell(badge+"  "+fitLocator(w.Core.Terminal, space-lipgloss.Width(badge)-2), space)
		}
		lines = append(lines, indent+agentBadgeStyle(w.Status).Render(badge))
	}
	for _, pr := range card.LinkedPRs {
		status := prStatus(pr)
		lines = append(lines, indent+prStatusPrefix(g, status)+fmt.Sprintf("#%d", pr.Number))
	}
	return lines
}

// subIssueParentPart is the styled sub-issue count of a parent card
// ("<glyph> completed/total"), or "" for a card with no sub-issues.
// subIssueChildPart is the styled reference to a child card's parent, or "" for
// a card with none. Both feed the separate lines of the two-pane layout and the
// compact layout's merged metadata line.
func (b Board) subIssueParentPart(card Card) string {
	if card.SubIssueCount <= 0 {
		return ""
	}
	return subIssueStyle.Render(fmt.Sprintf("%s %d/%d", b.glyphs().subIssueParent, card.SubIssueCompleted, card.SubIssueCount))
}

func (b Board) subIssueChildPart(card Card) string {
	if card.ParentNumber <= 0 {
		return ""
	}
	return subIssueStyle.Render(fmt.Sprintf("%s #%d", b.glyphs().subIssueChild, card.ParentNumber))
}

// metaSeparator joins the parts of the compact layout's merged metadata line.
const metaSeparator = " · "

// cardMetaLine is the compact layout's single metadata line: the sub-issue
// parent count, the sub-issue parent reference, then the blocked-by and
// blocking parts (structure first, then dependencies), joined by metaSeparator
// and indented under the title like every status line. Each part keeps its own
// style. The fixed-size parts are measured first and the blocked-by part is
// fitted (blockedByText's descending-fit loop) to the width that remains, never
// below its bounded "<glyph> +N" form; the whole line is then truncated to
// contentWidth, so it cannot wrap whatever the blocker names or counts are.
// ok is false when the card has no part (it costs no row); a card with a
// single part gets exactly that part.
func (b Board) cardMetaLine(card Card, indentWidth, contentWidth int) (line string, ok bool) {
	var before, after []string
	if part := b.subIssueParentPart(card); part != "" {
		before = append(before, part)
	}
	if part := b.subIssueChildPart(card); part != "" {
		before = append(before, part)
	}
	if card.BlockingCount > 0 {
		after = append(after, subIssueStyle.Render(fmt.Sprintf("%s %d", b.glyphs().blocking, card.BlockingCount)))
	}

	parts := before
	if card.BlockedByCount > 0 {
		// Every other part costs its own width and one separator next to it.
		budget := contentWidth - indentWidth
		for _, p := range append(append([]string{}, before...), after...) {
			budget -= lipgloss.Width(p) + lipgloss.Width(metaSeparator)
		}
		floor := lipgloss.Width(b.composeBlockedLine(nil, card.BlockedByCount))
		parts = append(parts, prBlockedStyle.Render(b.blockedByText(card, max(budget, floor))))
	}
	parts = append(parts, after...)
	if len(parts) == 0 {
		return "", false
	}
	line = strings.Repeat(" ", indentWidth) + strings.Join(parts, subIssueStyle.Render(metaSeparator))
	return truncateCell(line, contentWidth), true
}

// cardGap is the number of blank rows between consecutive cards in the card
// list: one in the compact layout on a terminal tall enough for the three-row
// action bar (compactTallBarMinHeight), none otherwise. It is the single source
// of the gap, read by visibleCardEnd, clampScrollOffset, viewCardList and
// handleCardClick, so a blank row is counted by exactly the code that draws or
// ignores it.
func (b Board) cardGap() int {
	if b.compact() && b.Height >= compactTallBarMinHeight {
		return 1
	}
	return 0
}

// visibleCardEnd returns the exclusive end of the cards that fit in available
// rows when the list is drawn from card start, given each card's height. Every
// card after the first drawn one is preceded by cardGap blank rows, and a "more
// below" indicator row is reserved while cards remain after the last drawn one
// -- the same arithmetic viewCardList draws, clampScrollOffset scrolls by and
// handleCardClick walks.
func (b Board) visibleCardEnd(heights []int, start, available int) int {
	gap := b.cardGap()
	used := 0
	end := start
	for end < len(heights) {
		need := heights[end]
		if end > start {
			need += gap
		}
		reserve := 0
		if end+1 < len(heights) {
			reserve = 1
		}
		if used+need > available-reserve {
			// A tall stack of agent badges can exceed the viewport. Show
			// the first card's title and as many rows as the panel holds.
			if end == start && available > 0 {
				return start + 1
			}
			break
		}
		used += need
		end++
	}
	return end
}

// The list can grow back to its full height while a timed focus message
// expires. Drawing and click handling must both disregard an obsolete offset.
func (b Board) cardListWindow(heights []int, offset, height int) (start, end int, showUp bool) {
	end = b.visibleCardEnd(heights, 0, height)
	if offset <= 0 || end == len(heights) {
		return 0, end, false
	}
	start = min(offset, len(heights)-1)
	showUp = start > 0 && height > 1
	if showUp {
		height--
	}
	return start, b.visibleCardEnd(heights, start, height), showUp
}

// cardHeights is cardLineCount of every card.
func (b Board) cardHeights(cards []Card, contentWidth int, columnNames []string) []int {
	heights := make([]int, len(cards))
	for i, card := range cards {
		heights[i] = b.cardLineCount(card, contentWidth, columnNames)
	}
	return heights
}

// cardLineCount returns the number of visual lines a card occupies: its
// (possibly wrapped) title lines plus its agent/PR status lines
// (cardStatusLines). This is the single source of truth shared by
// clampScrollOffset, viewCardList, and handleCardClick
// (docs/list-cursor-invariants.md) -- they must never disagree about a
// card's rendered height.
func (b Board) cardLineCount(card Card, contentWidth int, columnNames []string) int {
	text, prefixLen := cardDisplayText(card, columnNames, b.workingLabel, b.glyphs())
	return len(cardTitleLines(text, contentWidth, prefixLen)) + len(b.cardStatusLines(card, prefixLen, contentWidth))
}

// Account for wide glyphs before measuring or drawing the agent rows below.
func cardTitleLines(text string, width, indent int) []string {
	lines := wrapTitle(text, width, indent)
	for _, line := range lines {
		if lipgloss.Width(line) > width {
			return strings.Split(ansi.Hardwrap(strings.Join(lines, "\n"), width, true), "\n")
		}
	}
	return lines
}

func (b *Board) clampScrollOffset() {
	if len(b.Columns) == 0 {
		return
	}
	col := &b.Columns[b.ActiveTab]

	// Use filtered cards when a search or global filter is active.
	cards := col.Cards
	if b.searchQuery != "" || b.hasActiveFilters() {
		cards = b.filteredCards()
	}
	totalCards := len(cards)
	col.Cursor = clampCursorToLength(col.Cursor, totalCards)
	if totalCards == 0 {
		col.ScrollOffset = 0
		return
	}

	panelHeight, contentWidth, _ := b.layoutDimensions()
	if b.mode == searchMode {
		panelHeight = max(1, panelHeight-2) // input and separator in viewCardList
	}
	if contentWidth < 1 {
		contentWidth = 1
	}

	columnNames := make([]string, len(b.Columns))
	for i, c := range b.Columns {
		columnNames[i] = c.Title
	}

	// Compute total lines for all cards, with the blank rows between them.
	heights := b.cardHeights(cards, contentWidth, columnNames)
	gap := b.cardGap()
	totalLines := gap * (totalCards - 1)
	for _, h := range heights {
		totalLines += h
	}

	if totalLines <= panelHeight {
		col.ScrollOffset = 0
		return
	}

	// Iterate to find stable scroll position (converges in <=3 iterations).
	for iter := 0; iter < 3; iter++ {
		// Count lines visible from ScrollOffset.
		available := panelHeight
		if col.ScrollOffset > 0 && panelHeight > 1 {
			available-- // up indicator
		}

		// lastVisible is one past the last fully visible card index.
		lastVisible := b.visibleCardEnd(heights, col.ScrollOffset, available)

		if col.Cursor < col.ScrollOffset {
			col.ScrollOffset = col.Cursor
		} else if col.Cursor >= lastVisible {
			// Scroll down so cursor card is the last visible.
			// Work backwards from cursor to find the ScrollOffset.
			col.ScrollOffset = col.Cursor
			linesFromCursor := heights[col.Cursor]
			avail := panelHeight - 1 // reserve 1 for up indicator (since we're scrolling down)
			for col.ScrollOffset > 0 {
				prevLines := heights[col.ScrollOffset-1] + gap // the card and its blank row
				neededForDown := 0
				if col.Cursor+1 < totalCards {
					neededForDown = 1
				}
				if linesFromCursor+prevLines > avail-neededForDown {
					break
				}
				linesFromCursor += prevLines
				col.ScrollOffset--
			}
		} else {
			break
		}
	}

	// Final bounds clamp.
	if col.ScrollOffset < 0 {
		col.ScrollOffset = 0
	}
	maxOffset := totalCards - 1
	if col.ScrollOffset > maxOffset {
		col.ScrollOffset = maxOffset
	}
}

// selectedRowStyle renders text with selectedCardStyle when selected is
// true, or mutes it to gray via mutedRowStyle otherwise (#478). This is the
// single choke point for the selected-row highlight convention shared by
// every list-like UI element (card list, PR list, filter picker, assignee
// picker, git menu, agents list, PR picker) -- a future list surface
// inherits the muted-gray treatment by default. Note: an outer wrap here
// only recolors plain text -- pre-colored status glyphs (prStatusPrefix,
// agent badges, sub-issue markers) keep the color baked in at their own
// construction site and stay colored on non-selected rows by design
// (#493, see docs/terminal-rendering.md).
func selectedRowStyle(text string, selected bool) string {
	if selected {
		return selectedCardStyle.Render(text)
	}
	return mutedRowStyle.Render(text)
}

func (b Board) viewCardList(col Column, panelHeight, contentWidth int, style lipgloss.Style) string {
	columnNames := make([]string, len(b.Columns))
	for i, c := range b.Columns {
		columnNames[i] = c.Title
	}

	// When search mode is active, render the search input at the top.
	var searchLine string
	if b.mode == searchMode {
		searchLine = b.searchInput.View()
		panelHeight -= 2 // 1 for input, 1 for separator blank line
		if panelHeight < 1 {
			panelHeight = 1
		}
	}

	// Show empty state when search or global filter matches no cards.
	if len(col.Cards) == 0 && ((b.mode == searchMode && b.searchQuery != "") || b.hasActiveFilters()) {
		leftContent := "No matching cards"
		actualHeight := panelHeight
		if searchLine != "" {
			leftContent = searchLine + "\n\n" + leftContent
			actualHeight += 2
		}
		return style.
			Width(contentWidth).
			Height(actualHeight).
			Render(leftContent)
	}

	// Pre-compute wrapped lines for each card.
	type wrappedCard struct {
		lines    []string
		selected bool
	}
	var allCards []wrappedCard
	for j, card := range col.Cards {
		text, prefixLen := cardDisplayText(card, columnNames, b.workingLabel, b.glyphs())
		hasWorking := false
		for _, label := range card.Labels {
			if b.workingLabel != "" && strings.EqualFold(label.Name, b.workingLabel) {
				hasWorking = true
				break
			}
		}
		lines := cardTitleLines(text, contentWidth, prefixLen)
		// Style Working indicator.
		if hasWorking && len(lines) > 0 {
			last := len(lines) - 1
			// The spinner trails the title, so its last occurrence is the
			// one cardDisplayText appended (a plain-set title may hold the
			// same symbol).
			spinner := b.glyphs().working
			if at := strings.LastIndex(lines[last], spinner); at >= 0 {
				lines[last] = lines[last][:at] + workingIndicatorStyle.Render(spinner) + lines[last][at+len(spinner):]
			}
		}
		// Style label dots with per-label colors (skip hidden labels).
		for _, label := range card.Labels {
			if isHiddenLabel(label.Name, columnNames, b.workingLabel) {
				continue
			}
			styledDot := lipgloss.NewStyle().Foreground(labelColor(label)).Render("\u25cf")
			for li := range lines {
				if strings.Contains(lines[li], "\u25cf") {
					lines[li] = strings.Replace(lines[li], "\u25cf", styledDot, 1)
					break
				}
			}
		}
		// Dim card number on non-selected cards.
		if j != col.Cursor && len(lines) > 0 {
			prefix := fmt.Sprintf("#%d ", card.Number)
			lines[0] = strings.Replace(lines[0], prefix, cardNumberStyle.Render(prefix), 1)
		}
		lines = append(lines, b.cardStatusLines(card, prefixLen, contentWidth)...)
		allCards = append(allCards, wrappedCard{lines: lines, selected: j == col.Cursor})
	}

	heights := make([]int, len(allCards))
	for i, wc := range allCards {
		heights[i] = len(wc.lines)
	}

	var leftLines []string
	start, end, showUp := b.cardListWindow(heights, col.ScrollOffset, panelHeight)
	if showUp {
		leftLines = append(leftLines, "▲")
	}
	for j := start; j < end; j++ {
		if j > start {
			for range b.cardGap() {
				leftLines = append(leftLines, "")
			}
		}
		for _, line := range allCards[j].lines {
			leftLines = append(leftLines, selectedRowStyle(truncateCell(line, contentWidth), allCards[j].selected))
		}
	}
	if end < len(allCards) && len(leftLines) < panelHeight {
		leftLines = append(leftLines, "▼")
	}
	leftLines = leftLines[:min(len(leftLines), panelHeight)]

	leftContent := strings.Join(leftLines, "\n")
	if searchLine != "" {
		leftContent = searchLine + "\n\n" + leftContent
	}
	actualHeight := panelHeight
	if b.mode == searchMode {
		actualHeight += 2 // restore the 2 lines we subtracted for search input
	}
	return style.
		Width(contentWidth).
		Height(actualHeight).
		Render(leftContent)
}

func renderBody(body string) string {
	if cachedGlamourRenderer != nil {
		if out, err := cachedGlamourRenderer.Render(body); err == nil {
			return strings.TrimSpace(out)
		}
	}
	return body
}

// escapeMarkdown escapes markdown-special characters to prevent
// unintended formatting when rendered by glamour.
func escapeMarkdown(s string) string {
	replacer := strings.NewReplacer(
		`*`, `\*`,
		`_`, `\_`,
		"`", "\\`",
		`[`, `\[`,
		`]`, `\]`,
		`~`, `\~`,
	)
	return replacer.Replace(s)
}

// composeDetailMarkdown builds a markdown string for the detail panel.
// Card metadata is rendered as markdown text followed by a --- horizontal rule.
// A "labels:" field is always shown: label names when present, "(none)" when empty.
// A "milestone:" field is always shown: the milestone title when present, "(none)" when empty.
// A "created:" field is always shown: the creation date, or "(unknown)" when CreatedAt is zero.
// Title, label names, milestone, assignees, and body are all untrusted GitHub content:
// each is sanitized (see sanitizeControlSequences) to strip terminal control
// sequences before it is escaped/joined into markdown. The body is appended
// after the horizontal rule with cross-reference annotations.
func composeDetailMarkdown(card Card) string {
	var sb strings.Builder

	// Escape markdown chars in title. No YAML quoting — title is displayed as-is.
	safeTitle := escapeMarkdown(sanitizeControlSequences(card.Title))
	fmt.Fprintf(&sb, "title: #%d %s\n\n", card.Number, safeTitle)

	if len(card.Labels) > 0 {
		labelNames := mapSlice(card.Labels, func(l Label) string { return l.Name })
		sortFoldStrings(labelNames)
		labelNames = mapSlice(labelNames, sanitizeControlSequences)
		sb.WriteString("labels: " + strings.Join(labelNames, ", ") + "\n\n")
	} else {
		sb.WriteString("labels: (none)\n\n")
	}

	if len(card.Assignees) > 0 {
		logins := mapSlice(card.Assignees, func(a Assignee) string { return a.Login })
		sortFoldStrings(logins)
		logins = mapSlice(logins, sanitizeControlSequences)
		sb.WriteString("assignees: " + strings.Join(logins, ", ") + "\n\n")
	} else {
		sb.WriteString("assignees: (none)\n\n")
	}

	if card.Milestone != "" {
		sb.WriteString("milestone: " + escapeMarkdown(sanitizeControlSequences(card.Milestone)) + "\n\n")
	} else {
		sb.WriteString("milestone: (none)\n\n")
	}

	if card.CreatedAt.IsZero() {
		sb.WriteString("created: (unknown)\n\n")
	} else {
		sb.WriteString("created: " + card.CreatedAt.Format("2006-01-02") + "\n\n")
	}

	sb.WriteString("---")
	if card.Body != "" {
		sb.WriteString("\n\n" + annotateBodyRefs(sanitizeControlSequences(card.Body)))
	}
	return sb.String()
}

// renderDetailLines composes the card's frontmatter+body markdown, renders
// it through glamour, and hard-wraps the result to contentWidth, returning
// the final display lines. Glamour never breaks long unbreakable tokens
// (e.g. a long URL), so a rendered line can come out wider than
// contentWidth; ansi.Hardwrap makes the returned line count and per-line
// width match what lipgloss will actually render (the per-line SGR/style
// handling itself is done by lipgloss.Style.Render(), not by Hardwrap).
//
// Both viewCardDetail (rendering) and scrollDetailDown (scroll-offset math)
// must call this same helper so their line counts cannot drift apart --
// see docs/view-state-consistency.md.
func renderDetailLines(card Card, contentWidth int) []string {
	// Initialize glamour renderer if needed.
	if cachedGlamourRenderer == nil || cachedGlamourRendererWidth != contentWidth {
		mdStyle := styles.DarkStyleConfig
		mdStyle.Document.Color = nil
		mdStyle.Document.BackgroundColor = nil
		mdStyle.Paragraph.Color = nil
		mdStyle.Paragraph.BackgroundColor = nil
		mdStyle.Text.Color = nil
		r, err := glamour.NewTermRenderer(
			glamour.WithStyles(mdStyle),
			glamour.WithWordWrap(contentWidth),
		)
		if err == nil {
			cachedGlamourRenderer = r
			cachedGlamourRendererWidth = contentWidth
		}
	}

	fullMarkdown := composeDetailMarkdown(card)
	rendered := renderBody(fullMarkdown)

	if contentWidth >= 1 {
		rendered = ansi.Hardwrap(rendered, contentWidth, true)
	}

	return strings.Split(rendered, "\n")
}

func (b Board) viewCardDetail(col Column, contentWidth, panelHeight int, style lipgloss.Style) string {
	var rightContent string
	if len(col.Cards) > 0 {
		card := col.Cards[col.Cursor]

		// Apply unified scroll: the entire rendered content scrolls as one unit.
		lines := renderDetailLines(card, contentWidth)
		availableLines := panelHeight

		startLine := b.detailScrollOffset

		// Reserve space for up-arrow if scrolled past top.
		showUp := startLine > 0
		if showUp {
			availableLines--
			if availableLines < 1 {
				availableLines = 1
			}
		}

		maxOffset := len(lines) - availableLines
		if maxOffset < 0 {
			maxOffset = 0
		}
		if startLine > maxOffset {
			startLine = maxOffset
		}
		if startLine < 0 {
			startLine = 0
		}

		// Clamping may have zeroed startLine — reclaim up-arrow space.
		if startLine == 0 && showUp {
			showUp = false
			availableLines++
		}

		endLine := startLine + availableLines
		hasMore := endLine < len(lines)
		if hasMore {
			endLine = endLine - 1 // leave room for down-arrow indicator
		}
		if endLine > len(lines) {
			endLine = len(lines)
		}

		if showUp {
			rightContent += helpStyle.Render("\u25b2") + "\n"
		}
		visibleLines := lines[startLine:endLine]
		rightContent += strings.Join(visibleLines, "\n")
		if hasMore {
			rightContent += "\n" + helpStyle.Render("\u25bc")
		}
	}
	return style.
		Width(contentWidth).
		Height(panelHeight).
		Render(rightContent)
}

func (b Board) renderModal(content string, width int) string {
	return lipgloss.Place(b.Width, b.Height, lipgloss.Center, lipgloss.Center, b.modalBox(content, width))
}

// modalBox renders the bordered, padded box renderModal centers, before it is
// placed on the screen. Hit-testing a modal measures this same string.
func (b Board) modalBox(content string, width int) string {
	return lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("15")).
		Padding(1, 2).
		Width(width).
		Render(content)
}

// modalOrigin is the screen cell of box's top-left corner once renderModal
// has placed it: the centering lipgloss.Place applies (the leftover cells
// split with the smaller half first). A box larger than the screen is not
// moved, so its origin is the screen's.
func (b Board) modalOrigin(box string) (x, y int) {
	return max(0, (b.Width-lipgloss.Width(box))/2), max(0, (b.Height-lipgloss.Height(box))/2)
}

// Cells between the modal box's outer corner and its first content cell: the
// border plus the padding on the left, the border plus the top padding line.
const (
	modalContentInsetX = 3
	modalContentInsetY = 2
)

func (b Board) viewCreateModal() string {
	modalWidth := b.createModalWidth()
	var modalContent string
	if b.mode == creatingMode {
		modalContent = "New Card\n\n" + b.spinner.View() + " Creating card..."
	} else {
		var errLine string
		if b.validationErr != "" {
			errLine = "\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render(b.validationErr)
		}
		createHints := NewStatusBar(b.createModalHints())

		var assigneeLine string
		if len(b.create.assigneeOptions) > 1 {
			assigneeDisplay := "< " + sanitizeSingleLine(b.create.assigneeOptions[b.create.assigneeIndex]) + " >"
			assigneeLine = "\n\nAssignee:\n" + assigneeDisplay
		}

		modalContent = "New Card\n\n" +
			"Title:\n" + b.create.titleInput.View() + errLine + "\n\n" +
			"Label:\n" + b.create.labelInput.View() +
			assigneeLine + "\n\n" +
			createHints.View(modalWidth, 0, 0)
	}

	return b.renderModal(modalContent, modalWidth)
}

func (b Board) viewConfigModal() string {
	modalWidth := b.modalWidth(configModalWidth)
	var errLine string
	if b.validationErr != "" {
		errLine = "\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render(b.validationErr)
	}

	providerDisplay := "< " + b.config.providerOptions[b.config.providerIndex] + " >"

	configHints := NewStatusBar(b.configModalHints())

	repoView := b.config.repoInput.View()

	modalContent := "Configuration\n\n" +
		"Provider:\n" + providerDisplay + "\n\n" +
		"Repo:\n" + repoView + errLine + "\n\n" +
		configHints.View(modalWidth, 0, 0)

	return b.renderModal(modalContent, modalWidth)
}

func (b Board) viewPRPickerModal() string {
	col := b.Columns[b.ActiveTab]
	card := col.Cards[col.Cursor]
	pr := card.LinkedPRs[b.prPickerIndex]

	modalWidth := b.modalWidth(50)
	status := prStatus(pr)
	var prPrefix string
	if symbol := prStatusSymbol(status); symbol != "" {
		prPrefix = prStatusStyle(status).Render(symbol) + " "
	}
	// decoration is everything on the row besides the "#N <title>" chrome+
	// title text: the status prefix glyph plus the left/right arrow framing.
	decoration := lipgloss.Width(prPrefix) + lipgloss.Width("\u25c0 ") + lipgloss.Width(" \u25b6")
	chrome := lipgloss.Width(fmt.Sprintf(prPickerTitleFmt, pr.Number, ""))
	// available subtracts decoration only -- inlineTitleBudget below already
	// subtracts chrome once; subtracting it here too would double-count it.
	available := modalContentWidth(modalWidth) - decoration
	title := truncateCell(sanitizeSingleLine(pr.Title), inlineTitleBudget(available, chrome))
	// Picker shows only the currently browsed PR — always selected, no cursor to compare.
	prText := selectedRowStyle(fmt.Sprintf(prPickerTitleFmt, pr.Number, title), true)
	prDisplay := prPrefix + "\u25c0 " + prText + " \u25b6"

	pickerHints := NewStatusBar(b.prPickerHints())
	modalContent := "Select PR\n\n" +
		prDisplay + "\n\n" +
		pickerHints.View(modalWidth, 0, 0)

	return b.renderModal(modalContent, modalWidth)
}

func (b Board) viewHelpModal() string {
	modalWidth := b.modalWidth(60)
	content := b.buildHelpContent()
	contentLines := strings.Split(content, "\n")

	// Compute visible area: terminal height minus modal border/padding overhead.
	// renderModal uses Padding(1, 2) + rounded border: 1 top pad + 1 bottom pad + 1 top border + 1 bottom border = 4.
	// Plus outer centering margin ~4 lines. Total overhead = 8.
	// Reserve 2 lines for hints bar (blank line + hints).
	modalHeight := b.Height - 8
	if modalHeight < 5 {
		modalHeight = 5
	}
	visibleLines := modalHeight - 2
	if visibleLines < 1 {
		visibleLines = 1
	}

	// Clamp scroll offset (defensive — primary clamp is in handleHelpModeKey).
	maxOffset := len(contentLines) - visibleLines
	if maxOffset < 0 {
		maxOffset = 0
	}
	scrollOffset := b.helpScrollOffset
	if scrollOffset > maxOffset {
		scrollOffset = maxOffset
	}

	// Compute visible window.
	startLine := scrollOffset
	endLine := startLine + visibleLines
	if endLine > len(contentLines) {
		endLine = len(contentLines)
	}

	showUp := startLine > 0
	showDown := endLine < len(contentLines)

	// Reserve space for indicators within visibleLines.
	if showUp {
		startLine++
	}
	if showDown {
		endLine--
	}
	if startLine > endLine {
		startLine = endLine
	}

	var displayLines []string
	if showUp {
		displayLines = append(displayLines, helpStyle.Render("\u25b2"))
	}
	displayLines = append(displayLines, contentLines[startLine:endLine]...)
	if showDown {
		displayLines = append(displayLines, helpStyle.Render("\u25bc"))
	}

	// Add hints bar.
	hintsBar := NewStatusBar(b.helpHints())
	displayLines = append(displayLines, "", hintsBar.View(modalWidth, 0, 0))

	modalContent := strings.Join(displayLines, "\n")
	return b.renderModal(modalContent, modalWidth)
}

func (b Board) viewCommentModal() string {
	modalWidth := b.createModalWidth()
	commentHints := NewStatusBar(b.commentHints())
	// pendingAction.Name is a config.Action.Name -- repo-local .lazyboards.yml
	// data, the same untrusted type #511 sanitizes at the git menu and help
	// modal render sites.
	modalContent := sanitizeSingleLine(b.comment.pendingAction.Name) + "\n\n" +
		b.comment.input.View() + "\n\n" +
		commentHints.View(modalWidth, 0, 0)
	return b.renderModal(modalContent, modalWidth)
}

// viewDeleteModal renders the two-step delete-confirm modal: the
// optional-comment step or the retype-to-confirm step, mirroring
// viewCommentModal's structure (prompt, active textinput, hints), plus a
// card identifier and an inline mismatch message when present.
func (b Board) viewDeleteModal() string {
	modalWidth := b.createModalWidth()
	card := b.delete.card

	available := modalContentWidth(modalWidth)

	var prompt, activeInputView string
	var hints StatusBar
	switch b.delete.step {
	case deleteStepConfirm:
		chrome := lipgloss.Width(fmt.Sprintf(deleteConfirmPromptFmt, card.Number, card.Number, ""))
		prompt = fmt.Sprintf(deleteConfirmPromptFmt, card.Number, card.Number, fitQuotedTitle(card.Title, available, chrome))
		activeInputView = b.delete.confirmInput.View()
		hints = NewStatusBar(b.deleteConfirmHints())
	default:
		chrome := lipgloss.Width(fmt.Sprintf(deleteCommentPromptFmt, card.Number, ""))
		prompt = fmt.Sprintf(deleteCommentPromptFmt, card.Number, fitQuotedTitle(card.Title, available, chrome))
		activeInputView = b.delete.commentInput.View()
		hints = NewStatusBar(b.deleteCommentHints())
	}

	modalContent := prompt + "\n\n" + activeInputView
	if b.delete.mismatchMsg != "" {
		modalContent += "\n\n" + b.delete.mismatchMsg
	}
	modalContent += "\n\n" + hints.View(modalWidth, 0, 0)
	return b.renderModal(modalContent, modalWidth)
}

// filterModalChromeLines is the filter picker's fixed vertical overhead
// around its tab row and list: renderModal's border and padding (4), the
// "Filter" title, the rule under the tabs, and the blank line plus the two
// hint-bar lines below the list.
const filterModalChromeLines = 9

// filterTabLines renders the picker's category tabs, wrapped to width: the
// active tab in the selected-row style, the others muted, each badged with
// its selected-row count. Titles are app-defined, so they need no
// sanitizing.
func (b Board) filterTabLines(width int) []string {
	const sep = " │ "
	var lines []string
	line, lineWidth := "", 0
	for i, g := range b.filterGroups {
		label := g.title
		if n := b.filters.countOf(g.itemType); n > 0 {
			label = fmt.Sprintf("%s (%d)", label, n)
		}
		labelWidth := lipgloss.Width(label)
		if i == b.filterTab {
			label = selectedCardStyle.Render(label)
		} else {
			label = helpStyle.Render(label)
		}
		switch {
		case lineWidth == 0:
			line, lineWidth = label, labelWidth
		case lineWidth+lipgloss.Width(sep)+labelWidth <= width:
			line += helpStyle.Render(sep) + label
			lineWidth += lipgloss.Width(sep) + labelWidth
		default:
			lines = append(lines, line)
			line, lineWidth = label, labelWidth
		}
	}
	if lineWidth > 0 {
		lines = append(lines, line)
	}
	return lines
}

// filterModalWidth is the filter picker's modal width, widened from the
// pre-#653 50 to fit the "Clear all" hint (filter.clear_all); the hint bar
// spans two lines (filterNavHints, filterActionHints) so each fits without
// truncation. NewBoard sizes the query input from it too.
const filterModalWidth = 62

func (b Board) viewFilterModal() string {
	modalWidth := b.modalWidth(filterModalWidth)
	contentWidth := modalContentWidth(modalWidth)

	var lines []string
	lines = append(lines, "Filter")
	tabLines := b.filterTabLines(contentWidth)
	lines = append(lines, tabLines...)
	lines = append(lines, helpStyle.Render(strings.Repeat("─", contentWidth)))

	// The query line shows while typing or while a query narrows the rows.
	// Its value is kept sanitized to one line by handleFilterSearchModeKey.
	queryLines := 0
	if b.mode == filterSearchMode || b.filterQuery.Value() != "" {
		lines = append(lines, b.filterQuery.View())
		queryLines = 1
	}

	items := b.visibleFilterItems()
	switch {
	case len(items) == 0 && len(b.filterGroups) > 0:
		lines = append(lines, "No matches")
	case len(items) == 0:
		lines = append(lines, "No filterable values")
	default:
		// b.Height <= 0 means the terminal size is not (yet) known: show
		// every row unwindowed, mirroring viewMilestoneListModal.
		maxRowLines := len(items)
		if b.Height > 0 {
			maxRowLines = b.Height - filterModalChromeLines - len(tabLines) - queryLines
			if maxRowLines < 1 {
				maxRowLines = 1
			}
		}
		start, end, showUp, showDown := scrollWindow(b.filterCursor, len(items), maxRowLines)
		if showUp {
			lines = append(lines, helpStyle.Render("▲"))
		}
		for i := start; i < end; i++ {
			item := items[i]
			prefix := "  "
			if b.filters.contains(item.itemType, item.value) {
				prefix = "* "
			}
			display := prefix + sanitizeSingleLine(item.value)
			if glyph := filterRowGlyph(b.glyphs(), item); glyph != "" {
				display = prefix + glyph + " " + sanitizeSingleLine(item.value)
			}
			display = selectedRowStyle(truncateCell(display, contentWidth), i == b.filterCursor)
			lines = append(lines, display)
		}
		if showDown {
			lines = append(lines, helpStyle.Render("▼"))
		}
	}

	lines = append(lines, "")
	if b.mode == filterSearchMode {
		lines = append(lines, NewStatusBar(b.filterSearchHints()).View(contentWidth, 0, 0), "")
	} else {
		lines = append(lines, NewStatusBar(b.filterNavHints()).View(contentWidth, 0, 0))
		lines = append(lines, NewStatusBar(b.filterActionHints()).View(contentWidth, 0, 0))
	}

	modalContent := strings.Join(lines, "\n")
	return b.renderModal(modalContent, modalWidth)
}

func (b Board) viewAssignModal() string {
	modalWidth := b.modalWidth(50)

	var lines []string
	lines = append(lines, "Assign")
	lines = append(lines, "")

	for i, item := range b.assign.items {
		prefix := "  "
		if item.isAssigned {
			prefix = "* "
		}
		display := truncateCell(prefix+sanitizeSingleLine(item.login), modalContentWidth(modalWidth))
		display = selectedRowStyle(display, i == b.assign.cursor)
		lines = append(lines, display)
	}

	lines = append(lines, "")
	assignHints := NewStatusBar(b.assignHints())
	lines = append(lines, assignHints.View(modalContentWidth(modalWidth), 0, 0))

	modalContent := strings.Join(lines, "\n")
	return b.renderModal(modalContent, modalWidth)
}

func (b Board) viewGitPanelModal() string {
	modalWidth := b.modalWidth(50)

	var lines []string
	lines = append(lines, "Git Menu")
	lines = append(lines, "")

	for i, item := range b.gitPanel.items {
		display := truncateCell("  "+item.key+"  "+sanitizeSingleLine(item.name), modalContentWidth(modalWidth))
		display = selectedRowStyle(display, i == b.gitPanel.cursor)
		lines = append(lines, display)
	}

	lines = append(lines, "")
	gitPanelHintsBar := NewStatusBar(b.gitPanelHints())
	lines = append(lines, gitPanelHintsBar.View(modalContentWidth(modalWidth), 0, 0))

	modalContent := strings.Join(lines, "\n")
	return b.renderModal(modalContent, modalWidth)
}

// actionMenuModalWidth is the action menu's preferred total width;
// Board.modalWidth clamps it to a narrower terminal.
const actionMenuModalWidth = 50

// actionMenuChromeLines is the menu's fixed vertical overhead: the border and
// padding (4), the title and its blank line (2), and the blank line and hint
// bar under the rows (2).
const actionMenuChromeLines = 8

// actionMenuLayout is which items the menu draws and where: the visible
// [start, end) range, the scroll indicators, and the line (within the modal
// content) of items[start]. Every item takes exactly one line, so item i sits
// on line firstRowLine + i - start. The renderer and the tap handler both read
// it, so a row is clickable exactly where it is drawn.
type actionMenuLayout struct {
	start, end       int
	showUp, showDown bool
	firstRowLine     int
}

// actionMenuTitleLines is the title and its blank line above the rows.
const actionMenuTitleLines = 2

func (b Board) actionMenuRows() actionMenuLayout {
	items := b.actionMenu.items
	l := actionMenuLayout{start: 0, end: len(items), firstRowLine: actionMenuTitleLines}
	if b.Height > 0 {
		maxRowLines := b.Height - actionMenuChromeLines
		if maxRowLines < 1 {
			maxRowLines = 1
		}
		l.start, l.end, l.showUp, l.showDown = scrollWindow(b.actionMenu.cursor, len(items), maxRowLines)
	}
	if l.showUp {
		l.firstRowLine++
	}
	return l
}

// viewActionMenuModal renders the action menu: a title, the rows windowed
// around the cursor (a label on the left, its bound key right-aligned, a rule
// for a group separator) and the hint bar. Rows are measured in cells against
// the modal's content width and the label is truncated before the key, so a
// narrow terminal loses label text, never the key or the box border.
func (b Board) viewActionMenuModal() string {
	content, modalWidth := b.actionMenuContent()
	return b.renderModal(content, modalWidth)
}

// actionMenuContent builds the menu's modal content and the width it is
// rendered at, shared by the view and the tap handler's box measurement.
func (b Board) actionMenuContent() (content string, modalWidth int) {
	modalWidth = b.modalWidth(actionMenuModalWidth)
	contentWidth := modalContentWidth(modalWidth)

	items := b.actionMenu.items
	layout := b.actionMenuRows()
	start, end, showUp, showDown := layout.start, layout.end, layout.showUp, layout.showDown

	lines := []string{"Actions", ""}
	if showUp {
		lines = append(lines, helpStyle.Render("▲"))
	}
	for i := start; i < end; i++ {
		item := items[i]
		if item.label == "" {
			lines = append(lines, mutedRowStyle.Render(strings.Repeat("─", contentWidth)))
			continue
		}
		keyWidth := lipgloss.Width(item.key)
		labelWidth := contentWidth - keyWidth
		label := sanitizeSingleLine(item.label)
		if keyWidth > 0 {
			label = truncateCell(label, labelWidth-2)
		}
		row := padCell(label, labelWidth) + item.key
		lines = append(lines, selectedRowStyle(padCell(row, contentWidth), i == b.actionMenu.cursor))
	}
	if showDown {
		lines = append(lines, helpStyle.Render("▼"))
	}

	lines = append(lines, "")
	lines = append(lines, NewStatusBar(b.actionMenuHints()).View(contentWidth, 0, 0))
	return strings.Join(lines, "\n"), modalWidth
}

// scrollWindow computes the visible [start, end) row range for a
// cursor-centered, height-limited list, plus whether to render the ▲/▼
// scroll indicators. Shared by viewPRListModal, viewMilestoneListModal, and
// viewAgentListModal so their windowing math can't drift apart: a list that
// fits within maxRowLines renders in full with no indicators; a longer list
// scrolls to keep cursor in view, and at very small heights (maxRowLines < 3)
// only one directional indicator is shown so there's still room for the
// selected row.
func scrollWindow(cursor, total, maxRowLines int) (start, end int, showUp, showDown bool) {
	start, end = 0, total
	if total <= maxRowLines {
		return start, end, false, false
	}
	entryLines := maxRowLines - 2
	if entryLines < 1 {
		entryLines = 1
	}
	start = cursor - entryLines/2
	if start < 0 {
		start = 0
	}
	end = start + entryLines
	if end > total {
		end = total
		start = end - entryLines
	}
	showUp = start > 0
	showDown = end < total
	if maxRowLines < 3 && showUp && showDown {
		showDown = false
	}
	return start, end, showUp, showDown
}

// viewPRListModal renders the global PR list: every open PR in the
// repository in one navigable list. Each row shows the PR number and its
// (truncated) title; rows linked to a board card also carry the owning
// column + card so they stay disambiguated, while unlinked PRs (cardNumber
// 0) render without a card reference. State precedence mirrors prListState's
// (loading -> err -> loaded): while the repo-wide fetch is in flight the
// card-linked fallback entries render with a loading note; on fetch error
// the fallback is kept with an explicit degraded-view note; each empty-list
// state gets its own message.
func (b Board) viewPRListModal() string {
	modalWidth := b.modalWidth(60)

	var lines []string
	lines = append(lines, "Open Pull Requests")
	lines = append(lines, "")

	if len(b.prList.entries) == 0 {
		switch {
		case b.prList.loading:
			lines = append(lines, "Loading open PRs...")
		case b.prList.err != "":
			lines = append(lines, "No linked PRs")
		default:
			lines = append(lines, "No open PRs")
		}
	} else {
		noteLines := 0
		if b.prList.loading || b.prList.err != "" {
			noteLines = 2
		}
		maxRowLines := b.Height - 8 - noteLines
		if maxRowLines < 1 {
			maxRowLines = 1
		}
		start, end, showUp, showDown := scrollWindow(b.prList.cursor, len(b.prList.entries), maxRowLines)
		if showUp {
			lines = append(lines, helpStyle.Render("▲"))
		}
		for i := start; i < end; i++ {
			entry := b.prList.entries[i]
			title := truncateCell(sanitizeSingleLine(entry.pr.Title), 32)
			status := prStatus(entry.pr)
			prefix := prStatusPrefix(b.glyphs(), status)
			display := fmt.Sprintf("%s  #%d  %s", prefix, entry.pr.Number, title)
			if entry.cardNumber != 0 {
				display += fmt.Sprintf("  —  %s #%d", sanitizeSingleLine(entry.columnTitle), entry.cardNumber)
			}
			display = truncateCell(display, modalContentWidth(modalWidth))
			display = selectedRowStyle(display, i == b.prList.cursor)
			lines = append(lines, display)
		}
		if showDown {
			lines = append(lines, helpStyle.Render("▼"))
		}
		if b.prList.loading {
			lines = append(lines, "")
			lines = append(lines, "Loading all open PRs...")
		}
	}
	if b.prList.err != "" {
		lines = append(lines, "")
		lines = append(lines, "Couldn't load open PRs — showing linked PRs only")
	}

	lines = append(lines, "")
	prListHints := NewStatusBar(b.prListHints())
	lines = append(lines, prListHints.View(modalContentWidth(modalWidth), 0, 0))

	modalContent := strings.Join(lines, "\n")
	return b.renderModal(modalContent, modalWidth)
}

// milestoneModalWidth is the fixed total width of the Milestones modal
// (view.go:1036's renderModal Padding(1, 2) subtracts 4 for content =
// 72-cell content width). It is the preferred width: Board.modalWidth clamps
// it to a narrower terminal, and milestoneColumnsFor drops columns to fit.
const milestoneModalWidth = 76

// Fixed-width columns of a milestone row, in cells (see the plan's column
// math: 30 + 12 + 4 + 7 + 11 + 4x2 separators = 72, the modal's content
// width). The title column is the only elastic one, computed as whatever is
// left after these fixed columns and separators.
const (
	milestoneBarWidth    = 12
	milestonePctWidth    = 4
	milestoneCountsWidth = 7
	milestoneDueWidth    = 11
	// milestoneColumnGap is the 2-space separator rendered between every pair
	// of adjacent columns; there are 4 gaps (title|bar|pct|counts|due).
	milestoneColumnGap = "  "
)

// configModalWidth and dispatchModalWidth are the preferred total widths of
// the config and dispatch modals; NewBoard sizes the config repo input from
// configRepoInputWidth.
const (
	configModalWidth     = 40
	dispatchModalWidth   = 65
	configRepoInputWidth = 40
)

// modalMinWidth is the narrowest a modal is ever clamped to.
const modalMinWidth = 20

// modalWidth clamps a modal's preferred total width to the terminal:
// renderModal's rounded border adds 2 cells outside Width(). An unknown
// terminal width (<= 0) leaves the preferred width alone.
func (b Board) modalWidth(preferred int) int {
	if b.Width > 0 && preferred > b.Width-2 {
		preferred = b.Width - 2
	}
	if preferred < modalMinWidth {
		preferred = modalMinWidth
	}
	return preferred
}

// syncModalInputWidths re-derives the widths of the text inputs that live in
// a fixed-width modal from the live terminal width, so they never outgrow the
// clamped box. The unclamped config input keeps its historical width.
func (b *Board) syncModalInputWidths() {
	filterContent := modalContentWidth(b.modalWidth(filterModalWidth))
	b.filterQuery.Width = filterContent - lipgloss.Width(b.filterQuery.Prompt) - 1

	b.config.repoInput.Width = configRepoInputWidth
	if mw := b.modalWidth(configModalWidth); mw < configModalWidth {
		b.config.repoInput.Width = modalContentWidth(mw) - lipgloss.Width(b.config.repoInput.Prompt) - 1
	}
}

// modalContentWidth returns a modal's interior content width in cells: w is
// the modal's total width passed to renderModal, which wraps content in a
// box styled with Padding(1, 2) — 2 cells of horizontal padding on each
// side, consuming 4 cells total. Any modal sub-component measured against
// the modal's content area (a row-level clamp, a hints StatusBar) must use
// this, not the raw modal width, or it overflows the box's interior and
// gets silently word-wrapped instead of clamped.
func modalContentWidth(w int) int {
	return w - 4
}

// milestoneMinTitleWidth is the narrowest title column worth showing: when the
// full row would leave the title fewer cells than this, the progress bar and
// then the due date are dropped.
const milestoneMinTitleWidth = 12

// milestoneColumns is the set of columns a milestone row shows at a given
// content width, plus the elastic title column's width. Every row of the
// modal uses the same value.
type milestoneColumns struct {
	bar, due bool
	title    int
}

// milestoneColumnsFor picks the columns for a content width: all of them when
// the title keeps at least milestoneMinTitleWidth cells, else without the bar,
// else without the bar and the due date. Percentage and counts always stay.
func milestoneColumnsFor(contentWidth int) milestoneColumns {
	titleFor := func(c milestoneColumns) int {
		fixed := milestonePctWidth + milestoneCountsWidth
		gaps := 2
		if c.bar {
			fixed += milestoneBarWidth
			gaps++
		}
		if c.due {
			fixed += milestoneDueWidth
			gaps++
		}
		return contentWidth - fixed - gaps*len(milestoneColumnGap)
	}
	cols := milestoneColumns{bar: true, due: true}
	if titleFor(cols) < milestoneMinTitleWidth {
		cols.bar = false
	}
	if titleFor(cols) < milestoneMinTitleWidth {
		cols.due = false
	}
	cols.title = titleFor(cols)
	return cols
}

// viewMilestoneListModal renders the repo-wide Milestones modal (i): every
// open milestone in the repository, one per line (title, progress bar,
// percentage, closed/total counts, due date). State precedence mirrors
// milestoneListState's (loading -> err -> loaded); unlike viewPRListModal
// there is no fallback list and no degraded-view note on error -- the error
// state renders only the fixed "Couldn't load milestones" message, never the
// raw/sanitized provider error text (see the plan's Resolved Decisions).
func (b Board) viewMilestoneListModal() string {
	modalWidth := b.modalWidth(milestoneModalWidth)
	cols := milestoneColumnsFor(modalContentWidth(modalWidth))

	var lines []string
	lines = append(lines, "Milestones")
	lines = append(lines, "")

	switch {
	case b.milestoneList.loading:
		lines = append(lines, "Loading milestones...")
	case b.milestoneList.err != "":
		lines = append(lines, "Couldn't load milestones")
	case len(b.milestoneList.entries) == 0:
		lines = append(lines, "No open milestones")
	default:
		entries := b.milestoneList.entries
		// b.Height <= 0 means the terminal size is not (yet) known -- rather
		// than clamp to a nonsensical 1-row window, show every entry
		// unwindowed. Real usage always has a positive Height by the time
		// View() renders this modal (set by the initial tea.WindowSizeMsg).
		maxRowLines := len(entries)
		if b.Height > 0 {
			maxRowLines = b.Height - 8
			if maxRowLines < 1 {
				maxRowLines = 1
			}
		}
		start, end, showUp, showDown := scrollWindow(b.milestoneList.cursor, len(entries), maxRowLines)
		if showUp {
			lines = append(lines, helpStyle.Render("▲"))
		}
		for i := start; i < end; i++ {
			m := entries[i]
			selected := i == b.milestoneList.cursor

			title := truncateCell(sanitizeSingleLine(m.Title), cols.title-3)
			cells := []string{padCell(title, cols.title)}

			if cols.bar {
				cells = append(cells, renderProgressBar(m.ProgressPercentage, milestoneBarWidth, !selected))
			}

			pct := int(math.Round(m.ProgressPercentage))
			cells = append(cells, padCell(fmt.Sprintf("%3d%%", pct), milestonePctWidth))

			total := m.ClosedIssueCount + m.OpenIssueCount
			cells = append(cells, padCell(fmt.Sprintf("%d/%d", m.ClosedIssueCount, total), milestoneCountsWidth))

			if cols.due {
				due := "no due date"
				if m.DueOn != nil {
					due = m.DueOn.UTC().Format("2006-01-02")
				}
				cells = append(cells, padCell(due, milestoneDueWidth))
			}

			display := strings.Join(cells, milestoneColumnGap)
			display = selectedRowStyle(display, selected)
			lines = append(lines, display)
		}
		if showDown {
			lines = append(lines, helpStyle.Render("▼"))
		}
	}

	lines = append(lines, "")
	milestoneHints := NewStatusBar(b.milestoneListHints())
	lines = append(lines, milestoneHints.View(modalWidth, 0, 0))

	modalContent := strings.Join(lines, "\n")
	return b.renderModal(modalContent, modalWidth)
}

// truncateCell truncates s to at most width terminal cells, measured via
// lipgloss.Width (never len() or rune count, per
// docs/terminal-rendering.md), appending an ellipsis ("…") when truncation
// occurs. It is the single truncation entry point for the whole app: unlike
// a rune-based truncator, ansi.Truncate accounts for the ellipsis's own
// cell width and for wide CJK/emoji runes, so the result never exceeds the
// requested budget. Returns "" for a non-positive width, and returns s
// unchanged when it already fits.
func truncateCell(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	return ansi.Truncate(s, width, "…")
}

// padCell pads s with trailing spaces to exactly width terminal cells,
// measured via lipgloss.Width (never len(), per docs/terminal-rendering.md),
// or hard-clamps it to width cells when s is already wider. This protects
// the Milestones modal's fixed column grid from wrapping onto a second
// physical line: truncateCell can return fewer cells than requested when
// its "…" suffix doesn't land on a whole-rune boundary, and a naive
// rune-count clamp can land mid-rune on a wide-rune boundary, which this
// pads back up to the exact target width. Returns "" for a non-positive
// width.
func padCell(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w == width {
		return s
	}
	if w < width {
		return s + strings.Repeat(" ", width-w)
	}
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes)) > width {
		runes = runes[:len(runes)-1]
	}
	out := string(runes)
	if got := lipgloss.Width(out); got < width {
		out += strings.Repeat(" ", width-got)
	}
	return out
}

// Prompt format strings for the five sites that inline an untrusted
// card/label/PR title into a one-line prompt (#597). Each supplies its own
// literal quote characters via %s (never %q) so the title can be escaped
// BEFORE truncation via fitQuotedTitle -- %q escapes after truncation,
// which is unbounded. prPickerTitleFmt is the one unquoted site.
//
// The two confirm prompts end in a trailing %s carrying their
// registry-derived key parenthetical (#583) -- " (y/n)" under the default
// table, and "" once both clauses' commands are unbound. That suffix is part
// of each prompt's chrome, so callers MUST measure chromeWidth with the
// resolved suffix spliced in (and an empty title), never against the bare
// format string: a remapped table can widen the parenthetical well past the
// default wording ("Shift+tab to cancel"), and a chrome measurement that
// omits it would hand fitQuotedTitle a budget larger than the line's true
// remaining width, re-opening the overflow #597 closed.
//
// The two delete prompts deliberately carry NO key parenthetical (#609):
// their keys are already advertised one line below by the modal's own
// registry-derived hints bar (deleteCommentHints/deleteConfirmHints), and at
// the delete modal's content width the parenthetical's chrome drove the
// title budget to the inlineTitleMinCells floor and wrapped the prompt onto
// a second physical line. Dropping the text (rather than hardcoding it)
// keeps the epic's "no hand-written key wording" invariant intact.
const (
	closeConfirmPromptFmt  = `Close #%d "%s"?%s`
	labelConfirmPromptFmt  = `Label "%s" doesn't exist. Create it?%s`
	deleteConfirmPromptFmt = `Type %d to permanently delete #%d "%s":`
	deleteCommentPromptFmt = `Delete #%d "%s" — optional comment:`
	prPickerTitleFmt       = "#%d %s"
	// trustConfirmPromptFmt (#640): %s slots are (config.DefaultLocalPath,
	// notePart, key parenthetical), the same trailing-%s-suffix convention
	// documented above. notePart is either "" or trustConfirmNoteFmt applied
	// to the stale entry's (untrusted-ish) Note.
	trustConfirmPromptFmt = `%s changed since you trusted it%s. Trust it now?%s`
	trustConfirmNoteFmt   = ` (previously trusted as "%s")`
)

// inlineTitleMinCells is the floor inlineTitleBudget clamps to. Without a
// floor, a prompt whose own chrome outgrows the available width at narrow
// terminal sizes would drive the title's budget to zero (or negative),
// making truncateCell drop the title entirely.
const inlineTitleMinCells = 8

// inlineTitleBudget returns the cell budget left for an untrusted title
// inlined into a one-line prompt: available minus chromeWidth (the prompt's
// own literal text, format verbs excluded), floored at inlineTitleMinCells
// so the budget never goes to zero or negative.
func inlineTitleBudget(available, chromeWidth int) int {
	budget := available - chromeWidth
	if budget < inlineTitleMinCells {
		return inlineTitleMinCells
	}
	return budget
}

// escapeInline returns s Go-quote-escaped (control bytes, backslashes, and
// double quotes escaped per strconv.Quote) with the surrounding delimiter
// quotes stripped, so callers can splice the result between literal quote
// characters supplied by their own format string.
func escapeInline(s string) string {
	quoted := strconv.Quote(s)
	return quoted[1 : len(quoted)-1]
}

// fitQuotedTitle sanitizes, escapes, then truncates title to the cell budget
// implied by available and chromeWidth. Escaping BEFORE truncating (not
// after) is the point of #597: escaping after truncation is unbounded --
// each escaped byte/rune can expand a title already at the cell limit well
// past the intended budget (a run of `"` doubles in width, a run of
// non-printable runes expands sixfold). Escaping first bounds the
// truncation input, so the result never exceeds the budget regardless of
// the title's content.
//
// Call sites pass available as the raw line budget (e.g. innerWidth or
// modalContentWidth(...)), not pre-subtracted: inlineTitleBudget already
// subtracts chromeWidth once internally. Pre-subtracting chromeWidth at the
// call site before passing it here would double-count it, forcing the
// title's budget to the floor far more often than the line's true available
// width requires.
func fitQuotedTitle(title string, available, chromeWidth int) string {
	escaped := escapeInline(sanitizeSingleLine(title))
	return truncateCell(escaped, inlineTitleBudget(available, chromeWidth))
}

// viewTrustConfirmPrompt renders trustConfirmMode's stale-trust re-approval
// prompt as a standalone centered screen (see the View() call site for why
// this can't reuse closeConfirmMode's board-panels-plus-helpBar shape).
// b.trustConfirm.note is untrusted-ish free-form text from the trust store
// (a hand-edited or malformed trust.yml could carry control bytes, ANSI
// escapes, or a bidi override) -- it is bounded and sanitized through
// fitQuotedTitle exactly like every other inlined-untrusted-string prompt in
// this codebase (see inline_title.go/inline_title_test.go), never rendered
// raw. config.DefaultLocalPath is a compile-time constant and needs none of
// that.
func (b Board) viewTrustConfirmPrompt() string {
	suffix := promptParenthetical(b.keys.Entries(keymap.ModeTrustConfirm, ""),
		keymap.CommandTrustConfirmTrust, keymap.CommandTrustConfirmSkip)

	notePart := ""
	if b.trustConfirm.note != "" {
		// Chrome is measured with an empty note (mirroring closeConfirmMode/
		// labelConfirmMode's chromeWidth measurement below) so the resolved
		// suffix's true width is captured, never the bare format string.
		chrome := lipgloss.Width(fmt.Sprintf(trustConfirmPromptFmt, config.DefaultLocalPath, fmt.Sprintf(trustConfirmNoteFmt, ""), suffix))
		notePart = fmt.Sprintf(trustConfirmNoteFmt, fitQuotedTitle(b.trustConfirm.note, b.Width, chrome))
	}

	prompt := fmt.Sprintf(trustConfirmPromptFmt, config.DefaultLocalPath, notePart, suffix)
	return lipgloss.Place(b.Width, b.Height, lipgloss.Center, lipgloss.Center, prompt)
}

// Keep the terminal ID visible when two locators share a long alias.
func fitLocator(address string, space int) string {
	if width := lipgloss.Width(address); width > space && space > 1 {
		tail := min(space-1, max(9, space/2)) // slash and up to eight ID characters
		return truncateCell(address, space-tail) + ansi.Cut(address, width-tail, width)
	}
	return truncateCell(address, space)
}

var machineStatus = map[string]string{
	"connecting": "connecting", "needs_login": "login required",
	"needs_update": "update required", "unreachable": "offline",
}

// viewAgentListModal renders the agents list modal. State precedence mirrors
// every state the cenciwatch wiring distinguishes: watcher disabled -> daemon
// not connected yet -> connected with no windows -> window list, plus a stale
// note when the same consecutive-error threshold that clears the status-bar
// dispatch segment has been reached (the list then shows the last known
// snapshot). dispatchLoopSource applies the same threshold as its
// live-vs-CLI trust gate for the dispatch modal's Loop line. If a refresh
// empties the list, Enter remains available only for a saved Core address
// (docs/view-state-consistency.md).
func (b Board) viewAgentListModal() string {
	modalWidth := b.modalWidth(60)

	var lines []string
	title := "Agents"
	if b.agentList.cardNumber != 0 {
		title = fmt.Sprintf("Agents — #%d", b.agentList.cardNumber)
	}
	lines = append(lines, title)
	lines = append(lines, "")

	entries := b.agentListEntries()
	var notes []string
	if b.agentList.lost {
		notes = append(notes, "Selection changed — select again")
	}
	coreStale := b.cenciWatchConsecutiveErrors > 0
	offline := make(map[string]string)
	if s := b.tmuxAgentSnapshot(); s != nil {
		if b.cenciWatchConsecutiveErrors >= cenciWatchClearThreshold {
			notes = append(notes, "cenci-watch disconnected — showing last known agents")
		}
		if h := s.Herdr; h != nil {
			modalWidth = b.modalWidth(76)
			coreStale = coreStale || h.Stale
			if coreStale {
				notes = append(notes, "Herdr stale")
			}
			if h.Truncated {
				notes = append(notes, "Herdr truncated")
			}
			for _, m := range h.Machines {
				for _, a := range m.Agents {
					offline[a.Terminal] = machineStatus[m.State]
				}
			}
		}
	}
	// On small screens leave the border and spacers out so a selected
	// terminal, a connection warning and the active hints can coexist.
	width, room := modalContentWidth(modalWidth), b.Height-8
	plain := b.Width < modalMinWidth+2 || b.Height < 12
	for _, row := range entries {
		if core := row.window.Core; core != nil && lipgloss.Width(core.Terminal)+2 > width {
			plain = true // give the full address the border and padding cells
			break
		}
	}
	if plain {
		width, room = b.Width, b.Height-2
		lines = []string{truncateCell(title, width)}
	}
	if len(notes) > 0 {
		room--
		if !plain {
			room--
		}
	}
	if len(entries) == 0 {
		lines = append(lines, truncateCell(b.emptyAgentMessage(0), width))
	} else {
		// Elision can hide the only difference between two machine names.
		// Reserve continuation rows for the selection before scrolling.
		var address []string
		if i := b.agentList.cursor; i >= 0 && i < len(entries) && width > 2 {
			if core := entries[i].window.Core; core != nil && lipgloss.Width(core.Terminal) > width-2 {
				parts := strings.Split(ansi.Hardwrap(core.Terminal, width-2, true), "\n")
				if len(parts) <= room || plain && len(parts) <= b.Height {
					address = parts
					room -= len(parts) - 1
				}
			}
		}
		start, end, showUp, showDown := scrollWindow(b.agentList.cursor, len(entries), max(1, room))
		if room < 2 {
			showUp, showDown = false, false
		}
		if showUp {
			lines = append(lines, helpStyle.Render("▲"))
		}
		for i := start; i < end; i++ {
			entry := entries[i]
			if m := entry.machine; m != nil {
				state := cmp.Or(machineStatus[m.State], "stale")
				if m.State == "connected" && !m.Stale && !coreStale {
					state = "no agents"
					if m.Total > 0 {
						state = fmt.Sprintf("%d omitted", m.Total)
					}
				}
				row := "  · " + m.DisplayName() + " " + state
				lines = append(lines, selectedRowStyle(truncateCell(row, width), i == b.agentList.cursor))
				continue
			}
			symbol := agentStatusSymbol(entry.window.Status)
			core := entry.window.Core
			if (b.herdrHost || core != nil) && entry.window.Status == "unknown" {
				symbol = "?"
			} else if symbol == "" {
				// The modal lists every window, so idle/unknown (badge-less
				// elsewhere) still gets a neutral marker to keep rows aligned.
				symbol = "·"
			}
			display := fmt.Sprintf("  %s %s", symbol, truncateCell(sanitizeSingleLine(entry.window.WindowName), 24))
			if core != nil {
				display = "  " + symbol + " "
				if lipgloss.Width(display+core.Terminal) >= width {
					display = symbol + " "
				}
				if i == b.agentList.cursor && len(address) > 0 {
					for _, part := range address[:len(address)-1] {
						lines = append(lines, selectedRowStyle(display+part, true))
						display = "  "
					}
					display += address[len(address)-1]
				} else if lipgloss.Width(display+core.Terminal) == width {
					display += core.Terminal
				} else {
					display += fitLocator(core.Terminal, width-lipgloss.Width(display)-1)
				}
				if lipgloss.Width(display) == width {
					lines = append(lines, selectedRowStyle(display, i == b.agentList.cursor))
					continue
				}
				if core.Stale {
					display += "  " + cmp.Or(offline[core.Terminal], "stale")
				}
				if core.Helpers > 0 {
					display += fmt.Sprintf("  +%d helper", core.Helpers)
					if core.Helpers > 1 {
						display += "s"
					}
				}
				display += "  " + truncateCell(sanitizeSingleLine(entry.window.WindowName), 24)
			} else if ref := agentWindowRef(entry.window); ref != "" {
				display = fmt.Sprintf("  %s %s  %s", symbol, truncateCell(sanitizeSingleLine(ref), 16), truncateCell(sanitizeSingleLine(entry.window.WindowName), 24))
			}
			if entry.window.Agent != "" && (core == nil || entry.window.Agent != entry.window.WindowName) {
				display += "  " + truncateCell(sanitizeSingleLine(entry.window.Agent), agentBadgeKindWidth)
			}
			if entry.cardNumber != 0 {
				display += fmt.Sprintf("  —  %s #%d", sanitizeSingleLine(entry.columnTitle), entry.cardNumber)
			}
			display = truncateCell(display, width)
			display = selectedRowStyle(display, i == b.agentList.cursor)
			lines = append(lines, display)
		}
		if showDown {
			lines = append(lines, helpStyle.Render("▼"))
		}
	}
	if len(notes) > 0 {
		if !plain {
			lines = append(lines, "")
		}
		lines = append(lines, truncateCell(strings.Join(notes, " · "), width))
	}

	agentListStatusBar := NewStatusBar(b.agentRowHints(entries))
	if plain {
		lines = append(lines, truncateCell(agentListStatusBar.View(width, 0, 0), width))
		if b.Height > 0 && len(lines) > b.Height {
			lines = lines[1 : 1+b.Height] // keep the selection ahead of the title
		}
		return strings.Join(lines, "\n")
	}
	lines = append(lines, "", agentListStatusBar.View(width, 0, 0))

	modalContent := strings.Join(lines, "\n")
	return b.renderModal(modalContent, modalWidth)
}

// viewDispatchModal renders the agent dispatch modal. State precedence:
// loading -> running -> err -> ready (ready shows an optional "Last run"
// summary line when dispatch.lastResult is populated).
func (b Board) viewDispatchModal() string {
	// Wider than the other modals' usual 50: the common "cenci not found
	// on PATH" classifyCenciError message (57 chars) wraps at width 60
	// but fits on one line at 65. Longer classified messages (e.g. the
	// git-repo-not-resolvable case) may still wrap onto a second line, which
	// is acceptable — this width targets the common case, not every case.
	modalWidth := b.modalWidth(dispatchModalWidth)

	var lines []string
	lines = append(lines, "Agent Dispatch")
	lines = append(lines, "")

	loop, loopErr := b.dispatchLoopSource()
	hints := b.dispatchModalHints()

	switch {
	case b.dispatch.loading:
		lines = append(lines, b.spinner.View()+" Checking dispatch status...")
	case b.dispatch.running:
		lines = append(lines, b.spinner.View()+" Running dispatch...")
	case b.dispatch.err != "":
		if b.dispatch.repo != "" {
			lines = append(lines, "Repo: "+b.dispatch.repo)
		}
		if b.dispatch.dir != "" {
			lines = append(lines, "Dir: "+b.dispatch.dir)
		}
		lines = append(lines, lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render(b.dispatch.err))
	case b.dispatch.repo == "":
		// Zero-value/unset dispatchState (e.g. modal opened before the status
		// query resolves, or an unexpected empty repo from the query) is not
		// a ready state — render it as such rather than showing blank fields.
		lines = append(lines, "No repository detected.")
	default:
		lines = append(lines, "Repo: "+b.dispatch.repo)
		lines = append(lines, "Dir: "+b.dispatch.dir)
		enrolledText := "no"
		if b.dispatch.enrolled {
			enrolledText = "yes"
		}
		lines = append(lines, "Enrolled: "+enrolledText)
		if b.dispatch.lastResult != "" {
			lines = append(lines, "")
			lines = append(lines, "Last run: "+b.dispatch.lastResult)

			// Render up to 8 per-issue decision lines so skips are
			// explainable; no scrolling, just a truncation notice past the
			// cap (ticket #302).
			const maxDecisionLines = 8
			// A clamped modal wraps to its content width; an unclamped one
			// keeps its historical wrap budget.
			wrapWidth := dispatchModalWidth
			if modalWidth < dispatchModalWidth {
				wrapWidth = modalContentWidth(modalWidth)
			}
			shown := b.dispatch.lastLines
			var moreCount int
			if len(shown) > maxDecisionLines {
				moreCount = len(shown) - maxDecisionLines
				shown = shown[:maxDecisionLines]
			}
			for _, decisionLine := range shown {
				lines = append(lines, wrapTitle(decisionLine, wrapWidth, 0)...)
			}
			if moreCount > 0 {
				lines = append(lines, fmt.Sprintf("… and %d more", moreCount))
			}
		}

		lines = append(lines, "")
		lines = append(lines, renderLoopLine(loop, loopErr))

		if b.dispatch.confirmingLoop {
			// Fleet-wide, persistent toggle: confirm in both directions and spell
			// out the blast radius so a single keypress doesn't silently commit
			// every enrolled repo (#433).
			lines = append(lines, "")
			lines = append(lines, fmt.Sprintf("Turn dispatch loop %s? Affects all enrolled repos.", loopToggleTarget(loop)))
		} else {
			// The loop toggle needs a known current state to pick a direction;
			// omit the affordance entirely when the loop state is unknown or its
			// key is unbound. It lives on its own line under the Loop line
			// (rather than the bottom hint bar) both because it reads as an
			// action on the state directly above it, and because a fourth hint
			// overflows the modal width.
			toggleKey := panelHintKey(b.panelEntries(keymap.ModeDispatch), keymap.CommandDispatchToggleLoop)
			if loop != nil && toggleKey != "" {
				lines = append(lines, fmt.Sprintf("  %s: Turn loop %s", toggleKey, loopToggleTarget(loop)))
			}
		}
	}

	lines = append(lines, "")
	dispatchHints := NewStatusBar(hints)
	lines = append(lines, dispatchHints.View(modalWidth, 0, 0))

	modalContent := strings.Join(lines, "\n")
	return b.renderModal(modalContent, modalWidth)
}

// dispatchLoopSource selects which decoded DispatchState the dispatch
// modal's Loop line renders (#403). The dispatch loop is fleet-wide, so the
// live state pushed over the daemon socket (agentSnapshot.Dispatch) is
// authoritative whenever it is present AND currently trusted -- trusted
// meaning the watcher's consecutive-error count is below the same
// cenciWatchClearThreshold gate that clears the status-bar segment and
// marks viewAgentListModal's list disconnected. Once that threshold is
// reached, the live value may be arbitrarily stale, so the line falls back
// to the independently-fetched `cenci dispatch status --json` result rather
// than rendering a silently-stale live value; a later successful snapshot
// resets the counter (update.go) and flips the source back to live.
func (b Board) dispatchLoopSource() (*cenciwatch.DispatchState, string) {
	snapshot := b.tmuxAgentSnapshot()
	if snapshot != nil &&
		snapshot.Dispatch != nil &&
		b.cenciWatchConsecutiveErrors < cenciWatchClearThreshold {
		return snapshot.Dispatch, ""
	}
	return b.dispatch.loop, b.dispatch.loopErr
}

// loopToggleTarget returns the direction ("on"/"off") that a toggle would move
// the fleet-wide dispatch loop, given its current state. A nil loop (unknown
// state) reports "on" defensively, but callers gate the toggle on loop != nil,
// so that fallback is never surfaced to the user.
func loopToggleTarget(loop *cenciwatch.DispatchState) string {
	if loop != nil && loop.Enabled {
		return "off"
	}
	return "on"
}

// renderLoopLine renders the "Loop: ..." status line describing the
// daemon-owned background dispatch loop, sourced by dispatchLoopSource from
// either the live socket snapshot or the "loop" object in
// `cenci dispatch status --json` (ticket #313) -- both decode into the
// shared cenciwatch.DispatchState wire type (#402). lazyboards renders this
// state read-only here; toggling the loop on/off is the modal's built-in 'l'
// key (a confirmed toggleLoopCmd), not a render concern (#433). Precedence:
// old-binary guard >
// nil loop (defensive) > last_error > enabled/off > daemon-not-running >
// never-run > normal summary.
func renderLoopLine(loop *cenciwatch.DispatchState, loopErr string) string {
	errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196"))

	if loop == nil {
		if loopErr == "" {
			loopErr = "status unavailable — upgrade cenci"
		}
		return errStyle.Render("Loop: " + loopErr)
	}

	if loop.LastError != "" {
		return errStyle.Render("Loop: error — " + loop.LastError)
	}
	if !loop.Enabled {
		return "Loop: off"
	}

	intervalSuffix := ""
	if loop.Interval != "" {
		intervalSuffix = " (" + loop.Interval + ")"
	}

	if !loop.DaemonRunning {
		return fmt.Sprintf("Loop: on%s — daemon not running", intervalSuffix)
	}
	if loop.LastRunAt == "" {
		return fmt.Sprintf("Loop: on%s — no runs yet", intervalSuffix)
	}

	return fmt.Sprintf("Loop: on%s — last run %s, %d dispatched / %d skipped",
		intervalSuffix, formatLoopRunTime(loop.LastRunAt), loop.LastDispatched, loop.LastSkipped)
}

// formatLoopRunTime parses raw as RFC3339 and formats it as a local HH:MM
// string. If raw cannot be parsed, it is returned unchanged (never NaN,
// never a panic) -- a regression guard for malformed last_run_at values.
func formatLoopRunTime(raw string) string {
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return parsed.Local().Format("15:04")
}
