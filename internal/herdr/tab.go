package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// CommandEnv carries a window action's command into the new tab's shell.
const CommandEnv = "LAZYBOARDS_WINDOW_COMMAND"

// runLine is the only text typed into the new tab. The command itself
// travels through CommandEnv, so no provider data (card titles, branch
// names) ever reaches the interactive shell's parser, whatever shell the
// user runs. exec replaces that shell, so the tab closes when the command
// exits, like a tmux window opened with a command.
const runLine = `exec sh -c "$` + CommandEnv + `"`

// commandTimeout bounds each Herdr CLI call.
const commandTimeout = 5 * time.Second

// Workspace returns the workspace of the pane hosting lazyboards.
func Workspace() string {
	return os.Getenv("HERDR_WORKSPACE_ID")
}

// OpenTab backs the `window:` action field inside Herdr: it opens a tab
// labelled name in workspace (the active one when empty), starting in cwd
// when set, and runs command in it. An empty command leaves the tab on the
// user's shell. The tab is created in the background unless focus is set.
// Every value is passed to Herdr as its own argument, never through a shell.
func OpenTab(ctx context.Context, workspace, name, cwd, command string, focus bool) error {
	args := []string{"tab", "create"}
	if workspace != "" {
		args = append(args, "--workspace", workspace)
	}
	args = append(args, "--label", name)
	if cwd != "" {
		args = append(args, "--cwd", cwd)
	}
	if focus {
		args = append(args, "--focus")
	} else {
		args = append(args, "--no-focus")
	}
	if command != "" {
		args = append(args, "--env", CommandEnv+"="+command)
	}
	output, err := run(ctx, args...)
	if err != nil {
		return err
	}
	if command == "" {
		return nil
	}
	var response struct {
		Result struct {
			RootPane struct {
				PaneID string `json:"pane_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return fmt.Errorf("invalid Herdr tab response: %w", err)
	}
	pane := response.Result.RootPane.PaneID
	if pane == "" {
		return errors.New("Herdr tab response has no root pane")
	}
	_, err = run(ctx, "pane", "run", pane, runLine)
	return err
}

// run invokes the Herdr CLI with a timeout, returning stdout. A failure
// carries Herdr's stderr (or stdout) so the status bar can show the cause.
func run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, Executable(), args...)
	cmd.WaitDelay = time.Second
	var stderr strings.Builder
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, errors.New("Herdr timed out")
	}
	if err != nil {
		text := strings.TrimSpace(stderr.String())
		if text == "" {
			text = strings.TrimSpace(string(output))
		}
		if text == "" {
			text = err.Error()
		}
		return nil, errors.New(text)
	}
	return output, nil
}
