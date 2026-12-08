package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectRemote(t *testing.T) {
	tests := []struct {
		name             string
		configContent    string
		skipFile         bool // when true, pass a nonexistent path instead of writing a file
		expectedProvider string
		expectedRepo     string
	}{
		{
			name:             "GitHub_HTTPS",
			configContent:    "[remote \"origin\"]\n\turl = https://github.com/owner/repo.git",
			expectedProvider: "github",
			expectedRepo:     "owner/repo",
		},
		{
			name:             "GitHub_HTTPS_NoGitSuffix",
			configContent:    "[remote \"origin\"]\n\turl = https://github.com/owner/repo",
			expectedProvider: "github",
			expectedRepo:     "owner/repo",
		},
		{
			name:             "GitHub_SSH",
			configContent:    "[remote \"origin\"]\n\turl = git@github.com:owner/repo.git",
			expectedProvider: "github",
			expectedRepo:     "owner/repo",
		},
		{
			name:             "GitHub_SSH_NoGitSuffix",
			configContent:    "[remote \"origin\"]\n\turl = git@github.com:owner/repo",
			expectedProvider: "github",
			expectedRepo:     "owner/repo",
		},
		{
			name:             "AzureDevOps_HTTPS",
			configContent:    "[remote \"origin\"]\n\turl = https://dev.azure.com/org/project/_git/repo",
			expectedProvider: "azure-devops",
			expectedRepo:     "org/project/repo",
		},
		{
			name:             "AzureDevOps_OldHTTPS",
			configContent:    "[remote \"origin\"]\n\turl = https://myorg.visualstudio.com/project/_git/repo",
			expectedProvider: "azure-devops",
			expectedRepo:     "myorg/project/repo",
		},
		{
			name:             "AzureDevOps_SSH",
			configContent:    "[remote \"origin\"]\n\turl = git@ssh.dev.azure.com:v3/org/project/repo",
			expectedProvider: "azure-devops",
			expectedRepo:     "org/project/repo",
		},
		{
			name:             "UnrecognizedHost",
			configContent:    "[remote \"origin\"]\n\turl = https://gitlab.com/owner/repo.git",
			expectedProvider: "",
			expectedRepo:     "",
		},
		{
			name:             "MissingFile",
			skipFile:         true,
			expectedProvider: "",
			expectedRepo:     "",
		},
		{
			name:             "MissingOrigin",
			configContent:    "[remote \"upstream\"]\n\turl = https://github.com/owner/repo.git",
			expectedProvider: "",
			expectedRepo:     "",
		},
		{
			name:             "EmptyFile",
			configContent:    "",
			expectedProvider: "",
			expectedRepo:     "",
		},
		{
			name:             "MalformedURL",
			configContent:    "[remote \"origin\"]\n\turl = not-a-url",
			expectedProvider: "",
			expectedRepo:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var configPath string

			if tt.skipFile {
				// Use a path that does not exist.
				configPath = filepath.Join(t.TempDir(), "nonexistent", "config")
			} else {
				dir := t.TempDir()
				configPath = filepath.Join(dir, "config")
				if err := os.WriteFile(configPath, []byte(tt.configContent), 0644); err != nil {
					t.Fatalf("failed to write test config file: %v", err)
				}
			}

			result := DetectRemote(configPath)

			if result.Provider != tt.expectedProvider {
				t.Errorf("Provider = %q, want %q", result.Provider, tt.expectedProvider)
			}
			if result.Repo != tt.expectedRepo {
				t.Errorf("Repo = %q, want %q", result.Repo, tt.expectedRepo)
			}
		})
	}
}

func TestResolveConfigPath(t *testing.T) {
	t.Run("PlainDirectory", func(t *testing.T) {
		// A normal (non-worktree) repo: ".git" is a directory containing
		// "config" directly.
		gitDir := t.TempDir()

		got := ResolveConfigPath(gitDir)

		want := filepath.Join(gitDir, "config")
		if got != want {
			t.Errorf("ResolveConfigPath() = %q, want %q", got, want)
		}
	})

	t.Run("WorktreeGitdirFileWithCommondir", func(t *testing.T) {
		// A linked worktree (`git worktree add`): the repo root's ".git" is
		// a file pointing at a per-worktree gitdir under the common
		// ".git/worktrees/<name>" directory, and that gitdir's "commondir"
		// file records the relative path back to the shared config.
		repoRoot := t.TempDir()
		commonGitDir := filepath.Join(repoRoot, ".git")
		worktreeGitDir := filepath.Join(commonGitDir, "worktrees", "wt1")
		if err := os.MkdirAll(worktreeGitDir, 0755); err != nil {
			t.Fatalf("failed to create worktree gitdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(worktreeGitDir, "commondir"), []byte("../..\n"), 0644); err != nil {
			t.Fatalf("failed to write commondir file: %v", err)
		}
		gitFile := filepath.Join(repoRoot, ".git-worktree-entry")
		if err := os.WriteFile(gitFile, []byte("gitdir: "+worktreeGitDir+"\n"), 0644); err != nil {
			t.Fatalf("failed to write gitdir pointer file: %v", err)
		}

		got := ResolveConfigPath(gitFile)

		want := filepath.Join(commonGitDir, "config")
		if got != want {
			t.Errorf("ResolveConfigPath() = %q, want %q", got, want)
		}
	})

	t.Run("GitdirFileWithoutCommondir", func(t *testing.T) {
		// A gitdir pointer with no "commondir" file: treat the pointed-at
		// directory itself as the config's home.
		repoRoot := t.TempDir()
		targetGitDir := filepath.Join(repoRoot, "actual-gitdir")
		if err := os.MkdirAll(targetGitDir, 0755); err != nil {
			t.Fatalf("failed to create target gitdir: %v", err)
		}
		gitFile := filepath.Join(repoRoot, ".git-worktree-entry")
		if err := os.WriteFile(gitFile, []byte("gitdir: "+targetGitDir), 0644); err != nil {
			t.Fatalf("failed to write gitdir pointer file: %v", err)
		}

		got := ResolveConfigPath(gitFile)

		want := filepath.Join(targetGitDir, "config")
		if got != want {
			t.Errorf("ResolveConfigPath() = %q, want %q", got, want)
		}
	})

	t.Run("MalformedGitdirFile", func(t *testing.T) {
		repoRoot := t.TempDir()
		gitFile := filepath.Join(repoRoot, ".git-worktree-entry")
		if err := os.WriteFile(gitFile, []byte("not-a-gitdir-pointer"), 0644); err != nil {
			t.Fatalf("failed to write malformed gitdir pointer file: %v", err)
		}

		got := ResolveConfigPath(gitFile)

		if got != "" {
			t.Errorf("ResolveConfigPath() = %q, want empty string", got)
		}
	})

	t.Run("MissingPath", func(t *testing.T) {
		got := ResolveConfigPath(filepath.Join(t.TempDir(), "nonexistent"))

		if got != "" {
			t.Errorf("ResolveConfigPath() = %q, want empty string", got)
		}
	})
}

func TestCommonDir(t *testing.T) {
	t.Run("PlainDirectory", func(t *testing.T) {
		// A normal (non-worktree) repo: ".git" is a directory, and is
		// itself the common dir.
		gitDir := t.TempDir()

		got, ok := CommonDir(gitDir)

		if !ok {
			t.Fatalf("CommonDir() ok = false, want true")
		}
		if got != gitDir {
			t.Errorf("CommonDir() = %q, want %q", got, gitDir)
		}
	})

	t.Run("LinkedWorktree_ResolvesSharedDir", func(t *testing.T) {
		// A linked worktree (`git worktree add`): the repo root's ".git" is
		// a file pointing at a per-worktree gitdir under the common
		// ".git/worktrees/<name>" directory, and that gitdir's "commondir"
		// file records the relative path back to the shared config.
		repoRoot := t.TempDir()
		commonGitDir := filepath.Join(repoRoot, ".git")
		worktreeGitDir := filepath.Join(commonGitDir, "worktrees", "wt1")
		if err := os.MkdirAll(worktreeGitDir, 0755); err != nil {
			t.Fatalf("failed to create worktree gitdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(worktreeGitDir, "commondir"), []byte("../..\n"), 0644); err != nil {
			t.Fatalf("failed to write commondir file: %v", err)
		}
		gitFile := filepath.Join(repoRoot, ".git-worktree-entry")
		if err := os.WriteFile(gitFile, []byte("gitdir: "+worktreeGitDir+"\n"), 0644); err != nil {
			t.Fatalf("failed to write gitdir pointer file: %v", err)
		}

		got, ok := CommonDir(gitFile)

		if !ok {
			t.Fatalf("CommonDir() ok = false, want true")
		}
		if got != commonGitDir {
			t.Errorf("CommonDir() = %q, want %q", got, commonGitDir)
		}
	})

	t.Run("GitdirFileWithoutCommondir", func(t *testing.T) {
		repoRoot := t.TempDir()
		targetGitDir := filepath.Join(repoRoot, "actual-gitdir")
		if err := os.MkdirAll(targetGitDir, 0755); err != nil {
			t.Fatalf("failed to create target gitdir: %v", err)
		}
		gitFile := filepath.Join(repoRoot, ".git-worktree-entry")
		if err := os.WriteFile(gitFile, []byte("gitdir: "+targetGitDir), 0644); err != nil {
			t.Fatalf("failed to write gitdir pointer file: %v", err)
		}

		got, ok := CommonDir(gitFile)

		if !ok {
			t.Fatalf("CommonDir() ok = false, want true")
		}
		if got != targetGitDir {
			t.Errorf("CommonDir() = %q, want %q", got, targetGitDir)
		}
	})

	t.Run("MissingGitPath_ReturnsNotOk", func(t *testing.T) {
		got, ok := CommonDir(filepath.Join(t.TempDir(), "nonexistent"))

		if ok {
			t.Errorf("CommonDir() ok = true, want false (got %q)", got)
		}
		if got != "" {
			t.Errorf("CommonDir() = %q, want empty string", got)
		}
	})

	t.Run("MalformedGitdirPointer_ReturnsNotOk", func(t *testing.T) {
		repoRoot := t.TempDir()
		gitFile := filepath.Join(repoRoot, ".git-worktree-entry")
		if err := os.WriteFile(gitFile, []byte("not-a-gitdir-pointer"), 0644); err != nil {
			t.Fatalf("failed to write malformed gitdir pointer file: %v", err)
		}

		got, ok := CommonDir(gitFile)

		if ok {
			t.Errorf("CommonDir() ok = true, want false (got %q)", got)
		}
		if got != "" {
			t.Errorf("CommonDir() = %q, want empty string", got)
		}
	})
}

func TestCommonDirAbs(t *testing.T) {
	t.Run("SameAcrossMainAndWorktree", func(t *testing.T) {
		// The main repo's ".git" directory call (relative-style, mirroring
		// how the app calls CommonDir(".git") from a cwd assumed to be the
		// repo root) and a linked worktree's ".git" file call must converge
		// on the identical absolute identity for the same physical repo.
		repoRoot := t.TempDir()
		commonGitDir := filepath.Join(repoRoot, ".git")
		if err := os.MkdirAll(commonGitDir, 0755); err != nil {
			t.Fatalf("failed to create common gitdir: %v", err)
		}
		worktreeGitDir := filepath.Join(commonGitDir, "worktrees", "wt1")
		if err := os.MkdirAll(worktreeGitDir, 0755); err != nil {
			t.Fatalf("failed to create worktree gitdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(worktreeGitDir, "commondir"), []byte("../..\n"), 0644); err != nil {
			t.Fatalf("failed to write commondir file: %v", err)
		}

		linkedRoot := t.TempDir()
		gitFile := filepath.Join(linkedRoot, ".git")
		if err := os.WriteFile(gitFile, []byte("gitdir: "+worktreeGitDir+"\n"), 0644); err != nil {
			t.Fatalf("failed to write gitdir pointer file: %v", err)
		}

		mainAbs, mainOk := CommonDirAbs(commonGitDir)
		linkedAbs, linkedOk := CommonDirAbs(gitFile)

		if !mainOk || !linkedOk {
			t.Fatalf("CommonDirAbs() ok = (%v, %v), want (true, true)", mainOk, linkedOk)
		}
		if mainAbs != linkedAbs {
			t.Errorf("CommonDirAbs() diverged: main = %q, linked worktree = %q", mainAbs, linkedAbs)
		}
	})

	t.Run("NotOkOnMissingPath", func(t *testing.T) {
		got, ok := CommonDirAbs(filepath.Join(t.TempDir(), "nonexistent"))

		if ok {
			t.Errorf("CommonDirAbs() ok = true, want false (got %q)", got)
		}
		if got != "" {
			t.Errorf("CommonDirAbs() = %q, want empty string", got)
		}
	})
}

func TestResolveConfigPathRelativePointers(t *testing.T) {
	root := t.TempDir()
	worktree := filepath.Join(root, "worktree")
	if err := os.Mkdir(worktree, 0700); err != nil {
		t.Fatal(err)
	}
	gitFile := filepath.Join(worktree, ".git")
	if err := os.WriteFile(gitFile, []byte("gitdir: ../repo/.git/worktrees/topic"), 0600); err != nil {
		t.Fatal(err)
	}
	common := filepath.Join(root, "repo", ".git")
	gitDir := filepath.Join(common, "worktrees", "topic")
	if err := os.MkdirAll(gitDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "commondir"), []byte("../.."), 0600); err != nil {
		t.Fatal(err)
	}
	if got := ResolveConfigPath(gitFile); got != filepath.Join(common, "config") {
		t.Errorf("config = %q", got)
	}
}

func TestCommonDirPointerMetadata(t *testing.T) {
	root := t.TempDir()
	ptr := filepath.Join(root, ".git")
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(ptr, "gitdir: "+root)
	common := filepath.Join(root, "commondir")
	write(common, root)
	if got, ok := CommonDir(ptr); !ok || got != root {
		t.Fatalf("absolute commondir resolved to %q", got)
	}
	for _, value := range []string{"", strings.Repeat("x", 70000)} {
		write(common, value)
		if _, ok := CommonDir(ptr); ok {
			t.Error("accepted invalid commondir")
		}
	}
	if err := os.Remove(common); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(common, 0700); err != nil {
		t.Fatal(err)
	}
	if _, ok := CommonDir(ptr); ok {
		t.Error("treated unreadable commondir as missing")
	}
	write(ptr, "gitdir: "+strings.Repeat("x", 70000))
	if _, ok := CommonDir(ptr); ok {
		t.Error("accepted oversized gitdir")
	}
}
