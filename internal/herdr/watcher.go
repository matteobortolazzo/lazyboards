// Package herdr reads the agents in the Herdr workspace hosting lazyboards.
package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/matteobortolazzo/lazyboards/internal/cenciwatch"
	gitdetect "github.com/matteobortolazzo/lazyboards/internal/git"
)

// Executable selects the hosting Herdr installation, including installations
// launched by absolute path with no herdr executable on PATH.
func Executable() string {
	if path := os.Getenv("HERDR_BIN_PATH"); filepath.IsAbs(path) {
		return path
	}
	return "herdr"
}

type watcher struct {
	ctx       context.Context
	cancel    context.CancelFunc
	workspace string
	mu        sync.Mutex
	next      time.Time
}

// NewWatcher creates a cancellable poller scoped to the launching pane's workspace.
func NewWatcher() cenciwatch.Watcher {
	ctx, cancel := context.WithCancel(context.Background())
	return &watcher{ctx: ctx, cancel: cancel, workspace: os.Getenv("HERDR_WORKSPACE_ID")}
}

func (w *watcher) Close() error {
	w.cancel()
	return nil
}

func (w *watcher) ReadNext() (*cenciwatch.StateSnapshot, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if delay := time.Until(w.next); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-w.ctx.Done():
			return nil, w.ctx.Err()
		}
	}
	defer func() { w.next = time.Now().Add(2 * time.Second) }()
	if w.workspace == "" {
		return nil, errors.New("missing HERDR_WORKSPACE_ID")
	}
	ctx, cancel := context.WithTimeout(w.ctx, 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, Executable(), "agent", "list").Output()
	if err != nil {
		return nil, err
	}
	return decodeAgents(output, w.workspace)
}

func decodeAgents(output []byte, workspace string) (*cenciwatch.StateSnapshot, error) {
	var response struct {
		Result struct {
			Type   string `json:"type"`
			Agents []struct {
				CWD           string `json:"cwd"`
				ForegroundCWD string `json:"foreground_cwd"`
				Name          string `json:"name"`
				Agent         string `json:"agent"`
				Title         string `json:"title"`
				Status        string `json:"agent_status"`
				Workspace     string `json:"workspace_id"`
				Pane          string `json:"pane_id"`
			} `json:"agents"`
		} `json:"result"`
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return nil, err
	}
	if response.Result.Type != "agent_list" || response.Result.Agents == nil {
		return nil, errors.New("invalid Herdr agent list response")
	}
	snapshot := &cenciwatch.StateSnapshot{}
	repoByDir := make(map[string]string)
	for _, a := range response.Result.Agents {
		if a.Workspace == "" || a.Workspace != workspace || a.Pane == "" {
			continue
		}
		name := a.Title
		if name == "" {
			name = a.Name
		}
		if name == "" {
			name = a.Agent
		}
		if name == "" {
			name = a.Pane
		}
		status := "unknown"
		switch a.Status {
		case "working":
			status = "running"
		case "blocked":
			status = "need-input"
		case "idle", "done":
			status = a.Status
		}
		dir := a.ForegroundCWD
		if dir == "" {
			dir = a.CWD
		}
		repo, cached := repoByDir[dir]
		if !cached {
			repo = checkoutRepository(dir)
			repoByDir[dir] = repo
		}
		snapshot.Windows = append(snapshot.Windows, cenciwatch.WindowState{
			WindowName: name, Agent: a.Agent, Status: status,
			HerdrPaneID: a.Pane, HerdrRepo: repo,
		})
	}
	return snapshot, nil
}

// checkoutRepository reads the nearest checkout, including linked worktrees.
// An inner checkout with no GitHub origin must never join its parent's cards.
func checkoutRepository(dir string) string {
	if !filepath.IsAbs(dir) {
		return ""
	}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return ""
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return ""
	}
	for {
		gitPath := filepath.Join(dir, ".git")
		_, err := os.Lstat(gitPath)
		if err == nil {
			config := gitdetect.ResolveConfigPath(gitPath)
			if info, err := os.Stat(config); err == nil && info.Mode().IsRegular() {
				remote := gitdetect.DetectRemote(config)
				if remote.Provider == "github" {
					return remote.Repo
				}
			}
			return ""
		}
		parent := filepath.Dir(dir)
		if !os.IsNotExist(err) || parent == dir {
			return ""
		}
		dir = parent
	}
}
