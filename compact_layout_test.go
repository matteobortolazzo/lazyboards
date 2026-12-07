package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
)

const wideGoldenPath = "testdata/wide_layout.golden"

// wideLayoutSnapshot renders the two-pane layout at the widths the compact
// threshold must never reach (80 and 100 columns), on the list screen and
// with the detail pane focused. The golden file was captured before the
// compact layout existed, so a diff here means the wide layout changed.
func wideLayoutSnapshot(t *testing.T) string {
	t.Helper()
	var sb strings.Builder
	for _, size := range []struct{ w, h int }{{100, 30}, {80, 24}} {
		b := newCompactTestBoard(t, size.w, size.h)
		sb.WriteString("=== list\n" + b.View() + "\n")
		b = sendKey(t, b, arrowMsg(tea.KeyRight))
		sb.WriteString("=== detail\n" + b.View() + "\n")
	}
	return sb.String()
}

func TestWideLayout_UnchangedFromGolden(t *testing.T) {
	want, err := os.ReadFile(wideGoldenPath)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if got := wideLayoutSnapshot(t); got != string(want) {
		t.Errorf("wide layout differs from %s (captured before the compact layout)", wideGoldenPath)
	}
}

// newCompactBoardWithColumns loads the given columns and sizes the board
// through a real WindowSizeMsg.
func newCompactBoardWithColumns(t *testing.T, cols []provider.Column, w, h int, mouse bool) Board {
	t.Helper()
	b := NewBoard(provider.NewFakeProvider(), nil, nil, nil, "", "", "", 0, 0, "Working", mouse, false, nil, nil, true)
	b = sendKey(t, b, boardFetchedMsg{board: provider.Board{Columns: cols}})
	return sendKey(t, b, tea.WindowSizeMsg{Width: w, Height: h})
}

func numberedCards(n int) []provider.Card {
	cards := make([]provider.Card, n)
	for i := range cards {
		cards[i] = provider.Card{Number: i + 1, Title: fmt.Sprintf("Task %d", i+1)}
	}
	return cards
}

func TestCompact_ThresholdBoundary(t *testing.T) {
	narrow := newCompactTestBoard(t, compactWidthThreshold-1, 24)
	for i, line := range viewLines(narrow) {
		if strings.ContainsAny(line, "╭│╮╰╯") {
			t.Errorf("width %d line %d has a border character: %q", narrow.Width, i, line)
		}
	}
	wide := newCompactTestBoard(t, compactWidthThreshold, 24)
	if !strings.Contains(viewLines(wide)[0], "╭") {
		t.Errorf("width %d should keep the two-pane layout, got top line %q", wide.Width, viewLines(wide)[0])
	}
}

func TestCompact_ShowsExactlyOnePane(t *testing.T) {
	b := newCompactTestBoard(t, 60, 24)
	list := strings.Join(viewLines(b), "\n")
	if !strings.Contains(list, "Setup CI") {
		t.Errorf("list screen is missing the card list:\n%s", list)
	}
	if strings.Contains(list, "assignees:") {
		t.Errorf("list screen shows the detail pane:\n%s", list)
	}

	b = sendKey(t, b, arrowMsg(tea.KeyRight))
	detail := strings.Join(viewLines(b), "\n")
	if !strings.Contains(detail, "assignees:") {
		t.Errorf("detail screen is missing the detail pane:\n%s", detail)
	}
	if strings.Contains(detail, "#2 Data model") {
		t.Errorf("detail screen still shows the card list:\n%s", detail)
	}
}

func TestCompact_NavigationRoundTrip(t *testing.T) {
	b := newCompactTestBoard(t, 44, 24)

	for _, back := range []tea.KeyMsg{arrowMsg(tea.KeyLeft), arrowMsg(tea.KeyEsc)} {
		b = sendKey(t, b, arrowMsg(tea.KeyRight))
		if !strings.Contains(strings.Join(viewLines(b), "\n"), "assignees:") {
			t.Fatalf("right did not show the detail screen")
		}
		b = sendKey(t, b, back)
		if strings.Contains(strings.Join(viewLines(b), "\n"), "assignees:") {
			t.Errorf("%v did not return to the list screen", back)
		}
	}

	b = sendKey(t, b, arrowMsg(tea.KeyRight))
	b = sendKey(t, b, arrowMsg(tea.KeyTab))
	out := strings.Join(viewLines(b), "\n")
	if b.ActiveTab != 1 {
		t.Errorf("tab from the detail screen: ActiveTab = %d, want 1", b.ActiveTab)
	}
	if strings.Contains(out, "assignees:") || !strings.Contains(out, b.Columns[1].Cards[0].Title) {
		t.Errorf("tab from the detail screen should show the new column's list:\n%s", out)
	}
}

func TestCompact_HeaderShowsActiveColumnCountAndPosition(t *testing.T) {
	b := newCompactTestBoard(t, 44, 24)
	header := viewLines(b)[0]
	for _, want := range []string{b.Columns[0].Title, fmt.Sprintf("(%d)", len(b.Columns[0].Cards)), fmt.Sprintf("1/%d", len(b.Columns))} {
		if !strings.Contains(header, want) {
			t.Errorf("header %q is missing %q", header, want)
		}
	}
	if !strings.HasPrefix(header, "<") || !strings.HasSuffix(strings.TrimRight(header, " "), ">") {
		t.Errorf("header %q should start with < and end with >", header)
	}

	b = sendKey(t, b, arrowMsg(tea.KeyTab))
	header = viewLines(b)[0]
	for _, want := range []string{b.Columns[1].Title, fmt.Sprintf("(%d)", len(b.Columns[1].Cards)), fmt.Sprintf("2/%d", len(b.Columns))} {
		if !strings.Contains(header, want) {
			t.Errorf("after tab, header %q is missing %q", header, want)
		}
	}
}

func TestCompact_HeaderUsesFilteredCountForFilterAndSearch(t *testing.T) {
	b := newCompactTestBoard(t, 44, 24)
	total := len(b.Columns[0].Cards)

	filtered := b
	setActiveFilter(&filtered, filterByLabel, "infra")
	want := fmt.Sprintf("(1/%d) ●", total)
	if header := viewLines(filtered)[0]; !strings.Contains(header, want) {
		t.Errorf("filter active: header %q is missing %q", header, want)
	}

	searching := sendKeys(t, b, "/", "d", "a", "t", "a")
	if header := viewLines(searching)[0]; !strings.Contains(header, want) {
		t.Errorf("search active: header %q is missing %q", header, want)
	}
}

func TestCompact_HeaderOfSingleColumnHasNoArrows(t *testing.T) {
	b := newCompactBoardWithColumns(t, []provider.Column{{Title: "Only", Cards: numberedCards(2)}}, 44, 24, false)
	header := viewLines(b)[0]
	if strings.ContainsAny(header, "<>") || strings.Contains(header, "1/1") {
		t.Errorf("single-column header %q should have no arrows or position", header)
	}
	if !strings.Contains(header, "Only") || !strings.Contains(header, "(2)") {
		t.Errorf("single-column header %q should show the title and count", header)
	}
}

func TestCompact_HeaderZonesAreOuterThirds(t *testing.T) {
	b := newCompactTestBoard(t, 44, 24)
	_, zones := b.compactHeader(b.Width)
	if zones.prev.start != 0 || zones.prev.width != b.Width/3 {
		t.Errorf("prev zone = %+v, want the first third", zones.prev)
	}
	if zones.next.start+zones.next.width != b.Width || zones.next.width != b.Width/3 {
		t.Errorf("next zone = %+v, want the last third", zones.next)
	}

	single := newCompactBoardWithColumns(t, []provider.Column{{Title: "Only"}}, 44, 24, false)
	if _, z := single.compactHeader(single.Width); z.prev.width != 0 || z.next.width != 0 {
		t.Errorf("single-column zones should be empty, got %+v", z)
	}
}

// TestCompact_FitsTerminal checks the width and height invariants with CJK
// and emoji titles, and that the header's truncation ladder keeps the first
// grapheme of the title instead of falling to a title-less rung.
func TestCompact_FitsTerminal(t *testing.T) {
	cjkCards := []provider.Card{
		{Number: 1, Title: "日本語のとても長いカード名です", Body: "本文 🚀🚀🚀 emoji body text that is long enough to wrap", Labels: []provider.Label{{Name: "ラベル"}}},
		{Number: 2, Title: "🚀🚀🚀 launch the long running thing"},
	}
	cols := []provider.Column{
		{Title: "進行中のとても長いカラム名", Cards: cjkCards},
		{Title: "🔥 Hot topics in the backlog", Cards: cjkCards},
	}
	sizes := []struct{ w, h int }{{44, 24}, {40, 12}, {20, 6}}
	screens := []struct {
		name string
		keys []tea.KeyMsg
	}{
		{"list", nil},
		{"detail", []tea.KeyMsg{arrowMsg(tea.KeyRight)}},
		{"search", []tea.KeyMsg{keyMsg("/")}},
	}
	for _, size := range sizes {
		for _, screen := range screens {
			t.Run(fmt.Sprintf("%dx%d/%s", size.w, size.h, screen.name), func(t *testing.T) {
				b := newCompactBoardWithColumns(t, cols, size.w, size.h, false)
				for _, k := range screen.keys {
					b = sendKey(t, b, k)
				}
				lines := viewLines(b)
				if len(lines) > size.h {
					t.Errorf("view has %d lines, want <= %d", len(lines), size.h)
				}
				for i, line := range lines {
					if w := lipgloss.Width(line); w > size.w {
						t.Errorf("line %d is %d cells wide, want <= %d: %q", i, w, size.w, line)
					}
				}
				if !strings.Contains(lines[0], "進") {
					t.Errorf("header %q lost the first grapheme of the column title", lines[0])
				}
			})
		}
	}
}

// TestCompact_LayoutDimensionsMatchRenderedBody pins the four layoutDimensions
// callers (clamp, detail scroll bound, mouse, view) to the geometry the
// renderer actually uses: header + body + status bar fill Height-1 rows (the
// last row is a blank guard), full width, no borders.
func TestCompact_LayoutDimensionsMatchRenderedBody(t *testing.T) {
	b := newCompactBoardWithColumns(t, []provider.Column{{Title: "Many", Cards: numberedCards(30)}}, 44, 12, false)
	panelHeight, left, right := b.layoutDimensions()
	rows := b.compactRows()
	if panelHeight != rows.bodyH || left != b.Width || right != b.Width {
		t.Errorf("layoutDimensions = (%d, %d, %d), want (%d, %d, %d)", panelHeight, left, right, rows.bodyH, b.Width, b.Width)
	}
	if got := len(viewLines(b)); got != rows.statusY+1 {
		t.Errorf("view has %d lines, want header+body+status = %d", got, rows.statusY+1)
	}
	if rows.headerY != 0 || rows.bodyY != 1 || rows.statusY != rows.bodyY+rows.bodyH || rows.barY != -1 {
		t.Errorf("unexpected row map %+v", rows)
	}
}

func TestCompact_CursorStaysVisibleWhileScrolling(t *testing.T) {
	cols := []provider.Column{{Title: "Many", Cards: numberedCards(30)}}
	b := newCompactBoardWithColumns(t, cols, 44, 12, false)
	for i := 0; i < len(cols[0].Cards)-1; i++ {
		b = sendKey(t, b, arrowMsg(tea.KeyDown))
		want := fmt.Sprintf("#%d ", b.Columns[0].Cursor+1)
		if !strings.Contains(strings.Join(viewLines(b), "\n"), want) {
			t.Fatalf("after %d presses the selected card %q is not in the view:\n%s", i+1, want, strings.Join(viewLines(b), "\n"))
		}
	}
}

func TestCompact_DetailScrollsToLastLineAndStops(t *testing.T) {
	var paras []string
	for i := 1; i <= 40; i++ {
		paras = append(paras, fmt.Sprintf("paragraph %d", i))
	}
	cols := []provider.Column{{Title: "Col", Cards: []provider.Card{{Number: 1, Title: "Long", Body: strings.Join(paras, "\n\n")}}}}
	b := newCompactBoardWithColumns(t, cols, 44, 12, false)
	b = sendKey(t, b, arrowMsg(tea.KeyRight))
	for i := 0; i < 200; i++ {
		b = sendKey(t, b, arrowMsg(tea.KeyDown))
	}
	if !strings.Contains(strings.Join(viewLines(b), "\n"), "paragraph 40") {
		t.Errorf("scrolling down never reached the last body line:\n%s", strings.Join(viewLines(b), "\n"))
	}
	atBottom := b.detailScrollOffset
	b = sendKey(t, b, arrowMsg(tea.KeyDown))
	if b.detailScrollOffset != atBottom {
		t.Errorf("scrolled past the bottom: offset %d -> %d", atBottom, b.detailScrollOffset)
	}
}

func TestCompact_ResizeBetweenLayoutsKeepsCursorAndScrollValid(t *testing.T) {
	cols := []provider.Column{{Title: "Many", Cards: numberedCards(30)}}
	b := newCompactBoardWithColumns(t, cols, 100, 30, false)
	for i := 0; i < 20; i++ {
		b = sendKey(t, b, arrowMsg(tea.KeyDown))
	}
	cursor := b.Columns[0].Cursor

	for _, size := range []struct{ w, h int }{{44, 12}, {100, 30}} {
		b = sendKey(t, b, tea.WindowSizeMsg{Width: size.w, Height: size.h})
		col := b.Columns[0]
		if col.Cursor != cursor {
			t.Errorf("%dx%d: cursor = %d, want %d", size.w, size.h, col.Cursor, cursor)
		}
		if col.ScrollOffset < 0 || col.ScrollOffset > col.Cursor {
			t.Errorf("%dx%d: scroll offset %d invalid for cursor %d", size.w, size.h, col.ScrollOffset, col.Cursor)
		}
		want := fmt.Sprintf("#%d ", cursor+1)
		if !strings.Contains(strings.Join(viewLines(b), "\n"), want) {
			t.Errorf("%dx%d: selected card %q not visible", size.w, size.h, want)
		}
	}
}

func TestCompact_SearchFromDetailShowsListAndKeepsDetailFocus(t *testing.T) {
	// board.search is not bound in the detail table by default, so bind it the
	// way a user would, through a real config.
	b := newDetailDelegationTestBoard(t, detailDelegationKeymapYAML)
	b = sendKey(t, b, tea.WindowSizeMsg{Width: 44, Height: 24})
	b = sendKey(t, b, arrowMsg(tea.KeyRight))
	b = sendKeys(t, b, "/", "d", "a")
	if b.mode != searchMode {
		t.Fatalf("mode = %v, want searchMode", b.mode)
	}
	if !b.detailFocused {
		t.Errorf("search from the detail screen must leave detailFocused true")
	}
	out := strings.Join(viewLines(b), "\n")
	if strings.Contains(out, "assignees:") {
		t.Errorf("search should show the list, not the detail pane:\n%s", out)
	}
	if !strings.Contains(out, "Data model") || !strings.Contains(out, "da") {
		t.Errorf("search view should show the input and its live results:\n%s", out)
	}
}

func TestCompact_CloseConfirmPromptFitsWidth(t *testing.T) {
	longTitle := strings.Repeat("very long title ", 10)
	cols := []provider.Column{{Title: "Col", Cards: []provider.Card{{Number: 7, Title: longTitle}}}}
	b := newCompactBoardWithColumns(t, cols, 44, 24, false)
	b = sendKey(t, b, keyMsg("x"))
	if b.mode != closeConfirmMode {
		t.Fatalf("mode = %v, want closeConfirmMode", b.mode)
	}
	lines := viewLines(b)
	found := false
	for _, line := range lines {
		if w := lipgloss.Width(line); w > b.Width {
			t.Errorf("line is %d cells wide, want <= %d: %q", w, b.Width, line)
		}
		if strings.Contains(line, "Close #7") {
			found = true
		}
	}
	if !found {
		t.Errorf("close-confirm prompt missing from the view:\n%s", strings.Join(lines, "\n"))
	}
}

func TestCompact_WheelFollowsVisibleScreen(t *testing.T) {
	var paras []string
	for i := 1; i <= 40; i++ {
		paras = append(paras, fmt.Sprintf("paragraph %d", i))
	}
	cols := []provider.Column{{Title: "Col", Cards: []provider.Card{
		{Number: 1, Title: "First", Body: strings.Join(paras, "\n\n")},
		{Number: 2, Title: "Second"},
	}}}
	wheel := func(x int, button tea.MouseButton) tea.MouseMsg {
		return tea.MouseMsg{X: x, Y: 5, Button: button, Action: tea.MouseActionPress}
	}

	b := newCompactBoardWithColumns(t, cols, 44, 12, true)
	b = sendKey(t, b, wheel(40, tea.MouseButtonWheelDown))
	if b.Columns[0].Cursor != 1 {
		t.Errorf("wheel on the list: cursor = %d, want 1 (x is irrelevant on a one-pane screen)", b.Columns[0].Cursor)
	}

	b = newCompactBoardWithColumns(t, cols, 44, 12, true)
	b = sendKey(t, b, arrowMsg(tea.KeyRight))
	b = sendKey(t, b, wheel(0, tea.MouseButtonWheelDown))
	if b.detailScrollOffset != 1 || b.Columns[0].Cursor != 0 {
		t.Errorf("wheel on the detail screen: scroll = %d cursor = %d, want 1 and 0", b.detailScrollOffset, b.Columns[0].Cursor)
	}
}

func TestCompact_LeftClickChangesNothing(t *testing.T) {
	b := newCompactTestBoard(t, 44, 24)
	b.mouseEnabled = true
	before := fmt.Sprintf("%d/%d/%v", b.ActiveTab, b.Columns[0].Cursor, b.detailFocused)
	for _, pos := range []struct{ x, y int }{{0, 0}, {43, 0}, {22, 0}, {5, 1}, {5, 3}, {5, 6}} {
		b = sendKey(t, b, tea.MouseMsg{X: pos.x, Y: pos.y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
		if after := fmt.Sprintf("%d/%d/%v", b.ActiveTab, b.Columns[b.ActiveTab].Cursor, b.detailFocused); after != before {
			t.Fatalf("click at %+v changed state %s -> %s", pos, before, after)
		}
	}
}
