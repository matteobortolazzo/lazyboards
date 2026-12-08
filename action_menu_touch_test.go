package main

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
)

// newMenuTapBoard is a mouse-enabled action-menu board sized w x h through a
// real WindowSizeMsg, with the menu open.
func newMenuTapBoard(t *testing.T, w, h int) Board {
	t.Helper()
	b := newActionMenuBoard(t)
	b.mouseEnabled = true
	b = sendKey(t, b, tea.WindowSizeMsg{Width: w, Height: h})
	return openActionMenu(t, b)
}

// newModalMenuTapBoard is newMenuTapBoard forced into the two-pane layout, so a
// narrow terminal still draws the centered modal box (the compact layout draws
// the bottom sheet, covered in action_menu_sheet_test.go).
func newModalMenuTapBoard(t *testing.T, w, h int) Board {
	t.Helper()
	b := newMenuTapBoard(t, w, h)
	b.layoutPref = layoutWide
	return b
}

// menuBox is the modal box located in the rendered view: its top-left cell and
// size, read off the border characters rather than computed.
type menuBox struct{ x, y, w, h int }

func renderedMenuBox(t *testing.T, b Board) menuBox {
	t.Helper()
	box := menuBox{y: -1}
	for y, line := range viewLines(b) {
		if i := strings.Index(line, "╭"); i >= 0 && box.y < 0 {
			j := strings.Index(line, "╮")
			box.x, box.y = ansi.StringWidth(line[:i]), y
			box.w = ansi.StringWidth(line[i : j+len("╮")])
		}
		if strings.Contains(line, "╰") {
			box.h = y - box.y + 1
		}
	}
	if box.y < 0 || box.h == 0 {
		t.Fatalf("no modal box in the view:\n%s", strings.Join(viewLines(b), "\n"))
	}
	return box
}

// renderedMenuRows maps each rendered line to the index of the menu item drawn
// there, reading the labels off the ANSI-stripped view, and returns the cell
// column of the first content cell of the modal.
func renderedMenuRows(t *testing.T, b Board) (rows map[int]int, contentX int) {
	t.Helper()
	box := renderedMenuBox(t, b)
	rows = map[int]int{}
	for y, line := range viewLines(b) {
		inner := strings.TrimSpace(strings.Trim(line, "│ "))
		for i, it := range b.actionMenu.items {
			if it.label == "" {
				continue
			}
			if inner == it.label || strings.HasPrefix(inner, it.label+"  ") {
				rows[y] = i
			}
		}
	}
	return rows, box.x + 3
}

func anyMenuRowY(rows map[int]int) int {
	for y := range rows {
		return y
	}
	return -1
}

func TestActionMenuTouch_ModalOriginMatchesTheRenderedBox(t *testing.T) {
	// Odd and even leftover cells on each axis, in the compact and wide layouts.
	for _, size := range [][2]int{{100, 30}, {101, 31}, {100, 31}, {101, 30}, {44, 24}, {45, 25}, {46, 24}, {45, 26}} {
		b := newModalMenuTapBoard(t, size[0], size[1])
		content, width := b.actionMenuContent()
		box := b.modalBox(content, width)
		x, y := b.modalOrigin(box)
		got := renderedMenuBox(t, b)
		if x != got.x || y != got.y {
			t.Errorf("%dx%d: modalOrigin = (%d,%d), rendered box top-left = (%d,%d)", size[0], size[1], x, y, got.x, got.y)
		}
		if lipgloss.Width(box) != got.w || lipgloss.Height(box) != got.h {
			t.Errorf("%dx%d: modalBox is %dx%d, rendered box is %dx%d", size[0], size[1], lipgloss.Width(box), lipgloss.Height(box), got.w, got.h)
		}
	}
}

func TestActionMenuTouch_TapRunsTheRowLikeEnter(t *testing.T) {
	for _, size := range [][2]int{{44, 24}, {100, 30}} {
		base := newModalMenuTapBoard(t, size[0], size[1])
		rows, cx := renderedMenuRows(t, base)
		if len(rows) == 0 {
			t.Fatalf("%dx%d: no item rows found in the view", size[0], size[1])
		}
		for y, idx := range rows {
			label := base.actionMenu.items[idx].label
			t.Run(fmt.Sprintf("%dx%d/%s", size[0], size[1], label), func(t *testing.T) {
				tapped, tapCmd := updateBoard(t, base, tapMsg(cx, y))
				keyed, keyCmd := runMenuRow(t, base, label)
				if got, want := snapshotMenuState(tapped, tapCmd), snapshotMenuState(keyed, keyCmd); got != want {
					t.Errorf("tap state = %+v, Enter state = %+v", got, want)
				}
				if tapped.actionMenu.cursor != idx {
					t.Errorf("cursor = %d after the tap, want the tapped item %d", tapped.actionMenu.cursor, idx)
				}
			})
		}
	}
}

func TestActionMenuTouch_TapDispatchesThroughTheRowBinding(t *testing.T) {
	// A row whose command opens another mode proves the tap reached
	// dispatchBinding rather than only moving the cursor.
	b := newMenuTapBoard(t, 100, 30)
	rows, cx := renderedMenuRows(t, b)
	filterY := -1
	for y, idx := range rows {
		if b.actionMenu.items[idx].binding.Command == keymap.CommandBoardFilter {
			filterY = y
		}
	}
	if filterY < 0 {
		t.Fatal("no Filter row in the menu")
	}
	b, _ = updateBoard(t, b, tapMsg(cx, filterY))
	if b.mode != filterMode {
		t.Errorf("mode = %d after tapping Filter, want filterMode (%d)", b.mode, filterMode)
	}
}

// TestActionMenuTouch_SweepMatchesTheRender taps cells on every terminal row at
// several heights and cursor positions and asserts the tap does exactly what
// the renderer drew there: an item row runs that item; a separator, the title,
// the blank lines, the hints, the scroll indicators, the border and the padding
// do nothing; a tap outside the box closes the menu.
func TestActionMenuTouch_SweepMatchesTheRender(t *testing.T) {
	for _, width := range []int{44, 100} {
		for _, height := range []int{12, 16, 20, 24, 30} {
			base := newModalMenuTapBoard(t, width, height)
			for cursor, item := range base.actionMenu.items {
				if item.label == "" {
					continue
				}
				b := base
				b.actionMenu.cursor = cursor
				sweepMenuTaps(t, fmt.Sprintf("%dx%d/cursor=%d", width, height, cursor), b)
			}
		}
	}
}

func sweepMenuTaps(t *testing.T, name string, b Board) {
	t.Helper()
	rows, cx := renderedMenuRows(t, b)
	box := renderedMenuBox(t, b)
	lastContentX := box.x + box.w - 4
	for y := 0; y < b.Height; y++ {
		insideY := y >= box.y && y < box.y+box.h
		for _, x := range []int{cx, cx + 5, lastContentX} {
			got, cmd := updateBoard(t, b, tapMsg(x, y))
			if idx, isRow := rows[y]; isRow {
				ran := b
				ran.actionMenu.cursor = idx
				m, wantCmd := ran.runActionMenuCommand(keymap.CommandActionMenuRun)
				want, ok := m.(Board)
				if !ok {
					t.Fatalf("runActionMenuCommand returned %T, want Board", m)
				}
				if got.actionMenu.cursor != idx || snapshotMenuState(got, cmd) != snapshotMenuState(want, wantCmd) {
					t.Errorf("%s: tap (%d,%d) on item row %q: cursor=%d mode=%d, want cursor=%d mode=%d",
						name, x, y, b.actionMenu.items[idx].label, got.actionMenu.cursor, got.mode, idx, want.mode)
				}
				continue
			}
			switch {
			case insideY:
				if got.mode != actionMenuMode || got.actionMenu.cursor != b.actionMenu.cursor {
					t.Errorf("%s: tap (%d,%d) on a non-item line inside the box changed state: mode=%d cursor=%d", name, x, y, got.mode, got.actionMenu.cursor)
				}
			case got.mode != normalMode:
				t.Errorf("%s: tap (%d,%d) outside the box left mode=%d, want normalMode", name, x, y, got.mode)
			}
		}
	}
}

func TestActionMenuTouch_BorderAndPaddingDoNothing(t *testing.T) {
	b := newMenuTapBoard(t, 100, 30)
	rows, cx := renderedMenuRows(t, b)
	box := renderedMenuBox(t, b)
	rowY := anyMenuRowY(rows)
	for _, x := range []int{box.x, box.x + 1, box.x + 2, box.x + box.w - 3, box.x + box.w - 2, box.x + box.w - 1} {
		got, _ := updateBoard(t, b, tapMsg(x, rowY))
		if got.mode != actionMenuMode {
			t.Errorf("tap at x=%d (box %d..%d, content starts %d) on an item row's border/padding left mode=%d", x, box.x, box.x+box.w-1, cx, got.mode)
		}
	}
	for _, y := range []int{box.y, box.y + 1, box.y + box.h - 2, box.y + box.h - 1} {
		got, _ := updateBoard(t, b, tapMsg(cx, y))
		if got.mode != actionMenuMode {
			t.Errorf("tap on box border/padding row y=%d left mode=%d", y, got.mode)
		}
	}
}

func TestActionMenuTouch_ScrolledListHitsTheRightItem(t *testing.T) {
	b := newModalMenuTapBoard(t, 44, 12)
	for range b.actionMenu.items {
		b = sendKey(t, b, arrowMsg(tea.KeyDown))
	}
	view := strings.Join(viewLines(b), "\n")
	if !strings.Contains(view, "▲") {
		t.Fatalf("the list is not scrolled (no ▲ shown):\n%s", view)
	}
	rows, cx := renderedMenuRows(t, b)
	if len(rows) == 0 {
		t.Fatal("no item rows rendered")
	}
	for y, idx := range rows {
		got, _ := updateBoard(t, b, tapMsg(cx, y))
		if got.actionMenu.cursor != idx {
			t.Errorf("tap on y=%d (item %q) moved the cursor to %d, want %d", y, b.actionMenu.items[idx].label, got.actionMenu.cursor, idx)
		}
	}
}

func TestActionMenuTouch_TapOutsideClosesAndRestoresHints(t *testing.T) {
	for _, fromDetail := range []bool{false, true} {
		b := newActionMenuBoard(t)
		b.mouseEnabled = true
		b = sendKey(t, b, tea.WindowSizeMsg{Width: 100, Height: 30})
		if fromDetail {
			b = sendKey(t, b, keyMsg("l"))
		}
		before := statusLine(b)
		b = openActionMenu(t, b)
		got, _ := updateBoard(t, b, tapMsg(0, 0))
		if got.mode != normalMode {
			t.Errorf("fromDetail=%v: mode = %d after an outside tap, want normalMode", fromDetail, got.mode)
		}
		if got.detailFocused != fromDetail {
			t.Errorf("fromDetail=%v: detailFocused = %v after close", fromDetail, got.detailFocused)
		}
		if after := statusLine(got); after != before {
			t.Errorf("fromDetail=%v: status bar = %q after close, want the pre-open %q", fromDetail, after, before)
		}
	}
}

func TestActionMenuTouch_OnlyALeftPressActs(t *testing.T) {
	b := newMenuTapBoard(t, 100, 30)
	rows, cx := renderedMenuRows(t, b)
	rowY := anyMenuRowY(rows)
	for _, msg := range []tea.MouseMsg{
		{X: cx, Y: rowY, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease},
		{X: cx, Y: rowY, Button: tea.MouseButtonRight, Action: tea.MouseActionPress},
		{X: 0, Y: 0, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease},
	} {
		got, _ := updateBoard(t, b, msg)
		if got.mode != actionMenuMode {
			t.Errorf("%+v changed mode to %d, want the menu to stay open", msg, got.mode)
		}
	}
}

func TestActionMenuTouch_IgnoredWithMouseDisabled(t *testing.T) {
	b := newMenuTapBoard(t, 100, 30)
	b.mouseEnabled = false
	got, _ := updateBoard(t, b, tapMsg(0, 0))
	if got.mode != actionMenuMode {
		t.Errorf("mode = %d, want the menu to stay open with mouse disabled", got.mode)
	}
}

func TestActionMenuTouch_ClicksInOtherModalsStillDoNothing(t *testing.T) {
	b := newActionMenuBoard(t)
	b.mouseEnabled = true
	b = sendKey(t, b, tea.WindowSizeMsg{Width: 100, Height: 30})
	b = sendKey(t, b, keyMsg("f"))
	if b.mode != filterMode {
		t.Fatalf("mode = %d after f, want filterMode", b.mode)
	}
	for _, p := range [][2]int{{0, 0}, {50, 15}, {50, 5}} {
		got, cmd := updateBoard(t, b, tapMsg(p[0], p[1]))
		if got.mode != filterMode || got.filterCursor != b.filterCursor || cmd != nil {
			t.Errorf("tap at %v in filter mode changed state: mode=%d cursor=%d cmd=%v", p, got.mode, got.filterCursor, cmd != nil)
		}
	}
}
