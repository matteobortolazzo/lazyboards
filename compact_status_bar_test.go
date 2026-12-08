package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// hintText is how renderHints draws one hint.
func hintText(h Hint) string { return h.Key + ": " + h.Desc }

// statusRow returns the rendered status bar row of a compact board.
func statusRow(b Board) string {
	return viewLines(b)[b.compactRows().statusY]
}

// withTailSegments sets the filter, git and host-usage segments on the board's
// status bar and returns the plain text of each, so a test can look for them.
func withTailSegments(b Board) (Board, []string) {
	b.statusBar.SetFilterStatus("⚑ bug", "⚑ 1")
	b.statusBar.SetGitStatus("main +2~1 ↑3↓0")
	b.statusBar.SetSysUsage(sysTestUsage())
	return b, []string{"⚑ bug", "main +2~1 ↑3↓0", sysTestSegment}
}

func TestCompactStatusBar_HintsAreOmittedWhileTheBarIsShown(t *testing.T) {
	for _, size := range []struct{ w, h int }{{44, tallBarHeight}, {44, compactTallBarMinHeight}, {44, shortBarHeight}, {44, compactBarMinHeight}, {30, shortBarHeight}} {
		for _, screen := range []string{"list", "detail"} {
			t.Run(fmt.Sprintf("%dx%d/%s", size.w, size.h, screen), func(t *testing.T) {
				b := newBarBoard(t, size.w, size.h, screen == "detail")
				if len(b.statusBar.hints) == 0 {
					t.Fatal("the board carries no hints, so the assertion below proves nothing")
				}
				row := statusRow(b)
				for _, h := range b.statusBar.hints {
					if strings.Contains(row, hintText(h)) {
						t.Errorf("status row %q still shows the hint %q", row, hintText(h))
					}
				}
				if strings.Contains(row, "...") || strings.Contains(row, "|") {
					t.Errorf("status row %q shows hint truncation or separators", row)
				}
			})
		}
	}
}

func TestCompactStatusBar_HintsRenderWithoutABar(t *testing.T) {
	cases := []struct {
		name  string
		w, h  int
		mouse bool
	}{
		{"one row too short for the bar", 44, compactBarMinHeight - 1, true},
		{"mouse disabled, tall", 44, tallBarHeight, false},
		{"mouse disabled, short", 44, shortBarHeight, false},
	}
	for _, tc := range cases {
		for _, screen := range []string{"list", "detail"} {
			t.Run(tc.name+"/"+screen, func(t *testing.T) {
				b := newTouchBoard(t, wrappingCards(3), tc.w, tc.h, tc.mouse)
				if screen == "detail" {
					b = sendKey(t, b, arrowMsg(tea.KeyRight))
				}
				if b.compactRows().barY >= 0 {
					t.Fatalf("a bar is shown: %+v", b.compactRows())
				}
				if len(b.statusBar.hints) == 0 {
					t.Fatal("the board carries no hints")
				}
				if first := hintText(b.statusBar.hints[0]); !strings.Contains(statusRow(b), first) {
					t.Errorf("status row %q lost the hint %q", statusRow(b), first)
				}
			})
		}
	}
}

func TestCompactStatusBar_SegmentsKeepTheWidthTheHintsGaveUp(t *testing.T) {
	withBar, segments := withTailSegments(newBarBoard(t, 44, tallBarHeight, false))
	row := statusRow(withBar)
	for _, segment := range segments {
		if !strings.Contains(row, segment) {
			t.Errorf("status row %q is missing the segment %q", row, segment)
		}
	}

	noBar, _ := withTailSegments(newTouchBoard(t, wrappingCards(3), 44, compactBarMinHeight-1, true))
	if noBar.compactRows().barY >= 0 {
		t.Fatal("expected no bar at this height")
	}
	if strings.Contains(statusRow(noBar), sysTestSegment) {
		t.Errorf("without the bar the hints keep priority, so %q should not fit beside them: %q", sysTestSegment, statusRow(noBar))
	}
}

func TestCompactStatusBar_SegmentsStayRightAlignedAndWithinTheWidth(t *testing.T) {
	b, _ := withTailSegments(newBarBoard(t, 44, tallBarHeight, false))
	row := statusRow(b)
	if !strings.HasSuffix(row, sysTestSegment) {
		t.Errorf("status row %q does not end with the host-usage segment", row)
	}
	for _, line := range viewLines(b) {
		if len([]rune(line)) > b.Width {
			t.Errorf("line wider than the terminal: %q", line)
		}
	}
}

func TestCompactStatusBar_MessagesStillShowWithTheBar(t *testing.T) {
	b := newBarBoard(t, 44, tallBarHeight, false)
	b.statusBar.SetTimedMessage("Board refreshed", StatusSuccess, time.Minute)
	if row := statusRow(b); !strings.Contains(row, "Board refreshed") {
		t.Errorf("timed message missing from %q", row)
	}
	b.statusBar.ClearMessage()
	b.statusBar.SetStickyMessage("Update available", StatusInfo)
	if row := statusRow(b); !strings.Contains(row, "Update available") {
		t.Errorf("sticky message missing from %q", row)
	}
}

func TestCompactStatusBar_OtherModesKeepTheirHints(t *testing.T) {
	b := newBarBoard(t, 44, tallBarHeight, false)
	b = sendKey(t, b, keyMsg("/"))
	if b.mode != searchMode {
		t.Fatalf("mode = %v, want search mode", b.mode)
	}
	if len(b.statusBar.hints) == 0 {
		t.Fatal("search mode carries no hints")
	}
	if first := hintText(b.statusBar.hints[0]); !strings.Contains(statusRow(b), first) {
		t.Errorf("search mode status row %q lost the hint %q", statusRow(b), first)
	}

	menu := sendKey(t, newBarBoard(t, 44, tallBarHeight, false), arrowMsg(tea.KeyEnter))
	if menu.mode != actionMenuMode {
		t.Fatalf("mode = %v, want the action menu", menu.mode)
	}
	hints := menu.actionMenuHints()
	if len(hints) == 0 {
		t.Fatal("the action menu has no hints")
	}
	if text := strings.Join(viewLines(menu), "\n"); !strings.Contains(text, hints[0].Desc) {
		t.Errorf("action menu view lost its %q hint", hints[0].Desc)
	}
}

// TestCompactStatusBar_PendingSequenceKeepsItsWhichKeyHints: while a key
// sequence is pending the status bar is the only place that lists what can
// complete it, so the bar being shown does not hide it.
func TestCompactStatusBar_PendingSequenceKeepsItsWhichKeyHints(t *testing.T) {
	b := newBarBoard(t, 44, tallBarHeight, false)
	b = sendKey(t, b, keyMsg("g"))
	if b.pendingSeq == "" {
		t.Fatal("g did not start a pending sequence")
	}
	if len(b.statusBar.hints) == 0 {
		t.Fatal("no which-key hints while pending")
	}
	if first := hintText(b.statusBar.hints[0]); !strings.Contains(statusRow(b), first) {
		t.Errorf("pending status row %q lost the which-key hint %q", statusRow(b), first)
	}

	b = sendKey(t, b, arrowMsg(tea.KeyEsc))
	if b.pendingSeq != "" {
		t.Fatal("esc did not cancel the sequence")
	}
	for _, h := range b.statusBar.hints {
		if strings.Contains(statusRow(b), hintText(h)) {
			t.Errorf("hint %q is back after the sequence ended", hintText(h))
		}
	}
}

func TestCompactStatusBar_TwoPaneLayoutKeepsItsHints(t *testing.T) {
	b := newTouchBoard(t, wrappingCards(3), 100, tallBarHeight, true)
	if len(b.statusBar.hints) == 0 {
		t.Fatal("no hints")
	}
	text := ansi.Strip(b.View())
	if first := hintText(b.statusBar.hints[0]); !strings.Contains(text, first) {
		t.Errorf("two-pane view lost the hint %q", first)
	}
}
