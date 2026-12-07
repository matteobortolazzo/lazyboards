package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/matteobortolazzo/lazyboards/internal/action"
	"github.com/matteobortolazzo/lazyboards/internal/cenciwatch"
	"github.com/matteobortolazzo/lazyboards/internal/config"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
)

const modalWideGoldenPath = "testdata/modal_wide.golden"

// hostileRow returns a row value that starts with a short ASCII marker (so a
// test can find the row) followed by far more wide and narrow cells than any
// modal can show.
func hostileRow(marker string) string {
	return marker + strings.Repeat("界a", 80)
}

// rowValue builds a row's text from its marker.
type rowValue func(marker string) string

// fittingRow is a row value short enough to show in full in every modal at
// the wide sizes, so the wide golden does not depend on truncation.
func fittingRow(marker string) string {
	return marker + strings.Repeat("界a", 8)
}

// modalWidthCase opens one modal the real way: a board loaded with long
// values, resized through a real tea.WindowSizeMsg, then the modal's own key.
type modalWidthCase struct {
	name string
	mode boardMode
	// marker, when set, is the prefix of a hostile row value that must show
	// up on exactly one rendered line.
	marker string
	setup  func(t *testing.T) Board
	open   func(t *testing.T, b Board) Board
}

func pressKeys(keys ...string) func(t *testing.T, b Board) Board {
	return func(t *testing.T, b Board) Board {
		t.Helper()
		return sendKeys(t, b, keys...)
	}
}

func hostileCardsBoard(t *testing.T, card provider.Card) Board {
	t.Helper()
	return newBoardWithInlineCardsAndExecutor(t, []provider.Card{card}, &action.FakeExecutor{})
}

func modalWidthCases(row rowValue) []modalWidthCase {
	twoPRs := func(marker string) provider.Card {
		return provider.Card{Number: 1, Title: "Two PRs", LinkedPRs: []provider.LinkedPR{
			{Number: 10, Title: row(marker), URL: "https://github.com/owner/repo/pull/10"},
			{Number: 11, Title: "second", URL: "https://github.com/owner/repo/pull/11"},
		}}
	}
	return []modalWidthCase{
		{name: "create", mode: createMode,
			setup: newLoadedTestBoard, open: pressKeys("n")},
		{name: "config", mode: configMode,
			setup: newLoadedTestBoard, open: pressKeys("c")},
		{name: "pr_picker", mode: prPickerMode, marker: "PRPICK",
			setup: func(t *testing.T) Board { return hostileCardsBoard(t, twoPRs("PRPICK")) },
			open:  pressKeys("p")},
		{name: "help", mode: helpMode,
			setup: newLoadedTestBoard, open: pressKeys("?")},
		{name: "comment", mode: commentMode,
			setup: func(t *testing.T) Board {
				b, _ := newActionTestBoard(t, map[string]config.Action{
					"X": {Name: row("COMMENT"), Type: "shell", Command: "note {comment}"},
				})
				return b
			},
			open: func(t *testing.T, b Board) Board { return sendKey(t, b, altKeyMsg("X")) }},
		{name: "delete", mode: deleteMode,
			setup: func(t *testing.T) Board {
				return hostileCardsBoard(t, provider.Card{Number: 1, Title: row("DELETE")})
			},
			open: pressKeys("d")},
		{name: "filter", mode: filterMode, marker: "FILTER",
			setup: func(t *testing.T) Board {
				return hostileCardsBoard(t, provider.Card{Number: 1, Title: "Card", Labels: []provider.Label{{Name: row("FILTER")}}})
			},
			open: pressKeys("f")},
		{name: "assign", mode: assignMode, marker: "ASSIGN",
			setup: func(t *testing.T) Board {
				b := NewBoard(provider.NewFakeProvider(), nil, nil, nil, "", "", "", 0, 0, "Working", false, false, nil, nil, true)
				return sendKey(t, b, boardFetchedMsg{
					board: provider.Board{Columns: []provider.Column{{Title: "Column A", Cards: []provider.Card{{Number: 1, Title: "Card"}}}}},
					collaborators: []provider.Assignee{
						{Login: row("ASSIGN")}, {Login: "other"},
					},
				})
			},
			open: pressKeys("a")},
		{name: "git_panel", mode: gitPanelMode, marker: "GITACT",
			setup: func(t *testing.T) Board {
				b, _ := newGitPanelTestBoard(t, nil, nil)
				return boardWithOverrideKeymap(t, b, map[keymap.Mode]keymap.Table{
					keymap.ModeGitPanel: {"x": keymap.ActionBinding(keymap.Action{
						Name: row("GITACT"), Type: "shell", Command: "true", Scope: "board", Order: 99,
					})},
				}, nil)
			},
			open: pressKeys("G")},
		{name: "pr_list", mode: prListMode, marker: "PRLIST",
			setup: func(t *testing.T) Board {
				return hostileCardsBoard(t, provider.Card{Number: 1, Title: "Card", LinkedPRs: []provider.LinkedPR{
					{Number: 10, Title: row("PRLIST"), URL: "https://github.com/owner/repo/pull/10"},
				}})
			},
			open: pressKeys("P")},
		{name: "milestones", mode: milestoneListMode, marker: "MST",
			setup: newLoadedTestBoard,
			open: func(t *testing.T, b Board) Board {
				b = pressKeys("m")(t, b)
				return sendKey(t, b, milestonesFetchedMsg{generation: b.milestoneList.generation, milestones: []provider.Milestone{
					{Title: row("MSTONE"), DueOn: dueDate(2030, time.January, 2), ProgressPercentage: 50, ClosedIssueCount: 1, OpenIssueCount: 1},
					{Title: "Second", ProgressPercentage: 100, ClosedIssueCount: 3},
				}})
			}},
		{name: "agents", mode: agentListMode, marker: "AGENT",
			setup: func(t *testing.T) Board {
				return newAgentListBoard(t, &action.FakeExecutor{}, []cenciwatch.WindowState{
					{Session: "dev", WindowIndex: "3", WindowName: row("AGENT"), Status: agentStatusRunning, Agent: "claude"},
				})
			},
			open: pressKeys("A")},
		{name: "dispatch", mode: dispatchMode,
			setup: newLoadedTestBoard,
			open: func(t *testing.T, b Board) Board {
				b = pressKeys("D")(t, b)
				b = sendKey(t, b, dispatchStatusMsg{repo: row("owner/"), dir: "/tmp/x", enrolled: true})
				return sendKey(t, b, dispatchRunMsg{result: "dispatched", lines: []string{strings.Repeat("skipped card because it is blocked ", 4)}})
			}},
	}
}

func (c modalWidthCase) board(t *testing.T, w, h int) Board {
	t.Helper()
	b := sendKey(t, c.setup(t), tea.WindowSizeMsg{Width: w, Height: h})
	b = c.open(t, b)
	if b.mode != c.mode {
		t.Fatalf("%s: mode after opening = %d, want %d", c.name, b.mode, c.mode)
	}
	return b
}

// boxBorders maps each border rune that can start a modal box line to the one
// that must end it.
var boxBorders = map[rune]rune{'╭': '╮', '│': '│', '╰': '╯'}

// assertModalFits checks the two acceptance invariants: no line is wider than
// the terminal, and every line of the modal box still ends in its right
// border (a clamped box that overflowed would lose it or wrap).
func assertModalFits(t *testing.T, b Board) {
	t.Helper()
	var sawTop, sawBottom bool
	for i, line := range viewLines(b) {
		if w := lipgloss.Width(line); w > b.Width {
			t.Errorf("line %d is %d cells wide, terminal is %d: %q", i, w, b.Width, line)
		}
		runes := []rune(strings.TrimSpace(line))
		if len(runes) == 0 {
			continue
		}
		want, isBox := boxBorders[runes[0]]
		if !isBox {
			t.Errorf("line %d is outside the modal box: %q", i, line)
			continue
		}
		if runes[len(runes)-1] != want {
			t.Errorf("line %d does not end with its right border %q: %q", i, string(want), line)
		}
		sawTop = sawTop || runes[0] == '╭'
		sawBottom = sawBottom || runes[0] == '╰'
	}
	if !sawTop || !sawBottom {
		t.Errorf("modal box is missing its top or bottom border (top=%v bottom=%v)", sawTop, sawBottom)
	}
}

func TestModalWidth_EveryModalFitsNarrowTerminals(t *testing.T) {
	for _, size := range []struct{ w, h int }{{44, 24}, {30, 24}} {
		for _, c := range modalWidthCases(hostileRow) {
			t.Run(fmt.Sprintf("%s/%dx%d", c.name, size.w, size.h), func(t *testing.T) {
				b := c.board(t, size.w, size.h)
				assertModalFits(t, b)
				if c.marker == "" {
					return
				}
				rows := 0
				for _, line := range viewLines(b) {
					if strings.Contains(line, c.marker) {
						rows++
					}
				}
				if rows != 1 {
					t.Errorf("hostile row %q appears on %d lines, want exactly 1 (truncated, not wrapped)", c.marker, rows)
				}
			})
		}
	}
}

// modalWideSnapshot renders every modal at sizes where each already fits.
func modalWideSnapshot(t *testing.T) string {
	t.Helper()
	var sb strings.Builder
	for _, size := range []struct{ w, h int }{{100, 30}, {80, 24}} {
		for _, c := range modalWidthCases(fittingRow) {
			sb.WriteString(fmt.Sprintf("=== %s %dx%d\n", c.name, size.w, size.h) + c.board(t, size.w, size.h).View() + "\n")
		}
	}
	return sb.String()
}

func TestModalWidth_WideModalsUnchangedFromGolden(t *testing.T) {
	want, err := os.ReadFile(modalWideGoldenPath)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if got := modalWideSnapshot(t); got != string(want) {
		t.Errorf("a modal that already fit renders differently from %s (captured before the width clamp)", modalWideGoldenPath)
	}
}

func modalCaseNamed(t *testing.T, name string, row rowValue) modalWidthCase {
	t.Helper()
	for _, c := range modalWidthCases(row) {
		if c.name == name {
			return c
		}
	}
	t.Fatalf("no modal case named %q", name)
	return modalWidthCase{}
}

// A milestone row drops its progress bar, then its due date, as the modal
// narrows, and every row shows the same columns. The thresholds follow the
// rule that the title must keep at least 12 cells: the fixed columns are 12
// (bar), 4 (percentage), 7 (counts) and 11 (due) cells with 2-cell gaps, and
// the modal's content is its width minus 4 and the terminal's width minus 2
// minus 4 once clamped.
func TestModalWidth_MilestoneColumnsDropAsTheModalNarrows(t *testing.T) {
	cases := []struct {
		termWidth        int
		wantBar, wantDue bool
	}{
		{100, true, true},
		{60, true, true},   // content 54: title is exactly 12 with every column
		{59, false, true},  // content 53: the bar goes first
		{46, false, true},  // content 40: title is exactly 12 without the bar
		{45, false, false}, // content 39: the due date goes next
		{30, false, false},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("width_%d", tc.termWidth), func(t *testing.T) {
			b := modalCaseNamed(t, "milestones", fittingRow).board(t, tc.termWidth, 24)
			assertModalFits(t, b)
			rows := 0
			for _, line := range viewLines(b) {
				if !strings.Contains(line, "%") {
					continue
				}
				rows++
				hasBar := strings.ContainsAny(line, "▓░")
				hasDue := strings.Contains(line, "2030-01-02") || strings.Contains(line, "no due date")
				if hasBar != tc.wantBar || hasDue != tc.wantDue {
					t.Errorf("row %q: bar=%v due=%v, want bar=%v due=%v", line, hasBar, hasDue, tc.wantBar, tc.wantDue)
				}
			}
			if rows != 2 {
				t.Errorf("found %d milestone rows, want 2", rows)
			}
		})
	}
}

func TestModalWidth_FilterQueryFollowsResizeWhileOpen(t *testing.T) {
	b := hostileCardsBoard(t, provider.Card{Number: 1, Title: "Card", Labels: []provider.Label{{Name: "bug"}}})
	b = sendKey(t, b, keyMsg("f"))
	if b.mode != filterMode {
		t.Fatalf("mode = %d after f, want filterMode", b.mode)
	}
	wideTop := ""
	for _, line := range viewLines(b) {
		if strings.Contains(line, "╭") {
			wideTop = strings.TrimSpace(line)
		}
	}

	b = sendKey(t, b, tea.WindowSizeMsg{Width: 44, Height: 24})
	b = typeFilterQuery(t, b, strings.Repeat("w", 100))
	assertModalFits(t, b)
	queryLines := 0
	for _, line := range viewLines(b) {
		if strings.Contains(line, "ww") {
			queryLines++
		}
	}
	if queryLines != 1 {
		t.Errorf("long query shows on %d lines at width 44, want 1 (the input scrolls instead of wrapping)", queryLines)
	}

	// Back to the original width: the box is as wide as before the resize.
	b = sendKey(t, b, tea.WindowSizeMsg{Width: 120, Height: 40})
	gotTop := ""
	for _, line := range viewLines(b) {
		if strings.Contains(line, "╭") {
			gotTop = strings.TrimSpace(line)
		}
	}
	if gotTop != wideTop {
		t.Errorf("box after resizing back = %q, want %q", gotTop, wideTop)
	}
}

func TestModalWidth_CreateModalFillsTheCompactTerminal(t *testing.T) {
	b := modalCaseNamed(t, "create", hostileRow).board(t, 44, 24)
	for _, line := range viewLines(b) {
		if strings.Contains(line, "╭") && lipgloss.Width(strings.TrimSpace(line)) != b.Width {
			t.Errorf("create box is %d cells wide, want the full %d: %q", lipgloss.Width(strings.TrimSpace(line)), b.Width, line)
		}
	}
}

func TestModalWidth_ConfigRepoInputStaysInsideTheBox(t *testing.T) {
	b := modalCaseNamed(t, "config", hostileRow).board(t, 30, 24)
	b = sendKey(t, b, tea.KeyMsg{Type: tea.KeyTab})
	typed := "owner/" + strings.Repeat("Q", 60)
	for _, r := range typed {
		b = sendKey(t, b, keyMsg(string(r)))
	}
	if got := b.config.repoInput.Value(); got != typed {
		t.Fatalf("repo input holds %q, want the typed %q (focus did not reach the input)", got, typed)
	}
	assertModalFits(t, b)
	inputLines := 0
	for _, line := range viewLines(b) {
		if strings.Contains(line, "QQ") {
			inputLines++
		}
	}
	if inputLines != 1 {
		t.Errorf("long repo value shows on %d lines at width 30, want 1 (the input scrolls instead of wrapping)", inputLines)
	}
}
