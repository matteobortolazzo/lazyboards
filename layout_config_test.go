package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/matteobortolazzo/lazyboards/internal/config"
)

// layoutBoardFor builds a loaded board whose layout preference comes from the
// real config.Load -> layoutPrefFor path (the one main() takes), then sizes it
// through a real tea.WindowSizeMsg.
func layoutBoardFor(t *testing.T, cfg config.Config, w, h int) Board {
	t.Helper()
	b := newLoadedTestBoard(t)
	b.layoutPref = layoutPrefFor(cfg)
	return sendKey(t, b, tea.WindowSizeMsg{Width: w, Height: h})
}

// hasPaneBorders reports whether the rendered view shows the bordered panes of
// the wide layout; the compact layout is borderless.
func hasPaneBorders(b Board) bool {
	for _, line := range viewLines(b) {
		if strings.ContainsAny(line, "╭│╮╰╯") {
			return true
		}
	}
	return false
}

func TestLayoutPrefFor_ConfigValuesDecideTheLayoutAtAnyWidth(t *testing.T) {
	cases := []struct {
		name       string
		global     string
		local      string
		wantCompat map[int]bool // width -> compact layout expected
	}{
		{"unset follows the width", "provider: github\n", "", map[int]bool{44: true, 100: false, 120: false}},
		{"auto follows the width", "layout: auto\n", "", map[int]bool{44: true, 100: false, 120: false}},
		{"compact forces one pane on a wide terminal", "layout: compact\n", "", map[int]bool{44: true, 100: true, 120: true}},
		{"wide forces two panes on a narrow terminal", "layout: wide\n", "", map[int]bool{44: false, 100: false, 120: false}},
		{"local over global", "layout: wide\n", "layout: compact\n", map[int]bool{44: true, 120: true}},
		{"global inherited", "layout: compact\n", "provider: github\n", map[int]bool{120: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := loadSysUsageConfig(t, tc.global, tc.local)
			for w, wantCompact := range tc.wantCompat {
				b := layoutBoardFor(t, cfg, w, 30)

				if got := b.compact(); got != wantCompact {
					t.Errorf("width %d: compact() = %v, want %v", w, got, wantCompact)
				}
				if got := hasPaneBorders(b); got == wantCompact {
					t.Errorf("width %d: rendered pane borders = %v, want %v for the %s layout", w, got, !wantCompact, layoutName(wantCompact))
				}
			}
		})
	}
}

func layoutName(compact bool) string {
	if compact {
		return "compact"
	}
	return "wide"
}

// The forced layouts must still honour the width invariants the compact
// renderer guarantees: nothing wider than the terminal.
func TestLayoutPrefFor_ForcedCompactOnWideTerminalFitsTheTerminal(t *testing.T) {
	cfg := loadSysUsageConfig(t, "layout: compact\n", "")
	b := layoutBoardFor(t, cfg, 120, 30)

	lines := viewLines(b)
	if len(lines) > b.Height {
		t.Errorf("view has %d lines, want at most %d", len(lines), b.Height)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > b.Width {
			t.Errorf("line %d is %d cells wide, want at most %d", i, w, b.Width)
		}
	}
}

func TestLayoutPrefFor_UnsetConfigKeepsThePreferenceAtAuto(t *testing.T) {
	cfg := loadSysUsageConfig(t, "provider: github\n", "")

	if got := layoutPrefFor(cfg); got != layoutAuto {
		t.Errorf("layoutPrefFor(unset) = %v, want layoutAuto", got)
	}
}

func TestLayoutPrefFor_UnrecognizedValueFallsBackToAuto(t *testing.T) {
	// Load rejects an invalid value before it ever reaches here; a directly
	// constructed Config must still fail safe to the width-driven layout.
	cfg := config.Config{}
	bad := "sideways"
	cfg.Layout = &bad

	if got := layoutPrefFor(cfg); got != layoutAuto {
		t.Errorf("layoutPrefFor(unrecognized) = %v, want layoutAuto (fail-safe default)", got)
	}
}
