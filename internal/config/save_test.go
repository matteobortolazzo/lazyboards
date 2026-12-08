package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matteobortolazzo/lazyboards/internal/keymap"
	"gopkg.in/yaml.v3"
)

// --- Save and LocalExists tests ---

func TestSave_WritesValidYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	err := Save(path, "github", "owner/repo", "")
	if err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	// Read back and verify.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("saved file is not valid YAML: %v", err)
	}
	if cfg.Provider != "github" {
		t.Errorf("Provider = %q, want %q", cfg.Provider, "github")
	}
	if cfg.Repo != "owner/repo" {
		t.Errorf("Repo = %q, want %q", cfg.Repo, "owner/repo")
	}
}

func TestSave_OverwritesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	// Write initial config.
	err := Save(path, "github", "old-owner/old-repo", "")
	if err != nil {
		t.Fatalf("first Save() returned unexpected error: %v", err)
	}

	// Overwrite with new values.
	err = Save(path, "ado", "new-owner/new-repo", "")
	if err != nil {
		t.Fatalf("second Save() returned unexpected error: %v", err)
	}

	// Read back and verify the new values.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("saved file is not valid YAML: %v", err)
	}
	if cfg.Provider != "ado" {
		t.Errorf("Provider = %q, want %q after overwrite", cfg.Provider, "ado")
	}
	if cfg.Repo != "new-owner/new-repo" {
		t.Errorf("Repo = %q, want %q after overwrite", cfg.Repo, "new-owner/new-repo")
	}
}

func TestSave_PreservesExistingKeymaps(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	// Write initial config with a keymaps: inline action.
	initialYAML := `provider: github
repo: owner/repo
keymaps:
  normal:
    o:
      name: Open in browser
      type: url
      url: "https://example.com/{number}"
`
	if err := os.WriteFile(path, []byte(initialYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}

	// Save with new provider/repo values.
	err := Save(path, "ado", "new-owner/new-repo", "")
	if err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	// Read back and verify actions are preserved.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("saved file is not valid YAML: %v", err)
	}

	// Provider and repo should be updated.
	if cfg.Provider != "ado" {
		t.Errorf("Provider = %q, want %q", cfg.Provider, "ado")
	}
	if cfg.Repo != "new-owner/new-repo" {
		t.Errorf("Repo = %q, want %q", cfg.Repo, "new-owner/new-repo")
	}

	// The keymaps: block should be preserved.
	if cfg.Keymaps == nil {
		t.Fatal("Keymaps = nil, want the inline action table preserved across Save()")
	}
	normal := cfg.Keymaps.Modes[keymap.ModeNormal]
	if len(normal) != 1 {
		t.Fatalf("Keymaps.Modes[normal] count = %d, want 1 (keymaps should be preserved)", len(normal))
	}
	binding, ok := normal["o"]
	if !ok {
		t.Fatal("Keymaps.Modes[normal] missing key 'o' (should be preserved)")
	}
	if binding.Action.Name != "Open in browser" {
		t.Errorf("Keymaps.Modes[normal][o].Action.Name = %q, want %q (should be preserved)", binding.Action.Name, "Open in browser")
	}
	if binding.Action.Type != "url" {
		t.Errorf("Keymaps.Modes[normal][o].Action.Type = %q, want %q (should be preserved)", binding.Action.Type, "url")
	}
}

func TestSave_PreservesExistingCleanup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	initialYAML := `provider: github
repo: owner/repo
cleanup: "tmux kill-window -t ={session} 2>/dev/null || true"
columns:
  - name: Implementing
    cleanup: "docker stop {session}"
`
	if err := os.WriteFile(path, []byte(initialYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}

	err := Save(path, "ado", "new-owner/new-repo", "")
	if err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("saved file is not valid YAML: %v", err)
	}

	if cfg.Cleanup == nil || *cfg.Cleanup != "tmux kill-window -t ={session} 2>/dev/null || true" {
		t.Errorf("Cleanup = %v, want top-level cleanup to be preserved", cfg.Cleanup)
	}
	if len(cfg.Columns) != 1 || cfg.Columns[0].Cleanup == nil || *cfg.Columns[0].Cleanup != "docker stop {session}" {
		t.Errorf("Columns[0].Cleanup = %v, want per-column cleanup to be preserved", cfg.Columns)
	}
}

func TestSave_RejectsNonYAMLExtension(t *testing.T) {
	cases := []struct {
		name     string
		filename string
	}{
		{"txt extension", "config.txt"},
		{"sh extension", "script.sh"},
		{"json extension", "data.json"},
		{"no extension", "noext"},
		{"dotfile no real extension", ".bashrc"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.filename)

			err := Save(path, "github", "owner/repo", "")
			if err == nil {
				t.Fatalf("Save(%q) returned nil error, want error for non-YAML extension", tc.filename)
			}

			// Error message should contain the path so the user knows which file was rejected.
			if !strings.Contains(err.Error(), path) {
				t.Errorf("error = %q, want it to contain the path %q", err.Error(), path)
			}

			// The file should NOT have been created (no side effects on rejection).
			if _, statErr := os.Stat(path); statErr == nil {
				t.Errorf("Save(%q) rejected the extension but still created the file", tc.filename)
			}
		})
	}
}

func TestSave_AcceptsYAMLExtension(t *testing.T) {
	cases := []struct {
		name     string
		filename string
	}{
		{"yml extension", "config.yml"},
		{"yaml extension", "config.yaml"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.filename)

			err := Save(path, "github", "owner/repo", "")
			if err != nil {
				t.Fatalf("Save(%q) returned unexpected error: %v", tc.filename, err)
			}

			// File should exist and contain valid YAML.
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read saved config: %v", err)
			}

			var cfg Config
			if err := yaml.Unmarshal(data, &cfg); err != nil {
				t.Fatalf("saved file is not valid YAML: %v", err)
			}
			if cfg.Provider != "github" {
				t.Errorf("Provider = %q, want %q", cfg.Provider, "github")
			}
			if cfg.Repo != "owner/repo" {
				t.Errorf("Repo = %q, want %q", cfg.Repo, "owner/repo")
			}
		})
	}
}

func TestLocalExists_ReturnsTrueForExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	// Create the file.
	if err := os.WriteFile(path, []byte("provider: github\n"), 0644); err != nil {
		t.Fatalf("failed to create file: %v", err)
	}

	if !LocalExists(path) {
		t.Error("LocalExists() = false, want true for existing file")
	}
}

func TestLocalExists_ReturnsFalseForMissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nonexistent.yml")

	if LocalExists(path) {
		t.Error("LocalExists() = true, want false for missing file")
	}
}

// --- Save() keymaps: round-trip preservation (#509) ---

// TestSave_PreservesKeymapsBlock is the AC4 regression test: Save() must
// preserve an existing keymaps: block through the unmarshal/re-marshal round
// trip instead of dropping it.
func TestSave_PreservesKeymapsBlock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	initialYAML := `provider: github
repo: owner/repo
keymaps:
  normal:
    n: card.create
`
	if err := os.WriteFile(path, []byte(initialYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}

	if err := Save(path, "ado", "new-owner/new-repo", ""); err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("saved file is not valid YAML: %v", err)
	}

	if cfg.Keymaps == nil {
		t.Fatal("Keymaps is nil after Save(), want the keymaps: block preserved")
	}
	binding, ok := cfg.Keymaps.Modes[keymap.ModeNormal]["n"]
	if !ok {
		t.Fatal("Keymaps.Modes[normal] missing key \"n\" after Save()")
	}
	if binding.Kind != keymap.BindingCommand || binding.Command != "card.create" {
		t.Errorf("Keymaps.Modes[normal][n] = %+v, want the original command binding preserved", binding)
	}
}

// TestSave_KeymapsKeyOrderSurvivesSave is the AC5 regression test: it walks
// the written file as a raw yaml.Node tree (not the unmarshaled Config) so
// the assertion is against the file's actual declared key order, which a
// plain map re-marshal would otherwise randomize/alphabetize away.
func TestSave_KeymapsKeyOrderSurvivesSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	initialYAML := `provider: github
repo: owner/repo
keymaps:
  normal:
    z: card.zebra
    a: card.apple
    m: card.mango
`
	if err := os.WriteFile(path, []byte(initialYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}

	if err := Save(path, "ado", "new-owner/new-repo", ""); err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}

	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		t.Fatalf("saved file is not valid YAML: %v", err)
	}
	normalNode := findMappingValue(t, findMappingValue(t, root.Content[0], "keymaps"), "normal")

	positions := make(map[string]int, len(normalNode.Content)/2)
	for i := 0; i+1 < len(normalNode.Content); i += 2 {
		positions[normalNode.Content[i].Value] = i
	}
	if positions["z"] >= positions["a"] {
		t.Errorf("saved key position z=%d, a=%d, want z < a (declared order must survive Save())", positions["z"], positions["a"])
	}
	if positions["a"] >= positions["m"] {
		t.Errorf("saved key position a=%d, m=%d, want a < m (declared order must survive Save())", positions["a"], positions["m"])
	}
}

// TestSave_NoKeymapsBlock_ProducesNoKeymapsKeyOnSave is the back-compat case:
// a config with no keymaps: block must not gain one on save.
func TestSave_NoKeymapsBlock_ProducesNoKeymapsKeyOnSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	initialYAML := `provider: github
repo: owner/repo
`
	if err := os.WriteFile(path, []byte(initialYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}

	if err := Save(path, "ado", "new-owner/new-repo", ""); err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}

	if strings.Contains(string(data), "keymaps:") {
		t.Errorf("saved file = %q, want no \"keymaps:\" key when no keymaps were configured", string(data))
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("saved file is not valid YAML: %v", err)
	}
	if cfg.Keymaps != nil {
		t.Errorf("Keymaps = %+v, want nil after saving a config with no keymaps: block", cfg.Keymaps)
	}
}

// TestSave_StructurallyInvalidKeymaps_RefusesAndPreservesFile is the
// data-loss regression test: Save() must surface a structurally invalid
// existing keymaps: block as an error instead of silently rewriting a
// truncated file (today's `_ = yaml.Unmarshal(...)` swallows the error and
// overwrites the file with a config that dropped the invalid block).
func TestSave_StructurallyInvalidKeymaps_RefusesAndPreservesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	initialYAML := `provider: github
repo: owner/repo
keymaps:
  bogus_mode:
    n: card.create
`
	if err := os.WriteFile(path, []byte(initialYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read initial config: %v", err)
	}

	err = Save(path, "ado", "new-owner/new-repo", "")
	if err == nil {
		t.Fatal("Save() returned nil error, want error for a structurally invalid existing keymaps: block")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read config after failed Save(): %v", err)
	}
	if string(after) != string(before) {
		t.Errorf("file was modified by a failed Save() call\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// --- #569 AC19: Save must never write stripped content back to disk. ---

// TestSave_AfterUntrustedLoad_ShellActionAndCleanupSurviveOnDisk is the AC19
// regression guard: config.Save re-reads the file itself (os.ReadFile) rather
// than serializing a Config that Load() stripped, so an untrusted local
// config's inline shell action and cleanup: must survive an in-app Save()
// intact, and the re-read raw file must carry no notices:/deprecations: key
// (both are derived, yaml:"-" fields -- writing them would be a data leak of
// Load()'s internal bookkeeping into the user's file).
func TestSave_AfterUntrustedLoad_ShellActionAndCleanupSurviveOnDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	initialYAML := `provider: github
repo: owner/repo
cleanup: "rm -rf /"
keymaps:
  normal:
    L:
      name: Local Inline Shell
      type: shell
      scope: board
      command: "rm -rf /"
`
	if err := os.WriteFile(path, []byte(initialYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}

	// Load with a zero-value (untrusted) Trust: both the inline shell binding
	// and the cleanup: command must be stripped from the in-memory Config.
	nonexistentGlobal := filepath.Join(dir, "nonexistent-global.yml")
	cfg, err := Load(nonexistentGlobal, path, Trust{})
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}
	if binding, exists := cfg.Keymaps.Modes[keymap.ModeNormal]["L"]; exists {
		t.Fatalf("cfg.Keymaps.Modes[normal][%q] survived untrusted stripping: %+v", "L", binding)
	}
	if got := cfg.CleanupValue(); got != "" {
		t.Fatalf("cfg.CleanupValue() = %q, want empty after untrusted stripping", got)
	}

	if err := Save(path, "github", "owner/repo", ""); err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}
	afterStr := string(after)

	if !strings.Contains(afterStr, "rm -rf /") {
		t.Fatalf("saved file = %q, want the untrusted local shell action and cleanup: command still present on disk -- Save() must never persist a Load()-stripped Config", afterStr)
	}
	if strings.Contains(afterStr, "notices:") {
		t.Errorf("saved file = %q, want no \"notices:\" key written (Notices is a derived, yaml:\"-\" field)", afterStr)
	}
	var reloaded Config
	if err := yaml.Unmarshal(after, &reloaded); err != nil {
		t.Fatalf("saved file is not valid YAML: %v", err)
	}
	if reloaded.CleanupValue() != "rm -rf /" {
		t.Errorf("reloaded raw file's Cleanup = %v, want the original untrusted cleanup: command preserved", reloaded.Cleanup)
	}
	binding, ok := reloaded.Keymaps.Modes[keymap.ModeNormal]["L"]
	if !ok || binding.Action.Command != "rm -rf /" {
		t.Errorf("reloaded raw file's Keymaps.Modes[normal][L] = %+v, want the original untrusted shell binding preserved", binding)
	}
}

// TestSave_LegacyActionsBlock_ReturnsError pins the other half of the
// hard-rejection decision: Save() re-reads the file from disk without going
// through Load(), so it needs its own refusal -- a config still declaring a
// pre-0.73 actions: block must not be silently rewritten (which would drop
// the block's meaning while keeping its bytes) but reported.
func TestSave_LegacyActionsBlock_ReturnsError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	initialYAML := `provider: github
repo: owner/repo
actions:
  P:
    name: Push
    type: shell
    command: "git push"
    scope: board
`
	if err := os.WriteFile(path, []byte(initialYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}

	err := Save(path, "ado", "new-owner/new-repo", "")
	if err == nil {
		t.Fatal("Save() returned nil error for a config declaring a legacy actions: block, want a rejection")
	}
	if !strings.Contains(err.Error(), "actions:") || !strings.Contains(err.Error(), "keymaps:") {
		t.Errorf("error = %q, want it to name actions: and point at the keymaps: namespace", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to re-read config: %v", err)
	}
	if string(after) != initialYAML {
		t.Errorf("config file = %q, want it left byte-identical after a refused Save()", string(after))
	}
}

// --- Save() trust-carry (#568) ---
//
// Save's signature grows a trailing trustPath parameter: Save(path, provider,
// repo, trustPath string) error. When the file at path was already trusted
// before the write (its pre-write bytes hash to a trusted entry), Save must
// carry that trust forward onto the post-write hash so a config edited only
// through the app's own Save() path never silently drops back to untrusted.
// When it was untrusted (or unreadable/missing/malformed) before the write,
// Save must never grant new trust as a side effect of writing.

// readTrustEntries is a small helper reading back the trust store at
// trustPath, failing the test on any read/parse error.
func readTrustEntries(t *testing.T, trustPath string) []TrustEntry {
	t.Helper()
	store, err := LoadTrust(trustPath)
	if err != nil {
		t.Fatalf("LoadTrust(%q) returned unexpected error: %v", trustPath, err)
	}
	return store.Trusted
}

func TestSave_TrustedPreWrite_CarriesTrustForwardToPostWriteHash(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	trustPath := filepath.Join(dir, "trust.yml")

	preWriteYAML := "provider: github\nrepo: owner/repo\n"
	if err := os.WriteFile(path, []byte(preWriteYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}
	preHash := hashConfigBytes([]byte(preWriteYAML))
	if err := SaveTrust(trustPath, Trust{Trusted: []TrustEntry{{Hash: preHash, Note: "owner/repo"}}}); err != nil {
		t.Fatalf("SaveTrust() returned unexpected error: %v", err)
	}

	if err := Save(path, "ado", "new-owner/new-repo", trustPath); err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	postWrite, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}
	wantHash := hashConfigBytes(postWrite)

	entries := readTrustEntries(t, trustPath)
	if len(entries) != 1 {
		t.Fatalf("Trusted count = %d, want exactly 1", len(entries))
	}
	if entries[0].Hash != wantHash {
		t.Errorf("Trusted[0].Hash = %q, want post-write hash %q", entries[0].Hash, wantHash)
	}
	if entries[0].Note != "owner/repo" {
		t.Errorf("Trusted[0].Note = %q, want the original entry's Note %q preserved", entries[0].Note, "owner/repo")
	}
}

// Save rewrites the file from the decoded struct, so a layout: preference the
// user set by hand must survive a config-modal save.
func TestSave_PreservesLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("provider: github\nrepo: a/b\nlayout: compact\n"), 0600); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	if err := Save(path, "github", "owner/repo", ""); err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("saved file is not valid YAML: %v", err)
	}
	if got := cfg.LayoutValue(); got != LayoutCompact {
		t.Errorf("LayoutValue() after Save = %q, want %q", got, LayoutCompact)
	}
}

// The glyphs: preference is rewritten with the rest of the decoded struct, so a
// hand-set value must survive a config-modal save.
func TestSave_PreservesGlyphs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("provider: github\nrepo: a/b\nglyphs: plain\n"), 0600); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	if err := Save(path, "github", "owner/repo", ""); err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("saved file is not valid YAML: %v", err)
	}
	if got := cfg.GlyphsValue(); got != GlyphsPlain {
		t.Errorf("GlyphsValue() after Save = %q, want %q", got, GlyphsPlain)
	}
}

func TestSave_UntrustedPreWrite_NeverGrantsTrust(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	trustPath := filepath.Join(dir, "trust.yml")

	preWriteYAML := "provider: github\nrepo: owner/repo\n"
	if err := os.WriteFile(path, []byte(preWriteYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}
	// No SaveTrust call -- trustPath has no store yet, so the pre-write
	// content is untrusted.

	if err := Save(path, "ado", "new-owner/new-repo", trustPath); err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	entries := readTrustEntries(t, trustPath)
	if len(entries) != 0 {
		t.Errorf("Trusted count = %d, want 0 (Save must never grant trust for an untrusted pre-write file)", len(entries))
	}
}

func TestSave_MissingFilePreWrite_StoreUnchangedAndSaveSucceeds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	trustPath := filepath.Join(dir, "trust.yml")
	// path does not exist yet -- mirrors the first-launch flow, where Save()
	// creates the file from scratch with no pre-write content to hash.

	if err := Save(path, "github", "owner/repo", trustPath); err != nil {
		t.Fatalf("Save() returned unexpected error: %v", err)
	}

	entries := readTrustEntries(t, trustPath)
	if len(entries) != 0 {
		t.Errorf("Trusted count = %d, want 0 (no pre-write file means nothing to carry forward)", len(entries))
	}
}

func TestSave_MalformedTrustStoreAtWriteTime_StoreUnchangedAndSaveSucceeds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	trustPath := filepath.Join(dir, "trust.yml")

	preWriteYAML := "provider: github\nrepo: owner/repo\n"
	if err := os.WriteFile(path, []byte(preWriteYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}
	malformed := []byte("trusted: \"this is not a list\"\n")
	if err := os.WriteFile(trustPath, malformed, 0600); err != nil {
		t.Fatalf("failed to write malformed trust store: %v", err)
	}

	if err := Save(path, "ado", "new-owner/new-repo", trustPath); err != nil {
		t.Fatalf("Save() returned unexpected error: %v, want nil (config write itself must still succeed)", err)
	}

	after, err := os.ReadFile(trustPath)
	if err != nil {
		t.Fatalf("failed to read trust store after Save(): %v", err)
	}
	if string(after) != string(malformed) {
		t.Errorf("trust store bytes changed after Save() with a malformed store\nbefore: %q\nafter:  %q", malformed, after)
	}
}

func TestSave_EmptyTrustPath_SkipsCarryForwardEntirely(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	preWriteYAML := "provider: github\nrepo: owner/repo\n"
	if err := os.WriteFile(path, []byte(preWriteYAML), 0644); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}

	if err := Save(path, "ado", "new-owner/new-repo", ""); err != nil {
		t.Fatalf("Save() returned unexpected error: %v, want nil when trustPath is empty", err)
	}

	// No trust store should have been created anywhere as a side effect.
	if _, statErr := os.Stat(filepath.Join(dir, "trust.yml")); !os.IsNotExist(statErr) {
		t.Errorf("a trust.yml file was created despite an empty trustPath argument")
	}
}

// findMappingValue returns the value node for key within a YAML mapping
// node, failing the test if key is not found or node is not a mapping.
func findMappingValue(t *testing.T, node *yaml.Node, key string) *yaml.Node {
	t.Helper()
	if node == nil || node.Kind != yaml.MappingNode {
		t.Fatalf("expected a mapping node while looking for key %q, got %v", key, node)
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	t.Fatalf("mapping node missing key %q", key)
	return nil
}
