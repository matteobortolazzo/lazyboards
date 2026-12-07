package main

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
	"github.com/muesli/termenv"
)

func TestDetailFocus_LeftArrow_ReturnsFocusToCardList(t *testing.T) {
	b := newBoardWithBody(t, "Some body", "Other body")

	// Enter detail focus with 'l', then exit with left arrow.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, arrowMsg(tea.KeyLeft))

	if b.detailFocused {
		t.Error("after 'l' then Left arrow: detailFocused should be false")
	}
}

func TestView_DetailPanelShowsSelectedCard(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40
	view := b.View()

	// Detail panel should show each of the selected card's labels individually.
	selectedCard := b.Columns[b.ActiveTab].Cards[0]
	for _, label := range selectedCard.Labels {
		if !strings.Contains(view, label.Name) {
			t.Errorf("View() detail panel does not contain selected card label %q", label.Name)
		}
	}

	// After navigating down, detail should update to the new card.
	b = sendKey(t, b, keyMsg("j"))
	view = b.View()
	nextCard := b.Columns[b.ActiveTab].Cards[b.Columns[b.ActiveTab].Cursor]
	for _, label := range nextCard.Labels {
		if !strings.Contains(view, label.Name) {
			t.Errorf("View() detail panel does not contain card label %q after navigating", label.Name)
		}
	}
}

func TestView_DetailPanelShowsCardBody(t *testing.T) {
	bodyText := "This is the card description with important details."
	b := newBoardWithBody(t, bodyText, "other body")

	view := b.View()

	// The detail panel should display the body text of the selected card.
	if !strings.Contains(view, bodyText) {
		t.Errorf("View() detail panel does not contain card body %q", bodyText)
	}
}

func TestView_DetailPanelEmptyBody_NoExtraSpace(t *testing.T) {
	b := newBoardWithBody(t, "", "")

	view := b.View()

	// With an empty body, the view should still render without errors.
	// The detail panel should show the card title in frontmatter YAML format.
	if !strings.Contains(view, "title:") {
		t.Error("View() detail panel should contain 'title:' in frontmatter format")
	}

	// The card title text should still appear in the view (inside the YAML block).
	selectedCard := b.Columns[b.ActiveTab].Cards[0]
	if !strings.Contains(view, selectedCard.Title) {
		t.Errorf("View() detail panel does not contain card title %q", selectedCard.Title)
	}
}

func TestView_DetailPanelBodyUpdatesOnNavigation(t *testing.T) {
	firstBody := "Description of the first card."
	secondBody := "Description of the second card."
	b := newBoardWithBody(t, firstBody, secondBody)

	// Initially, the first card is selected.
	view := b.View()
	if !strings.Contains(view, firstBody) {
		t.Errorf("View() detail panel does not contain first card body %q", firstBody)
	}

	// Navigate down to the second card.
	b = sendKey(t, b, keyMsg("j"))
	view = b.View()

	// The second card's body should now appear.
	if !strings.Contains(view, secondBody) {
		t.Errorf("View() detail panel does not contain second card body %q after navigation", secondBody)
	}

	// The first card's body should no longer be visible (it's unique text).
	if strings.Contains(view, firstBody) {
		t.Errorf("View() detail panel still contains first card body %q after navigating away", firstBody)
	}
}

// --- Detail Panel Focus: Focus Switching ---

func TestDetailFocus_LKey_FocusesDetailPanel(t *testing.T) {
	b := newBoardWithBody(t, "Some body", "Other body")

	// Press 'l' to focus the detail panel.
	b = sendKey(t, b, keyMsg("l"))

	if !b.detailFocused {
		t.Error("after 'l': detailFocused should be true")
	}
}

func TestDetailFocus_HKey_ReturnsFocusToCardList(t *testing.T) {
	b := newBoardWithBody(t, "Some body", "Other body")

	// Enter detail focus with 'l', then exit with 'h'.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, keyMsg("h"))

	if b.detailFocused {
		t.Error("after 'l' then 'h': detailFocused should be false")
	}
}

func TestDetailFocus_Escape_ReturnsFocusToCardList(t *testing.T) {
	b := newBoardWithBody(t, "Some body", "Other body")

	// Enter detail focus with 'l', then exit with Escape.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, arrowMsg(tea.KeyEsc))

	if b.detailFocused {
		t.Error("after 'l' then Escape: detailFocused should be false")
	}
}

func TestDetailFocus_Tab_ReturnsFocusAndSwitchesColumn(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40

	initialTab := b.ActiveTab

	// Enter detail focus with 'l', then press Tab.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, arrowMsg(tea.KeyTab))

	if b.detailFocused {
		t.Error("after Tab in detail focus: detailFocused should be false")
	}
	if b.ActiveTab != initialTab+1 {
		t.Errorf("after Tab in detail focus: ActiveTab = %d, want %d", b.ActiveTab, initialTab+1)
	}
}

func TestDetailFocus_ShiftTab_ReturnsFocusAndSwitchesColumn(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40

	// Move to column 1 first so Shift+Tab can decrement.
	b = sendKey(t, b, arrowMsg(tea.KeyTab))
	if b.ActiveTab != 1 {
		t.Fatalf("precondition: ActiveTab = %d, want 1", b.ActiveTab)
	}

	// Enter detail focus with 'l', then press Shift+Tab.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, arrowMsg(tea.KeyShiftTab))

	if b.detailFocused {
		t.Error("after Shift+Tab in detail focus: detailFocused should be false")
	}
	if b.ActiveTab != 0 {
		t.Errorf("after Shift+Tab in detail focus: ActiveTab = %d, want 0", b.ActiveTab)
	}
}

// --- Detail Panel Focus: Scroll ---

func TestDetailFocus_JKey_ScrollsDown(t *testing.T) {
	// With Height=40: panelHeight=34, headerLines=3, availableBodyLines=31.
	// Need more than 31 raw lines so maxOffset > 0.
	b := newBoardWithLongBody(t, 50)

	// Record the card cursor before entering detail focus.
	cursorBefore := b.Columns[b.ActiveTab].Cursor

	// Enter detail focus, then press 'j' to scroll down.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, keyMsg("j"))

	// detailScrollOffset should increment.
	if b.detailScrollOffset < 1 {
		t.Errorf("detailScrollOffset = %d after 'j' in detail focus, want >= 1", b.detailScrollOffset)
	}

	// Card cursor should NOT change when in detail focus.
	cursorAfter := b.Columns[b.ActiveTab].Cursor
	if cursorAfter != cursorBefore {
		t.Errorf("card cursor changed from %d to %d during detail scroll, want unchanged", cursorBefore, cursorAfter)
	}
}

func TestDetailFocus_KKey_ScrollsUp(t *testing.T) {
	b := newBoardWithLongBody(t, 50)

	// Enter detail focus, scroll down twice, then scroll up once.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, keyMsg("j"))
	b = sendKey(t, b, keyMsg("j"))
	offsetAfterDown := b.detailScrollOffset

	b = sendKey(t, b, keyMsg("k"))

	if b.detailScrollOffset >= offsetAfterDown {
		t.Errorf("detailScrollOffset = %d after 'k', want less than %d", b.detailScrollOffset, offsetAfterDown)
	}
}

func TestDetailFocus_KKey_ClampsAtZero(t *testing.T) {
	b := newBoardWithBody(t, "Some body", "Other body")

	// Enter detail focus and press 'k' without scrolling down first.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, keyMsg("k"))

	if b.detailScrollOffset < 0 {
		t.Errorf("detailScrollOffset = %d after 'k' at top, want >= 0 (should not go negative)", b.detailScrollOffset)
	}
}

func TestDetailFocus_ScrollOffsetResetsOnCardChange(t *testing.T) {
	b := newBoardWithLongBody(t, 50)

	// Enter detail focus, scroll down.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, keyMsg("j"))
	b = sendKey(t, b, keyMsg("j"))

	if b.detailScrollOffset == 0 {
		t.Fatal("precondition: detailScrollOffset should be > 0 after scrolling")
	}

	// Exit detail focus with 'h', then navigate to a different card with 'j'.
	b = sendKey(t, b, keyMsg("h"))
	b = sendKey(t, b, keyMsg("j"))

	if b.detailScrollOffset != 0 {
		t.Errorf("detailScrollOffset = %d after changing card, want 0 (should reset)", b.detailScrollOffset)
	}
}

func TestDetailFocus_ScrollOffsetPreservedOnRefresh_SameCardSelected(t *testing.T) {
	b := newBoardWithLongBody(t, 50)

	// Enter detail focus, scroll down.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, keyMsg("j"))
	b = sendKey(t, b, keyMsg("j"))

	offsetBeforeRefresh := b.detailScrollOffset
	if offsetBeforeRefresh == 0 {
		t.Fatal("precondition: detailScrollOffset should be > 0 after scrolling")
	}

	// Exit detail focus and refresh, returning the same card (#1) unchanged.
	b = sendKey(t, b, keyMsg("h"))
	b = sendKey(t, b, keyMsg("r"))
	b = simulateRefreshWithCards(t, b, longBodyRefreshColumns())

	// A refresh that leaves the selected card unchanged must not yank a
	// reader back to the top of the card they were reading.
	if b.detailScrollOffset != offsetBeforeRefresh {
		t.Errorf("detailScrollOffset = %d after board refresh with same card selected, want %d (preserved)", b.detailScrollOffset, offsetBeforeRefresh)
	}
}

func TestDetailFocus_ScrollOffsetResetsOnRefresh_SelectedCardChanged(t *testing.T) {
	b := newBoardWithLongBody(t, 50)

	// Enter detail focus, scroll down.
	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, keyMsg("j"))
	b = sendKey(t, b, keyMsg("j"))

	if b.detailScrollOffset == 0 {
		t.Fatal("precondition: detailScrollOffset should be > 0 after scrolling")
	}

	// Exit detail focus and refresh with card #1 (the one being read) gone.
	b = sendKey(t, b, keyMsg("h"))
	b = sendKey(t, b, keyMsg("r"))
	b = simulateRefreshWithCards(t, b, []provider.Column{
		{Title: "Column A", Cards: []provider.Card{
			{Number: 2, Title: "Card Two", Labels: []provider.Label{{Name: "feature"}}, Body: "Other body"},
		}},
	})

	if b.detailScrollOffset != 0 {
		t.Errorf("detailScrollOffset = %d after refresh dropped the selected card, want 0 (should reset)", b.detailScrollOffset)
	}
}

// longBodyRefreshColumns mirrors the card data newBoardWithLongBody(50) builds,
// for simulating a refresh that returns the same cards unchanged.
func longBodyRefreshColumns() []provider.Column {
	var lines []string
	for i := 1; i <= 50; i++ {
		lines = append(lines, fmt.Sprintf("scroll line %d", i))
	}
	longBody := strings.Join(lines, "\n\n")
	return []provider.Column{
		{Title: "Column A", Cards: []provider.Card{
			{Number: 1, Title: "Card One", Labels: []provider.Label{{Name: "bug"}}, Body: longBody},
			{Number: 2, Title: "Card Two", Labels: []provider.Label{{Name: "feature"}}, Body: "Other body"},
		}},
	}
}

// --- Detail Panel Focus: View ---

func TestView_DetailFocused_BorderHighlighted(t *testing.T) {
	b := newBoardWithBody(t, "Some body", "Other body")

	// Enter detail focus.
	b = sendKey(t, b, keyMsg("l"))

	// When detail panel is focused, the view should render.
	// We verify that the model state is set correctly.
	if !b.detailFocused {
		t.Fatal("precondition: detailFocused should be true")
	}

	view := b.View()
	// The view should render without panic when detailFocused is true.
	if strings.TrimSpace(view) == "" {
		t.Error("View() should not be empty when detail panel is focused")
	}
}

func TestView_DetailUnfocused_BorderDim(t *testing.T) {
	b := newBoardWithBody(t, "Some body", "Other body")

	// Without entering detail focus, the default state.
	if b.detailFocused {
		t.Fatal("precondition: detailFocused should be false by default")
	}

	view := b.View()
	if strings.TrimSpace(view) == "" {
		t.Error("View() should not be empty in default (unfocused) state")
	}
}

func TestView_DetailFocused_StatusBarShowsDetailHints(t *testing.T) {
	b := newBoardWithBody(t, "Some body", "Other body")

	// Enter detail focus.
	b = sendKey(t, b, keyMsg("l"))

	view := b.View()

	// Status bar should show detail-specific hint keys and descriptions.
	if !strings.Contains(view, "j/k") {
		t.Errorf("View() in detail focus should contain key %q in status bar", "j/k")
	}
	if !strings.Contains(view, "Scroll") {
		t.Errorf("View() in detail focus should contain desc %q in status bar", "Scroll")
	}
	if !strings.Contains(view, "Back") {
		t.Errorf("View() in detail focus should contain desc %q in status bar", "Back")
	}

	// Normal-mode hint descriptions should NOT appear.
	if strings.Contains(view, "New") {
		t.Errorf("View() in detail focus should NOT contain normal hint desc %q", "New")
	}
}

func TestView_GlamourRendersMarkdown(t *testing.T) {
	markdownBody := "This has **bold** text and a list:\n- item one\n- item two"
	b := newBoardWithBody(t, markdownBody, "")

	// Enter detail focus to trigger glamour rendering.
	b = sendKey(t, b, keyMsg("l"))

	view := b.View()

	// The raw markdown syntax should NOT appear.
	if strings.Contains(view, "**bold**") {
		t.Error("View() should not contain raw markdown '**bold**' - glamour should render it")
	}

	// The word "bold" should still be present (rendered without markdown syntax).
	if !strings.Contains(view, "bold") {
		t.Error("View() should contain the word 'bold' (rendered from markdown)")
	}
}

// --- Fix: Scroll offset upper bound ---

func TestDetailFocus_JKey_ClampsAtMaxLines(t *testing.T) {
	// Use a short body so we can verify scrolling stops at the end.
	shortBody := "line one\nline two"
	b := newBoardWithBody(t, shortBody, "")

	// Enter detail focus.
	b = sendKey(t, b, keyMsg("l"))

	// Press 'j' many times (more than the number of lines).
	for i := 0; i < 100; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}

	// The offset should be capped; it should not grow unboundedly.
	// With a 2-line body, the offset should not exceed the line count.
	bodyLineCount := strings.Count(shortBody, "\n") + 1
	if b.detailScrollOffset > bodyLineCount {
		t.Errorf("detailScrollOffset = %d after excessive scrolling, want <= %d (body line count)", b.detailScrollOffset, bodyLineCount)
	}
}

// --- Fix: Tab/Shift+Tab at column boundaries ---

func TestDetailFocus_Tab_AtLastColumn_WrapsToFirst(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40

	// Navigate to the last column.
	lastCol := len(b.Columns) - 1
	for b.ActiveTab < lastCol {
		b = sendKey(t, b, arrowMsg(tea.KeyTab))
	}
	if b.ActiveTab != lastCol {
		t.Fatalf("precondition: ActiveTab = %d, want %d (last column)", b.ActiveTab, lastCol)
	}

	// Enter detail focus.
	b = sendKey(t, b, keyMsg("l"))
	if !b.detailFocused {
		t.Fatal("precondition: detailFocused should be true")
	}

	// Press Tab at the last column boundary — should wrap to first column.
	b = sendKey(t, b, arrowMsg(tea.KeyTab))

	if b.ActiveTab != 0 {
		t.Errorf("after Tab at last column: ActiveTab = %d, want 0 (should wrap to first)", b.ActiveTab)
	}
	if b.detailFocused {
		t.Error("after Tab at last column: detailFocused should be false (column switched)")
	}
}

func TestDetailFocus_ShiftTab_AtFirstColumn_WrapsToLast(t *testing.T) {
	b := newLoadedTestBoard(t)
	b.Width = 120
	b.Height = 40
	lastCol := len(b.Columns) - 1

	if b.ActiveTab != 0 {
		t.Fatalf("precondition: ActiveTab = %d, want 0 (first column)", b.ActiveTab)
	}

	// Enter detail focus.
	b = sendKey(t, b, keyMsg("l"))
	if !b.detailFocused {
		t.Fatal("precondition: detailFocused should be true")
	}

	// Press Shift+Tab at the first column boundary — should wrap to last column.
	b = sendKey(t, b, arrowMsg(tea.KeyShiftTab))

	if b.ActiveTab != lastCol {
		t.Errorf("after Shift+Tab at first column: ActiveTab = %d, want %d (should wrap to last)", b.ActiveTab, lastCol)
	}
	if b.detailFocused {
		t.Error("after Shift+Tab at first column: detailFocused should be false (column switched)")
	}
}

// --- Detail Panel Scroll Fix (#61) ---

func TestView_DetailPanel_LongBodyTruncated(t *testing.T) {
	// Build a body with 50 paragraphs (double-newline separated), which
	// glamour renders as ~100 lines — well exceeding the available panel area.
	// With Height=40: panelHeight = 40 - 6 = 34
	// The entire rendered content (frontmatter + body) scrolls as one unit,
	// so only ~34 lines of the ~100+ rendered lines should be visible.
	var lines []string
	totalBodyLines := 50
	for i := 1; i <= totalBodyLines; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	longBody := strings.Join(lines, "\n\n")
	b := newBoardWithBody(t, longBody, "")

	view := b.View()

	// The total rendered output must not exceed the terminal height.
	outputLines := strings.Split(view, "\n")
	if len(outputLines) > b.Height {
		t.Errorf("View() output has %d lines, want <= %d (terminal height)", len(outputLines), b.Height)
	}

	// Not all 50 body lines should appear in the output, since only ~31 fit.
	// The last line ("line 50") should NOT be visible at scroll offset 0.
	lastLine := fmt.Sprintf("line %d", totalBodyLines)
	if strings.Contains(view, lastLine) {
		t.Errorf("View() should not contain %q — body should be truncated to fit panel height", lastLine)
	}
}

func TestView_DetailPanel_ScrollIndicatorShown(t *testing.T) {
	// When there is more body content below the visible area,
	// the detail panel should show a down-arrow indicator.
	// Use double-newline separated paragraphs so glamour renders
	// each as a separate line (~100 rendered lines for 50 paragraphs).
	var lines []string
	for i := 1; i <= 50; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	longBody := strings.Join(lines, "\n\n")
	b := newBoardWithBody(t, longBody, "")

	view := b.View()

	// The down-arrow indicator should appear because the body is longer
	// than the available display area.
	downArrow := "\u25bc"
	if !strings.Contains(view, downArrow) {
		t.Errorf("View() should contain scroll indicator %q when body content overflows panel", downArrow)
	}
}

func TestView_DetailPanel_ScrollIndicatorHiddenAtBottom(t *testing.T) {
	// When scrolled to the very bottom of the body content,
	// the down-arrow indicator should no longer appear in the detail panel.
	// Use double-newline separated paragraphs so glamour renders enough lines.
	var lines []string
	for i := 1; i <= 50; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	longBody := strings.Join(lines, "\n\n")
	b := newBoardWithBody(t, longBody, "")

	// Enter detail focus and scroll to the bottom.
	b = sendKey(t, b, keyMsg("l"))
	for i := 0; i < 100; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}

	view := b.View()

	// Count occurrences of the down-arrow indicator in the full view.
	// The left panel may show its own scroll indicator for the card list,
	// but with only 2 cards in the column (from newBoardWithBody) and
	// Height=40 (panelHeight=34), 2 cards fit without scrolling, so the
	// left panel should show zero down-arrows.
	downArrow := "\u25bc"
	count := strings.Count(view, downArrow)
	if count > 0 {
		t.Errorf("View() contains %d scroll indicators %q after scrolling to bottom, want 0 — "+
			"detail panel should hide indicator when fully scrolled", count, downArrow)
	}
}

func TestDetailFocus_JKey_ClampsAtMaxLines_TightBound(t *testing.T) {
	// With a short 2-line body and Height=40:
	// panelHeight = 34. The entire rendered content (frontmatter + body)
	// scrolls as one unit. A 2-line body plus frontmatter renders to far
	// fewer than 34 lines, so maxOffset = 0.
	// Scrolling should have no effect — offset must stay at 0.
	shortBody := "line one\nline two"
	b := newBoardWithBody(t, shortBody, "")

	// Enter detail focus.
	b = sendKey(t, b, keyMsg("l"))

	// Press 'j' many times.
	for i := 0; i < 100; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}

	// A 2-line body fits entirely within the visible panel area
	// (Height=40 gives 31 available body lines), so there is nothing to scroll.
	if b.detailScrollOffset != 0 {
		t.Errorf("detailScrollOffset = %d after 100 'j' presses on 2-line body, want 0 "+
			"(body fits entirely in panel, nothing to scroll)", b.detailScrollOffset)
	}
}

func TestDetailFocus_JKey_ScrollsWhenRenderedLinesExceedRaw(t *testing.T) {
	// Bug: handler uses raw line count (strings.Count(body, "\n") + 1) to
	// compute maxOffset, but glamour word-wraps long paragraphs into many
	// more rendered lines. This makes maxOffset = 0 even though the view
	// shows overflow. Result: j/k scrolling is blocked.
	//
	// Build a body with few raw lines but many rendered lines.
	// Width=120 → right panel content width ≈ 69 chars.
	// Each ~500-char paragraph wraps to ~8+ rendered lines.
	var paragraphs []string
	for i := 0; i < 10; i++ {
		paragraphs = append(paragraphs, strings.Repeat("word ", 100))
	}
	// Use \n\n to ensure glamour treats them as separate paragraphs.
	longBody := strings.Join(paragraphs, "\n\n")

	// Raw line count is small: 10 paragraphs + 9 separators = 19 raw lines.
	rawLines := strings.Count(longBody, "\n") + 1
	if rawLines > 30 {
		t.Fatalf("precondition: raw line count = %d, want <= 30 (few raw lines)", rawLines)
	}

	b := newBoardWithBody(t, longBody, "")

	// Call View() to initialize the glamour renderer, matching the real
	// BubbleTea lifecycle (View runs before every Update).
	b.View()

	// Enter detail focus.
	b = sendKey(t, b, keyMsg("l"))
	if !b.detailFocused {
		t.Fatal("precondition: detailFocused should be true")
	}

	// Press 'j' several times — should actually scroll.
	for i := 0; i < 10; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}

	if b.detailScrollOffset == 0 {
		t.Error("detailScrollOffset = 0 after pressing 'j' 10 times on a body that " +
			"renders to many more lines than raw — scrolling should work")
	}
}

// --- Detail Panel Border Alignment & Up-Arrow (#65) ---

func TestDetailFocus_BorderAlignment_LongTitle(t *testing.T) {
	// A title long enough to wrap at the right panel's content width.
	// Width=80: innerWidth=78, leftTotal=78*2/5=31, rightTotal=78-31=47, rightContentWidth=45.
	// Title "#1 " + 80 chars ≈ 83 chars → wraps to ~2 lines at width 45.
	longTitle := strings.Repeat("A very long title word ", 5) // ~115 chars
	var lines []string
	for i := 1; i <= 30; i++ {
		lines = append(lines, fmt.Sprintf("body line %d", i))
	}
	body := strings.Join(lines, "\n\n")
	b := newBoardWithCustomCard(t, longTitle, []provider.Label{{Name: "bug"}}, body)

	view := b.View()

	// The rendered view should not exceed terminal height.
	outputLines := strings.Split(view, "\n")
	if len(outputLines) > b.Height {
		t.Errorf("View() has %d lines, want <= %d (terminal height); "+
			"long title wrapping causes border misalignment", len(outputLines), b.Height)
	}
}

func TestDetailFocus_ScrollUpArrow(t *testing.T) {
	// Scroll down in detail panel; up-arrow (▲) should appear.
	b := newBoardWithLongBody(t, 50)

	// Initialize glamour renderer via View().
	b.View()

	// Enter detail focus, scroll down.
	b = sendKey(t, b, keyMsg("l"))
	for i := 0; i < 5; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}

	view := b.View()
	upArrow := "\u25b2"
	if !strings.Contains(view, upArrow) {
		t.Error("View() should contain up-arrow indicator ▲ when detail panel is scrolled past top")
	}
}

func TestDetailFocus_ScrollUpArrow_NotShownAtTop(t *testing.T) {
	// At scroll offset 0, no up-arrow should appear in the detail panel.
	b := newBoardWithLongBody(t, 50)

	// Enter detail focus but don't scroll.
	b = sendKey(t, b, keyMsg("l"))

	view := b.View()
	upArrow := "\u25b2"

	// The left panel may show ▲ for the card list, but with 2 cards in
	// Height=40 they fit without scrolling. So no ▲ should appear anywhere.
	if strings.Contains(view, upArrow) {
		t.Error("View() should not contain up-arrow indicator ▲ when detail panel is at top (offset=0)")
	}
}

func TestDetailFocus_DynamicHeaderLines(t *testing.T) {
	// With a wrapping title, the max scroll offset should account for
	// extra header lines. Verify j doesn't scroll past the content.
	longTitle := strings.Repeat("A very long title word ", 5)
	var lines []string
	for i := 1; i <= 30; i++ {
		lines = append(lines, fmt.Sprintf("body line %d", i))
	}
	body := strings.Join(lines, "\n\n")
	b := newBoardWithCustomCard(t, longTitle, []provider.Label{{Name: "bug"}}, body)

	// Initialize glamour renderer.
	b.View()

	// Enter detail focus, scroll down many times.
	b = sendKey(t, b, keyMsg("l"))
	for i := 0; i < 200; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}
	maxOffset := b.detailScrollOffset

	// Scrolling one more time should not increase the offset.
	b = sendKey(t, b, keyMsg("j"))
	if b.detailScrollOffset > maxOffset {
		t.Errorf("detailScrollOffset increased past max: got %d, previous max %d", b.detailScrollOffset, maxOffset)
	}

	// Verify the view still renders within terminal bounds.
	view := b.View()
	outputLines := strings.Split(view, "\n")
	if len(outputLines) > b.Height {
		t.Errorf("View() has %d lines at max scroll, want <= %d", len(outputLines), b.Height)
	}
}

// --- Frontmatter Detail Panel (#198) ---

func TestView_DetailPanel_ShowsFrontmatterFormat(t *testing.T) {
	// The detail panel should render card metadata in a fenced YAML code block
	// (frontmatter), not as raw lipgloss-styled title/labels.
	b := newBoardWithCustomCard(t, "Fix login bug",
		[]provider.Label{{Name: "bug"}, {Name: "urgent"}}, "Some body text")

	view := b.View()

	// The frontmatter should contain a "title:" field.
	if !strings.Contains(view, "title:") {
		t.Error("View() detail panel should contain 'title:' in YAML frontmatter format")
	}

	// The frontmatter should contain a "labels:" field when labels exist.
	if !strings.Contains(view, "labels:") {
		t.Error("View() detail panel should contain 'labels:' in YAML frontmatter format")
	}

	// Each label name should appear in the rendered view.
	for _, labelName := range []string{"bug", "urgent"} {
		if !strings.Contains(view, labelName) {
			t.Errorf("View() detail panel should contain label name %q", labelName)
		}
	}

	// The card title text should appear in the view.
	if !strings.Contains(view, "Fix login bug") {
		t.Error("View() detail panel should contain the card title text")
	}

	// The body text should still appear after the frontmatter block.
	if !strings.Contains(view, "Some body text") {
		t.Error("View() detail panel should contain the card body text")
	}
}

func TestView_DetailPanel_LabelsShownAsNoneWhenEmpty(t *testing.T) {
	// A card with no labels should still show a "labels:" field with "(none)"
	// so the user knows they can add labels via the editor.
	b := newBoardWithCustomCard(t, "No label card", nil, "Body content here")

	view := b.View()

	// The frontmatter should still contain a "title:" field.
	if !strings.Contains(view, "title:") {
		t.Error("View() detail panel should contain 'title:' in YAML frontmatter")
	}

	// The "labels:" field should be present even when the card has no labels.
	if !strings.Contains(view, "labels:") {
		t.Error("View() detail panel should contain 'labels:' even when card has no labels")
	}

	// The "(none)" placeholder should appear to indicate no labels.
	if !strings.Contains(view, "(none)") {
		t.Error("View() detail panel should contain '(none)' when card has no labels")
	}

	// The body should still render.
	if !strings.Contains(view, "Body content here") {
		t.Error("View() detail panel should contain the card body text")
	}
}

func TestComposeDetailMarkdown_TitleQuotesAndBackslashesUnescaped(t *testing.T) {
	// Since the title is no longer a YAML double-quoted string, double quotes
	// and backslashes should appear as-is in the output (only markdown chars
	// are escaped). The title field uses a plain value format now.
	card := Card{
		Number: 42,
		Title:  `Fix "login" bug with path C:\Users`,
	}

	md := composeDetailMarkdown(card)

	// Double quotes should appear as-is (no YAML escaping needed).
	if !strings.Contains(md, `"login"`) {
		t.Error("composeDetailMarkdown should contain literal double quotes in title (no YAML escaping)")
	}
	// Backslashes should appear as-is (no YAML escaping needed).
	if !strings.Contains(md, `C:\Users`) {
		t.Error("composeDetailMarkdown should contain literal backslashes in title (no YAML escaping)")
	}

	// Output should use horizontal rule delimiters, not code fences.
	if !strings.Contains(md, "---") {
		t.Error("composeDetailMarkdown should use --- horizontal rule delimiters, not code fences")
	}
	if strings.Contains(md, "```") {
		t.Error("composeDetailMarkdown should not contain triple backtick code fences")
	}
}

func TestComposeDetailMarkdown_EscapesTitleMarkdownChars(t *testing.T) {
	// A title containing markdown-special characters must have them
	// backslash-escaped so glamour renders them as literal text
	// (since the frontmatter uses --- delimiters, not code fences).
	card := Card{
		Number: 10,
		Title:  "Add *bold* and _italic_ and `code` and [link] and ~strike~ support",
	}

	md := composeDetailMarkdown(card)

	// Each markdown-special character should be backslash-escaped.
	escapedChars := []struct {
		raw     string
		escaped string
	}{
		{"*bold*", `\*bold\*`},
		{"_italic_", `\_italic\_`},
		{"`code`", "\\`code\\`"},
		{"[link]", `\[link\]`},
		{"~strike~", `\~strike\~`},
	}
	for _, tc := range escapedChars {
		if !strings.Contains(md, tc.escaped) {
			t.Errorf("composeDetailMarkdown should escape %q as %q in title, got:\n%s", tc.raw, tc.escaped, md)
		}
	}

	// Output should use horizontal rule delimiters, not code fences.
	if !strings.Contains(md, "---") {
		t.Error("composeDetailMarkdown should use --- horizontal rule delimiters")
	}
	if strings.Contains(md, "```") {
		t.Error("composeDetailMarkdown should not contain triple backtick code fences")
	}
}

// --- Label Format Round-Trip (#212) ---

func TestComposeDetailMarkdown_LabelFormatRoundTrip(t *testing.T) {
	// composeDetailMarkdown produces the labels line shown in the detail panel.
	// parseFrontmatter expects "labels: bug, feature, urgent" (comma-separated).
	// If composeDetailMarkdown uses YAML array format (["bug", "feature"]),
	// parseFrontmatter will parse incorrectly, producing corrupted label names.
	card := Card{
		Number: 99,
		Title:  "Test round-trip",
		Labels: []Label{
			{Name: "bug"},
			{Name: "feature"},
			{Name: "urgent"},
		},
		Body: "Some body text",
	}

	md := composeDetailMarkdown(card)

	// Extract the title: and labels: lines from the composed output.
	var titleLine, labelsLine string
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "title:") {
			titleLine = trimmed
		}
		if strings.HasPrefix(trimmed, "labels:") {
			labelsLine = trimmed
		}
	}
	if titleLine == "" {
		t.Fatal("composeDetailMarkdown output missing 'title:' line")
	}
	if labelsLine == "" {
		t.Fatal("composeDetailMarkdown output missing 'labels:' line")
	}

	// Construct a valid frontmatter string that parseFrontmatter can process.
	// parseFrontmatter expects "---\n...\n---\n" format.
	frontmatter := "---\n" + titleLine + "\n" + labelsLine + "\n---\n"

	_, labels, _, err := parseFrontmatter(frontmatter)
	if err != nil {
		t.Fatalf("parseFrontmatter returned error: %v\nfrontmatter:\n%s", err, frontmatter)
	}

	// The parsed labels must match the original card label names exactly.
	expectedLabels := []string{"bug", "feature", "urgent"}
	if len(labels) != len(expectedLabels) {
		t.Fatalf("parseFrontmatter returned %d labels %v, want %d labels %v",
			len(labels), labels, len(expectedLabels), expectedLabels)
	}
	for i, got := range labels {
		if got != expectedLabels[i] {
			t.Errorf("label[%d] = %q, want %q (labels may contain YAML array artifacts)",
				i, got, expectedLabels[i])
		}
	}
}

func TestComposeDetailMarkdown_SingleLabelNoYAMLArray(t *testing.T) {
	// A single label should be output in plain comma-separated format,
	// not wrapped in YAML array syntax (["bug"]).
	card := Card{
		Number: 1,
		Title:  "Single label card",
		Labels: []Label{
			{Name: "bug"},
		},
	}

	md := composeDetailMarkdown(card)

	// Extract the labels line.
	var labelsLine string
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "labels:") {
			labelsLine = trimmed
			break
		}
	}
	if labelsLine == "" {
		t.Fatal("composeDetailMarkdown output missing 'labels:' line")
	}

	// The labels line should NOT contain YAML array brackets or quoted label names.
	if strings.Contains(labelsLine, "[") || strings.Contains(labelsLine, "]") {
		t.Errorf("labels line contains YAML array brackets: %q, want plain comma-separated format", labelsLine)
	}
	if strings.Contains(labelsLine, `"bug"`) {
		t.Errorf("labels line contains YAML-quoted label %q: %q, want unquoted format", `"bug"`, labelsLine)
	}

	// The labels line should be in plain comma-separated format.
	if labelsLine != "labels: bug" {
		t.Errorf("labels line = %q, want %q", labelsLine, "labels: bug")
	}
}

func TestComposeDetailMarkdown_LabelsUseCommaSeparatedFormat(t *testing.T) {
	// Labels appear as raw names in comma-separated format, without
	// YAML escaping or markdown escaping applied by composeDetailMarkdown.
	// Note: comma-containing labels are a known limitation of the comma-separated
	// format (they would split into multiple labels on round-trip), so this test
	// uses labels without commas but with other special characters.
	//
	// composeDetailMarkdown sorts labels case-insensitively alphabetically
	// (#477), so the expected order below is derived from the fixture's own
	// names via the same fold sort, not hardcoded to input/encounter order.
	rawLabels := []string{`label"with"quotes`, `label\with\backslash`, "label]breaks-array", "*important*"}
	card := Card{
		Number: 7,
		Title:  "Test card",
		Labels: []Label{
			{Name: rawLabels[0]},
			{Name: rawLabels[1]},
			{Name: rawLabels[2]},
			{Name: rawLabels[3]},
		},
	}

	md := composeDetailMarkdown(card)

	// Extract the labels line.
	var labelsLine string
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "labels:") {
			labelsLine = trimmed
			break
		}
	}
	if labelsLine == "" {
		t.Fatal("composeDetailMarkdown output missing 'labels:' line")
	}

	wantLabels := make([]string, len(rawLabels))
	copy(wantLabels, rawLabels)
	sort.SliceStable(wantLabels, func(i, j int) bool {
		return strings.ToLower(wantLabels[i]) < strings.ToLower(wantLabels[j])
	})

	// Labels should appear sorted, in comma-separated format (no escaping).
	expectedLine := "labels: " + strings.Join(wantLabels, ", ")
	if labelsLine != expectedLine {
		t.Errorf("labels line = %q, want %q", labelsLine, expectedLine)
	}

	// Output should NOT contain code fences (uses --- delimiters).
	if strings.Contains(md, "```") {
		t.Error("composeDetailMarkdown should not contain triple backtick code fences")
	}

	// Round-trip: the labels line must survive parseFrontmatter correctly.
	// Extract the title line to construct valid frontmatter.
	var titleLine string
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "title:") {
			titleLine = trimmed
			break
		}
	}
	if titleLine == "" {
		t.Fatal("composeDetailMarkdown output missing 'title:' line")
	}

	frontmatter := "---\n" + titleLine + "\n" + labelsLine + "\n---\n"
	_, parsedLabels, _, err := parseFrontmatter(frontmatter)
	if err != nil {
		t.Fatalf("parseFrontmatter returned error: %v\nfrontmatter:\n%s", err, frontmatter)
	}

	if len(parsedLabels) != len(wantLabels) {
		t.Fatalf("parseFrontmatter returned %d labels %v, want %d labels %v",
			len(parsedLabels), parsedLabels, len(wantLabels), wantLabels)
	}
	for i, got := range parsedLabels {
		if got != wantLabels[i] {
			t.Errorf("round-trip label[%d] = %q, want %q", i, got, wantLabels[i])
		}
	}
}

// --- Title Padding & Labels None (#217) ---

func TestView_DetailPanel_TitlePaddingConsistent(t *testing.T) {
	// The title: and labels: lines in the detail panel should start at the
	// same column (no extra leading spaces on one but not the other).
	card := Card{
		Number: 5,
		Title:  "Fix padding bug",
		Labels: []Label{{Name: "bug"}, {Name: "ui"}},
		Body:   "Some body text",
	}

	md := composeDetailMarkdown(card)

	// Extract the title: and labels: lines.
	var titleLine, labelsLine string
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "title:") && titleLine == "" {
			titleLine = line // preserve original indentation
		}
		if strings.HasPrefix(trimmed, "labels:") && labelsLine == "" {
			labelsLine = line // preserve original indentation
		}
	}
	if titleLine == "" {
		t.Fatal("composeDetailMarkdown output missing 'title:' line")
	}
	if labelsLine == "" {
		t.Fatal("composeDetailMarkdown output missing 'labels:' line")
	}

	// Count leading spaces on each line.
	titleIndent := len(titleLine) - len(strings.TrimLeft(titleLine, " "))
	labelsIndent := len(labelsLine) - len(strings.TrimLeft(labelsLine, " "))
	if titleIndent != labelsIndent {
		t.Errorf("title line indent = %d, labels line indent = %d, want equal padding", titleIndent, labelsIndent)
	}
}

func TestComposeDetailMarkdown_LabelsNoneWhenEmpty(t *testing.T) {
	// A card with no labels should produce a labels: (none) line
	// so the user can see labels are supported and add them in the editor.
	card := Card{
		Number: 3,
		Title:  "No labels card",
		Body:   "Body text",
	}

	md := composeDetailMarkdown(card)

	if !strings.Contains(md, "labels: (none)") {
		t.Errorf("composeDetailMarkdown should contain 'labels: (none)' for cards without labels, got:\n%s", md)
	}
}

// --- Assignee Display in Detail Panel ---

func TestView_DetailPanel_ShowsAssignees(t *testing.T) {
	// A card with two assignees should display both login names in the detail panel.
	b := newBoardWithAssignees(t, "alice", "bob")

	view := b.View()

	if !strings.Contains(view, "alice") {
		t.Error("View() detail panel should contain assignee login 'alice'")
	}
	if !strings.Contains(view, "bob") {
		t.Error("View() detail panel should contain assignee login 'bob'")
	}
	// The assignees field label should appear.
	if !strings.Contains(view, "assignees:") {
		t.Error("View() detail panel should contain 'assignees:' field label")
	}
}

func TestView_DetailPanel_NoAssignees_ShowsNone(t *testing.T) {
	// A card with no assignees should show "(none)" for the assignees field.
	b := newBoardWithAssignees(t)

	view := b.View()

	// The assignees field should still be present.
	if !strings.Contains(view, "assignees:") {
		t.Error("View() detail panel should contain 'assignees:' even when card has no assignees")
	}
}

func TestComposeDetailMarkdown_AssigneesField(t *testing.T) {
	// composeDetailMarkdown should include an "assignees:" field with comma-separated logins.
	card := Card{
		Number: 5,
		Title:  "Assigned card",
		Assignees: []Assignee{
			{Login: "alice"},
			{Login: "bob"},
		},
		Body: "Some body",
	}

	md := composeDetailMarkdown(card)

	if !strings.Contains(md, "assignees:") {
		t.Errorf("composeDetailMarkdown should contain 'assignees:' field, got:\n%s", md)
	}
	if !strings.Contains(md, "alice") {
		t.Errorf("composeDetailMarkdown should contain assignee login 'alice', got:\n%s", md)
	}
	if !strings.Contains(md, "bob") {
		t.Errorf("composeDetailMarkdown should contain assignee login 'bob', got:\n%s", md)
	}
}

func TestComposeDetailMarkdown_NoAssignees_ShowsNone(t *testing.T) {
	// A card with no assignees should produce an "assignees: (none)" line.
	card := Card{
		Number: 3,
		Title:  "Unassigned card",
		Body:   "Body text",
	}

	md := composeDetailMarkdown(card)

	if !strings.Contains(md, "assignees: (none)") {
		t.Errorf("composeDetailMarkdown should contain 'assignees: (none)' for cards without assignees, got:\n%s", md)
	}
}

// --- Milestone Display in Detail Panel ---

func TestComposeDetailMarkdown_MilestoneField(t *testing.T) {
	// composeDetailMarkdown should include a "milestone:" field with the
	// card's milestone title, when present.
	card := Card{
		Number:    5,
		Title:     "Card with milestone",
		Milestone: "v1.0",
		Body:      "Some body",
	}

	md := composeDetailMarkdown(card)

	if !strings.Contains(md, "milestone: v1.0") {
		t.Errorf("composeDetailMarkdown should contain 'milestone: v1.0', got:\n%s", md)
	}
}

func TestComposeDetailMarkdown_NoMilestone_ShowsNone(t *testing.T) {
	// A card with no milestone should produce a "milestone: (none)" line.
	card := Card{
		Number: 3,
		Title:  "Card without milestone",
		Body:   "Body text",
	}

	md := composeDetailMarkdown(card)

	if !strings.Contains(md, "milestone: (none)") {
		t.Errorf("composeDetailMarkdown should contain 'milestone: (none)' for cards without a milestone, got:\n%s", md)
	}
}

func TestComposeDetailMarkdown_EscapesMilestoneMarkdownChars(t *testing.T) {
	// A milestone title containing markdown-special characters must have
	// them backslash-escaped, mirroring the title field's escaping, since a
	// milestone title is the same kind of free-text GitHub input.
	card := Card{
		Number:    11,
		Title:     "Card with special milestone",
		Milestone: "v1.0 *beta*",
	}

	md := composeDetailMarkdown(card)

	if !strings.Contains(md, `milestone: v1.0 \*beta\*`) {
		t.Errorf("composeDetailMarkdown should escape markdown chars in milestone, got:\n%s", md)
	}
}

// --- Created Date in Detail Panel ---

func TestComposeDetailMarkdown_CreatedField(t *testing.T) {
	// composeDetailMarkdown should include a "created:" field with the
	// card's creation date, formatted as YYYY-MM-DD.
	card := Card{
		Number:    5,
		Title:     "Card with created date",
		CreatedAt: time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC),
		Body:      "Some body",
	}

	md := composeDetailMarkdown(card)

	if !strings.Contains(md, "created: 2026-01-15") {
		t.Errorf("composeDetailMarkdown should contain 'created: 2026-01-15', got:\n%s", md)
	}
}

func TestComposeDetailMarkdown_NoCreatedAt_ShowsUnknown(t *testing.T) {
	// A card with a zero-value CreatedAt should show "created: (unknown)"
	// rather than a zero-time string.
	card := Card{
		Number: 3,
		Title:  "Card without created date",
		Body:   "Body text",
	}

	md := composeDetailMarkdown(card)

	if !strings.Contains(md, "created: (unknown)") {
		t.Errorf("composeDetailMarkdown should contain 'created: (unknown)' when CreatedAt is zero, got:\n%s", md)
	}
}

func TestDetailFocus_PKey_OpensLinkedPR(t *testing.T) {
	b, fe := newBoardWithPRsAndExecutor(t)

	// Move to the card with exactly one linked PR, then focus the detail panel.
	b = sendKey(t, b, keyMsg("j"))
	b = sendKey(t, b, keyMsg("l"))
	if !b.detailFocused {
		t.Fatal("precondition: detail panel should be focused after 'l'")
	}

	b = sendKey(t, b, keyMsg("p"))

	if len(fe.OpenURLCalls) != 1 {
		t.Fatalf("OpenURL called %d times, want 1", len(fe.OpenURLCalls))
	}
	if fe.OpenURLCalls[0] != "https://github.com/owner/repo/pull/10" {
		t.Errorf("OpenURL called with %q, want the linked PR URL", fe.OpenURLCalls[0])
	}
}

func TestDetailFocus_PKey_MultiplePRs_OpensPicker(t *testing.T) {
	b, _ := newBoardWithPRsAndExecutor(t)

	// Move to the card with two linked PRs, then focus the detail panel.
	b = sendKey(t, b, keyMsg("j"))
	b = sendKey(t, b, keyMsg("j"))
	b = sendKey(t, b, keyMsg("l"))

	b = sendKey(t, b, keyMsg("p"))

	if b.mode != prPickerMode {
		t.Errorf("after 'p' on a card with two PRs: mode = %d, want prPickerMode (%d)", b.mode, prPickerMode)
	}

	// Escaping the picker must keep the detail panel focused.
	b = sendKey(t, b, arrowMsg(tea.KeyEsc))
	if b.mode != normalMode {
		t.Errorf("after Esc from PR picker: mode = %d, want normalMode (%d)", b.mode, normalMode)
	}
	if !b.detailFocused {
		t.Error("after Esc from PR picker opened via detail panel, detail panel should still be focused")
	}
}

// --- Detail Panel Hardwrap of Overlong Glamour Lines (#453) ---
//
// Glamour never breaks long unbreakable tokens (e.g. a long URL); a rendered
// line can come out wider than the detail panel's content width. Two
// downstream consumers assume glamour output never exceeds contentWidth:
// the final style.Width(contentWidth).Height(panelHeight).Render() call
// silently re-wraps overlong lines a second time (with ANSI state open,
// corrupting styling), and the scroll/height math counts glamour lines
// assuming one rendered line == one terminal row, which becomes wrong once
// lipgloss re-wraps. Both symptoms are checked below by forcing a color
// profile (per docs/terminal-rendering.md) so glamour/lipgloss actually
// apply styling instead of silently degrading to plain text.

// longOverflowURLBody builds a card body containing ten short filler
// paragraphs followed by a markdown list item with a long, unbreakable URL.
// Glamour word-wraps most of the URL but still emits one raw line 8 cells
// wider than the ~69-cell detail panel content width at Width=120 (matches
// the real-world reported bug). The ten filler paragraphs bring the raw
// rendered line count to just under panelHeight (34) with no scrolling
// required, so the extra display row lipgloss inserts when it re-wraps that
// one overlong line pushes the panel's total rendered height past
// panelHeight — this precise sizing is required to surface the bug; slack
// at the bottom of an under-full panel would otherwise silently absorb the
// extra row.
func longOverflowURLBody() string {
	var paragraphs []string
	for i := 1; i <= 10; i++ {
		paragraphs = append(paragraphs, fmt.Sprintf("body line %d", i))
	}
	longURLLine := "- <https://github.com/owner/repo/blob/16f29800fd2681bdf3eb4ccffe38be3baec6b/skills/thing/SKILL.md>"
	paragraphs = append(paragraphs, longURLLine)
	return strings.Join(paragraphs, "\n\n")
}

func TestView_DetailPanel_LongURL_DoesNotGrowPanelHeight(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	longBoard := newBoardWithBody(t, longOverflowURLBody(), "short body")
	shortBoard := newBoardWithBody(t, "short body", "short body")

	longView := longBoard.View()
	shortView := shortBoard.View()

	longLines := strings.Split(longView, "\n")
	shortLines := strings.Split(shortView, "\n")

	// The detail panel's rendered height must not grow just because its body
	// contains an overlong, unbreakable token: a second lipgloss re-wrap of
	// an overlong glamour line inflates the panel beyond panelHeight, making
	// the right panel's border extend past the left panel's. (A per-line
	// lipgloss.Width() <= b.Width assertion is deliberately not included
	// here: lipgloss's own style.Width() call already forces every line to
	// the requested width regardless of this fix, so it would pass even with
	// the hardwrap fix reverted and guard nothing.)
	if len(longLines) != len(shortLines) {
		t.Errorf("View() with a long-URL body has %d output lines, want %d (same as a short body) — "+
			"an overlong glamour line is forcing lipgloss to re-wrap and grow the panel height",
			len(longLines), len(shortLines))
	}
}

// scrollOverflowURLBody builds a card body with 40 filler paragraphs
// followed by a markdown list item with a long, unbreakable URL, all as the
// LAST content — enough raw content to require many 'j' presses to scroll to
// the bottom (unlike longOverflowURLBody, which is sized to fit near
// panelHeight with no scrolling). The long URL wraps to extra display rows
// (via ansi.Hardwrap) that a scroll bound computed from the un-hardwrapped
// line count would not know about, stranding the wrapped tail below the
// reachable scroll offset.
func scrollOverflowURLBody() string {
	var paragraphs []string
	for i := 1; i <= 40; i++ {
		paragraphs = append(paragraphs, fmt.Sprintf("body line %d", i))
	}
	longURLLine := "- <https://github.com/owner/repo/blob/16f29800fd2681bdf3eb4ccffe38be3baec6b/skills/thing/SKILL.md>"
	paragraphs = append(paragraphs, longURLLine)
	return strings.Join(paragraphs, "\n\n")
}

func TestDetailFocus_JKey_ReachesHardwrappedTailAtMaxScroll(t *testing.T) {
	// Bug: scrollDetailDown (update.go) independently recomputes rendered
	// line count from renderBody() WITHOUT the ansi.Hardwrap step that
	// viewCardDetail (view.go) applies. When a long unbreakable URL forces
	// lipgloss to add extra display rows beyond what scrollDetailDown
	// counted, its maxOffset caps scrolling short of the view's real
	// maxOffset — the wrapped tail of the URL can never be scrolled into
	// view, even though the view still shows a down-arrow "more content"
	// indicator claiming otherwise.
	b := newBoardWithBody(t, scrollOverflowURLBody(), "short body")

	// Call View() to initialize the glamour renderer, matching the real
	// BubbleTea lifecycle (View runs before every Update).
	b.View()

	// Enter detail focus and scroll all the way down.
	b = sendKey(t, b, keyMsg("l"))
	if !b.detailFocused {
		t.Fatal("precondition: detailFocused should be true")
	}
	for i := 0; i < 300; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}

	view := b.View()

	// The tail of the wrapped URL (its filename, split by ansi.Hardwrap onto
	// its own display row past the raw, un-hardwrapped line count) must be
	// reachable once scrolled to the bottom.
	if !strings.Contains(view, "SKILL.") {
		t.Errorf("View() at max scroll offset (%d) does not contain %q — "+
			"the hardwrapped tail of the long URL is unreachable because the "+
			"scroll bound was computed from a smaller, un-hardwrapped line count",
			b.detailScrollOffset, "SKILL.")
	}

	// The down-arrow "more content below" indicator must not still be shown
	// once truly at the bottom.
	downArrow := "▼"
	if strings.Contains(view, downArrow) {
		t.Errorf("View() at max scroll offset (%d) still shows the down-arrow "+
			"indicator %q — the view believes there is more content below the "+
			"scroll bound that j/k can never reach", b.detailScrollOffset, downArrow)
	}
}

// --- Sanitize Untrusted Terminal Control Sequences (#469) ---
//
// card.Body is untrusted GitHub content. composeDetailMarkdown must sanitize
// it before glamour ever sees it, so both the successful-render path and the
// error/fallback path (which returns composeDetailMarkdown's output
// verbatim) are free of ANSI/OSC/CSI escape sequences and lone control
// bytes. Ordering matters: annotateBodyRefs injects its own "\[a\]" labels
// after sanitization runs, so those labels must survive untouched.

func TestComposeDetailMarkdown_SanitizesControlSequencesBeforeAnnotatingRefs(t *testing.T) {
	card := Card{
		Number: 1,
		Title:  "Card with malicious body",
		Body:   "see #12 \x1b[31mRED\x1b[0m",
	}

	md := composeDetailMarkdown(card)

	if strings.ContainsRune(md, '\x1b') {
		t.Errorf("composeDetailMarkdown() = %q, want no ESC (0x1b) byte", md)
	}
	if strings.ContainsRune(md, '\x07') {
		t.Errorf("composeDetailMarkdown() = %q, want no BEL (0x07) byte", md)
	}
	if !strings.Contains(md, "RED") {
		t.Errorf("composeDetailMarkdown() = %q, want visible text %q retained", md, "RED")
	}
	// annotateBodyRefs must still have run on the sanitized body: the #12
	// reference should carry its persistent "\[a\]" label.
	if !strings.Contains(md, `#12 \[a\]`) {
		t.Errorf("composeDetailMarkdown() = %q, want #12 reference annotated with %q label", md, `\[a\]`)
	}
}

func TestRenderBody_FallbackPath_SanitizesMaliciousBody(t *testing.T) {
	// Force the fallback (raw-return) branch of renderBody by clearing the
	// cached glamour renderer, which is otherwise lazily (re-)initialized by
	// renderDetailLines during normal View() calls.
	original := cachedGlamourRenderer
	cachedGlamourRenderer = nil
	t.Cleanup(func() { cachedGlamourRenderer = original })

	card := Card{
		Number: 1,
		Title:  "Card with malicious body",
		Body:   "see #12 \x1b[31mRED\x1b[0m raw bell \x07 end",
	}

	out := renderBody(composeDetailMarkdown(card))

	if strings.ContainsRune(out, '\x1b') {
		t.Errorf("renderBody() fallback output = %q, want no ESC (0x1b) byte", out)
	}
	if strings.ContainsRune(out, '\x07') {
		t.Errorf("renderBody() fallback output = %q, want no BEL (0x07) byte", out)
	}
	if !strings.Contains(out, "RED") {
		t.Errorf("renderBody() fallback output = %q, want visible text %q retained", out, "RED")
	}
}

// TestComposeDetailMarkdown_SanitizesControlSequencesInTitleLabelsAndMilestone
// covers the same GitHub-sourced-untrusted-content gap for card.Title, label
// names, and card.Milestone -- composeDetailMarkdown already sanitized
// card.Body (above), but title/labels/milestone were only markdown-escaped
// (or not escaped at all for labels), which does not strip terminal control
// bytes. A malicious title/label/milestone must not leak raw ESC/BEL bytes
// into the rendered markdown, while still keeping the visible text.
func TestComposeDetailMarkdown_SanitizesControlSequencesInTitleLabelsAndMilestone(t *testing.T) {
	card := Card{
		Number: 1,
		Title:  "\x1b[31mRED\x1b[0m title",
		Labels: []Label{
			{Name: "\x1b[31mRED\x1b[0m-label"},
		},
		Milestone: "\x1b[31mRED\x1b[0m milestone",
	}

	md := composeDetailMarkdown(card)

	if strings.ContainsRune(md, '\x1b') {
		t.Errorf("composeDetailMarkdown() = %q, want no ESC (0x1b) byte", md)
	}
	if strings.ContainsRune(md, '\x07') {
		t.Errorf("composeDetailMarkdown() = %q, want no BEL (0x07) byte", md)
	}
	if !strings.Contains(md, "RED title") {
		t.Errorf("composeDetailMarkdown() = %q, want visible title text %q retained", md, "RED title")
	}
	if !strings.Contains(md, "RED-label") {
		t.Errorf("composeDetailMarkdown() = %q, want visible label text %q retained", md, "RED-label")
	}
	if !strings.Contains(md, "RED milestone") {
		t.Errorf("composeDetailMarkdown() = %q, want visible milestone text %q retained", md, "RED milestone")
	}
}

// TestComposeDetailMarkdown_SanitizesControlSequencesInAssigneeLogins covers
// the same GitHub-sourced-untrusted-content gap for card.Assignees[].Login --
// composeDetailMarkdown joins assignee logins into the "assignees:"
// frontmatter line without sanitization. A malicious login must not leak raw
// ESC/BEL/C1 control bytes into the rendered markdown, while still keeping
// the visible username text.
func TestComposeDetailMarkdown_SanitizesControlSequencesInAssigneeLogins(t *testing.T) {
	card := Card{
		Number: 1,
		Title:  "clean title",
		Assignees: []Assignee{
			{Login: "\x1b[31mRED\x1b[0m"},
			{Login: "bel\x07user"},
			{Login: "\x9buser"},
		},
	}

	md := composeDetailMarkdown(card)

	if strings.ContainsRune(md, '\x1b') {
		t.Errorf("composeDetailMarkdown() = %q, want no ESC (0x1b) byte", md)
	}
	if strings.ContainsRune(md, '\x07') {
		t.Errorf("composeDetailMarkdown() = %q, want no BEL (0x07) byte", md)
	}
	if strings.ContainsRune(md, '\x9b') {
		t.Errorf("composeDetailMarkdown() = %q, want no C1 control byte 0x9b", md)
	}
	if !strings.Contains(md, "RED") {
		t.Errorf("composeDetailMarkdown() = %q, want visible assignee text %q retained", md, "RED")
	}
	if !strings.Contains(md, "beluser") {
		t.Errorf("composeDetailMarkdown() = %q, want visible assignee text %q retained", md, "beluser")
	}
	if !strings.Contains(md, "user") {
		t.Errorf("composeDetailMarkdown() = %q, want visible assignee text %q retained", md, "user")
	}
}

// extractFrontmatterLine returns the trimmed line in md starting with prefix
// (e.g. "labels:" or "assignees:"), or fails the test if no such line exists.
func extractFrontmatterLine(t *testing.T, md, prefix string) string {
	t.Helper()
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, prefix) {
			return trimmed
		}
	}
	t.Fatalf("composeDetailMarkdown output missing %q line, got:\n%s", prefix, md)
	return ""
}

// TestComposeDetailMarkdown_LabelsAndAssigneesSortedAlphabeticallyCaseInsensitive
// covers #477: the "labels:" and "assignees:" detail-panel fields must list
// entries in case-insensitive alphabetical order (no pins apply here), while
// remaining sanitized (mirrors the malicious-content coverage above -- this
// fixture reuses that same control-sequence payload to prove sorting doesn't
// regress sanitization).
func TestComposeDetailMarkdown_LabelsAndAssigneesSortedAlphabeticallyCaseInsensitive(t *testing.T) {
	rawLabels := []string{"zebra", "\x1b[31mApple\x1b[0m", "mango"}
	rawLogins := []string{"zack", "\x1b[31mAmy\x1b[0m", "bob"}

	card := Card{
		Number: 1,
		Title:  "Card with mixed-case labels and assignees",
		Labels: []Label{
			{Name: rawLabels[0]}, {Name: rawLabels[1]}, {Name: rawLabels[2]},
		},
		Assignees: []Assignee{
			{Login: rawLogins[0]}, {Login: rawLogins[1]}, {Login: rawLogins[2]},
		},
	}

	md := composeDetailMarkdown(card)

	if strings.ContainsRune(md, '\x1b') {
		t.Errorf("composeDetailMarkdown() = %q, want no ESC (0x1b) byte (sorting must not bypass sanitization)", md)
	}

	// Derive the expected order from the raw (pre-sanitize) fixture values,
	// then sanitize each entry the same way composeDetailMarkdown does, per
	// the documented "sort raw names, sanitize per entry after" order.
	wantLabels := make([]string, len(rawLabels))
	copy(wantLabels, rawLabels)
	sort.SliceStable(wantLabels, func(i, j int) bool {
		return strings.ToLower(wantLabels[i]) < strings.ToLower(wantLabels[j])
	})
	for i, l := range wantLabels {
		wantLabels[i] = sanitizeControlSequences(l)
	}
	wantLabelsLine := "labels: " + strings.Join(wantLabels, ", ")

	wantLogins := make([]string, len(rawLogins))
	copy(wantLogins, rawLogins)
	sort.SliceStable(wantLogins, func(i, j int) bool {
		return strings.ToLower(wantLogins[i]) < strings.ToLower(wantLogins[j])
	})
	for i, l := range wantLogins {
		wantLogins[i] = sanitizeControlSequences(l)
	}
	wantAssigneesLine := "assignees: " + strings.Join(wantLogins, ", ")

	labelsLine := extractFrontmatterLine(t, md, "labels:")
	assigneesLine := extractFrontmatterLine(t, md, "assignees:")

	if labelsLine != wantLabelsLine {
		t.Errorf("labels line = %q, want %q", labelsLine, wantLabelsLine)
	}
	if assigneesLine != wantAssigneesLine {
		t.Errorf("assignees line = %q, want %q", assigneesLine, wantAssigneesLine)
	}
}

// --- Detail Panel Focus: Page (mobile key-bar gaps, 6/9) ---

// scrollDetailToBottom presses j until the offset stops moving and returns the
// offset the line-by-line scroll bound allows.
func scrollDetailToBottom(t *testing.T, b Board) int {
	t.Helper()
	b = sendKey(t, b, keyMsg("l"))
	for i := 0; i < 500; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}
	return b.detailScrollOffset
}

func TestDetailFocus_PageDown_ScrollsOnePageLessOneLine(t *testing.T) {
	b := newBoardWithLongBody(t, 50)
	panelHeight, _, _ := b.layoutDimensions()

	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, arrowMsg(tea.KeyPgDown))

	if want := panelHeight - 1; b.detailScrollOffset != want {
		t.Errorf("detailScrollOffset = %d after pgdown, want %d (panel height %d less one line of overlap)", b.detailScrollOffset, want, panelHeight)
	}
}

func TestDetailFocus_PageDownThenUp_ReturnsToTop(t *testing.T) {
	b := newBoardWithLongBody(t, 50)

	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, arrowMsg(tea.KeyPgDown))
	if b.detailScrollOffset == 0 {
		t.Fatal("precondition: pgdown should have scrolled")
	}
	b = sendKey(t, b, arrowMsg(tea.KeyPgUp))

	if b.detailScrollOffset != 0 {
		t.Errorf("detailScrollOffset = %d after pgdown then pgup, want 0", b.detailScrollOffset)
	}
}

func TestDetailFocus_PageUp_ClampsAtZero(t *testing.T) {
	b := newBoardWithLongBody(t, 50)

	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, arrowMsg(tea.KeyPgUp))

	if b.detailScrollOffset != 0 {
		t.Errorf("detailScrollOffset = %d after pgup at the top, want 0", b.detailScrollOffset)
	}
}

func TestDetailFocus_PageDown_StopsAtTheBoundLineScrollingUses(t *testing.T) {
	b := newBoardWithLongBody(t, 50)
	bottom := scrollDetailToBottom(t, b)
	if bottom == 0 {
		t.Fatal("precondition: the long body should be scrollable")
	}

	b = sendKey(t, b, keyMsg("l"))
	for i := 0; i < 50; i++ {
		b = sendKey(t, b, arrowMsg(tea.KeyPgDown))
	}

	if b.detailScrollOffset != bottom {
		t.Errorf("detailScrollOffset = %d after paging past the end, want the line-scroll bound %d", b.detailScrollOffset, bottom)
	}
	if !strings.Contains(b.View(), "scroll line 50") {
		t.Error("the last body line is not visible after paging to the end")
	}
}

func TestDetailFocus_PageDown_ShortBodyIsNoOp(t *testing.T) {
	b := newBoardWithBody(t, "Short body", "Other body")

	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, arrowMsg(tea.KeyPgDown))

	if b.detailScrollOffset != 0 {
		t.Errorf("detailScrollOffset = %d after pgdown on a short body, want 0", b.detailScrollOffset)
	}
}

func TestDetailFocus_PageKeys_RemapToF1F2AndUnbind(t *testing.T) {
	b := newBoardWithLongBody(t, 50)
	b = boardWithOverrideKeymap(t, b, map[keymap.Mode]keymap.Table{
		keymap.ModeDetail: {
			"pgdown": keymap.UnboundBinding(),
			"f1":     keymap.CommandBinding(keymap.CommandDetailPageDown),
			"f2":     keymap.CommandBinding(keymap.CommandDetailPageUp),
		},
	}, nil)

	b = sendKey(t, b, keyMsg("l"))
	b = sendKey(t, b, arrowMsg(tea.KeyPgDown))
	if b.detailScrollOffset != 0 {
		t.Errorf("detailScrollOffset = %d after the unbound pgdown, want 0", b.detailScrollOffset)
	}
	b = sendKey(t, b, arrowMsg(tea.KeyF1))
	if b.detailScrollOffset == 0 {
		t.Fatal("remapped f1 (detail.page_down) did not scroll")
	}
	b = sendKey(t, b, arrowMsg(tea.KeyF2))
	if b.detailScrollOffset != 0 {
		t.Errorf("detailScrollOffset = %d after remapped f2 (detail.page_up), want 0", b.detailScrollOffset)
	}
}
