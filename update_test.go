package main

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/matteobortolazzo/lazyboards/internal/config"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
)

// --- moveCursor: shared always-wrapping cursor helper ---
//
// moveCursor is the single implementation shared by all four modal list
// handlers (PR list, agents list, assignee picker, git menu). It always
// wraps: moving down past the last index lands on 0, moving up past 0 lands
// on the last index. Lists of length <= 1 are a no-op in either direction
// (docs/list-cursor-invariants.md: mutation-site invariants apply uniformly
// across every consumer of a shared helper).

func TestMoveCursor_WrapsPastLastToFirst(t *testing.T) {
	const length = 3
	got := moveCursor(length-1, length, true)
	if got != 0 {
		t.Errorf("moveCursor(%d, %d, down) = %d, want 0 (wrap from last to first)", length-1, length, got)
	}
}

func TestMoveCursor_WrapsPastFirstToLast(t *testing.T) {
	const length = 3
	got := moveCursor(0, length, false)
	if got != length-1 {
		t.Errorf("moveCursor(0, %d, up) = %d, want %d (wrap from first to last)", length, got, length-1)
	}
}

func TestMoveCursor_EmptyList_NoOp(t *testing.T) {
	const length = 0
	if got := moveCursor(0, length, true); got != 0 {
		t.Errorf("moveCursor(0, %d, down) = %d, want 0 (empty list is a no-op)", length, got)
	}
	if got := moveCursor(0, length, false); got != 0 {
		t.Errorf("moveCursor(0, %d, up) = %d, want 0 (empty list is a no-op)", length, got)
	}
}

func TestMoveCursor_SingleItem_NoOp(t *testing.T) {
	const length = 1
	if got := moveCursor(0, length, true); got != 0 {
		t.Errorf("moveCursor(0, %d, down) = %d, want 0 (single-item list is a no-op)", length, got)
	}
	if got := moveCursor(0, length, false); got != 0 {
		t.Errorf("moveCursor(0, %d, up) = %d, want 0 (single-item list is a no-op)", length, got)
	}
}

// --- Quit ---

func TestQuit_Q_ReturnsQuitCmd(t *testing.T) {
	b := newLoadedTestBoard(t)
	_, cmd := b.Update(keyMsg("q"))
	if cmd == nil {
		t.Error("'q' key should return a non-nil Cmd (tea.Quit)")
	}
}

func TestQuit_CtrlC_ReturnsQuitCmd(t *testing.T) {
	b := newLoadedTestBoard(t)
	_, cmd := b.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Error("Ctrl+C should return a non-nil Cmd (tea.Quit)")
	}
}

// --- Window Resize ---

func TestWindowResize_UpdatesDimensions(t *testing.T) {
	b := newLoadedTestBoard(t)
	wantWidth := 120
	wantHeight := 40
	m, _ := b.Update(tea.WindowSizeMsg{Width: wantWidth, Height: wantHeight})
	updated, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}
	if updated.Width != wantWidth {
		t.Errorf("Width = %d, want %d", updated.Width, wantWidth)
	}
	if updated.Height != wantHeight {
		t.Errorf("Height = %d, want %d", updated.Height, wantHeight)
	}
}

// --- Status Bar ---

func TestStatusBar_HintsUpdateOnColumnSwitch(t *testing.T) {
	globalActions := map[string]config.Action{
		"X": {Name: "Global Open", Type: "url", URL: "https://global.com/{number}"},
	}
	columnConfigs := []testColumn{
		{Name: "New"}, // No column-level actions.
		{
			Name: "Refined",
			Actions: map[string]config.Action{
				"X": {Name: "Deploy", Type: "url", URL: "https://deploy.com/{number}"},
			},
		},
		{Name: "Implementing"},
		{Name: "Implemented"},
	}
	b, _ := newColumnActionTestBoard(t, globalActions, columnConfigs)

	// On column 0: should show global action hint.
	view0 := b.View()
	if !strings.Contains(view0, "Global Open") {
		t.Errorf("on column 0, View() should contain %q, got:\n%s", "Global Open", view0)
	}

	// Tab to column 1: should show column-level action hint overriding global.
	b = sendKey(t, b, arrowMsg(tea.KeyTab))
	view1 := b.View()
	if !strings.Contains(view1, "Deploy") {
		t.Errorf("on column 1, View() should contain %q, got:\n%s", "Deploy", view1)
	}
	if strings.Contains(view1, "Global Open") {
		t.Errorf("on column 1, View() should NOT contain %q", "Global Open")
	}

	// Shift+tab back to column 0: should show global hint again.
	b = sendKey(t, b, arrowMsg(tea.KeyShiftTab))
	view0again := b.View()
	if !strings.Contains(view0again, "Global Open") {
		t.Errorf("back on column 0, View() should contain %q, got:\n%s", "Global Open", view0again)
	}
}

// hintIndex returns the position of the first hint with the given key, or -1.
func hintIndex(hints []Hint, key string) int {
	for i, h := range hints {
		if h.Key == key {
			return i
		}
	}
	return -1
}

func TestHelpHint_PresentAndLeftmostOnNewBoard(t *testing.T) {
	b := newTestBoard(t)

	help := hintIndex(b.normalHints, "?")
	if help == -1 {
		t.Fatalf("normalHints should contain a %q hint, got: %+v", "?", b.normalHints)
	}
	if b.normalHints[help].Desc != "Help" {
		t.Errorf("? hint Desc = %q, want %q", b.normalHints[help].Desc, "Help")
	}
	if e := hintIndex(b.normalHints, "e"); e != -1 && help > e {
		t.Errorf("? hint (index %d) should appear before e (index %d)", help, e)
	}
	if n := hintIndex(b.normalHints, "n"); n != -1 && help > n {
		t.Errorf("? hint (index %d) should appear before n (index %d)", help, n)
	}
}

func TestHelpHint_SurvivesRebuildAfterFetch(t *testing.T) {
	b := newLoadedTestBoard(t)

	help := hintIndex(b.normalHints, "?")
	if help == -1 {
		t.Fatalf("after board fetch, normalHints should contain a %q hint, got: %+v", "?", b.normalHints)
	}
	// It must directly follow the leading Menu hint so it survives
	// left-to-right truncation on narrow bars.
	if menu := hintIndex(b.normalHints, defaultMenuHint(t, keymap.ModeNormal).Key); menu != 0 || help != 1 {
		t.Errorf("Menu hint (index %d) should lead and ? hint (index %d) follow it: %+v", menu, help, b.normalHints)
	}
	for _, key := range []string{"e", "n"} {
		if i := hintIndex(b.normalHints, key); i != -1 && help > i {
			t.Errorf("? hint (index %d) should appear before %q (index %d)", help, key, i)
		}
	}
}

func TestHelpHint_PresentWhenCardSelected(t *testing.T) {
	b := newLoadedTestBoard(t)
	requireColumns(t, b)

	// Move the cursor to select a card, then rebuild hints.
	b = sendKey(t, b, keyMsg("j"))

	if hintIndex(b.normalHints, "?") == -1 {
		t.Errorf("with a card selected, normalHints should contain a %q hint, got: %+v", "?", b.normalHints)
	}
}

func TestNormalHints_TrimmedAndReorderedAfterFetch(t *testing.T) {
	b := newLoadedTestBoard(t)

	// n (New) must come before e (Edit) in the static hint ordering.
	n := hintIndex(b.normalHints, "n")
	e := hintIndex(b.normalHints, "e")
	if n == -1 {
		t.Fatalf("normalHints should contain an %q hint, got: %+v", "n", b.normalHints)
	}
	if e == -1 {
		t.Fatalf("normalHints should contain an %q hint, got: %+v", "e", b.normalHints)
	}
	if n > e {
		t.Errorf("n hint (index %d) should appear before e hint (index %d): %+v", n, e, b.normalHints)
	}

	// The conditional o/p/a/f hints must never appear in the always-visible
	// hint bar; the keybindings stay functional and remain listed in the
	// '?' Help popup, but hint-bar visibility is removed.
	for _, key := range []string{"o", "p", "a", "f"} {
		if i := hintIndex(b.normalHints, key); i != -1 {
			t.Errorf("normalHints should NOT include %q hint, found at index %d: %+v", key, i, b.normalHints)
		}
	}
}

func TestStatusBar_ColumnOnlyActionAppearsOnlyInColumn(t *testing.T) {
	// No global action for "X".
	globalActions := map[string]config.Action{}
	columnConfigs := []testColumn{
		{
			Name: "New",
			Actions: map[string]config.Action{
				"X": {Name: "Special", Type: "url", URL: "https://special.com/{number}"},
			},
		},
		{Name: "Refined"},
		{Name: "Implementing"},
		{Name: "Implemented"},
	}
	b, _ := newColumnActionTestBoard(t, globalActions, columnConfigs)

	// On column 0: should show the column-only action hint.
	view0 := b.View()
	if !strings.Contains(view0, "Special") {
		t.Errorf("on column 0, View() should contain %q, got:\n%s", "Special", view0)
	}

	// Tab to column 1: should NOT show the column-only action hint.
	b = sendKey(t, b, arrowMsg(tea.KeyTab))
	view1 := b.View()
	if strings.Contains(view1, "Special") {
		t.Errorf("on column 1, View() should NOT contain %q", "Special")
	}
}

// --- Update check notice (#444) ---
//
// checkForUpdateCmd (the external GitHub HTTP shim) does only the fetch; the
// updateCheckMsg handler in Update() does the version comparison (reading
// appVersion()) and sets/clears the sticky status-bar notice. version is the
// same injected-ldflag global appVersion() reads (see version_test.go).

func withVersion(t *testing.T, v string) {
	t.Helper()
	saved := version
	t.Cleanup(func() { version = saved })
	version = v
}

func TestUpdateCheckMsg_NewerVersion_SetsStickyMessage(t *testing.T) {
	withVersion(t, "v1.0.0")

	b := newLoadedTestBoard(t)
	m, cmd := b.Update(updateCheckMsg{latest: "v1.1.0"})
	updated, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}

	if !updated.statusBar.HasStickyMessage() {
		t.Error("expected a sticky message to be set for a newer latest version")
	}
	updated.Width = 120
	updated.Height = 40
	view := updated.View()
	if !strings.Contains(view, "v1.0.0") {
		t.Errorf("View() = %q, want it to mention the current version %q", view, "v1.0.0")
	}
	if !strings.Contains(view, "v1.1.0") {
		t.Errorf("View() = %q, want it to mention the latest version %q", view, "v1.1.0")
	}
	if !strings.Contains(view, "go install github.com/matteobortolazzo/lazyboards@latest") {
		t.Errorf("View() = %q, want it to tell the user how to update", view)
	}
	if cmd != nil {
		t.Errorf("Update(updateCheckMsg) cmd = %v, want nil (no further async work needed)", cmd)
	}
}

func TestUpdateCheckMsg_SameVersion_NoSticky(t *testing.T) {
	withVersion(t, "v1.0.0")

	b := newLoadedTestBoard(t)
	m, cmd := b.Update(updateCheckMsg{latest: "v1.0.0"})
	updated, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}

	if updated.statusBar.HasStickyMessage() {
		t.Error("expected no sticky message when the latest version equals the running version")
	}
	if cmd != nil {
		t.Errorf("Update(updateCheckMsg) cmd = %v, want nil", cmd)
	}
}

func TestUpdateCheckMsg_OlderLatest_NoSticky(t *testing.T) {
	withVersion(t, "v1.2.0")

	b := newLoadedTestBoard(t)
	m, cmd := b.Update(updateCheckMsg{latest: "v1.1.0"})
	updated, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}

	if updated.statusBar.HasStickyMessage() {
		t.Error("expected no sticky message when the latest version is older than the running version")
	}
	if cmd != nil {
		t.Errorf("Update(updateCheckMsg) cmd = %v, want nil", cmd)
	}
}

func TestUpdateCheckMsg_FetchError_NoStickyNoCrash(t *testing.T) {
	withVersion(t, "v1.0.0")

	b := newLoadedTestBoard(t)
	m, cmd := b.Update(updateCheckMsg{err: errors.New("network error")})
	updated, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}

	if updated.statusBar.HasStickyMessage() {
		t.Error("expected no sticky message when the update check failed")
	}
	if cmd != nil {
		t.Errorf("Update(updateCheckMsg) cmd = %v, want nil", cmd)
	}
}

// TestKeyPress_DismissesStickyMessage_AndStillPerformsNormalAction verifies
// the sticky notice is dismissed by the user's next keypress, and that the
// key's own normal action/cmd still fires -- no new dedicated keybinding is
// introduced, so the dismiss must fall through to the per-mode handler rather
// than swallowing the key.
func TestKeyPress_DismissesStickyMessage_AndStillPerformsNormalAction(t *testing.T) {
	withVersion(t, "v1.0.0")

	b := newLoadedTestBoard(t)
	m, _ := b.Update(updateCheckMsg{latest: "v1.1.0"})
	primed, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}
	if !primed.statusBar.HasStickyMessage() {
		t.Fatalf("test setup: sticky message should be set before the keypress")
	}

	// 'q' in normal mode performs its own action (tea.Quit) independent of the
	// sticky-dismiss wiring.
	m2, cmd := primed.Update(keyMsg("q"))
	updated, ok := m2.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m2)
	}

	if updated.statusBar.HasStickyMessage() {
		t.Error("keypress should dismiss the sticky message")
	}
	if cmd == nil {
		t.Error("keypress 'q' should still perform its normal action (a non-nil tea.Quit cmd)")
	}
}

// TestKeyPress_NoStickyMessage_NoOpDismiss verifies dismissing an absent
// sticky message is a harmless no-op: the key's normal action still fires
// and no sticky message appears out of nowhere.
func TestKeyPress_NoStickyMessage_NoOpDismiss(t *testing.T) {
	b := newLoadedTestBoard(t)
	if b.statusBar.HasStickyMessage() {
		t.Fatalf("test setup: no sticky message should be set")
	}

	m, cmd := b.Update(keyMsg("q"))
	updated, ok := m.(Board)
	if !ok {
		t.Fatalf("Update returned %T, want Board", m)
	}

	if updated.statusBar.HasStickyMessage() {
		t.Error("no sticky message should appear from a plain keypress")
	}
	if cmd == nil {
		t.Error("keypress 'q' should still perform its normal action (a non-nil tea.Quit cmd)")
	}
}

// --- #547: error sinks flatten unclassified error text before storage ---
//
// boardFetchErrorMsg, cardCreateErrorMsg, and configSaveErrorMsg each store
// provider.SanitizeError's output verbatim today: SanitizeError falls
// through to raw err.Error() for any error type it doesn't classify, so
// server-/network-controlled text (a newline plus an ANSI escape, here)
// reaches b.loadErr/b.validationErr unsanitized and is later rendered
// verbatim (view.go's error screen and the create/config modals).

func TestErrorHandlers_SanitizeUnclassifiedErrorText(t *testing.T) {
	hostileErr := errors.New("boom\n\x1b[31mred\x1b[0m")

	cases := []struct {
		name       string
		msg        tea.Msg
		getField   func(b Board) string
		wantCmdNil bool
	}{
		{
			name:     "boardFetchErrorMsg",
			msg:      boardFetchErrorMsg{err: hostileErr},
			getField: func(b Board) string { return b.loadErr },
			// The non-refreshing branch (update.go) sets b.loadErr and
			// returns nil -- no async follow-up work.
			wantCmdNil: true,
		},
		{
			name:     "cardCreateErrorMsg",
			msg:      cardCreateErrorMsg{err: hostileErr},
			getField: func(b Board) string { return b.validationErr },
			// This handler returns the titleInput.Focus() cmd, so a non-nil
			// cmd is the expected (and asserted) shape here.
			wantCmdNil: false,
		},
		{
			name:       "configSaveErrorMsg",
			msg:        configSaveErrorMsg{err: hostileErr},
			getField:   func(b Board) string { return b.validationErr },
			wantCmdNil: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newLoadedTestBoard(t)
			b.refreshing = false

			m, cmd := b.Update(tc.msg)
			updated, ok := m.(Board)
			if !ok {
				t.Fatalf("Update(%s) returned %T, want Board", tc.name, m)
			}

			if tc.wantCmdNil && cmd != nil {
				t.Errorf("Update(%s) cmd = %v, want nil", tc.name, cmd)
			}
			if !tc.wantCmdNil && cmd == nil {
				t.Errorf("Update(%s) cmd = nil, want a non-nil cmd", tc.name)
			}

			got := tc.getField(updated)
			if strings.Contains(got, "\n") {
				t.Errorf("%s stored field = %q, want no newline (sanitizeSingleLine must flatten it)", tc.name, got)
			}
			if strings.Contains(got, "\x1b") {
				t.Errorf("%s stored field = %q, want no ANSI escape byte", tc.name, got)
			}
		})
	}
}
