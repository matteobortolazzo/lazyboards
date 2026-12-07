package main

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/action"
	"github.com/matteobortolazzo/lazyboards/internal/config"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
)

// customMenuYAML declares one action per scope plus a terminal, a {comment},
// a window and a two-key sequence action, all loaded through the real
// config.Load -> ResolveKeymap pipeline. Fake board: card 1 has no linked PR,
// card 2 has one, card 3 has several.
const customMenuYAML = `columns:
  - name: New
  - name: Refined
  - name: Implementing
keymaps:
  normal:
    B:
      name: Open board
      type: url
      scope: board
      url: "https://example.test/{repo_owner}/{repo_name}"
    C:
      name: Echo title
      type: shell
      command: "echo {title}"
    W:
      name: Serve branch
      type: shell
      scope: pr
      command: "cd {pr_branch}"
    T:
      name: Terminal test
      type: shell
      terminal: true
      command: "echo {title}"
    K:
      name: Note it
      type: shell
      command: "echo {comment} {number}"
    X:
      name: Window serve
      type: shell
      command: "go run ."
      window: "card-{number}"
    "Z x":
      name: Sequence action
      type: url
      url: "https://example.test/seq/{number}"
`

func newCustomMenuBoard(t *testing.T, yaml string) (Board, *action.FakeExecutor) {
	t.Helper()
	return newConfigLoadedActionTestBoard(t, yaml)
}

// menuCustomLabels returns the labels of the leading rows before the first
// separator: the Custom actions group.
func menuCustomLabels(b Board) []string {
	var out []string
	for _, it := range b.actionMenu.items {
		if it.label == "" {
			break
		}
		out = append(out, it.label)
	}
	return out
}

func downN(t *testing.T, b Board, n int) Board {
	t.Helper()
	for i := 0; i < n; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}
	return b
}

func TestActionMenu_CustomActions_RowsFollowScopeAndLinkedPRState(t *testing.T) {
	empty := provider.Board{Columns: []provider.Column{{Title: "New"}}}
	cases := []struct {
		name         string
		prepare      func(t *testing.T, b Board) Board
		wantPRAction bool
		wantCard     bool
	}{
		{"card without a linked PR", func(t *testing.T, b Board) Board { return b }, false, true},
		{"card with a linked PR", func(t *testing.T, b Board) Board { return downN(t, b, 1) }, true, true},
		{"empty column", func(t *testing.T, b Board) Board { return sendKey(t, b, boardFetchedMsg{board: empty}) }, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := newCustomMenuBoard(t, customMenuYAML)
			b = openActionMenu(t, tc.prepare(t, b))
			labels := menuCustomLabels(b)

			has := func(name string) bool {
				for _, l := range labels {
					if l == name {
						return true
					}
				}
				return false
			}
			if !has("Open board") {
				t.Errorf("board-scope action missing: %v", labels)
			}
			if has("Echo title") != tc.wantCard {
				t.Errorf("card-scope action listed = %v, want %v (labels %v)", has("Echo title"), tc.wantCard, labels)
			}
			if has("Serve branch") != tc.wantPRAction {
				t.Errorf("pr-scope action listed = %v, want %v (labels %v)", has("Serve branch"), tc.wantPRAction, labels)
			}
		})
	}
}

func TestActionMenu_CustomActions_FirstInTheMenuInHintBarOrder(t *testing.T) {
	b, _ := newCustomMenuBoard(t, customMenuYAML)
	b = downN(t, b, 1)
	var want []string
	for _, h := range b.inlineActionHints(keymap.ModeNormal) {
		want = append(want, h.Desc)
	}
	b = openActionMenu(t, b)

	got := menuCustomLabels(b)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("custom rows = %v, want the hint bar's order %v", got, want)
	}
	if b.actionMenu.items[0].label != got[0] {
		t.Errorf("menu does not start with the custom group: %v", menuLabels(b))
	}
	if sep := b.actionMenu.items[len(got)]; sep.label != "" {
		t.Errorf("custom group is not followed by a separator, got %+v", sep)
	}
	if next := b.actionMenu.items[len(got)+1]; next.binding.Kind != keymap.BindingCommand {
		t.Errorf("custom group is not followed by the built-in groups, got %+v", next)
	}
	for _, it := range b.actionMenu.items[:len(got)] {
		if it.key == "" {
			t.Errorf("custom row %q has no key column", it.label)
		}
	}
}

// customOutcome flattens everything observable about running an action: the
// board state the menu parity matrix already compares, the executor's
// recorded calls and the PR picker's pending action.
func customOutcome(b Board, cmd tea.Cmd, fe *action.FakeExecutor) string {
	state := snapshotMenuState(b, cmd)
	execCmds(cmd)
	pending := ""
	if b.pendingPRAction != nil {
		pending = b.pendingPRAction.action.Name
	}
	return fmt.Sprintf("%+v shell=%q urls=%q terminal=%q pending=%q", state, fe.RunShellCalls, fe.OpenURLCalls, fe.ShellCommandCalls, pending)
}

func TestActionMenu_CustomActions_RunMatchesKeyPress(t *testing.T) {
	insideTmuxEnv(t)
	cases := []struct {
		name  string
		label string
		key   string
		down  int
	}{
		{"board scope", "Open board", "B", 0},
		{"card scope", "Echo title", "C", 1},
		{"pr scope, one linked PR", "Serve branch", "W", 1},
		{"pr scope, several linked PRs opens the picker", "Serve branch", "W", 2},
		{"terminal action", "Terminal test", "T", 0},
		{"comment action runs without Alt", "Note it", "K", 0},
		{"window action", "Window serve", "X", 0},
		{"key sequence", "Sequence action", "Z x", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			viaMenu, menuFE := newCustomMenuBoard(t, customMenuYAML)
			viaMenu = openActionMenu(t, downN(t, viaMenu, tc.down))
			viaMenu, menuCmd := runMenuRow(t, viaMenu, tc.label)
			got := customOutcome(viaMenu, menuCmd, menuFE)

			direct, directFE := newCustomMenuBoard(t, customMenuYAML)
			direct, directCmd := pressSequence(t, downN(t, direct, tc.down), tc.key)
			want := customOutcome(direct, directCmd, directFE)

			if got != want {
				t.Errorf("running %q from the menu =\n%s\nwant the key press's\n%s", tc.label, got, want)
			}
			if len(menuFE.RunShellCalls)+len(menuFE.OpenURLCalls)+len(menuFE.ShellCommandCalls) == 0 && viaMenu.mode != prPickerMode {
				t.Errorf("running %q did nothing observable: the parity comparison would pass vacuously", tc.label)
			}
		})
	}
}

func TestActionMenu_CustomActions_ColumnOverlayAndColumnUnbind(t *testing.T) {
	yaml := `columns:
  - name: New
  - name: Refined
  - name: Implementing
keymaps:
  normal:
    G:
      name: Global action
      type: shell
      scope: board
      command: "echo global"
  columns:
    New:
      Z:
        name: New only
        type: shell
        scope: board
        command: "echo new"
      G: ~
    Refined:
      Z:
        name: Refined only
        type: shell
        scope: board
        command: "echo refined"
`
	b, fe := newCustomMenuBoard(t, yaml)

	b = openActionMenu(t, b)
	if got := strings.Join(menuCustomLabels(b), "|"); got != "New only" {
		t.Errorf("New column rows = %q, want only the column's own action (its unbind removes the global row)", got)
	}
	b, cmd := runMenuRow(t, b, "New only")
	execCmds(cmd)
	if len(fe.RunShellCalls) != 1 || fe.RunShellCalls[0] != "echo new" {
		t.Errorf("RunShellCalls = %v, want the column overlay's command", fe.RunShellCalls)
	}

	b = sendKey(t, b, arrowMsg(tea.KeyTab))
	b = openActionMenu(t, b)
	if got := strings.Join(menuCustomLabels(b), "|"); got != "Global action|Refined only" {
		t.Errorf("Refined column rows = %q, want the global action then the column's own", got)
	}
}

func TestActionMenu_CustomActions_DetailOriginUnionWithOriginWinning(t *testing.T) {
	yaml := `keymaps:
  normal:
    N:
      name: Normal N
      type: shell
      scope: board
      command: "echo normal-n"
    S:
      name: Normal only
      type: shell
      scope: board
      command: "echo normal-only"
    H:
      name: Shadowed by detail command
      type: shell
      scope: board
      command: "echo shadowed"
  detail:
    N:
      name: Detail N
      type: shell
      scope: board
      command: "echo detail-n"
    H: card.close
`
	b, fe := newCustomMenuBoard(t, yaml)
	b = sendKey(t, b, keyMsg("l"))
	b = openActionMenu(t, b)

	if got, want := strings.Join(menuCustomLabels(b), "|"), "Detail N|Normal only"; got != want {
		t.Errorf("custom rows from the detail origin = %q, want %q (origin inline actions first, then the normal-table ones it does not shadow)", got, want)
	}

	b, cmd := runMenuRow(t, b, "Normal only")
	execCmds(cmd)
	if len(fe.RunShellCalls) != 1 || fe.RunShellCalls[0] != "echo normal-only" {
		t.Errorf("RunShellCalls = %v, want the normal-table action to run from the detail screen", fe.RunShellCalls)
	}
	if !b.detailFocused {
		t.Errorf("detailFocused = false after running an action from the detail screen, want it kept")
	}
}

func TestActionMenu_CustomActions_HostileNamesRenderAsOneCleanLine(t *testing.T) {
	yaml := "keymaps:\n  normal:\n    H:\n      name: \"Deploy\\n\\e[31mEVIL\\e[0m\\u202e\"\n      type: shell\n      scope: board\n      command: \"echo hi\"\n    I:\n      name: \"\\u202e\"\n      type: shell\n      scope: board\n      command: \"echo bidi-only\"\n"
	b, fe := newCustomMenuBoard(t, yaml)
	b = openActionMenu(t, b)

	for _, it := range b.actionMenu.items[:len(menuCustomLabels(b))] {
		if strings.ContainsAny(it.label, "\n\r\x1b\u202e") {
			t.Errorf("row label %q still carries control or bidi characters", it.label)
		}
	}
	lines := viewLines(b)
	var matches int
	for _, line := range lines {
		if strings.Contains(line, "Deploy") {
			matches++
		}
	}
	if matches != 1 {
		t.Errorf("hostile action rendered on %d lines, want exactly one", matches)
	}
	if strings.Contains(strings.Join(lines, "\n"), "\u202e") {
		t.Errorf("a bidi override survived into the rendered menu")
	}

	// A name that sanitizes to nothing must not turn into a separator row that
	// the cursor skips: the action stays reachable.
	if got := len(menuCustomLabels(b)); got != 2 {
		t.Fatalf("custom group has %d selectable rows (%v), want both actions", got, menuLabels(b))
	}
	var emptyNamed actionMenuItem
	for _, it := range b.actionMenu.items {
		if it.binding.Action.Command == "echo bidi-only" {
			emptyNamed = it
		}
	}
	if emptyNamed.label == "" {
		t.Fatalf("the empty-named action has no selectable row: %v", b.actionMenu.items)
	}
	b, cmd := runMenuRow(t, b, emptyNamed.label)
	execCmds(cmd)
	if len(fe.RunShellCalls) != 1 || fe.RunShellCalls[0] != "echo bidi-only" {
		t.Errorf("RunShellCalls = %v, want the empty-named action to run", fe.RunShellCalls)
	}
}

func TestActionMenu_CustomActions_StaleRowIsASilentNoOp(t *testing.T) {
	removedCard := provider.Board{Columns: []provider.Column{{Title: "New"}}}
	noPR := provider.Board{Columns: []provider.Column{{Title: "New", Cards: []provider.Card{
		{Number: 2, Title: "Data model"},
	}}}}
	cases := []struct {
		name    string
		down    int
		label   string
		refresh provider.Board
	}{
		{"card removed by a refresh", 0, "Echo title", removedCard},
		{"linked PR removed by a refresh", 1, "Serve branch", noPR},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, fe := newCustomMenuBoard(t, customMenuYAML)
			b = openActionMenu(t, downN(t, b, tc.down))
			b = focusMenuRow(t, b, tc.label)

			b.refreshing = true
			b = sendKey(t, b, boardFetchedMsg{board: tc.refresh})
			if b.mode != actionMenuMode {
				t.Fatalf("mode after the refresh = %d, want the menu to stay open", b.mode)
			}
			before := statusLine(b)
			b, cmd := runMenuRow(t, b, tc.label)
			execCmds(cmd)

			if len(fe.RunShellCalls)+len(fe.OpenURLCalls)+len(fe.ShellCommandCalls) != 0 {
				t.Errorf("stale row ran something: shell %v urls %v", fe.RunShellCalls, fe.OpenURLCalls)
			}
			if b.mode != normalMode {
				t.Errorf("mode = %d, want normalMode", b.mode)
			}
			if b.pendingPRAction != nil {
				t.Errorf("stale pr-scope row left a pending PR action")
			}
			if got := statusLine(b); got != before {
				t.Errorf("status = %q, want it unchanged (%q): a refused stale row is silent", got, before)
			}
		})
	}
}

func TestActionMenu_CustomActions_UntrustedLocalShellActionHasNoRow(t *testing.T) {
	yaml := `keymaps:
  normal:
    S:
      name: Local shell
      type: shell
      scope: board
      command: "echo local-evil"
    U:
      name: Local url
      type: url
      scope: board
      url: "https://example.test/ok"
`
	_, localPath := writeTrustCleanupConfigs(t, "", yaml)
	cfg, err := config.Load(localPath+".missing-global", localPath, config.Trust{})
	if err != nil {
		t.Fatalf("config.Load() returned unexpected error: %v", err)
	}
	p := provider.NewFakeProvider()
	fe := &action.FakeExecutor{}
	b := loadFromFakeProvider(t, configLoadedBoard(t, cfg, p, fe), p)
	b = openActionMenu(t, b)

	got := menuCustomLabels(b)
	if strings.Join(got, "|") != "Local url" {
		t.Errorf("custom rows = %v, want only the non-shell action: the trust strip must keep applying", got)
	}
	for _, line := range viewLines(b) {
		if strings.Contains(ansi.Strip(line), "Local shell") {
			t.Errorf("stripped shell action rendered in the menu: %q", line)
		}
	}
}
