package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/action"
	"github.com/matteobortolazzo/lazyboards/internal/config"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
)

// newActionMenuBoard returns a loaded fake-provider board with the default git
// actions wired (so the Git menu row is offered) and a recording executor.
func newActionMenuBoard(t *testing.T) Board {
	t.Helper()
	p := provider.NewFakeProvider()
	b := NewBoard(p, config.DefaultGitActions(), nil, &action.FakeExecutor{}, "matteobortolazzo", "lazyboards", "github", 0, 0, "Working", false, false, nil, nil, true)
	b = b.withKeymap(keymapsFromActions(t, nil, nil))
	return loadFromFakeProvider(t, b, p)
}

// openActionMenu presses enter and requires the menu to have opened.
func openActionMenu(t *testing.T, b Board) Board {
	t.Helper()
	b = sendKey(t, b, arrowMsg(tea.KeyEnter))
	if b.mode != actionMenuMode {
		t.Fatalf("after enter: mode = %d, want actionMenuMode (%d)", b.mode, actionMenuMode)
	}
	return b
}

func menuLabels(b Board) []string {
	var out []string
	for _, it := range b.actionMenu.items {
		if it.label != "" {
			out = append(out, it.label)
		}
	}
	return out
}

func menuRow(b Board, label string) (actionMenuItem, bool) {
	for _, it := range b.actionMenu.items {
		if it.label == label {
			return it, true
		}
	}
	return actionMenuItem{}, false
}

// defaultMenuHint is the Menu hint the default table for mode yields, built
// from the registry's default binding and the catalogue Desc rather than a
// copied literal.
func defaultMenuHint(t *testing.T, mode keymap.Mode) Hint {
	t.Helper()
	var keys []string
	for seq, binding := range keymap.Defaults().Modes[mode] {
		if binding.Kind == keymap.BindingCommand && binding.Command == keymap.CommandViewActionMenu {
			keys = append(keys, seq)
		}
	}
	if len(keys) != 1 {
		t.Fatalf("%s default table binds %q to %v, want exactly one key", mode, keymap.CommandViewActionMenu, keys)
	}
	return Hint{Key: keys[0], Desc: mustFindCommand(t, keymap.CommandViewActionMenu).Desc}
}

func descOf(t *testing.T, id keymap.CommandID) string {
	t.Helper()
	return mustFindCommand(t, id).Desc
}

// focusMenuRow moves the cursor onto the row labeled label with the down key.
func focusMenuRow(t *testing.T, b Board, label string) Board {
	t.Helper()
	for i := 0; i <= len(b.actionMenu.items); i++ {
		if b.actionMenu.items[b.actionMenu.cursor].label == label {
			return b
		}
		b = sendKey(t, b, arrowMsg(tea.KeyDown))
	}
	t.Fatalf("no menu row labeled %q in %v", label, menuLabels(b))
	return b
}

// runMenuRow focuses a row and presses enter, returning Update's board and cmd.
func runMenuRow(t *testing.T, b Board, label string) (Board, tea.Cmd) {
	t.Helper()
	b = focusMenuRow(t, b, label)
	m, cmd := b.Update(arrowMsg(tea.KeyEnter))
	out, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}
	return out, cmd
}

// pressSequence sends each key of a space-joined sequence through Update.
func pressSequence(t *testing.T, b Board, seq string) (Board, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range strings.Fields(seq) {
		m, c := b.Update(keyMsg(k))
		b, cmd = m.(Board), c
	}
	return b, cmd
}

func statusLine(b Board) string {
	return ansi.Strip(b.statusBar.View(300, 0, 0))
}

// menuState is the observable board state the parity matrix compares.
type menuState struct {
	mode          boardMode
	detailFocused bool
	pendingSeq    string
	pendingRefs   int
	refreshing    bool
	activeTab     int
	cardNumber    int
	quit          bool
	status        string
}

func snapshotMenuState(b Board, cmd tea.Cmd) menuState {
	return menuState{
		mode:          b.mode,
		detailFocused: b.detailFocused,
		pendingSeq:    b.pendingSeq,
		pendingRefs:   len(b.pendingRefs),
		refreshing:    b.refreshing,
		activeTab:     b.ActiveTab,
		cardNumber:    b.selectedCard().Number,
		quit:          cmdIsQuit(cmd),
		status:        statusLine(b),
	}
}

// shownDefaultNormalKeys returns the default normal-table sequence of every
// shown command, sorted for a deterministic subtest order.
func shownDefaultNormalKeys() []string {
	var seqs []string
	for seq, binding := range keymap.Defaults().Modes[keymap.ModeNormal] {
		if binding.Kind == keymap.BindingCommand && keymap.ShownInActionMenu(binding.Command) {
			seqs = append(seqs, seq)
		}
	}
	sort.Strings(seqs)
	return seqs
}

func TestActionMenu_EnterOpensFromListAndDetail_EscAndLeftCloseRestoringHints(t *testing.T) {
	for _, closeKey := range []tea.KeyType{tea.KeyEsc, tea.KeyLeft} {
		for _, fromDetail := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v_detail=%v", closeKey, fromDetail), func(t *testing.T) {
				b := newActionMenuBoard(t)
				if fromDetail {
					b = sendKey(t, b, keyMsg("l"))
				}
				before := statusLine(b)

				b = openActionMenu(t, b)
				wantOrigin := keymap.ModeNormal
				if fromDetail {
					wantOrigin = keymap.ModeDetail
				}
				if b.actionMenu.origin != wantOrigin {
					t.Errorf("origin = %q, want %q", b.actionMenu.origin, wantOrigin)
				}
				if got := statusLine(b); got == before {
					t.Errorf("status bar still shows the %v hints while the menu is open: %q", wantOrigin, got)
				}

				b = sendKey(t, b, arrowMsg(closeKey))
				if b.mode != normalMode {
					t.Errorf("mode = %d after close, want normalMode", b.mode)
				}
				if b.detailFocused != fromDetail {
					t.Errorf("detailFocused = %v after close, want %v", b.detailFocused, fromDetail)
				}
				if got := statusLine(b); got != before {
					t.Errorf("status bar after close = %q, want the pre-open %q", got, before)
				}
			})
		}
	}
}

func TestActionMenu_RowsDeriveFromTheRegistry(t *testing.T) {
	b := openActionMenu(t, newActionMenuBoard(t))
	defaults := keymap.Defaults().Modes[keymap.ModeNormal]

	want := map[string]keymap.CommandID{}
	for _, seq := range shownDefaultNormalKeys() {
		id := defaults[seq].Command
		want[descOf(t, id)] = id
	}

	got := map[string]bool{}
	for _, it := range b.actionMenu.items {
		if it.label == "" {
			continue
		}
		got[it.label] = true
		if it.binding.Kind != keymap.BindingCommand || !keymap.ShownInActionMenu(it.binding.Command) {
			t.Errorf("row %q carries binding %+v, want a shown built-in command", it.label, it.binding)
			continue
		}
		if wantDesc := descOf(t, it.binding.Command); it.label != wantDesc {
			t.Errorf("row label = %q, want the catalogue Desc %q", it.label, wantDesc)
		}
		bound := false
		for seq, binding := range defaults {
			if binding.Command == it.binding.Command && glyphOrKey(seq) == it.key {
				bound = true
			}
		}
		if !bound {
			t.Errorf("row %q shows key %q, which the default table does not bind to %q", it.label, it.key, it.binding.Command)
		}
	}
	for label := range want {
		if !got[label] {
			t.Errorf("no row for shown default command %q", label)
		}
	}
	for label := range got {
		if _, ok := want[label]; !ok {
			t.Errorf("unexpected row %q", label)
		}
	}
}

func TestActionMenu_GroupsAreSeparatedCardBoardApp(t *testing.T) {
	b := openActionMenu(t, newActionMenuBoard(t))
	items := b.actionMenu.items

	if items[0].label == "" || items[len(items)-1].label == "" {
		t.Fatalf("menu starts or ends with a separator")
	}
	separators := 0
	for i, it := range items {
		if it.label != "" {
			continue
		}
		separators++
		if items[i-1].label == "" {
			t.Errorf("two adjacent separators at %d", i)
		}
	}
	if separators != 2 {
		t.Errorf("separators = %d, want 2 (card | board and views | app)", separators)
	}

	index := func(id keymap.CommandID) int {
		for i, it := range items {
			if it.label == descOf(t, id) {
				return i
			}
		}
		t.Fatalf("no row for %q", id)
		return -1
	}
	if !(index(keymap.CommandCardEdit) < index(keymap.CommandCardNew) && index(keymap.CommandCardNew) < index(keymap.CommandHelp)) {
		t.Errorf("group order wrong: card row %d, board row %d, app row %d", index(keymap.CommandCardEdit), index(keymap.CommandCardNew), index(keymap.CommandHelp))
	}
}

func TestActionMenu_RunMatchesKeyPress(t *testing.T) {
	for _, fromDetail := range []bool{false, true} {
		for _, seq := range shownDefaultNormalKeys() {
			t.Run(fmt.Sprintf("detail=%v/%s", fromDetail, seq), func(t *testing.T) {
				id := keymap.Defaults().Modes[keymap.ModeNormal][seq].Command
				label := descOf(t, id)

				viaMenu := newActionMenuBoard(t)
				if fromDetail {
					viaMenu = sendKey(t, viaMenu, keyMsg("l"))
				}
				viaMenu = openActionMenu(t, viaMenu)
				viaMenu, menuCmd := runMenuRow(t, viaMenu, label)
				got := snapshotMenuState(viaMenu, menuCmd)

				direct := newActionMenuBoard(t)
				detailKey := false
				if fromDetail {
					_, detailKey = keymap.Defaults().Modes[keymap.ModeDetail][seq]
					if detailKey {
						direct = sendKey(t, direct, keyMsg("l"))
					}
				}
				direct, directCmd := pressSequence(t, direct, seq)
				want := snapshotMenuState(direct, directCmd)

				if fromDetail && !detailKey {
					// The detail table does not bind this command: its key press
					// is a no-op there, so the reference is the normal-mode press,
					// with the detail panel still focused afterwards and the hint
					// bar belonging to whichever surface the command left.
					want.detailFocused = got.detailFocused
					want.status = got.status
					if !got.detailFocused {
						t.Errorf("running %q from the detail panel blurred it", label)
					}
				}
				if got != want {
					t.Errorf("running %q from the menu = %+v, want the key press's %+v", label, got, want)
				}
				if got.pendingSeq != "" {
					t.Errorf("running %q left a pending key sequence %q", label, got.pendingSeq)
				}
			})
		}
	}
}

func TestActionMenu_RunQuitRowQuits(t *testing.T) {
	b := openActionMenu(t, newActionMenuBoard(t))
	_, cmd := runMenuRow(t, b, descOf(t, keymap.CommandQuit))
	assertQuitCmd(t, keymap.ModeActionMenu, cmd)
}

func TestActionMenu_CtrlCQuits(t *testing.T) {
	b := openActionMenu(t, newActionMenuBoard(t))
	m, cmd := b.Update(arrowMsg(tea.KeyCtrlC))
	if _, ok := m.(Board); !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}
	assertQuitCmd(t, keymap.ModeActionMenu, cmd)
}

func TestActionMenu_RemapShowsNewKeyAndUnbindRemovesRow(t *testing.T) {
	yaml := "keymaps:\n  normal:\n    f: ~\n    f2: board.filter\n    s: ~\n"
	b := openActionMenu(t, newKeymapConfigLoadedTestBoard(t, yaml))

	filter, ok := menuRow(b, descOf(t, keymap.CommandBoardFilter))
	if !ok {
		t.Fatalf("no Filter row after rebinding it onto f2: %v", menuLabels(b))
	}
	if filter.key != "f2" {
		t.Errorf("Filter row key = %q, want f2", filter.key)
	}
	if _, ok := menuRow(b, descOf(t, keymap.CommandBoardSortOrder)); ok {
		t.Errorf("Sort order row still listed after its only key was unbound")
	}
}

func TestActionMenu_DetailOnlyBindingShowsAndRunsFromDetail(t *testing.T) {
	yaml := "keymaps:\n  detail:\n    f3: card.close\n"
	b := newKeymapConfigLoadedTestBoard(t, yaml)
	b = sendKey(t, b, keyMsg("l"))
	b = openActionMenu(t, b)

	closeRow, ok := menuRow(b, descOf(t, keymap.CommandCardClose))
	if !ok {
		t.Fatalf("no Close card row from the detail origin: %v", menuLabels(b))
	}
	if closeRow.key != "f3" {
		t.Errorf("Close card key = %q, want the detail table's f3 (origin wins over normal's x)", closeRow.key)
	}
	if b.actionMenu.origin != keymap.ModeDetail {
		t.Fatalf("origin = %q, want detail", b.actionMenu.origin)
	}

	b, _ = runMenuRow(t, b, closeRow.label)
	if b.mode != closeConfirmMode {
		t.Errorf("mode = %d after running Close card, want closeConfirmMode", b.mode)
	}
	if !b.detailFocused {
		t.Errorf("detailFocused = false, want the detail panel to stay focused")
	}
}

func TestActionMenu_NoVisibleCardHidesTheCardGroup(t *testing.T) {
	empty := provider.Board{Columns: []provider.Column{{Title: "Empty"}}}
	filtered := newActionMenuBoard(t)
	setActiveFilter(&filtered, filterByLabel, "label-that-no-card-has")

	cases := map[string]Board{
		"empty column":     sendKey(t, newActionMenuBoard(t), boardFetchedMsg{board: empty}),
		"filter hides all": filtered,
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			if len(b.visibleCards()) != 0 {
				t.Fatalf("precondition: %d visible cards, want 0", len(b.visibleCards()))
			}
			b = openActionMenu(t, b)
			for _, it := range b.actionMenu.items {
				if it.label != "" && keymap.RequiresCard(it.binding.Command) {
					t.Errorf("card row %q offered with no visible card", it.label)
				}
			}
			if _, ok := menuRow(b, descOf(t, keymap.CommandCardNew)); !ok {
				t.Errorf("board row %q missing: only the card group should be hidden", descOf(t, keymap.CommandCardNew))
			}
			if b.actionMenu.items[0].label == "" {
				t.Errorf("menu starts with a separator after its first group was omitted")
			}
		})
	}
}

func TestActionMenu_CardCommandsAreNoOpsOnAnEmptyBoard(t *testing.T) {
	b := sendKey(t, newActionMenuBoard(t), boardFetchedMsg{board: provider.Board{Columns: []provider.Column{{Title: "Empty"}}}})
	for _, c := range keymap.Commands() {
		if !keymap.RequiresCard(c.ID) {
			continue
		}
		m, _ := b.runNormalCommand(c.ID)
		if after := m.(Board); after.mode != normalMode {
			t.Errorf("%s on an empty board moved to mode %d, want normalMode", c.ID, after.mode)
		}
	}
}

func TestActionMenu_GitMenuRowNeedsAGitRepo(t *testing.T) {
	b := openActionMenu(t, newKeymapConfigLoadedTestBoard(t, "keymaps: {}\n"))
	if _, ok := menuRow(b, descOf(t, keymap.CommandViewGitPanel)); ok {
		t.Errorf("Git menu row offered on a board with no git actions, where running it is a silent no-op")
	}
}

func TestActionMenu_NoActionsAvailableDoesNotOpen(t *testing.T) {
	override := keymap.Table{}
	for _, seq := range shownDefaultNormalKeys() {
		override[seq] = keymap.UnboundBinding()
	}
	b := boardWithOverrideKeymap(t, newActionMenuBoard(t), map[keymap.Mode]keymap.Table{keymap.ModeNormal: override}, nil)
	b = sendKey(t, b, arrowMsg(tea.KeyEnter))
	if b.mode != normalMode {
		t.Errorf("mode = %d, want normalMode: a menu with no rows must not open", b.mode)
	}
	if got := statusLine(b); !strings.Contains(got, "No actions available") {
		t.Errorf("status = %q, want the No actions available message", got)
	}
}

func TestActionMenu_CursorNeverRestsOnASeparator(t *testing.T) {
	for _, key := range []tea.KeyType{tea.KeyDown, tea.KeyUp} {
		b := openActionMenu(t, newActionMenuBoard(t))
		if b.actionMenu.items[b.actionMenu.cursor].label == "" {
			t.Fatalf("cursor starts on a separator")
		}
		for i := 0; i < 2*len(b.actionMenu.items); i++ {
			b = sendKey(t, b, arrowMsg(key))
			if b.actionMenu.items[b.actionMenu.cursor].label == "" {
				t.Fatalf("%v: cursor on a separator after %d presses", key, i+1)
			}
		}
	}
}

func TestActionMenu_ScrollingKeepsCursorVisibleWithinTheTerminal(t *testing.T) {
	const height = 12
	b := newActionMenuBoard(t)
	b = sendKey(t, b, tea.WindowSizeMsg{Width: 120, Height: height})
	b = openActionMenu(t, b)

	for i := 0; i < len(b.actionMenu.items)+2; i++ {
		lines := viewLines(b)
		if len(lines) > height {
			t.Fatalf("step %d: view has %d lines, want <= %d", i, len(lines), height)
		}
		label := b.actionMenu.items[b.actionMenu.cursor].label
		if !strings.Contains(strings.Join(lines, "\n"), label) {
			t.Fatalf("step %d: cursor row %q is not visible:\n%s", i, label, strings.Join(lines, "\n"))
		}
		b = sendKey(t, b, arrowMsg(tea.KeyDown))
	}
}

func TestActionMenu_FitsANarrowTerminal(t *testing.T) {
	b := openActionMenu(t, newCompactTestBoard(t, 44, 24))
	for i, line := range viewLines(b) {
		if w := ansi.StringWidth(line); w > 44 {
			t.Errorf("line %d is %d cells wide, want <= 44", i, w)
		}
	}
}

func TestActionMenu_WheelMovesCursorSkippingSeparatorsAndClamps(t *testing.T) {
	b := openActionMenu(t, newActionMenuBoard(t))
	b.mouseEnabled = true
	wheel := func(b Board, button tea.MouseButton) Board {
		return sendKey(t, b, tea.MouseMsg{Button: button, Action: tea.MouseActionPress})
	}

	if got := wheel(b, tea.MouseButtonWheelUp).actionMenu.cursor; got != b.actionMenu.cursor {
		t.Errorf("wheel up at the first row moved the cursor to %d", got)
	}
	for i := 0; i < len(b.actionMenu.items)+2; i++ {
		b = wheel(b, tea.MouseButtonWheelDown)
		if b.actionMenu.items[b.actionMenu.cursor].label == "" {
			t.Fatalf("wheel down landed on a separator")
		}
	}
	if last := len(b.actionMenu.items) - 1; b.actionMenu.cursor != last {
		t.Errorf("cursor = %d after scrolling past the end, want the last row %d (clamped, no wrap)", b.actionMenu.cursor, last)
	}
	for i := 0; i < len(b.actionMenu.items)+2; i++ {
		b = wheel(b, tea.MouseButtonWheelUp)
		if b.actionMenu.items[b.actionMenu.cursor].label == "" {
			t.Fatalf("wheel up landed on a separator")
		}
	}
	if b.actionMenu.cursor != 0 {
		t.Errorf("cursor = %d after scrolling past the start, want 0", b.actionMenu.cursor)
	}
}

// menuKeyMsg turns a hint key name into the tea.KeyMsg that produces it.
func menuKeyMsg(name string) tea.KeyMsg {
	named := map[string]tea.KeyType{
		"esc": tea.KeyEsc, "enter": tea.KeyEnter, "up": tea.KeyUp, "down": tea.KeyDown,
		"left": tea.KeyLeft, "right": tea.KeyRight, "f1": tea.KeyF1, "f2": tea.KeyF2,
		"f3": tea.KeyF3, "f4": tea.KeyF4,
	}
	if kt, ok := named[name]; ok {
		return arrowMsg(kt)
	}
	return keyMsg(name)
}

// TestActionMenu_HintKeysAlwaysDispatch is the hint<->dispatch invariant for
// the menu's hint bar: every key a hint advertises must do what its label says,
// under the default table and a remapped one.
func TestActionMenu_HintKeysAlwaysDispatch(t *testing.T) {
	remapped := map[keymap.Mode]keymap.Table{keymap.ModeActionMenu: {
		"esc": keymap.UnboundBinding(), "left": keymap.UnboundBinding(), "f1": keymap.CommandBinding(keymap.CommandActionMenuClose),
		"enter": keymap.UnboundBinding(), "f4": keymap.CommandBinding(keymap.CommandActionMenuRun),
		"j": keymap.UnboundBinding(), "down": keymap.UnboundBinding(), "f2": keymap.CommandBinding(keymap.CommandActionMenuNext),
		"k": keymap.UnboundBinding(), "up": keymap.UnboundBinding(), "f3": keymap.CommandBinding(keymap.CommandActionMenuPrev),
	}}
	tables := map[string]map[keymap.Mode]keymap.Table{"default": nil, "remapped": remapped}

	for name, override := range tables {
		t.Run(name, func(t *testing.T) {
			base := newActionMenuBoard(t)
			if override != nil {
				base = boardWithOverrideKeymap(t, base, override, nil)
			}
			hints := openActionMenu(t, base).actionMenuHints()
			if len(hints) != 3 {
				t.Fatalf("hints = %+v, want Cancel, Navigate and Run", hints)
			}
			for _, h := range hints {
				for _, key := range strings.Split(h.Key, "/") {
					b := openActionMenu(t, base)
					start := b.actionMenu.cursor
					b = sendKey(t, b, menuKeyMsg(key))
					switch h.Desc {
					case descOf(t, keymap.CommandActionMenuClose), descOf(t, keymap.CommandActionMenuRun):
						if b.mode == actionMenuMode {
							t.Errorf("hint %q (%s) did not leave the menu", key, h.Desc)
						}
					case descOf(t, keymap.CommandActionMenuNext):
						if b.actionMenu.cursor == start {
							t.Errorf("hint %q (%s) did not move the cursor", key, h.Desc)
						}
					default:
						t.Errorf("unexpected hint %+v", h)
					}
				}
			}
		})
	}
}

func TestActionMenu_StatusBarOffersMenuHintFromTheRegistry(t *testing.T) {
	b := newActionMenuBoard(t)
	for mode, hints := range map[keymap.Mode][]Hint{keymap.ModeNormal: b.registryHints(keymap.ModeNormal), keymap.ModeDetail: b.registryHints(keymap.ModeDetail)} {
		if want := defaultMenuHint(t, mode); len(hints) == 0 || hints[0] != want {
			t.Errorf("%s hints = %+v, want %+v first", mode, hints, want)
		}
	}
	want := defaultMenuHint(t, keymap.ModeNormal)
	unbound := boardWithOverrideKeymap(t, b, map[keymap.Mode]keymap.Table{keymap.ModeNormal: {want.Key: keymap.UnboundBinding()}}, nil)
	for _, h := range unbound.registryHints(keymap.ModeNormal) {
		if h == want {
			t.Errorf("Menu hint still advertised after %q was unbound", want.Key)
		}
	}
}

func TestActionMenu_HelpListsTheMenuSectionOpenedByEnter(t *testing.T) {
	content := newActionMenuBoard(t).buildHelpContent()
	section := helpSectionBody(t, content, "Action Menu")
	row := regexp.MustCompile(`(?m)^  enter\s+` + regexp.QuoteMeta(descOf(t, keymap.CommandViewActionMenu)) + `$`)
	if !row.MatchString(section) {
		t.Errorf("Action Menu help section has no opener row, got:\n%s", section)
	}
}
