package main

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
)

// tapMsg builds a left-button press at (x, y).
func tapMsg(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
}

// tapState summarizes the board state a tap or a key press can change.
func tapState(b Board) string {
	return fmt.Sprintf("tab=%d cursor=%d scroll=%d detail=%v mode=%v refreshing=%v",
		b.ActiveTab, b.Columns[b.ActiveTab].Cursor, b.Columns[b.ActiveTab].ScrollOffset,
		b.detailFocused, b.mode, b.refreshing)
}

// updateBoard sends msg through Update, returning the Board and the Cmd.
func updateBoard(t *testing.T, b Board, msg tea.Msg) (Board, tea.Cmd) {
	t.Helper()
	m, cmd := b.Update(msg)
	updated, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}
	return updated, cmd
}

// wrappingCards are cards whose titles wrap over several rows at 44 columns.
func wrappingCards(n int) []provider.Card {
	cards := make([]provider.Card, n)
	for i := range cards {
		label := "bug"
		if i%2 == 1 {
			label = "docs"
		}
		cards[i] = provider.Card{
			Number: i + 1,
			Title:  fmt.Sprintf("Card %d has a deliberately long title that wraps across several rows of a phone", i+1),
			Labels: []provider.Label{{Name: label}},
		}
	}
	return cards
}

func newTouchBoard(t *testing.T, cards []provider.Card, w, h int, mouse bool) Board {
	t.Helper()
	cols := []provider.Column{{Title: "Col A", Cards: cards}, {Title: "Col B", Cards: numberedCards(2)}, {Title: "Col C"}}
	return newCompactBoardWithColumns(t, cols, w, h, mouse)
}

// cardRowSpan is the rendered rows [first, last] of one card in the body.
type cardRowSpan struct{ number, first, last int }

// renderedCardRows reads the card rows off the rendered body: a card starts on
// the row carrying its "#N " prefix and runs to its last non-blank row before
// the next card's start (the blank separator rows of a tall terminal belong to
// no card); the last card runs to the last non-blank body row.
func renderedCardRows(b Board) []cardRowSpan {
	lines := viewLines(b)
	rows := b.compactRows()
	var spans []cardRowSpan
	lastContent := rows.bodyY
	for y := rows.bodyY; y < rows.bodyY+rows.bodyH && y < len(lines); y++ {
		line := lines[y]
		if mark := strings.TrimSpace(line); mark != "" && mark != "▼" {
			lastContent = y
		}
		var n int
		if _, err := fmt.Sscanf(line, "#%d ", &n); err == nil {
			if len(spans) > 0 {
				spans[len(spans)-1].last = y - 1
			}
			spans = append(spans, cardRowSpan{number: n, first: y})
		}
	}
	if len(spans) > 0 {
		spans[len(spans)-1].last = lastContent
	}
	// The blank separator rows between cards (tall terminals) belong to no card.
	for i := range spans {
		for spans[i].last > spans[i].first && strings.TrimSpace(lines[spans[i].last]) == "" {
			spans[i].last--
		}
	}
	return spans
}

func TestCompactTouch_HeaderThirdsSwitchColumnsOnBothScreens(t *testing.T) {
	cases := []struct {
		name string
		x    func(z headerZones, w int) int
		key  tea.KeyMsg
	}{
		{"prev first cell", func(z headerZones, _ int) int { return z.prev.start }, arrowMsg(tea.KeyShiftTab)},
		{"prev last cell", func(z headerZones, _ int) int { return z.prev.start + z.prev.width - 1 }, arrowMsg(tea.KeyShiftTab)},
		{"next first cell", func(z headerZones, _ int) int { return z.next.start }, arrowMsg(tea.KeyTab)},
		{"next last cell", func(z headerZones, _ int) int { return z.next.start + z.next.width - 1 }, arrowMsg(tea.KeyTab)},
	}
	for _, screen := range []string{"list", "detail"} {
		for _, tc := range cases {
			t.Run(screen+"/"+tc.name, func(t *testing.T) {
				b := newTouchBoard(t, wrappingCards(3), 44, 24, true)
				if screen == "detail" {
					b = sendKey(t, b, arrowMsg(tea.KeyRight))
				}
				_, zones := b.compactHeader(b.Width)
				tapped := sendKey(t, b, tapMsg(tc.x(zones, b.Width), b.compactRows().headerY))
				pressed := sendKey(t, b, tc.key)
				if tapState(tapped) != tapState(pressed) {
					t.Errorf("tap = %s, key press = %s", tapState(tapped), tapState(pressed))
				}
				if tapped.ActiveTab == b.ActiveTab {
					t.Errorf("tap did not switch column")
				}
			})
		}
	}
}

func TestCompactTouch_HeaderMiddleThirdIsInert(t *testing.T) {
	for _, screen := range []string{"list", "detail"} {
		b := newTouchBoard(t, wrappingCards(3), 44, 24, true)
		if screen == "detail" {
			b = sendKey(t, b, arrowMsg(tea.KeyRight))
		}
		_, zones := b.compactHeader(b.Width)
		for x := zones.prev.start + zones.prev.width; x < zones.next.start; x++ {
			if after := sendKey(t, b, tapMsg(x, b.compactRows().headerY)); tapState(after) != tapState(b) {
				t.Fatalf("%s: tap at x=%d changed %s -> %s", screen, x, tapState(b), tapState(after))
			}
		}
	}
}

func TestCompactTouch_TapOnAnyRowOfACardOpensThatCard(t *testing.T) {
	b := newTouchBoard(t, wrappingCards(4), 44, 24, true)
	spans := renderedCardRows(b)
	if len(spans) != 4 {
		t.Fatalf("rendered %d cards, want 4", len(spans))
	}
	multiLine := false
	for i, span := range spans {
		if span.last > span.first {
			multiLine = true
		}
		for y := span.first; y <= span.last; y++ {
			got := sendKey(t, b, tapMsg(7, y))
			if got.Columns[0].Cursor != i || !got.detailFocused || !got.compactShowsDetail() {
				t.Errorf("tap on row %d of card #%d: cursor=%d detail=%v, want cursor %d and the detail screen", y, span.number, got.Columns[0].Cursor, got.detailFocused, i)
			}
		}
	}
	if !multiLine {
		t.Fatal("fixture has no multi-line card, so the per-row walk proved nothing")
	}
}

func TestCompactTouch_InertRowsChangeNothing(t *testing.T) {
	b := newTouchBoard(t, wrappingCards(2), 44, 24, true)
	rows := b.compactRows()
	spans := renderedCardRows(b)
	below := spans[len(spans)-1].last + 1
	if below >= rows.bodyY+rows.bodyH {
		t.Fatalf("no empty body row below the last card")
	}
	for _, y := range []int{below, rows.bodyY + rows.bodyH - 1, rows.statusY, b.Height - 1} {
		if after := sendKey(t, b, tapMsg(5, y)); tapState(after) != tapState(b) {
			t.Errorf("tap on row %d changed %s -> %s", y, tapState(b), tapState(after))
		}
	}

	d := sendKey(t, b, arrowMsg(tea.KeyRight))
	for y := rows.bodyY; y < rows.bodyY+rows.bodyH; y++ {
		if after := sendKey(t, d, tapMsg(5, y)); tapState(after) != tapState(d) {
			t.Fatalf("tap on detail body row %d changed %s -> %s", y, tapState(d), tapState(after))
		}
	}
}

func TestCompactTouch_TapOnScrolledListHitsTheRightCard(t *testing.T) {
	b := newTouchBoard(t, wrappingCards(30), 44, 24, true)
	for i := 0; i < 15; i++ {
		b = sendKey(t, b, arrowMsg(tea.KeyDown))
	}
	lines := viewLines(b)
	rows := b.compactRows()
	if b.Columns[0].ScrollOffset == 0 || strings.TrimSpace(lines[rows.bodyY]) != "▲" {
		t.Fatalf("list not scrolled (offset %d, first body row %q)", b.Columns[0].ScrollOffset, lines[rows.bodyY])
	}
	for _, span := range renderedCardRows(b) {
		for _, y := range []int{span.first, span.last} {
			got := sendKey(t, b, tapMsg(3, y))
			if got.Columns[0].Cursor != span.number-1 {
				t.Errorf("tap on row %d (card #%d): cursor = %d, want %d", y, span.number, got.Columns[0].Cursor, span.number-1)
			}
		}
	}
}

// TestCompactTouch_EveryRowAtEveryScrollPositionMatchesTheRender sweeps every
// body row at every scroll position: a row inside a rendered card opens that
// card, and every other row (the indicators, spare rows) is inert.
func TestCompactTouch_EveryRowAtEveryScrollPositionMatchesTheRender(t *testing.T) {
	for height := compactBarMinHeight; height <= 22; height++ {
		sweepEveryRow(t, newTouchBoard(t, wrappingCards(30), 44, height, true))
	}
}

func sweepEveryRow(t *testing.T, b Board) {
	t.Helper()
	sawDown := false
	for pos := 0; pos < 30; pos++ {
		spans := renderedCardRows(b)
		rows := b.compactRows()
		for y := rows.bodyY; y < rows.bodyY+rows.bodyH; y++ {
			want := -1
			for _, s := range spans {
				if y >= s.first && y <= s.last {
					want = s.number - 1
				}
			}
			got := sendKey(t, b, tapMsg(3, y))
			switch {
			case want < 0 && tapState(got) != tapState(b):
				t.Fatalf("height %d cursor %d: tap on non-card row %d changed %s -> %s", b.Height, pos, y, tapState(b), tapState(got))
			case want >= 0 && (got.Columns[0].Cursor != want || !got.detailFocused):
				t.Fatalf("height %d cursor %d: tap on row %d: cursor = %d, want %d", b.Height, pos, y, got.Columns[0].Cursor, want)
			}
		}
		for _, line := range viewLines(b)[rows.bodyY : rows.bodyY+rows.bodyH] {
			sawDown = sawDown || strings.TrimSpace(line) == "▼"
		}
		b = sendKey(t, b, arrowMsg(tea.KeyDown))
	}
	if !sawDown {
		t.Fatalf("height %d: the sweep never showed a down indicator", b.Height)
	}
}

func TestCompactTouch_TapWithFilterSelectsFromFilteredList(t *testing.T) {
	b := newTouchBoard(t, wrappingCards(6), 44, 24, true)
	setActiveFilters(&b, filterSelection{itemType: filterByLabel, value: "docs"})
	spans := renderedCardRows(b)
	if len(spans) != 3 {
		t.Fatalf("filtered view shows %d cards, want the 3 'docs' cards", len(spans))
	}
	got := sendKey(t, b, tapMsg(3, spans[1].first))
	if card := got.selectedCard(); card.Number != spans[1].number {
		t.Errorf("selected card #%d, want the tapped #%d", card.Number, spans[1].number)
	}
}

// barLine returns the rendered action bar row.
func barLine(b Board) string {
	return viewLines(b)[b.compactRows().barY]
}

// keyMsgFor builds the key press for a registry key name.
func keyMsgFor(key string) tea.KeyMsg {
	switch key {
	case "enter":
		return arrowMsg(tea.KeyEnter)
	case "left":
		return arrowMsg(tea.KeyLeft)
	case "esc":
		return arrowMsg(tea.KeyEsc)
	}
	return keyMsg(key)
}

// pressedKeyFor finds the key the active table binds to id, detail table first
// on the detail screen (the bar's own lookup order).
func pressedKeyFor(t *testing.T, b Board, id keymap.CommandID) tea.KeyMsg {
	t.Helper()
	modes := []keymap.Mode{keymap.ModeNormal}
	if b.compactShowsDetail() {
		modes = []keymap.Mode{keymap.ModeDetail, keymap.ModeNormal}
	}
	for _, mode := range modes {
		for _, key := range commandHintKeys(b.keys.Entries(mode, b.activeColumnTitle()), id) {
			return keyMsgFor(key)
		}
	}
	t.Fatalf("command %s is not bound", id)
	return tea.KeyMsg{}
}

func TestCompactTouch_EveryBarButtonDispatchesLikeItsKey(t *testing.T) {
	for _, screen := range []string{"list", "detail"} {
		t.Run(screen, func(t *testing.T) {
			b := newTouchBoard(t, wrappingCards(3), 44, shortBarHeight, true)
			specs := compactListBarSpecs
			if screen == "detail" {
				b = sendKey(t, b, arrowMsg(tea.KeyRight))
				specs = compactDetailBarSpecs
			}
			line, zones := b.compactActionBar(b.Width)
			if len(zones) != len(specs) {
				t.Fatalf("%d buttons for %d specs; a default board binds every one", len(zones), len(specs))
			}
			rendered := barLine(b)
			if strings.TrimSpace(rendered) != strings.TrimSpace(ansi.Strip(line)) {
				t.Errorf("zones come from a different render than the view: %q vs %q", rendered, line)
			}
			for i, z := range zones {
				text := string([]rune(rendered)[z.start : z.start+z.width])
				if text != "["+specs[i].desc+"]" {
					t.Errorf("zone %d covers %q, want the whole [%s] button including brackets", i, text, specs[i].desc)
				}
				pressedModel, pressedCmd := updateBoard(t, b, pressedKeyFor(t, b, z.binding.Command))
				for _, x := range []int{z.start, z.start + z.width - 1} {
					tapped, cmd := updateBoard(t, b, tapMsg(x, b.compactRows().barY))
					if tapState(tapped) != tapState(pressedModel) || (cmd == nil) != (pressedCmd == nil) {
						t.Errorf("%s button at x=%d: tap = %s (cmd %v), key = %s (cmd %v)", specs[i].desc, x, tapState(tapped), cmd != nil, tapState(pressedModel), pressedCmd != nil)
					}
				}
				if i+1 < len(zones) {
					gap := z.start + z.width
					if tapped := sendKey(t, b, tapMsg(gap, b.compactRows().barY)); tapState(tapped) != tapState(b) {
						t.Errorf("tap in the gap at x=%d changed %s -> %s", gap, tapState(b), tapState(tapped))
					}
				}
			}
		})
	}
}

func TestCompactTouch_UnboundCommandRemovesItsButtonAndShiftsZones(t *testing.T) {
	b := newKeymapConfigLoadedTestBoard(t, "keymaps:\n  normal:\n    f: ~\n")
	b.mouseEnabled = true
	b = sendKey(t, b, tea.WindowSizeMsg{Width: 44, Height: shortBarHeight})
	_, zones := b.compactActionBar(b.Width)
	var descs []string
	for _, z := range zones {
		descs = append(descs, string([]rune(barLine(b))[z.start:z.start+z.width]))
	}
	if strings.Contains(strings.Join(descs, " "), "Filter") {
		t.Fatalf("Filter button still rendered with board.filter unbound: %v", descs)
	}
	var refresh barZone
	for i, d := range descs {
		if d == "[Refresh]" {
			refresh = zones[i]
		}
	}
	if refresh.width == 0 {
		t.Fatalf("Refresh button missing: %v", descs)
	}
	got := sendKey(t, b, tapMsg(refresh.start, b.compactRows().barY))
	if !got.refreshing {
		t.Errorf("tapping the shifted Refresh zone did not refresh")
	}
}

func TestCompactTouch_NarrowBarDropsWholeButtonsFromTheRight(t *testing.T) {
	b := newTouchBoard(t, wrappingCards(3), 30, shortBarHeight, true)
	line, zones := b.compactActionBar(b.Width)
	if len(zones) == 0 || len(zones) >= len(compactListBarSpecs) {
		t.Fatalf("%d buttons at width 30, want some but not all of %d", len(zones), len(compactListBarSpecs))
	}
	if w := lipgloss.Width(line); w > b.Width {
		t.Errorf("bar is %d cells wide, want <= %d", w, b.Width)
	}
	for i, z := range zones {
		text := string([]rune(barLine(b))[z.start : z.start+z.width])
		if text != "["+compactListBarSpecs[i].desc+"]" {
			t.Errorf("button %d = %q, want the whole [%s] (a prefix of the spec order)", i, text, compactListBarSpecs[i].desc)
		}
	}
}

func TestCompactTouch_BarVisibility(t *testing.T) {
	cases := []struct {
		name  string
		w, h  int
		mouse bool
		want  bool
	}{
		{"compact with mouse", 44, shortBarHeight, true, true},
		{"minimum height", 44, compactBarMinHeight, true, true},
		{"one row too short", 44, compactBarMinHeight - 1, true, false},
		{"mouse disabled", 44, shortBarHeight, false, false},
		{"wide layout", 100, 30, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newTouchBoard(t, wrappingCards(3), tc.w, tc.h, tc.mouse)
			if got := strings.Contains(strings.Join(viewLines(b), "\n"), "[Menu]"); got != tc.want {
				t.Errorf("bar rendered = %v, want %v", got, tc.want)
			}
			if got := b.compactRows().barY >= 0; tc.w < compactWidthThreshold && got != tc.want {
				t.Errorf("barY = %d, want hidden = %v", b.compactRows().barY, !tc.want)
			}
		})
	}
}

func TestCompactTouch_BarCostsExactlyOneBodyRowAndKeepsCursorVisible(t *testing.T) {
	without := newTouchBoard(t, wrappingCards(30), 44, shortBarHeight, false)
	with := newTouchBoard(t, wrappingCards(30), 44, shortBarHeight, true)
	if with.compactRows().bodyH != without.compactRows().bodyH-1 {
		t.Errorf("bodyH with bar = %d, without = %d, want exactly one row less", with.compactRows().bodyH, without.compactRows().bodyH)
	}
	if got := len(viewLines(with)); got > with.Height {
		t.Errorf("view has %d lines, want <= %d", got, with.Height)
	}
	for i := 0; i < 29; i++ {
		with = sendKey(t, with, arrowMsg(tea.KeyDown))
		if want := fmt.Sprintf("#%d ", with.Columns[0].Cursor+1); !strings.Contains(strings.Join(viewLines(with), "\n"), want) {
			t.Fatalf("selected card %q scrolled out of view after %d presses", want, i+1)
		}
	}
}

func TestCompactTouch_BarIsBlankOutsideNormalMode(t *testing.T) {
	b := newTouchBoard(t, wrappingCards(3), 44, shortBarHeight, true)
	b = sendKey(t, b, keyMsg("/"))
	if _, zones := b.compactActionBar(b.Width); len(zones) != 0 {
		t.Errorf("search mode still exposes %d tap zones", len(zones))
	}
	if strings.TrimSpace(barLine(b)) != "" {
		t.Errorf("search mode renders buttons that taps would ignore: %q", barLine(b))
	}
	if got, want := len(viewLines(b)), b.compactRows().barY+1; got != want {
		t.Errorf("view has %d lines in search mode, want the bar row reserved (%d)", got, want)
	}
}
