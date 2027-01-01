package cenciwatch

import (
	"regexp"
	"slices"
	"strings"
)

// StateSnapshot is the top-level message the cenci-watch daemon broadcasts
// over its unix socket, one NDJSON line per snapshot. The shape mirrors the
// daemon's public, stdlib-only wire contract (cenci's
// watch/pkg/watch package): fields are additive-only and unknown fields
// are ignored on decode, so this local copy keeps decoding correctly across
// daemon upgrades without importing the cenci module.
type StateSnapshot struct {
	// Timestamp is the RFC 3339 time at which the daemon built this snapshot.
	Timestamp string `json:"timestamp"`
	// Windows is the current set of tracked windows, one entry per window.
	Windows []WindowState `json:"windows"`
	// Summary holds aggregate counts across Windows.
	Summary StatusSummary `json:"summary"`
	// Dispatch describes the fleet-wide dispatch loop's live state, if the
	// daemon reports it (nil on pre-#219 daemons that predate the loop).
	Dispatch *DispatchState `json:"dispatch,omitempty"`
	// Herdr is a separate, read-only view. Windows and Summary remain local.
	Herdr *HerdrView `json:"herdr,omitempty"`
}

// HerdrView mirrors watch/pkg/watch/herdr.go. Terminal addresses include
// the machine alias on remote hosts (box/t3) and are bare locally (t3).
type HerdrView struct {
	Stale       bool           `json:"stale"`
	RefreshedAt string         `json:"refreshed_at"`
	Truncated   bool           `json:"truncated,omitempty"`
	Total       int            `json:"total"`
	Attention   int            `json:"attention"`
	Machines    []HerdrMachine `json:"machines"`
}

type HerdrMachine struct {
	Name      string       `json:"name"`
	Local     bool         `json:"local"`
	State     string       `json:"state"`
	Stale     bool         `json:"stale"`
	Total     int          `json:"total"`
	Attention int          `json:"attention"`
	Agents    []HerdrAgent `json:"agents"`
}

// DisplayName also sanitizes machines with no terminal rows.
func (m HerdrMachine) DisplayName() string { return displayToken(m.Name) }

type HerdrAgent struct {
	ID       string `json:"id"`
	Terminal string `json:"terminal"`
	Agent    string `json:"agent"`
	Name     string `json:"name"`
	RepoKey  string `json:"repo_key,omitempty"`
	Status   string `json:"status"`
	Helper   bool   `json:"helper"`
	Stale    bool   `json:"stale"`
}

// DispatchState describes the fleet-wide dispatch loop's live state, as
// broadcast by the cenci-watch daemon. Field names and JSON tags are pinned
// to the authoritative producer source (cenci's
// watch/pkg/watch/snapshot.go), not guessed or copied from a doc
// comment (see #316/#317 lesson).
type DispatchState struct {
	// Enabled reports whether the dispatch loop is turned on.
	Enabled bool `json:"enabled"`
	// DaemonRunning reports whether the cenci-watch daemon process is running.
	DaemonRunning bool `json:"daemon_running"`
	// Interval is the configured dispatch interval, e.g. "5m".
	Interval string `json:"interval,omitempty"`
	// PassRunning reports whether a dispatch pass is currently executing.
	PassRunning bool `json:"pass_running"`
	// LastRunAt is the RFC 3339 time of the last completed dispatch pass.
	LastRunAt string `json:"last_run_at,omitempty"`
	// LastDispatched is the number of cards dispatched in the last pass.
	LastDispatched int `json:"last_dispatched"`
	// LastSkipped is the number of cards skipped in the last pass.
	LastSkipped int `json:"last_skipped"`
	// LastError is the error message from the last failed dispatch pass, if
	// any.
	LastError string `json:"last_error,omitempty"`
}

// WindowState describes a single tracked window.
type WindowState struct {
	// Core is only set on display rows, never by decoding a tmux window.
	Core *CoreRef `json:"-"`
	// A single paneless hook can match a fresh local Core terminal.
	HerdrTerminal string `json:"herdr_terminal,omitempty"`
	Owned         string `json:"owned,omitempty"`
	HerdrFinished bool   `json:"herdr_finished,omitempty"`
	PaneID        string `json:"pane_id,omitempty"`
	Association   string `json:"association,omitempty"`
	// HerdrPaneID identifies a Herdr-sourced pane and is never read from cenci.
	HerdrPaneID string `json:"-"`
	// HerdrRepo is the detected GitHub origin of the agent’s checkout (owner/repo).
	HerdrRepo string `json:"-"`
	// Session is the tmux session name the window belongs to.
	Session string `json:"session"`
	// WindowIndex is the window's index within its session, as a string.
	WindowIndex string `json:"window_index"`
	// WindowName is the "<number>-<slug>" window name. It is the stable join
	// key lazyboards uses to associate a card with its live agent window.
	WindowName string `json:"window_name"`
	// TaskName is the human-readable task extracted for the window, if any.
	TaskName string `json:"task_name"`
	// Status is the window's current status (for example "idle", "running",
	// "done", "stopped", "need-input", or "failed").
	Status string `json:"status"`
	// Agent identifies the coding agent detected in the window, if known.
	Agent string `json:"agent,omitempty"`
	// ManuallyNamed reports whether the window name was set by the user
	// rather than derived by cenci-watch.
	ManuallyNamed bool `json:"manually_named"`
}

// StatusSummary counts tracked windows by status.
type StatusSummary struct {
	Total     int `json:"total"`
	Idle      int `json:"idle"`
	Running   int `json:"running"`
	Done      int `json:"done"`
	Stopped   int `json:"stopped"`
	NeedInput int `json:"need_input"`
	Failed    int `json:"failed"`
}

// CoreRef is a read-only locator. Helpers contribute attention to the
// terminal where they run, without inflating the number of sessions.
type CoreRef struct {
	ID, Terminal, Machine, RepoKey string
	Local, Stale, Helper           bool
	Helpers                        int
}

// DisplayWindows keeps the original windows for cleanup and actions. For
// display only, fold an unambiguous hook into its matching local terminal.
func (s StateSnapshot) DisplayWindows() []WindowState {
	// Watch retains completed runs after their terminals close. Only an
	// explicit finish distinguishes them from live turns missing in a partial view.
	closed := func(w WindowState) bool {
		return w.Owned == "herdr" && w.HerdrFinished && w.Status == "done"
	}
	if slices.ContainsFunc(s.Windows, closed) {
		s.Windows = slices.DeleteFunc(slices.Clone(s.Windows), closed)
	}
	if s.Herdr == nil {
		return s.Windows
	}
	var rows []WindowState
	roots := make(map[string]int)
	for _, m := range s.Herdr.Machines {
		m.Stale = m.Stale || s.Herdr.Stale || m.State != "connected"
		groups := make(map[string][]HerdrAgent)
		var order []string
		for _, a := range m.Agents {
			if groups[a.Terminal] == nil {
				order = append(order, a.Terminal)
			}
			groups[a.Terminal] = append(groups[a.Terminal], a)
		}
		for _, addr := range order {
			w, root := m.terminalRow(groups[addr])
			if root && m.Local && !w.Core.Stale {
				roots[addr] = len(rows)
			}
			rows = append(rows, w)
		}
	}

	matches := make(map[string]int)
	for _, w := range s.Windows {
		if i, ok := roots[w.HerdrTerminal]; ok && matchesHook(w, rows[i].Agent) {
			matches[w.HerdrTerminal]++
		}
	}
	visible := make([]WindowState, 0, len(s.Windows)+len(rows))
	for _, w := range s.Windows {
		i, found := roots[w.HerdrTerminal]
		if !found || matches[w.HerdrTerminal] != 1 || !matchesHook(w, rows[i].Agent) {
			visible = append(visible, w)
			continue
		}
		// Preserve a stronger hook signal while Core reports a quiet wrapper.
		core := rows[i].Status
		signal := w.Status == "running" || w.Status == "done" || w.Status == "stopped"
		if (w.Status == "need-input" && core != "failed") ||
			(signal && (core == "idle" || core == "unknown")) {
			rows[i].Status = w.Status
		}
	}
	return append(visible, rows...)
}

func matchesHook(w WindowState, agent string) bool {
	return w.Session == "" && w.WindowIndex == "" && w.PaneID == "" && w.Association == "" &&
		w.Agent != "unknown" && (w.Agent == agent || w.Agent == "claude" && agent == "claude-code")
}

var (
	coreToken   = regexp.MustCompile(`^[\pL\pN._+#-]{1,96}$`)
	coreAddress = regexp.MustCompile(`^t[1-9][0-9bcdfghjkmnpqrstvwxyz]*$`)
	coreAlias   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)
	coreDigest  = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

func displayToken(s string) string {
	if !coreToken.MatchString(s) {
		return "unknown"
	}
	return s
}

// Core v0.1.23 uses a u32 counter with ordered base-30 digits.
// Aliases cannot be ID-shaped even when the counter would overflow.
func (m HerdrMachine) validTerminal(address string) bool {
	if m.Local {
		if m.Name != "local" {
			return false
		}
	} else {
		alias, id, ok := strings.Cut(address, "/")
		if !ok || alias != m.Name || !coreAlias.MatchString(alias) || coreAddress.MatchString(alias) {
			return false
		}
		address = id
	}
	return coreAddress.MatchString(address) && (len(address) < 8 || len(address) == 8 && address <= "t6kf3jk5")
}

func (m HerdrMachine) terminalRow(group []HerdrAgent) (WindowState, bool) {
	// Helpers can precede their parent. Retain the parent identity even
	// when a helper supplies the strongest attention signal.
	root := group[0]
	ref := &CoreRef{Machine: m.DisplayName(), Local: m.Local}
	alert := ""
	for _, a := range group {
		if a.Helper {
			ref.Helpers++
		} else {
			root = a
		}
		if a.Stale {
			continue
		}
		switch {
		case a.Status == "failed":
			alert = "failed"
		case a.Status == "blocked" && alert == "":
			alert = "need-input"
		}
	}
	ref.ID, ref.Terminal = displayToken(root.ID), root.Terminal
	ref.Helper = root.Helper
	ref.Stale = m.Stale || root.Stale || len(group)-ref.Helpers > 1
	if !m.validTerminal(root.Terminal) {
		ref.Terminal, ref.Stale = "unknown", true
	}
	// Retain the label across an outage for identity comparison. Stale
	// rows are still excluded from card matching and Desktop focus.
	if !root.Helper && coreDigest.MatchString(root.RepoKey) {
		ref.RepoKey = root.RepoKey
	}
	status := "unknown"
	if !ref.Stale {
		switch {
		case alert != "":
			status = alert
		case root.Status == "working":
			status = "running"
		case root.Status == "idle" || root.Status == "done":
			status = root.Status
		}
	}
	return WindowState{Core: ref, WindowName: displayToken(root.Name), Agent: displayToken(root.Agent), Status: status}, !root.Helper
}
