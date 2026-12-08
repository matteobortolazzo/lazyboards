package main

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/cenciwatch"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
	"github.com/muesli/termenv"
)

func TestView_TabBarShowsAllTabNames(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40
	view := b.View()
	for _, title := range expectedColumnTitles {
		if !strings.Contains(view, title) {
			t.Errorf("View() does not contain tab name %q", title)
		}
	}
}

func TestView_ContainsActiveTabCardData(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40
	view := b.View()
	// Only the active tab's cards should appear in the view
	activeCol := b.Columns[b.ActiveTab]
	for _, card := range activeCol.Cards {
		if !strings.Contains(view, card.Title) {
			t.Errorf("View() does not contain active tab card title %q", card.Title)
		}
	}
}

func TestView_OnlyActiveTabCardsVisible(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40

	// Switch to tab 1 (Refined)
	b = sendKey(t, b, arrowMsg(tea.KeyTab))
	view := b.View()

	// Cards from tab 0 (New) should NOT be visible
	for _, card := range b.Columns[0].Cards {
		if strings.Contains(view, card.Title) {
			// Only fail if this card title doesn't also appear in the active tab
			found := false
			for _, activeCard := range b.Columns[b.ActiveTab].Cards {
				if activeCard.Title == card.Title {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("View() contains card title %q from inactive tab", card.Title)
			}
		}
	}
}

func TestView_ContainsHelpBar(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40
	view := b.View()

	// Status bar should show only the "New" hint in normalMode.
	// Keys and descriptions are styled separately, so check each part individually.
	expectedKeys := []string{"n"}
	expectedDescs := []string{"New"}
	for i, key := range expectedKeys {
		if !strings.Contains(view, key) {
			t.Errorf("View() does not contain status bar key %q", key)
		}
		if !strings.Contains(view, expectedDescs[i]) {
			t.Errorf("View() does not contain status bar desc %q", expectedDescs[i])
		}
	}

	// Column, Quit, Config, and Refresh hints must NOT appear in the status bar.
	statusBarView := b.statusBar.View(200, 0, 0)
	for _, absent := range []string{"Column", "Quit", "Config", "Refresh"} {
		if strings.Contains(statusBarView, absent) {
			t.Errorf("statusBar.View(, 0, 0) should NOT contain %q, but it does", absent)
		}
	}
}

func TestView_IsNotEmpty(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40
	view := b.View()
	if strings.TrimSpace(view) == "" {
		t.Error("View() returned empty string, want rendered board content")
	}
}

func TestView_LeavesBottomRowFreeForOuterBorderVisibility(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40

	view := b.View()
	lines := strings.Split(view, "\n")

	if got, want := len(lines), b.Height-1; got != want {
		t.Fatalf("View() rendered %d lines, want %d so the terminal bottom row stays free", got, want)
	}
	lastLine := lines[len(lines)-1]
	if lipgloss.Width(lastLine) != b.Width {
		t.Fatalf("bottom border width = %d, want %d", lipgloss.Width(lastLine), b.Width)
	}
	if !strings.Contains(lastLine, "\u2570") || !strings.Contains(lastLine, "\u256f") {
		t.Fatalf("last rendered line should be the outer bottom border, got %q", lastLine)
	}
}

func TestView_NoScrollIndicators_WhenAllCardsFit(t *testing.T) {
	cardCount := 3
	height := cardCount + 6 + 10 // plenty of room
	b := newBoardWithCards(t, cardCount, height)

	view := b.View()
	if strings.Contains(view, "\u25b2") {
		t.Error("View should not contain up arrow indicator when all cards fit")
	}
	if strings.Contains(view, "\u25bc") {
		t.Error("View should not contain down arrow indicator when all cards fit")
	}
}

func TestView_DownIndicator_WhenCardsBelow(t *testing.T) {
	cardCount := 30
	height := 15 // panelHeight = 9, far fewer than 30 cards
	b := newBoardWithCards(t, cardCount, height)

	// ScrollOffset starts at 0, so there are cards below.
	view := b.View()
	if !strings.Contains(view, "\u25bc") {
		t.Error("View should contain down arrow indicator when more cards are below the viewport")
	}
	if strings.Contains(view, "\u25b2") {
		t.Error("View should not contain up arrow indicator when at the top")
	}
}

func TestView_UpIndicator_WhenCardsAbove(t *testing.T) {
	cardCount := 30
	height := 15
	b := newBoardWithCards(t, cardCount, height)

	// Scroll all the way down.
	for i := 0; i < cardCount-1; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}

	view := b.View()
	if !strings.Contains(view, "\u25b2") {
		t.Error("View should contain up arrow indicator when cards are above the viewport")
	}
}

func TestView_BothIndicators_WhenMiddle(t *testing.T) {
	cardCount := 30
	height := 15
	b := newBoardWithCards(t, cardCount, height)

	// Navigate to somewhere in the middle.
	panelHeight := height - 6
	for i := 0; i < panelHeight+2; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}

	view := b.View()
	if !strings.Contains(view, "\u25b2") {
		t.Error("View should contain up arrow indicator when scrolled to middle")
	}
	if !strings.Contains(view, "\u25bc") {
		t.Error("View should contain down arrow indicator when scrolled to middle")
	}
}

func TestView_WrapsLongTitle(t *testing.T) {
	longTitle := "This is a very long title that should definitely be wrapped in the card list panel"
	board := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: longTitle, Labels: []provider.Label{{Name: "test"}}},
	}, 80, 30)

	view := board.View()

	// The full long title text should appear in the view (wrapped, not truncated).
	// Check that all words from the title are present somewhere in the view.
	for _, word := range strings.Fields(longTitle) {
		if !strings.Contains(view, word) {
			t.Errorf("View should contain word %q from the long title, but it does not", word)
		}
	}

	// There should be no truncation marker.
	if strings.Contains(view, "...") {
		t.Error("View should NOT contain '...' — titles should be wrapped, not truncated")
	}
}

func TestView_WrappedTitles_SelectedCardAllLinesStyled(t *testing.T) {
	longTitle := "This is a card title that is long enough to require wrapping across lines"
	board := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: longTitle, Labels: []provider.Label{{Name: "test"}}},
		{Number: 2, Title: "Short", Labels: []provider.Label{{Name: "test"}}},
	}, 80, 30)

	view := board.View()

	// All words from the wrapped title of the selected card should appear in the view.
	for _, word := range strings.Fields(longTitle) {
		if !strings.Contains(view, word) {
			t.Errorf("View should contain word %q from the selected card's wrapped title", word)
		}
	}
}

func TestView_WrappedTitles_PartialCardHidden(t *testing.T) {
	// Create a board where cards have titles long enough to wrap.
	// With limited height, the last card that would only partially fit should be hidden.
	board := newBoardWithGeneratedCards(t, 10,
		"Card %d with a very long title that wraps to take more vertical space", 60, 15)

	view := board.View()

	// With wrapping enabled and limited height, not all 10 cards should be fully visible.
	// Count how many card numbers appear in the view.
	visibleCount := 0
	for i := 0; i < 10; i++ {
		marker := fmt.Sprintf("#%d ", i+1)
		if strings.Contains(view, marker) {
			visibleCount++
		}
	}

	if visibleCount >= 10 {
		t.Errorf("expected fewer than 10 cards visible with wrapped titles in limited height, got %d", visibleCount)
	}
}

func TestView_BorderTitleShowsNumberPrefixes(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40
	view := b.View()

	// The view should contain number prefixes like "[1]" and "[2]" for column tab names.
	for i := range b.Columns {
		prefix := fmt.Sprintf("[%d]", i+1)
		if !strings.Contains(view, prefix) {
			t.Errorf("View() does not contain number prefix %q for column %d", prefix, i)
		}
	}
}

func TestBuildBorderTitle_WideTerm_ShowsFullTitles(t *testing.T) {
	columns := []Column{
		{Title: "New"},
		{Title: "Refined"},
		{Title: "Implementing"},
		{Title: "Implemented"},
	}
	title := buildBorderTitle(columns, 0, 120)
	titleWidth := lipgloss.Width(title)

	// All full column titles should appear.
	for _, col := range columns {
		if !strings.Contains(title, col.Title) {
			t.Errorf("buildBorderTitle() missing full title %q at width 120", col.Title)
		}
	}

	// Total rendered width must not exceed the requested width.
	if titleWidth > 120 {
		t.Errorf("buildBorderTitle() width = %d, want <= 120", titleWidth)
	}
}

// TestBuildBorderTitle_NewlineInColumnTitle_RendersOneRowWithSuffix covers
// the border/tab title render path for an embedded newline in col.Title
// (#500): col.Title comes from the repo-local, untrusted .lazyboards.yml
// config, so a malicious column name must not spill the tab border onto
// multiple physical lines.
func TestBuildBorderTitle_NewlineInColumnTitle_RendersOneRowWithSuffix(t *testing.T) {
	columns := []Column{
		{Title: "line one\nline two"},
	}
	title := buildBorderTitle(columns, 0, 120)
	assertOneRow(t, title, "line one", "line two")
}

func TestBuildBorderTitle_NarrowTerm_TruncatesTitles(t *testing.T) {
	columns := []Column{
		{Title: "New"},
		{Title: "Refined"},
		{Title: "Implementing"},
		{Title: "Implemented"},
	}
	// Width too narrow for all full titles but enough for truncated ones.
	// Full labels with card counts: "[1] New (0) ─ [2] Refined (0) ─ [3] Implementing (0) ─ [4] Implemented (0)"
	// That's ~74 chars of labels alone, plus prefix/suffix/fill.
	// At width 56, titles must be truncated.
	title := buildBorderTitle(columns, 0, 56)
	titleWidth := lipgloss.Width(title)

	// Total rendered width must not exceed the requested width.
	if titleWidth > 56 {
		t.Errorf("buildBorderTitle() width = %d, want <= 56", titleWidth)
	}

	// Number prefixes should still be present.
	for i := range columns {
		prefix := fmt.Sprintf("[%d]", i+1)
		if !strings.Contains(title, prefix) {
			t.Errorf("buildBorderTitle() missing number prefix %q at narrow width", prefix)
		}
	}
}

func TestBuildBorderTitle_VeryNarrowTerm_FallsBackToNumbersOnly(t *testing.T) {
	columns := []Column{
		{Title: "New"},
		{Title: "Refined"},
		{Title: "Implementing"},
		{Title: "Implemented"},
	}
	// Use a width where numbers-only fits but truncated titles do not.
	// Numbers-only with card counts: "[1] (0) ─ [2] (0) ─ [3] (0) ─ [4] (0)" + prefix (3) + suffix (1) + fill (2) ~ 44.
	// So width 45 should trigger numbers-only mode.
	title := buildBorderTitle(columns, 0, 45)
	titleWidth := lipgloss.Width(title)

	// Total rendered width must not exceed the requested width.
	if titleWidth > 45 {
		t.Errorf("buildBorderTitle() width = %d, want <= 45", titleWidth)
	}

	// Number prefixes should still be present in numbers-only mode.
	for i := range columns {
		prefix := fmt.Sprintf("[%d]", i+1)
		if !strings.Contains(title, prefix) {
			t.Errorf("buildBorderTitle() missing number prefix %q at narrow width", prefix)
		}
	}
}

func TestBuildBorderTitle_ExtremelyNarrowTerm_StillFitsWidth(t *testing.T) {
	columns := []Column{
		{Title: "New"},
		{Title: "Refined"},
		{Title: "Implementing"},
		{Title: "Implemented"},
	}
	// At width 15, even numbers-only can't fit. Should degrade gracefully.
	title := buildBorderTitle(columns, 0, 15)
	titleWidth := lipgloss.Width(title)

	if titleWidth > 15 {
		t.Errorf("buildBorderTitle() width = %d, want <= 15", titleWidth)
	}
}

func TestBuildBorderTitle_AlwaysWithinTotalWidth(t *testing.T) {
	columns := []Column{
		{Title: "New"},
		{Title: "Refined"},
		{Title: "Implementing"},
		{Title: "Implemented"},
	}
	// Test a range of widths to ensure the border title never exceeds totalWidth.
	for width := 15; width <= 150; width++ {
		title := buildBorderTitle(columns, 0, width)
		titleWidth := lipgloss.Width(title)
		if titleWidth > width {
			t.Errorf("buildBorderTitle() at totalWidth=%d: rendered width = %d, exceeds limit", width, titleWidth)
		}
	}
}

// TestBuildBorderTitle_WideCharTitles_TruncatesInsteadOfNumbersOnly is the
// primary red test for #501: at a width where CJK/emoji titles must be
// truncated (rung 2), today's len([]rune(...)) prefix/suffix math
// under-truncates and the resulting label set still overflows, so the ladder
// falls through to rung 3 (numbers-only) and drops every title. A "rendered
// width never exceeds totalWidth" assertion alone cannot distinguish rung 2
// from rung 3 (see the secondary guard test below) -- this test asserts the
// *rung reached* by checking each title's leading grapheme survived.
func TestBuildBorderTitle_WideCharTitles_TruncatesInsteadOfNumbersOnly(t *testing.T) {
	columns := []Column{
		{Title: "新規タスク"},
		{Title: "実装中のもの"},
		{Title: "🚀 リリース"},
		{Title: "完了済み"},
	}
	const totalWidth = 70
	title := buildBorderTitle(columns, 0, totalWidth)
	titleWidth := lipgloss.Width(title)

	if titleWidth > totalWidth {
		t.Errorf("buildBorderTitle() width = %d, want <= %d", titleWidth, totalWidth)
	}

	leadingGraphemes := []string{"新", "実", "🚀", "完"}
	for i, g := range leadingGraphemes {
		if !strings.Contains(title, g) {
			t.Errorf("buildBorderTitle() missing leading grapheme %q for column %d %q at width %d (fell back to numbers-only rung instead of truncating): got %q", g, i, columns[i].Title, totalWidth, title)
		}
	}

	if !strings.Contains(title, "…") {
		t.Errorf("buildBorderTitle() at width %d does not contain an ellipsis; expected truncated titles, got %q", totalWidth, title)
	}
}

// TestBuildBorderTitle_SanitizesColumnTitles asserts AC-1: buildBorderTitle
// sanitizes each col.Title in both title-bearing rungs (full and truncated)
// before rendering, mirroring sanitizeSingleLine's contract.
func TestBuildBorderTitle_SanitizesColumnTitles(t *testing.T) {
	type widthCase struct {
		name  string
		width int
	}
	widths := []widthCase{
		{"rung1_full", 160},
		{"rung2_truncated", 135},
	}

	cases := []struct {
		name  string
		title string
		check func(t *testing.T, title string)
	}{
		{
			name:  "embedded newline",
			title: "Alpha\nBeta",
			check: func(t *testing.T, title string) {
				if strings.Contains(title, "\n") {
					t.Errorf("buildBorderTitle() title contains raw newline: %q", title)
				}
				if !strings.Contains(title, "Alpha Beta") {
					t.Errorf("buildBorderTitle() expected flattened %q, got %q", "Alpha Beta", title)
				}
			},
		},
		{
			name:  "ANSI SGR",
			title: "\x1b[31mNew",
			check: func(t *testing.T, title string) {
				if strings.Contains(title, "\x1b[31m") {
					t.Errorf("buildBorderTitle() title contains raw ANSI escape: %q", title)
				}
				if !strings.Contains(title, "New") {
					t.Errorf("buildBorderTitle() expected visible text %q to survive, got %q", "New", title)
				}
			},
		},
		{
			name:  "bidi override",
			title: "New\u202eEVIL",
			check: func(t *testing.T, title string) {
				if strings.ContainsRune(title, '\u202e') {
					t.Errorf("buildBorderTitle() title contains bidi override rune: %q", title)
				}
			},
		},
		{
			name:  "bare C1 byte",
			title: "New\u0090X",
			check: func(t *testing.T, title string) {
				if strings.ContainsRune(title, '\u0090') {
					t.Errorf("buildBorderTitle() title contains bare C1 byte: %q", title)
				}
			},
		},
		{
			name:  "sanitizes to empty",
			title: "\n\t \x1b[31m",
			check: func(t *testing.T, title string) {
				if strings.ContainsAny(title, "\n\t") {
					t.Errorf("buildBorderTitle() title contains raw control bytes: %q", title)
				}
				if strings.Contains(title, "\x1b[31m") {
					t.Errorf("buildBorderTitle() title contains raw ANSI escape: %q", title)
				}
				// Q4: spacing around an empty-sanitized title is explicitly
				// out of scope -- do not assert it here.
			},
		},
	}

	for _, wc := range widths {
		for _, c := range cases {
			t.Run(wc.name+"/"+c.name, func(t *testing.T) {
				// Fixed comparison titles are long (~30 chars) so that, combined
				// with rung2_truncated's width, the uniform per-label budget
				// split genuinely forces truncation on every column for every
				// case in this table -- including the shortest ("sanitizes to
				// empty") -- while still leaving a generous (~22-cell) budget
				// per label, comfortably larger than any title0 case here
				// (10 cells for "Alpha Beta" at most) so title0 itself always
				// survives truncation intact.
				columns := []Column{
					{Title: c.title},
					{Title: "Refined Items Awaiting Triage"},
					{Title: "Implementing Long Feature Work"},
					{Title: "Implemented And Fully Verified"},
				}
				title := buildBorderTitle(columns, 0, wc.width)
				titleWidth := lipgloss.Width(title)
				if titleWidth > wc.width {
					t.Errorf("buildBorderTitle() width = %d, want <= %d", titleWidth, wc.width)
				}
				c.check(t, title)
			})
		}
	}
}

// TestBuildBorderTitle_WideCharTitles_AlwaysWithinTotalWidth is a secondary,
// non-vacuous regression guard: it sweeps a wide range of widths and asserts
// the rendered title never exceeds totalWidth. This passes today (the
// existing rung-4 "drop labels entirely" guard already prevents overflow) --
// it exists to catch a future change that removes that guard, not to detect
// the rung-degradation bug (see the primary test above, which does).
func TestBuildBorderTitle_WideCharTitles_AlwaysWithinTotalWidth(t *testing.T) {
	columns := []Column{
		{Title: "新規タスク"},
		{Title: "実装中のもの"},
		{Title: "🚀 リリース"},
		{Title: "完了済み"},
	}
	for width := 15; width <= 150; width++ {
		title := buildBorderTitle(columns, 0, width)
		titleWidth := lipgloss.Width(title)
		if titleWidth > width {
			t.Errorf("buildBorderTitle() at totalWidth=%d: rendered width = %d, exceeds limit", width, titleWidth)
		}
	}
}

func TestBuildBorderTitle_WideTerm_ShowsCardCounts(t *testing.T) {
	columns := []Column{
		{Title: "New", Cards: []Card{{Number: 1, Title: "A"}, {Number: 2, Title: "B"}, {Number: 3, Title: "C"}}},
		{Title: "Refined", Cards: []Card{{Number: 4, Title: "D"}, {Number: 5, Title: "E"}, {Number: 6, Title: "F"}, {Number: 7, Title: "G"}}},
		{Title: "Implementing", Cards: []Card{{Number: 8, Title: "H"}, {Number: 9, Title: "I"}, {Number: 10, Title: "J"}, {Number: 11, Title: "K"}, {Number: 12, Title: "L"}}},
		{Title: "Implemented", Cards: []Card{{Number: 13, Title: "M"}, {Number: 14, Title: "N"}, {Number: 15, Title: "O"}, {Number: 16, Title: "P"}}},
	}

	title := buildBorderTitle(columns, 0, 120)

	expectedCounts := []struct {
		colTitle string
		count    string
	}{
		{"New", "(3)"},
		{"Refined", "(4)"},
		{"Implementing", "(5)"},
		{"Implemented", "(4)"},
	}
	for _, ec := range expectedCounts {
		if !strings.Contains(title, ec.count) {
			t.Errorf("buildBorderTitle() missing card count %s for column %q", ec.count, ec.colTitle)
		}
	}
}

func TestBuildBorderTitle_NumbersOnly_ShowsCardCounts(t *testing.T) {
	columns := []Column{
		{Title: "New", Cards: []Card{{Number: 1, Title: "A"}, {Number: 2, Title: "B"}, {Number: 3, Title: "C"}}},
		{Title: "Refined", Cards: []Card{{Number: 4, Title: "D"}, {Number: 5, Title: "E"}, {Number: 6, Title: "F"}, {Number: 7, Title: "G"}}},
		{Title: "Implementing", Cards: []Card{{Number: 8, Title: "H"}, {Number: 9, Title: "I"}, {Number: 10, Title: "J"}, {Number: 11, Title: "K"}, {Number: 12, Title: "L"}}},
		{Title: "Implemented", Cards: []Card{{Number: 13, Title: "M"}, {Number: 14, Title: "N"}, {Number: 15, Title: "O"}, {Number: 16, Title: "P"}}},
	}

	// Width ~45 should trigger numbers-only mode (accounting for card count suffixes).
	title := buildBorderTitle(columns, 0, 45)

	expectedCounts := []struct {
		colTitle string
		count    string
	}{
		{"New", "(3)"},
		{"Refined", "(4)"},
		{"Implementing", "(5)"},
		{"Implemented", "(4)"},
	}
	for _, ec := range expectedCounts {
		if !strings.Contains(title, ec.count) {
			t.Errorf("buildBorderTitle() at width 45, missing card count %s for column %q", ec.count, ec.colTitle)
		}
	}
}

func TestBuildBorderTitle_NoLabels_HidesCardCounts(t *testing.T) {
	columns := []Column{
		{Title: "New", Cards: []Card{{Number: 1, Title: "A"}, {Number: 2, Title: "B"}, {Number: 3, Title: "C"}}},
		{Title: "Refined", Cards: []Card{{Number: 4, Title: "D"}, {Number: 5, Title: "E"}, {Number: 6, Title: "F"}, {Number: 7, Title: "G"}}},
		{Title: "Implementing", Cards: []Card{{Number: 8, Title: "H"}, {Number: 9, Title: "I"}, {Number: 10, Title: "J"}, {Number: 11, Title: "K"}, {Number: 12, Title: "L"}}},
		{Title: "Implemented", Cards: []Card{{Number: 13, Title: "M"}, {Number: 14, Title: "N"}, {Number: 15, Title: "O"}, {Number: 16, Title: "P"}}},
	}

	// Extremely narrow: no labels should appear, and no card counts either.
	title := buildBorderTitle(columns, 0, 15)

	absentCounts := []string{"(3)", "(4)", "(5)"}
	for _, count := range absentCounts {
		if strings.Contains(title, count) {
			t.Errorf("buildBorderTitle() at width 15 should not contain card count %s, but it does", count)
		}
	}
}

func TestBuildBorderTitle_ZeroCards_ShowsZero(t *testing.T) {
	columns := []Column{
		{Title: "New", Cards: []Card{{Number: 1, Title: "A"}, {Number: 2, Title: "B"}, {Number: 3, Title: "C"}}},
		{Title: "Refined", Cards: nil},
		{Title: "Implementing", Cards: []Card{{Number: 8, Title: "H"}}},
		{Title: "Implemented", Cards: []Card{{Number: 13, Title: "M"}, {Number: 14, Title: "N"}}},
	}

	title := buildBorderTitle(columns, 0, 120)

	// Column with zero cards should show (0).
	if !strings.Contains(title, "(0)") {
		t.Errorf("buildBorderTitle() missing card count (0) for empty column %q", "Refined")
	}

	// Other counts should also be present.
	if !strings.Contains(title, "(3)") {
		t.Errorf("buildBorderTitle() missing card count (3) for column %q", "New")
	}
	if !strings.Contains(title, "(1)") {
		t.Errorf("buildBorderTitle() missing card count (1) for column %q", "Implementing")
	}
	if !strings.Contains(title, "(2)") {
		t.Errorf("buildBorderTitle() missing card count (2) for column %q", "Implemented")
	}
}

func TestBuildBorderTitle_CardCountUpdatesAfterChange(t *testing.T) {
	columns := []Column{
		{Title: "New", Cards: []Card{{Number: 1, Title: "A"}}},
		{Title: "Done", Cards: []Card{{Number: 2, Title: "B"}}},
	}

	titleBefore := buildBorderTitle(columns, 0, 120)
	if !strings.Contains(titleBefore, "(1)") {
		t.Fatalf("buildBorderTitle() before adding card: expected (1) to appear")
	}

	// Add a card to the first column.
	columns[0].Cards = append(columns[0].Cards, Card{Number: 3, Title: "C"})
	titleAfter := buildBorderTitle(columns, 0, 120)

	if !strings.Contains(titleAfter, "(2)") {
		t.Errorf("buildBorderTitle() after adding card: expected (2) to appear for column %q", "New")
	}
	// Column "Done" still has 1 card, so (1) should still appear.
	if !strings.Contains(titleAfter, "(1)") {
		t.Errorf("buildBorderTitle() after adding card: expected (1) to still appear for column %q", "Done")
	}
}

func TestBuildBorderTitle_AlwaysWithinTotalWidth_WithCards(t *testing.T) {
	columns := []Column{
		{Title: "New", Cards: []Card{{Number: 1, Title: "A"}, {Number: 2, Title: "B"}, {Number: 3, Title: "C"}}},
		{Title: "Refined", Cards: []Card{{Number: 4, Title: "D"}, {Number: 5, Title: "E"}, {Number: 6, Title: "F"}, {Number: 7, Title: "G"}}},
		{Title: "Implementing", Cards: []Card{{Number: 8, Title: "H"}, {Number: 9, Title: "I"}, {Number: 10, Title: "J"}, {Number: 11, Title: "K"}, {Number: 12, Title: "L"}}},
		{Title: "Implemented", Cards: []Card{{Number: 13, Title: "M"}, {Number: 14, Title: "N"}, {Number: 15, Title: "O"}, {Number: 16, Title: "P"}}},
	}

	for width := 15; width <= 150; width++ {
		title := buildBorderTitle(columns, 0, width)
		titleWidth := lipgloss.Width(title)
		if titleWidth > width {
			t.Errorf("buildBorderTitle() with cards at totalWidth=%d: rendered width = %d, exceeds limit", width, titleWidth)
		}
	}
}

// --- PR Indicator Tests ---

func TestView_CardList_ShowsPRIndicator(t *testing.T) {
	b := newBoardWithPRs(t)
	view := b.View()

	// Cards with LinkedPRs should have the PR indicator symbol in the view.
	if !strings.Contains(view, "\ue728") {
		t.Error("View() should contain PR indicator \ue728 for cards with linked PRs")
	}
}

func TestView_CardList_NoPRIndicator_WhenNoPRs(t *testing.T) {
	b := newBoardWithPRs(t)
	view := b.View()

	// Find the line(s) for card 1 ("No PRs") and verify it does NOT have the indicator.
	// The card with no PRs is "#1 No PRs" -- its line should not contain the indicator.
	lines := strings.Split(view, "\n")
	for _, line := range lines {
		if strings.Contains(line, "#1") && strings.Contains(line, "No PRs") {
			if strings.Contains(line, "\ue728") {
				t.Errorf("card with 0 PRs should NOT have PR indicator, but line %q contains it", line)
			}
		}
	}
}

// TestCardDisplayText_SanitizesControlSequencesInTitle covers the
// board-list title rendering path (#469): unlike composeDetailMarkdown
// (which only runs when a card's detail panel is opened), cardDisplayText
// renders unconditionally on every board load, so a malicious card.Title
// containing raw terminal control sequences is the most exposed of the
// untrusted-content paths. It must not leak ESC/BEL bytes into the output.
func TestCardDisplayText_SanitizesControlSequencesInTitle(t *testing.T) {
	card := Card{
		Number: 1,
		Title:  "\x1b[31mRED\x1b[0m raw bell \x07 end",
	}

	text, _ := cardDisplayText(card, nil, "", nerdGlyphs)

	if strings.ContainsRune(text, '\x1b') {
		t.Errorf("cardDisplayText() = %q, want no ESC (0x1b) byte", text)
	}
	if strings.ContainsRune(text, '\x07') {
		t.Errorf("cardDisplayText() = %q, want no BEL (0x07) byte", text)
	}
	if !strings.Contains(text, "RED") {
		t.Errorf("cardDisplayText() = %q, want visible text %q retained", text, "RED")
	}
}

// TestCardLineCount_MatchesViewCardList_TitleWithEmbeddedNewline is the
// list-cursor-invariants row-count desync check (#500): wrapTitle returns
// the title text verbatim (no split) when it already fits within
// contentWidth, so an embedded "\n" in card.Title is not counted as an extra
// wrapped line by cardLineCount, yet the terminal renders it as an extra
// physical row once the joined leftContent is split on "\n". cardLineCount
// is the single source of truth clampScrollOffset/viewCardList/
// handleCardClick all share (docs/list-cursor-invariants.md), so it must
// report the same row count viewCardList actually renders.
func TestCardLineCount_MatchesViewCardList_TitleWithEmbeddedNewline(t *testing.T) {
	board := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "line one\nline two", Labels: []provider.Label{{Name: "test"}}},
	}, 120, 40)
	card := board.Columns[0].Cards[0]
	columnNames := []string{board.Columns[0].Title}
	contentWidth := 60

	view := board.viewCardList(board.Columns[0], 20, contentWidth, leftPanelStyle)
	assertOneRow(t, view, "line one", "line two")

	actualRows := 0
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "line one") || strings.Contains(line, "line two") {
			actualRows++
		}
	}

	gotLines := board.cardLineCount(card, contentWidth, columnNames)
	if gotLines != actualRows {
		t.Errorf("cardLineCount() = %d, want %d to match the card's actual physical row count in viewCardList (list-cursor-invariants desync)", gotLines, actualRows)
	}
}

// TestCardStatusLine_AgentNameWithNewline_BadgeRendersOnePhysicalLine covers
// the same desync for a card joined to a live cenci agent window whose Agent
// name carries an embedded newline: agentBadgeText strips (rather than
// collapses to a space) embedded whitespace/control runs before building the
// fixed-width badge, so the "\n" never reaches cardStatusLines and the
// status line stays on one physical row, matching what cardLineCount
// already counts.
func TestCardStatusLine_AgentNameWithNewline_BadgeRendersOnePhysicalLine(t *testing.T) {
	board := newBoardWithInlineCards(t, []provider.Card{
		{Number: 7, Title: "Newline agent card"},
	}, 120, 40)
	board.agentSnapshot = &cenciwatch.StateSnapshot{
		Windows: []cenciwatch.WindowState{
			{WindowName: "7", Status: "running", Agent: "cla\nude"},
		},
	}
	card := board.Columns[0].Cards[0]
	columnNames := []string{board.Columns[0].Title}
	contentWidth := 60

	view := board.viewCardList(board.Columns[0], 20, contentWidth, leftPanelStyle)
	assertOneRow(t, view, "cla", "ude")

	titleRows := 0
	badgeRows := 0
	for _, line := range strings.Split(view, "\n") {
		switch {
		case strings.Contains(line, "Newline agent card"):
			titleRows++
		case strings.Contains(line, "cla") || strings.Contains(line, "ude"):
			badgeRows++
		}
	}
	actualRows := titleRows + badgeRows

	gotLines := board.cardLineCount(card, contentWidth, columnNames)
	if gotLines != actualRows {
		t.Errorf("cardLineCount() = %d, want %d to match the card's actual physical rows (title=%d + badge=%d) in viewCardList", gotLines, actualRows, titleRows, badgeRows)
	}
}

// --- Working Indicator Tests ---

func TestView_CardList_ShowsWorkingIndicator(t *testing.T) {
	b := newBoardWithWorkingLabel(t)
	view := b.View()

	// Cards with the "Working" label should have the spinner icon in the view.
	if !strings.Contains(view, "\uf110") {
		t.Error("View() should contain Working indicator \uf110 for cards with 'Working' label")
	}
}

func TestView_CardList_NoWorkingIndicator_WhenNoWorkingLabel(t *testing.T) {
	b := newBoardWithWorkingLabel(t)
	view := b.View()

	// Find the line(s) for card 1 ("No indicators" with label "bug") and verify
	// it does NOT have the Working indicator.
	lines := strings.Split(view, "\n")
	for _, line := range lines {
		if strings.Contains(line, "#1") && strings.Contains(line, "No indicators") {
			if strings.Contains(line, "\uf110") {
				t.Errorf("card without 'Working' label should NOT have Working indicator, but line %q contains it", line)
			}
		}
	}
}

// TestView_CardList_BothPRAndWorkingIndicators verifies a card with both a
// linked PR and the "Working" label renders both indicators, but on
// separate lines (#439): the Working spinner stays inline on the title
// line, while the linked PR now renders as its own status line beneath the
// title (prStatusPrefix(status) + "#N") instead of sharing the title line
// with an inline glyph.
func TestView_CardList_BothPRAndWorkingIndicators(t *testing.T) {
	b := newBoardWithWorkingLabel(t)
	view := b.View()

	// Card 4 has both a linked PR (#20, zero-value Mergeable/MergeStateStatus
	// -> "unknown" status) and the "Working" label.
	if !strings.Contains(view, "\uf110") {
		t.Error("View() should contain Working indicator \uf110 for card with 'Working' label")
	}
	wantPRLine := prStatusPrefix(nerdGlyphs, "unknown") + "#20"
	if !strings.Contains(view, wantPRLine) {
		t.Errorf("View() should contain PR status line %q for card's linked PR; got:\n%s", wantPRLine, view)
	}

	// The Working indicator's title line and the PR status line must be
	// separate lines, not merged together the way the old inline glyph was.
	lines := strings.Split(view, "\n")
	for _, line := range lines {
		if strings.Contains(line, "\uf110") && strings.Contains(line, wantPRLine) {
			t.Errorf("Working indicator and PR status line should render on separate lines, but found together in %q", line)
		}
	}
}

func TestView_CardList_WorkingIndicator_CaseInsensitive(t *testing.T) {
	// The default working label "Working" should match case-insensitively.
	// A card with "working" (lowercase) SHOULD trigger the Working indicator.
	b := newBoardWithCustomCard(t, "Lowercase working", []provider.Label{{Name: "working"}}, "")
	view := b.View()

	if !strings.Contains(view, "\uf110") {
		t.Error("View() should contain Working indicator \uf110 for card with lowercase 'working' label (case-insensitive match)")
	}
}

// --- Configurable Working Label Tests (#113) ---

func TestView_CardList_CustomWorkingLabel_ShowsSpinner(t *testing.T) {
	// When workingLabel is set to "In Progress", cards with that label show
	// the spinner icon, and cards with the default "Working" label do NOT.
	cards := []provider.Card{
		{Number: 1, Title: "Active task", Labels: []provider.Label{{Name: "In Progress"}}},
		{Number: 2, Title: "Old style", Labels: []provider.Label{{Name: "Working"}}},
		{Number: 3, Title: "Baseline", Labels: []provider.Label{{Name: "bug"}}},
	}
	b := newBoardWithCustomWorkingLabel(t, "In Progress", cards)
	view := b.View()

	// Card 1 ("Active task" with "In Progress") should show spinner.
	lines := strings.Split(view, "\n")
	card1HasSpinner := false
	card2HasSpinner := false
	for _, line := range lines {
		if strings.Contains(line, "#1") && strings.Contains(line, "Active task") {
			if strings.Contains(line, "\uf110") {
				card1HasSpinner = true
			}
		}
		if strings.Contains(line, "#2") && strings.Contains(line, "Old style") {
			if strings.Contains(line, "\uf110") {
				card2HasSpinner = true
			}
		}
	}

	if !card1HasSpinner {
		t.Error("card with 'In Progress' label should show spinner when workingLabel='In Progress'")
	}
	if card2HasSpinner {
		t.Error("card with 'Working' label should NOT show spinner when workingLabel='In Progress'")
	}
}

func TestView_CardList_CustomWorkingLabel_HidesDot(t *testing.T) {
	// When workingLabel is set to "In Progress", the "In Progress" label
	// should be hidden from the colored dot display (same as "Working" is today).
	cards := []provider.Card{
		{Number: 1, Title: "Active task", Labels: []provider.Label{{Name: "In Progress"}, {Name: "bug"}}},
	}
	b := newBoardWithCustomWorkingLabel(t, "In Progress", cards)
	view := b.View()

	// Only 1 dot should appear (for "bug"), not 2.
	lines := strings.Split(view, "\n")
	dotCount := 0
	for _, line := range lines {
		if strings.Contains(line, "#1") && strings.Contains(line, "Active task") {
			dotCount += strings.Count(line, "\u25cf")
		}
	}
	if dotCount != 1 {
		t.Errorf("expected 1 label dot (for 'bug' only, 'In Progress' hidden as workingLabel), got %d", dotCount)
	}
}

func TestView_CardList_DisabledWorkingLabel_NoSpinner(t *testing.T) {
	// When workingLabel is explicitly set to "" (empty string), the working
	// indicator feature is disabled entirely. No spinner icon should appear,
	// even for cards with the default "Working" label.
	cards := []provider.Card{
		{Number: 1, Title: "Has working label", Labels: []provider.Label{{Name: "Working"}}},
		{Number: 2, Title: "Normal card", Labels: []provider.Label{{Name: "bug"}}},
	}
	b := newBoardWithCustomWorkingLabel(t, "", cards)
	view := b.View()

	if strings.Contains(view, "\uf110") {
		t.Error("View() should NOT contain spinner icon when workingLabel is empty (feature disabled)")
	}
}

func TestView_CardList_DisabledWorkingLabel_ShowsDot(t *testing.T) {
	// When workingLabel is empty (disabled), the "Working" label should NOT be
	// hidden from dots -- it should render as a normal label dot.
	cards := []provider.Card{
		{Number: 1, Title: "Has labels", Labels: []provider.Label{{Name: "Working"}, {Name: "bug"}}},
	}
	b := newBoardWithCustomWorkingLabel(t, "", cards)
	view := b.View()

	// Both "Working" and "bug" should produce dots (2 total) since Working
	// is no longer a special label when the feature is disabled.
	lines := strings.Split(view, "\n")
	dotCount := 0
	for _, line := range lines {
		if strings.Contains(line, "#1") && strings.Contains(line, "Has labels") {
			dotCount += strings.Count(line, "\u25cf")
		}
	}
	if dotCount != 2 {
		t.Errorf("expected 2 label dots ('Working' and 'bug') when workingLabel disabled, got %d", dotCount)
	}
}

func TestView_CardList_CustomWorkingLabel_CaseInsensitive(t *testing.T) {
	// Working label matching should be case-insensitive. A workingLabel of
	// "ACTIVE" should match a card label "active" (lowercase).
	cards := []provider.Card{
		{Number: 1, Title: "Lowercase active", Labels: []provider.Label{{Name: "active"}}},
		{Number: 2, Title: "Uppercase active", Labels: []provider.Label{{Name: "ACTIVE"}}},
		{Number: 3, Title: "Mixed case", Labels: []provider.Label{{Name: "Active"}}},
	}
	b := newBoardWithCustomWorkingLabel(t, "ACTIVE", cards)
	view := b.View()

	// All three cards should show the spinner icon (case-insensitive match).
	lines := strings.Split(view, "\n")
	spinnerCount := 0
	for _, line := range lines {
		if strings.Contains(line, "\uf110") {
			spinnerCount++
		}
	}
	if spinnerCount < 3 {
		t.Errorf("expected spinner on all 3 cards (case-insensitive match with workingLabel='ACTIVE'), got %d spinners", spinnerCount)
	}
}

// --- Background Refresh View ---

func TestView_BackgroundRefresh_ShowsRefreshingIndicator(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40

	// Set refreshing flag.
	b.refreshing = true

	view := b.View()

	// View should contain "Refreshing..." indicator in the help bar area.
	if !strings.Contains(view, "Refreshing...") {
		t.Errorf("View() with refreshing=true should contain %q, got:\n%s", "Refreshing...", view)
	}
}

func TestView_BackgroundRefresh_BoardStillVisible(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40

	// Set refreshing flag.
	b.refreshing = true

	view := b.View()

	// Board content (column titles) should still be visible, not replaced with a loading screen.
	for _, title := range expectedColumnTitles {
		if !strings.Contains(view, title) {
			t.Errorf("View() with refreshing=true should still contain column title %q (board visible)", title)
		}
	}

	// Should NOT show the full loading screen.
	if strings.Contains(view, "Loading board...") {
		t.Error("View() with refreshing=true should NOT show full 'Loading board...' screen")
	}
}

// --- Label Dot Tests ---

func TestView_CardList_ShowsLabelDots(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40
	view := b.View()

	// Cards have labels, so the card list should contain the dot character ●.
	if !strings.Contains(view, "\u25cf") {
		t.Error("View() card list should contain label dot \u25cf for cards with labels")
	}
}

func TestView_CardList_HidesWorkingLabelDot(t *testing.T) {
	// A card with labels ["Working", "bug"] should show the spinner icon
	// but only 1 dot (for "bug"), not 2. The "Working" label dot is hidden.
	b := newBoardWithCustomCard(t, "Fix crash", []provider.Label{{Name: "Working"}, {Name: "bug"}}, "")
	view := b.View()

	// Spinner icon must still be present.
	if !strings.Contains(view, "\uf110") {
		t.Error("View() should contain Working spinner icon for card with 'Working' label")
	}

	// Count dots on the line(s) containing the card.
	lines := strings.Split(view, "\n")
	dotCount := 0
	for _, line := range lines {
		if strings.Contains(line, "#1") && strings.Contains(line, "Fix crash") {
			dotCount += strings.Count(line, "\u25cf")
		}
	}
	if dotCount != 1 {
		t.Errorf("expected 1 label dot (for 'bug' only), got %d", dotCount)
	}
}

func TestView_CardList_HidesColumnNameLabelDot(t *testing.T) {
	// When a card has a label matching its column name, that label's dot
	// should be hidden. Only non-column-name labels get dots.
	p := provider.NewFakeProvider()
	b := NewBoard(p, nil, nil, nil, "", "", "", 0, 0, "Working", false, false, nil, nil, true)

	msg := boardFetchedMsg{board: provider.Board{
		Columns: []provider.Column{
			{Title: "Backlog", Cards: []provider.Card{
				{Number: 1, Title: "Add feature", Labels: []provider.Label{{Name: "Backlog"}, {Name: "enhancement"}}},
			}},
		},
	}}
	m, _ := b.Update(msg)
	board := m.(Board)
	board.Width = 80
	board.Height = 20
	view := board.View()

	// Count dots on the line(s) containing the card.
	lines := strings.Split(view, "\n")
	dotCount := 0
	for _, line := range lines {
		if strings.Contains(line, "#1") && strings.Contains(line, "Add feature") {
			dotCount += strings.Count(line, "\u25cf")
		}
	}
	if dotCount != 1 {
		t.Errorf("expected 1 label dot (for 'enhancement' only, not 'Backlog'), got %d", dotCount)
	}
}

func TestView_CardList_HidesWorkingCaseInsensitive(t *testing.T) {
	// The "working" label (lowercase) should also be hidden from the dot display,
	// even though it does NOT trigger the spinner icon (spinner is case-sensitive).
	b := newBoardWithCustomCard(t, "Some task", []provider.Label{{Name: "working"}, {Name: "bug"}}, "")
	view := b.View()

	// Count dots on the line(s) containing the card.
	lines := strings.Split(view, "\n")
	dotCount := 0
	for _, line := range lines {
		if strings.Contains(line, "#1") && strings.Contains(line, "Some task") {
			dotCount += strings.Count(line, "\u25cf")
		}
	}
	if dotCount != 1 {
		t.Errorf("expected 1 label dot (for 'bug' only, 'working' hidden case-insensitively), got %d", dotCount)
	}
}

func TestView_CardList_NoDots_WhenOnlyHiddenLabels(t *testing.T) {
	// A card with only ["Working"] should show the spinner icon but NO dots at all.
	b := newBoardWithCustomCard(t, "Solo working", []provider.Label{{Name: "Working"}}, "")
	view := b.View()

	// Spinner icon must still be present.
	if !strings.Contains(view, "\uf110") {
		t.Error("View() should contain Working spinner icon for card with 'Working' label")
	}

	// No dots should appear on the card's line.
	lines := strings.Split(view, "\n")
	dotCount := 0
	for _, line := range lines {
		if strings.Contains(line, "#1") && strings.Contains(line, "Solo working") {
			dotCount += strings.Count(line, "\u25cf")
		}
	}
	if dotCount != 0 {
		t.Errorf("expected 0 label dots when only hidden labels present, got %d", dotCount)
	}
}

func TestView_CardList_MixedHiddenLabels(t *testing.T) {
	// Column "To Do" with a card that has labels ["Working", "To Do", "bug", "urgent"].
	// "Working" and "To Do" (column name) should be hidden; only "bug" and "urgent" get dots.
	p := provider.NewFakeProvider()
	b := NewBoard(p, nil, nil, nil, "", "", "", 0, 0, "Working", false, false, nil, nil, true)

	msg := boardFetchedMsg{board: provider.Board{
		Columns: []provider.Column{
			{Title: "To Do", Cards: []provider.Card{
				{Number: 1, Title: "Important task", Labels: []provider.Label{{Name: "Working"}, {Name: "To Do"}, {Name: "bug"}, {Name: "urgent"}}},
			}},
		},
	}}
	m, _ := b.Update(msg)
	board := m.(Board)
	board.Width = 120
	board.Height = 40
	view := board.View()

	// Count dots on the line(s) containing the card.
	lines := strings.Split(view, "\n")
	dotCount := 0
	for _, line := range lines {
		if strings.Contains(line, "#1") && strings.Contains(line, "Important task") {
			dotCount += strings.Count(line, "\u25cf")
		}
	}
	if dotCount != 2 {
		t.Errorf("expected 2 label dots (for 'bug' and 'urgent'), got %d", dotCount)
	}
}

func TestView_DetailPanel_StillShowsHiddenLabels(t *testing.T) {
	// The detail panel must display ALL labels including "Working" and column-name
	// labels, even though they are hidden from the card list dots.
	p := provider.NewFakeProvider()
	b := NewBoard(p, nil, nil, nil, "", "", "", 0, 0, "Working", false, false, nil, nil, true)

	msg := boardFetchedMsg{board: provider.Board{
		Columns: []provider.Column{
			{Title: "Backlog", Cards: []provider.Card{
				{Number: 1, Title: "Test card", Labels: []provider.Label{{Name: "Working"}, {Name: "Backlog"}, {Name: "bug"}}},
			}},
		},
	}}
	m, _ := b.Update(msg)
	board := m.(Board)
	board.Width = 120
	board.Height = 40
	view := board.View()

	// All three labels should appear as text in the detail panel (right side).
	for _, label := range []string{"Working", "Backlog", "bug"} {
		if !strings.Contains(view, label) {
			t.Errorf("detail panel should contain label %q, but it was not found in view", label)
		}
	}
}

func TestView_DetailPanel_RendersWithGitHubLabelColors(t *testing.T) {
	// A card with labels should render them in YAML frontmatter format.
	// Per-label lipgloss colors are no longer used in the detail panel;
	// labels appear in the YAML code block rendered through glamour.
	p := provider.NewFakeProvider()
	b := NewBoard(p, nil, nil, nil, "", "", "", 0, 0, "Working", false, false, nil, nil, true)

	msg := boardFetchedMsg{board: provider.Board{
		Columns: []provider.Column{
			{Title: "Backlog", Cards: []provider.Card{
				{Number: 1, Title: "Colored labels", Labels: []provider.Label{
					{Name: "bug", Color: "d73a4a"},
					{Name: "enhancement", Color: "a2eeef"},
					{Name: "no-color-label"},
				}},
			}},
		},
	}}
	m, _ := b.Update(msg)
	board := m.(Board)
	board.Width = 120
	board.Height = 40
	view := board.View()

	// The detail panel should use YAML frontmatter format with "labels:" field.
	if !strings.Contains(view, "labels:") {
		t.Error("detail panel should contain 'labels:' in YAML frontmatter format")
	}

	// All three label names should appear in the detail panel (inside the YAML block).
	for _, labelName := range []string{"bug", "enhancement", "no-color-label"} {
		if !strings.Contains(view, labelName) {
			t.Errorf("detail panel should contain label %q in YAML frontmatter, but it was not found in view", labelName)
		}
	}

	// The view should render without being empty (no panics from rendering).
	if strings.TrimSpace(view) == "" {
		t.Error("View() should not be empty when rendering cards with labels")
	}
}

// --- Help Modal Key Binding Tests ---

func TestHelpModal_ShowsTicketOpenBinding(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40

	// Enter help mode.
	b = sendKey(t, b, keyMsg("?"))

	view := b.View()
	// The help modal should show "o" mapped to "Open ticket" in the Normal Mode section.
	if !strings.Contains(view, "Open ticket") {
		t.Errorf("help modal should contain %q key binding, got:\n%s", "Open ticket", view)
	}
}

func TestHelpModal_ShowsFilter(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40

	// Enter help mode.
	b = sendKey(t, b, keyMsg("?"))

	view := b.View()
	// The help modal should show "f" mapped to "Filter" (no longer "Filter
	// (toggle)", since #653 makes f always-open and enter the toggle) in the
	// Normal Mode section.
	if !strings.Contains(view, "Filter") {
		t.Errorf("help modal should contain %q key binding, got:\n%s", "Filter", view)
	}
	if strings.Contains(view, "Filter (toggle)") {
		t.Errorf("help modal should no longer contain the stale %q label, got:\n%s", "Filter (toggle)", view)
	}
}

// --- Card list PR status lines (#439) ---
//
// PR status moved off the title line's single collapsed glyph onto its own
// dedicated line per linked PR (prStatusPrefix(status) + "#N"), so a card
// with multiple linked PRs shows each one's own status instead of only the
// worst of them (worstPRStatus's old inline-glyph collapse).

// TestViewCardList_PRStatusLine_ConflictingStyled asserts a card with a
// single conflicting linked PR renders a dedicated status line carrying the
// prConflictingStyle-rendered glyph and the PR's number.
func TestViewCardList_PRStatusLine_ConflictingStyled(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Has conflicting PR", LinkedPRs: []provider.LinkedPR{
			{Number: 10, Title: "feat: PR", URL: "https://github.com/o/r/pull/10", Mergeable: "CONFLICTING", MergeStateStatus: "DIRTY"},
		}},
	}, 120, 40)

	out := b.viewCardList(b.Columns[0], 20, 60, leftPanelStyle)
	want := prStatusPrefix(nerdGlyphs, "conflicting") + "#10"
	if !strings.Contains(out, want) {
		t.Errorf("rendered card list missing conflicting PR status line %q; got:\n%s", want, out)
	}
}

// TestViewCardList_PRStatusLine_MultiplePRs_EachShowsOwnStatus asserts a card
// with a draft PR and a blocked PR renders BOTH as their own status lines --
// per-PR status (prStatus applied individually), not the single
// worst-of-all-linked-PRs status the old inline glyph collapsed to
// (worstPRStatus). This is the ticket's core "stacked PRs" scenario: neither
// status may be dropped in favor of the other.
//
// The comparison forces an ANSI256 color profile for the duration of the
// test: prDraftStyle/prBlockedStyle are plain lipgloss styles (no dedicated
// renderer, matching the agent-badge convention), so lipgloss's default
// global renderer would otherwise auto-detect "no color support" in a
// non-TTY `go test` run and render every style as identical plain text,
// making draft- and blocked-styled output indistinguishable regardless of
// which one the code actually picked.
func TestViewCardList_PRStatusLine_MultiplePRs_EachShowsOwnStatus(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Two PRs, one blocked one draft", LinkedPRs: []provider.LinkedPR{
			{Number: 10, Title: "draft PR", URL: "https://github.com/o/r/pull/10", IsDraft: true, Mergeable: "MERGEABLE", MergeStateStatus: "DRAFT"},
			{Number: 11, Title: "blocked PR", URL: "https://github.com/o/r/pull/11", Mergeable: "MERGEABLE", MergeStateStatus: "BLOCKED"},
		}},
	}, 120, 40)

	out := b.viewCardList(b.Columns[0], 20, 60, leftPanelStyle)
	wantDraft := prStatusPrefix(nerdGlyphs, "draft") + "#10"
	wantBlocked := prStatusPrefix(nerdGlyphs, "blocked") + "#11"
	if !strings.Contains(out, wantDraft) {
		t.Errorf("rendered card list missing draft PR status line %q (per-PR status must not be dropped in favor of the worse one); got:\n%s", wantDraft, out)
	}
	if !strings.Contains(out, wantBlocked) {
		t.Errorf("rendered card list missing blocked PR status line %q; got:\n%s", wantBlocked, out)
	}
}

// TestViewCardList_PRStatusLine_UnknownKeepsNeutralColor is the Q1
// regression test carried over from the inline-glyph era: a linked PR's
// status line keeps the neutral prIndicatorStyle fallback color
// (prStatusStyle's default case) when its status is UNKNOWN. This is a
// deliberate divergence from the PR list/picker modals (which render no
// glyph at all on UNKNOWN, see pr_list_test.go /
// TestPRList_View_UnknownStatusRendersNoGlyph) -- the board's per-PR line
// must keep signaling "this is a linked PR" even when its status can't yet
// be determined.
func TestViewCardList_PRStatusLine_UnknownKeepsNeutralColor(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Has PR with unresolved mergeability", LinkedPRs: []provider.LinkedPR{
			{Number: 10, Title: "feat: PR", URL: "https://github.com/o/r/pull/10", Mergeable: "UNKNOWN", MergeStateStatus: "UNKNOWN"},
		}},
	}, 120, 40)

	out := b.viewCardList(b.Columns[0], 20, 60, leftPanelStyle)
	want := prStatusPrefix(nerdGlyphs, "unknown") + "#10"
	if !strings.Contains(out, want) {
		t.Errorf("rendered card list should keep the neutral prIndicatorStyle status line %q; got:\n%s", want, out)
	}
}

// --- cardStatusLines (#439) ---
//
// Agent and PR status render as dedicated lines under the card title instead
// of a single collapsed inline glyph. Agent lines are derived from
// cardAgentWindows (every session-scoped window joined to the card, not just
// the single "best" one the now-removed agentBadgeFor/agentStatusFor picked),
// and PR lines are derived per-PR from prStatus (not the now-removed
// worstPRStatus's single collapsed status). Agent lines render before PR
// lines (Q3); idle/badge-less agent windows are skipped entirely, with no
// vertical cost (Q2).

// TestCardStatusLines_AgentOnly_SkipsIdleRendersRunning verifies a single
// non-idle agent window renders as one status line carrying its styled
// badge, and that a card with only an agent window (no linked PRs) yields
// exactly one line.
func TestCardStatusLines_AgentOnly_SkipsIdleRendersRunning(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 7, Title: "Fix flaky test"},
	}, 120, 40)
	b.agentSnapshot = &cenciwatch.StateSnapshot{
		Windows: []cenciwatch.WindowState{
			{WindowName: "7", Status: "running", Agent: "claude"},
		},
	}
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 1 {
		t.Fatalf("cardStatusLines() = %d lines, want 1 (one running agent window, no linked PRs); got %v", len(lines), lines)
	}
	wantBadge := agentBadgeStyle("running").Render(agentBadgeText("running", "claude"))
	if !strings.Contains(lines[0], wantBadge) {
		t.Errorf("agent status line %q missing styled badge %q", lines[0], wantBadge)
	}
}

// TestCardStatusLines_IdleWindow_SkippedEntirely verifies an idle-only
// window produces no status line and no vertical cost (Q2).
func TestCardStatusLines_IdleWindow_SkippedEntirely(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 7, Title: "Idle card"},
	}, 120, 40)
	b.agentSnapshot = &cenciwatch.StateSnapshot{
		Windows: []cenciwatch.WindowState{
			{WindowName: "7", Status: "idle", Agent: "claude"},
		},
	}
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 0 {
		t.Errorf("cardStatusLines() = %v, want no lines for an idle-only agent window", lines)
	}
}

// TestCardStatusLines_MultipleAgentWindows_OneLineEach verifies a card
// joined to more than one live agent window (the rare case agentBadgeFor's
// single "best window" pick used to silently lose) renders one status line
// per non-idle window, in snapshot order.
func TestCardStatusLines_MultipleAgentWindows_OneLineEach(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 7, Title: "Two windows"},
	}, 120, 40)
	b.agentSnapshot = &cenciwatch.StateSnapshot{
		Windows: []cenciwatch.WindowState{
			{WindowName: "7-implement", Status: "running", Agent: "claude"},
			{WindowName: "7-review", Status: "failed", Agent: "codex"},
		},
	}
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 2 {
		t.Fatalf("cardStatusLines() = %d lines, want 2 (one per non-idle window); got %v", len(lines), lines)
	}
	wantRunning := agentBadgeStyle("running").Render(agentBadgeText("running", "claude"))
	wantFailed := agentBadgeStyle("failed").Render(agentBadgeText("failed", "codex"))
	if !strings.Contains(lines[0], wantRunning) {
		t.Errorf("first agent line %q missing running badge %q (snapshot order)", lines[0], wantRunning)
	}
	if !strings.Contains(lines[1], wantFailed) {
		t.Errorf("second agent line %q missing failed badge %q (snapshot order)", lines[1], wantFailed)
	}
}

// TestCardStatusLines_PROnly_ShowsNumberAndStatus verifies a single linked
// PR (no agent windows) renders as one status line: prStatusPrefix(status) +
// "#N" (Q1: number + status only, no title).
func TestCardStatusLines_PROnly_ShowsNumberAndStatus(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Has PR", LinkedPRs: []provider.LinkedPR{
			{Number: 11, Title: "feat: PR", URL: "https://github.com/o/r/pull/11", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		}},
	}, 120, 40)
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 1 {
		t.Fatalf("cardStatusLines() = %d lines, want 1 (one linked PR, no agent windows); got %v", len(lines), lines)
	}
	want := prStatusPrefix(nerdGlyphs, "mergeable") + "#11"
	if !strings.Contains(lines[0], want) {
		t.Errorf("PR status line %q missing expected content %q", lines[0], want)
	}
}

// TestCardStatusLines_MultiplePRs_EachShowsOwnStatus_NotWorst is the direct
// unit-level counterpart of TestViewCardList_PRStatusLine_MultiplePRs_EachShowsOwnStatus:
// a card with a draft PR and a blocked PR must yield two lines, each with
// its own PR's status -- never collapsed to the single worst status.
func TestCardStatusLines_MultiplePRs_EachShowsOwnStatus_NotWorst(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Stacked PRs", LinkedPRs: []provider.LinkedPR{
			{Number: 10, Title: "draft PR", URL: "https://github.com/o/r/pull/10", IsDraft: true, Mergeable: "MERGEABLE", MergeStateStatus: "DRAFT"},
			{Number: 11, Title: "blocked PR", URL: "https://github.com/o/r/pull/11", Mergeable: "MERGEABLE", MergeStateStatus: "BLOCKED"},
		}},
	}, 120, 40)
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 2 {
		t.Fatalf("cardStatusLines() = %d lines, want 2 (one per linked PR); got %v", len(lines), lines)
	}
	wantDraft := prStatusPrefix(nerdGlyphs, "draft") + "#10"
	wantBlocked := prStatusPrefix(nerdGlyphs, "blocked") + "#11"
	if !strings.Contains(lines[0], wantDraft) {
		t.Errorf("first PR line %q missing draft content %q (per-PR status, not worst-of-all)", lines[0], wantDraft)
	}
	if !strings.Contains(lines[1], wantBlocked) {
		t.Errorf("second PR line %q missing blocked content %q (per-PR status, not worst-of-all)", lines[1], wantBlocked)
	}
}

// TestCardStatusLines_AgentThenPR_AgentLinesBeforePRLines verifies the Q3
// ordering: when a card has both agent windows and linked PRs, every agent
// line precedes every PR line.
func TestCardStatusLines_AgentThenPR_AgentLinesBeforePRLines(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 7, Title: "Agent and PR", LinkedPRs: []provider.LinkedPR{
			{Number: 11, Title: "feat: PR", URL: "https://github.com/o/r/pull/11", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		}},
	}, 120, 40)
	b.agentSnapshot = &cenciwatch.StateSnapshot{
		Windows: []cenciwatch.WindowState{
			{WindowName: "7", Status: "running", Agent: "claude"},
		},
	}
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 2 {
		t.Fatalf("cardStatusLines() = %d lines, want 2 (1 agent + 1 PR); got %v", len(lines), lines)
	}
	wantAgent := agentBadgeStyle("running").Render(agentBadgeText("running", "claude"))
	wantPR := prStatusPrefix(nerdGlyphs, "mergeable") + "#11"
	if !strings.Contains(lines[0], wantAgent) {
		t.Errorf("first line %q should be the agent line %q (agent lines precede PR lines)", lines[0], wantAgent)
	}
	if !strings.Contains(lines[1], wantPR) {
		t.Errorf("second line %q should be the PR line %q (agent lines precede PR lines)", lines[1], wantPR)
	}
}

// TestCardStatusLines_NoAgentNoPR_ReturnsNoLines verifies the common-case
// card (no agent windows, no linked PRs) costs zero status lines.
func TestCardStatusLines_NoAgentNoPR_ReturnsNoLines(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Plain card"},
	}, 120, 40)
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 0 {
		t.Errorf("cardStatusLines() = %v, want no lines for a card with no agent windows and no linked PRs", lines)
	}
}

// TestCardStatusLines_Indentation_MatchesGivenIndentWidth verifies every
// status line is prefixed with exactly indentWidth spaces -- the same
// continuation indent wrapTitle uses for a wrapped title's "#N " prefix, so
// status lines visually align under the title text rather than the "#N "
// number prefix.
func TestCardStatusLines_Indentation_MatchesGivenIndentWidth(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 42, Title: "Double-digit number", LinkedPRs: []provider.LinkedPR{
			{Number: 11, Title: "feat: PR", URL: "https://github.com/o/r/pull/11", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		}},
	}, 120, 40)
	b.agentSnapshot = &cenciwatch.StateSnapshot{
		Windows: []cenciwatch.WindowState{
			{WindowName: "42", Status: "running", Agent: "claude"},
		},
	}
	card := b.Columns[0].Cards[0]
	// "#42 " is 4 runes -- wrapTitle's continuation indent for this card.
	indentWidth := cardTitlePrefixWidth(card)
	if indentWidth != 4 {
		t.Fatalf("test setup: indentWidth = %d, want 4 for card #42", indentWidth)
	}

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 2 {
		t.Fatalf("cardStatusLines() = %d lines, want 2; got %v", len(lines), lines)
	}
	wantIndent := strings.Repeat(" ", indentWidth)
	for i, line := range lines {
		if !strings.HasPrefix(line, wantIndent) {
			t.Errorf("status line %d %q does not start with the %d-space indent matching wrapTitle's continuation indent", i, line, indentWidth)
		}
	}
}

// --- purple linkedPRGlyph prefix + "unstable" status (#447) ---

// TestCardStatusLines_UnstablePR_ShowsDotGlyphNotExclamation asserts a PR
// with MergeStateStatus == "UNSTABLE" ("PR is building") renders its status
// line with the "●" dot glyph styled prBlockedStyle -- the same orange/215
// color BLOCKED/BEHIND use, but explicitly not the "!" exclamation glyph,
// since "still running checks" is not the same alarm level as "GitHub is
// actively blocking this merge".
//
// The comparison forces an ANSI256 color profile per docs/terminal-rendering.md:
// prBlockedStyle is a plain lipgloss style with no dedicated renderer, so
// lipgloss's default global renderer would otherwise auto-detect "no color
// support" in a non-TTY `go test` run and render every style as identical
// plain text, making the styled-glyph assertion pass trivially.
func TestCardStatusLines_UnstablePR_ShowsDotGlyphNotExclamation(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Building PR", LinkedPRs: []provider.LinkedPR{
			{Number: 10, Title: "feat: PR", URL: "https://github.com/o/r/pull/10", Mergeable: "MERGEABLE", MergeStateStatus: "UNSTABLE"},
		}},
	}, 120, 40)
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 1 {
		t.Fatalf("cardStatusLines() = %d lines, want 1; got %v", len(lines), lines)
	}
	wantDot := prBlockedStyle.Render("●")
	if !strings.Contains(lines[0], wantDot) {
		t.Errorf("unstable PR status line %q missing prBlockedStyle-rendered dot glyph %q", lines[0], wantDot)
	}
	wantExclamation := prBlockedStyle.Render("!")
	if strings.Contains(lines[0], wantExclamation) {
		t.Errorf("unstable PR status line %q contains the blocked exclamation glyph %q, want the dot glyph instead", lines[0], wantExclamation)
	}
}

// TestCardStatusLines_PRLine_PrefixedWithPurpleLinkedPRGlyph asserts every
// per-card PR status line is prefixed with the purple linkedPRGlyph marker
// (color 183, via prIndicatorStyle) in addition to the existing status
// glyph -- extending the board glyph already used elsewhere (status-bar
// aggregate count) to every individual PR row.
func TestCardStatusLines_PRLine_PrefixedWithPurpleLinkedPRGlyph(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Has PR", LinkedPRs: []provider.LinkedPR{
			{Number: 11, Title: "feat: PR", URL: "https://github.com/o/r/pull/11", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		}},
	}, 120, 40)
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 1 {
		t.Fatalf("cardStatusLines() = %d lines, want 1; got %v", len(lines), lines)
	}
	wantGlyph := prIndicatorStyle.Render(linkedPRGlyph)
	if !strings.Contains(lines[0], wantGlyph) {
		t.Errorf("PR status line %q missing purple linkedPRGlyph prefix %q", lines[0], wantGlyph)
	}
}

// TestCardStatusLines_UnknownPRLine_StillGetsPurpleGlyphPrefix asserts the
// purple linkedPRGlyph prefix applies uniformly to every status, including
// "unknown" (which renders no status glyph of its own) -- the purple icon is
// a prefix in addition to the status glyph, not a substitute for it.
func TestCardStatusLines_UnknownPRLine_StillGetsPurpleGlyphPrefix(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Unresolved PR", LinkedPRs: []provider.LinkedPR{
			{Number: 11, Title: "feat: PR", URL: "https://github.com/o/r/pull/11", Mergeable: "UNKNOWN", MergeStateStatus: "UNKNOWN"},
		}},
	}, 120, 40)
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 1 {
		t.Fatalf("cardStatusLines() = %d lines, want 1; got %v", len(lines), lines)
	}
	wantGlyph := prIndicatorStyle.Render(linkedPRGlyph)
	if !strings.Contains(lines[0], wantGlyph) {
		t.Errorf("unknown-status PR line %q missing purple linkedPRGlyph prefix %q", lines[0], wantGlyph)
	}
}

// --- Sub-issue relationships (parent/child, #460) ---
//
// A card surfaces GitHub's native sub-issue relationship as dedicated status
// lines under its title, reusing cardStatusLines' established per-card
// status-line pattern (#439). A parent card (SubIssueCount > 0) renders
// "<glyph> <count>"; a child card (ParentNumber > 0) renders
// "<glyph> #<parentNumber>". A card that is both renders both lines, parent
// first (structural context precedes the card's own parent reference, per
// the plan). A card with neither renders no extra line and incurs no
// vertical cost -- all four states must be covered (CLAUDE.md's
// state-struct-precedence rule), not just the happy path.
//
// Glyph codepoints and the muted-gray color are pinned here directly from
// the plan's Design Direction section (not copied from a not-yet-written
// production constant): parent/has-children glyph U+F0645 (nf-md-file_tree),
// child/is-sub-issue glyph U+F17AB (nf-md-arrow_right_top -- points up
// toward the parent, mirroring nf-md-arrow_right_bottom which this replaced
// because a downward arrow read as pointing away from the parent), both
// styled gray 245 -- deliberately distinct from the PR purple (183) and the
// agent status hues so structural metadata can't be misread as
// action-needed state.

const (
	wantSubIssueParentGlyph = "\U000F0645"
	wantSubIssueChildGlyph  = "\U000F17AB"
)

// wantSubIssueStyle mirrors the plan's mandated muted gray 245.
var wantSubIssueStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))

// TestCardStatusLines_ParentOnly_ShowsGlyphAndSubIssueCount verifies a
// parent card (SubIssueCount > 0, no ParentNumber) renders exactly one
// status line: the parent glyph followed by "<completed>/<total>" (#475:
// the parent line now shows completion progress, not a bare count).
func TestCardStatusLines_ParentOnly_ShowsGlyphAndSubIssueCount(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newTestBoard(t)
	card := Card{Number: 1, Title: "Parent issue", SubIssueCount: 3, SubIssueCompleted: 2}
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 1 {
		t.Fatalf("cardStatusLines() = %d lines, want 1 (parent-only card); got %v", len(lines), lines)
	}
	want := wantSubIssueStyle.Render(wantSubIssueParentGlyph + " 2/3")
	if !strings.Contains(lines[0], want) {
		t.Errorf("parent status line %q missing expected content %q", lines[0], want)
	}
}

// TestCardStatusLines_ParentOnly_FullyComplete verifies a parent card whose
// sub-issues are all completed renders "<glyph> <total>/<total>" in the
// same plain muted-gray style -- no color change, no progress bar (#475 AC:
// "A fully-complete parent renders 3/3 in plain muted gray").
func TestCardStatusLines_ParentOnly_FullyComplete(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newTestBoard(t)
	card := Card{Number: 8, Title: "Fully complete parent", SubIssueCount: 3, SubIssueCompleted: 3}
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 1 {
		t.Fatalf("cardStatusLines() = %d lines, want 1 (parent-only card); got %v", len(lines), lines)
	}
	want := wantSubIssueStyle.Render(wantSubIssueParentGlyph + " 3/3")
	if !strings.Contains(lines[0], want) {
		t.Errorf("fully-complete parent status line %q missing expected content %q", lines[0], want)
	}
}

// TestCardStatusLines_ParentOnly_ZeroCompleted verifies a parent card with
// no completed sub-issues renders "<glyph> 0/<total>" (#475 AC: "A parent
// with zero completed renders 0/3").
func TestCardStatusLines_ParentOnly_ZeroCompleted(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newTestBoard(t)
	card := Card{Number: 9, Title: "Zero completed parent", SubIssueCount: 3, SubIssueCompleted: 0}
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 1 {
		t.Fatalf("cardStatusLines() = %d lines, want 1 (parent-only card); got %v", len(lines), lines)
	}
	want := wantSubIssueStyle.Render(wantSubIssueParentGlyph + " 0/3")
	if !strings.Contains(lines[0], want) {
		t.Errorf("zero-completed parent status line %q missing expected content %q", lines[0], want)
	}
}

// TestCardStatusLines_ChildOnly_ShowsGlyphAndParentNumber verifies a child
// card (ParentNumber > 0, no SubIssueCount) renders exactly one status line:
// the child glyph followed by "#<parentNumber>".
func TestCardStatusLines_ChildOnly_ShowsGlyphAndParentNumber(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newTestBoard(t)
	card := Card{Number: 2, Title: "Child issue", ParentNumber: 12}
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 1 {
		t.Fatalf("cardStatusLines() = %d lines, want 1 (child-only card); got %v", len(lines), lines)
	}
	want := wantSubIssueStyle.Render(wantSubIssueChildGlyph + " #12")
	if !strings.Contains(lines[0], want) {
		t.Errorf("child status line %q missing expected content %q", lines[0], want)
	}
}

// TestCardStatusLines_ParentAndChild_ShowsBothLinesParentFirst verifies a
// card that is both a parent and a child renders both lines, with the
// parent line preceding the child line (per the plan's ordering).
func TestCardStatusLines_ParentAndChild_ShowsBothLinesParentFirst(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newTestBoard(t)
	card := Card{Number: 3, Title: "Both parent and child", ParentNumber: 12, SubIssueCount: 2, SubIssueCompleted: 1}
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 2 {
		t.Fatalf("cardStatusLines() = %d lines, want 2 (card is both parent and child); got %v", len(lines), lines)
	}
	wantParent := wantSubIssueStyle.Render(wantSubIssueParentGlyph + " 1/2")
	wantChild := wantSubIssueStyle.Render(wantSubIssueChildGlyph + " #12")
	if !strings.Contains(lines[0], wantParent) {
		t.Errorf("first line %q should be the parent line %q (parent precedes child, per plan)", lines[0], wantParent)
	}
	if !strings.Contains(lines[1], wantChild) {
		t.Errorf("second line %q should be the child line %q (parent precedes child, per plan)", lines[1], wantChild)
	}
}

// TestCardStatusLines_NoParentNoChild_ReturnsNoSubIssueLines verifies the
// common-case card (no parent, no sub-issues) costs zero status lines.
func TestCardStatusLines_NoParentNoChild_ReturnsNoSubIssueLines(t *testing.T) {
	b := newTestBoard(t)
	card := Card{Number: 4, Title: "Plain issue"}
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 0 {
		t.Errorf("cardStatusLines() = %v, want no lines for a card with no parent and no sub-issues", lines)
	}
}

// TestCardStatusLines_SubIssueLinesPrecedeAgentAndPRLines verifies the full
// ordering precedence (CLAUDE.md's state-struct-precedence rule): sub-issue
// lines are structural context and must render first, ahead of the
// established agent-then-PR ordering (#439) -- not appended after them.
func TestCardStatusLines_SubIssueLinesPrecedeAgentAndPRLines(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newTestBoard(t)
	b.agentSnapshot = &cenciwatch.StateSnapshot{
		Windows: []cenciwatch.WindowState{
			{WindowName: "7", Status: "running", Agent: "claude"},
		},
	}
	card := Card{
		Number:            7,
		Title:             "Parent, child, agent, and PR",
		ParentNumber:      12,
		SubIssueCount:     2,
		SubIssueCompleted: 1,
		LinkedPRs: []LinkedPR{
			{Number: 11, Title: "feat: PR", URL: "https://github.com/o/r/pull/11", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		},
	}
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)
	if len(lines) != 4 {
		t.Fatalf("cardStatusLines() = %d lines, want 4 (parent + child + agent + PR); got %v", len(lines), lines)
	}
	wantParent := wantSubIssueStyle.Render(wantSubIssueParentGlyph + " 1/2")
	wantChild := wantSubIssueStyle.Render(wantSubIssueChildGlyph + " #12")
	wantAgent := agentBadgeStyle("running").Render(agentBadgeText("running", "claude"))
	wantPR := prStatusPrefix(nerdGlyphs, "mergeable") + "#11"
	if !strings.Contains(lines[0], wantParent) {
		t.Errorf("line 0 %q should be the parent line %q (sub-issue lines render first)", lines[0], wantParent)
	}
	if !strings.Contains(lines[1], wantChild) {
		t.Errorf("line 1 %q should be the child line %q (sub-issue lines render first)", lines[1], wantChild)
	}
	if !strings.Contains(lines[2], wantAgent) {
		t.Errorf("line 2 %q should be the agent line %q (agent lines follow sub-issue lines, precede PR lines)", lines[2], wantAgent)
	}
	if !strings.Contains(lines[3], wantPR) {
		t.Errorf("line 3 %q should be the PR line %q (PR lines render last)", lines[3], wantPR)
	}
}

// TestCardLineCount_IncludesSubIssueStatusLines verifies cardLineCount's
// count includes sub-issue status lines, not just the title -- the same
// single-source-of-truth invariant #439 established for agent/PR lines
// (docs/list-cursor-invariants.md): clampScrollOffset, viewCardList, and
// handleCardClick all derive height from cardLineCount, so a card that is
// both a parent and a child must report 3 lines (1 title + 2 sub-issue),
// not just 1.
func TestCardLineCount_IncludesSubIssueStatusLines(t *testing.T) {
	b := newTestBoard(t)
	card := Card{Number: 1, Title: "Card with parent and children", ParentNumber: 12, SubIssueCount: 2}
	columnNames := []string{"Column A"}

	// A wide contentWidth keeps the title on a single line, isolating the
	// count to title(1) + parent(1) + child(1).
	got := b.cardLineCount(card, 80, columnNames)
	want := 3
	if got != want {
		t.Errorf("cardLineCount() = %d, want %d (1 title line + 1 parent status line + 1 child status line)", got, want)
	}
}

// --- cardLineCount (Board method, #439) ---
//
// cardLineCount becomes a Board method so it can call b.cardStatusLines
// directly; its returned count must include the card's status lines, not
// just its (possibly wrapped) title lines, since that count is the single
// source of truth clampScrollOffset, viewCardList, and handleCardClick all
// share (docs/list-cursor-invariants.md).

// TestCardLineCount_IncludesAgentAndPRStatusLines verifies the count is
// title lines + agent status lines + PR status lines, not just the title.
func TestCardLineCount_IncludesAgentAndPRStatusLines(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Card with agent and PR", LinkedPRs: []provider.LinkedPR{
			{Number: 10, Title: "feat: PR", URL: "https://github.com/o/r/pull/10", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		}},
	}, 120, 40)
	b.agentSnapshot = &cenciwatch.StateSnapshot{
		Windows: []cenciwatch.WindowState{
			{WindowName: "1", Status: "running", Agent: "claude"},
		},
	}
	card := b.Columns[0].Cards[0]
	columnNames := []string{"Column A"}

	// A wide contentWidth keeps the title on a single line, isolating the
	// count to title(1) + agent(1) + PR(1).
	got := b.cardLineCount(card, 80, columnNames)
	want := 3
	if got != want {
		t.Errorf("cardLineCount() = %d, want %d (1 title line + 1 agent status line + 1 PR status line)", got, want)
	}
}

// TestCardLineCount_NoAgentNoPR_IsJustTitleLines verifies the common-case
// card (no agent windows, no linked PRs) still costs only its title line(s).
func TestCardLineCount_NoAgentNoPR_IsJustTitleLines(t *testing.T) {
	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 1, Title: "Plain card"},
	}, 120, 40)
	card := b.Columns[0].Cards[0]
	columnNames := []string{"Column A"}

	got := b.cardLineCount(card, 80, columnNames)
	if got != 1 {
		t.Errorf("cardLineCount() = %d, want 1 for a card with no agent windows and no linked PRs", got)
	}
}

// --- Scroll / click integration with variable card heights (#439) ---
//
// Single source of truth (docs/list-cursor-invariants.md): cardLineCount is
// shared by clampScrollOffset, viewCardList's visible-window loop, and
// handleCardClick. A card whose height is inflated by multiple PR status
// lines must be counted identically everywhere, or scroll math and click
// hit-detection silently disagree with what's rendered.

// TestHandleCardClick_TallMultiPRCard_ClickTargetsAccountForStatusLines
// verifies handleCardClick's line-count math correctly accounts for a card
// whose height is inflated by multiple PR status lines, not just its title
// line -- a click landing on any of that card's status lines selects it, and
// a click on the row just past its last status line selects the next card.
func TestHandleCardClick_TallMultiPRCard_ClickTargetsAccountForStatusLines(t *testing.T) {
	p := provider.NewFakeProvider()
	b := NewBoard(p, nil, nil, nil, "", "", "", 0, 0, "Working", true, false, nil, nil, true)

	msg := boardFetchedMsg{board: provider.Board{
		Columns: []provider.Column{
			{Title: "Column A", Cards: []provider.Card{
				{Number: 1, Title: "First"},
				{Number: 2, Title: "Second", LinkedPRs: []provider.LinkedPR{
					{Number: 10, Title: "first PR", URL: "https://github.com/o/r/pull/10", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
					{Number: 11, Title: "second PR", URL: "https://github.com/o/r/pull/11", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
					{Number: 12, Title: "third PR", URL: "https://github.com/o/r/pull/12", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
				}},
				{Number: 3, Title: "Third"},
			}},
		},
	}}
	m, _ := b.Update(msg)
	board, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}
	board.Width = 120
	board.Height = 40

	// Row layout (ScrollOffset=0, no up-arrow indicator):
	// Y=2:    card 0 ("First", 1 line)
	// Y=3..6: card 1 ("Second", 1 title line + 3 PR status lines = 4 lines)
	// Y=7:    card 2 ("Third", 1 line)

	// A click on one of card 1's PR status lines (Y=5) must select card 1,
	// not miscount past it.
	clicked := sendKey(t, board, tea.MouseMsg{
		X: leftPanelX(), Y: 5, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress,
	})
	if got := clicked.Columns[0].Cursor; got != 1 {
		t.Errorf("click on card 1's PR status line (Y=5): cursor = %d, want 1", got)
	}

	// A click on the row just past card 1's status lines must select card 2,
	// confirming the tall card's full height (not just its title line) was
	// counted.
	clicked = sendKey(t, board, tea.MouseMsg{
		X: leftPanelX(), Y: 7, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress,
	})
	if got := clicked.Columns[0].Cursor; got != 2 {
		t.Errorf("click below card 1's status lines (Y=7): cursor = %d, want 2 (card 3)", got)
	}
}

// TestScroll_TallMultiPRCard_ScrollOffsetAccountsForStatusLines verifies
// clampScrollOffset's per-card cardLineCount summation counts a multi-PR
// card's full height (title + PR status lines), not a flat "1 line per
// card" assumption -- forcing scroll math that a flat-height bug would get
// wrong.
func TestScroll_TallMultiPRCard_ScrollOffsetAccountsForStatusLines(t *testing.T) {
	p := provider.NewFakeProvider()
	b := NewBoard(p, nil, nil, nil, "", "", "", 0, 0, "Working", false, false, nil, nil, true)

	cards := []provider.Card{
		{Number: 1, Title: "First"},
		{Number: 2, Title: "Second"},
		{Number: 3, Title: "Stacked PRs card", LinkedPRs: []provider.LinkedPR{
			{Number: 10, Title: "first", URL: "https://github.com/o/r/pull/10", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
			{Number: 11, Title: "second", URL: "https://github.com/o/r/pull/11", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
			{Number: 12, Title: "third", URL: "https://github.com/o/r/pull/12", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		}},
		{Number: 4, Title: "Fourth"},
		{Number: 5, Title: "Fifth"},
	}

	msg := boardFetchedMsg{board: provider.Board{
		Columns: []provider.Column{{Title: "Column A", Cards: cards}},
	}}
	m, _ := b.Update(msg)
	board, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}
	board.Width = 120
	// panelHeight = Height - 6. Total lines = 1+1+4+1+1 = 8. Height=13 gives
	// panelHeight=7, less than the 8 total lines -- forces scrolling only if
	// the tall card's 3 extra PR lines are actually counted.
	board.Height = 13

	// Navigate to the last card.
	for i := 0; i < len(cards)-1; i++ {
		board = sendKey(t, board, keyMsg("j"))
	}

	col := board.Columns[board.ActiveTab]
	if col.Cursor != len(cards)-1 {
		t.Fatalf("Cursor = %d, want %d (last card)", col.Cursor, len(cards)-1)
	}
	if col.ScrollOffset <= 0 {
		t.Errorf("ScrollOffset = %d after scrolling past the tall multi-PR card, want > 0 (its 3 PR status lines must count toward scroll math)", col.ScrollOffset)
	}
}

// --- Mute non-selected rows to gray (#478, scoped to text-only by #493) ---
//
// selectedRowStyle is the single choke point shared by every list-like
// surface (card list, PR list, filter/assign/git-menu/agent-list modals, PR
// picker): selected rows stay bold white, non-selected rows mute to gray
// (color 245). Muting covers plain row text only. Pre-colored status
// glyphs (PR status glyph, agent badge) are built colored at their own
// construction site (prStatusPrefix, cardStatusLines) and stay colored on
// every row -- they are the at-a-glance signal for which tickets have an
// agent or a linked PR (#493). An outer wrap cannot recolor
// them anyway (docs/terminal-rendering.md), so colored-at-construction is
// what makes them survive the wrap.

// TestSelectedRowStyle_NonSelectedMutesToGray is the pure unit test on the
// choke point itself: selected must stay the existing bold-white rendering,
// and non-selected must no longer be the bare, unstyled input text -- it
// must carry some (muted) styling, and the two must render distinctly.
func TestSelectedRowStyle_NonSelectedMutesToGray(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	const text = "row text"
	selected := selectedRowStyle(text, true)
	nonSelected := selectedRowStyle(text, false)

	wantSelected := selectedCardStyle.Render(text)
	if selected != wantSelected {
		t.Errorf("selectedRowStyle(%q, true) = %q, want bold-white selectedCardStyle rendering %q", text, selected, wantSelected)
	}
	if nonSelected == text {
		t.Errorf("selectedRowStyle(%q, false) = %q, want a muted-gray-styled rendering, not the bare unstyled input", text, nonSelected)
	}
	if selected == nonSelected {
		t.Fatalf("selectedRowStyle(true) and selectedRowStyle(false) render identically (%q); want the selected and non-selected conventions to be observably distinct", selected)
	}
}

// TestCardStatusLines_AgentAndPRGlyphsKeepStatusColor pins the deliberate
// exception to the non-selected muting convention (#493):
// status glyphs are the board's at-a-glance signal for "this ticket has an
// agent / a linked PR", so cardStatusLines always builds them in their own
// status color, independent of whether the owning card is focused. Only
// plain row text mutes, via the selectedRowStyle wrap -- and that outer
// wrap cannot recolor these already-rendered glyphs (see
// docs/terminal-rendering.md), so building them colored here is what keeps
// them colored on every card.
func TestCardStatusLines_AgentAndPRGlyphsKeepStatusColor(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	b := newBoardWithInlineCards(t, []provider.Card{
		{Number: 7, Title: "Has agent and PR", LinkedPRs: []provider.LinkedPR{
			{Number: 11, Title: "feat: PR", URL: "https://github.com/o/r/pull/11", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		}},
	}, 120, 40)
	b.agentSnapshot = &cenciwatch.StateSnapshot{
		Windows: []cenciwatch.WindowState{
			{WindowName: "7", Status: "running", Agent: "claude"},
		},
	}
	card := b.Columns[0].Cards[0]
	indentWidth := cardTitlePrefixWidth(card)

	lines := b.cardStatusLines(card, indentWidth, 80)

	coloredAgentBadge := agentBadgeStyle("running").Render(agentBadgeText("running", "claude"))
	coloredPRGlyph := prStatusPrefix(nerdGlyphs, "mergeable")
	if coloredAgentBadge == mutedRowStyle.Render(agentBadgeText("running", "claude")) {
		t.Fatal("test setup: the running-agent badge and its muted rendering must differ (color profile not forced?)")
	}

	foundAgent, foundPR := false, false
	for _, line := range lines {
		if strings.Contains(line, coloredAgentBadge) {
			foundAgent = true
		}
		if strings.Contains(line, coloredPRGlyph) {
			foundPR = true
		}
	}
	if !foundAgent {
		t.Errorf("cardStatusLines() = %v, want a line carrying the status-colored agent badge %q", lines, coloredAgentBadge)
	}
	if !foundPR {
		t.Errorf("cardStatusLines() = %v, want a line carrying the status-colored PR glyph %q", lines, coloredPRGlyph)
	}
}

// TestViewCardList_NonFocusedCard_MutesTitleKeepsGlyphColors is the board
// integration test for the muting convention's scope (#493):
// a non-focused card's *title* mutes to gray, while everything that signals
// linked work -- PR status glyph, agent badge -- and the per-label color
// dot keep their own colors, so a glance across the board still shows
// which tickets have an agent or a PR attached. The focused card keeps its
// bold-white title and colored glyphs.
//
// The non-focused card deliberately carries different agent/PR statuses
// than the focused card, so each colored-glyph assertion can only be
// satisfied by the non-focused card's own rendering.
func TestViewCardList_NonFocusedCard_MutesTitleKeepsGlyphColors(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	focusedCard := provider.Card{
		Number: 1,
		Title:  "Focused card",
		LinkedPRs: []provider.LinkedPR{
			{Number: 31, Title: "feat: focused PR", URL: "https://github.com/o/r/pull/31", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		},
	}
	unfocusedLabel := provider.Label{Name: "bug"}
	unfocusedCard := provider.Card{
		Number:            2,
		Title:             "Unfocused card",
		Labels:            []provider.Label{unfocusedLabel},
		SubIssueCount:     2,
		SubIssueCompleted: 1,
		LinkedPRs: []provider.LinkedPR{
			{Number: 21, Title: "feat: unfocused PR", URL: "https://github.com/o/r/pull/21", Mergeable: "CONFLICTING", MergeStateStatus: "DIRTY"},
		},
	}
	b := newBoardWithInlineCards(t, []provider.Card{focusedCard, unfocusedCard}, 120, 40)
	b.agentSnapshot = &cenciwatch.StateSnapshot{
		Windows: []cenciwatch.WindowState{
			{WindowName: "1", Status: "running", Agent: "claude"},
			{WindowName: "2", Status: "need-input", Agent: "claude"},
		},
	}
	b.Columns[0].Cursor = 0 // card 1 (index 0) is focused; card 2 (index 1) is not.

	out := b.viewCardList(b.Columns[0], 40, 60, leftPanelStyle)

	// Focused card: bold-white title, colored glyphs (unchanged behavior).
	focusedText, _ := cardDisplayText(Card{Number: focusedCard.Number, Title: focusedCard.Title}, []string{"Column A"}, b.workingLabel, nerdGlyphs)
	wantFocusedTitle := selectedRowStyle(focusedText, true)
	if !strings.Contains(out, wantFocusedTitle) {
		t.Errorf("focused card title missing bold-white rendering %q; got:\n%s", wantFocusedTitle, out)
	}
	focusedPRGlyph := prStatusPrefix(nerdGlyphs, "mergeable")
	focusedAgentBadge := agentBadgeStyle("running").Render(agentBadgeText("running", "claude"))
	if !strings.Contains(out, focusedPRGlyph) {
		t.Errorf("focused card missing its colored PR glyph %q; got:\n%s", focusedPRGlyph, out)
	}
	if !strings.Contains(out, focusedAgentBadge) {
		t.Errorf("focused card missing its colored agent badge %q; got:\n%s", focusedAgentBadge, out)
	}

	// Non-focused card: its whole title line is wrapped in the muted style,
	// with the dimmed number prefix and the colored label dot nested inside.
	wantDot := lipgloss.NewStyle().Foreground(labelColor(Label{Name: unfocusedLabel.Name})).Render("●")
	unfocusedText, _ := cardDisplayText(Card{
		Number: unfocusedCard.Number,
		Title:  unfocusedCard.Title,
		Labels: []Label{{Name: unfocusedLabel.Name}},
	}, []string{"Column A"}, b.workingLabel, nerdGlyphs)
	unfocusedText = strings.Replace(unfocusedText, fmt.Sprintf("#%d ", unfocusedCard.Number), cardNumberStyle.Render(fmt.Sprintf("#%d ", unfocusedCard.Number)), 1)
	unfocusedText = strings.Replace(unfocusedText, "●", wantDot, 1)
	wantUnfocusedTitle := selectedRowStyle(unfocusedText, false)
	if !strings.Contains(out, wantUnfocusedTitle) {
		t.Errorf("non-focused card title missing muted-gray rendering %q; got:\n%s", wantUnfocusedTitle, out)
	}

	// Non-focused card: PR glyph and agent badge keep their status colors --
	// these statuses are unique to this card, so a muted rendering of its
	// status lines cannot satisfy them.
	unfocusedPRGlyph := prStatusPrefix(nerdGlyphs, "conflicting")
	unfocusedAgentBadge := agentBadgeStyle("need-input").Render(agentBadgeText("need-input", "claude"))
	if !strings.Contains(out, unfocusedPRGlyph) {
		t.Errorf("non-focused card's PR glyph lost its status color; want %q present; got:\n%s", unfocusedPRGlyph, out)
	}
	if !strings.Contains(out, unfocusedAgentBadge) {
		t.Errorf("non-focused card's agent badge lost its status color; want %q present; got:\n%s", unfocusedAgentBadge, out)
	}
	if !strings.Contains(out, wantDot) {
		t.Errorf("non-focused card's label dot lost its label color; want %q present; got:\n%s", wantDot, out)
	}
}

// --- #519: borderTitleZones / borderTitleCounts (PR 1, RED) ---
//
// handleTabClick (mouse_handlers.go) reconstructs the tab-bar label layout
// independently of buildBorderTitle (view.go), which actually renders it.
// The two derivations can disagree (rung desync, count-suffix desync),
// so clicks land on the wrong column. borderTitleZones is the single pure
// function that must compute both the label text buildBorderTitle renders
// AND the hit-zone geometry handleTabClick will hit-test against, for
// whatever truncation rung the ladder actually selects. Neither
// borderTitleZones nor (*Board).borderTitleCounts() exist yet -- this file
// intentionally fails to compile until PR 1 (GREEN) adds them.

// assertZonesMatchRenderedLabels is the shared invariant check: every zone
// borderTitleZones returns must describe exactly the label text and cell
// position/width buildBorderTitle actually rendered for the same inputs, at
// the same rung. It re-derives the expected start/width from the real
// ANSI-stripped rendered line (not from a parallel hand-computed formula),
// per docs/terminal-rendering.md's "measure in cells, not len()" rule and
// testing.md's "don't copy expected values from implementation" rule -- the
// only implementation this borrows from is buildBorderTitle's own output,
// which is exactly the thing borderTitleZones must stay in sync with.
//
// activeTab is passed only to buildBorderTitle (it selects label *style*,
// which is zero-width SGR and has no effect on geometry) -- borderTitleZones
// itself takes no activeTab param, per the plan's Q&A #2.
func assertZonesMatchRenderedLabels(t *testing.T, columns []Column, activeTab, width int, filteredCounts ...[]int) {
	t.Helper()

	zones := borderTitleZones(columns, width, filteredCounts...)
	title := buildBorderTitle(columns, activeTab, width, filteredCounts...)
	stripped := ansi.Strip(title)

	if len(zones) != len(columns) && len(zones) != 0 {
		t.Fatalf("borderTitleZones() at width %d returned %d zones, want %d (one per column) or 0 (ladder dropped all labels)", width, len(zones), len(columns))
	}

	searchFrom := 0
	for i, z := range zones {
		if z.label == "" {
			t.Fatalf("zone[%d] at width %d has empty label; every present zone must carry the rendered label text", i, width)
		}
		idx := strings.Index(stripped[searchFrom:], z.label)
		if idx < 0 {
			t.Fatalf("zone[%d].label %q at width %d not found (in order) in rendered title %q", i, z.label, width, stripped)
		}
		idx += searchFrom

		wantStart := lipgloss.Width(stripped[:idx])
		wantWidth := lipgloss.Width(z.label)

		if z.start != wantStart {
			t.Errorf("zone[%d].start at width %d = %d, want %d (cell position of %q in rendered title %q)", i, width, z.start, wantStart, z.label, stripped)
		}
		if z.width != wantWidth {
			t.Errorf("zone[%d].width at width %d = %d, want %d (rendered cell width of %q)", i, width, z.width, wantWidth, z.label)
		}

		searchFrom = idx + len(z.label)
	}
}

// TestBorderTitleZones_MatchesRenderedLayout_ASCII sweeps every rung of the
// truncation ladder (full titles, truncated titles, numbers-only, and the
// all-dropped fallback) for plain ASCII titles and asserts zone geometry
// tracks the real render at every width.
func TestBorderTitleZones_MatchesRenderedLayout_ASCII(t *testing.T) {
	columns := []Column{
		{Title: "New", Cards: make([]Card, 3)},
		{Title: "Refined", Cards: make([]Card, 12)},
		{Title: "Implementing", Cards: make([]Card, 1)},
		{Title: "Implemented", Cards: make([]Card, 27)},
	}
	for width := 15; width <= 150; width++ {
		assertZonesMatchRenderedLabels(t, columns, 1, width)
	}
}

// TestBorderTitleZones_MatchesRenderedLayout_CJK covers the CJK/emoji rung-2
// truncation case that motivated #501 (cell-width truncation, not rune
// counting) -- the same under-truncation bug that produces a wrong rung also
// produces wrong hit-zone geometry if handleTabClick's reconstruction
// disagrees with the renderer.
func TestBorderTitleZones_MatchesRenderedLayout_CJK(t *testing.T) {
	columns := []Column{
		{Title: "新規タスク", Cards: make([]Card, 3)},
		{Title: "実装中のもの", Cards: make([]Card, 12)},
		{Title: "🚀 リリース", Cards: make([]Card, 1)},
		{Title: "完了済み", Cards: make([]Card, 27)},
	}
	for width := 40; width <= 90; width++ {
		assertZonesMatchRenderedLabels(t, columns, 2, width)
	}
}

// TestBorderTitleZones_MatchesRenderedLayout_WithFilteredCounts covers the
// count-suffix desync half of #519: when a search or global filter is
// active, buildBorderTitle renders "(f/total) ●" instead of "(total)"
// for some columns, which changes every subsequent label's width and start.
// borderTitleZones must be fed the same filteredCounts override
// buildBorderTitle receives and produce geometry for the actual (longer)
// rendered suffix.
func TestBorderTitleZones_MatchesRenderedLayout_WithFilteredCounts(t *testing.T) {
	columns := []Column{
		{Title: "New", Cards: make([]Card, 5)},
		{Title: "Refined", Cards: make([]Card, 12)},
		{Title: "Implementing", Cards: make([]Card, 3)},
	}
	// Mirrors View()'s global-filter fc shape (model.go filteredCardsForColumn):
	// every column gets its own non-negative filtered count.
	fc := []int{2, 0, 1}
	for width := 15; width <= 150; width++ {
		assertZonesMatchRenderedLabels(t, columns, 0, width, fc)
	}
}

// TestBorderTitleZones_EmptyAndNarrowWidth locks in the two risk areas the
// #519 review flagged as untested even though the code already handles them
// safely: len(columns) == 0 (nil/empty slice, guarded by the early return at
// the top of borderTitleZones) and narrow/zero/negative totalWidth (which
// must collapse to the ladder's rung-4 "drop everything" nil, never panic
// via a negative-length ansi.Truncate or a divide-by-zero).
//
// The narrow-width sweep uses the same 4-column fixture as
// TestBorderTitleZones_MatchesRenderedLayout_ASCII. For that fixture, the
// numbers-only rung's combined label width (four "[N] (total)" texts plus
// three " ─ " separators) is 39 cells, and the ladder's fixed frame/fill
// overhead (prefix "╭─ " + suffix "╮" + the 2-cell minimum fill) is 6 cells,
// so numbers-only first fits at totalWidth 39+6=45 -- confirmed empirically
// against borderTitleZones itself (first non-empty result is exactly width
// 45). Every width below that must return nil/empty.
func TestBorderTitleZones_EmptyAndNarrowWidth(t *testing.T) {
	t.Run("nil columns returns nil without panicking", func(t *testing.T) {
		zones := borderTitleZones(nil, 80)
		if zones != nil {
			t.Fatalf("borderTitleZones(nil, 80) = %v, want nil", zones)
		}
	})

	t.Run("empty columns returns nil without panicking", func(t *testing.T) {
		zones := borderTitleZones([]Column{}, 80)
		if zones != nil {
			t.Fatalf("borderTitleZones([]Column{}, 80) = %v, want nil", zones)
		}
	})

	columns := []Column{
		{Title: "New", Cards: make([]Card, 3)},
		{Title: "Refined", Cards: make([]Card, 12)},
		{Title: "Implementing", Cards: make([]Card, 1)},
		{Title: "Implemented", Cards: make([]Card, 27)},
	}
	// 45 is the first width at which the numbers-only rung fits for this
	// fixture (see derivation above); every width below it -- down through
	// 0 and into negative territory -- must collapse to nil/empty.
	const firstFittingWidth = 45
	for width := -5; width < firstFittingWidth; width++ {
		zones := borderTitleZones(columns, width)
		if len(zones) != 0 {
			t.Fatalf("borderTitleZones(columns, %d) = %d zones, want 0 (nil/empty) below the ladder's floor of %d", width, len(zones), firstFittingWidth)
		}
	}
}

// TestBorderTitleZones_ActiveTabDoesNotAffectGeometry asserts the plan's
// Q&A #2 decision directly: activeTab selects label *style* only
// (activeBorderTitleStyle/inactiveBorderTitleStyle set Bold/Foreground,
// zero-width SGR) and never affects geometry or the ladder's rung choice, so
// borderTitleZones -- which takes no activeTab param at all -- must describe
// the label text and hit-zone geometry of buildBorderTitle's render
// identically regardless of which tab is active. This renders the SAME
// columns/width through buildBorderTitle at activeTab=0 and activeTab=1 and
// checks the single borderTitleZones() call's zones against both.
func TestBorderTitleZones_ActiveTabDoesNotAffectGeometry(t *testing.T) {
	columns := []Column{
		{Title: "New", Cards: make([]Card, 3)},
		{Title: "Refined", Cards: make([]Card, 12)},
		{Title: "Implementing", Cards: make([]Card, 1)},
		{Title: "Implemented", Cards: make([]Card, 27)},
	}
	const width = 90

	zones := borderTitleZones(columns, width)

	titleActive0 := ansi.Strip(buildBorderTitle(columns, 0, width))
	titleActive1 := ansi.Strip(buildBorderTitle(columns, 1, width))

	// The ANSI-stripped render itself must be identical across activeTab
	// values -- styling is the only thing activeTab can change, and SGR
	// codes vanish under ansi.Strip.
	if titleActive0 != titleActive1 {
		t.Fatalf("buildBorderTitle() ANSI-stripped output differs between activeTab=0 and activeTab=1; want identical unstyled text since activeTab only selects style:\nactiveTab=0: %q\nactiveTab=1: %q", titleActive0, titleActive1)
	}

	for _, rendered := range []struct {
		label string
		title string
	}{
		{"activeTab=0", titleActive0},
		{"activeTab=1", titleActive1},
	} {
		searchFrom := 0
		for i, z := range zones {
			idx := strings.Index(rendered.title[searchFrom:], z.label)
			if idx < 0 {
				t.Fatalf("zone[%d].label %q not found (in order) in %s's rendered title %q", i, z.label, rendered.label, rendered.title)
			}
			idx += searchFrom
			wantStart := lipgloss.Width(rendered.title[:idx])
			wantWidth := lipgloss.Width(z.label)
			if z.start != wantStart || z.width != wantWidth {
				t.Errorf("zone[%d] = {start:%d width:%d}, want {start:%d width:%d} to match %s's render -- borderTitleZones geometry must not depend on which tab is active", i, z.start, z.width, wantStart, wantWidth, rendered.label)
			}
			searchFrom = idx + len(z.label)
		}
	}
}

// TestBorderTitleCounts_SearchAppliesFilterAndSearchToEveryColumn verifies
// the first branch of View()'s existing filteredCounts precedence (view.go,
// ~lines 162-178): when a search query is active (even alongside a global
// filter), every column gets its own filter+search combined count, not just
// the active one -- since the query persists across tab switches and every
// column's count stays meaningful. Expected counts are derived directly
// from newBoardWithFilterableCards' fixture data (filter_test.go), not by
// calling the implementation under test:
//
//	Backlog (col 0): #1 "Bug fix"[bug], #2 "Feature work"[feature],
//	  #3 "Another bug"[bug], #4 "Docs update"[docs], #5 "Specific bug"[bug]
//	In Progress (col 1): #6 "Active feature"[feature], #7 "Active bug"[bug]
//
// Filtering to label "bug" leaves {1,3,5} in Backlog and {7} in In
// Progress; searching "Specific" (case-insensitive substring on title/label)
// then narrows Backlog to just #5 "Specific bug" and empties In Progress
// entirely (neither "Active bug"'s title nor its "bug" label contains
// "specific").
func TestBorderTitleCounts_SearchAppliesFilterAndSearchToEveryColumn(t *testing.T) {
	b := newBoardWithFilterableCards(t)
	b.ActiveTab = 0 // "Backlog"

	setActiveFilter(&b, filterByLabel, "bug")
	b.searchQuery = "Specific"

	fc := b.borderTitleCounts()

	want := []int{1, 0}
	if len(fc) != len(want) {
		t.Fatalf("borderTitleCounts() with search+filter: len = %d, want %d (one entry per column)", len(fc), len(want))
	}
	for i, w := range want {
		if fc[i] != w {
			t.Errorf("borderTitleCounts()[%d] with search %q + filter %+v = %d, want %d", i, b.searchQuery, b.filters, fc[i], w)
		}
	}
}

// TestBorderTitleCounts_SearchOnly_NonActiveColumnShowsOwnCount covers
// search active with no global filter: every column, not just the active
// one, gets its own search-matched count. Expected counts are derived
// directly from the fixture data, matching the substring "bug" (case
// insensitive) against each card's title or label:
//
//	Backlog (col 0): #1 "Bug fix" (title match), #2 "Feature work" (no),
//	  #3 "Another bug" (title match), #4 "Docs update" (no),
//	  #5 "Specific bug" (title match) -> 3 matches
//	In Progress (col 1): #6 "Active feature" (no),
//	  #7 "Active bug" (title match) -> 1 match
func TestBorderTitleCounts_SearchOnly_NonActiveColumnShowsOwnCount(t *testing.T) {
	b := newBoardWithFilterableCards(t)
	b.ActiveTab = 0 // "Backlog"
	b.searchQuery = "bug"

	if b.hasActiveFilters() {
		t.Fatalf("precondition: hasActiveFilters() = true, want false")
	}

	fc := b.borderTitleCounts()

	want := []int{3, 1}
	if len(fc) != len(want) {
		t.Fatalf("borderTitleCounts() with search only: len = %d, want %d (one entry per column)", len(fc), len(want))
	}
	for i, w := range want {
		if fc[i] != w {
			t.Errorf("borderTitleCounts()[%d] with search %q = %d, want %d", i, b.searchQuery, fc[i], w)
		}
	}
}

// TestBorderTitleCounts_SearchOnly_SubIssueExpansionAppliesToNonActiveColumn
// pins the sub-issue-relative expansion case: search seeds are computed
// board-wide (collectSearchSeeds scans every column), so a child in a
// non-active column pulled in by its matching parent in the active column
// must be counted too -- not just direct title/label matches.
func TestBorderTitleCounts_SearchOnly_SubIssueExpansionAppliesToNonActiveColumn(t *testing.T) {
	columns := []provider.Column{
		{Title: "Active Column", Cards: []provider.Card{
			{Number: 10, Title: "Epic Feature"},
			{Number: 11, Title: "Unrelated epic"},
		}},
		{Title: "Other Column", Cards: []provider.Card{
			{Number: 20, Title: "Child task", ParentNumber: 10},
			{Number: 21, Title: "Unrelated task"},
		}},
	}
	b := newMultiColumnSearchTestBoard(t, columns)
	b.ActiveTab = 0
	b.searchQuery = "epic"

	fc := b.borderTitleCounts()

	// Active column: both cards' titles contain "epic" -> 2 direct matches.
	// Other column: #20's ParentNumber (10) is a seed -> 1 pulled-in match;
	// #21 is unrelated.
	want := []int{2, 1}
	if len(fc) != len(want) {
		t.Fatalf("borderTitleCounts() with search %q: len = %d, want %d (one entry per column)", b.searchQuery, len(fc), len(want))
	}
	for i, w := range want {
		if fc[i] != w {
			t.Errorf("borderTitleCounts()[%d] with search %q = %d, want %d", i, b.searchQuery, fc[i], w)
		}
	}
}

// TestView_SearchActive_NonActiveTabShowsMatchCount is the rendered-output
// counterpart of TestBorderTitleCounts_SearchOnly_NonActiveColumnShowsOwnCount:
// it drives the real b.View() (not buildBorderTitle directly) and asserts
// the non-active "In Progress" tab renders its own "(1/2)" match-count
// suffix, not the plain "(2)" total it would show with no search active.
func TestView_SearchActive_NonActiveTabShowsMatchCount(t *testing.T) {
	b := newBoardWithFilterableCards(t)
	b.ActiveTab = 0 // "Backlog"
	b.searchQuery = "bug"

	view := ansi.Strip(b.View())

	if !strings.Contains(view, "(1/2)") {
		t.Errorf("View() with search %q does not contain \"(1/2)\" for the non-active \"In Progress\" tab (1 match out of 2 cards); got:\n%s", b.searchQuery, view)
	}
	if strings.Contains(view, "In Progress (2)") {
		t.Errorf("View() with search %q rendered the non-active tab's plain total \"(2)\" instead of a match-count suffix; got:\n%s", b.searchQuery, view)
	}
}

// TestBorderTitleCounts_GlobalFilterAppliesToAllColumns verifies the second
// branch: with no search query but an active global filter, every column
// (not just the active one) gets its own filtered count, matching
// b.filteredCardsForColumn(i).
func TestBorderTitleCounts_GlobalFilterAppliesToAllColumns(t *testing.T) {
	b := newBoardWithFilterableCards(t)

	setActiveFilter(&b, filterByLabel, "bug")
	b.searchQuery = ""

	fc := b.borderTitleCounts()

	if len(fc) != len(b.Columns) {
		t.Fatalf("borderTitleCounts() with global filter only: len = %d, want %d (one entry per column)", len(fc), len(b.Columns))
	}
	for i := range b.Columns {
		want := b.filteredCardsForColumn(i)
		if fc[i] != want {
			t.Errorf("borderTitleCounts()[%d] with filter %+v = %d, want %d (b.filteredCardsForColumn(%d))", i, b.filters, fc[i], want, i)
		}
	}
}

// TestBorderTitleCounts_NeitherActiveReturnsNil verifies the third branch:
// with no search and no global filter, borderTitleCounts returns nil so
// buildBorderTitle falls back to its plain "(total)" rung, matching
// View()'s bare buildBorderTitle(b.Columns, b.ActiveTab, b.Width) call.
func TestBorderTitleCounts_NeitherActiveReturnsNil(t *testing.T) {
	b := newBoardWithFilterableCards(t)

	setActiveFilter(&b, filterTypeNone, "")
	b.searchQuery = ""

	fc := b.borderTitleCounts()

	if fc != nil {
		t.Errorf("borderTitleCounts() with neither search nor filter active = %v, want nil", fc)
	}
}

// TestBorderTitleCounts_ActiveTabOutOfRangeDoesNotAffectSearchCounts is a
// validation/bounds-guard test: normal navigation always clamps ActiveTab
// into [0, len(Columns)), so no integration test can reach an out-of-range
// ActiveTab -- this sets the invalid state directly. Since every column now
// gets its own filter+search count when a search query is active (not just
// b.ActiveTab), borderTitleCounts's search branch no longer indexes by
// ActiveTab at all -- an out-of-range ActiveTab must not panic and must not
// change the per-column counts from what a valid ActiveTab would produce.
func TestBorderTitleCounts_ActiveTabOutOfRangeDoesNotAffectSearchCounts(t *testing.T) {
	b := newBoardWithFilterableCards(t)
	b.searchQuery = "bug"
	b.ActiveTab = len(b.Columns) // one past the end -- out of range

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("borderTitleCounts() panicked with out-of-range ActiveTab=%d: %v", b.ActiveTab, r)
		}
	}()

	fc := b.borderTitleCounts()

	// Same expected per-column counts as
	// TestBorderTitleCounts_SearchOnly_NonActiveColumnShowsOwnCount: the
	// search branch no longer reads b.ActiveTab, so an out-of-range value
	// must not change them.
	want := []int{3, 1}
	if len(fc) != len(want) {
		t.Fatalf("borderTitleCounts() with out-of-range ActiveTab: len = %d, want %d (one entry per column)", len(fc), len(want))
	}
	for i, w := range want {
		if fc[i] != w {
			t.Errorf("borderTitleCounts()[%d] with out-of-range ActiveTab = %d, want %d (unaffected by ActiveTab)", i, fc[i], w)
		}
	}
}
