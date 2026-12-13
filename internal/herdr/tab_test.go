package herdr

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Tab create response shape from the Herdr v0.9.5 CLI reference:
// `.result.tab.tab_id` and `.result.root_pane.pane_id`.
const tabCreated = `{"id":"cli:tab:create","result":{"type":"tab_created","tab":{"tab_id":"w1:t2","workspace_id":"w1"},"root_pane":{"pane_id":"w1:p4","tab_id":"w1:t2"}}}`

// fakeHerdr installs a recording Herdr stub as HERDR_BIN_PATH. Each
// invocation appends its arguments, one per line, then a "--" separator, to
// the returned log file. `tab create` prints createOutput and exits with
// createExit; `pane run` exits with runExit.
func fakeHerdr(t *testing.T, createOutput string, createExit, runExit int) string {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("needs sh")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	out := filepath.Join(dir, "create.json")
	if err := os.WriteFile(out, []byte(createOutput), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"for a in \"$@\"; do printf '%s\\n' \"$a\" >> '" + log + "'; done\n" +
		"printf -- '--\\n' >> '" + log + "'\n" +
		"if [ \"$1\" = tab ]; then cat '" + out + "'; exit " + strconv.Itoa(createExit) + "; fi\n" +
		"echo 'pane gone' >&2; exit " + strconv.Itoa(runExit) + "\n"
	bin := filepath.Join(dir, "herdr")
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_BIN_PATH", bin)
	return log
}

// calls splits the recorded log into one argv per invocation.
func calls(t *testing.T, log string) [][]string {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil {
		return nil
	}
	var out [][]string
	var cur []string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if line == "--" {
			out = append(out, cur)
			cur = nil
			continue
		}
		cur = append(cur, line)
	}
	return out
}

func TestOpenTab_CreatesTabAndRunsCommand(t *testing.T) {
	log := fakeHerdr(t, tabCreated, 0, 0)
	hostile := "card '42'; rm -rf ~ $(id)"

	if err := OpenTab(context.Background(), "w1", hostile, "/srv/my app", "go run .", false); err != nil {
		t.Fatalf("OpenTab: %v", err)
	}

	got := calls(t, log)
	if len(got) != 2 {
		t.Fatalf("calls = %q, want tab create then pane run", got)
	}
	wantCreate := []string{"tab", "create", "--workspace", "w1", "--label", hostile, "--cwd", "/srv/my app", "--no-focus", "--env", CommandEnv + "=go run ."}
	if strings.Join(got[0], "\x00") != strings.Join(wantCreate, "\x00") {
		t.Errorf("tab create argv = %q, want %q", got[0], wantCreate)
	}
	wantRun := []string{"pane", "run", "w1:p4", runLine}
	if strings.Join(got[1], "\x00") != strings.Join(wantRun, "\x00") {
		t.Errorf("pane run argv = %q, want %q", got[1], wantRun)
	}
}

// The text typed into the new shell never contains the command itself, so
// no provider data reaches the interactive shell's parser.
func TestOpenTab_TypedLineCarriesNoCommandText(t *testing.T) {
	if strings.Contains(runLine, "go run") || !strings.Contains(runLine, CommandEnv) {
		t.Fatalf("runLine %q must reference %s and nothing else", runLine, CommandEnv)
	}
	if err := exec.Command("sh", "-c", runLine).Run(); err != nil {
		t.Fatalf("runLine with the variable unset must be a no-op: %v", err)
	}
	cmd := exec.Command("sh", "-c", runLine)
	cmd.Env = append(os.Environ(), CommandEnv+"=printf '%s' \"$0\"")
	out, err := cmd.Output()
	if err != nil || string(out) != "sh" {
		t.Fatalf("runLine ran %q, %v; want the variable executed by sh", out, err)
	}
}

func TestOpenTab_FocusAndOptionalArgs(t *testing.T) {
	log := fakeHerdr(t, tabCreated, 0, 0)

	if err := OpenTab(context.Background(), "", "shell", "", "", true); err != nil {
		t.Fatalf("OpenTab: %v", err)
	}

	got := calls(t, log)
	if len(got) != 1 {
		t.Fatalf("calls = %q, want only tab create for an empty command", got)
	}
	want := []string{"tab", "create", "--label", "shell", "--focus"}
	if strings.Join(got[0], "\x00") != strings.Join(want, "\x00") {
		t.Errorf("tab create argv = %q, want %q", got[0], want)
	}
}

func TestOpenTab_Errors(t *testing.T) {
	tests := []struct {
		name      string
		output    string
		create    int
		run       int
		wantCalls int
		wantErr   string
	}{
		{name: "create fails", output: "no server", create: 1, wantCalls: 1, wantErr: "no server"},
		{name: "malformed response", output: `{"result":{}}`, wantCalls: 1, wantErr: "no root pane"},
		{name: "not json", output: `oops`, wantCalls: 1, wantErr: "invalid Herdr tab response"},
		{name: "run fails", output: tabCreated, run: 1, wantCalls: 2, wantErr: "pane gone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := fakeHerdr(t, tt.output, tt.create, tt.run)
			err := OpenTab(context.Background(), "w1", "x", "", "true", false)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want one mentioning %q", err, tt.wantErr)
			}
			if got := calls(t, log); len(got) != tt.wantCalls {
				t.Errorf("calls = %q, want %d", got, tt.wantCalls)
			}
		})
	}
}
