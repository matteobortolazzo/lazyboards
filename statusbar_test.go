package main

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/cenciwatch"
	gitdetect "github.com/matteobortolazzo/lazyboards/internal/git"
	"github.com/matteobortolazzo/lazyboards/internal/sysstat"
	"github.com/muesli/termenv"
)

// --- StatusBar: Basic Rendering ---

func TestStatusBar_ViewShowsHints(t *testing.T) {
	hints := []Hint{
		{Key: "n", Desc: "New"},
		{Key: "r", Desc: "Refresh"},
		{Key: "q", Desc: "Quit"},
	}
	sb := NewStatusBar(hints)
	view := sb.View(200, 0, 0)

	// Each hint's key and description should appear in the rendered output.
	for _, h := range hints {
		if !strings.Contains(view, h.Key) {
			t.Errorf("View() = %q, want it to contain key %q", view, h.Key)
		}
		if !strings.Contains(view, h.Desc) {
			t.Errorf("View() = %q, want it to contain desc %q", view, h.Desc)
		}
	}

	// Hints should be separated by " | " (possibly styled).
	if !strings.Contains(view, "|") {
		t.Errorf("View() = %q, want hints separated by pipe character", view)
	}
}

func TestStatusBar_EmptyHints_RendersEmpty(t *testing.T) {
	sb := NewStatusBar(nil)
	view := sb.View(200, 0, 0)
	if strings.TrimSpace(view) != "" {
		t.Errorf("View() with no hints = %q, want empty or whitespace-only string", view)
	}
}

// --- StatusBar: Timed Messages ---

func TestStatusBar_TimedMessage_OverridesHints(t *testing.T) {
	hints := []Hint{
		{Key: "n", Desc: "New"},
		{Key: "r", Desc: "Refresh"},
		{Key: "q", Desc: "Quit"},
	}
	sb := NewStatusBar(hints)
	sb.SetTimedMessage("Board refreshed", StatusSuccess, 3*time.Second)
	view := sb.View(200, 0, 0)

	if !strings.Contains(view, "Board refreshed") {
		t.Errorf("View() = %q, want it to contain %q", view, "Board refreshed")
	}
	// Hint descriptions should NOT appear when a timed message is active.
	if strings.Contains(view, "New") {
		t.Errorf("View() = %q, should NOT contain hints when a timed message is active", view)
	}
}

func TestStatusBar_ClearMessage_RestoresHints(t *testing.T) {
	hints := []Hint{
		{Key: "n", Desc: "New"},
		{Key: "r", Desc: "Refresh"},
		{Key: "q", Desc: "Quit"},
	}
	sb := NewStatusBar(hints)
	sb.SetTimedMessage("Temporary message", StatusInfo, 3*time.Second)
	sb.ClearMessage()
	view := sb.View(200, 0, 0)

	if strings.Contains(view, "Temporary message") {
		t.Errorf("View() = %q, should NOT contain message after ClearMessage()", view)
	}
	if !strings.Contains(view, "New") {
		t.Errorf("View() = %q, want hints restored after ClearMessage()", view)
	}
}

func TestStatusBar_SetTimedMessage_ReturnsCmd(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	cmd := sb.SetTimedMessage("Done!", StatusSuccess, 3*time.Second)
	if cmd == nil {
		t.Error("SetTimedMessage() should return a non-nil tea.Cmd")
	}
}

// --- StatusBar: Timed Message Levels ---

func TestStatusBar_TimedMessage_ErrorLevel_RendersRed(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetTimedMessage("Refresh failed", StatusError, 3*time.Second)
	view := sb.View(200, 0, 0)

	// The message text must appear in the output.
	if !strings.Contains(view, "Refresh failed") {
		t.Errorf("View() = %q, want it to contain %q", view, "Refresh failed")
	}
	// Error-level messages should be styled (contain ANSI escape sequences),
	// so the rendered output must differ from the raw message text.
	if view == "Refresh failed" {
		t.Errorf("View() = %q, want error-level message to be styled (not raw text)", view)
	}
}

func TestStatusBar_TimedMessage_WarningLevel_RendersYellow(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetTimedMessage("No linked PRs", StatusWarning, 3*time.Second)
	view := sb.View(200, 0, 0)

	// The message text must appear in the output.
	if !strings.Contains(view, "No linked PRs") {
		t.Errorf("View() = %q, want it to contain %q", view, "No linked PRs")
	}
	// Warning-level messages should be styled (contain ANSI escape sequences),
	// so the rendered output must differ from the raw message text.
	if view == "No linked PRs" {
		t.Errorf("View() = %q, want warning-level message to be styled (not raw text)", view)
	}
}

func TestStatusBar_TimedMessage_SuccessLevel_RendersGreen(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetTimedMessage("Board refreshed", StatusSuccess, 3*time.Second)
	view := sb.View(200, 0, 0)

	// The message text must appear in the output.
	if !strings.Contains(view, "Board refreshed") {
		t.Errorf("View() = %q, want it to contain %q", view, "Board refreshed")
	}
	// Success-level messages should be styled (contain ANSI escape sequences),
	// so the rendered output must differ from the raw message text.
	if view == "Board refreshed" {
		t.Errorf("View() = %q, want success-level message to be styled (not raw text)", view)
	}
}

func TestStatusBar_TimedMessage_InfoLevel_RendersUnstyled(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetTimedMessage("Running...", StatusInfo, 3*time.Second)
	view := sb.View(200, 0, 0)

	// Info-level messages should be returned as raw text without styling.
	if view != "Running..." {
		t.Errorf("View() = %q, want info-level message to be unstyled raw text %q", view, "Running...")
	}
}

// --- StatusBar: Sticky Message (#444) ---
//
// The sticky notice (used by the update-available check) is a SEPARATE field
// from the timed message, so a timer clearing the timed message can never
// clear it -- ClearMessage() only zeroes the timed message. Full precedence:
// timed message (while active) > sticky message > hints. The sticky message
// also suppresses the git/dispatch tail segments (same as the timed message
// does), and the always-visible agent/PR prefix still renders alongside it.

func TestStatusBar_StickyMessage_OverridesHints(t *testing.T) {
	hints := []Hint{{Key: "n", Desc: "New"}, {Key: "q", Desc: "Quit"}}
	sb := NewStatusBar(hints)
	sb.SetStickyMessage("Update available", StatusInfo)
	view := sb.View(200, 0, 0)

	if !strings.Contains(view, "Update available") {
		t.Errorf("View() = %q, want it to contain the sticky message", view)
	}
	if strings.Contains(view, "New") {
		t.Errorf("View() = %q, should NOT contain hints when a sticky message is active", view)
	}
}

func TestStatusBar_StickyMessage_StyledByLevel(t *testing.T) {
	sb := NewStatusBar(nil)
	sb.SetStickyMessage("Update available: v1.0.0 -> v1.1.0", StatusWarning)
	view := sb.View(200, 0, 0)

	if !strings.Contains(view, "Update available") {
		t.Errorf("View() = %q, want it to contain the sticky message", view)
	}
	if view == "Update available: v1.0.0 -> v1.1.0" {
		t.Errorf("View() = %q, want the sticky message styled per its level (not raw text)", view)
	}
}

func TestStatusBar_StickyMessage_PrefixStillShown(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetStickyMessage("Update available", StatusInfo)
	view := sb.View(200, 2, 1)

	if !strings.Contains(view, "▶2") || !strings.Contains(view, "!1") {
		t.Errorf("View() = %q, want agent counts visible alongside a sticky message", view)
	}
	if !strings.Contains(view, "Update available") {
		t.Errorf("View() = %q, want the sticky message to remain visible", view)
	}
	if strings.Index(view, "▶2") > strings.Index(view, "Update available") {
		t.Errorf("View() = %q, want the prefix before the sticky message", view)
	}
}

func TestStatusBar_StickyMessage_SuppressesGitAndDispatchSegments(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetGitStatus("main +2~1 ↑3↓0")
	sb.SetDispatchStatus("⟳ dispatch")
	sb.SetStickyMessage("Update available", StatusInfo)
	view := sb.View(200)

	if strings.Contains(view, "main +2~1") {
		t.Errorf("View() = %q, should NOT contain the git segment while a sticky message is active", view)
	}
	if strings.Contains(view, "dispatch") {
		t.Errorf("View() = %q, should NOT contain the dispatch segment while a sticky message is active", view)
	}
}

func TestStatusBar_TimedMessage_WinsOverSticky(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetStickyMessage("Update available", StatusInfo)
	sb.SetTimedMessage("Board refreshed", StatusSuccess, 3*time.Second)
	view := sb.View(200)

	if !strings.Contains(view, "Board refreshed") {
		t.Errorf("View() = %q, want the timed message to win while active", view)
	}
	if strings.Contains(view, "Update available") {
		t.Errorf("View() = %q, should NOT contain the sticky message while the timed message is active", view)
	}
}

func TestStatusBar_StickyMessage_ReappearsAfterTimedMessageCleared(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetStickyMessage("Update available", StatusInfo)
	sb.SetTimedMessage("Board refreshed", StatusSuccess, 3*time.Second)

	// While the timed message is active, it wins.
	viewWhileTimed := sb.View(200)
	if !strings.Contains(viewWhileTimed, "Board refreshed") {
		t.Fatalf("viewWhileTimed = %q, want the timed message active (test setup)", viewWhileTimed)
	}

	sb.ClearMessage()
	view := sb.View(200)

	if strings.Contains(view, "Board refreshed") {
		t.Errorf("View() = %q, should NOT contain the timed message after ClearMessage()", view)
	}
	if !strings.Contains(view, "Update available") {
		t.Errorf("View() = %q, want the sticky message to reappear once the timed message is cleared", view)
	}
}

func TestStatusBar_ClearMessage_DoesNotClearSticky(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetStickyMessage("Update available", StatusInfo)

	// ClearMessage() only ever targeted the timed message (clearStatusMsg's
	// handler); it must not have any effect on the sticky field.
	sb.ClearMessage()

	if !sb.HasStickyMessage() {
		t.Error("ClearMessage() cleared the sticky message, want it to survive (only ClearStickyMessage() should clear it)")
	}
	view := sb.View(200)
	if !strings.Contains(view, "Update available") {
		t.Errorf("View() = %q, want the sticky message still visible after ClearMessage()", view)
	}
}

func TestStatusBar_HasStickyMessage_FalseInitially(t *testing.T) {
	sb := NewStatusBar(nil)
	if sb.HasStickyMessage() {
		t.Error("HasStickyMessage() = true on a fresh StatusBar, want false")
	}
}

func TestStatusBar_HasStickyMessage_TrueAfterSet(t *testing.T) {
	sb := NewStatusBar(nil)
	sb.SetStickyMessage("Update available", StatusInfo)
	if !sb.HasStickyMessage() {
		t.Error("HasStickyMessage() = false after SetStickyMessage(), want true")
	}
}

func TestStatusBar_ClearStickyMessage_ClearsIt(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetStickyMessage("Update available", StatusInfo)
	sb.ClearStickyMessage()

	if sb.HasStickyMessage() {
		t.Error("HasStickyMessage() = true after ClearStickyMessage(), want false")
	}
	view := sb.View(200)
	if strings.Contains(view, "Update available") {
		t.Errorf("View() = %q, should NOT contain the sticky message after ClearStickyMessage()", view)
	}
	if !strings.Contains(view, "Quit") {
		t.Errorf("View() = %q, want hints restored after ClearStickyMessage()", view)
	}
}

func TestStatusBar_NoTimedOrSticky_HintsShown(t *testing.T) {
	hints := []Hint{{Key: "n", Desc: "New"}}
	sb := NewStatusBar(hints)
	view := sb.View(200, 0, 0)

	if !strings.Contains(view, "New") {
		t.Errorf("View() = %q, want hints shown when neither a timed nor a sticky message is set", view)
	}
}

// --- StatusBar: SetActionHints ---

func TestStatusBar_SetActionHints_OverridesDefaults(t *testing.T) {
	defaultHints := []Hint{
		{Key: "n", Desc: "New"},
		{Key: "q", Desc: "Quit"},
	}
	sb := NewStatusBar(defaultHints)

	newHints := []Hint{
		{Key: "esc", Desc: "Cancel"},
		{Key: "enter", Desc: "Submit"},
	}
	sb.SetActionHints(newHints)
	view := sb.View(200, 0, 0)

	// New hint keys and descriptions should be visible.
	if !strings.Contains(view, "esc") {
		t.Errorf("View() = %q, want it to contain key %q after SetActionHints()", view, "esc")
	}
	if !strings.Contains(view, "Cancel") {
		t.Errorf("View() = %q, want it to contain desc %q after SetActionHints()", view, "Cancel")
	}
	if !strings.Contains(view, "enter") {
		t.Errorf("View() = %q, want it to contain key %q after SetActionHints()", view, "enter")
	}
	if !strings.Contains(view, "Submit") {
		t.Errorf("View() = %q, want it to contain desc %q after SetActionHints()", view, "Submit")
	}

	// Old hint descriptions should NOT be visible.
	if strings.Contains(view, "New") {
		t.Errorf("View() = %q, should NOT contain old hint desc after SetActionHints()", view)
	}
}

// --- StatusBar: Hint Truncation ---

func TestStatusBar_ViewTruncatesHintsAtWidth(t *testing.T) {
	// Create a StatusBar with many hints so that not all fit in a narrow width.
	hints := []Hint{
		{Key: "o", Desc: "Open"},
		{Key: "n", Desc: "New"},
		{Key: "r", Desc: "Refresh"},
		{Key: "c", Desc: "Config"},
		{Key: "q", Desc: "Quit"},
	}
	sb := NewStatusBar(hints)

	// Compute the width needed for the first 2 hints plus the styled ellipsis.
	hint0 := hintKeyStyle.Render(hints[0].Key) + hintDescStyle.Render(": "+hints[0].Desc)
	hint1 := hintKeyStyle.Render(hints[1].Key) + hintDescStyle.Render(": "+hints[1].Desc)
	separator := hintDescStyle.Render(" | ")
	ellipsis := hintDescStyle.Render(" ...")
	ellipsisWidth := lipgloss.Width(ellipsis)
	twoHintsWidth := lipgloss.Width(hint0) + lipgloss.Width(separator) + lipgloss.Width(hint1)

	// Use a width that fits 2 hints + ellipsis but not the 3rd hint.
	width := twoHintsWidth + ellipsisWidth + 1

	view := sb.View(width, 0, 0)

	// First 2 hints' keys and descriptions should appear.
	if !strings.Contains(view, hints[0].Key) {
		t.Errorf("View(%d) = %q, want it to contain first hint key %q", width, view, hints[0].Key)
	}
	if !strings.Contains(view, hints[0].Desc) {
		t.Errorf("View(%d) = %q, want it to contain first hint desc %q", width, view, hints[0].Desc)
	}
	if !strings.Contains(view, hints[1].Key) {
		t.Errorf("View(%d) = %q, want it to contain second hint key %q", width, view, hints[1].Key)
	}
	if !strings.Contains(view, hints[1].Desc) {
		t.Errorf("View(%d) = %q, want it to contain second hint desc %q", width, view, hints[1].Desc)
	}

	// The 3rd hint should NOT appear.
	if strings.Contains(view, hints[2].Desc) {
		t.Errorf("View(%d) = %q, should NOT contain third hint desc %q (truncated)", width, view, hints[2].Desc)
	}

	// Truncation indicator " ..." should appear.
	if !strings.Contains(view, "...") {
		t.Errorf("View(%d) = %q, want it to contain truncation indicator %q", width, view, "...")
	}
}

func TestStatusBar_ViewNoTruncationWhenAllFit(t *testing.T) {
	hints := []Hint{
		{Key: "o", Desc: "Open"},
		{Key: "n", Desc: "New"},
	}
	sb := NewStatusBar(hints)

	// Use a large width where all hints easily fit.
	view := sb.View(200, 0, 0)

	// All hint keys and descriptions should appear.
	for _, h := range hints {
		if !strings.Contains(view, h.Key) {
			t.Errorf("View(200) = %q, want it to contain key %q", view, h.Key)
		}
		if !strings.Contains(view, h.Desc) {
			t.Errorf("View(200) = %q, want it to contain desc %q", view, h.Desc)
		}
	}

	// No truncation indicator should appear.
	if strings.Contains(view, "...") {
		t.Errorf("View(200) = %q, should NOT contain truncation indicator when all hints fit", view)
	}
}

func TestStatusBar_ViewTimedMessageIgnoresWidth(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetTimedMessage("Board refreshed", StatusSuccess, 3*time.Second)

	// Call with a tiny width -- the timed message should still appear in full.
	view := sb.View(1, 0, 0)

	if !strings.Contains(view, "Board refreshed") {
		t.Errorf("View(1) = %q, want it to contain timed message %q regardless of width", view, "Board refreshed")
	}
}

func TestStatusBar_ViewTruncatedOutputFitsWithinWidth(t *testing.T) {
	// The output of View() must never exceed the given width, even when
	// the ellipsis is appended after truncation. Use a wide first hint so
	// that hint0 + ellipsis would overflow if ellipsis space is not reserved.
	hints := []Hint{
		{Key: "enter", Desc: "Submit Changes"},
		{Key: "n", Desc: "New"},
	}
	sb := NewStatusBar(hints)

	// Compute the first hint's rendered width.
	hint0 := hintKeyStyle.Render(hints[0].Key) + hintDescStyle.Render(": "+hints[0].Desc)
	hint0Width := lipgloss.Width(hint0)
	ellipsis := hintDescStyle.Render(" ...")
	ellipsisWidth := lipgloss.Width(ellipsis)

	// Set width so that hint0 fits alone but hint0 + ellipsis does NOT fit.
	// This triggers the bug: hint0 is accepted, hint1 overflows, ellipsis is
	// appended to hint0, and the combined output exceeds width.
	width := hint0Width + ellipsisWidth - 1

	view := sb.View(width, 0, 0)
	viewWidth := lipgloss.Width(view)

	if viewWidth > width {
		t.Errorf("View(%d) rendered width = %d, exceeds allowed width; output = %q", width, viewWidth, view)
	}
}

func TestStatusBar_ViewEmptyHintsWithWidth(t *testing.T) {
	sb := NewStatusBar(nil)
	view := sb.View(50, 0, 0)

	if strings.TrimSpace(view) != "" {
		t.Errorf("View(50) with no hints = %q, want empty or whitespace-only string", view)
	}
}

// --- StatusBar: Agent-status count prefix (#259) ---

func TestStatusBar_ViewAgentPrefix_RunningCountShown(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 2, 0)

	if !strings.Contains(view, "▶2") {
		t.Errorf("View() = %q, want running token %q", view, "▶2")
	}
	if strings.Contains(view, "!") {
		t.Errorf("View() = %q, should NOT contain need_input symbol when needInput=0", view)
	}
}

func TestStatusBar_ViewAgentPrefix_NeedInputCountShown(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 0, 3)

	if !strings.Contains(view, "!3") {
		t.Errorf("View() = %q, want need_input token %q", view, "!3")
	}
	if strings.Contains(view, "▶") {
		t.Errorf("View() = %q, should NOT contain running symbol when running=0", view)
	}
}

func TestStatusBar_ViewAgentPrefix_BothCountsAndSeparator(t *testing.T) {
	// A single hint has no internal separator, so any "|" present must come
	// from the prefix's trailing separator.
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 2, 1)

	if !strings.Contains(view, "▶2") {
		t.Errorf("View() = %q, want running token %q", view, "▶2")
	}
	if !strings.Contains(view, "!1") {
		t.Errorf("View() = %q, want need_input token %q", view, "!1")
	}
	if !strings.Contains(view, "|") {
		t.Errorf("View() = %q, want a separator between the prefix and hints", view)
	}
	// The running token must precede the need_input token, which must precede
	// the hint key.
	if strings.Index(view, "▶2") > strings.Index(view, "!1") {
		t.Errorf("View() = %q, want running token before need_input token", view)
	}
	if strings.Index(view, "!1") > strings.Index(view, "Quit") {
		t.Errorf("View() = %q, want prefix before the hints", view)
	}
}

func TestStatusBar_ViewAgentPrefix_BothZeroOmitsPrefixAndSeparator(t *testing.T) {
	// A single hint has no internal separator, so with zero counts there must
	// be no "|" at all (the prefix and its separator are omitted).
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 0, 0)

	if strings.Contains(view, "▶") || strings.Contains(view, "!") {
		t.Errorf("View() = %q, want no agent symbols when both counts are zero", view)
	}
	if strings.Contains(view, "|") {
		t.Errorf("View() = %q, want no prefix separator when both counts are zero", view)
	}
}

func TestStatusBar_ViewAgentPrefix_ShownWithTimedMessage(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetTimedMessage("Opened PR #10", StatusSuccess, 3*time.Second)
	view := sb.View(200, 2, 1)

	// The prefix stays visible even while a timed message is active.
	if !strings.Contains(view, "▶2") || !strings.Contains(view, "!1") {
		t.Errorf("View() = %q, want agent counts visible alongside a timed message", view)
	}
	if !strings.Contains(view, "Opened PR #10") {
		t.Errorf("View() = %q, want the timed message to remain visible", view)
	}
	// The prefix precedes the message.
	if strings.Index(view, "▶2") > strings.Index(view, "Opened PR #10") {
		t.Errorf("View() = %q, want the prefix before the timed message", view)
	}
}

func TestStatusBar_ViewAgentPrefix_ReducesHintWidth(t *testing.T) {
	hints := []Hint{
		{Key: "a", Desc: "Alpha"},
		{Key: "b", Desc: "Bravo"},
		{Key: "c", Desc: "Charlie"},
	}
	sb := NewStatusBar(hints)

	// Width that fits every hint exactly when there is no prefix.
	var rendered []string
	for _, h := range hints {
		rendered = append(rendered, hintKeyStyle.Render(h.Key)+hintDescStyle.Render(": "+h.Desc))
	}
	separator := hintDescStyle.Render(" | ")
	fullWidth := lipgloss.Width(strings.Join(rendered, separator))

	// Without a prefix all hints fit: no truncation.
	noPrefix := sb.View(fullWidth, 0, 0)
	if strings.Contains(noPrefix, "...") {
		t.Fatalf("View(%d, 0, 0) = %q, want all hints to fit (test setup)", fullWidth, noPrefix)
	}
	if !strings.Contains(noPrefix, "Charlie") {
		t.Fatalf("View(%d, 0, 0) = %q, want last hint present (test setup)", fullWidth, noPrefix)
	}

	// With a prefix and the SAME width, the prefix consumes hint space, so the
	// last hint must be truncated away.
	withPrefix := sb.View(fullWidth, 5, 0)
	if lipgloss.Width(withPrefix) > fullWidth {
		t.Errorf("View(%d, 5, 0) rendered width = %d, exceeds allowed width; output = %q",
			fullWidth, lipgloss.Width(withPrefix), withPrefix)
	}
	if strings.Contains(withPrefix, "Charlie") {
		t.Errorf("View(%d, 5, 0) = %q, want the last hint truncated once the prefix consumes width", fullWidth, withPrefix)
	}
	if !strings.Contains(withPrefix, "...") {
		t.Errorf("View(%d, 5, 0) = %q, want a truncation indicator", fullWidth, withPrefix)
	}
}

// --- StatusBar: Agent-status count prefix, full six-state precedence (#420) ---
//
// agentPrefix/View originally only surfaced running/need-input. #420 extends
// both to the full six window statuses the daemon reports, reusing the same
// symbol/style set already established for card badges and the agents modal
// (agentStatusSymbol/agentBadgeStyle in view.go) rather than guessed symbols,
// and preserving the existing zero-count-omission behavior for every status.

// TestAgentPrefix_AllSixStatesIndividually verifies each of the six states
// renders its own token using the real symbol view.go's badge system already
// established (agentStatusSymbol), not a hardcoded guess — except idle, which
// has no badge symbol (agentStatusSymbol("idle") == "") and instead reuses the
// agents modal's literal "·" placeholder (view.go's agentListEntries rendering).
func TestAgentPrefix_AllSixStatesIndividually(t *testing.T) {
	tests := []struct {
		name                                            string
		running, needInput, done, failed, stopped, idle int
		wantSymbol                                      string
	}{
		{"running", 2, 0, 0, 0, 0, 0, agentStatusSymbol(agentStatusRunning)},
		{"need-input", 0, 3, 0, 0, 0, 0, agentStatusSymbol(agentStatusNeedInput)},
		{"done", 0, 0, 4, 0, 0, 0, agentStatusSymbol("done")},
		{"failed", 0, 0, 0, 1, 0, 0, agentStatusSymbol(agentStatusFailed)},
		{"stopped", 0, 0, 0, 0, 5, 0, agentStatusSymbol("stopped")},
		{"idle", 0, 0, 0, 0, 0, 6, "·"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := agentPrefix(tt.running, tt.needInput, tt.done, tt.failed, tt.stopped, tt.idle)
			count := tt.running + tt.needInput + tt.done + tt.failed + tt.stopped + tt.idle
			wantToken := tt.wantSymbol + strconv.Itoa(count)
			if !strings.Contains(got, wantToken) {
				t.Errorf("agentPrefix(...) = %q, want token %q for state %s", got, wantToken, tt.name)
			}
		})
	}
}

// TestAgentPrefix_AllZeroYieldsEmptyString verifies the "both zero yields
// empty" precedence documented for the original two-state prefix extends to
// all six states: with every count at zero, agentPrefix renders nothing (no
// symbol for any of the six, including idle's "·" placeholder).
func TestAgentPrefix_AllZeroYieldsEmptyString(t *testing.T) {
	got := agentPrefix(0, 0, 0, 0, 0, 0)
	if got != "" {
		t.Errorf("agentPrefix(0,0,0,0,0,0) = %q, want empty string", got)
	}
}

// TestAgentPrefix_EachNewStatusOmittedWhenItsOwnCountIsZero verifies each of
// the three newly-added states (done, failed, stopped) is individually
// omitted from the token list when its own count is zero, even while the
// other five are non-zero — the zero-count-omission rule must apply per
// status, not just to the prefix as a whole.
func TestAgentPrefix_EachNewStatusOmittedWhenItsOwnCountIsZero(t *testing.T) {
	doneSym := agentStatusSymbol("done")
	failedSym := agentStatusSymbol(agentStatusFailed)
	stoppedSym := agentStatusSymbol("stopped")

	// done = 0, the rest non-zero.
	got := agentPrefix(1, 1, 0, 1, 1, 1)
	if strings.Contains(got, doneSym) {
		t.Errorf("agentPrefix(done=0) = %q, should not contain done symbol %q", got, doneSym)
	}

	// failed = 0, the rest non-zero.
	got = agentPrefix(1, 1, 1, 0, 1, 1)
	if strings.Contains(got, failedSym) {
		t.Errorf("agentPrefix(failed=0) = %q, should not contain failed symbol %q", got, failedSym)
	}

	// stopped = 0, the rest non-zero.
	got = agentPrefix(1, 1, 1, 1, 0, 1)
	if strings.Contains(got, stoppedSym) {
		t.Errorf("agentPrefix(stopped=0) = %q, should not contain stopped symbol %q", got, stoppedSym)
	}

	// idle = 0, the rest non-zero: no "·" placeholder token. Guarded with a
	// word boundary via a trailing non-digit check is unnecessary here since
	// "·" is unique among the six symbols.
	got = agentPrefix(1, 1, 1, 1, 1, 0)
	if strings.Contains(got, "·") {
		t.Errorf("agentPrefix(idle=0) = %q, should not contain the idle placeholder", got)
	}
}

func TestStatusBar_ViewAgentPrefix_DoneCountShown(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	// View(width, running, needInput, prCount, done, failed, stopped, idle)
	view := sb.View(200, 0, 0, 0, 4, 0, 0, 0)

	wantToken := agentStatusSymbol("done") + "4"
	if !strings.Contains(view, wantToken) {
		t.Errorf("View() = %q, want done token %q", view, wantToken)
	}
}

func TestStatusBar_ViewAgentPrefix_FailedCountShown(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 0, 0, 0, 0, 2, 0, 0)

	wantToken := agentStatusSymbol(agentStatusFailed) + "2"
	if !strings.Contains(view, wantToken) {
		t.Errorf("View() = %q, want failed token %q", view, wantToken)
	}
}

func TestStatusBar_ViewAgentPrefix_StoppedCountShown(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 0, 0, 0, 0, 0, 5, 0)

	wantToken := agentStatusSymbol("stopped") + "5"
	if !strings.Contains(view, wantToken) {
		t.Errorf("View() = %q, want stopped token %q", view, wantToken)
	}
}

func TestStatusBar_ViewAgentPrefix_IdleCountShown(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 0, 0, 0, 0, 0, 0, 3)

	if !strings.Contains(view, "·3") {
		t.Errorf("View() = %q, want idle token %q", view, "·3")
	}
}

// TestStatusBar_ViewAgentPrefix_AllSixStatesRenderedInOrder verifies the
// full six-token prefix renders every state and preserves the ticket-defined
// left-to-right order: running, need-input, done, failed, stopped, idle.
func TestStatusBar_ViewAgentPrefix_AllSixStatesRenderedInOrder(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 1, 2, 0, 3, 4, 5, 6)

	tokens := []string{
		agentStatusSymbol(agentStatusRunning) + "1",
		agentStatusSymbol(agentStatusNeedInput) + "2",
		agentStatusSymbol("done") + "3",
		agentStatusSymbol(agentStatusFailed) + "4",
		agentStatusSymbol("stopped") + "5",
		"·6",
	}
	lastIdx := -1
	for _, tok := range tokens {
		idx := strings.Index(view, tok)
		if idx < 0 {
			t.Fatalf("View() = %q, missing token %q", view, tok)
		}
		if idx < lastIdx {
			t.Errorf("View() = %q, token %q rendered out of order", view, tok)
		}
		lastIdx = idx
	}
}

// TestStatusBar_ViewAgentPrefix_AllStatusesAndPRCountZeroOmitsPrefix extends
// the original both-zero test to the full seven-value counts set: with every
// agent status AND the PR count at zero, the prefix and its separator must be
// omitted entirely.
func TestStatusBar_ViewAgentPrefix_AllStatusesAndPRCountZeroOmitsPrefix(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 0, 0, 0, 0, 0, 0, 0)

	for _, sym := range []string{
		agentStatusSymbol(agentStatusRunning),
		agentStatusSymbol(agentStatusNeedInput),
		agentStatusSymbol("done"),
		agentStatusSymbol(agentStatusFailed),
		agentStatusSymbol("stopped"),
		"·",
	} {
		if strings.Contains(view, sym) {
			t.Errorf("View(all zero) = %q, should not contain symbol %q", view, sym)
		}
	}
	if strings.Contains(view, "|") {
		t.Errorf("View(all zero) = %q, want no prefix separator", view)
	}
}

func TestStatusBar_ViewPRCount_AfterAllSixAgentTokens(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 1, 2, 3, 4, 5, 6, 7)

	idleIdx := strings.Index(view, "·7")
	prIdx := strings.Index(view, linkedPRGlyph)
	qIdx := strings.Index(view, "Quit")
	if idleIdx < 0 || prIdx < 0 || qIdx < 0 {
		t.Fatalf("View() = %q, want idle token, PR count, and hints all present", view)
	}
	if idleIdx >= prIdx || prIdx >= qIdx {
		t.Errorf("View() = %q, want order: idle token < PR count < hints (got idle=%d, pr=%d, hint=%d)", view, idleIdx, prIdx, qIdx)
	}
}

// --- StatusBar: PR Count Prefix (#343) ---
//
// The board-wide linked-PR count renders as part of the always-visible prefix,
// after the agent-status tokens. Like the agent prefix it is omitted when zero,
// persists alongside a timed message, and is never truncated by hint-row or
// tail-segment (git/dispatch) width contention.

func TestStatusBar_ViewPRCount_Shown(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 0, 0, 3)

	if !strings.Contains(view, linkedPRGlyph+"3") {
		t.Errorf("View() = %q, want the PR count token %q", view, linkedPRGlyph+"3")
	}
	// A single hint has no internal separator, so the "|" must be the prefix's
	// trailing separator.
	if !strings.Contains(view, "|") {
		t.Errorf("View() = %q, want a separator between the prefix and hints", view)
	}
}

func TestStatusBar_ViewPRCount_ZeroOmitted(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 0, 0, 0)

	if strings.Contains(view, linkedPRGlyph) {
		t.Errorf("View() = %q, want no PR glyph when the count is zero", view)
	}
	if strings.Contains(view, "|") {
		t.Errorf("View() = %q, want no prefix separator when everything is zero", view)
	}
}

func TestStatusBar_ViewPRCount_ShownWithTimedMessage(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetTimedMessage("Refreshed board", StatusSuccess, 3*time.Second)
	view := sb.View(200, 0, 0, 4)

	if !strings.Contains(view, linkedPRGlyph+"4") {
		t.Errorf("View() = %q, want the PR count visible alongside a timed message", view)
	}
	if !strings.Contains(view, "Refreshed board") {
		t.Errorf("View() = %q, want the timed message to remain visible", view)
	}
	if strings.Index(view, linkedPRGlyph) > strings.Index(view, "Refreshed board") {
		t.Errorf("View() = %q, want the prefix before the timed message", view)
	}
}

func TestStatusBar_ViewPRCount_AfterAgentTokens(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200, 2, 1, 3)

	ri := strings.Index(view, "▶2")
	ni := strings.Index(view, "!1")
	pi := strings.Index(view, linkedPRGlyph)
	qi := strings.Index(view, "Quit")
	if ri < 0 || ni < 0 || pi < 0 || qi < 0 {
		t.Fatalf("View() = %q, want running, need_input, PR count, and hints all present", view)
	}
	// Order: running -> need_input -> PR count -> hints.
	if ri >= ni || ni >= pi || pi >= qi {
		t.Errorf("View() = %q, want order ▶2 < !1 < PR-count < hints (got %d,%d,%d,%d)", view, ri, ni, pi, qi)
	}
}

func TestStatusBar_ViewPRCount_SurvivesHintAndTailContention(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "a", Desc: "Alpha"}, {Key: "b", Desc: "Bravo"}})
	sb.SetGitStatus("git-segment")
	sb.SetDispatchStatus("dispatch-segment")

	// A width far too small for hints + tail segments: they contend and
	// truncate/drop, but the prefix is reserved first and must survive intact.
	view := sb.View(24, 0, 0, 7)
	if !strings.Contains(view, linkedPRGlyph+"7") {
		t.Errorf("View(narrow) = %q, want the PR count preserved under width contention", view)
	}
}

func TestStatusBar_ViewFirstHintDoesNotFit(t *testing.T) {
	hints := []Hint{
		{Key: "o", Desc: "Open"},
		{Key: "n", Desc: "New"},
	}
	sb := NewStatusBar(hints)

	// Compute width dynamically: one cell short of fitting the first hint.
	hint0 := hintKeyStyle.Render(hints[0].Key) + hintDescStyle.Render(": "+hints[0].Desc)
	width := lipgloss.Width(hint0) - 1

	view := sb.View(width, 0, 0)

	// With such a narrow width, " ..." should appear as a truncation indicator.
	if !strings.Contains(view, "...") {
		t.Errorf("View(%d) = %q, want it to contain truncation indicator %q when no hints fit", width, view, "...")
	}
}

// --- StatusBar: Git Status Segment ---

func TestStatusBar_SetGitStatus_AppearsInView(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetGitStatus("main +2~1 ↑3↓0")
	view := sb.View(200)

	if !strings.Contains(view, "main +2~1") {
		t.Errorf("View(200) = %q, want it to contain the git segment %q", view, "main +2~1")
	}
	if !strings.Contains(view, "Quit") {
		t.Errorf("View(200) = %q, want hints to still be present alongside the git segment", view)
	}
}

func TestStatusBar_ViewGitSegment_RightAligned(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	gitSegment := "main +0~0"
	sb.SetGitStatus(gitSegment)
	view := sb.View(200)

	hintIdx := strings.Index(view, "Quit")
	gitIdx := strings.Index(view, gitSegment)

	if hintIdx == -1 {
		t.Fatalf("View(200) = %q, want it to contain hint desc %q", view, "Quit")
	}
	if gitIdx == -1 {
		t.Fatalf("View(200) = %q, want it to contain git segment %q", view, gitSegment)
	}
	if gitIdx <= hintIdx {
		t.Errorf("View(200) git segment at index %d, hints at index %d; want git segment right-aligned (positioned after hints)", gitIdx, hintIdx)
	}
}

func TestStatusBar_ViewGitSegment_TruncatesHintsToMakeRoom(t *testing.T) {
	hints := []Hint{
		{Key: "o", Desc: "Open"},
		{Key: "n", Desc: "New"},
		{Key: "r", Desc: "Refresh"},
	}
	sb := NewStatusBar(hints)

	// Compute a constrained width where all 3 hints fit fully and where the
	// git segment can replace them with the minimum truncation indicator.
	hint0 := hintKeyStyle.Render(hints[0].Key) + hintDescStyle.Render(": "+hints[0].Desc)
	hint1 := hintKeyStyle.Render(hints[1].Key) + hintDescStyle.Render(": "+hints[1].Desc)
	hint2 := hintKeyStyle.Render(hints[2].Key) + hintDescStyle.Render(": "+hints[2].Desc)
	separator := hintDescStyle.Render(" | ")
	fullHintsWidth := lipgloss.Width(hint0) + lipgloss.Width(separator) + lipgloss.Width(hint1) + lipgloss.Width(separator) + lipgloss.Width(hint2)
	gitSegment := "feature-branch +5~3 ↑10↓2"
	minGitWidth := lipgloss.Width(gitSegment) + 1 + lipgloss.Width(hintDescStyle.Render(" ..."))
	width := max(fullHintsWidth, minGitWidth)

	// Sanity check: at this width, with no git status set, all hints fit.
	baseline := sb.View(width)
	if !strings.Contains(baseline, hints[2].Desc) {
		t.Fatalf("baseline View(%d) = %q, want all hints (including %q) to fit without a git segment", width, baseline, hints[2].Desc)
	}

	// Now set a git status that needs extra room; at the same width, hints
	// must be truncated to make room for the git segment.
	sb.SetGitStatus(gitSegment)
	view := sb.View(width)

	if !strings.Contains(view, gitSegment) {
		t.Errorf("View(%d) = %q, want it to still contain the git segment %q", width, view, gitSegment)
	}
	if strings.Contains(view, hints[2].Desc) {
		t.Errorf("View(%d) = %q, want the last hint %q to be truncated to make room for the git segment", width, view, hints[2].Desc)
	}
	if !strings.Contains(view, "...") {
		t.Errorf("View(%d) = %q, want a truncation indicator once a hint is dropped to make room", width, view)
	}
}

func TestStatusBar_ViewGitSegment_DropsWhenWidthInsufficient(t *testing.T) {
	hints := []Hint{
		{Key: "o", Desc: "Open"},
		{Key: "n", Desc: "New"},
	}
	sb := NewStatusBar(hints)

	hint0 := hintKeyStyle.Render(hints[0].Key) + hintDescStyle.Render(": "+hints[0].Desc)
	hint1 := hintKeyStyle.Render(hints[1].Key) + hintDescStyle.Render(": "+hints[1].Desc)
	separator := hintDescStyle.Render(" | ")
	fullHintsWidth := lipgloss.Width(hint0) + lipgloss.Width(separator) + lipgloss.Width(hint1)

	gitSegment := "feature-branch +5~3 ↑10↓2"
	sb.SetGitStatus(gitSegment)

	// Width has exactly enough room for the hints and nothing else -- no
	// room for even a single extra column for the git segment.
	view := sb.View(fullHintsWidth)

	if strings.Contains(view, gitSegment) {
		t.Errorf("View(%d) = %q, want the git segment dropped entirely when there is no room for it", fullHintsWidth, view)
	}
	if !strings.Contains(view, hints[0].Desc) || !strings.Contains(view, hints[1].Desc) {
		t.Errorf("View(%d) = %q, want hints to keep priority and render fully when the git segment is dropped", fullHintsWidth, view)
	}
	if strings.Contains(view, "...") {
		t.Errorf("View(%d) = %q, hints fit fully on their own; want no truncation indicator just because the git segment was dropped", fullHintsWidth, view)
	}
}

func TestStatusBar_ViewGitSegment_DropsWhenOnlySegmentFits(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	gitSegment := "feature-branch +5~3 ↑10↓2"
	sb.SetGitStatus(gitSegment)

	// Leave room for the git segment and its separator, but not for the
	// minimum hint rendering (the truncation indicator). Hints keep priority,
	// so the segment must be dropped instead of overflowing the status bar.
	width := lipgloss.Width(gitSegment) + 1
	view := sb.View(width)

	if strings.Contains(view, gitSegment) {
		t.Errorf("View(%d) = %q, want the git segment dropped when only the segment fits", width, view)
	}
	if got := lipgloss.Width(view); got > width {
		t.Errorf("lipgloss.Width(View(%d)) = %d, want at most %d; view = %q", width, got, width, view)
	}
}

func TestStatusBar_ViewGitSegment_TimedMessageOverridesGitSegment(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetGitStatus("main +2~1 ↑3↓0")
	sb.SetTimedMessage("Board refreshed", StatusSuccess, 3*time.Second)
	view := sb.View(200)

	if !strings.Contains(view, "Board refreshed") {
		t.Errorf("View(200) = %q, want it to contain the timed message %q", view, "Board refreshed")
	}
	if strings.Contains(view, "main +2~1") {
		t.Errorf("View(200) = %q, should NOT contain the git segment while a timed message is active", view)
	}
}

// --- formatGitSegment ---

func TestFormatGitSegment_WithUpstream_IncludesBranchCountsAndAheadBehind(t *testing.T) {
	status := gitdetect.Status{
		Branch:      "main",
		Insertions:  2,
		Deletions:   1,
		Ahead:       3,
		Behind:      0,
		HasUpstream: true,
	}

	segment := formatGitSegment(status)

	if !strings.Contains(segment, "main") {
		t.Errorf("formatGitSegment(%+v) = %q, want it to contain branch name %q", status, segment, "main")
	}
	if !strings.Contains(segment, "2") || !strings.Contains(segment, "1") {
		t.Errorf("formatGitSegment(%+v) = %q, want it to contain insertion count %d and deletion count %d", status, segment, status.Insertions, status.Deletions)
	}
	if !strings.Contains(segment, "3") || !strings.Contains(segment, "0") {
		t.Errorf("formatGitSegment(%+v) = %q, want it to contain ahead count %d and behind count %d", status, segment, status.Ahead, status.Behind)
	}
	if !strings.ContainsRune(segment, '↑') || !strings.ContainsRune(segment, '↓') {
		t.Errorf("formatGitSegment(%+v) = %q, want ahead/behind arrows when HasUpstream is true", status, segment)
	}
}

func TestFormatGitSegment_NoUpstream_OmitsAheadBehind(t *testing.T) {
	status := gitdetect.Status{
		Branch:      "main",
		Insertions:  0,
		Deletions:   0,
		HasUpstream: false,
	}

	segment := formatGitSegment(status)

	if !strings.Contains(segment, "main") {
		t.Errorf("formatGitSegment(%+v) = %q, want it to contain branch name %q", status, segment, "main")
	}
	if strings.ContainsRune(segment, '↑') || strings.ContainsRune(segment, '↓') {
		t.Errorf("formatGitSegment(%+v) = %q, should NOT contain ahead/behind arrows when HasUpstream is false", status, segment)
	}
}

// TestFormatGitSegment_LazygitStyleColors verifies insertion/deletion/
// ahead/behind counts are each individually colored (lazygit-style:
// additions green, deletions red, ahead/behind both a gentle orange) rather
// than rendered as one plain-text segment.
func TestFormatGitSegment_LazygitStyleColors(t *testing.T) {
	status := gitdetect.Status{
		Branch:      "main",
		Insertions:  2,
		Deletions:   1,
		Ahead:       3,
		Behind:      4,
		HasUpstream: true,
	}

	segment := formatGitSegment(status)

	if !strings.Contains(segment, gitAddedStyle.Render("+2")) {
		t.Errorf("formatGitSegment(%+v) = %q, want insertion count colored via gitAddedStyle", status, segment)
	}
	if !strings.Contains(segment, gitDeletedStyle.Render("~1")) {
		t.Errorf("formatGitSegment(%+v) = %q, want deletion count colored via gitDeletedStyle", status, segment)
	}
	if !strings.Contains(segment, gitAheadStyle.Render("↑3")) {
		t.Errorf("formatGitSegment(%+v) = %q, want ahead count colored via gitAheadStyle", status, segment)
	}
	if !strings.Contains(segment, gitBehindStyle.Render("↓4")) {
		t.Errorf("formatGitSegment(%+v) = %q, want behind count colored via gitBehindStyle", status, segment)
	}
}

func TestFormatGitSegment_NoNerdFontGlyphs(t *testing.T) {
	// Q1 answer: plain ASCII, no nerd-font icons. The only permitted non-ASCII
	// glyphs are the plain Unicode arrows used for ahead/behind.
	status := gitdetect.Status{
		Branch:      "main",
		Insertions:  1,
		Deletions:   1,
		Ahead:       1,
		Behind:      1,
		HasUpstream: true,
	}

	segment := formatGitSegment(status)

	for _, r := range segment {
		if r > 127 && r != '↑' && r != '↓' {
			t.Errorf("formatGitSegment(%+v) = %q, contains unexpected non-ASCII glyph %q; want plain ASCII plus only ↑/↓ arrows", status, segment, r)
		}
	}
}

// --- StatusBar: Dispatch Status Segment (#315) ---

func TestStatusBar_SetDispatchStatus_AppearsInView(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetDispatchStatus("⟳ dispatch")
	view := sb.View(200)

	if !strings.Contains(view, "dispatch") {
		t.Errorf("View(200) = %q, want it to contain the dispatch segment %q", view, "dispatch")
	}
	if !strings.Contains(view, "Quit") {
		t.Errorf("View(200) = %q, want hints to still be present alongside the dispatch segment", view)
	}
}

func TestStatusBar_ViewDispatchSegment_HiddenWhenNeverSet(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	view := sb.View(200)

	if strings.Contains(view, "dispatch") {
		t.Errorf("View(200) = %q, should NOT contain a dispatch segment when SetDispatchStatus was never called", view)
	}
}

func TestStatusBar_ViewDispatchSegment_HiddenWhenCleared(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetDispatchStatus("⟳ dispatch")
	sb.SetDispatchStatus("")
	view := sb.View(200)

	if strings.Contains(view, "dispatch") {
		t.Errorf("View(200) = %q, should NOT contain the dispatch segment after clearing with SetDispatchStatus(\"\")", view)
	}
}

func TestStatusBar_ViewDispatchAndGitSegments_BothFit_DispatchLeftOfGit(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	dispatchSegment := "⟳ dispatch"
	gitSegment := "main +0~0"
	sb.SetDispatchStatus(dispatchSegment)
	sb.SetGitStatus(gitSegment)
	view := sb.View(200)

	dispatchIdx := strings.Index(view, "dispatch")
	gitIdx := strings.Index(view, gitSegment)

	if dispatchIdx == -1 {
		t.Fatalf("View(200) = %q, want it to contain the dispatch segment", view)
	}
	if gitIdx == -1 {
		t.Fatalf("View(200) = %q, want it to contain the git segment %q", view, gitSegment)
	}
	if dispatchIdx >= gitIdx {
		t.Errorf("View(200) dispatch segment at index %d, git segment at index %d; want the dispatch segment positioned before (left of) the git segment", dispatchIdx, gitIdx)
	}
}

// TestStatusBar_ViewDispatchSegment_DroppedFirstWhenWidthContendsWithGit pins
// the width-contention drop priority (#315 implementer's call, mirrors the
// existing git-segment width tests): when both the dispatch and git segments
// are set but there is only enough room for hints + the git segment, the
// dispatch segment is dropped first and the git segment still renders.
func TestStatusBar_ViewDispatchSegment_DroppedFirstWhenWidthContendsWithGit(t *testing.T) {
	dispatchSegment := "⟳ dispatch"
	gitSegment := "feature-branch +5~3 ↑10↓2"

	hint0 := hintKeyStyle.Render("q") + hintDescStyle.Render(": Quit")
	width := lipgloss.Width(hint0) + 1 + lipgloss.Width(gitSegment)

	// Sanity check: with only the git segment set (no dispatch), this width
	// is enough to show it fully (test setup).
	sbGitOnly := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sbGitOnly.SetGitStatus(gitSegment)
	baseline := sbGitOnly.View(width)
	if !strings.Contains(baseline, gitSegment) {
		t.Fatalf("baseline View(%d) = %q, want the git segment alone to fit at this width (test setup)", width, baseline)
	}

	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetDispatchStatus(dispatchSegment)
	sb.SetGitStatus(gitSegment)
	view := sb.View(width)

	if !strings.Contains(view, gitSegment) {
		t.Errorf("View(%d) = %q, want the git segment to still render (git wins the width contention)", width, view)
	}
	if strings.Contains(view, "dispatch") {
		t.Errorf("View(%d) = %q, want the dispatch segment dropped first when width contends with the git segment", width, view)
	}
}

// TestStatusBar_ViewDispatchSegment_DropsWhenWidthInsufficient mirrors
// TestStatusBar_ViewGitSegment_DropsWhenWidthInsufficient for the
// dispatch-segment-alone case (no git segment set to contend with): at a
// width that exactly fits the hints and leaves no room for the dispatch
// segment's own width plus its separator, the dispatch segment is dropped
// entirely rather than truncated or garbling output.
func TestStatusBar_ViewDispatchSegment_DropsWhenWidthInsufficient(t *testing.T) {
	hints := []Hint{{Key: "q", Desc: "Quit"}}
	sb := NewStatusBar(hints)

	hint0 := hintKeyStyle.Render(hints[0].Key) + hintDescStyle.Render(": "+hints[0].Desc)
	fullHintsWidth := lipgloss.Width(hint0)

	dispatchSegment := "⟳ dispatch"
	sb.SetDispatchStatus(dispatchSegment)

	// Width has exactly enough room for the hints and nothing else -- no
	// room for even a single extra column for the dispatch segment.
	view := sb.View(fullHintsWidth)

	if strings.Contains(view, "dispatch") {
		t.Errorf("View(%d) = %q, want the dispatch segment dropped entirely when there is no room for it", fullHintsWidth, view)
	}
	if !strings.Contains(view, hints[0].Desc) {
		t.Errorf("View(%d) = %q, want hints to keep priority and render fully when the dispatch segment is dropped", fullHintsWidth, view)
	}
	if strings.Contains(view, "...") {
		t.Errorf("View(%d) = %q, hints fit fully on their own; want no truncation indicator just because the dispatch segment was dropped", fullHintsWidth, view)
	}
	if got := lipgloss.Width(view); got > fullHintsWidth {
		t.Errorf("lipgloss.Width(View(%d)) = %d, want at most %d; view = %q", fullHintsWidth, got, fullHintsWidth, view)
	}
}

func TestStatusBar_ViewDispatchSegment_TimedMessageOverridesDispatchSegment(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetDispatchStatus("⟳ dispatch")
	sb.SetTimedMessage("Board refreshed", StatusSuccess, 3*time.Second)
	view := sb.View(200)

	if !strings.Contains(view, "Board refreshed") {
		t.Errorf("View(200) = %q, want it to contain the timed message %q", view, "Board refreshed")
	}
	if strings.Contains(view, "dispatch") {
		t.Errorf("View(200) = %q, should NOT contain the dispatch segment while a timed message is active", view)
	}
}

// --- formatDispatchSegment (#315) ---

func TestFormatDispatchSegment_EnabledShowsGlyph(t *testing.T) {
	state := &cenciwatch.DispatchState{Enabled: true, DaemonRunning: true}
	got := formatDispatchSegment(state)

	if got == "" {
		t.Fatal("formatDispatchSegment(Enabled=true) = \"\", want a non-empty segment")
	}
	if !strings.Contains(got, "dispatch") {
		t.Errorf("formatDispatchSegment(Enabled=true) = %q, want it to contain %q", got, "dispatch")
	}
}

func TestFormatDispatchSegment_NilDispatchStateReturnsEmpty(t *testing.T) {
	got := formatDispatchSegment(nil)
	if got != "" {
		t.Errorf("formatDispatchSegment(nil) = %q, want empty (segment hidden when the watcher hasn't delivered dispatch data, e.g. pre-#219 daemon)", got)
	}
}

func TestFormatDispatchSegment_DisabledReturnsEmpty(t *testing.T) {
	state := &cenciwatch.DispatchState{Enabled: false, DaemonRunning: true}
	got := formatDispatchSegment(state)
	if got != "" {
		t.Errorf("formatDispatchSegment(Enabled=false) = %q, want empty (segment hidden when the loop is disabled)", got)
	}
}

// TestFormatDispatchSegment_LastErrorRendersDistinctly verifies a failing
// loop (LastError set) renders distinctly from the normal "on" state, via
// ANSI styling (the shared statusErrorStyle, forced to ANSI256 so tests don't
// depend on TTY detection).
func TestFormatDispatchSegment_LastErrorRendersDistinctly(t *testing.T) {
	ok := &cenciwatch.DispatchState{Enabled: true, DaemonRunning: true}
	failing := &cenciwatch.DispatchState{Enabled: true, DaemonRunning: true, LastError: "exit status 1"}

	okSegment := formatDispatchSegment(ok)
	failingSegment := formatDispatchSegment(failing)

	if okSegment == "" {
		t.Fatal("formatDispatchSegment(enabled, no error) = \"\", want a non-empty segment (test setup)")
	}
	if failingSegment == okSegment {
		t.Errorf("formatDispatchSegment(LastError set) = %q, want it to render distinctly from the no-error state %q", failingSegment, okSegment)
	}
	if !strings.ContainsRune(failingSegment, '\x1b') {
		t.Errorf("formatDispatchSegment(LastError set) = %q, want ANSI styling (e.g. via statusErrorStyle) marking the error state distinctly", failingSegment)
	}
}

// TestFormatDispatchSegment_DaemonNotRunningRendersDistinctly verifies a loop
// that is Enabled but whose daemon isn't actually running (Enabled &&
// !DaemonRunning — the same "daemon not running" problem state the dispatch
// modal's renderLoopLine distinguishes, per #313) renders distinctly from
// both the hidden case and the healthy Enabled && DaemonRunning "on" state,
// reusing statusErrorStyle rather than a third style.
func TestFormatDispatchSegment_DaemonNotRunningRendersDistinctly(t *testing.T) {
	healthy := &cenciwatch.DispatchState{Enabled: true, DaemonRunning: true}
	daemonDown := &cenciwatch.DispatchState{Enabled: true, DaemonRunning: false}

	healthySegment := formatDispatchSegment(healthy)
	daemonDownSegment := formatDispatchSegment(daemonDown)

	if healthySegment == "" {
		t.Fatal("formatDispatchSegment(enabled, daemon running) = \"\", want a non-empty segment (test setup)")
	}
	if daemonDownSegment == "" {
		t.Fatal("formatDispatchSegment(enabled, daemon not running) = \"\", want a non-empty segment, not hidden")
	}
	if daemonDownSegment == healthySegment {
		t.Errorf("formatDispatchSegment(Enabled && !DaemonRunning) = %q, want it to render distinctly from the healthy on-state %q", daemonDownSegment, healthySegment)
	}
	if !strings.ContainsRune(daemonDownSegment, '\x1b') {
		t.Errorf("formatDispatchSegment(Enabled && !DaemonRunning) = %q, want ANSI styling (statusErrorStyle) marking the daemon-not-running state distinctly", daemonDownSegment)
	}
	wantSegment := statusErrorStyle.Render("⟳ dispatch")
	if daemonDownSegment != wantSegment {
		t.Errorf("formatDispatchSegment(Enabled && !DaemonRunning) = %q, want it to reuse statusErrorStyle like the LastError case: %q", daemonDownSegment, wantSegment)
	}
}

// --- StatusBar: message sanitization sink (#499) ---
//
// SetTimedMessage/SetStickyMessage sanitize their message via
// sanitizeSingleLine before storing it, so untrusted text that ends up in a
// status message (subprocess stderr, a tmux "Switched to <window>" label)
// can never break the status bar onto multiple physical lines. This is a
// sink-only fix -- no call site changes -- so it transitively covers every
// existing producer of a timed/sticky message. SetGitStatus/SetDispatchStatus
// are explicitly NOT part of this sink: they only ever receive pre-formatted,
// app-controlled segments (formatGitSegment/formatDispatchSegment) that
// legitimately carry ANSI styling, which sanitization would strip.

// TestStatusBar_SetTimedMessage_SanitizesNewlineBearingStderr feeds
// SetTimedMessage a message built the same way the real subprocess-stderr
// producer builds it (commands.go: "Error: " + truncateCell(stderr,
// maxErrorOutputLen)) with newline-bearing stderr, and asserts the rendered
// view is a single physical line.
func TestStatusBar_SetTimedMessage_SanitizesNewlineBearingStderr(t *testing.T) {
	stderr := "fatal: unable to access repo\nremote: Permission denied\nfatal: Could not read from remote"
	msg := "Error: " + truncateCell(stderr, maxErrorOutputLen)

	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetTimedMessage(msg, StatusError, 3*time.Second)
	view := sb.View(200)

	if strings.Count(view, "\n") != 0 {
		t.Errorf("View() = %q, want a single physical line (0 embedded newlines), got %d", view, strings.Count(view, "\n"))
	}
	if !strings.Contains(view, "Error:") {
		t.Errorf("View() = %q, want it to contain %q", view, "Error:")
	}
	if !strings.Contains(view, "Permission denied") {
		t.Errorf("View() = %q, want it to contain %q", view, "Permission denied")
	}
}

// TestStatusBar_SetStickyMessage_SanitizesNewlineBearingStderr mirrors the
// timed-message sink test above for SetStickyMessage.
func TestStatusBar_SetStickyMessage_SanitizesNewlineBearingStderr(t *testing.T) {
	stderr := "fatal: unable to access repo\nremote: Permission denied\nfatal: Could not read from remote"
	msg := "Error: " + truncateCell(stderr, maxErrorOutputLen)

	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetStickyMessage(msg, StatusError)
	view := sb.View(200)

	if strings.Count(view, "\n") != 0 {
		t.Errorf("View() = %q, want a single physical line (0 embedded newlines), got %d", view, strings.Count(view, "\n"))
	}
	if !strings.Contains(view, "Error:") {
		t.Errorf("View() = %q, want it to contain %q", view, "Error:")
	}
	if !strings.Contains(view, "Permission denied") {
		t.Errorf("View() = %q, want it to contain %q", view, "Permission denied")
	}
}

// TestStatusBar_SetTimedMessage_CJKEmojiStderr_MessageWidthBoundedByMaxErrorOutputLenCells
// is the #595 acceptance-criterion-3 guard: a CJK/emoji stderr string fed
// through the status-bar error path, built the same way the real producer
// does (commands.go: "Error: " + <cell-bounded truncation>(stderr,
// maxErrorOutputLen)), must render with its message portion bounded by
// maxErrorOutputLen terminal *cells*, not runes -- a rune-based budget lets
// each 2-cell-wide CJK/emoji rune count as only 1, doubling the effective
// on-screen budget.
func TestStatusBar_SetTimedMessage_CJKEmojiStderr_MessageWidthBoundedByMaxErrorOutputLenCells(t *testing.T) {
	stderr := strings.Repeat("测", 150) + strings.Repeat("\U0001F600", 150)
	msg := "Error: " + truncateCell(stderr, maxErrorOutputLen)

	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetTimedMessage(msg, StatusError, 3*time.Second)
	view := sb.View(1000)

	if !strings.Contains(view, "Error:") {
		t.Fatalf("View() = %q, want it to contain %q", view, "Error:")
	}
	// lipgloss.Width ignores ANSI/SGR styling (the StatusError level colors
	// the whole "Error: <message>" string), so measuring the full view and
	// subtracting the fixed 7-cell "Error: " prefix isolates the message's
	// own width without assuming anything about where styling escapes fall
	// relative to the literal text.
	messageWidth := lipgloss.Width(view) - lipgloss.Width("Error: ")
	if messageWidth > maxErrorOutputLen {
		t.Errorf("rendered message width = %d cells, want <= %d (maxErrorOutputLen cells, not runes)", messageWidth, maxErrorOutputLen)
	}
}

// TestStatusBar_SetStickyMessage_WhitespaceOnly_TreatedAsUnset verifies the
// whitespace-only contract: a sticky message that sanitizes to the empty
// string must not register as "set" -- HasStickyMessage() stays false and
// hints render normally.
func TestStatusBar_SetStickyMessage_WhitespaceOnly_TreatedAsUnset(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetStickyMessage("   ", StatusInfo)

	if sb.HasStickyMessage() {
		t.Error("HasStickyMessage() = true after SetStickyMessage(\"   \"), want false (whitespace-only sanitizes to empty)")
	}
	view := sb.View(200, 0, 0)
	if !strings.Contains(view, "Quit") {
		t.Errorf("View() = %q, want hints shown when the sticky message sanitizes to empty", view)
	}
}

// TestStatusBar_SetTimedMessage_WhitespaceOnly_FallsThroughToHints verifies
// the same whitespace-only contract for the timed message: once sanitized to
// empty, View() must fall through past the (now-empty) timed message to
// hints (mirroring the "message == \"\"" precedence already used elsewhere in
// View()).
func TestStatusBar_SetTimedMessage_WhitespaceOnly_FallsThroughToHints(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetTimedMessage("  \n ", StatusWarning, 3*time.Second)
	view := sb.View(200, 0, 0)

	if !strings.Contains(view, "Quit") {
		t.Errorf("View() = %q, want hints shown when the timed message sanitizes to empty", view)
	}
}

// TestStatusBar_GitAndDispatchSegments_PreserveANSIStyling is the required
// regression coverage proving the new sanitization sink does NOT reach
// SetGitStatus/SetDispatchStatus: both segments are built by the app's own
// formatGitSegment/formatDispatchSegment (never untrusted input) and
// legitimately carry ANSI SGR styling that a sanitizer would strip.
func TestStatusBar_GitAndDispatchSegments_PreserveANSIStyling(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	gitSegment := formatGitSegment(gitdetect.Status{
		Branch:      "main",
		Insertions:  2,
		Deletions:   1,
		Ahead:       3,
		Behind:      0,
		HasUpstream: true,
	})
	dispatchSegment := formatDispatchSegment(&cenciwatch.DispatchState{Enabled: true, DaemonRunning: false})

	if !strings.ContainsRune(gitSegment, '\x1b') || !strings.ContainsRune(dispatchSegment, '\x1b') {
		t.Fatalf("formatGitSegment/formatDispatchSegment produced unstyled segments (test setup): git=%q dispatch=%q", gitSegment, dispatchSegment)
	}

	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetGitStatus(gitSegment)
	sb.SetDispatchStatus(dispatchSegment)
	view := sb.View(200)

	if !strings.Contains(view, gitSegment) {
		t.Errorf("View() = %q, want the git segment %q to survive verbatim", view, gitSegment)
	}
	if !strings.Contains(view, dispatchSegment) {
		t.Errorf("View() = %q, want the dispatch segment %q to survive verbatim", view, dispatchSegment)
	}
	if !strings.ContainsRune(view, '\x1b') {
		t.Errorf("View() = %q, want ANSI styling preserved", view)
	}
}

// TestStatusBar_GitSegmentSanitizesUntrustedBranchName is the required
// regression coverage for #499's git-segment fix: status.Branch comes from
// `git branch --show-current` and is NOT app-controlled (unlike the rest of
// formatGitSegment's inputs), so a ref name checked out from an untrusted
// fork/repo could otherwise inject a bidi override or a C1 control sequence
// into the status bar. formatGitSegment must sanitize Branch at its source
// while still letting the segment's own gitAddedStyle/gitDeletedStyle ANSI
// styling survive untouched.
func TestStatusBar_GitSegmentSanitizesUntrustedBranchName(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	// U+202E is RIGHT-TO-LEFT OVERRIDE (bidi-spoofing); U+009B is the C1 CSI
	// introducer -- both are legal bytes in a git ref name.
	maliciousBranch := "main\u202E\u009Bevil"
	gitSegment := formatGitSegment(gitdetect.Status{
		Branch:      maliciousBranch,
		Insertions:  2,
		Deletions:   1,
		HasUpstream: false,
	})

	if !strings.ContainsRune(gitSegment, '\x1b') {
		t.Fatalf("formatGitSegment produced an unstyled segment (test setup): %q", gitSegment)
	}
	if strings.ContainsRune(gitSegment, '\u202E') || strings.ContainsRune(gitSegment, '\u009B') {
		t.Fatalf("formatGitSegment(%q) = %q, want the injected bidi-override/CSI runes stripped", maliciousBranch, gitSegment)
	}

	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetGitStatus(gitSegment)
	view := sb.View(200)

	if strings.ContainsRune(view, '\u202E') || strings.ContainsRune(view, '\u009B') {
		t.Errorf("View() = %q, want no raw bidi-override/CSI bytes from the untrusted branch name", view)
	}
	if !strings.ContainsRune(view, '\x1b') {
		t.Errorf("View() = %q, want the segment's legitimate gitAddedStyle/gitDeletedStyle ANSI styling preserved", view)
	}
}

// --- StatusBar: Active-Filter Segment (#654) ---
//
// formatFilterSegment(fs filterSet) (full, compact string) builds both
// pre-formatted forms once; StatusBar.SetFilterStatus(full, compact) stores
// them (("", "") hides the segment). View() joins a leftmost filter segment
// with the existing dispatch/git tail via an ordered four-rung ladder:
// [(full,D,G), (full,-,G), (compact,-,G), (compact,-,-)] -- with no filter
// active this must collapse structurally to today's literal chains, which
// the two pre-existing TestStatusBar_View{Dispatch,Git}Segment_
// DropsWhenWidthInsufficient regression guards already pin unmodified.

func TestFormatFilterSegment_EmptySet_ReturnsEmptyBothForms(t *testing.T) {
	full, compact := formatFilterSegment(nil)
	if full != "" || compact != "" {
		t.Errorf("formatFilterSegment(nil) = (%q, %q), want (\"\", \"\")", full, compact)
	}
}

func TestFormatFilterSegment_SingleSelection_FullNamesItNoSuffixCompactShowsOne(t *testing.T) {
	fs := filterSet{{itemType: filterByLabel, value: "bug"}}
	full, compact := formatFilterSegment(fs)

	if !strings.Contains(full, "bug") {
		t.Errorf("full = %q, want it to contain the selection name %q", full, "bug")
	}
	if strings.Contains(full, "+") {
		t.Errorf("full = %q, should NOT contain a +N suffix for a single-selection set", full)
	}
	if !strings.Contains(compact, "1") {
		t.Errorf("compact = %q, want it to contain the total selection count %d", compact, 1)
	}
}

func TestFormatFilterSegment_ThreeSelections_FullNamesFirstPlusTwoCompactShowsThree(t *testing.T) {
	fs := filterSet{
		{itemType: filterByLabel, value: "bug"},
		{itemType: filterByAssignee, value: "alice"},
		{itemType: filterByMilestone, value: "v1.0"},
	}
	full, compact := formatFilterSegment(fs)

	if !strings.Contains(full, "bug") {
		t.Errorf("full = %q, want it to name the first selection %q (lowest itemType: label)", full, "bug")
	}
	if !strings.Contains(full, "+2") {
		t.Errorf("full = %q, want a %q suffix for the 2 remaining selections", full, "+2")
	}
	if !strings.Contains(compact, "3") {
		t.Errorf("compact = %q, want it to contain the total selection count %d", compact, 3)
	}
}

// TestFormatFilterSegment_OrderingNamesLowestItemTypeFirst pins the "sort a
// COPY of b.filters by (itemType, strings.ToLower(value))" rule: a milestone
// selection inserted first must NOT be the named entry once a label
// selection is also present, since filterByLabel < filterByAssignee <
// filterByMilestone.
func TestFormatFilterSegment_OrderingNamesLowestItemTypeFirst(t *testing.T) {
	fs := filterSet{
		{itemType: filterByMilestone, value: "v1.0"},
		{itemType: filterByLabel, value: "zzz-label"},
		{itemType: filterByAssignee, value: "alice"},
	}
	full, _ := formatFilterSegment(fs)

	if !strings.Contains(full, "zzz-label") {
		t.Errorf("full = %q, want it to name the label selection %q (lowest itemType) regardless of insertion order", full, "zzz-label")
	}
	if strings.Contains(full, "v1.0") {
		t.Errorf("full = %q, should NOT name the milestone selection %q while a lower-itemType selection is present", full, "v1.0")
	}
}

// TestFormatFilterSegment_TwoLabels_NamesCaseInsensitivelyFirst pins the
// secondary sort key: strings.ToLower(value), case-insensitive.
func TestFormatFilterSegment_TwoLabels_NamesCaseInsensitivelyFirst(t *testing.T) {
	fs := filterSet{
		{itemType: filterByLabel, value: "Zebra"},
		{itemType: filterByLabel, value: "apple"},
	}
	full, _ := formatFilterSegment(fs)

	if !strings.Contains(full, "apple") {
		t.Errorf("full = %q, want it to name %q (case-insensitively first alphabetically)", full, "apple")
	}
	if strings.Contains(full, "Zebra") {
		t.Errorf("full = %q, should NOT name %q when %q sorts first case-insensitively", full, "Zebra", "apple")
	}
}

// TestFormatFilterSegment_SanitizesHostileName mirrors
// TestCommentMode_ViewSanitizesHostileActionName's hostile-string fixture: a
// newline, an ANSI SGR escape, and a bidi-override rune must all be stripped
// by sanitizeSingleLine, collapsing to one flattened line.
func TestFormatFilterSegment_SanitizesHostileName(t *testing.T) {
	hostileName := "Annotate\n\x1b[31mHACKED\x1b[0m \u202eRTL"
	fs := filterSet{{itemType: filterByLabel, value: hostileName}}

	full, _ := formatFilterSegment(fs)

	if strings.Contains(full, "\x1b[31m") {
		t.Errorf("formatFilterSegment(...) full = %q, contains a raw ANSI escape sequence from the untrusted name", full)
	}
	if strings.Contains(full, "\u202e") {
		t.Errorf("formatFilterSegment(...) full = %q, contains a raw bidi-override rune from the untrusted name", full)
	}
	want := "Annotate HACKED RTL"
	if !strings.Contains(full, want) {
		t.Errorf("formatFilterSegment(...) full = %q, want the flattened, sanitized name %q", full, want)
	}
}

// TestFormatFilterSegment_TruncatesLongNameAtMaxLen pins the fixed
// truncation constant filterSegmentNameMaxLen (20, mirroring
// milestoneStatusTitleMaxLen's precedent in mode_handlers.go).
func TestFormatFilterSegment_TruncatesLongNameAtMaxLen(t *testing.T) {
	longName := strings.Repeat("a", filterSegmentNameMaxLen+10)
	fs := filterSet{{itemType: filterByLabel, value: longName}}

	full, _ := formatFilterSegment(fs)

	if strings.Contains(full, longName) {
		t.Errorf("formatFilterSegment(...) full = %q, want the name truncated at filterSegmentNameMaxLen (%d), not rendered in full", full, filterSegmentNameMaxLen)
	}
	if !strings.Contains(full, "…") {
		t.Errorf("formatFilterSegment(...) full = %q, want a truncation ellipsis once the name exceeds filterSegmentNameMaxLen (%d)", full, filterSegmentNameMaxLen)
	}
}

// TestFormatFilterSegment_WhitespaceOnlyName_FullFallsBackToCompact covers
// the degenerate hostile case: a selection value that sanitizes to "" must
// not render a blank-named full segment ("⚑  +N") -- full must equal compact
// instead.
func TestFormatFilterSegment_WhitespaceOnlyName_FullFallsBackToCompact(t *testing.T) {
	fs := filterSet{
		{itemType: filterByLabel, value: "   "},
		{itemType: filterByAssignee, value: "alice"},
	}
	full, compact := formatFilterSegment(fs)

	if full != compact {
		t.Errorf("full = %q, compact = %q, want them equal when the named selection's value sanitizes to empty", full, compact)
	}
	if full == "" {
		t.Errorf("full = %q, want a non-empty compact-form fallback, not a blank segment", full)
	}
}

// TestFormatFilterSegment_BothFormsAreStyled asserts both forms carry
// filterSegmentStyle (color 140, built via statusRenderer per
// dispatchSegmentStyle's precedent) rather than plain unstyled text.
func TestFormatFilterSegment_BothFormsAreStyled(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	fs := filterSet{{itemType: filterByLabel, value: "bug"}}
	full, compact := formatFilterSegment(fs)

	if !strings.ContainsRune(full, '\x1b') {
		t.Errorf("full = %q, want it styled via filterSegmentStyle (containing an SGR escape)", full)
	}
	if !strings.ContainsRune(compact, '\x1b') {
		t.Errorf("compact = %q, want it styled via filterSegmentStyle (containing an SGR escape)", compact)
	}
}

// --- StatusBar: Filter Segment Wiring/Ladder (#654) ---

// TestStatusBar_SetFilterStatusEmpty_MatchesNeverCalled proves ("", "") truly
// hides the segment: a board with SetFilterStatus("", "") called must render
// byte-identical to one where SetFilterStatus was never called, for every
// combination of dispatch/git segment presence -- the AC2 no-filter-active
// parity guard.
func TestStatusBar_SetFilterStatusEmpty_MatchesNeverCalled(t *testing.T) {
	hints := []Hint{{Key: "q", Desc: "Quit"}}
	combos := []struct {
		name          string
		dispatch, git string
	}{
		{"both", "⟳ dispatch", "main +0~0"},
		{"gitOnly", "", "main +0~0"},
		{"dispatchOnly", "⟳ dispatch", ""},
		{"neither", "", ""},
	}
	for _, c := range combos {
		t.Run(c.name, func(t *testing.T) {
			never := NewStatusBar(hints)
			if c.dispatch != "" {
				never.SetDispatchStatus(c.dispatch)
			}
			if c.git != "" {
				never.SetGitStatus(c.git)
			}
			wantView := never.View(200)

			empty := NewStatusBar(hints)
			if c.dispatch != "" {
				empty.SetDispatchStatus(c.dispatch)
			}
			if c.git != "" {
				empty.SetGitStatus(c.git)
			}
			empty.SetFilterStatus("", "")
			gotView := empty.View(200)

			if gotView != wantView {
				t.Errorf("View() with SetFilterStatus(\"\", \"\") = %q, want byte-identical to never calling SetFilterStatus: %q", gotView, wantView)
			}
		})
	}
}

// TestStatusBar_NoFilterActive_NoFilterGlyphForAnyCombo is the AC2 guard at
// the glyph level: with no filter segment set, '⚑' must never leak into the
// tail regardless of dispatch/git presence.
func TestStatusBar_NoFilterActive_NoFilterGlyphForAnyCombo(t *testing.T) {
	combos := []struct {
		name          string
		dispatch, git string
	}{
		{"both", "⟳ dispatch", "main +0~0"},
		{"gitOnly", "", "main +0~0"},
		{"dispatchOnly", "⟳ dispatch", ""},
		{"neither", "", ""},
	}
	for _, c := range combos {
		t.Run(c.name, func(t *testing.T) {
			sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
			if c.dispatch != "" {
				sb.SetDispatchStatus(c.dispatch)
			}
			if c.git != "" {
				sb.SetGitStatus(c.git)
			}
			view := sb.View(200)
			if strings.ContainsRune(view, '⚑') {
				t.Errorf("View() = %q, should NOT contain the filter glyph when no filter is active", view)
			}
		})
	}
}

// TestStatusBar_FilterSegmentRendersLeftOfDispatchAndGit pins the tail
// ordering: filter segment, then dispatch, then git.
func TestStatusBar_FilterSegmentRendersLeftOfDispatchAndGit(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	full, _ := formatFilterSegment(filterSet{{itemType: filterByLabel, value: "bug"}})
	dispatchSegment := "⟳ dispatch"
	gitSegment := "main +0~0"
	sb.SetFilterStatus(full, full)
	sb.SetDispatchStatus(dispatchSegment)
	sb.SetGitStatus(gitSegment)

	view := sb.View(200)
	filterIdx := strings.Index(view, full)
	dispatchIdx := strings.Index(view, dispatchSegment)
	gitIdx := strings.Index(view, gitSegment)
	if filterIdx < 0 || dispatchIdx < 0 || gitIdx < 0 {
		t.Fatalf("View() = %q, want filter, dispatch, and git segments all present", view)
	}
	if filterIdx > dispatchIdx || dispatchIdx > gitIdx {
		t.Errorf("View() = %q, want order filter < dispatch < git, got indices filter=%d dispatch=%d git=%d", view, filterIdx, dispatchIdx, gitIdx)
	}
}

// TestStatusBar_TimedMessageOverridesFilterSegment and
// TestStatusBar_StickyMessageOverridesFilterSegment extend the existing
// dispatch/git precedence guards (TestStatusBar_ViewGitSegment_
// TimedMessageOverridesGitSegment, TestStatusBar_StickyMessage_
// SuppressesGitAndDispatchSegments) to the new filter segment: a
// timed/sticky message overrides the ENTIRE tail.

func TestStatusBar_TimedMessageOverridesFilterSegment(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	full, compact := formatFilterSegment(filterSet{{itemType: filterByLabel, value: "bug"}})
	sb.SetFilterStatus(full, compact)
	sb.SetTimedMessage("Board refreshed", StatusSuccess, 3*time.Second)

	view := sb.View(200)
	if !strings.Contains(view, "Board refreshed") {
		t.Errorf("View() = %q, want it to contain the timed message", view)
	}
	if strings.ContainsRune(view, '⚑') {
		t.Errorf("View() = %q, should NOT contain the filter segment while a timed message is active", view)
	}
}

func TestStatusBar_StickyMessageOverridesFilterSegment(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	full, compact := formatFilterSegment(filterSet{{itemType: filterByLabel, value: "bug"}})
	sb.SetFilterStatus(full, compact)
	sb.SetStickyMessage("Update available", StatusInfo)

	view := sb.View(200)
	if !strings.Contains(view, "Update available") {
		t.Errorf("View() = %q, want it to contain the sticky message", view)
	}
	if strings.ContainsRune(view, '⚑') {
		t.Errorf("View() = %q, should NOT contain the filter segment while a sticky message is active", view)
	}
}

// TestStatusBar_FilterSegmentDegradationLadder drives all four rungs of the
// width-contention ladder in descending order: full+D+G fits, then only
// full+G fits (dispatch dropped first), then only compact+G fits (filter
// degrades to compact), then only compact fits alone (git dropped last) --
// the filter segment is never dropped entirely while a filter is active.
// Every width is derived from lipgloss.Width() on the actual composed
// pieces, never a hardcoded byte/rune count (⚑ is East-Asian-Ambiguous
// width and terminal-dependent).
func TestStatusBar_FilterSegmentDegradationLadder(t *testing.T) {
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })

	hints := []Hint{{Key: "q", Desc: "Quit"}}
	hintFull := hintKeyStyle.Render(hints[0].Key) + hintDescStyle.Render(": "+hints[0].Desc)
	H := lipgloss.Width(hintFull)

	full, compact := formatFilterSegment(filterSet{{itemType: filterByLabel, value: "bug"}})
	F := lipgloss.Width(full)
	C := lipgloss.Width(compact)

	dispatchSegment := "⟳ dispatch"
	gitSegment := "main +0~0"
	D := lipgloss.Width(dispatchSegment)
	G := lipgloss.Width(gitSegment)

	sb := NewStatusBar(hints)
	sb.SetFilterStatus(full, compact)
	sb.SetDispatchStatus(dispatchSegment)
	sb.SetGitStatus(gitSegment)

	w1 := F + 1 + D + 1 + G // full dispatch git
	w2 := F + 1 + G         // full git (dispatch dropped)
	w3 := C + 1 + G         // compact git (filter degraded)
	w4 := C                 // compact alone (git dropped)

	if w1 <= w2 || w2 <= w3 || w3 <= w4 {
		t.Fatalf("precondition: rung widths must strictly decrease, got w1=%d w2=%d w3=%d w4=%d", w1, w2, w3, w4)
	}

	width1 := w1 + 1 + H
	view1 := sb.View(width1)
	if !strings.Contains(view1, full) || !strings.Contains(view1, dispatchSegment) || !strings.Contains(view1, gitSegment) {
		t.Errorf("View(%d) = %q, want the full filter segment + dispatch + git tail to all fit", width1, view1)
	}

	width2 := w2 + 1 + H
	if width2 >= width1 {
		t.Fatalf("precondition: width2 (%d) must be narrower than width1 (%d)", width2, width1)
	}
	view2 := sb.View(width2)
	if strings.Contains(view2, dispatchSegment) {
		t.Errorf("View(%d) = %q, want dispatch dropped first under width contention", width2, view2)
	}
	if !strings.Contains(view2, full) || !strings.Contains(view2, gitSegment) {
		t.Errorf("View(%d) = %q, want the full filter segment + git to still fit", width2, view2)
	}

	width3 := w3 + 1 + H
	if width3 >= width2 {
		t.Fatalf("precondition: width3 (%d) must be narrower than width2 (%d)", width3, width2)
	}
	view3 := sb.View(width3)
	if strings.Contains(view3, full) {
		t.Errorf("View(%d) = %q, want the filter segment degraded to its compact form", width3, view3)
	}
	if !strings.Contains(view3, compact) || !strings.Contains(view3, gitSegment) {
		t.Errorf("View(%d) = %q, want the compact filter segment + git to fit", width3, view3)
	}

	width4 := w4 + 1 + H
	if width4 >= width3 {
		t.Fatalf("precondition: width4 (%d) must be narrower than width3 (%d)", width4, width3)
	}
	view4 := sb.View(width4)
	if strings.Contains(view4, gitSegment) {
		t.Errorf("View(%d) = %q, want git dropped, with the compact filter segment retained", width4, view4)
	}
	if !strings.Contains(view4, compact) {
		t.Errorf("View(%d) = %q, want the compact filter segment to survive even at the narrowest rung -- a filter segment is never dropped entirely while a filter is active", width4, view4)
	}
}

// TestStatusBar_TailPriority_HigherPriorityCandidateWinsOverFullerHints pins
// the code-review fix for #654: the two-candidate no-filter-active tail
// ladder (dispatch+git, then git alone) must be tried in STRICT priority
// order -- for each candidate, full hints first, then truncated/ellipsis
// hints -- before ever moving to the next (lower-priority) candidate. The
// buggy pre-fix code instead ran "does any candidate fit with FULL hints"
// as its own outer pass over every candidate before ever trying truncated
// hints on the higher-priority one, so a lower-priority candidate that
// merely tolerates full hints could jump the queue ahead of a
// higher-priority candidate that still fits (with truncated hints). This is
// exactly the AC2 "no filter active, tail rendering unchanged from
// pre-#654" contract, at the two-candidate width where the two candidates'
// hint-fit outcomes diverge.
func TestStatusBar_TailPriority_HigherPriorityCandidateWinsOverFullerHints(t *testing.T) {
	hints := []Hint{{Key: "q", Desc: "Quit"}}
	sb := NewStatusBar(hints)

	hintFull := hintKeyStyle.Render(hints[0].Key) + hintDescStyle.Render(": "+hints[0].Desc)
	H := lipgloss.Width(hintFull)
	ellipsisWidth := lipgloss.Width(hintDescStyle.Render(" ..."))

	dispatchSegment := "dispatch"
	gitSegment := "feature-branch"
	sb.SetDispatchStatus(dispatchSegment)
	sb.SetGitStatus(gitSegment)

	D := lipgloss.Width(dispatchSegment)
	G := lipgloss.Width(gitSegment)

	// tail1 = "dispatch feature-branch" (higher priority: dispatch+git
	// together), tail2 = "feature-branch" (lower priority: git alone, with
	// no filter active there is no candidate list beyond these two).
	w1 := D + 1 + G

	// Precondition: the full hint rendering must be strictly wider than the
	// ellipsis-only truncated rendering, so a width exists where tail1 fits
	// only with truncated hints (not full).
	if H <= ellipsisWidth {
		t.Fatalf("precondition: full hints width (%d) must exceed the ellipsis width (%d)", H, ellipsisWidth)
	}

	// width leaves exactly enough room for tail1 plus its separator plus a
	// bare ellipsis -- tail1 fits only with truncated hints, never full.
	width := w1 + 1 + ellipsisWidth

	view := sb.View(width)

	if !strings.Contains(view, dispatchSegment) {
		t.Errorf("View(%d) = %q, want the higher-priority dispatch+git candidate selected (with truncated hints) rather than dropping dispatch for the lower-priority git-alone candidate with full hints", width, view)
	}
	if !strings.Contains(view, gitSegment) {
		t.Errorf("View(%d) = %q, want the git segment present alongside dispatch", width, view)
	}
	if strings.Contains(view, hints[0].Desc) {
		t.Errorf("View(%d) = %q, want the hints truncated (no room for the full %q text) at this width", width, view, hints[0].Desc)
	}
	if !strings.Contains(view, "...") {
		t.Errorf("View(%d) = %q, want the ellipsis truncation indicator present", width, view)
	}
}

func TestFormatFilterSegment_Hierarchy_PlainLabelsOrderedAfterOtherCategories(t *testing.T) {
	parents := filterSelection{itemType: filterByHierarchy, value: hierarchyParentsValue}
	subs := filterSelection{itemType: filterByHierarchy, value: hierarchySubIssuesValue}
	cases := []struct {
		name string
		fs   filterSet
		want string // the first-named selection
	}{
		{"both rows name Parents first", filterSet{subs, parents}, hierarchyParentsValue},
		{"label sorts before hierarchy", filterSet{parents, {itemType: filterByLabel, value: "bug"}}, "bug"},
		{"milestone sorts before hierarchy", filterSet{parents, {itemType: filterByMilestone, value: "v1.0"}}, "v1.0"},
	}
	single, singleCompact := formatFilterSegment(filterSet{parents})
	if !strings.Contains(single, filterGlyph+" "+hierarchyParentsValue) || !strings.Contains(singleCompact, filterGlyph+" 1") {
		t.Errorf("single selection: full = %q, compact = %q, want %q and the compact count form", single, singleCompact, filterGlyph+" "+hierarchyParentsValue)
	}
	for _, tc := range cases {
		full, compact := formatFilterSegment(tc.fs)
		if !strings.Contains(full, tc.want) || !strings.Contains(full, "+1") {
			t.Errorf("%s: full = %q, want it to name %q with a +1 suffix", tc.name, full, tc.want)
		}
		for _, glyph := range []string{subIssueParentGlyph, subIssueChildGlyph} {
			if strings.Contains(full, glyph) || strings.Contains(compact, glyph) {
				t.Errorf("%s: segment (%q, %q) contains a card glyph, want plain labels", tc.name, full, compact)
			}
		}
	}
}

func TestFormatFilterSegment_HierarchyLeaves_PlainLabelOrderedAsHierarchy(t *testing.T) {
	leaves := filterSelection{itemType: filterByHierarchy, value: hierarchyLeavesValue}
	single, singleCompact := formatFilterSegment(filterSet{leaves})
	if !strings.Contains(single, filterGlyph+" "+hierarchyLeavesValue) || !strings.Contains(singleCompact, filterGlyph+" 1") {
		t.Errorf("single selection: full = %q, compact = %q, want %q and the compact count form", single, singleCompact, filterGlyph+" "+hierarchyLeavesValue)
	}

	cases := []struct {
		name string
		fs   filterSet
		want string // the first-named selection
	}{
		{"leaves sorts alphabetically within the category", filterSet{{itemType: filterByHierarchy, value: hierarchyParentsValue}, leaves}, hierarchyLeavesValue},
		{"label sorts before leaves", filterSet{leaves, {itemType: filterByLabel, value: "bug"}}, "bug"},
		{"leaves sorts before dependency", filterSet{{itemType: filterByDependency, value: dependencyUnblockedValue}, leaves}, hierarchyLeavesValue},
	}
	for _, tc := range cases {
		full, compact := formatFilterSegment(tc.fs)
		if !strings.Contains(full, filterGlyph+" "+tc.want) || !strings.Contains(full, "+1") {
			t.Errorf("%s: full = %q, want it to name %q with a +1 suffix", tc.name, full, tc.want)
		}
		for _, glyph := range []string{subIssueParentGlyph, subIssueChildGlyph, blockedByGlyph} {
			if strings.Contains(full, glyph) || strings.Contains(compact, glyph) {
				t.Errorf("%s: segment (%q, %q) contains a card glyph, want plain labels", tc.name, full, compact)
			}
		}
	}
}

func TestFormatFilterSegment_Dependency_PlainLabelsOrderedLast(t *testing.T) {
	blocked := filterSelection{itemType: filterByDependency, value: dependencyBlockedValue}
	cases := []struct {
		name string
		fs   filterSet
		want string // the first-named selection
	}{
		{"label sorts before dependency", filterSet{blocked, {itemType: filterByLabel, value: "bug"}}, "bug"},
		{"hierarchy sorts before dependency", filterSet{blocked, {itemType: filterByHierarchy, value: hierarchyParentsValue}}, hierarchyParentsValue},
		{"both rows name Blocked first", filterSet{{itemType: filterByDependency, value: dependencyUnblockedValue}, blocked}, dependencyBlockedValue},
	}
	for _, tc := range cases {
		full, compact := formatFilterSegment(tc.fs)
		if !strings.Contains(full, filterGlyph+" "+tc.want) || !strings.Contains(full, "+1") {
			t.Errorf("%s: full = %q, want it to name %q with a +1 suffix", tc.name, full, tc.want)
		}
		if strings.Contains(full, blockedByGlyph) || strings.Contains(compact, blockedByGlyph) {
			t.Errorf("%s: segment (%q, %q) contains the card glyph, want plain labels", tc.name, full, compact)
		}
	}
}

// --- Host CPU/memory segment (#677) ---

// sysTestSample is the ticket's worked memory example: MemTotal 16330000 kB,
// MemAvailable 9900000 kB, i.e. 6430000 kB used.
var sysTestSample = sysstat.Sample{MemTotalKiB: 16330000, MemAvailableKiB: 9900000}

const sysTestCPUPercent = 12

// sysTestSegment is the segment the ticket shows for sysTestSample at
// sysTestCPUPercent.
const sysTestSegment = "cpu 12% mem 6.1/15.6G"

func sysTestUsage() sysstat.Usage {
	return sysstat.NewUsage(sysTestCPUPercent, sysTestSample)
}

func TestFormatSysUsageSegment_TicketExample(t *testing.T) {
	got := formatSysUsageSegment(sysTestUsage())
	if got != sysTestSegment {
		t.Errorf("formatSysUsageSegment() = %q, want %q", got, sysTestSegment)
	}
}

// TestFormatSysUsageSegment_GiBConversion derives every expected string from
// the spec: GiB = KiB / 1,048,576 rendered with one decimal, CPU as a bare
// integer percent.
func TestFormatSysUsageSegment_GiBConversion(t *testing.T) {
	const gibKiB = 1048576
	cases := []struct {
		name string
		cpu  int
		cur  sysstat.Sample
		want string
	}{
		{"whole GiB values", 0, sysstat.Sample{MemTotalKiB: 8 * gibKiB, MemAvailableKiB: 4 * gibKiB}, "cpu 0% mem 4.0/8.0G"},
		{"full cpu", 100, sysstat.Sample{MemTotalKiB: 2 * gibKiB, MemAvailableKiB: 0}, "cpu 100% mem 2.0/2.0G"},
		{"half GiB step", 7, sysstat.Sample{MemTotalKiB: 4 * gibKiB, MemAvailableKiB: 4*gibKiB - gibKiB/2}, "cpu 7% mem 0.5/4.0G"},
		{"nothing used", 3, sysstat.Sample{MemTotalKiB: gibKiB, MemAvailableKiB: gibKiB}, "cpu 3% mem 0.0/1.0G"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSysUsageSegment(sysstat.NewUsage(tc.cpu, tc.cur))
			if got != tc.want {
				t.Errorf("formatSysUsageSegment() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFormatSysUsageSegment_PlainASCII(t *testing.T) {
	got := formatSysUsageSegment(sysTestUsage())
	for _, r := range got {
		if r >= 0x80 || r == 0x1b {
			t.Fatalf("formatSysUsageSegment() = %q, want plain ASCII with no styling (found %q)", got, r)
		}
	}
}

func TestStatusBar_SetSysUsage_AppearsInView(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetSysUsage(sysTestUsage())

	view := sb.View(200)
	if !strings.Contains(view, sysTestSegment) {
		t.Errorf("View() = %q, want it to contain %q", view, sysTestSegment)
	}
}

func TestStatusBar_ClearSysUsage_HidesSegment(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetSysUsage(sysTestUsage())
	sb.ClearSysUsage()

	view := sb.View(200)
	if strings.Contains(view, "cpu ") {
		t.Errorf("View() = %q, want no system-usage segment after ClearSysUsage()", view)
	}
}

func TestStatusBar_SysUsage_UnsetNeverRendersCPU(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetGitStatus("main +0~0")

	view := sb.View(200)
	if strings.Contains(view, "cpu ") {
		t.Errorf("View() = %q, want no system-usage segment when never set", view)
	}
}

func TestStatusBar_SysUsage_TimedAndStickyMessagesOverrideSegment(t *testing.T) {
	timed := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	timed.SetSysUsage(sysTestUsage())
	timed.SetTimedMessage("Board refreshed", StatusSuccess, 3*time.Second)
	if view := timed.View(200); strings.Contains(view, "cpu ") || !strings.Contains(view, "Board refreshed") {
		t.Errorf("timed View() = %q, want the timed message and no system-usage segment", view)
	}

	sticky := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sticky.SetSysUsage(sysTestUsage())
	sticky.SetStickyMessage("Update available", StatusInfo)
	if view := sticky.View(200); strings.Contains(view, "cpu ") || !strings.Contains(view, "Update available") {
		t.Errorf("sticky View() = %q, want the sticky message and no system-usage segment", view)
	}
}

// tailTierCase describes one filter/dispatch/git presence combination with
// the tail ladder the pre-existing tailGroups() documents for it, and the
// same ladder with the system-usage tier prepended.
type tailTierCase struct {
	name                  string
	filter, dispatch, git bool
	wantUnset             [][]string
	wantSysTier           string
}

// tailTierFixtures hold the segment text used by the tier tests: the filter's
// full and compact forms, dispatch, git, and the system-usage segment.
const (
	tierFilterFull    = "F"
	tierFilterCompact = "f"
	tierDispatch      = "D"
	tierGit           = "G"
	tierSys           = "S"
)

// tailTierCases are written from tailGroups()'s documented ladder:
// [filter(full)+dispatch+git], [filter(full)+git, filter(compact)+git],
// [filter(compact) alone]; a tier introducing an unset dispatch/git segment is
// omitted, and duplicate forms within a tier collapse.
func tailTierCases() []tailTierCase {
	return []tailTierCase{
		{"filter dispatch git", true, true, true, [][]string{{"F D G"}, {"F G", "f G"}, {"f"}}, "F D G S"},
		{"filter dispatch", true, true, false, [][]string{{"F D"}, {"F", "f"}}, "F D S"},
		{"filter git", true, false, true, [][]string{{"F G", "f G"}, {"f"}}, "F G S"},
		{"filter only", true, false, false, [][]string{{"F", "f"}}, "F S"},
		{"dispatch git", false, true, true, [][]string{{"D G"}, {"G"}}, "D G S"},
		{"dispatch only", false, true, false, [][]string{{"D"}}, "D S"},
		{"git only", false, false, true, [][]string{{"G"}}, "G S"},
		{"nothing", false, false, false, nil, "S"},
	}
}

func (c tailTierCase) bar(withSys bool) StatusBar {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	if c.filter {
		sb.SetFilterStatus(tierFilterFull, tierFilterCompact)
	}
	if c.dispatch {
		sb.SetDispatchStatus(tierDispatch)
	}
	if c.git {
		sb.SetGitStatus(tierGit)
	}
	if withSys {
		sb.sysUsage = tierSys
	}
	return sb
}

// TestTailGroups_SysUsageUnset_MatchesDocumentedLadder is the AC8 parity guard:
// with the system-usage segment unset, tailGroups() is exactly the ladder it
// documented before the segment existed, for all eight combinations.
func TestTailGroups_SysUsageUnset_MatchesDocumentedLadder(t *testing.T) {
	for _, c := range tailTierCases() {
		t.Run(c.name, func(t *testing.T) {
			got := c.bar(false).tailGroups()
			if !reflect.DeepEqual(got, c.wantUnset) {
				t.Errorf("tailGroups() = %q, want %q", got, c.wantUnset)
			}
		})
	}
}

// TestTailGroups_SysUsageSet_AddsOneHighestTierAndKeepsTheRest pins the tier
// shape: the segment adds exactly one new top tier carrying every set segment
// with the system-usage segment rightmost, and every lower tier is untouched.
func TestTailGroups_SysUsageSet_AddsOneHighestTierAndKeepsTheRest(t *testing.T) {
	for _, c := range tailTierCases() {
		t.Run(c.name, func(t *testing.T) {
			want := append([][]string{{c.wantSysTier}}, c.wantUnset...)
			got := c.bar(true).tailGroups()
			if !reflect.DeepEqual(got, want) {
				t.Errorf("tailGroups() = %q, want %q", got, want)
			}
		})
	}
}

// TestTailGroups_OutsideGitRepo_SysUsageAloneIsASingleGroup covers the
// no-filter/no-dispatch/no-git edge case.
func TestTailGroups_OutsideGitRepo_SysUsageAloneIsASingleGroup(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.SetSysUsage(sysTestUsage())

	want := [][]string{{sysTestSegment}}
	got := sb.tailGroups()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tailGroups() = %q, want %q", got, want)
	}
}

func TestStatusBar_SysUsage_OutsideGitRepo_RendersAtRightEdge(t *testing.T) {
	hints := []Hint{{Key: "q", Desc: "Quit"}}
	sb := NewStatusBar(hints)
	sb.SetSysUsage(sysTestUsage())

	H := lipgloss.Width(renderHints(hints, 1<<30))
	S := lipgloss.Width(sysTestSegment)
	width := H + 1 + S + 5
	view := sb.View(width)

	if !strings.HasSuffix(view, sysTestSegment) {
		t.Errorf("View(%d) = %q, want it to end with %q at the right edge", width, view, sysTestSegment)
	}
	if got := lipgloss.Width(view); got != width {
		t.Errorf("View(%d) width = %d, want the line padded to the full width", width, got)
	}
}

// TestStatusBar_SysUsage_RightmostAfterGit pins the placement: with every
// segment set and room for all of them, the system-usage segment is the last
// token, right of git.
func TestStatusBar_SysUsage_RightmostAfterGit(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	full, compact := formatFilterSegment(filterSet{{itemType: filterByLabel, value: "bug"}})
	gitSegment := "main +0~0"
	dispatchSegment := "⟳ dispatch"
	sb.SetFilterStatus(full, compact)
	sb.SetDispatchStatus(dispatchSegment)
	sb.SetGitStatus(gitSegment)
	sb.SetSysUsage(sysTestUsage())

	view := sb.View(300)
	if !strings.HasSuffix(view, sysTestSegment) {
		t.Fatalf("View() = %q, want it to end with %q", view, sysTestSegment)
	}
	gitIdx := strings.Index(view, gitSegment)
	sysIdx := strings.Index(view, sysTestSegment)
	if gitIdx < 0 || gitIdx > sysIdx {
		t.Errorf("View() = %q, want the git segment present and left of the system-usage segment", view)
	}
}

// TestStatusBar_SysUsage_DroppedBeforeAnyOtherTailDegradation drives the
// narrowest widths at which each tail still fits: the first squeeze removes
// only the system-usage segment, leaving filter, dispatch and git intact with
// full hints.
func TestStatusBar_SysUsage_DroppedBeforeAnyOtherTailDegradation(t *testing.T) {
	hints := []Hint{{Key: "q", Desc: "Quit"}}
	sb := NewStatusBar(hints)
	full, compact := formatFilterSegment(filterSet{{itemType: filterByLabel, value: "bug"}})
	dispatchSegment := "⟳ dispatch"
	gitSegment := "main +0~0"
	sb.SetFilterStatus(full, compact)
	sb.SetDispatchStatus(dispatchSegment)
	sb.SetGitStatus(gitSegment)
	sb.SetSysUsage(sysTestUsage())

	H := lipgloss.Width(renderHints(hints, 1<<30))
	F := lipgloss.Width(full)
	D := lipgloss.Width(dispatchSegment)
	G := lipgloss.Width(gitSegment)
	S := lipgloss.Width(sysTestSegment)

	withSys := F + 1 + D + 1 + G + 1 + S
	widthFits := H + 1 + withSys
	if view := sb.View(widthFits); !strings.Contains(view, sysTestSegment) {
		t.Fatalf("View(%d) = %q, want the segment shown when everything fits", widthFits, view)
	}

	widthSqueezed := widthFits - 1
	view := sb.View(widthSqueezed)
	if strings.Contains(view, "cpu ") {
		t.Errorf("View(%d) = %q, want the system-usage segment dropped first", widthSqueezed, view)
	}
	for _, seg := range []string{full, dispatchSegment, gitSegment} {
		if !strings.Contains(view, seg) {
			t.Errorf("View(%d) = %q, want %q kept while only the system-usage segment is dropped", widthSqueezed, view, seg)
		}
	}
	if !strings.Contains(view, hints[0].Desc) {
		t.Errorf("View(%d) = %q, want the full hints kept", widthSqueezed, view)
	}
}

// TestStatusBar_SysUsage_HintsKeepPriority is the AC9 guard: at a width where
// the full hints plus the segment do not fit, the full hints render and the
// segment is omitted, instead of the segment showing next to truncated hints.
func TestStatusBar_SysUsage_HintsKeepPriority(t *testing.T) {
	hints := []Hint{{Key: "q", Desc: "Quit"}, {Key: "r", Desc: "Refresh"}, {Key: "n", Desc: "New"}}
	gitSegment := "main +0~0"
	sb := NewStatusBar(hints)
	sb.SetGitStatus(gitSegment)
	sb.SetSysUsage(sysTestUsage())

	H := lipgloss.Width(renderHints(hints, 1<<30))
	G := lipgloss.Width(gitSegment)
	S := lipgloss.Width(sysTestSegment)

	width := H + 1 + G + 1 + S - 1
	view := sb.View(width)

	if strings.Contains(view, "cpu ") {
		t.Errorf("View(%d) = %q, want the system-usage segment omitted when it would need truncated hints", width, view)
	}
	if strings.Contains(view, "...") {
		t.Errorf("View(%d) = %q, want the full hints, not truncated ones", width, view)
	}
	for _, h := range hints {
		if !strings.Contains(view, h.Desc) {
			t.Errorf("View(%d) = %q, want hint %q rendered in full", width, view, h.Desc)
		}
	}
	if !strings.Contains(view, gitSegment) {
		t.Errorf("View(%d) = %q, want the lower tier (git) to still render", width, view)
	}
}

// TestStatusBar_SysUsage_NeverTriesTruncatedHints covers the same rule with the
// segment as the only tail: a width where the segment would fit beside a bare
// ellipsis must still omit it and leave the hints as they would render alone.
func TestStatusBar_SysUsage_NeverTriesTruncatedHints(t *testing.T) {
	hints := []Hint{{Key: "q", Desc: "Quit"}, {Key: "r", Desc: "Refresh"}, {Key: "n", Desc: "New"}}
	sb := NewStatusBar(hints)
	sb.SetSysUsage(sysTestUsage())

	ellipsisWidth := lipgloss.Width(hintDescStyle.Render(" ..."))
	S := lipgloss.Width(sysTestSegment)
	width := S + 1 + ellipsisWidth

	view := sb.View(width)
	if strings.Contains(view, "cpu ") {
		t.Errorf("View(%d) = %q, want the segment omitted rather than shown next to truncated hints", width, view)
	}
	want := NewStatusBar(hints).View(width)
	if view != want {
		t.Errorf("View(%d) = %q, want the same as a bar without the segment: %q", width, view, want)
	}
}

// TestStatusBar_SysUsage_TooWideIsOmittedNeverCut covers a segment wider than
// the space left after the agent prefix and hints.
func TestStatusBar_SysUsage_TooWideIsOmittedNeverCut(t *testing.T) {
	sb := NewStatusBar(nil)
	sb.SetSysUsage(sysTestUsage())

	const running = 2
	prefixWidth := lipgloss.Width(agentPrefix(running, 0, 0, 0, 0, 0) + hintDescStyle.Render(" | "))
	S := lipgloss.Width(sysTestSegment)

	// The segment needs S cells plus the 1-space separator; give it one less.
	tooNarrow := prefixWidth + S
	view := sb.View(tooNarrow, running)
	for _, fragment := range []string{"cpu", "mem", "%", "G"} {
		if strings.Contains(view, fragment) {
			t.Errorf("View(%d) = %q, want no part of the segment (found %q) when it cannot fit", tooNarrow, view, fragment)
		}
	}

	exactFit := prefixWidth + 1 + S
	view = sb.View(exactFit, running)
	if !strings.HasSuffix(view, sysTestSegment) {
		t.Errorf("View(%d) = %q, want the whole segment once it fits", exactFit, view)
	}
}

// --- StatusBar: hidden hints (compact layout with the action bar) ---

// hiddenHintsTailCombos builds a bar for every subset of the four tail
// segments, so the ladder is exercised in every combination.
func hiddenHintsTailCombos(hints []Hint, hide bool) []StatusBar {
	var bars []StatusBar
	for mask := 0; mask < 16; mask++ {
		sb := NewStatusBar(hints)
		sb.hideHints = hide
		if mask&1 != 0 {
			sb.SetFilterStatus("⚑ bug +1", "⚑ 2")
		}
		if mask&2 != 0 {
			sb.SetDispatchStatus("⟳ dispatch")
		}
		if mask&4 != 0 {
			sb.SetGitStatus("main +2~1 ↑3↓0")
		}
		if mask&8 != 0 {
			sb.SetSysUsage(sysTestUsage())
		}
		bars = append(bars, sb)
	}
	return bars
}

// TestStatusBar_HideHints_TailLadderMatchesABarWithoutHints pins that hiding the
// hints only gives the tail segments more room: at every width and for every
// combination of segments the output is exactly what a bar that never had hints
// renders, so the tier order is untouched.
func TestStatusBar_HideHints_TailLadderMatchesABarWithoutHints(t *testing.T) {
	hints := []Hint{{Key: "enter", Desc: "Menu"}, {Key: "j/k", Desc: "Navigate"}, {Key: "q", Desc: "Quit"}}
	hidden := hiddenHintsTailCombos(hints, true)
	bare := hiddenHintsTailCombos(nil, false)
	for i := range hidden {
		for width := 0; width <= 100; width++ {
			if got, want := hidden[i].View(width), bare[i].View(width); got != want {
				t.Fatalf("segments %04b width %d: hidden hints render %q, a bar without hints renders %q", i, width, got, want)
			}
		}
	}
}

func TestStatusBar_HideHints_NeverRendersTheHints(t *testing.T) {
	hints := []Hint{{Key: "enter", Desc: "Menu"}, {Key: "q", Desc: "Quit"}}
	for i, sb := range hiddenHintsTailCombos(hints, true) {
		for width := 0; width <= 100; width++ {
			view := sb.View(width, 2, 1, 3)
			if strings.Contains(view, "Menu") || strings.Contains(view, "Quit") || strings.Contains(view, "...") {
				t.Fatalf("segments %04b width %d: %q shows hints", i, width, view)
			}
		}
	}
}

// TestStatusBar_HideHints_PrefixHasNoDanglingSeparator: the agent/PR prefix is
// followed by " | " only to introduce the hints, so with none it stands alone.
func TestStatusBar_HideHints_PrefixHasNoDanglingSeparator(t *testing.T) {
	sb := NewStatusBar([]Hint{{Key: "q", Desc: "Quit"}})
	sb.hideHints = true
	view := ansi.Strip(sb.View(60, 2, 1, 3))
	if !strings.Contains(view, "▶2") {
		t.Fatalf("View() = %q, want the agent prefix kept", view)
	}
	if strings.Contains(view, "|") {
		t.Errorf("View() = %q, want no separator after the prefix", view)
	}

	sb.SetGitStatus("main +2~1 ↑3↓0")
	view = ansi.Strip(sb.View(60, 2, 1, 3))
	if strings.Contains(view, "|") || !strings.HasSuffix(view, "main +2~1 ↑3↓0") || !strings.Contains(view, "▶2") {
		t.Errorf("View() = %q, want the prefix, then the git segment right-aligned, no separator", view)
	}
}

func TestStatusBar_HideHints_MessagesRenderAsToday(t *testing.T) {
	hints := []Hint{{Key: "q", Desc: "Quit"}}
	shown := NewStatusBar(hints)
	hidden := NewStatusBar(hints)
	hidden.hideHints = true
	for _, sb := range []*StatusBar{&shown, &hidden} {
		sb.SetStickyMessage("Update available", StatusInfo)
	}
	if got, want := hidden.View(60, 2, 1), shown.View(60, 2, 1); got != want {
		t.Errorf("sticky message: %q, want the unchanged %q", got, want)
	}
	for _, sb := range []*StatusBar{&shown, &hidden} {
		sb.SetTimedMessage("Board refreshed", StatusSuccess, time.Minute)
	}
	if got, want := hidden.View(60, 2, 1), shown.View(60, 2, 1); got != want {
		t.Errorf("timed message: %q, want the unchanged %q", got, want)
	}
}
