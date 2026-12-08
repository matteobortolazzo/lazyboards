package main

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
	"github.com/muesli/termenv"
)

// shortBarHeight is a terminal height that still gets the one-row [Label] bar:
// at least compactBarMinHeight and below compactTallBarMinHeight.
const shortBarHeight = 20

// tallBarHeight is a terminal height that gets the three-row full-width bar.
const tallBarHeight = 40

// withColorProfile forces ANSI256 output so a test can read the styled runs the
// renderer drew (the default test profile strips every color).
func withColorProfile(t *testing.T) {
	t.Helper()
	original := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(original) })
}

// styledRuns reads one raw rendered line cell by cell: cells[x] is the index of
// the styled run covering column x (-1 for unstyled cells) and styles[i] is the
// SGR parameter string that opened run i. It is how the tests learn which cells
// the renderer drew as one button, independently of the zone geometry.
func styledRuns(line string) (cells []int, styles []string) {
	cur := -1
	for i := 0; i < len(line); {
		if line[i] == 0x1b && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && line[j] != 'm' {
				j++
			}
			params := line[i+2 : j]
			i = j + 1
			if params == "" || params == "0" {
				cur = -1
				continue
			}
			styles = append(styles, params)
			cur = len(styles) - 1
			continue
		}
		r, size := utf8.DecodeRuneInString(line[i:])
		for k := 0; k < lipgloss.Width(string(r)); k++ {
			cells = append(cells, cur)
		}
		i += size
	}
	return cells, styles
}

// rawBarRows returns the raw (styled) rendered rows of the action bar.
func rawBarRows(b Board) []string {
	rows := b.compactRows()
	lines := strings.Split(b.View(), "\n")
	return lines[rows.barY : rows.barY+rows.barH]
}

func newBarBoard(t *testing.T, w, h int, detail bool) Board {
	t.Helper()
	b := newTouchBoard(t, wrappingCards(3), w, h, true)
	if detail {
		b = sendKey(t, b, arrowMsg(tea.KeyRight))
	}
	return b
}

func TestTallBar_HeightLadder(t *testing.T) {
	cases := []struct {
		name  string
		w, h  int
		mouse bool
		rows  int
	}{
		{"tall", 44, tallBarHeight, true, 3},
		{"at the tall threshold", 44, compactTallBarMinHeight, true, 3},
		{"one below the tall threshold", 44, compactTallBarMinHeight - 1, true, 1},
		{"short", 44, shortBarHeight, true, 1},
		{"at the bar minimum", 44, compactBarMinHeight, true, 1},
		{"below the bar minimum", 44, compactBarMinHeight - 1, true, 0},
		{"mouse disabled", 44, tallBarHeight, false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newTouchBoard(t, wrappingCards(3), tc.w, tc.h, tc.mouse)
			rows := b.compactRows()
			if rows.barH != tc.rows {
				t.Fatalf("barH = %d, want %d", rows.barH, tc.rows)
			}
			if (rows.barY >= 0) != (tc.rows > 0) {
				t.Errorf("barY = %d with %d bar rows", rows.barY, tc.rows)
			}
			text := strings.Join(viewLines(b), "\n")
			if got, want := strings.Contains(text, "[Menu]"), tc.rows == 1; got != want {
				t.Errorf("one-row [Menu] button rendered = %v, want %v", got, want)
			}
			if tc.rows == 3 {
				lines := viewLines(b)
				for i, line := range lines[rows.barY : rows.barY+rows.barH] {
					if got, want := strings.Contains(line, "Menu"), i == 1; got != want {
						t.Errorf("bar row %d shows the label = %v, want %v (middle row only)", i, got, want)
					}
				}
			}
		})
	}
}

func TestTallBar_BodyShrinksByExactlyTheBarRows(t *testing.T) {
	for _, h := range []int{compactBarMinHeight, shortBarHeight, compactTallBarMinHeight, tallBarHeight} {
		without := newTouchBoard(t, wrappingCards(30), 44, h, false)
		with := newTouchBoard(t, wrappingCards(30), 44, h, true)
		barH := with.compactRows().barH
		if barH == 0 {
			t.Fatalf("height %d has no bar", h)
		}
		if got, want := with.compactRows().bodyH, without.compactRows().bodyH-barH; got != want {
			t.Errorf("height %d: bodyH = %d, want %d (the no-bar body less the %d bar rows)", h, got, want, barH)
		}
		if _, left, _ := with.layoutDimensions(); left != with.Width {
			t.Errorf("height %d: layoutDimensions width = %d", h, left)
		}
		if got, want := len(viewLines(with)), with.Height-1; got != want {
			t.Errorf("height %d: view has %d lines, want %d (every row but the blank guard row)", h, got, want)
		}
	}
}

func TestTallBar_ZonesTileTheWidthAndCenterTheirLabels(t *testing.T) {
	for _, screen := range []string{"list", "detail"} {
		t.Run(screen, func(t *testing.T) {
			b := newBarBoard(t, 44, tallBarHeight, screen == "detail")
			specs := compactListBarSpecs
			if screen == "detail" {
				specs = compactDetailBarSpecs
			}
			_, zones := b.compactActionBar(b.Width)
			if len(zones) != len(specs) {
				t.Fatalf("%d buttons for %d specs; a default board binds every one", len(zones), len(specs))
			}
			rows := viewLines(b)[b.compactRows().barY : b.compactRows().barY+b.compactRows().barH]
			next, minW, maxW := 0, zones[0].width, zones[0].width
			for i, z := range zones {
				if z.start != next {
					t.Errorf("button %d starts at %d, want %d (the buttons tile the width with no gap)", i, z.start, next)
				}
				next = z.start + z.width
				minW, maxW = min(minW, z.width), max(maxW, z.width)
				if z.row != 0 || z.height != b.compactRows().barH {
					t.Errorf("button %d covers rows %d..%d of the bar, want all %d", i, z.row, z.row+z.height-1, b.compactRows().barH)
				}
				for r, row := range rows {
					cell := string([]rune(row)[z.start : z.start+z.width])
					if r != 1 {
						if strings.TrimSpace(cell) != "" {
							t.Errorf("button %d row %d = %q, want blank", i, r, cell)
						}
						continue
					}
					label := strings.TrimSpace(cell)
					if label != specs[i].desc {
						t.Errorf("button %d middle row = %q, want the label %q", i, label, specs[i].desc)
					}
					left := len(cell) - len(strings.TrimLeft(cell, " "))
					right := len(cell) - len(strings.TrimRight(cell, " "))
					if left < 1 || right < 1 || left-right > 1 || right-left > 1 {
						t.Errorf("button %d label %q is not centered: %d cells left, %d right", i, label, left, right)
					}
				}
			}
			if next != b.Width {
				t.Errorf("buttons end at %d, want the full width %d", next, b.Width)
			}
			if maxW-minW > 1 {
				t.Errorf("button widths range %d..%d, want an even division (differing by at most one cell)", minW, maxW)
			}
		})
	}
}

func TestTallBar_NeighboursAreDrawnInDifferentStyles(t *testing.T) {
	withColorProfile(t)
	for _, screen := range []string{"list", "detail"} {
		b := newBarBoard(t, 44, tallBarHeight, screen == "detail")
		_, zones := b.compactActionBar(b.Width)
		for r, row := range rawBarRows(b) {
			cells, styles := styledRuns(row)
			if len(styles) != len(zones) {
				t.Fatalf("%s row %d has %d styled runs, want one per button (%d)", screen, r, len(styles), len(zones))
			}
			for i := 1; i < len(styles); i++ {
				if styles[i] == styles[i-1] {
					t.Errorf("%s row %d: buttons %d and %d share the style %q, so nothing separates them", screen, r, i-1, i, styles[i])
				}
			}
			for x, c := range cells {
				if c < 0 {
					t.Errorf("%s row %d: cell %d is unstyled, want every cell part of a button block", screen, r, x)
				}
			}
			if len(cells) != b.Width {
				t.Errorf("%s row %d is %d cells wide, want %d", screen, r, len(cells), b.Width)
			}
		}
	}
}

// TestTallBar_EveryCornerOfEveryButtonDispatchesLikeItsKey taps the four corner
// cells and the center of each button's whole block, on both screens.
func TestTallBar_EveryCornerOfEveryButtonDispatchesLikeItsKey(t *testing.T) {
	for _, screen := range []string{"list", "detail"} {
		t.Run(screen, func(t *testing.T) {
			b := newBarBoard(t, 44, tallBarHeight, screen == "detail")
			rows := b.compactRows()
			_, zones := b.compactActionBar(b.Width)
			for _, z := range zones {
				pressed, pressedCmd := updateBoard(t, b, pressedKeyFor(t, b, z.binding.Command))
				xs := []int{z.start, z.start + z.width/2, z.start + z.width - 1}
				ys := []int{rows.barY + z.row, rows.barY + z.row + z.height/2, rows.barY + z.row + z.height - 1}
				for _, y := range ys {
					for _, x := range xs {
						tapped, cmd := updateBoard(t, b, tapMsg(x, y))
						if tapState(tapped) != tapState(pressed) || (cmd == nil) != (pressedCmd == nil) {
							t.Errorf("%s: tap at (%d,%d) = %s (cmd %v), key = %s (cmd %v)", z.label, x, y, tapState(tapped), cmd != nil, tapState(pressed), pressedCmd != nil)
						}
					}
				}
			}
		})
	}
}

// TestBar_EveryCellMatchesTheRender sweeps the status row, every bar row and the
// guard row at every column: a cell the renderer drew as part of a button
// dispatches that button's command exactly like its key, and every other cell is
// inert. The drawn buttons are read off the styled output, not off the zones.
func TestBar_EveryCellMatchesTheRender(t *testing.T) {
	withColorProfile(t)
	sizes := []struct{ w, h int }{{44, tallBarHeight}, {44, compactTallBarMinHeight}, {43, tallBarHeight}, {45, 30}, {30, tallBarHeight}, {44, shortBarHeight}, {44, compactBarMinHeight}, {30, shortBarHeight}}
	for _, size := range sizes {
		for _, screen := range []string{"list", "detail"} {
			t.Run(fmt.Sprintf("%dx%d/%s", size.w, size.h, screen), func(t *testing.T) {
				b := newBarBoard(t, size.w, size.h, screen == "detail")
				rows := b.compactRows()
				_, zones := b.compactActionBar(b.Width)
				raw := rawBarRows(b)
				drawn := make([][]int, len(raw))
				for r, row := range raw {
					var styles []string
					drawn[r], styles = styledRuns(row)
					if len(styles) != len(zones) {
						t.Fatalf("bar row %d draws %d buttons, zones say %d", r, len(styles), len(zones))
					}
				}
				type outcome struct {
					state string
					cmd   bool
				}
				pressed := make([]outcome, len(zones))
				for i, z := range zones {
					m, cmd := updateBoard(t, b, pressedKeyFor(t, b, z.binding.Command))
					pressed[i] = outcome{tapState(m), cmd != nil}
				}
				idle := outcome{tapState(b), false}
				for y := rows.statusY; y <= rows.barY+rows.barH; y++ {
					for x := 0; x < b.Width; x++ {
						want := idle
						if y >= rows.barY && y < rows.barY+rows.barH && x < len(drawn[y-rows.barY]) {
							if owner := drawn[y-rows.barY][x]; owner >= 0 {
								want = pressed[owner]
							}
						}
						tapped, cmd := updateBoard(t, b, tapMsg(x, y))
						if got := (outcome{tapState(tapped), cmd != nil}); got != want {
							t.Fatalf("tap at (%d,%d): %+v, want %+v", x, y, got, want)
						}
					}
				}
			})
		}
	}
}

func TestTallBar_UnboundCommandRemovesItsButtonAndRedividesTheWidth(t *testing.T) {
	b := newKeymapConfigLoadedTestBoard(t, "keymaps:\n  normal:\n    f: ~\n")
	b.mouseEnabled = true
	b = sendKey(t, b, tea.WindowSizeMsg{Width: 44, Height: tallBarHeight})
	_, zones := b.compactActionBar(b.Width)
	if len(zones) != len(compactListBarSpecs)-1 {
		t.Fatalf("%d buttons, want %d with board.filter unbound", len(zones), len(compactListBarSpecs)-1)
	}
	if strings.Contains(strings.Join(viewLines(b), "\n"), "Filter") {
		t.Fatalf("Filter button still rendered with board.filter unbound")
	}
	if last := zones[len(zones)-1]; last.start+last.width != b.Width {
		t.Errorf("buttons end at %d, want the width re-divided to fill %d", last.start+last.width, b.Width)
	}
	rows := b.compactRows()
	var refresh barZone
	for _, z := range zones {
		if z.label == "Refresh" {
			refresh = z
		}
	}
	if refresh.width == 0 {
		t.Fatalf("Refresh button missing")
	}
	for _, y := range []int{rows.barY, rows.barY + 1, rows.barY + 2} {
		if got := sendKey(t, b, tapMsg(refresh.start+refresh.width-1, y)); !got.refreshing {
			t.Errorf("tap on row %d of the shifted Refresh block did not refresh", y)
		}
	}
}

func TestTallBar_NarrowWidthDropsWholeButtonsFromTheRight(t *testing.T) {
	b := newBarBoard(t, 30, tallBarHeight, false)
	_, zones := b.compactActionBar(b.Width)
	if len(zones) == 0 || len(zones) >= len(compactListBarSpecs) {
		t.Fatalf("%d buttons at width 30, want some but not all of %d", len(zones), len(compactListBarSpecs))
	}
	rows := viewLines(b)[b.compactRows().barY : b.compactRows().barY+b.compactRows().barH]
	for i, z := range zones {
		if got := strings.TrimSpace(string([]rune(rows[1])[z.start : z.start+z.width])); got != compactListBarSpecs[i].desc {
			t.Errorf("button %d = %q, want the whole %q (a prefix of the spec order)", i, got, compactListBarSpecs[i].desc)
		}
		if minW := lipgloss.Width(z.label) + 2; z.width < minW {
			t.Errorf("button %q is %d cells wide, want at least its label plus 2 padding (%d)", z.label, z.width, minW)
		}
	}
	if last := zones[len(zones)-1]; last.start+last.width != b.Width {
		t.Errorf("the kept buttons end at %d, want them to share the full width %d", last.start+last.width, b.Width)
	}
}

func TestTallBar_FitsTheTerminalAtAnyWidthAndHeight(t *testing.T) {
	for _, w := range []int{30, 40, 43, 44, 45, 51, 79} {
		for _, h := range []int{compactBarMinHeight, shortBarHeight, compactTallBarMinHeight, 31, tallBarHeight} {
			for _, screen := range []string{"list", "detail"} {
				b := newBarBoard(t, w, h, screen == "detail")
				lines := viewLines(b)
				if len(lines) != h-1 {
					t.Errorf("%dx%d %s: %d lines, want %d", w, h, screen, len(lines), h-1)
				}
				for i, line := range lines {
					if got := lipgloss.Width(line); got > w {
						t.Errorf("%dx%d %s line %d is %d cells wide: %q", w, h, screen, i, got, line)
					}
				}
				rows := b.compactRows()
				_, zones := b.compactActionBar(b.Width)
				if len(zones) == 0 {
					t.Errorf("%dx%d %s: no buttons", w, h, screen)
					continue
				}
				if rows.barH == 3 {
					for r, line := range lines[rows.barY : rows.barY+rows.barH] {
						if got := lipgloss.Width(line); got != w {
							t.Errorf("%dx%d %s bar row %d is %d cells wide, want the full width", w, h, screen, r, got)
						}
					}
				}
			}
		}
	}
}

func TestTallBar_BlankOutsideNormalMode(t *testing.T) {
	b := newBarBoard(t, 44, tallBarHeight, false)
	b = sendKey(t, b, keyMsg("/"))
	if _, zones := b.compactActionBar(b.Width); len(zones) != 0 {
		t.Errorf("search mode still exposes %d tap zones", len(zones))
	}
	rows := b.compactRows()
	lines := viewLines(b)
	for _, line := range lines[rows.barY:] {
		if strings.TrimSpace(line) != "" {
			t.Errorf("search mode renders bar text that taps would ignore: %q", line)
		}
	}
	if got, want := len(lines), rows.barY+rows.barH; got != want {
		t.Errorf("view has %d lines in search mode, want all %d bar rows reserved (%d)", got, rows.barH, want)
	}
	for y := rows.barY; y < rows.barY+rows.barH; y++ {
		if after := sendKey(t, b, tapMsg(3, y)); tapState(after) != tapState(b) {
			t.Errorf("tap on blank bar row %d changed %s -> %s", y, tapState(b), tapState(after))
		}
	}
}

func TestTallBar_CursorStaysVisibleAndDetailReachesTheLastLine(t *testing.T) {
	b := newTouchBoard(t, wrappingCards(30), 44, tallBarHeight, true)
	for i := 0; i < 29; i++ {
		b = sendKey(t, b, arrowMsg(tea.KeyDown))
		if want := fmt.Sprintf("#%d ", b.Columns[0].Cursor+1); !strings.Contains(strings.Join(viewLines(b), "\n"), want) {
			t.Fatalf("selected card %q scrolled out of view after %d presses", want, i+1)
		}
	}

	var paras []string
	for i := 1; i <= 40; i++ {
		paras = append(paras, fmt.Sprintf("paragraph %d", i))
	}
	cols := []provider.Column{{Title: "Col", Cards: []provider.Card{{Number: 1, Title: "Long", Body: strings.Join(paras, "\n\n")}}}}
	d := newCompactBoardWithColumns(t, cols, 44, tallBarHeight, true)
	d = sendKey(t, d, arrowMsg(tea.KeyRight))
	for i := 0; i < 200; i++ {
		d = sendKey(t, d, arrowMsg(tea.KeyDown))
	}
	text := strings.Join(viewLines(d), "\n")
	if !strings.Contains(text, "paragraph 40") {
		t.Errorf("scrolling down never reached the last body line:\n%s", text)
	}
	if !strings.Contains(text, "Edit") {
		t.Errorf("the bar is missing on the scrolled detail screen:\n%s", text)
	}
}

func TestTallBar_WideLayoutIsUnaffected(t *testing.T) {
	b := newTouchBoard(t, wrappingCards(3), 100, tallBarHeight, true)
	if b.compact() {
		t.Fatal("width 100 should be the two-pane layout")
	}
	noMouse := newTouchBoard(t, wrappingCards(3), 100, tallBarHeight, false)
	if got, want := ansi.Strip(b.View()), ansi.Strip(noMouse.View()); got != want {
		t.Errorf("mouse support changes the wide layout:\n%s\nvs\n%s", got, want)
	}
}
