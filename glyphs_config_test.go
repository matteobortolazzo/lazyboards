package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/matteobortolazzo/lazyboards/internal/config"
	"github.com/mattn/go-runewidth"
)

// isPrivateUse reports whether r is a Private Use Area rune, the range Nerd
// Font glyphs live in and a font without them draws as a tofu box.
func isPrivateUse(r rune) bool {
	return (r >= 0xE000 && r <= 0xF8FF) || (r >= 0xF0000 && r <= 0xFFFFD) || (r >= 0x100000 && r <= 0x10FFFD)
}

func privateUseRunes(s string) []rune {
	var found []rune
	for _, r := range s {
		if isPrivateUse(r) {
			found = append(found, r)
		}
	}
	return found
}

// glyphSurfaces is every screen that renders one of the Nerd Font glyphs,
// ANSI-stripped. Each is reached through real keys on a board built from the
// real config.Load -> layoutPrefFor/glyphPrefFor path.
type glyphSurfaces struct {
	refined    string // sub-issue parent/child, blocked-by, blocking lines
	new        string // linked-PR lines, the working spinner and the status-bar PR count
	hierarchy  string // filter picker, Hierarchy tab
	dependency string // filter picker, Dependencies tab
	prList     string // global PR list modal
	help       string // help content (status-bar legend)
	prCount    int    // the aggregate PR count the status bar shows
}

func (s glyphSurfaces) all() string {
	return strings.Join([]string{s.refined, s.new, s.hierarchy, s.dependency, s.prList, s.help}, "\n")
}

func glyphBoardFor(t *testing.T, cfg config.Config, w, h int) Board {
	t.Helper()
	b := newLoadedTestBoard(t)
	// Card #1 carries the configured working label so its spinner renders.
	b.Columns[0].Cards[0].Labels = append(b.Columns[0].Cards[0].Labels, Label{Name: b.workingLabel})
	b.layoutPref = layoutPrefFor(cfg)
	b.glyphPref = glyphPrefFor(cfg)
	return sendKey(t, b, tea.WindowSizeMsg{Width: w, Height: h})
}

func collectGlyphSurfaces(t *testing.T, b Board) glyphSurfaces {
	t.Helper()
	var s glyphSurfaces
	s.new = viewText(sendKey(t, b, keyMsg("1")))
	refined := sendKey(t, b, keyMsg("2"))
	s.refined = viewText(refined)

	hierarchy := focusFilterTab(t, sendKey(t, refined, keyMsg("f")), filterByHierarchy)
	s.hierarchy = viewText(hierarchy)
	dependency := focusFilterTab(t, sendKey(t, refined, keyMsg("f")), filterByDependency)
	s.dependency = viewText(dependency)

	prList := sendKey(t, b, keyMsg("P"))
	if prList.mode != prListMode {
		t.Fatalf("mode after P = %d, want prListMode (%d)", prList.mode, prListMode)
	}
	s.prList = viewText(prList)
	s.help = b.buildHelpContent()
	s.prCount = b.prIndicatorCount()
	return s
}

func viewText(b Board) string {
	return strings.Join(viewLines(b), "\n")
}

func TestPlainGlyphs_AreDistinctSingleCellAndNotPrivateUse(t *testing.T) {
	set := map[string]string{
		"linkedPR":       plainGlyphs.linkedPR,
		"subIssueParent": plainGlyphs.subIssueParent,
		"subIssueChild":  plainGlyphs.subIssueChild,
		"blockedBy":      plainGlyphs.blockedBy,
		"blocking":       plainGlyphs.blocking,
		"working":        plainGlyphs.working,
	}
	seen := map[string]string{}
	for name, g := range set {
		if g == "" {
			t.Errorf("plain glyph %s is empty", name)
			continue
		}
		if got := runewidth.StringWidth(g); got != 1 {
			t.Errorf("plain glyph %s %q is %d cells wide per go-runewidth, want 1", name, g, got)
		}
		if got := lipgloss.Width(g); got != 1 {
			t.Errorf("plain glyph %s %q is %d cells wide per lipgloss, want 1", name, g, got)
		}
		if pua := privateUseRunes(g); len(pua) > 0 {
			t.Errorf("plain glyph %s %q is a Private Use Area rune", name, g)
		}
		if other, dup := seen[g]; dup {
			t.Errorf("plain glyphs %s and %s are both %q, want distinct glyphs", name, other, g)
		}
		seen[g] = name
	}
}

func TestNerdGlyphs_MatchTheDocumentedGlyphs(t *testing.T) {
	// The Nerd set is the pre-existing look; the wide layout under auto must
	// not change, so every member must still be a Private Use Area glyph.
	for name, g := range map[string]string{
		"linkedPR":       nerdGlyphs.linkedPR,
		"subIssueParent": nerdGlyphs.subIssueParent,
		"subIssueChild":  nerdGlyphs.subIssueChild,
		"blockedBy":      nerdGlyphs.blockedBy,
		"blocking":       nerdGlyphs.blocking,
		"working":        nerdGlyphs.working,
	} {
		if len(privateUseRunes(g)) != 1 {
			t.Errorf("nerd glyph %s %q is not a single Private Use Area rune", name, g)
		}
	}
}

func TestGlyphPref_ConfigDecidesTheSetThroughTheRenderedViews(t *testing.T) {
	cases := []struct {
		name     string
		global   string
		local    string
		width    int
		wantNerd bool
	}{
		{name: "unset narrow is compact so plain", global: "provider: github\n", width: 44},
		{name: "unset wide keeps nerd", global: "provider: github\n", width: 100, wantNerd: true},
		{name: "auto narrow is plain", global: "glyphs: auto\n", width: 44},
		{name: "auto wide is nerd", global: "glyphs: auto\n", width: 100, wantNerd: true},
		{name: "auto follows a forced compact layout", global: "layout: compact\n", width: 120},
		{name: "auto follows a forced wide layout", global: "layout: wide\n", width: 44, wantNerd: true},
		{name: "nerd forced in the compact layout", global: "glyphs: nerd\n", width: 44, wantNerd: true},
		{name: "plain forced in the wide layout", global: "glyphs: plain\n", width: 100},
		{name: "local over global", global: "glyphs: nerd\n", local: "glyphs: plain\n", width: 100},
		{name: "global inherited", global: "glyphs: plain\n", local: "provider: github\n", width: 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := loadSysUsageConfig(t, tc.global, tc.local)
			b := glyphBoardFor(t, cfg, tc.width, 40)
			s := collectGlyphSurfaces(t, b)

			want := plainGlyphs
			other := nerdGlyphs
			if tc.wantNerd {
				want, other = nerdGlyphs, plainGlyphs
			}
			assertGlyphSet(t, s, want)
			if tc.wantNerd {
				return
			}
			if pua := privateUseRunes(s.all()); len(pua) > 0 {
				t.Errorf("plain glyphs must leave no Private Use Area rune on screen, found %U", pua)
			}
			for name, text := range map[string]string{"new": s.new, "refined": s.refined} {
				if strings.Contains(text, other.linkedPR) || strings.Contains(text, other.blockedBy) {
					t.Errorf("%s screen still shows a glyph of the other set", name)
				}
			}
		})
	}
}

// assertGlyphSet requires every surface to render the given set's glyphs.
func assertGlyphSet(t *testing.T, s glyphSurfaces, g glyphSet) {
	t.Helper()
	checks := []struct {
		surface, text, glyph, what string
	}{
		{"refined", s.refined, g.subIssueParent, "sub-issue parent line"},
		{"refined", s.refined, g.subIssueChild, "sub-issue child line"},
		{"refined", s.refined, g.blockedBy, "blocked-by line"},
		{"refined", s.refined, g.blocking, "blocking line"},
		{"new", s.new, g.linkedPR, "linked-PR line"},
		{"new", s.new, g.linkedPR + strconv.Itoa(s.prCount), "status-bar PR count"},
		{"new", s.new, g.working, "working indicator"},
		{"hierarchy filter", s.hierarchy, g.subIssueParent + " " + hierarchyParentsValue, "Parents row"},
		{"hierarchy filter", s.hierarchy, g.subIssueChild + " " + hierarchySubIssuesValue, "Sub-issues row"},
		{"dependency filter", s.dependency, g.blockedBy + " " + dependencyBlockedValue, "Blocked row"},
		{"pr list", s.prList, g.linkedPR, "PR row marker"},
		{"help", s.help, g.linkedPR + "N", "status-bar legend"},
	}
	for _, c := range checks {
		if !strings.Contains(c.text, c.glyph) {
			t.Errorf("%s screen: want %q for the %s, got:\n%s", c.surface, c.glyph, c.what, c.text)
		}
	}
}

func TestGlyphPref_ZeroValueBoardBehavesAsAuto(t *testing.T) {
	b := newLoadedTestBoard(t)
	if b.glyphPref != glyphAuto {
		t.Fatalf("a Board that never sets the preference has glyphPref %v, want glyphAuto", b.glyphPref)
	}
	if got := b.glyphs(); got != nerdGlyphs {
		t.Errorf("zero-width board glyphs() = %+v, want the Nerd set", got)
	}
	narrow := sendKey(t, b, tea.WindowSizeMsg{Width: 44, Height: 30})
	if got := narrow.glyphs(); got != plainGlyphs {
		t.Errorf("compact board glyphs() = %+v, want the plain set", got)
	}
}

func TestGlyphPrefFor_ConfigValues(t *testing.T) {
	cases := []struct {
		name   string
		global string
		want   glyphPref
	}{
		{"unset", "provider: github\n", glyphAuto},
		{"auto", "glyphs: auto\n", glyphAuto},
		{"nerd", "glyphs: nerd\n", glyphNerd},
		{"plain", "glyphs: plain\n", glyphPlain},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := loadSysUsageConfig(t, tc.global, "")
			if got := glyphPrefFor(cfg); got != tc.want {
				t.Errorf("glyphPrefFor = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGlyphPrefFor_UnrecognizedValueFallsBackToAuto(t *testing.T) {
	// Load rejects an invalid value before it reaches here; a directly built
	// Config must still fail safe to the layout-driven set.
	cfg := config.Config{}
	bad := "emoji"
	cfg.Glyphs = &bad

	if got := glyphPrefFor(cfg); got != glyphAuto {
		t.Errorf("glyphPrefFor(unrecognized) = %v, want glyphAuto (fail-safe default)", got)
	}
}

func TestGlyphPrefFor_TypoRejectedAtLoad(t *testing.T) {
	// The real Load path refuses a typo and names the file and the key.
	dir := t.TempDir()
	globalPath := filepath.Join(dir, "global.yml")
	localPath := filepath.Join(dir, "local.yml")
	for path, content := range map[string]string{globalPath: "provider: github\n", localPath: "glyphs: nerdy\n"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatalf("failed to write %s: %v", path, err)
		}
	}

	_, err := config.Load(globalPath, localPath, config.Trust{})
	if err == nil {
		t.Fatal("Load() returned no error for glyphs: nerdy, want one")
	}
	for _, want := range []string{"local.yml", "glyphs"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Load() error %q does not mention %q", err, want)
		}
	}
}

// The compact layout must keep fitting the terminal with the plain set: the
// replacements are single-cell so truncation and wrap math is unchanged.
func TestGlyphs_PlainSetKeepsEveryCompactLineWithinTheTerminal(t *testing.T) {
	cfg := loadSysUsageConfig(t, "glyphs: plain\n", "")
	b := glyphBoardFor(t, cfg, 30, 30)
	s := collectGlyphSurfaces(t, b)

	for name, text := range map[string]string{"new": s.new, "refined": s.refined} {
		for i, line := range strings.Split(text, "\n") {
			if w := lipgloss.Width(line); w > b.Width {
				t.Errorf("%s line %d is %d cells wide, want at most %d", name, i, w, b.Width)
			}
		}
	}
}
