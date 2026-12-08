package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The compact layout shows the action menu as a sheet anchored to the bottom of
// the screen at full terminal width, over the board it was opened from, instead
// of the centered modal box. actionMenuSheet is the single description of that
// sheet: viewActionMenuSheet draws it line by line and handleActionMenuSheetClick
// hit-tests the very same lines, so a tap lands exactly where a row is drawn.

// sheetLineKind says what one line of the sheet shows.
type sheetLineKind int

const (
	sheetRule      sheetLineKind = iota // the sheet's top edge
	sheetTitle                          // "Actions"
	sheetBlank                          // padding, inert
	sheetUp                             // the "more above" indicator, inert
	sheetItem                           // an item row
	sheetSpacer                         // the blank line after an item in the spaced form; a tap runs that item
	sheetSeparator                      // a group rule, inert
	sheetDown                           // the "more below" indicator, inert
	sheetHints                          // the hint line, inert
)

// sheetLine is one screen line of the sheet. item indexes actionMenu.items for
// sheetItem and sheetSpacer lines and is -1 on every other line.
type sheetLine struct {
	kind sheetLineKind
	item int
}

// actionMenuSheet is the sheet's geometry: its lines from the top and the screen
// row of the first one. The sheet always ends on the last terminal line.
type actionMenuSheet struct {
	top    int
	lines  []sheetLine
	spaced bool
}

// itemAt returns the item a tap on screen row y runs, or -1 when the row is not
// part of an item.
func (s actionMenuSheet) itemAt(y int) int {
	i := y - s.top
	if i < 0 || i >= len(s.lines) {
		return -1
	}
	return s.lines[i].item
}

// sheetChrome is which fixed lines surround the rows. They are dropped, blanks
// first, only when the terminal is too short to leave room for the rows.
type sheetChrome struct{ rule, title, blanks, hints bool }

var sheetChromeLadder = []sheetChrome{
	{rule: true, title: true, blanks: true, hints: true},
	{rule: true, title: true, hints: true},
	{rule: true, hints: true},
	{rule: true},
	{},
}

// fixedLines counts the chrome lines around dense rows: the rule, the title with
// its blank line, the blank line before the hints, and the hints.
func (c sheetChrome) fixedLines() int {
	n := 0
	for _, on := range []bool{c.rule, c.title, c.hints} {
		if on {
			n++
		}
	}
	if c.blanks {
		n += 2
	}
	return n
}

// spacedFixedLines is the full chrome around spaced rows: the rule, the title
// and its blank line, and the hints. The blank line before the hints is the last
// item's own spacer.
const spacedFixedLines = 4

// sheetMinWindow is the row budget from which the dense window can show both
// scroll indicators next to at least one item.
const sheetMinWindow = 3

// sheetWindow picks the visible [start, end) of a dense list within budget
// lines. From sheetMinWindow lines on it is scrollWindow with its indicators;
// below that no indicator would fit next to an item, so the window simply holds
// the cursor row.
func sheetWindow(cursor, total, budget int) (start, end int, showUp, showDown bool) {
	if budget >= sheetMinWindow {
		return scrollWindow(cursor, total, budget)
	}
	if total <= budget {
		return 0, total, false, false
	}
	start = max(0, min(cursor, total-budget))
	return start, start + budget, false, false
}

// sheetBoardRows is how many rows of the board stay visible above the spaced
// sheet, so there is always something to tap outside the sheet to close it.
const sheetBoardRows = 3

// windowUnits picks the visible [start, end) of a list of units (an item and
// its spacer is one two-line unit, a separator a one-line unit) within budget
// lines, always holding the whole cursor unit and never splitting a unit. When
// everything fits there are no indicators; otherwise a line is reserved for
// each indicator that ends up shown (one that is not shown gives its line
// back to the rows). The window grows from the cursor unit, alternating
// before and after it.
func windowUnits(heights []int, cursor, budget int) (start, end int, showUp, showDown bool) {
	total := 0
	for _, h := range heights {
		total += h
	}
	if total <= budget {
		return 0, len(heights), false, false
	}
	cursor = max(0, min(cursor, len(heights)-1))
	start, end = cursor, cursor+1
	used := heights[cursor]
	avail := budget - 2
	upCredited, downCredited := false, false
	for {
		for start > 0 || end < len(heights) {
			progressed := false
			if start > 0 && used+heights[start-1] <= avail {
				start--
				used += heights[start]
				progressed = true
			}
			if end < len(heights) && used+heights[end] <= avail {
				used += heights[end]
				end++
				progressed = true
			}
			if !progressed {
				break
			}
		}
		// An indicator that will not be shown frees its reserved line.
		switch {
		case start == 0 && !upCredited:
			upCredited = true
			avail++
		case end == len(heights) && !downCredited:
			downCredited = true
			avail++
		default:
			return start, end, start > 0, end < len(heights)
		}
	}
}

// actionMenuSheet computes the compact action menu's lines. From
// compactTallBarMinHeight rows up the rows are spaced: every item is two lines
// (the item and a blank spacer that taps it, a thumb-sized target), the sheet is
// at most sheetBoardRows rows shorter than the terminal, and a list that does
// not fit scrolls by whole items with the usual indicators. Below that height
// the items are one line each and scroll through scrollWindow like the modal's,
// and the chrome degrades before the rows do, so the sheet never has more lines
// than the terminal.
func (b Board) actionMenuSheet() actionMenuSheet {
	items := b.actionMenu.items
	unbounded := b.Height <= 0

	sheet := actionMenuSheet{}
	if !unbounded && b.Height >= compactTallBarMinHeight {
		sheet.spaced = true
		heights := make([]int, len(items))
		for i, it := range items {
			heights[i] = 2
			if it.label == "" {
				heights[i] = 1
			}
		}
		budget := b.Height - sheetBoardRows - spacedFixedLines
		start, end, showUp, showDown := windowUnits(heights, b.actionMenu.cursor, budget)
		sheet.lines = append(sheet.lines,
			sheetLine{sheetRule, -1}, sheetLine{sheetTitle, -1}, sheetLine{sheetBlank, -1})
		if showUp {
			sheet.lines = append(sheet.lines, sheetLine{sheetUp, -1})
		}
		for i := start; i < end; i++ {
			if items[i].label == "" {
				sheet.lines = append(sheet.lines, sheetLine{sheetSeparator, -1})
				continue
			}
			sheet.lines = append(sheet.lines, sheetLine{sheetItem, i}, sheetLine{sheetSpacer, i})
		}
		if showDown {
			sheet.lines = append(sheet.lines, sheetLine{sheetDown, -1})
		}
		sheet.lines = append(sheet.lines, sheetLine{sheetHints, -1})
		sheet.top = b.Height - len(sheet.lines)
		return sheet
	}

	chrome := sheetChromeLadder[0]
	start, end, showUp, showDown := 0, len(items), false, false
	if !unbounded {
		for ci, c := range sheetChromeLadder {
			budget := b.Height - c.fixedLines()
			if len(items) <= budget || budget >= sheetMinWindow || ci == len(sheetChromeLadder)-1 {
				chrome = c
				start, end, showUp, showDown = sheetWindow(b.actionMenu.cursor, len(items), budget)
				break
			}
		}
	}

	add := func(on bool, kind sheetLineKind) {
		if on {
			sheet.lines = append(sheet.lines, sheetLine{kind, -1})
		}
	}
	add(chrome.rule, sheetRule)
	add(chrome.title, sheetTitle)
	add(chrome.blanks, sheetBlank)
	add(showUp, sheetUp)
	for i := start; i < end; i++ {
		if items[i].label == "" {
			add(true, sheetSeparator)
			continue
		}
		sheet.lines = append(sheet.lines, sheetLine{sheetItem, i})
	}
	add(showDown, sheetDown)
	add(chrome.blanks, sheetBlank)
	add(chrome.hints, sheetHints)
	if !unbounded {
		sheet.top = b.Height - len(sheet.lines)
	}
	return sheet
}

var (
	sheetRuleStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
	sheetTitleStyle = lipgloss.NewStyle().Bold(true)
)

// viewActionMenuSheet draws the sheet over the bottom of base, the compact view
// of the board the menu was opened from: base's top lines stay, the sheet takes
// the lines under them, so the result has exactly the sheet's top plus its lines.
func (b Board) viewActionMenuSheet(base string) string {
	sheet := b.actionMenuSheet()
	under := strings.Split(base, "\n")
	out := make([]string, 0, sheet.top+len(sheet.lines))
	for y := 0; y < sheet.top; y++ {
		line := ""
		if y < len(under) {
			line = under[y]
		}
		out = append(out, line)
	}
	for _, l := range sheet.lines {
		out = append(out, b.sheetLineText(l))
	}
	return strings.Join(out, "\n")
}

// sheetLineText renders one sheet line, never wider than the terminal. Item rows
// carry a one-cell margin either side, the label on the left and its key
// right-aligned, the label giving way before the key.
func (b Board) sheetLineText(l sheetLine) string {
	width := b.Width
	inner := max(0, width-2)
	switch l.kind {
	case sheetRule:
		return sheetRuleStyle.Render(strings.Repeat("━", width))
	case sheetTitle:
		return sheetTitleStyle.Render(truncateCell(" Actions", width))
	case sheetUp:
		return helpStyle.Render(truncateCell(" ▲", width))
	case sheetDown:
		return helpStyle.Render(truncateCell(" ▼", width))
	case sheetSeparator:
		return " " + mutedRowStyle.Render(strings.Repeat("─", inner))
	case sheetHints:
		return ansi.Truncate(" "+NewStatusBar(b.actionMenuHints()).View(inner, 0, 0), width, "")
	case sheetItem:
		item := b.actionMenu.items[l.item]
		keyWidth := lipgloss.Width(item.key)
		labelWidth := inner - keyWidth
		label := sanitizeSingleLine(item.label)
		if keyWidth > 0 {
			label = truncateCell(label, labelWidth-2)
		}
		row := padCell(padCell(label, labelWidth)+item.key, inner)
		return selectedRowStyle(padCell(" "+row+" ", width), l.item == b.actionMenu.cursor)
	case sheetSpacer:
		// The spacer is part of its item: the highlight spans both lines.
		if l.item == b.actionMenu.cursor {
			return selectedRowStyle(strings.Repeat(" ", width), true)
		}
	}
	return ""
}
