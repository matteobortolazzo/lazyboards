package main

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
)

// renderedSheet is the compact action-menu sheet located in the rendered view:
// the row of its top rule, the item each line shows and, in the spaced form,
// the blank line that belongs to each item. Everything is read off the
// ANSI-stripped output, never computed from the production geometry.
type renderedSheet struct {
	top     int
	rows    map[int]int // y -> item index of a line that shows the item
	spacers map[int]int // y -> item index of the blank line after an item (spaced form only)
	spaced  bool
}

func isRule(line string) bool {
	return line != "" && strings.Trim(line, "━") == ""
}

func readSheet(t *testing.T, b Board) renderedSheet {
	t.Helper()
	lines := viewLines(b)
	s := renderedSheet{top: -1, rows: map[int]int{}, spacers: map[int]int{}}
	for y, line := range lines {
		if isRule(line) {
			s.top = y
			break
		}
	}
	if s.top < 0 {
		t.Fatalf("no sheet top rule in the view:\n%s", strings.Join(lines, "\n"))
	}
	for y := s.top; y < len(lines); y++ {
		inner := strings.TrimSpace(lines[y])
		for i, it := range b.actionMenu.items {
			if it.label == "" {
				continue
			}
			if inner == it.label || strings.HasPrefix(inner, it.label+"  ") {
				s.rows[y] = i
			}
		}
	}
	first := -1
	for y := range s.rows {
		if first < 0 || y < first {
			first = y
		}
	}
	if first < 0 {
		return s
	}
	s.spaced = first+1 < len(lines) && strings.TrimSpace(lines[first+1]) == ""
	if s.spaced {
		for y, idx := range s.rows {
			s.spacers[y+1] = idx
		}
	}
	return s
}

func TestActionMenuSheet_AnchoredToTheBottomAtFullWidthInTheCompactLayout(t *testing.T) {
	b := newMenuTapBoard(t, 44, 40)
	lines := viewLines(b)
	if len(lines) != 40 {
		t.Fatalf("view has %d lines, want the terminal's 40", len(lines))
	}
	sheet := readSheet(t, b)
	if w := ansi.StringWidth(lines[sheet.top]); w != 44 {
		t.Errorf("top rule is %d cells wide, want the full 44", w)
	}
	if sheet.top == 0 {
		t.Errorf("the sheet fills the whole screen, want the board visible above it")
	}
	if strings.TrimSpace(lines[sheet.top+1]) != "Actions" {
		t.Errorf("line under the rule = %q, want the Actions title", lines[sheet.top+1])
	}
	if last := strings.TrimSpace(lines[len(lines)-1]); last == "" {
		t.Errorf("the sheet does not reach the last terminal line")
	}
	for y, line := range lines {
		if strings.ContainsAny(line, "╭╮╰╯│") {
			t.Errorf("line %d = %q draws a centered modal border, want a sheet", y, line)
		}
	}
	if above := strings.TrimSpace(strings.Join(lines[:sheet.top], "")); above == "" {
		t.Errorf("nothing of the board is drawn above the sheet")
	}
	if _, ok := rowOf(sheet, b.actionMenu.cursor); !ok {
		t.Errorf("the cursor item %q is not drawn", b.actionMenu.items[b.actionMenu.cursor].label)
	}
	if sheet.top < 3 {
		t.Errorf("the sheet starts at row %d, want at least 3 rows of the board above it", sheet.top)
	}
}

func rowOf(s renderedSheet, item int) (int, bool) {
	for y, idx := range s.rows {
		if idx == item {
			return y, true
		}
	}
	return 0, false
}

func TestActionMenuSheet_WideLayoutKeepsTheCenteredModal(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {120, 40}} {
		b := newMenuTapBoard(t, size[0], size[1])
		view := strings.Join(viewLines(b), "\n")
		if !strings.Contains(view, "╭") {
			t.Errorf("%dx%d: no modal border in the wide layout", size[0], size[1])
		}
		for _, line := range viewLines(b) {
			if isRule(line) {
				t.Errorf("%dx%d: wide layout drew a sheet rule %q", size[0], size[1], line)
			}
		}
	}
	forced := newMenuTapBoard(t, 44, 24)
	forced.layoutPref = layoutWide
	if !strings.Contains(strings.Join(viewLines(forced), "\n"), "╭") {
		t.Errorf("layout: wide at 44 columns lost the centered modal")
	}
}

func TestActionMenuSheet_SpacedFromTheTallBarHeightDenseBelow(t *testing.T) {
	for h := 12; h <= 70; h++ {
		b := newMenuTapBoard(t, 44, h)
		sheet := readSheet(t, b)
		wantSpaced := h >= compactTallBarMinHeight
		if sheet.spaced != wantSpaced {
			t.Errorf("height %d: spaced = %v, want %v", h, sheet.spaced, wantSpaced)
		}
		if len(sheet.rows) == 0 {
			t.Errorf("height %d: no item row drawn", h)
		}
	}
}

// TestActionMenuSheet_SpacedWindowKeepsWholeItemsAndTheCursor checks, for every
// cursor position at every height from the tall-bar height up, that the spaced
// sheet leaves rows of the board above it, ends on the last line, keeps a blank
// spacer under every drawn item (a window never splits an item from it), keeps
// the cursor's item drawn, and shows a scroll indicator exactly on the side
// where items are hidden.
func TestActionMenuSheet_SpacedWindowKeepsWholeItemsAndTheCursor(t *testing.T) {
	for h := compactTallBarMinHeight; h <= 60; h++ {
		base := newMenuTapBoard(t, 44, h)
		for cursor, item := range base.actionMenu.items {
			if item.label == "" {
				continue
			}
			b := base
			b.actionMenu.cursor = cursor
			lines := viewLines(b)
			sheet := readSheet(t, b)
			name := fmt.Sprintf("height %d cursor %d", h, cursor)
			if len(lines) != h {
				t.Fatalf("%s: %d view lines, want %d", name, len(lines), h)
			}
			if sheet.top < 3 {
				t.Fatalf("%s: sheet starts at row %d, want >= 3 board rows above", name, sheet.top)
			}
			if _, ok := rowOf(sheet, cursor); !ok {
				t.Fatalf("%s: cursor item %q is not drawn", name, item.label)
			}
			first, last := len(b.actionMenu.items), -1
			for y, idx := range sheet.rows {
				if y+1 >= len(lines) || strings.TrimSpace(lines[y+1]) != "" {
					t.Fatalf("%s: item %q has no blank spacer under it (line %q)", name, b.actionMenu.items[idx].label, lines[min(y+1, len(lines)-1)])
				}
				first, last = min(first, idx), max(last, idx)
			}
			hiddenAbove, hiddenBelow := false, false
			for i, it := range b.actionMenu.items {
				if it.label == "" {
					continue
				}
				hiddenAbove = hiddenAbove || i < first
				hiddenBelow = hiddenBelow || i > last
			}
			text := strings.Join(lines[sheet.top:], "\n")
			if got := strings.Contains(text, "▲"); got != hiddenAbove {
				t.Fatalf("%s: ▲ shown = %v, items hidden above = %v", name, got, hiddenAbove)
			}
			if got := strings.Contains(text, "▼"); got != hiddenBelow {
				t.Fatalf("%s: ▼ shown = %v, items hidden below = %v", name, got, hiddenBelow)
			}
		}
	}
}

func TestActionMenuSheet_DenseFormScrollsAndKeepsTheCursorVisible(t *testing.T) {
	for _, size := range [][2]int{{44, 14}, {40, 12}} {
		b := newMenuTapBoard(t, size[0], size[1])
		if len(viewLines(b)) > size[1] {
			t.Fatalf("%dx%d: view has %d lines", size[0], size[1], len(viewLines(b)))
		}
		sawUp, sawDown := false, false
		for step := 0; step < 2*len(b.actionMenu.items); step++ {
			text := strings.Join(viewLines(b), "\n")
			sawUp = sawUp || strings.Contains(text, "▲")
			sawDown = sawDown || strings.Contains(text, "▼")
			label := b.actionMenu.items[b.actionMenu.cursor].label
			sheet := readSheet(t, b)
			if _, ok := rowOf(sheet, b.actionMenu.cursor); !ok {
				t.Fatalf("%dx%d step %d: cursor row %q is not visible:\n%s", size[0], size[1], step, label, text)
			}
			b = sendKey(t, b, arrowMsg(tea.KeyDown))
		}
		if !sawUp || !sawDown {
			t.Errorf("%dx%d: scroll indicators seen up=%v down=%v, want both while scrolling through the list", size[0], size[1], sawUp, sawDown)
		}
	}
}

// TestActionMenuSheet_NeverExceedsTheTerminal checks the size invariant at every
// terminal size from absurdly small to tall, in both forms.
func TestActionMenuSheet_NeverExceedsTheTerminal(t *testing.T) {
	sizes := [][2]int{{44, 40}, {44, 24}, {44, 36}, {44, 60}, {44, 14}, {40, 12}, {20, 6}, {20, 4}, {20, 3}, {20, 2}, {20, 1}, {12, 10}, {30, 8}}
	for _, size := range sizes {
		w, h := size[0], size[1]
		b := newMenuTapBoard(t, w, h)
		for step := 0; step < len(b.actionMenu.items); step++ {
			lines := viewLines(b)
			if len(lines) > h {
				t.Fatalf("%dx%d step %d: view has %d lines, want <= %d", w, h, step, len(lines), h)
			}
			for y, line := range lines {
				if lw := ansi.StringWidth(line); lw > w {
					t.Fatalf("%dx%d step %d: line %d is %d cells wide: %q", w, h, step, y, lw, line)
				}
			}
			b = sendKey(t, b, arrowMsg(tea.KeyDown))
		}
	}
}

func TestActionMenuSheet_TinyTerminalStillShowsTheCursorItem(t *testing.T) {
	// Where labels are not truncated, the highlighted item must stay on screen.
	for _, size := range [][2]int{{44, 6}, {44, 4}, {44, 3}, {44, 1}} {
		b := newMenuTapBoard(t, size[0], size[1])
		for step := 0; step < len(b.actionMenu.items); step++ {
			it := b.actionMenu.items[b.actionMenu.cursor]
			if !strings.Contains(strings.Join(viewLines(b), "\n"), it.label) {
				t.Fatalf("%dx%d step %d: cursor item %q not visible", size[0], size[1], step, it.label)
			}
			b = sendKey(t, b, arrowMsg(tea.KeyDown))
		}
	}
}

// sweepSheetTaps taps cells of every terminal row and asserts each tap does
// exactly what the renderer drew there: an item line, and in the spaced form its
// blank spacer, runs that item exactly like Enter on it; the rule, title, blanks,
// scroll indicators, separators and hints do nothing; a tap above the sheet
// closes the menu.
func sweepSheetTaps(t *testing.T, name string, b Board) {
	t.Helper()
	sheet := readSheet(t, b)
	for y := 0; y < b.Height; y++ {
		for _, x := range []int{0, b.Width / 2, b.Width - 1} {
			got, cmd := updateBoard(t, b, tapMsg(x, y))
			idx, isItem := sheet.rows[y]
			if !isItem {
				idx, isItem = sheet.spacers[y]
			}
			switch {
			case isItem:
				ran := b
				ran.actionMenu.cursor = idx
				m, wantCmd := ran.runActionMenuCommand(keymap.CommandActionMenuRun)
				want, ok := m.(Board)
				if !ok {
					t.Fatalf("runActionMenuCommand returned %T, want Board", m)
				}
				if got.actionMenu.cursor != idx || snapshotMenuState(got, cmd) != snapshotMenuState(want, wantCmd) {
					t.Errorf("%s: tap (%d,%d) on item %q: cursor=%d mode=%d, want cursor=%d mode=%d",
						name, x, y, b.actionMenu.items[idx].label, got.actionMenu.cursor, got.mode, idx, want.mode)
				}
			case y < sheet.top:
				if got.mode != normalMode {
					t.Errorf("%s: tap (%d,%d) above the sheet left mode=%d, want normalMode", name, x, y, got.mode)
				}
			default:
				if got.mode != actionMenuMode || got.actionMenu.cursor != b.actionMenu.cursor || cmd != nil {
					t.Errorf("%s: tap (%d,%d) on a non-item sheet line %q changed state: mode=%d cursor=%d cmd=%v",
						name, x, y, viewLines(b)[y], got.mode, got.actionMenu.cursor, cmd != nil)
				}
			}
		}
	}
}

func TestActionMenuSheet_SweepMatchesTheRender(t *testing.T) {
	for _, size := range [][2]int{{44, 40}, {44, 14}, {44, 60}, {40, 12}, {44, 20}, {44, 24}, {44, 36}, {44, 44}} {
		base := newMenuTapBoard(t, size[0], size[1])
		for cursor, item := range base.actionMenu.items {
			if item.label == "" {
				continue
			}
			b := base
			b.actionMenu.cursor = cursor
			sweepSheetTaps(t, fmt.Sprintf("%dx%d/cursor=%d", size[0], size[1], cursor), b)
		}
	}
}

func TestActionMenuSheet_SpacerLineTapRunsTheItemAbove(t *testing.T) {
	b := newMenuTapBoard(t, 44, 80)
	sheet := readSheet(t, b)
	if !sheet.spaced {
		t.Fatal("the menu is not spaced at 44x80")
	}
	if len(sheet.spacers) == 0 {
		t.Fatal("no spacer lines found")
	}
	for y, idx := range sheet.spacers {
		for _, x := range []int{0, 22, 43} {
			got, cmd := updateBoard(t, b, tapMsg(x, y))
			want, wantCmd := runMenuRow(t, b, b.actionMenu.items[idx].label)
			if snapshotMenuState(got, cmd) != snapshotMenuState(want, wantCmd) {
				t.Errorf("tap on the spacer under %q at x=%d: state %+v, Enter on it gives %+v",
					b.actionMenu.items[idx].label, x, snapshotMenuState(got, cmd), snapshotMenuState(want, wantCmd))
			}
		}
	}
}

func TestActionMenuSheet_TapRunsTheItemLikeEnter(t *testing.T) {
	for _, size := range [][2]int{{44, 40}, {44, 80}, {44, 14}} {
		base := newMenuTapBoard(t, size[0], size[1])
		sheet := readSheet(t, base)
		if len(sheet.rows) == 0 {
			t.Fatalf("%dx%d: no item rows", size[0], size[1])
		}
		for y, idx := range sheet.rows {
			label := base.actionMenu.items[idx].label
			tapped, tapCmd := updateBoard(t, base, tapMsg(10, y))
			keyed, keyCmd := runMenuRow(t, base, label)
			if got, want := snapshotMenuState(tapped, tapCmd), snapshotMenuState(keyed, keyCmd); got != want {
				t.Errorf("%dx%d %q: tap state %+v, Enter state %+v", size[0], size[1], label, got, want)
			}
		}
	}
}

func TestActionMenuSheet_TapAboveClosesAndRestoresHintsAndFocus(t *testing.T) {
	for _, fromDetail := range []bool{false, true} {
		b := newActionMenuBoard(t)
		b.mouseEnabled = true
		b = sendKey(t, b, tea.WindowSizeMsg{Width: 44, Height: 40})
		if fromDetail {
			b = sendKey(t, b, keyMsg("l"))
		}
		before := statusLine(b)
		b = openActionMenu(t, b)
		got, _ := updateBoard(t, b, tapMsg(10, 0))
		if got.mode != normalMode {
			t.Errorf("fromDetail=%v: mode = %d after a tap above the sheet, want normalMode", fromDetail, got.mode)
		}
		if got.detailFocused != fromDetail {
			t.Errorf("fromDetail=%v: detailFocused = %v after close", fromDetail, got.detailFocused)
		}
		if after := statusLine(got); after != before {
			t.Errorf("fromDetail=%v: status bar = %q after close, want the pre-open %q", fromDetail, after, before)
		}
	}
}

func TestActionMenuSheet_ShowsTheBoardAboveFromBothOrigins(t *testing.T) {
	for _, fromDetail := range []bool{false, true} {
		b := newActionMenuBoard(t)
		b.mouseEnabled = true
		b = sendKey(t, b, tea.WindowSizeMsg{Width: 44, Height: 40})
		if fromDetail {
			b = sendKey(t, b, keyMsg("l"))
		}
		b = openActionMenu(t, b)
		sheet := readSheet(t, b)
		header := viewLines(b)[0]
		if !strings.Contains(header, "<") || !strings.Contains(header, ">") {
			t.Errorf("fromDetail=%v: column header missing above the sheet: %q (top=%d)", fromDetail, header, sheet.top)
		}
	}
}

func TestActionMenuSheet_ReleaseAndRightButtonAreIgnored(t *testing.T) {
	b := newMenuTapBoard(t, 44, 40)
	sheet := readSheet(t, b)
	y := -1
	for row := range sheet.rows {
		y = row
	}
	for _, msg := range []tea.MouseMsg{
		{X: 5, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease},
		{X: 5, Y: y, Button: tea.MouseButtonRight, Action: tea.MouseActionPress},
		{X: 5, Y: 0, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease},
	} {
		got, _ := updateBoard(t, b, msg)
		if got.mode != actionMenuMode {
			t.Errorf("%+v changed mode to %d, want the sheet to stay open", msg, got.mode)
		}
	}
}

func TestActionMenuSheet_KeyboardAndWheelBehaveAsInTheModal(t *testing.T) {
	b := newMenuTapBoard(t, 44, 40)
	start := b.actionMenu.cursor
	moved := sendKey(t, b, arrowMsg(tea.KeyDown))
	if moved.actionMenu.cursor == start {
		t.Errorf("down did not move the cursor")
	}
	wheeled := sendKey(t, b, tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if wheeled.actionMenu.cursor == start {
		t.Errorf("wheel down did not move the cursor")
	}
	closed := sendKey(t, b, arrowMsg(tea.KeyEsc))
	if closed.mode != normalMode {
		t.Errorf("esc left mode %d, want normalMode", closed.mode)
	}
}
