package main

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
)

// wantMetaSeparator is the spec's separator between the parts of the merged
// metadata line.
const wantMetaSeparator = " · "

func openBlocker(n int) provider.Blocker {
	return provider.Blocker{Number: n, State: "OPEN"}
}

// metaCards are cards with every combination of the parts the compact layout
// merges onto one line, with titles long enough to wrap over several rows.
func metaCards(n int) []provider.Card {
	cards := make([]provider.Card, n)
	for i := range cards {
		c := provider.Card{
			Number: i + 1,
			Title:  fmt.Sprintf("Card %d has a deliberately long title that wraps across several rows of a phone", i+1),
		}
		switch i % 5 {
		case 1:
			c.SubIssueCount, c.SubIssueCompleted = 3, 1
		case 2:
			c.BlockedByCount, c.Blockers = 1, []provider.Blocker{openBlocker(6068)}
			c.ParentNumber = 7
		case 3:
			c.BlockedByCount, c.Blockers = 2, []provider.Blocker{openBlocker(11), openBlocker(12)}
			c.BlockingCount = 2
			c.SubIssueCount, c.SubIssueCompleted = 4, 2
		case 4:
			c.SubIssueCount, c.SubIssueCompleted = 3, 1
			c.ParentNumber = 7
			c.BlockedByCount, c.Blockers = 1, []provider.Blocker{openBlocker(6068)}
			c.BlockingCount = 2
		}
		cards[i] = c
	}
	return cards
}

// cardRowsOf returns the rendered body rows of the card numbered n: its first
// row and the rows through its last non-blank row, ANSI-stripped.
func cardRowsOf(t *testing.T, b Board, n int) []string {
	t.Helper()
	lines := viewLines(b)
	for _, s := range renderedCardRows(b) {
		if s.number == n {
			return lines[s.first : s.last+1]
		}
	}
	t.Fatalf("card #%d is not rendered:\n%s", n, strings.Join(lines, "\n"))
	return nil
}

func TestCompactCards_StatusPartsMergeOntoOneLineStructureFirstThenDependencies(t *testing.T) {
	b := newTouchBoard(t, metaCards(8), 44, 40, true)
	g := b.glyphs()
	cases := []struct {
		card int
		want string
	}{
		{2, fmt.Sprintf("%s 1/3", g.subIssueParent)}, // one part: the part itself
		{3, fmt.Sprintf("%s #7%s%s #6068", g.subIssueChild, wantMetaSeparator, g.blockedBy)},
		{4, fmt.Sprintf("%s 2/4%s%s #11 #12%s%s 2", g.subIssueParent, wantMetaSeparator, g.blockedBy, wantMetaSeparator, g.blocking)},
		{5, fmt.Sprintf("%s 1/3%s%s #7%s%s #6068%s%s 2", g.subIssueParent, wantMetaSeparator, g.subIssueChild, wantMetaSeparator, g.blockedBy, wantMetaSeparator, g.blocking)},
	}
	for _, tc := range cases {
		rows := cardRowsOf(t, b, tc.card)
		meta := rows[len(rows)-1]
		indent := len(fmt.Sprintf("#%d ", tc.card))
		if want := strings.Repeat(" ", indent) + tc.want; strings.TrimRight(meta, " ") != want {
			t.Errorf("card #%d metadata line = %q, want %q", tc.card, strings.TrimRight(meta, " "), want)
		}
		for _, r := range rows[:len(rows)-1] {
			if strings.Contains(r, wantMetaSeparator) {
				t.Errorf("card #%d: title row %q carries the merged line's separator", tc.card, r)
			}
		}
	}
	// A card with no part has no metadata line at all.
	rows := cardRowsOf(t, b, 1)
	last := rows[len(rows)-1]
	for _, glyph := range []string{b.glyphs().blockedBy, b.glyphs().blocking, b.glyphs().subIssueParent, b.glyphs().subIssueChild} {
		if strings.Contains(last, glyph) {
			t.Errorf("card #1 has no status parts but its last row is %q", last)
		}
	}
}

func TestCompactCards_MergedLineIsOneRowPerCard(t *testing.T) {
	b := newTouchBoard(t, metaCards(8), 44, 40, true)
	columnNames := []string{"Col A", "Col B", "Col C"}
	for _, card := range b.Columns[0].Cards {
		text, prefix := cardDisplayText(card, columnNames, b.workingLabel, b.glyphs())
		title := len(wrapTitle(text, b.Width, prefix))
		parts := 0
		for _, on := range []bool{card.BlockedByCount > 0, card.BlockingCount > 0, card.SubIssueCount > 0, card.ParentNumber > 0} {
			if on {
				parts++
			}
		}
		want := title
		if parts > 0 {
			want++
		}
		if got := b.cardLineCount(card, b.Width, columnNames); got != want {
			t.Errorf("card #%d: cardLineCount = %d, want %d (title %d rows + one metadata line for %d parts)", card.Number, got, want, title, parts)
		}
	}
}

func TestCompactCards_WideLayoutKeepsSeparateLines(t *testing.T) {
	b := newTouchBoard(t, metaCards(8), 100, 40, true)
	if b.compact() {
		t.Fatal("100 columns should be the two-pane layout")
	}
	if view := strings.Join(viewLines(b), "\n"); strings.Contains(view, wantMetaSeparator) {
		t.Errorf("wide layout merged status parts onto one line:\n%s", view)
	}
	columnNames := []string{"Col A", "Col B", "Col C"}
	card := b.Columns[0].Cards[3] // blocked-by, blocking and sub-issue count
	text, prefix := cardDisplayText(card, columnNames, b.workingLabel, b.glyphs())
	_, leftWidth, _ := b.layoutDimensions()
	want := len(wrapTitle(text, leftWidth, prefix)) + 3
	if got := b.cardLineCount(card, leftWidth, columnNames); got != want {
		t.Errorf("wide cardLineCount = %d, want %d (title + three separate status lines)", got, want)
	}
}

// hostileBlockerCard blocks on many open issues in repos with hostile names.
func hostileBlockerCard() provider.Card {
	hostile := []string{
		"someone-else/a-repository-name-that-keeps-going-and-going",
		"x/\x1b[31mred\x1b[0m-and\nnewline-💥💥💥💥-日本語日本語日本語",
		"o/r",
		strings.Repeat("w", 80) + "/" + strings.Repeat("z", 80),
	}
	var blockers []provider.Blocker
	for i := 0; i < 12; i++ {
		blockers = append(blockers, provider.Blocker{Number: 1000000 + i, State: "OPEN", RepoNameWithOwner: hostile[i%len(hostile)]})
	}
	return provider.Card{
		Number: 9, Title: "Hostile", BlockedByCount: 12, Blockers: blockers,
		BlockingCount: 123456, SubIssueCount: 99999, SubIssueCompleted: 88888, ParentNumber: 7777777,
	}
}

func TestCompactCards_MergedLineNeverWiderThanTheTerminal(t *testing.T) {
	for w := 20; w < compactWidthThreshold; w++ {
		for _, card := range []provider.Card{
			hostileBlockerCard(),
			{Number: 1, Title: "t", BlockedByCount: 500, BlockingCount: 600, SubIssueCount: 7, SubIssueCompleted: 3},
			{Number: 2, Title: "t", BlockedByCount: 12345678},
			{Number: 3, Title: "t", BlockingCount: 123456789012},
			{Number: 4, Title: "t", ParentNumber: 1234567890123},
		} {
			b := newTouchBoard(t, []provider.Card{card}, w, 40, true)
			lines := viewLines(b)
			if len(lines) != b.Height-1 {
				t.Fatalf("width %d card #%d: %d view lines, want %d", w, card.Number, len(lines), b.Height-1)
			}
			for y, line := range lines {
				if lw := ansi.StringWidth(line); lw > w {
					t.Fatalf("width %d card #%d: line %d is %d cells wide: %q", w, card.Number, y, lw, line)
				}
			}
			columnNames := []string{"Col A", "Col B", "Col C"}
			text, prefix := cardDisplayText(b.Columns[0].Cards[0], columnNames, b.workingLabel, b.glyphs())
			if want, got := len(wrapTitle(text, w, prefix))+1, b.cardLineCount(b.Columns[0].Cards[0], w, columnNames); got != want {
				t.Fatalf("width %d card #%d: cardLineCount = %d, want the title rows plus exactly one metadata row (%d)", w, card.Number, got, want)
			}
			// A line that wrapped would draw more rows than cardLineCount says.
			if rows := cardRowsOf(t, b, card.Number); len(rows) != b.cardLineCount(b.Columns[0].Cards[0], w, columnNames) {
				t.Fatalf("width %d card #%d: drew %d rows, cardLineCount = %d (the metadata line wrapped):\n%s",
					w, card.Number, len(rows), b.cardLineCount(b.Columns[0].Cards[0], w, columnNames), strings.Join(rows, "\n"))
			}
		}
	}
}

// blankRowsBetweenCards returns, for each pair of consecutive rendered cards,
// how many blank body rows separate them.
func blankRowsBetweenCards(b Board) []int {
	spans := renderedCardRows(b)
	var gaps []int
	for i := 1; i < len(spans); i++ {
		gaps = append(gaps, spans[i].first-spans[i-1].last-1)
	}
	return gaps
}

func TestCompactCards_BlankRowSeparatesCardsOnlyOnTallTerminals(t *testing.T) {
	for height := compactBarMinHeight - 4; height <= 44; height++ {
		b := newTouchBoard(t, metaCards(12), 44, height, true)
		gaps := blankRowsBetweenCards(b)
		if len(gaps) == 0 {
			t.Fatalf("height %d: fewer than two cards rendered", height)
		}
		want := 0
		if height >= compactTallBarMinHeight {
			want = 1
		}
		for i, g := range gaps {
			if g != want {
				t.Errorf("height %d: %d blank rows between cards %d and %d, want %d", height, g, i+1, i+2, want)
			}
		}
	}
}

func TestCompactCards_NoBlankRowBeforeTheFirstCardOrAfterTheLast(t *testing.T) {
	// Ten one-row cards need 10 + 9 rows with a single separator between each
	// pair. At height 25 the body is exactly 19 rows: they fit with no scroll
	// indicator only if no separator is counted after the last card.
	b := newTouchBoard(t, numberedCards(10), 44, 25, true)
	if rows := b.compactRows(); rows.bodyH != 19 {
		t.Fatalf("body is %d rows, the test needs 19", rows.bodyH)
	}
	lines := viewLines(b)
	body := lines[1:20]
	if strings.TrimSpace(body[0]) != "#1 Task 1" {
		t.Errorf("first body row = %q, want the first card with no blank row above it", body[0])
	}
	if strings.TrimSpace(body[18]) != "#10 Task 10" {
		t.Errorf("last body row = %q, want the last card exactly filling the body", body[18])
	}
	for _, line := range body {
		if strings.TrimSpace(line) == "▼" || strings.TrimSpace(line) == "▲" {
			t.Errorf("scroll indicator %q shown although every card fits", line)
		}
	}

	// One row less and the list scrolls: a ▼ directly under the last visible
	// card, never a blank row between them.
	b = newTouchBoard(t, numberedCards(10), 44, 24, true)
	body = viewLines(b)[1:19]
	down := -1
	for y, line := range body {
		if strings.TrimSpace(line) == "▼" {
			down = y
		}
	}
	if down <= 0 || strings.TrimSpace(body[down-1]) == "" {
		t.Errorf("▼ at body row %d with %q above it, want a card row directly above", down, body[max(0, down-1)])
	}
}

func TestCompactCards_ViewHeightInvariantAndCardHeightsAgreeWithTheRender(t *testing.T) {
	for height := compactBarMinHeight; height <= 44; height++ {
		b := newTouchBoard(t, metaCards(20), 44, height, true)
		columnNames := []string{"Col A", "Col B", "Col C"}
		for pos := 0; pos < 20; pos++ {
			if lines := viewLines(b); len(lines) != height-1 {
				t.Fatalf("height %d cursor %d: %d view lines, want %d", height, pos, len(lines), height-1)
			}
			for _, s := range renderedCardRows(b) {
				card := b.Columns[0].Cards[s.number-1]
				if got, want := s.last-s.first+1, b.cardLineCount(card, b.Width, columnNames); got != want {
					t.Fatalf("height %d cursor %d: card #%d drew %d rows, cardLineCount = %d", height, pos, s.number, got, want)
				}
			}
			b = sendKey(t, b, arrowMsg(tea.KeyDown))
		}
	}
}

func TestCompactCards_CursorStaysVisibleThroughTheWholeList(t *testing.T) {
	for _, height := range []int{compactBarMinHeight, 20, compactTallBarMinHeight, 25, 33, 40} {
		b := newTouchBoard(t, metaCards(25), 44, height, true)
		visible := func(b Board) bool {
			for _, s := range renderedCardRows(b) {
				if s.number == b.Columns[0].Cursor+1 {
					return true
				}
			}
			return false
		}
		for i := 0; i < 24; i++ {
			if !visible(b) {
				t.Fatalf("height %d: card #%d (cursor %d, scroll %d) is not drawn going down:\n%s",
					height, b.Columns[0].Cursor+1, b.Columns[0].Cursor, b.Columns[0].ScrollOffset, strings.Join(viewLines(b), "\n"))
			}
			b = sendKey(t, b, arrowMsg(tea.KeyDown))
		}
		for i := 0; i < 24; i++ {
			b = sendKey(t, b, arrowMsg(tea.KeyUp))
			if !visible(b) {
				t.Fatalf("height %d: card #%d (cursor %d, scroll %d) is not drawn going up:\n%s",
					height, b.Columns[0].Cursor+1, b.Columns[0].Cursor, b.Columns[0].ScrollOffset, strings.Join(viewLines(b), "\n"))
			}
		}
	}
}

// TestCompactCards_TapSweepWithSeparators sweeps every body row at every scroll
// position on terminals tall enough for blank separator rows: a row of a card
// opens exactly that card; a separator, an indicator or a spare row is inert.
func TestCompactCards_TapSweepWithSeparators(t *testing.T) {
	for height := compactTallBarMinHeight; height <= 32; height++ {
		sweepEveryRow(t, newTouchBoard(t, wrappingCards(30), 44, height, true))
	}
	for height := compactTallBarMinHeight; height <= 34; height += 2 {
		sweepEveryRow(t, newTouchBoard(t, metaCards(30), 44, height, true))
	}
}

func TestCompactCards_TapOnASeparatorRowDoesNothing(t *testing.T) {
	b := newTouchBoard(t, metaCards(6), 44, 40, true)
	spans := renderedCardRows(b)
	if len(spans) < 3 {
		t.Fatalf("rendered %d cards, want at least 3", len(spans))
	}
	tested := 0
	for i := 1; i < len(spans); i++ {
		for y := spans[i-1].last + 1; y < spans[i].first; y++ {
			tested++
			if after := sendKey(t, b, tapMsg(4, y)); tapState(after) != tapState(b) {
				t.Errorf("tap on separator row %d (between #%d and #%d) changed %s -> %s", y, spans[i-1].number, spans[i].number, tapState(b), tapState(after))
			}
		}
	}
	if tested == 0 {
		t.Fatal("no separator rows were rendered, so nothing was tested")
	}
}

func TestCompactCards_FilteredListSeparatesAndHitTestsToo(t *testing.T) {
	b := newTouchBoard(t, wrappingCards(8), 44, 40, true)
	setActiveFilters(&b, filterSelection{itemType: filterByLabel, value: "docs"})
	spans := renderedCardRows(b)
	if len(spans) != 4 {
		t.Fatalf("rendered %d cards, want the 4 docs cards", len(spans))
	}
	for i := 1; i < len(spans); i++ {
		if gap := spans[i].first - spans[i-1].last - 1; gap != 1 {
			t.Errorf("%d blank rows between filtered cards %d and %d, want 1", gap, i, i+1)
		}
	}
	for i, s := range spans {
		got := sendKey(t, b, tapMsg(4, s.last))
		if got.Columns[0].Cursor != i || !got.detailFocused {
			t.Errorf("tap on the last row of filtered card #%d: cursor = %d detail=%v, want %d and the detail screen", s.number, got.Columns[0].Cursor, got.detailFocused, i)
		}
	}
}
