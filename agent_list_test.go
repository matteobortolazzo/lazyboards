package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/action"
	"github.com/matteobortolazzo/lazyboards/internal/cenciwatch"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
	"github.com/muesli/termenv"
)

// Captured from Watch with two Core v0.1.23 sessions joined over local pipes.
const watchCoreCapture = `{"localModeSupport":true,"stageAgentSupport":true,"timestamp":"2026-12-14T10:36:23Z","windows":null,"summary":{"total":0,"idle":0,"running":0,"done":0,"stopped":0,"need_input":0,"failed":0,"escalated":0},"dispatch":{"enabled":false,"daemon_running":true,"pass_running":false,"last_dispatched":0,"last_skipped":0},"herdr":{"stale":false,"refreshed_at":"2026-12-14T10:36:23Z","total":2,"attention":1,"machines":[{"name":"local","local":true,"state":"connected","stale":false,"total":1,"attention":0,"agents":[{"id":"03a5a47a559a2a07b44c071097fa8a73","terminal":"t1","agent":"claude-code","name":"claude-code","status":"working","helper":false,"stale":false}]},{"name":"box","local":false,"state":"connected","stale":false,"total":1,"attention":1,"agents":[{"repo_key":"9878039a5961a553f8a3ead67c246caa","id":"3e927a5327577eb51ae75f98b6d5be44","terminal":"box/t1","agent":"codex","name":"42-implement","status":"working","helper":false,"stale":false},{"repo_key":"9878039a5961a553f8a3ead67c246caa","id":"6998f93020ca4033fa55257a5e110ae6","terminal":"box/t1","agent":"codex","name":"codex","status":"blocked","helper":true,"stale":false}]}]}}`

func coreAgents(t *testing.T) *cenciwatch.StateSnapshot {
	t.Helper()
	var s cenciwatch.StateSnapshot
	if err := json.Unmarshal([]byte(watchCoreCapture), &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

func watchUpdate(t *testing.T, b Board, msg tea.Msg) Board {
	t.Helper()
	m, cmd := b.Update(msg)
	if cmd == nil {
		t.Fatalf("%T did not resume watching or schedule a retry", msg)
	}
	return m.(Board)
}

func TestFinishedHerdrTurnLeavesBoard(t *testing.T) {
	// Watch 2.145.19 keeps a completed turn in windows after Core drops
	// the terminal. Use a board fixture ticket in place of the observed one.
	const snapshot = `{"windows":[
		{"window_name":"42-implement-abcdef12","agent":"claude","status":"done","owned":"herdr","herdr_terminal":"t3","herdr_finished":true},
		{"window_name":"7-review","session":"dev","window_index":"1","agent":"codex","status":"done"}
	],"summary":{"total":2,"done":2},"herdr":{"machines":[{"name":"local","local":true,"state":"connected","agents":[]}]}}`
	var s cenciwatch.StateSnapshot
	if err := json.Unmarshal([]byte(snapshot), &s); err != nil {
		t.Fatal(err)
	}
	b := newAgentListBoard(t, &action.FakeExecutor{}, nil)
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: &s})
	if _, _, done, _, _, _ := b.agentCounts(); done != 1 {
		t.Errorf("done count = %d, want only the open window", done)
	}
	if v := b.View(); strings.Contains(v, "claude") || !strings.Contains(v, "codex") {
		t.Errorf("expected only the open window's badge: %s", v)
	}
	if v := sendKey(t, b, keyMsg("A")).View(); strings.Contains(v, "42-implement") || !strings.Contains(v, "7-review") {
		t.Errorf("unexpected Agents list: %s", v)
	}
	if msg := sendKeys(t, b, "g", "a").statusBar.message; !strings.Contains(msg, "No agent windows for #42") {
		t.Errorf("jump to closed tab: %q", msg)
	}
	if len(s.Windows) != 2 || s.Summary.Done != 2 || s.Windows[0].WindowName != "42-implement-abcdef12" {
		t.Fatal("display changed the operational snapshot")
	}
}

func TestCoreAgentsInsideTmux(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, nil)
	b.tmuxSession = "dev"
	s := coreAgents(t)
	s.Windows = threeWindows()[1:]
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	b = sendKey(t, b, keyMsg("A"))
	view := b.View()
	if strings.Contains(view, "claude-code  claud") {
		t.Fatal("terminal repeated its client as a truncated label")
	}
	for _, want := range []string{"dev:5", "▶ t1", "! box/t1", "42-implement", "+1 helper"} {
		if !strings.Contains(view, want) {
			t.Errorf("missing %q in %s", want, view)
		}
	}
	running, input, done, failed, stopped, idle := b.agentCounts()
	if running != 1 || input != 1 || idle != 1 || done+failed+stopped != 0 || strings.Contains(view, "scratch") {
		t.Fatalf("wrong session or duplicate helper in %s", view)
	}
	if b.agentSessionBusy(42) || b.resolveWindowName(42, "Review") == "42-implement" || len(s.Windows) != 2 {
		t.Fatal("Core rows reached the cleanup or shell-action snapshot")
	}
	b = sendKeys(t, b, "j", "j")
	dir := t.TempDir()
	for _, k := range []string{"CENCI_SOCKET_DIR", "XDG_STATE_HOME", "TMPDIR", "PATH"} {
		t.Setenv(k, dir)
	}
	m, cmd := b.Update(arrowMsg(tea.KeyEnter))
	if cmd == nil || m.(Board).mode != normalMode || m.(Board).statusBar.message != "" {
		t.Fatal("expected asynchronous Core focus on Enter")
	}
	msgs := collectMsgs(cmd)
	if len(msgs) != 1 {
		t.Fatal("expected a focus result")
	}
	m, clear := m.Update(msgs[0])
	b = m.(Board)
	if clear == nil || len(fe.RunShellCalls) != 0 || !strings.Contains(b.statusBar.message, "box/t1") {
		t.Fatalf("expected a locator without tmux, got %q, %v", b.statusBar.message, fe.RunShellCalls)
	}
}

func TestCoreCardUsesWatchRepositoryKey(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, nil)
	b.repoOwner, b.repoName, b.providerName = "ACME", "Repo", "github"
	s := coreAgents(t)
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	if v := b.View(); !strings.Contains(v, "codex  !  box/t1") || strings.Contains(v, "42-implement") {
		t.Fatalf("missing qualified helper alert on card: %s", v)
	}
	if v := sendKey(t, b, keyMsg("A")).View(); !strings.Contains(v, "Column A #42") {
		t.Fatalf("modal missing card link: %s", v)
	}
	if b.agentSessionBusy(42) || b.agentStatusForNumber(42) != nil || b.resolveWindowName(42, "Review") == "42-implement" {
		t.Fatal("a matched Core badge influenced cleanup or shell actions")
	}
	b.repoName = "other"
	if v := b.View(); strings.Contains(v, "box/t1") || strings.Contains(sendKey(t, b, keyMsg("A")).View(), "Column A #42") {
		t.Fatal("same ticket number on a different board acquired a badge or link")
	}
	b.repoName = "repo"
	for _, invalid := range []string{"missing repo", "other ticket", "non-GitHub", "stale", "disconnected"} {
		b.providerName = "github"
		s = coreAgents(t)
		root := &s.Herdr.Machines[1].Agents[0]
		switch invalid {
		case "missing repo":
			root.RepoKey = ""
		case "other ticket":
			root.Name = "420-implement"
		case "non-GitHub":
			b.providerName = "other"
		case "stale":
			root.Stale = true
		}
		b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
		if invalid == "disconnected" {
			b = watchUpdate(t, b, cenciWatchErrorMsg{err: errors.New("lost")})
		}
		if strings.Contains(b.View(), "box/t1") || !strings.Contains(sendKeys(t, b, "g", "a").statusBar.message, "No agent windows for #42") {
			t.Errorf("%s matched the card", invalid)
		}
	}
}

func TestCoreBadgeDuringSearch(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, nil)
	b.Height, b.repoOwner, b.repoName, b.providerName = 10, "acme", "repo", "github"
	b = sendKey(t, sendKey(t, b, keyMsg("/")), arrowMsg(tea.KeyDown))
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: coreAgents(t)})
	h, w, _ := b.layoutDimensions()
	if list := b.viewCardList(b.Columns[0], h, w, lipgloss.NewStyle()); !strings.Contains(list, "#7 Card B") {
		t.Fatal(list)
	}
}

func TestAgentRefreshKeepsSelectedCardVisible(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, nil)
	b.repoOwner, b.repoName, b.providerName = "acme", "repo", "github"
	b.Height = 8 // two title lines fit before the first card gains an agent badge
	s := coreAgents(t)
	s.Windows = threeWindows()[:1] // Two agents on #42 exceed the panel height.
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	h, w, _ := b.layoutDimensions()
	if list := b.viewCardList(b.Columns[0], h, w, lipgloss.NewStyle()); !strings.Contains(list, "#42 Card A") || lipgloss.Height(list) > h {
		t.Fatalf("first card hidden by badge and scroll indicator: %s", list)
	}
	for _, row := range []int{h - 1, h} {
		m, cmd := b.handleCardClick(tea.MouseMsg{Y: row}, 0, true)
		if cmd != nil || m.(Board).detailFocused != (row < h) {
			t.Fatalf("incorrect hit test for row %d of a %d-line panel", row, h)
		}
	}
	b.Columns[0].Cards[0].Title = strings.Repeat("界", w/2+1)
	if list := b.viewCardList(b.Columns[0], h, w, lipgloss.NewStyle()); lipgloss.Height(list) > h || strings.Count(list, "界") != w/2+1 {
		t.Fatalf("wide title displaced an agent row: %s", list)
	}
	b.Columns[0].Cards[0].Title = "Card A"
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: &cenciwatch.StateSnapshot{}})
	b = sendKey(t, b, keyMsg("j"))
	if b.selectedCard().Number != 7 || b.Columns[0].ScrollOffset != 0 {
		t.Fatal("expected to start on the last visible card")
	}
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: coreAgents(t)})
	if b.Columns[0].ScrollOffset == 0 || !strings.Contains(b.View(), "#7 Card B") {
		t.Fatalf("new badge displaced the selected card: %s", b.View())
	}
	b = sendKey(t, b, tea.WindowSizeMsg{Width: b.Width, Height: 7})
	if list := b.viewCardList(b.Columns[0], 1, w, lipgloss.NewStyle()); !strings.Contains(list, "#7 Card B") || lipgloss.Height(list) != 1 {
		t.Fatal(list)
	}
}

func TestAgentRefreshAfterFilteredCardEdit(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, nil)
	b.Height, b.searchQuery = 8, "Card"
	b.Columns[0].Cards = append(b.Columns[0].Cards, Card{Number: 8, Title: "Card C"}, Card{Number: 9, Title: "Card D"})
	b = sendKeys(t, b, "j", "j", "j")
	m, clear := b.Update(cardUpdatedMsg{card: provider.Card{Number: 9, Title: "Other"}})
	b = m.(Board)
	if clear == nil || len(b.filteredCards()) != 3 {
		t.Fatal("expected the edit to remove the last search result")
	}
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: coreAgents(t)})
	if b.selectedCard().Number != 8 || !strings.Contains(b.View(), "#8 Card C") {
		t.Fatal(b.View())
	}
}

func TestCoreAgentPicker(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, nil)
	b.repoOwner, b.repoName, b.providerName, b.tmuxSession = "acme", "repo", "github", "dev"
	s := coreAgents(t)
	s.Windows = threeWindows()
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	b = sendKeys(t, b, "g", "a", "j")
	if v := b.View(); b.mode != agentListMode || !strings.Contains(v, "dev:3") || !strings.Contains(v, "box/t1") || strings.Contains(v, "dev:5") || len(fe.RunShellCalls) != 0 {
		t.Fatal(v)
	}
	b = watchUpdate(t, b, cenciWatchErrorMsg{err: errors.New("lost")})
	if b.agentList.cursor != 0 || strings.Contains(b.View(), "box/t1") || !strings.Contains(b.View(), "dev:3") {
		t.Fatalf("picker did not drop the stale match: %s", b.View())
	}
}

func TestCoreAgentsAlongsideNativeWorkspace(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, []cenciwatch.WindowState{{HerdrPaneID: "ws:p2", WindowName: "native"}})
	b.herdrHost, b.herdrWatcher = true, &cenciwatch.FakeWatcher{}
	s := coreAgents(t)
	s.Windows = threeWindows()
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	b = sendKeys(t, b, "A", "k")
	if v := b.View(); !strings.Contains(v, "ws:p2") || !strings.Contains(v, "box/t1") || strings.Contains(v, "scratch") || b.agentList.cursor != 2 {
		t.Fatal(v)
	}
	b = watchUpdate(t, b, herdrSnapshotMsg{err: errors.New("offline")})
	if b.agentList.cursor != 1 || !strings.Contains(b.View(), "box/t1") || strings.Contains(b.View(), "native") {
		t.Fatalf("workspace outage displaced Core: %s", b.View())
	}
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: &cenciwatch.StateSnapshot{}})
	if b.agentList.cursor != 0 || !strings.Contains(b.View(), "Herdr agents unavailable") || strings.Contains(b.statusBar.View(200, 0, 0), "Go to window") {
		t.Fatalf("legacy snapshot left stale selection or hints: %s", b.View())
	}
}

func TestCoreMachinesWithoutVisibleRows(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, nil)
	b.Width, b.Height = 45, 16
	s := coreAgents(t)
	s.Herdr.Truncated = true
	s.Herdr.Machines[0].Agents, s.Herdr.Machines[1].Agents = nil, nil
	s.Herdr.Machines = append(s.Herdr.Machines, cenciwatch.HerdrMachine{Name: "private/path", State: "unreachable"})
	for i := range 12 {
		s.Herdr.Machines = append(s.Herdr.Machines, cenciwatch.HerdrMachine{Name: fmt.Sprintf("peer-%d", i), State: "needs_update"})
	}
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	b = sendKey(t, b, keyMsg("A"))
	if v := b.View(); !strings.Contains(v, "box") || !strings.Contains(v, "omitted") || strings.Contains(v, "private/path") || !strings.Contains(v, "unknown offline") {
		t.Fatal(v)
	}
	b = sendKey(t, b, keyMsg("k"))
	if v := b.View(); !strings.Contains(v, "peer-11 update required") || strings.Contains(v, "Go to window") || lipgloss.Height(v) > b.Height {
		t.Fatal(v)
	}
	m, cmd := b.Update(arrowMsg(tea.KeyEnter))
	if cmd != nil || m.(Board).mode != agentListMode || len(fe.RunShellCalls) != 0 {
		t.Fatal("machine information became a focus target")
	}
}

func TestCoreAgentListFitsSmallScreens(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, nil)
	s := coreAgents(t)
	s.Windows = threeWindows()
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	b = sendKeys(t, b, "A", "k")
	for _, size := range [][2]int{{20, 3}, {20, 6}, {45, 10}, {80, 11}} {
		b = sendKey(t, b, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		b = watchUpdate(t, b, cenciWatchErrorMsg{err: errors.New("offline")})
		for _, want := range []string{"? box/t1", "! box/t1"} {
			if v := b.View(); !strings.Contains(v, want) || lipgloss.Width(v) > b.Width || lipgloss.Height(v) > b.Height {
				t.Errorf("at %v want %q within bounds: %s", size, want, v)
			}
			b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
		}
	}
}

func TestCoreFocusLongMachineName(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, nil)
	b.Width, b.repoOwner, b.repoName, b.providerName = 44, "acme", "repo", "github"
	s := coreAgents(t)
	m := &s.Herdr.Machines[1]
	m.Name = strings.Repeat("a", 32)
	for i := range m.Agents {
		a := &m.Agents[i]
		a.Terminal, a.Name, a.Helper = fmt.Sprintf("%s/t%d", m.Name, i+1), "42-implement", false
	}
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	for _, v := range []string{b.View(), sendKeys(t, b, "g", "a").View()} {
		if !strings.Contains(v, "/t1") || !strings.Contains(v, "/t2") {
			t.Errorf("focus targets became indistinguishable: %s", v)
		}
	}
}

func TestCorePickerDistinguishesLongMachineNames(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, nil)
	b.Width, b.repoOwner, b.repoName, b.providerName = 44, "acme", "repo", "github"
	s := coreAgents(t)
	s.Herdr.Machines = s.Herdr.Machines[:1]
	s.Herdr.Truncated = true
	for i, letter := range []string{"x", "y"} {
		m := coreAgents(t).Herdr.Machines[1]
		m.Name = strings.Repeat("a", 16) + letter + strings.Repeat("b", 15)
		for j := range m.Agents {
			m.Agents[j].ID = strings.Repeat(fmt.Sprint(2*i+j+1), 32)
			m.Agents[j].Terminal = m.Name + "/t1"
		}
		s.Herdr.Machines = append(s.Herdr.Machines, m)
	}
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	first, last := s.Herdr.Machines[1].Name+"/t1", s.Herdr.Machines[2].Name+"/t1"
	for _, picker := range []Board{sendKeys(t, b, "g", "a"), sendKeys(t, b, "A", "j")} {
		if v := picker.View(); !strings.Contains(v, first) || !strings.Contains(v, last) {
			t.Errorf("picker lost the distinguishing part of each address: %s", v)
		}
		for _, size := range [][2]int{{32, 10}, {22, 12}, {20, 6}, {20, 4}, {20, 3}} {
			small := sendKey(t, picker, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			for _, want := range []string{first, last} {
				v := ansi.Strip(small.View())
				if !strings.Contains(strings.Join(strings.Fields(v), ""), "!"+want) ||
					lipgloss.Width(v) > small.Width || lipgloss.Height(v) > small.Height {
					t.Errorf("at %v missing full selection %q within bounds: %s", size, want, v)
				}
				small = sendKey(t, small, keyMsg("j"))
			}
		}
	}
	s.Herdr.Machines[2].State = "needs_login"
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	b = sendKey(t, b, tea.WindowSizeMsg{Width: 32, Height: 20})
	if v := sendKeys(t, b, "A", "k").View(); !strings.Contains(v, "login required") {
		t.Errorf("lost remote state after wrapping a long address: %s", v)
	}
}

func TestCoreLocatorAfterFocusOnNarrowBoard(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, nil)
	b.mouseEnabled = true
	s := coreAgents(t)
	m := &s.Herdr.Machines[1]
	m.Name, m.Stale = strings.Repeat("a", 32), true
	address := m.Name + "/t1"
	for j := range m.Agents {
		m.Agents[j].Terminal = address
	}
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	b = sendKeys(t, b, "A", "k")
	b, cmd := updateBoard(t, b, arrowMsg(tea.KeyEnter))
	msgs := collectMsgs(cmd)
	if len(msgs) != 1 {
		t.Fatal("expected a locator result")
	}
	b, clear := updateBoard(t, b, msgs[0])
	if clear == nil {
		t.Fatal("missing focus message timer")
	}
	for _, w := range []int{120, 44, 20} {
		b = sendKey(t, b, tea.WindowSizeMsg{Width: w, Height: 18})
		v := ansi.Strip(b.View())
		if !strings.Contains(strings.Join(strings.Fields(v), ""), address) || !strings.Contains(v, "unverified") || !strings.Contains(v, "▶1") ||
			lipgloss.Width(v) > b.Width || lipgloss.Height(v) > b.Height {
			t.Errorf("last known locator does not fit %d columns: %s", w, v)
		}
	}
	cleared, next := updateBoard(t, b, clearStatusMsg{})
	if next != nil || strings.Contains(cleared.View(), address) || strings.Contains(cleared.View(), "unverified") {
		t.Fatal("address remained after the focus message expired")
	}
	for _, state := range []Board{b, cleared} {
		lines := viewLines(state)
		if !strings.HasPrefix(lines[len(lines)-1], "[Menu]") {
			t.Fatalf("lost compact action bar: %v", lines)
		}
		if tapped := sendKey(t, state, tapMsg(1, len(lines)-1)); tapped.mode != actionMenuMode {
			t.Fatal("tap on the visible Menu button hit the wrong row")
		}
	}
	for _, size := range [][2]int{{20, 3}, {20, 4}, {20, 5}, {80, 3}, {80, 6}} {
		tiny := sendKey(t, b, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		if v := ansi.Strip(tiny.View()); !strings.Contains(strings.Join(strings.Fields(v), ""), address) || lipgloss.Height(v) > tiny.Height {
			t.Errorf("lost locator on a %v screen: %s", size, v)
		}
		if tapped := sendKey(t, tiny, tapMsg(2, 1)); tapped.detailFocused {
			t.Fatal("tap on a focus result opened a hidden card")
		}
		tiny = boardWithOverrideKeymap(t, tiny, map[keymap.Mode]keymap.Table{
			keymap.ModeNormal: {"ctrl+q": keymap.CommandBinding(keymap.CommandQuit)},
		}, nil)
		_, quit := tiny.Update(quitDispatchKey())
		assertQuitCmd(t, keymap.ModeNormal, quit)
		for _, key := range []string{"j", "d", "g"} {
			dismissed, action := updateBoard(t, tiny, keyMsg(key))
			if action != nil || dismissed.mode != normalMode || dismissed.selectedCard().Number != 42 ||
				dismissed.pendingSeq != "" || strings.Contains(dismissed.View(), "unverified") {
				t.Fatalf("key %q failed to dismiss the result safely: %s", key, dismissed.View())
			}
		}
	}
	for _, msg := range []tea.Msg{clearStatusMsg{}, herdrFocusMsg{message: "Switched to t1", level: StatusSuccess}} {
		scrolled := sendKey(t, newTouchBoard(t, numberedCards(5), 44, 8, true), keyMsg("k"))
		scrolled, clear := updateBoard(t, scrolled, msgs[0])
		if clear == nil || !strings.Contains(scrolled.View(), "#5 Task 5") {
			t.Fatal("the focus result hid the current card")
		}
		restored, cmd := updateBoard(t, scrolled, msg)
		_, expired := msg.(clearStatusMsg)
		if (cmd == nil) != expired || !strings.Contains(viewLines(restored)[2], "#2 Task 2") {
			t.Fatalf("card rows did not return after %T: %s", msg, restored.View())
		}
		if tapped := sendKey(t, restored, tapMsg(3, 2)); !tapped.detailFocused || tapped.selectedCard().Number != 2 {
			t.Errorf("tap on card 2 after %T opened card %d", msg, tapped.selectedCard().Number)
		}
	}
}

func TestCoreAgentsReconnect(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, nil)
	s := coreAgents(t)
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	b = sendKeys(t, b, "A", "j")
	b = watchUpdate(t, b, cenciWatchErrorMsg{err: errors.New("lost")})
	if hints := b.statusBar.View(200, 0, 0); strings.Contains(hints, "Go to window") || !strings.Contains(hints, "Show address") {
		t.Fatal(hints)
	}
	if v := b.View(); !strings.Contains(v, "? box/t1") || !strings.Contains(v, "stale") || strings.Contains(v, "! box/t1") {
		t.Fatalf("lost connection still looks live: %s", v)
	}
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: &cenciwatch.StateSnapshot{}})
	for _, v := range []string{b.View(), b.statusBar.View(200, 0, 0)} {
		if !strings.Contains(v, "Show last address") || strings.Contains(v, "Navigate") || strings.Contains(v, "Focus or show") {
			t.Fatalf("missing selection has misleading actions: %s", v)
		}
	}
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	if v := b.View(); !strings.Contains(v, "! box/t1") || strings.Contains(v, "stale") || strings.Count(v, "box/t1") != 1 {
		t.Fatalf("reconnect failed: %s", v)
	}
	if !strings.Contains(b.statusBar.View(200, 0, 0), "Focus or show address") {
		t.Fatal("fresh row retained its address-only hint")
	}
	s = coreAgents(t)
	s.Herdr.Machines[1].State = "needs_login"
	s.Herdr.Machines = append(s.Herdr.Machines, cenciwatch.HerdrMachine{Name: "other", State: "unreachable"})
	s.Herdr.Truncated = true
	b = watchUpdate(t, b, agentSnapshotMsg{snapshot: s})
	for _, want := range []string{"? box/t1", "login required", "other offline", "truncated"} {
		if !strings.Contains(b.View(), want) {
			t.Errorf("missing %q in %s", want, b.View())
		}
	}
}

// newAgentListBoard builds a loaded board (one column "Column A" with cards
// #42 and #7), a wired FakeExecutor, an active watcher, and the given agent
// windows stored as the current snapshot.
func newAgentListBoard(t *testing.T, fe *action.FakeExecutor, windows []cenciwatch.WindowState) Board {
	t.Helper()
	cards := []provider.Card{
		{Number: 42, Title: "Card A"},
		{Number: 7, Title: "Card B"},
	}
	b := newBoardWithInlineCardsAndExecutor(t, cards, fe)
	b.cenciWatcher = &cenciwatch.FakeWatcher{}
	b.agentSnapshot = &cenciwatch.StateSnapshot{Windows: windows}
	return b
}

// threeWindows returns a snapshot fixture covering the three row shapes: a
// window joined to a board card, an unmatched numbered window, and a
// non-numbered window.
func threeWindows() []cenciwatch.WindowState {
	return []cenciwatch.WindowState{
		{Session: "dev", WindowIndex: "3", WindowName: "42-implement", Status: agentStatusRunning, Agent: "claude"},
		{Session: "dev", WindowIndex: "5", WindowName: "999-research", Status: "idle"},
		{Session: "ops", WindowIndex: "1", WindowName: "scratch", Status: "done"},
	}
}

// --- Opening the modal ---

func TestNormalMode_A_OpensAgentListModal(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())

	m, cmd := b.Update(keyMsg("A"))
	b = m.(Board)

	if b.mode != agentListMode {
		t.Errorf("mode after A = %d, want agentListMode (%d)", b.mode, agentListMode)
	}
	if cmd != nil {
		t.Errorf("cmd after A = %v, want nil (modal reads the stored snapshot, no fetch)", cmd)
	}
	if b.agentList.cursor != 0 {
		t.Errorf("cursor after open = %d, want 0", b.agentList.cursor)
	}
}

// --- Entries: every window is listed, matched or not ---

func TestAgentList_Entries_ListAllWindowsWithCardRefs(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())

	entries := b.agentListEntries()

	if len(entries) != 3 {
		t.Fatalf("entries = %d, want 3 (all windows, matched or not)", len(entries))
	}
	if entries[0].cardNumber != 42 || entries[0].columnTitle != "Column A" {
		t.Errorf("entry 0 card ref = (%d, %q), want (42, \"Column A\")", entries[0].cardNumber, entries[0].columnTitle)
	}
	if entries[1].cardNumber != 0 {
		t.Errorf("entry 1 (window 999-research, no board card) cardNumber = %d, want 0", entries[1].cardNumber)
	}
	if entries[2].cardNumber != 0 {
		t.Errorf("entry 2 (non-numbered window) cardNumber = %d, want 0", entries[2].cardNumber)
	}
}

func TestAgentList_Entries_NumberBoundaryDoesNotCrossMatch(t *testing.T) {
	fe := &action.FakeExecutor{}
	// Window 420-x must not join card #42.
	b := newAgentListBoard(t, fe, []cenciwatch.WindowState{
		{Session: "dev", WindowIndex: "1", WindowName: "420-other", Status: "idle"},
	})

	entries := b.agentListEntries()

	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entries[0].cardNumber != 0 {
		t.Errorf("window 420-other joined card #%d, want no join", entries[0].cardNumber)
	}
}

func TestAgentList_Entries_NonCanonicalNumberDoesNotJoin(t *testing.T) {
	fe := &action.FakeExecutor{}
	// agentStatusForNumber matches window names by exact string ("42" or
	// "42-" prefix), so spellings Atoi would normalize must not join here
	// either — otherwise the modal and the card badge disagree.
	b := newAgentListBoard(t, fe, []cenciwatch.WindowState{
		{Session: "dev", WindowIndex: "1", WindowName: "042-implement", Status: "idle"},
		{Session: "dev", WindowIndex: "2", WindowName: "+42-implement", Status: "idle"},
	})

	entries := b.agentListEntries()

	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	for i, e := range entries {
		if e.cardNumber != 0 {
			t.Errorf("entry %d (%q) joined card #%d, want no join", i, e.window.WindowName, e.cardNumber)
		}
	}
}

// --- Session scoping: the agents list is scoped to the lazyboards instance's
// own tmux session (#410). ---

func TestAgentList_Entries_ScopedToInstanceSession(t *testing.T) {
	fe := &action.FakeExecutor{}
	// threeWindows spans "dev" (dev:3, dev:5) and "ops" (ops:1).
	b := newAgentListBoard(t, fe, threeWindows())
	b.tmuxSession = "dev"

	entries := b.agentListEntries()

	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2 (only the dev-session windows)", len(entries))
	}
	for i, e := range entries {
		if e.window.Session != "dev" {
			t.Errorf("entry %d session = %q, want dev (out-of-session window leaked)", i, e.window.Session)
		}
	}
}

func TestAgentList_Entries_UnknownInstanceSessionShowsAll(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())
	b.tmuxSession = "" // not running inside tmux: nothing to scope to

	if got := len(b.agentListEntries()); got != 3 {
		t.Fatalf("entries with unknown instance session = %d, want 3 (all windows)", got)
	}
}

// TestAgentCounts_MatchesAgentListEntries_AcrossSessions verifies the
// status-bar agent tally (agentCounts) and the agents modal (agentListEntries)
// agree on population scope for a snapshot spanning multiple tmux sessions:
// summing agentCounts' six per-status tallies must equal the modal's entry
// count, and out-of-session windows (here carrying done/stopped statuses,
// distinct from the in-session statuses) must not leak into either (#420).
func TestAgentCounts_MatchesAgentListEntries_AcrossSessions(t *testing.T) {
	fe := &action.FakeExecutor{}
	windows := []cenciwatch.WindowState{
		{Session: "dev", WindowIndex: "1", WindowName: "42-implement", Status: agentStatusRunning},
		{Session: "dev", WindowIndex: "2", WindowName: "999-research", Status: "idle"},
		{Session: "dev", WindowIndex: "3", WindowName: "7-fix", Status: agentStatusNeedInput},
		{Session: "ops", WindowIndex: "1", WindowName: "scratch", Status: "done"},
		{Session: "ops", WindowIndex: "2", WindowName: "other", Status: "stopped"},
	}
	b := newAgentListBoard(t, fe, windows)
	b.tmuxSession = "dev"

	entries := b.agentListEntries()
	running, needInput, done, failed, stopped, idle := b.agentCounts()
	total := running + needInput + done + failed + stopped + idle

	if len(entries) != 3 {
		t.Fatalf("agentListEntries() = %d entries, want 3 (dev-session windows only)", len(entries))
	}
	if total != len(entries) {
		t.Errorf("agentCounts total = %d, want %d to match agentListEntries() (same session scope)", total, len(entries))
	}
	if running != 1 || idle != 1 || needInput != 1 {
		t.Errorf("agentCounts() dev-session tallies = (running=%d, idle=%d, needInput=%d), want (1, 1, 1)", running, idle, needInput)
	}
	if done != 0 || stopped != 0 || failed != 0 {
		t.Errorf("agentCounts() done/stopped/failed = (%d, %d, %d), want (0, 0, 0): the ops-session windows must not leak into the dev-scoped tally", done, stopped, failed)
	}
}

func TestAgentList_View_ShowsSessionIndexPrefix(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())
	b.tmuxSession = "dev"
	b = sendKey(t, b, keyMsg("A"))

	view := b.View()

	if !strings.Contains(view, "dev:3") {
		t.Errorf("view missing the session:index prefix %q", "dev:3")
	}
	if strings.Contains(view, "scratch") || strings.Contains(view, "ops:1") {
		t.Errorf("view leaked an out-of-session window (ops:1 scratch)")
	}
}

// TestGoToAgent_OutOfSessionAgent_NotJumped: the "g a" jump is scoped to
// the instance's session too, so a card whose only agent runs in another
// tmux session reports no windows rather than jumping across sessions.
func TestGoToAgent_OutOfSessionAgent_NotJumped(t *testing.T) {
	fe := &action.FakeExecutor{}
	// Card #42's only agent runs in "ops"; this instance is "dev".
	b := newAgentListBoard(t, fe, []cenciwatch.WindowState{
		{Session: "ops", WindowIndex: "2", WindowName: "42-implement", Status: agentStatusRunning},
	})
	b.tmuxSession = "dev"

	b = sendKey(t, b, keyMsg("g")) // card #42 selected (cursor 0)
	m, cmd := b.Update(keyMsg("a"))
	b = m.(Board)
	execCmds(cmd)

	if b.mode != normalMode {
		t.Errorf("mode = %d, want normalMode (no in-session window to jump to)", b.mode)
	}
	if len(fe.RunShellCalls) != 0 {
		t.Errorf("RunShell called %d times for an out-of-session agent, want 0", len(fe.RunShellCalls))
	}
	if !strings.Contains(b.statusBar.View(200, 0, 0), "No agent windows for #42") {
		t.Errorf("status = %q, want the no-windows-for-card message", b.statusBar.View(200, 0, 0))
	}
}

// --- View ---

func TestAgentList_View_ShowsWindowsWithCardRefs(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())
	b = sendKey(t, b, keyMsg("A"))

	view := b.View()

	for _, want := range []string{"42-implement", "999-research", "scratch", "Column A #42"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q", want)
		}
	}
}

// TestAgentList_View_NewlineInWindowFields_RendersOneRowWithAllFragments
// covers the agents modal row render path (#500): WindowName, agentWindowRef
// (composed from Session/WindowIndex), and Agent are all untrusted
// daemon-reported fields, and the row's "— <column> #N" card-link suffix
// carries the same untrusted column title as the PR list. An embedded
// newline in any of them must not spill the single agent row onto multiple
// physical lines.
func TestAgentList_View_NewlineInWindowFields_RendersOneRowWithAllFragments(t *testing.T) {
	fe := &action.FakeExecutor{}
	windows := []cenciwatch.WindowState{
		{Session: "sOne\nsTwo", WindowIndex: "3", WindowName: "42-wOne\nwTwo", Status: agentStatusRunning, Agent: "aO\naT"},
	}
	b := newAgentListBoard(t, fe, windows)
	b.Columns[0].Title = "cOne\ncTwo"
	b = sendKey(t, b, keyMsg("A"))

	view := b.View()
	assertOneRow(t, view, "sOne", "sTwo", "wOne", "wTwo", "aO", "aT", "cOne", "cTwo")
}

// TestAgentList_View_WideCJKWindowName_StaysOnSinglePhysicalLine is the #595
// guard for entry.window.WindowName's truncation at this call site
// (view.go's viewAgentListModal): the budget must bound the truncated
// window name in terminal cells, not runes. A rune-based budget lets each
// 2-cell-wide CJK rune count as only 1, so the truncated name can render far
// wider than the fixed-width modal box and wrap the row's CJK run across a
// second physical line -- the same "must stay on one physical row"
// invariant TestAgentList_View_NewlineInWindowFields_RendersOneRowWithAllFragments
// enforces for embedded newlines, applied here to an over-wide rune-based
// truncation instead. The window name is pure CJK (no numeric prefix), so
// it doesn't join to a card and the row carries no "— <column> #N" suffix --
// isolating the window-name truncation budget.
func TestAgentList_View_WideCJKWindowName_StaysOnSinglePhysicalLine(t *testing.T) {
	fe := &action.FakeExecutor{}
	windows := []cenciwatch.WindowState{
		{Session: "dev", WindowIndex: "1", WindowName: strings.Repeat("测", 60), Status: "idle"},
	}
	b := newAgentListBoard(t, fe, windows)
	b = sendKey(t, b, keyMsg("A"))

	view := b.View()
	// "dev:1" (the agentWindowRef prefix) sits immediately before the window
	// name in the row; both needles must land on the same physical line for
	// the row to have stayed unwrapped.
	assertOneRow(t, view, "dev:1", "测")
}

// TestAgentList_View_StatePrecedence locks the full cenciwatch state
// precedence: watcher disabled -> daemon not connected -> no windows ->
// list (with a stale note once the error threshold that clears the
// status-bar dispatch segment is reached).
func TestAgentList_View_StatePrecedence(t *testing.T) {
	open := func(t *testing.T, mutate func(*Board)) Board {
		fe := &action.FakeExecutor{}
		b := newAgentListBoard(t, fe, threeWindows())
		mutate(&b)
		return sendKey(t, b, keyMsg("A"))
	}

	t.Run("watcher disabled", func(t *testing.T) {
		b := open(t, func(b *Board) { b.cenciWatcher = nil; b.agentSnapshot = nil })
		if view := b.View(); !strings.Contains(view, "cenci-watch is not enabled") {
			t.Errorf("view = %q, want the watcher-disabled message", view)
		}
	})

	t.Run("daemon not connected", func(t *testing.T) {
		b := open(t, func(b *Board) { b.agentSnapshot = nil })
		if view := b.View(); !strings.Contains(view, "Waiting for cenci-watch daemon") {
			t.Errorf("view = %q, want the not-connected message", view)
		}
	})

	t.Run("no agent windows", func(t *testing.T) {
		b := open(t, func(b *Board) { b.agentSnapshot = &cenciwatch.StateSnapshot{} })
		if view := b.View(); !strings.Contains(view, "No agent windows") {
			t.Errorf("view = %q, want the empty message", view)
		}
	})

	t.Run("healthy list has no stale note", func(t *testing.T) {
		b := open(t, func(b *Board) {})
		if view := b.View(); strings.Contains(view, "disconnected") {
			t.Errorf("healthy view unexpectedly shows the disconnected note")
		}
	})

	t.Run("disconnected keeps last known list with note", func(t *testing.T) {
		b := open(t, func(b *Board) { b.cenciWatchConsecutiveErrors = cenciWatchClearThreshold })
		view := b.View()
		if !strings.Contains(view, "42-implement") {
			t.Errorf("disconnected view dropped the last known windows")
		}
		if !strings.Contains(view, "disconnected") {
			t.Errorf("disconnected view missing the stale note")
		}
	})
}

func TestAgentList_View_KeepsSelectedRowVisibleWithinTerminal(t *testing.T) {
	fe := &action.FakeExecutor{}
	windows := make([]cenciwatch.WindowState, 0, 40)
	for i := 0; i < 40; i++ {
		windows = append(windows, cenciwatch.WindowState{
			Session:     "dev",
			WindowIndex: "1",
			WindowName:  "w" + strings.Repeat("x", i%3) + "-" + string(rune('a'+i%26)),
			Status:      "idle",
		})
	}
	windows[0].WindowName = "first-window"
	windows[39].WindowName = "last-window"
	b := newAgentListBoard(t, fe, windows)
	b.Height = 20
	b = sendKey(t, b, keyMsg("A"))
	b.agentList.cursor = 39

	view := b.View()

	if !strings.Contains(view, "last-window") {
		t.Errorf("selected bottom row not visible in a short terminal")
	}
	if strings.Contains(view, "first-window") {
		t.Errorf("top row still visible; expected it scrolled out with ▲ indicator")
	}
	if !strings.Contains(view, "▲") {
		t.Errorf("view missing the ▲ scroll indicator")
	}
}

// --- Mute non-selected rows to gray (#478) ---

// TestAgentList_View_NonSelectedRowGray_SelectedRowBoldWhite asserts the
// agents list's selected row (including its status symbol, which is plain
// text here -- not a pre-colored glyph like the PR list's) stays bold-white
// while a non-selected row mutes to gray instead of rendering as bare
// unstyled text. Escape-sequence counts are compared against the modal's
// title line (never passed through selectedRowStyle) as a border-only
// baseline, isolating row-content styling without hardcoding the display
// formatting (session prefix, agent kind, card ref) or any specific style's
// raw ANSI bytes.
func TestAgentList_View_NonSelectedRowGray_SelectedRowBoldWhite(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())
	b = sendKey(t, b, keyMsg("A"))
	if b.agentList.cursor != 0 {
		t.Fatalf("test setup: expected cursor 0, got %d", b.agentList.cursor)
	}

	entries := b.agentListEntries()
	if len(entries) < 2 {
		t.Fatal("fixture needs at least two agent list entries")
	}
	selectedName := entries[0].window.WindowName
	nonSelectedName := entries[1].window.WindowName

	view := b.viewAgentListModal()
	var titleLine, selectedLine, nonSelectedLine string
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "Agents") {
			titleLine = line
		}
		if strings.Contains(line, selectedName) {
			selectedLine = line
		}
		if strings.Contains(line, nonSelectedName) {
			nonSelectedLine = line
		}
	}
	if titleLine == "" || selectedLine == "" || nonSelectedLine == "" {
		t.Fatalf("view missing expected agent rows; got:\n%s", view)
	}

	assertMutedRowStyle(t, "agent", titleLine, selectedLine, nonSelectedLine)
}

// --- Navigation ---

func TestAgentList_Navigation_MovesAndWrapsCursor(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())
	b = sendKey(t, b, keyMsg("A"))
	lastIndex := len(b.agentListEntries()) - 1

	// k at the top wraps to the last window.
	b = sendKey(t, b, keyMsg("k"))
	if b.agentList.cursor != lastIndex {
		t.Errorf("cursor after k at top = %d, want %d (wrap to last)", b.agentList.cursor, lastIndex)
	}

	// j from the last window wraps back to the first.
	b = sendKey(t, b, keyMsg("j"))
	if b.agentList.cursor != 0 {
		t.Errorf("cursor after j at bottom = %d, want 0 (wrap to first)", b.agentList.cursor)
	}

	// Walk to the bottom and confirm one more j wraps past it, back to 0.
	for i := 0; i < lastIndex; i++ {
		b = sendKey(t, b, keyMsg("j"))
	}
	if b.agentList.cursor != lastIndex {
		t.Fatalf("cursor after walking to bottom = %d, want %d", b.agentList.cursor, lastIndex)
	}
	b = sendKey(t, b, keyMsg("j"))
	if b.agentList.cursor != 0 {
		t.Errorf("cursor after walking past bottom = %d, want 0 (wrap to first)", b.agentList.cursor)
	}
}

// TestAgentList_Navigation_ArrowKeys_WrapsCursor confirms Up/Down arrow keys
// wrap identically to j/k: both route through the shared moveCursor helper.
func TestAgentList_Navigation_ArrowKeys_WrapsCursor(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())
	b = sendKey(t, b, keyMsg("A"))
	lastIndex := len(b.agentListEntries()) - 1

	b = sendKey(t, b, arrowMsg(tea.KeyUp))
	if b.agentList.cursor != lastIndex {
		t.Errorf("cursor after Up at top = %d, want %d (wrap to last)", b.agentList.cursor, lastIndex)
	}

	b = sendKey(t, b, arrowMsg(tea.KeyDown))
	if b.agentList.cursor != 0 {
		t.Errorf("cursor after Down at bottom = %d, want 0 (wrap to first)", b.agentList.cursor)
	}
}

// --- Enter: switch to the agent's tmux window ---

func TestAgentList_Enter_SwitchesToSelectedWindow(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())
	b = sendKey(t, b, keyMsg("A"))
	b = sendKey(t, b, keyMsg("j")) // select 999-research (dev:5)

	m, cmd := b.Update(arrowMsg(tea.KeyEnter))
	b = m.(Board)
	execCmds(cmd)

	if b.mode != normalMode {
		t.Errorf("mode after enter = %d, want normalMode (%d)", b.mode, normalMode)
	}
	if len(fe.RunShellCalls) != 1 {
		t.Fatalf("RunShell called %d times, want 1", len(fe.RunShellCalls))
	}
	want := "tmux select-window -t 'dev:5' && tmux switch-client -t 'dev'"
	if fe.RunShellCalls[0] != want {
		t.Errorf("RunShell = %q, want %q", fe.RunShellCalls[0], want)
	}
	if !strings.Contains(b.statusBar.View(200, 0, 0), "999-research") {
		t.Errorf("status = %q, want it to mention the window", b.statusBar.View(200, 0, 0))
	}
}

func TestAgentList_Enter_EscapesShellMetacharacters(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, []cenciwatch.WindowState{
		{Session: "de'v; rm -rf /", WindowIndex: "2", WindowName: "evil", Status: "idle"},
	})
	b = sendKey(t, b, keyMsg("A"))

	m, cmd := b.Update(arrowMsg(tea.KeyEnter))
	b = m.(Board)
	execCmds(cmd)

	if b.mode != normalMode {
		t.Errorf("mode after enter = %d, want normalMode (%d)", b.mode, normalMode)
	}
	if len(fe.RunShellCalls) != 1 {
		t.Fatalf("RunShell called %d times, want 1", len(fe.RunShellCalls))
	}
	want := `tmux select-window -t 'de'\''v; rm -rf /:2' && tmux switch-client -t 'de'\''v; rm -rf /'`
	if fe.RunShellCalls[0] != want {
		t.Errorf("RunShell = %q, want %q", fe.RunShellCalls[0], want)
	}
}

func TestAgentList_Enter_EmptyList_NoShellCall(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, nil)
	b = sendKey(t, b, keyMsg("A"))

	m, cmd := b.Update(arrowMsg(tea.KeyEnter))
	b = m.(Board)
	execCmds(cmd)

	if b.mode != normalMode {
		t.Errorf("mode after enter on empty list = %d, want normalMode (%d)", b.mode, normalMode)
	}
	if len(fe.RunShellCalls) != 0 {
		t.Errorf("RunShell called %d times on an empty list, want 0", len(fe.RunShellCalls))
	}
}

func TestAgentList_Enter_ShellError_ShowsStderr(t *testing.T) {
	fe := &action.FakeExecutor{
		RunShellErr:    errors.New("exit status 1"),
		RunShellStderr: "no current client\n",
	}
	b := newAgentListBoard(t, fe, threeWindows())
	b = sendKey(t, b, keyMsg("A"))

	m, cmd := b.Update(arrowMsg(tea.KeyEnter))
	b = m.(Board)
	execCmds(cmd)

	status := b.statusBar.View(200, 0, 0)
	if !strings.Contains(status, "no current client") {
		t.Errorf("status = %q, want it to surface tmux's stderr", status)
	}
}

// --- Live snapshot updates while the modal is open ---

func TestAgentList_SnapshotUpdate_ClampsCursorWhileOpen(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())
	b = sendKey(t, b, keyMsg("A"))
	b = sendKey(t, b, keyMsg("j"))
	b = sendKey(t, b, keyMsg("j")) // cursor on the last of 3 rows

	shrunk := &cenciwatch.StateSnapshot{Windows: threeWindows()[:1]}
	m, cmd := b.Update(agentSnapshotMsg{snapshot: shrunk})
	b = m.(Board)

	if cmd == nil {
		t.Errorf("agentSnapshotMsg with a live watcher must re-subscribe; got nil cmd")
	}
	if b.agentList.cursor != 0 {
		t.Errorf("cursor after list shrank to 1 = %d, want 0", b.agentList.cursor)
	}
	if b.mode != agentListMode {
		t.Errorf("mode after snapshot update = %d, want agentListMode (%d)", b.mode, agentListMode)
	}
	// The clamped view must render without panicking.
	if view := b.View(); !strings.Contains(view, "42-implement") {
		t.Errorf("view after shrink missing the remaining window")
	}
}

// TestAgentList_SnapshotUpdate_ShrinkToZero_SwitchesToEmptyHints: when every
// window of an open (card-scoped) modal closes, the view falls to its "No
// agent windows" branch, so the hints must stop advertising enter/j/k
// (docs/view-state-consistency.md).
func TestAgentList_SnapshotUpdate_ShrinkToZero_SwitchesToEmptyHints(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, cardJumpWindows())
	b = sendKeys(t, b, "g", "a") // card #42 scoped: two windows

	// Both of #42's windows close; only another card's window survives.
	m, cmd := b.Update(agentSnapshotMsg{snapshot: &cenciwatch.StateSnapshot{Windows: []cenciwatch.WindowState{
		{Session: "dev", WindowIndex: "4", WindowName: "7-fix", Status: agentStatusRunning},
	}}})
	b = m.(Board)
	if cmd == nil {
		t.Errorf("agentSnapshotMsg with a live watcher must re-subscribe; got nil cmd")
	}

	if !strings.Contains(b.View(), agentListMsgNoWindows) {
		t.Errorf("view after shrink-to-zero missing the empty message")
	}
	status := b.statusBar.View(200, 0, 0)
	if strings.Contains(status, "Go to window") {
		t.Errorf("hints = %q, still advertising enter on an empty modal", status)
	}
	if !strings.Contains(status, "Cancel") {
		t.Errorf("hints = %q, want esc/Cancel to remain", status)
	}
}

func TestAgentList_SnapshotUpdate_GrowFromZero_RestoresHints(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, nil)
	b = sendKey(t, b, keyMsg("A")) // opens empty: esc-only hints

	m, cmd := b.Update(agentSnapshotMsg{snapshot: &cenciwatch.StateSnapshot{Windows: threeWindows()}})
	b = m.(Board)
	if cmd == nil {
		t.Errorf("agentSnapshotMsg with a live watcher must re-subscribe; got nil cmd")
	}

	status := b.statusBar.View(200, 0, 0)
	if !strings.Contains(status, "Go to window") {
		t.Errorf("hints = %q, want enter hint restored once rows exist", status)
	}
}

// --- Closing ---

func TestAgentList_Esc_ReturnsToNormal(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())
	b = sendKey(t, b, keyMsg("A"))

	b = sendKey(t, b, arrowMsg(tea.KeyEscape))

	if b.mode != normalMode {
		t.Errorf("mode after esc = %d, want normalMode (%d)", b.mode, normalMode)
	}
}

// --- Card-scoped jump (g a) ---

// cardJumpWindows: card #42 has two agent windows, card #7 has one.
func cardJumpWindows() []cenciwatch.WindowState {
	return []cenciwatch.WindowState{
		{Session: "dev", WindowIndex: "1", WindowName: "42-plan", Status: "done"},
		{Session: "dev", WindowIndex: "2", WindowName: "42-implement", Status: agentStatusRunning, Agent: "claude"},
		{Session: "dev", WindowIndex: "4", WindowName: "7-fix", Status: agentStatusRunning},
	}
}

func TestGoToAgent_SingleWindow_SwitchesDirectly(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, cardJumpWindows())
	b = sendKey(t, b, keyMsg("j")) // select card #7 (one window: 7-fix)

	b = sendKey(t, b, keyMsg("g"))
	m, cmd := b.Update(keyMsg("a"))
	b = m.(Board)
	execCmds(cmd)

	if b.mode != normalMode {
		t.Errorf("mode after single-window jump = %d, want normalMode (%d)", b.mode, normalMode)
	}
	if len(fe.RunShellCalls) != 1 {
		t.Fatalf("RunShell called %d times, want 1", len(fe.RunShellCalls))
	}
	want := "tmux select-window -t 'dev:4' && tmux switch-client -t 'dev'"
	if fe.RunShellCalls[0] != want {
		t.Errorf("RunShell = %q, want %q", fe.RunShellCalls[0], want)
	}
	if !strings.Contains(b.statusBar.View(200, 0, 0), "7-fix") {
		t.Errorf("status = %q, want it to mention the window", b.statusBar.View(200, 0, 0))
	}
}

func TestGoToAgent_MultipleWindows_OpensModalFilteredToCard(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, cardJumpWindows())

	b = sendKey(t, b, keyMsg("g")) // card #42 selected: two windows
	m, cmd := b.Update(keyMsg("a"))
	b = m.(Board)
	execCmds(cmd)

	if b.mode != agentListMode {
		t.Fatalf("mode after multi-window jump = %d, want agentListMode (%d)", b.mode, agentListMode)
	}
	if len(fe.RunShellCalls) != 0 {
		t.Errorf("RunShell called %d times before a window was chosen, want 0", len(fe.RunShellCalls))
	}
	entries := b.agentListEntries()
	if len(entries) != 2 {
		t.Fatalf("filtered entries = %d, want 2 (only #42's windows)", len(entries))
	}
	for i, e := range entries {
		if e.cardNumber != 42 {
			t.Errorf("entry %d joined card #%d, want 42", i, e.cardNumber)
		}
	}
	view := b.View()
	if !strings.Contains(view, "Agents — #42") {
		t.Errorf("view missing the card-scoped title, got:\n%s", view)
	}
	if strings.Contains(view, "7-fix") {
		t.Errorf("card-scoped view leaked another card's window")
	}
}

func TestGoToAgent_FilteredModal_EnterSwitches(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, cardJumpWindows())
	b = sendKeys(t, b, "g", "a")
	b = sendKey(t, b, keyMsg("j")) // select 42-implement (dev:2)

	m, cmd := b.Update(arrowMsg(tea.KeyEnter))
	b = m.(Board)
	execCmds(cmd)

	if b.mode != normalMode {
		t.Errorf("mode after enter = %d, want normalMode (%d)", b.mode, normalMode)
	}
	if len(fe.RunShellCalls) != 1 {
		t.Fatalf("RunShell called %d times, want 1", len(fe.RunShellCalls))
	}
	want := "tmux select-window -t 'dev:2' && tmux switch-client -t 'dev'"
	if fe.RunShellCalls[0] != want {
		t.Errorf("RunShell = %q, want %q", fe.RunShellCalls[0], want)
	}
}

func TestGoToAgent_NoWindows_ShowsStatusMessage(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, []cenciwatch.WindowState{
		{Session: "dev", WindowIndex: "9", WindowName: "999-other", Status: "idle"},
	})

	b = sendKey(t, b, keyMsg("g")) // card #42 selected: no windows
	m, cmd := b.Update(keyMsg("a"))
	b = m.(Board)
	execCmds(cmd)

	if b.mode != normalMode {
		t.Errorf("mode after no-window jump = %d, want normalMode (%d)", b.mode, normalMode)
	}
	if len(fe.RunShellCalls) != 0 {
		t.Errorf("RunShell called %d times, want 0", len(fe.RunShellCalls))
	}
	if !strings.Contains(b.statusBar.View(200, 0, 0), "No agent windows") {
		t.Errorf("status = %q, want a no-agent-windows message", b.statusBar.View(200, 0, 0))
	}
}

// TestGoToAgent_StatePrecedence locks the full cenciwatch state precedence
// for the jump's zero-window branch: "no windows for this card" must only be
// claimed when a daemon snapshot is actually connected.
func TestGoToAgent_StatePrecedence(t *testing.T) {
	press := func(t *testing.T, mutate func(*Board)) Board {
		t.Helper()
		fe := &action.FakeExecutor{}
		b := newAgentListBoard(t, fe, nil)
		mutate(&b)
		b = sendKey(t, b, keyMsg("g"))
		m, cmd := b.Update(keyMsg("a"))
		updated := m.(Board)
		execCmds(cmd)
		return updated
	}

	t.Run("watcher disabled", func(t *testing.T) {
		b := press(t, func(b *Board) { b.cenciWatcher = nil; b.agentSnapshot = nil })
		if status := b.statusBar.View(200, 0, 0); !strings.Contains(status, "not enabled") {
			t.Errorf("status = %q, want the watcher-disabled message", status)
		}
	})

	t.Run("daemon not connected", func(t *testing.T) {
		b := press(t, func(b *Board) { b.agentSnapshot = nil })
		if status := b.statusBar.View(200, 0, 0); !strings.Contains(status, "Waiting for cenci-watch") {
			t.Errorf("status = %q, want the not-connected message", status)
		}
	})

	t.Run("connected with no matching windows", func(t *testing.T) {
		b := press(t, func(b *Board) {})
		if status := b.statusBar.View(200, 0, 0); !strings.Contains(status, "No agent windows for #42") {
			t.Errorf("status = %q, want the no-windows-for-card message", status)
		}
	})
}

// TestGoToAgent_RespectsActiveSearch locks the cursor-invariant rule: with
// a search active the cursor indexes the filtered list, so "g a" must act on
// the filtered selection (via selectedCard), not the raw column card at the
// same index.
func TestGoToAgent_RespectsActiveSearch(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, cardJumpWindows())
	b.searchQuery = "card b" // only card #7 visible; cursor 0 now means #7

	b = sendKey(t, b, keyMsg("g"))
	m, cmd := b.Update(keyMsg("a"))
	b = m.(Board)
	execCmds(cmd)

	if len(fe.RunShellCalls) != 1 {
		t.Fatalf("RunShell called %d times, want 1", len(fe.RunShellCalls))
	}
	want := "tmux select-window -t 'dev:4' && tmux switch-client -t 'dev'"
	if fe.RunShellCalls[0] != want {
		t.Errorf("RunShell = %q, want %q (card #7's window, not card #42's)", fe.RunShellCalls[0], want)
	}
}

// TestNormalMode_A_AfterCardScopedOpen_ListsAll guards the reset: a global
// open after a card-scoped one must not inherit the card filter.
func TestNormalMode_A_AfterCardScopedOpen_ListsAll(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, cardJumpWindows())
	b = sendKeys(t, b, "g", "a") // card-scoped (#42)
	b = sendKey(t, b, arrowMsg(tea.KeyEscape))

	b = sendKey(t, b, keyMsg("A"))

	if got := len(b.agentListEntries()); got != 3 {
		t.Errorf("global entries after a card-scoped open = %d, want 3", got)
	}
}

// --- Help ---

func TestHelp_ListsAgentListKeybindings(t *testing.T) {
	fe := &action.FakeExecutor{}
	b := newAgentListBoard(t, fe, threeWindows())

	content := b.buildHelpContent()

	agentsIdx := strings.Index(content, "\nAgents\n")
	if agentsIdx == -1 {
		t.Fatal("buildHelpContent() should contain an 'Agents' section header")
	}
	sectionContent := content[agentsIdx:]
	if nextSection := strings.Index(sectionContent[1:], "\n\n"); nextSection != -1 {
		sectionContent = sectionContent[:nextSection+1]
	}
	openDesc := mustFindCommand(t, keymap.CommandViewAgentList).Desc
	goToWindowDesc := mustFindCommand(t, keymap.CommandAgentListGoToWindow).Desc
	navigateDesc := mustFindCommand(t, keymap.CommandAgentListNext).Desc
	cancelDesc := mustFindCommand(t, keymap.CommandAgentListClose).Desc
	for _, want := range []string{"A", openDesc, goToWindowDesc, navigateDesc, cancelDesc} {
		if !strings.Contains(sectionContent, want) {
			t.Errorf("Agents help section missing %q", want)
		}
	}
}

// --- row-level clamp to modalWidth-4 cells (#596) ---
//
// Mirrors pr_list_test.go's row-clamp section: entry.window.WindowName,
// agentWindowRef, and entry.window.Agent are all bounded to their own
// per-field truncateCell budgets already, but the row's trailing
// "— <column> #N" card-link suffix carries entry.columnTitle completely
// unclamped. See pr_list_test.go's row-clamp section comment for why
// word-wrap alone (today's behavior) is not equivalent to a real clamp.

// newAgentListBoardWithColumns builds a board from the given columns (each
// hosting its own cards) and stores windows as the current watcher snapshot.
// Unlike newAgentListBoard (a single shared "Column A"), this lets row-clamp
// tests give two different cards two different column titles, so a wide/CJK
// column title on one row doesn't also wrap the other (unrelated) row used
// as the alignment baseline.
func newAgentListBoardWithColumns(t *testing.T, columns []provider.Column, fe *action.FakeExecutor, windows []cenciwatch.WindowState) Board {
	t.Helper()
	p := provider.NewFakeProvider()
	b := NewBoard(p, nil, nil, fe, "", "", "", 0, 0, "Working", false, false, nil, nil, true)
	msg := boardFetchedMsg{board: provider.Board{Columns: columns}}
	m, _ := b.Update(msg)
	board, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}
	board.Width = 120
	board.Height = 40
	board.cenciWatcher = &cenciwatch.FakeWatcher{}
	board.agentSnapshot = &cenciwatch.StateSnapshot{Windows: windows}
	return board
}

// TestAgentList_View_RowClamp_WideCJKWindowNameAndColumn_StaysOnSinglePhysicalLine
// covers an agent row whose window name and owning column title are both
// wide/CJK: the combined row must render as exactly one physical line, with
// the row's leading columns (status symbol + agentWindowRef) landing at the
// same cell offset as a plain ASCII row.
func TestAgentList_View_RowClamp_WideCJKWindowNameAndColumn_StaysOnSinglePhysicalLine(t *testing.T) {
	fe := &action.FakeExecutor{}
	columns := []provider.Column{
		{Title: "Column A", Cards: []provider.Card{{Number: 7, Title: "Card B"}}},
		{Title: strings.Repeat("专栏名称", 10), Cards: []provider.Card{{Number: 42, Title: "Card A"}}},
	}
	windows := []cenciwatch.WindowState{
		{Session: "dev", WindowIndex: "1", WindowName: "7-normal-window", Status: "idle"},
		{Session: "dev", WindowIndex: "2", WindowName: "42-" + strings.Repeat("测试标题", 20), Status: agentStatusRunning, Agent: "claude"},
	}
	b := newAgentListBoardWithColumns(t, columns, fe, windows)
	b = sendKey(t, b, keyMsg("A"))

	view := b.View()

	cjkRow := assertOneRow(t, view, "dev:2", "专栏")
	asciiRow := assertOneRow(t, view, "dev:1", "normal-window")

	asciiPrefixWidth := lipgloss.Width(asciiRow[:strings.Index(asciiRow, "dev:1")])
	cjkPrefixWidth := lipgloss.Width(cjkRow[:strings.Index(cjkRow, "dev:2")])
	if asciiPrefixWidth != cjkPrefixWidth {
		t.Errorf("column widths before the window ref differ: ascii row = %d, cjk row = %d\nascii row: %q\ncjk row:   %q",
			asciiPrefixWidth, cjkPrefixWidth, asciiRow, cjkRow)
	}
}

// TestAgentList_View_RowClamp_CutsTrailingCardSuffixNotLeadingColumns asserts
// the row-level clamp cuts the row's trailing "— <column> #<card>" suffix,
// not its leading status symbol/agentWindowRef/window-name/agent-kind
// columns: the card-number suffix must be entirely absent from the rendered
// view, while the row's own content still fits the modal's actual interior
// budget.
func TestAgentList_View_RowClamp_CutsTrailingCardSuffixNotLeadingColumns(t *testing.T) {
	fe := &action.FakeExecutor{}
	const cardNumber = 42
	windowName := "42-a moderately long window name for clamp testing purposes"
	columns := []provider.Column{
		{Title: "A Fairly Long Owning Column Title That Overflows The Row Budget", Cards: []provider.Card{{Number: cardNumber, Title: "Card A"}}},
	}
	windows := []cenciwatch.WindowState{
		{Session: "dev", WindowIndex: "1", WindowName: windowName, Status: agentStatusRunning, Agent: "claude"},
	}
	b := newAgentListBoardWithColumns(t, columns, fe, windows)
	b = sendKey(t, b, keyMsg("A"))

	view := b.View()

	cardSuffix := fmt.Sprintf("#%d", cardNumber)
	if strings.Contains(view, cardSuffix) {
		t.Errorf("view contains the trailing card-ref suffix %q; want the row-level clamp to cut it off the row entirely, not just word-wrap it onto a later physical line", cardSuffix)
	}

	row := assertOneRow(t, view, "dev:1")
	if !strings.Contains(row, windowName[:10]) {
		t.Errorf("row = %q, want it to still contain the leading window-name prefix %q", row, windowName[:10])
	}
	if !strings.Contains(row, "claude") {
		t.Errorf("row = %q, want it to still contain the agent kind badge %q", row, "claude")
	}
	// modalWidth (60) - 4 cells of Padding(1, 2): the row's actual interior
	// content budget (docs/terminal-rendering.md).
	if w := lipgloss.Width(modalRowContent(t, row)); w > 56 {
		t.Errorf("row content width = %d, want <= 56 (modalWidth 60 - 4)", w)
	}
}

func TestHerdrAgentNavigation(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "herdr.go")
	stub := `package main
import ("fmt"; "os"; "time")
func main() {
	if len(os.Args) != 4 || os.Args[1] != "agent" || os.Args[2] != "focus" || os.Args[3] != "ws-2:pane-3" {
		os.Exit(2)
	}
	if os.Getenv("FAIL_FOCUS") == "timeout" { time.Sleep(time.Minute) }
	if os.Getenv("FAIL_FOCUS") == "1" {
		fmt.Fprint(os.Stderr, "\x1b[31mpane\nclosed\x1b[0m")
		os.Exit(1)
	}
}`
	if err := os.WriteFile(source, []byte(stub), 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "Herdr CLI.exe")
	if out, err := exec.Command("go", "build", "-o", bin, source).CombinedOutput(); err != nil {
		t.Fatalf("build focus fixture: %v: %s", err, out)
	}
	t.Setenv("HERDR_BIN_PATH", bin)
	t.Setenv("PATH", dir)
	w := cenciwatch.WindowState{HerdrPaneID: "ws-2:pane-3", HerdrRepo: "org/project", WindowName: "42-review", Agent: "codex", Status: "unknown"}
	for _, menu := range []bool{false, true} {
		fe := &action.FakeExecutor{}
		b := newAgentListBoard(t, fe, []cenciwatch.WindowState{w})
		b.herdrHost, b.repoOwner, b.repoName = true, "org", "project"
		key := keyMsg("a")
		if menu {
			b = sendKey(t, b, keyMsg("A"))
			view := b.View()
			for _, s := range []string{"? " + w.HerdrPaneID, w.WindowName, "#42"} {
				if !strings.Contains(view, s) {
					t.Fatalf("Herdr row missing %q in %s", s, view)
				}
			}
			key = arrowMsg(tea.KeyEnter)
		} else {
			b = sendKey(t, b, keyMsg("g"))
		}
		m, cmd := b.Update(key)
		b = m.(Board)
		if b.mode != normalMode || cmd == nil || len(fe.RunShellCalls) != 0 {
			t.Fatalf("Herdr focus must run asynchronously without a shell (menu=%t)", menu)
		}
		for _, fail := range []bool{false, true} {
			want := "Switched to 42-review"
			t.Setenv("FAIL_FOCUS", "0")
			if fail {
				want = "Error: pane closed"
				t.Setenv("FAIL_FOCUS", "1")
			}
			updated := sendKey(t, b, cmd())
			if updated.statusBar.message != want {
				t.Errorf("focus result = %q, want %q", updated.statusBar.message, want)
			}
		}
	}
	t.Setenv("FAIL_FOCUS", "timeout")
	result := focusHerdrAgentCmd(w)().(herdrFocusMsg)
	if result.level != StatusError || !strings.Contains(result.message, "timed out") {
		t.Errorf("stalled focus returned %+v", result)
	}
}

func TestHerdrEmptyAgentStates(t *testing.T) {
	for _, tc := range []struct {
		want        string
		snapshot    *cenciwatch.StateSnapshot
		unavailable bool
	}{
		{"Waiting for Herdr", nil, false},
		{"Herdr agents unavailable", nil, true},
		{"No Herdr agents", &cenciwatch.StateSnapshot{}, false},
	} {
		b := newAgentListBoard(t, &action.FakeExecutor{}, nil)
		b.herdrHost, b.herdrUnavailable = true, tc.unavailable
		b.herdrWatcher = &cenciwatch.FakeWatcher{}
		b.cenciWatcher, b.agentSnapshot = nil, tc.snapshot
		modal := sendKey(t, b, keyMsg("A"))
		jump := sendKeys(t, b, "g", "a")
		if !strings.Contains(modal.View(), tc.want) || !strings.Contains(jump.statusBar.View(200, 0, 0), tc.want) {
			t.Errorf("wanted %q on both surfaces, got modal %q, jump %q", tc.want, modal.View(), jump.statusBar.View(200, 0, 0))
		}
	}
}

func TestHerdrSnapshotDoesNotSupplyTmuxCleanupTargets(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, []cenciwatch.WindowState{{WindowName: "42-herdr", Status: "idle"}})
	b.herdrHost = true
	if !b.agentSessionBusy(42) {
		t.Fatal("cleanup allowed before the tmux watcher delivered a snapshot")
	}
	b.cenciSnapshot = &cenciwatch.StateSnapshot{Windows: []cenciwatch.WindowState{{WindowName: "42-tmux", Status: "need-input"}}}
	if !b.agentSessionBusy(42) || b.resolveWindowName(42, "Review") != "42-tmux" {
		t.Fatal("cleanup and {window} must use the tmux agent even while displaying Herdr")
	}
}

func TestHerdrCardLinksFollowBoardRepository(t *testing.T) {
	b := newAgentListBoard(t, &action.FakeExecutor{}, []cenciwatch.WindowState{
		{WindowName: "42-ours", HerdrRepo: "ORG/project"},
		{WindowName: "42-theirs", HerdrRepo: "org/other"},
		{WindowName: "42-unknown"},
	})
	b.herdrHost, b.repoOwner, b.repoName = true, "org", "project"
	rows := b.agentListEntries()
	if len(rows) != 3 || rows[0].cardNumber != 42 || rows[1].cardNumber != 0 || rows[2].cardNumber != 0 {
		t.Fatalf("incorrect workspace list associations: %+v", rows)
	}
	for repo, want := range map[string]string{"project": "42-ours", "other": "42-theirs"} {
		b.repoName = repo
		matches := b.cardAgentWindows(42)
		if len(matches) != 1 || matches[0].WindowName != want {
			t.Fatalf("card #42 in %s matched %+v", repo, matches)
		}
	}
}
