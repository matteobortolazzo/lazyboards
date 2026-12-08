package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Agent response recorded from Herdr v0.9.5 after pane report-agent and pane report-metadata.
const recordedAgent = `{"id":"cli:agent:list","result":{"agents":[{"agent":"pi","agent_status":"blocked","cwd":"/tmp/lazy-read-env.i68z4p","focused":true,"foreground_cwd":"/tmp/lazy-read-env.i68z4p","pane_id":"w1:p1","revision":0,"state_change_seq":1,"tab_id":"w1:t1","terminal_id":"term_6621fa5aa3b931","title":"42-refine","workspace_id":"w1"}],"type":"agent_list"}}`

func TestWorkspaceAgents(t *testing.T) {
	snapshot, err := decodeAgents([]byte(recordedAgent), "w1")
	if err != nil || len(snapshot.Windows) != 1 {
		t.Fatalf("workspace agent = %+v, %v", snapshot, err)
	}
	w := snapshot.Windows[0]
	if w.HerdrPaneID != "w1:p1" || w.WindowName != "42-refine" || w.Agent != "pi" || w.Status != "need-input" {
		t.Fatalf("agent = %+v", w)
	}
	for _, other := range []string{"w2", ""} {
		snapshot, err := decodeAgents([]byte(recordedAgent), other)
		if err == nil && len(snapshot.Windows) != 0 {
			t.Errorf("workspace %q leaked %+v", other, snapshot.Windows)
		}
	}
}

func TestAgentListResponses(t *testing.T) {
	for _, raw := range []string{`{}`, `{"error":{"code":"server_unavailable"}}`, `{"result":{"type":"agent_list"}}`, `{"result":{"agents":[]}}`, `[]`} {
		if _, err := decodeAgents([]byte(raw), "w1"); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	if s, err := decodeAgents([]byte(`{"result":{"type":"agent_list","agents":[]}}`), "w1"); err != nil || len(s.Windows) != 0 {
		t.Errorf("empty list = %+v, %v", s, err)
	}
}

func TestStatusesAndUnnamedAgents(t *testing.T) {
	for status, want := range map[string]string{"idle": "idle", "working": "running", "blocked": "need-input", "done": "done", "unknown": "unknown", "future": "unknown"} {
		raw := `{"result":{"type":"agent_list","agents":[{"workspace_id":"w1","pane_id":"w1:p1","agent":"pi","agent_status":"` + status + `"}]}}`
		s, err := decodeAgents([]byte(raw), "w1")
		if err != nil || len(s.Windows) != 1 || s.Windows[0].WindowName != "pi" || s.Windows[0].Status != want {
			t.Errorf("%s = %+v, %v", status, s, err)
		}
	}
}

func TestCloseCancelsPendingPoll(t *testing.T) {
	t.Setenv("HERDR_WORKSPACE_ID", "w1")
	w := NewWatcher().(*watcher)
	w.next = time.Now().Add(time.Hour)
	done := make(chan error, 1)
	go func() { _, err := w.ReadNext(); done <- err }()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("read returned %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("pending poll did not end")
	}
}

func TestAgentRepoUsesForegroundCheckout(t *testing.T) {
	root := t.TempDir()
	write := func(path, contents string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	shellRepo := filepath.Join(root, "shell")
	otherRepo := filepath.Join(root, "other")
	linked := filepath.Join(root, "worktree")
	linkedNested := filepath.Join(linked, "cmd")
	write(filepath.Join(shellRepo, ".git", "config"), "[remote \"origin\"]\nurl = git@github.com:org/shell.git\n")
	write(filepath.Join(otherRepo, ".git", "config"), "[remote \"origin\"]\nurl = https://github.com/org/other.git\n")
	worktreeDir := filepath.Join(otherRepo, ".git", "worktrees", "topic")
	write(filepath.Join(worktreeDir, "commondir"), "../..")
	write(filepath.Join(linked, ".git"), "gitdir: "+worktreeDir)
	if err := os.MkdirAll(linkedNested, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ foreground, want string }{
		{linkedNested, "org/other"}, {otherRepo, "org/other"}, {"", "org/shell"}, {root, ""}, {filepath.Join(shellRepo, "removed"), ""}, {"relative", ""},
	} {
		row := map[string]string{"title": "42-test", "workspace_id": "w1", "pane_id": "w1:p1", "cwd": shellRepo, "foreground_cwd": tc.foreground}
		data, err := json.Marshal(map[string]any{"result": map[string]any{"type": "agent_list", "agents": []any{row}}})
		if err != nil {
			t.Fatal(err)
		}
		s, err := decodeAgents(data, "w1")
		if err != nil || len(s.Windows) != 1 || s.Windows[0].HerdrRepo != tc.want {
			t.Errorf("%q: snapshot %+v, %v; want agent in %q", tc.foreground, s, err, tc.want)
		}
	}
}
