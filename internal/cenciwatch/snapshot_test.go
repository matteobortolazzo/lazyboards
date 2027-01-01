package cenciwatch

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDisplayWindowsRetainedOutcomes(t *testing.T) {
	const wire = `{"windows":[
		{"window_name":"closed","owned":"herdr","herdr_finished":true,"status":"done"},
		{"window_name":"older","owned":"herdr","status":"done"},
		{"window_name":"failure","owned":"herdr","herdr_finished":true,"status":"failed"},
		{"window_name":"interrupted","owned":"herdr","herdr_finished":true,"status":"stopped"},
		{"window_name":"unowned","herdr_finished":true,"status":"done"}
	]}`
	var s StateSnapshot
	if err := json.Unmarshal([]byte(wire), &s); err != nil {
		t.Fatal(err)
	}
	for _, view := range []*HerdrView{nil, {Truncated: true}} {
		s.Herdr = view
		got := s.DisplayWindows()
		if !reflect.DeepEqual(got, s.Windows[1:]) {
			t.Errorf("view %+v: want only the closed completion hidden, got %+v", view, got)
		}
	}
}

func TestDisplayWindowsMixedCoreSnapshot(t *testing.T) {
	// Cenci watch/pkg/watch/herdr_test.go wire format, with the same terminal
	// number on two machines and a helper reported before its parent.
	const snapshot = `{"windows":[
		{"agent":"claude","status":"need-input","herdr_terminal":"t3"},
		{"agent":"codex","status":"running","session":"work","window_index":"1","window_name":"7-test"}
	],"summary":{"total":2},"herdr":{"machines":[
		{"name":"local","local":true,"state":"connected","agents":[
			{"id":"a","terminal":"t3","agent":"claude-code","name":"7-refine","status":"working"}
		]},
		{"name":"box","state":"connected","agents":[
			{"id":"b","terminal":"box/t3","agent":"codex","name":"helper","status":"blocked","helper":true},
			{"id":"c","terminal":"box/t3","agent":"codex","name":"42-refine","status":"idle","repo_key":"abcdef0123456789abcdef0123456789"}
		]}
	]}}`
	var s StateSnapshot
	if err := json.Unmarshal([]byte(snapshot), &s); err != nil {
		t.Fatal(err)
	}
	want := []WindowState{
		{Session: "work", WindowIndex: "1", WindowName: "7-test", Agent: "codex", Status: "running"},
		{WindowName: "7-refine", Agent: "claude-code", Status: "need-input", Core: &CoreRef{ID: "a", Terminal: "t3", Machine: "local", Local: true}},
		{WindowName: "42-refine", Agent: "codex", Status: "need-input", Core: &CoreRef{ID: "c", Terminal: "box/t3", Machine: "box", Helpers: 1, RepoKey: "abcdef0123456789abcdef0123456789"}},
	}
	if got := s.DisplayWindows(); !reflect.DeepEqual(got, want) {
		t.Fatalf("display rows = %+v, want %+v", got, want)
	}
	if len(s.Windows) != 2 || s.Summary.Total != 2 || s.Windows[0].HerdrTerminal != "t3" || s.Herdr.Machines[0].Agents[0].Status != "working" {
		t.Fatalf("display modified daemon state: %+v", s)
	}
}

func TestDisplayWindowsHookScope(t *testing.T) {
	hook := WindowState{Agent: "codex", HerdrTerminal: "t3", Status: "running"}
	for _, tt := range []struct {
		name string
		edit func(*WindowState, *HerdrMachine)
	}{
		{"different agent", func(w *WindowState, _ *HerdrMachine) { w.Agent = "claude" }},
		{"tmux", func(w *WindowState, _ *HerdrMachine) { w.Session = "work" }},
		{"pane", func(w *WindowState, _ *HerdrMachine) { w.PaneID = "%7" }},
		{"unproven", func(w *WindowState, _ *HerdrMachine) { w.Association = "unproven" }},
		{"helper only", func(_ *WindowState, m *HerdrMachine) { m.Agents[0].Helper = true }},
		{"remote", func(_ *WindowState, m *HerdrMachine) { m.Local, m.Name, m.Agents[0].Terminal = false, "box", "box/t3" }},
	} {
		s := coreSnapshot("idle", hook)
		tt.edit(&s.Windows[0], &s.Herdr.Machines[0])
		if got := s.DisplayWindows(); len(got) != 2 || got[0] != s.Windows[0] {
			t.Errorf("%s suppressed the local window: %+v", tt.name, got)
		}
	}
	s := coreSnapshot("idle", hook, hook)
	if got := s.DisplayWindows(); len(got) != 3 || got[2].Status != "idle" {
		t.Errorf("shared hook hint was treated as unique: %+v", got)
	}
	s.Herdr = nil
	if !reflect.DeepEqual(s.DisplayWindows(), s.Windows) {
		t.Fatal("legacy snapshot changed")
	}
}

func coreSnapshot(status string, windows ...WindowState) StateSnapshot {
	a := HerdrAgent{ID: "a", Terminal: "t3", Agent: "codex", Name: "42-refine", Status: status}
	m := HerdrMachine{Name: "local", State: "connected", Local: true, Agents: []HerdrAgent{a}}
	return StateSnapshot{Windows: windows, Herdr: &HerdrView{Machines: []HerdrMachine{m}}}
}

func TestDisplayWindowsStatus(t *testing.T) {
	for _, tt := range []struct{ root, helper, hook, want string }{
		{"working", "", "done", "running"}, {"idle", "", "running", "running"},
		{"idle", "", "done", "done"}, {"unknown", "", "stopped", "stopped"},
		{"done", "", "running", "done"}, {"blocked", "", "done", "need-input"},
		{"failed", "", "need-input", "failed"}, {"future", "", "idle", "unknown"},
		{"working", "idle", "idle", "running"}, {"blocked", "failed", "idle", "failed"},
	} {
		s := coreSnapshot(tt.root, WindowState{Agent: "codex", HerdrTerminal: "t3", Status: tt.hook})
		if tt.helper != "" {
			m := &s.Herdr.Machines[0]
			m.Agents = append(m.Agents, HerdrAgent{ID: "b", Terminal: "t3", Helper: true, Status: tt.helper})
		}
		if got := s.DisplayWindows(); len(got) != 1 || got[0].Status != tt.want {
			t.Errorf("%+v: got %+v", tt, got)
		}
	}
}

func TestDisplayWindowsStaleOrInvalid(t *testing.T) {
	hook := WindowState{Agent: "codex", HerdrTerminal: "t3", Status: "running"}
	for scope, change := range map[string]func(*HerdrView, *HerdrMachine){
		"view":           func(h *HerdrView, _ *HerdrMachine) { h.Stale = true },
		"machine":        func(_ *HerdrView, m *HerdrMachine) { m.Stale = true },
		"disconnected":   func(_ *HerdrView, m *HerdrMachine) { m.State = "unreachable" },
		"agent":          func(_ *HerdrView, m *HerdrMachine) { m.Agents[0].Stale = true },
		"local mismatch": func(_ *HerdrView, m *HerdrMachine) { m.Name = "box" },
		"multiple roots": func(_ *HerdrView, m *HerdrMachine) { m.Agents = append(m.Agents, m.Agents[0]) },
	} {
		s := coreSnapshot("blocked", hook)
		change(s.Herdr, &s.Herdr.Machines[0])
		if got := s.DisplayWindows(); len(got) != 2 || got[0] != hook || got[1].Status != "unknown" || !got[1].Core.Stale {
			t.Errorf("%s stale data treated as current: %+v", scope, got)
		}
	}
	for _, tc := range []struct{ name, address string }{
		{"local", "box/t3"}, {"bad\nname", "unknown/t3"}, {"--peer", "--peer/t3"},
		{"t999999999999999", "t999999999999999/t3"}, {"local", "token"}, {"box", "box/t6kf3jk6"},
	} {
		s := coreSnapshot("working")
		m := &s.Herdr.Machines[0]
		m.Local, m.Name, m.Agents[0].Terminal, m.Agents[0].Name = tc.name == "local", tc.name, tc.address, "42-\nforged"
		if w := s.DisplayWindows()[0]; !w.Core.Stale || w.Core.Terminal != "unknown" || w.WindowName != "unknown" {
			t.Errorf("untrusted locator reached display: %+v", w)
		}
	}
	s := coreSnapshot("idle")
	s.Herdr.Machines[0].Agents[0].Terminal = "t6kf3jk5"
	if w := s.DisplayWindows()[0]; w.Status != "idle" || w.Core.Terminal != "t6kf3jk5" {
		t.Errorf("highest valid terminal lost: %+v", w)
	}
}

func TestDisplayWindowsNeverTreatsWireCoreAsUIReference(t *testing.T) {
	var s StateSnapshot
	if err := json.Unmarshal([]byte(`{"windows":[{"core":{"Terminal":"t3"}}],"herdr":{}}`), &s); err != nil {
		t.Fatal(err)
	}
	if got := s.DisplayWindows(); len(got) != 1 || got[0].Core != nil {
		t.Errorf("wire window acquired a Core locator: %+v", got)
	}
}

// TestStateSnapshot_DecodesDispatchFromDaemonWireFormat decodes a real
// daemon-format NDJSON line carrying a "dispatch" object (per cenci's
// authoritative producer, watch/pkg/watch/snapshot.go) and asserts every
// field decodes via its exact wire tag. Per the #316/#317 lesson (cross-service
// tokens must be pinned to the producer's real wire sample, not a doc comment
// or a hand-built struct literal), this test starts from a raw NDJSON string
// rather than constructing a DispatchState value directly.
func TestStateSnapshot_DecodesDispatchFromDaemonWireFormat(t *testing.T) {
	const wireLine = `{"timestamp":"2026-07-14T10:09:50Z","windows":[],"summary":{"total":0},"dispatch":{"enabled":true,"daemon_running":true,"interval":"5m","pass_running":false,"last_run_at":"2026-07-14T10:09:50Z","last_dispatched":0,"last_skipped":8}}`

	var snap StateSnapshot
	if err := json.Unmarshal([]byte(wireLine), &snap); err != nil {
		t.Fatalf("failed to decode daemon wire line: %v", err)
	}

	if snap.Dispatch == nil {
		t.Fatalf("Dispatch = nil, want a decoded DispatchState from the wire's \"dispatch\" object")
	}
	if !snap.Dispatch.Enabled {
		t.Errorf("Dispatch.Enabled = false, want true")
	}
	if !snap.Dispatch.DaemonRunning {
		t.Errorf("Dispatch.DaemonRunning = false, want true")
	}
	if snap.Dispatch.Interval != "5m" {
		t.Errorf("Dispatch.Interval = %q, want %q", snap.Dispatch.Interval, "5m")
	}
	if snap.Dispatch.PassRunning {
		t.Errorf("Dispatch.PassRunning = true, want false")
	}
	if snap.Dispatch.LastRunAt != "2026-07-14T10:09:50Z" {
		t.Errorf("Dispatch.LastRunAt = %q, want %q", snap.Dispatch.LastRunAt, "2026-07-14T10:09:50Z")
	}
	if snap.Dispatch.LastDispatched != 0 {
		t.Errorf("Dispatch.LastDispatched = %d, want 0", snap.Dispatch.LastDispatched)
	}
	if snap.Dispatch.LastSkipped != 8 {
		t.Errorf("Dispatch.LastSkipped = %d, want 8", snap.Dispatch.LastSkipped)
	}
	if snap.Dispatch.LastError != "" {
		t.Errorf("Dispatch.LastError = %q, want empty (omitted from the wire sample)", snap.Dispatch.LastError)
	}
}

// TestStateSnapshot_DecodesDispatchLastError pins the last_error field's wire
// tag specifically, since it drives the status-bar segment's distinct (red)
// styling.
func TestStateSnapshot_DecodesDispatchLastError(t *testing.T) {
	const wireLine = `{"timestamp":"2026-07-14T10:09:50Z","windows":[],"summary":{"total":0},"dispatch":{"enabled":true,"daemon_running":true,"pass_running":false,"last_dispatched":3,"last_skipped":1,"last_error":"exit status 1: git push rejected"}}`

	var snap StateSnapshot
	if err := json.Unmarshal([]byte(wireLine), &snap); err != nil {
		t.Fatalf("failed to decode daemon wire line: %v", err)
	}

	if snap.Dispatch == nil {
		t.Fatalf("Dispatch = nil, want a decoded DispatchState")
	}
	if snap.Dispatch.LastError != "exit status 1: git push rejected" {
		t.Errorf("Dispatch.LastError = %q, want %q", snap.Dispatch.LastError, "exit status 1: git push rejected")
	}
}

// TestStateSnapshot_NoDispatchKey_DispatchIsNil guards the pre-#219 daemon
// compatibility case: a snapshot with no "dispatch" key at all (an older
// daemon that predates the dispatch loop feature) must decode with
// Dispatch == nil, so the status-bar segment stays hidden rather than
// rendering a zero-valued (falsely "disabled") segment.
func TestStateSnapshot_NoDispatchKey_DispatchIsNil(t *testing.T) {
	const wireLine = `{"timestamp":"2026-07-14T10:09:50Z","windows":[],"summary":{"total":0}}`

	var snap StateSnapshot
	if err := json.Unmarshal([]byte(wireLine), &snap); err != nil {
		t.Fatalf("failed to decode daemon wire line: %v", err)
	}

	if snap.Dispatch != nil {
		t.Errorf("Dispatch = %+v, want nil when the wire line omits the \"dispatch\" key (pre-#219 daemon)", snap.Dispatch)
	}
}
