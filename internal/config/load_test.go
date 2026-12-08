package config

import (
	"strings"
	"testing"
)

func TestLoad_ValidGlobalConfig(t *testing.T) {
	result := mustLoadConfig(t, "provider: github\nrepo: owner/repo\nproject: my-project\nsession_max_length: 50\n", "")

	// Identity fields from global config should be silently ignored.
	if result.Provider != "" {
		t.Errorf("Provider = %q, want empty (global identity fields are ignored)", result.Provider)
	}
	if result.Repo != "" {
		t.Errorf("Repo = %q, want empty (global identity fields are ignored)", result.Repo)
	}
	if result.Project != "" {
		t.Errorf("Project = %q, want empty (global identity fields are ignored)", result.Project)
	}
	// Non-identity fields from global config should still work.
	if result.SessionMaxLength != 50 {
		t.Errorf("SessionMaxLength = %d, want 50 (non-identity global fields preserved)", result.SessionMaxLength)
	}
}

func TestLoad_MissingGlobalFile_ReturnsDefaults(t *testing.T) {
	result := mustLoadConfig(t, "", "")

	if result.Provider != "" {
		t.Errorf("Provider = %q, want empty string", result.Provider)
	}
	if result.Repo != "" {
		t.Errorf("Repo = %q, want empty string", result.Repo)
	}
	if result.Project != "" {
		t.Errorf("Project = %q, want empty string", result.Project)
	}
	// Columns should fall back to defaults when config files are missing.
	if len(result.Columns) != len(DefaultColumns) {
		t.Fatalf("Columns count = %d, want %d (defaults)", len(result.Columns), len(DefaultColumns))
	}
	for i, col := range result.Columns {
		if col.Name != DefaultColumns[i].Name {
			t.Errorf("Columns[%d].Name = %q, want %q", i, col.Name, DefaultColumns[i].Name)
		}
	}
}

func TestLoad_LocalOverridesGlobal(t *testing.T) {
	globalYAML := "provider: github\nrepo: owner/repo\nproject: my-project\n"
	localYAML := "repo: other-owner/other-repo\n"

	result := mustLoadConfig(t, globalYAML, localYAML)

	// Global provider should be stripped (not carried through).
	if result.Provider != "" {
		t.Errorf("Provider = %q, want empty (global identity fields are ignored)", result.Provider)
	}

	// Local repo should be preserved.
	if result.Repo != "other-owner/other-repo" {
		t.Errorf("Repo = %q, want %q (from local)", result.Repo, "other-owner/other-repo")
	}
}

func TestLoad_LocalOverridesProvider(t *testing.T) {
	globalYAML := "provider: github\n"
	localYAML := "provider: ado\n"

	result := mustLoadConfig(t, globalYAML, localYAML)

	if result.Provider != "ado" {
		t.Errorf("Provider = %q, want %q (local should override global)", result.Provider, "ado")
	}
}

// --- Global identity fields ignored (#197) ---

func TestLoad_GlobalIdentityFields_IgnoredWhenNoLocal(t *testing.T) {
	globalYAML := "provider: github\nrepo: owner/repo\nproject: my-project\nsession_max_length: 42\n"

	result := mustLoadConfig(t, globalYAML, "")

	// Identity fields (provider, repo, project) from global should be stripped.
	if result.Provider != "" {
		t.Errorf("Provider = %q, want empty (global identity fields are ignored)", result.Provider)
	}
	if result.Repo != "" {
		t.Errorf("Repo = %q, want empty (global identity fields are ignored)", result.Repo)
	}
	if result.Project != "" {
		t.Errorf("Project = %q, want empty (global identity fields are ignored)", result.Project)
	}
	// Non-identity fields from global should be preserved.
	if result.SessionMaxLength != 42 {
		t.Errorf("SessionMaxLength = %d, want 42 (non-identity global fields preserved)", result.SessionMaxLength)
	}
}

func TestLoad_LocalIdentityFields_Preserved(t *testing.T) {
	localYAML := "provider: ado\nrepo: my-org/my-repo\nproject: sprint-board\n"

	result := mustLoadConfig(t, "", localYAML)

	// Identity fields from local config should be preserved.
	if result.Provider != "ado" {
		t.Errorf("Provider = %q, want %q (local identity fields preserved)", result.Provider, "ado")
	}
	if result.Repo != "my-org/my-repo" {
		t.Errorf("Repo = %q, want %q (local identity fields preserved)", result.Repo, "my-org/my-repo")
	}
	if result.Project != "sprint-board" {
		t.Errorf("Project = %q, want %q (local identity fields preserved)", result.Project, "sprint-board")
	}
}

func TestLoad_GlobalIdentityIgnored_LocalIdentityPreserved(t *testing.T) {
	globalYAML := "provider: github\nrepo: global-owner/global-repo\nproject: global-project\nsession_max_length: 64\n"
	localYAML := "provider: ado\nrepo: local-owner/local-repo\nproject: local-project\n"

	result := mustLoadConfig(t, globalYAML, localYAML)

	// Only local identity fields should appear; global identity fields are stripped.
	if result.Provider != "ado" {
		t.Errorf("Provider = %q, want %q (local identity preserved, global ignored)", result.Provider, "ado")
	}
	if result.Repo != "local-owner/local-repo" {
		t.Errorf("Repo = %q, want %q (local identity preserved, global ignored)", result.Repo, "local-owner/local-repo")
	}
	if result.Project != "local-project" {
		t.Errorf("Project = %q, want %q (local identity preserved, global ignored)", result.Project, "local-project")
	}
	// Non-identity global fields should still merge through.
	if result.SessionMaxLength != 64 {
		t.Errorf("SessionMaxLength = %d, want 64 (non-identity global fields preserved)", result.SessionMaxLength)
	}
}

func TestLoad_MissingLocalFile_UsesGlobalOnly(t *testing.T) {
	result := mustLoadConfig(t, "provider: github\nrepo: org/repo\nproject: board-1\n", "")

	// Identity fields from global config should be silently ignored.
	if result.Provider != "" {
		t.Errorf("Provider = %q, want empty (global identity fields are ignored)", result.Provider)
	}
	if result.Repo != "" {
		t.Errorf("Repo = %q, want empty (global identity fields are ignored)", result.Repo)
	}
	if result.Project != "" {
		t.Errorf("Project = %q, want empty (global identity fields are ignored)", result.Project)
	}
}

func TestLoad_BothMissing_ReturnsDefaults(t *testing.T) {
	result := mustLoadConfig(t, "", "")

	if result.Provider != "" {
		t.Errorf("Provider = %q, want empty string", result.Provider)
	}
	if result.Repo != "" {
		t.Errorf("Repo = %q, want empty string", result.Repo)
	}
	if result.Project != "" {
		t.Errorf("Project = %q, want empty string", result.Project)
	}
	// Columns should fall back to defaults when both config files are missing.
	if len(result.Columns) != len(DefaultColumns) {
		t.Fatalf("Columns count = %d, want %d (defaults)", len(result.Columns), len(DefaultColumns))
	}
	for i, col := range result.Columns {
		if col.Name != DefaultColumns[i].Name {
			t.Errorf("Columns[%d].Name = %q, want %q", i, col.Name, DefaultColumns[i].Name)
		}
	}
}

func TestLoad_InvalidYAML_ReturnsError(t *testing.T) {
	malformed := "provider: github\n  bad indent: [this is: not valid\n"

	_, err := loadConfigFromStrings(t, malformed, "")
	if err == nil {
		t.Error("Load() returned nil error for invalid YAML, want non-nil error")
	}
}

func TestLoad_InvalidLocalYAML_ReturnsError(t *testing.T) {
	globalYAML := "provider: github\n"
	malformed := "columns: [this is: not valid\n  bad indent\n"

	_, err := loadConfigFromStrings(t, globalYAML, malformed)
	if err == nil {
		t.Error("Load() returned nil error for invalid local YAML, want non-nil error")
	}
}

func TestDefaultGlobalPath_ContainsExpectedSuffix(t *testing.T) {
	path, err := DefaultGlobalPath()
	if err != nil {
		t.Fatalf("DefaultGlobalPath() returned unexpected error: %v", err)
	}

	expectedSuffix := ".config/lazyboards/config.yml"
	if !strings.HasSuffix(path, expectedSuffix) {
		t.Errorf("DefaultGlobalPath() = %q, want suffix %q", path, expectedSuffix)
	}
}

func TestLoad_UnknownYAMLFields_Ignored(t *testing.T) {
	// A config file with unknown fields (e.g., "theme") should load successfully.
	// Identity fields in global config should also be ignored.
	yamlContent := "provider: github\nrepo: owner/repo\ntheme: dark\n"

	result := mustLoadConfig(t, yamlContent, "")

	if result.Provider != "" {
		t.Errorf("Provider = %q, want empty (global identity fields are ignored)", result.Provider)
	}
	if result.Repo != "" {
		t.Errorf("Repo = %q, want empty (global identity fields are ignored)", result.Repo)
	}
}

// --- SessionMaxLength config tests ---

func TestLoad_SessionMaxLength_ParsesFromYAML(t *testing.T) {
	yamlContent := "provider: github\nsession_max_length: 50\n"

	result := mustLoadConfig(t, yamlContent, "")

	if result.SessionMaxLength != 50 {
		t.Errorf("SessionMaxLength = %d, want 50", result.SessionMaxLength)
	}
}

func TestLoad_SessionMaxLength_DefaultsWhenOmitted(t *testing.T) {
	yamlContent := "provider: github\n"

	result := mustLoadConfig(t, yamlContent, "")

	if result.SessionMaxLength != DefaultSessionMaxLength {
		t.Errorf("SessionMaxLength = %d, want %d (default)", result.SessionMaxLength, DefaultSessionMaxLength)
	}
}

func TestLoad_SessionMaxLength_LocalOverridesGlobal(t *testing.T) {
	globalYAML := "provider: github\nsession_max_length: 40\n"
	localYAML := "session_max_length: 20\n"

	result := mustLoadConfig(t, globalYAML, localYAML)

	if result.SessionMaxLength != 20 {
		t.Errorf("SessionMaxLength = %d, want 20 (local should override global)", result.SessionMaxLength)
	}
}

// --- WorkingLabel config tests (#113) ---

func TestLoad_WorkingLabel_ParsesFromYAML(t *testing.T) {
	yamlContent := "provider: github\nworking_label: In Progress\n"

	result := mustLoadConfig(t, yamlContent, "")

	if result.WorkingLabel == nil {
		t.Fatal("WorkingLabel should not be nil when set in config")
	}
	if *result.WorkingLabel != "In Progress" {
		t.Errorf("WorkingLabel = %q, want %q", *result.WorkingLabel, "In Progress")
	}
}

func TestLoad_WorkingLabel_DefaultsToWorkingWhenOmitted(t *testing.T) {
	yamlContent := "provider: github\n"

	result := mustLoadConfig(t, yamlContent, "")

	// When omitted, WorkingLabel should be nil (not set), and
	// WorkingLabelValue() should return the default "Working".
	if result.WorkingLabel != nil {
		t.Errorf("WorkingLabel should be nil when omitted, got %q", *result.WorkingLabel)
	}
	if result.WorkingLabelValue() != "Working" {
		t.Errorf("WorkingLabelValue() = %q, want %q (default)", result.WorkingLabelValue(), "Working")
	}
}

func TestLoad_WorkingLabel_EmptyStringDisablesFeature(t *testing.T) {
	yamlContent := "provider: github\nworking_label: \"\"\n"

	result := mustLoadConfig(t, yamlContent, "")

	// Explicitly set to empty string means "disable the feature".
	// WorkingLabel should be a pointer to "" (not nil).
	if result.WorkingLabel == nil {
		t.Fatal("WorkingLabel should not be nil when explicitly set to empty string")
	}
	if *result.WorkingLabel != "" {
		t.Errorf("WorkingLabel = %q, want empty string", *result.WorkingLabel)
	}
	if result.WorkingLabelValue() != "" {
		t.Errorf("WorkingLabelValue() = %q, want empty string (disabled)", result.WorkingLabelValue())
	}
}

func TestLoad_WorkingLabel_LocalOverridesGlobal(t *testing.T) {
	globalYAML := "provider: github\nworking_label: Active\n"
	localYAML := "working_label: In Progress\n"

	result := mustLoadConfig(t, globalYAML, localYAML)

	if result.WorkingLabel == nil {
		t.Fatal("WorkingLabel should not be nil when set in local config")
	}
	if *result.WorkingLabel != "In Progress" {
		t.Errorf("WorkingLabel = %q, want %q (local should override global)", *result.WorkingLabel, "In Progress")
	}
}

func TestWorkingLabelValue_NilReturnsDefault(t *testing.T) {
	cfg := Config{}
	if cfg.WorkingLabelValue() != "Working" {
		t.Errorf("WorkingLabelValue() = %q, want %q (default when nil)", cfg.WorkingLabelValue(), "Working")
	}
}

func TestWorkingLabelValue_SetReturnsValue(t *testing.T) {
	label := "In Review"
	cfg := Config{WorkingLabel: &label}
	if cfg.WorkingLabelValue() != "In Review" {
		t.Errorf("WorkingLabelValue() = %q, want %q", cfg.WorkingLabelValue(), "In Review")
	}
}

func TestWorkingLabelValue_EmptyStringReturnsEmpty(t *testing.T) {
	label := ""
	cfg := Config{WorkingLabel: &label}
	if cfg.WorkingLabelValue() != "" {
		t.Errorf("WorkingLabelValue() = %q, want empty string", cfg.WorkingLabelValue())
	}
}

// --- Cleanup config tests (top-level default) ---

func TestLoad_Cleanup_ParsesFromYAML(t *testing.T) {
	yamlContent := "provider: github\ncleanup: \"tmux kill-window -t ={session} 2>/dev/null || true\"\n"

	result := mustLoadConfig(t, yamlContent, "")

	if result.Cleanup == nil {
		t.Fatal("Cleanup should not be nil when set in config")
	}
	if *result.Cleanup != "tmux kill-window -t ={session} 2>/dev/null || true" {
		t.Errorf("Cleanup = %q, want the configured command", *result.Cleanup)
	}
}

func TestLoad_Cleanup_DefaultsToEmptyWhenOmitted(t *testing.T) {
	yamlContent := "provider: github\n"

	result := mustLoadConfig(t, yamlContent, "")

	if result.Cleanup != nil {
		t.Errorf("Cleanup should be nil when omitted, got %q", *result.Cleanup)
	}
	if result.CleanupValue() != "" {
		t.Errorf("CleanupValue() = %q, want empty string (no default)", result.CleanupValue())
	}
}

func TestLoad_Cleanup_LocalOverridesGlobal(t *testing.T) {
	globalYAML := "provider: github\ncleanup: \"tmux kill-window -t ={session}\"\n"
	localYAML := "cleanup: \"tmux kill-window -t ={session} --force\"\n"

	result := mustLoadConfig(t, globalYAML, localYAML)

	if result.Cleanup == nil {
		t.Fatal("Cleanup should not be nil when set in local config")
	}
	if *result.Cleanup != "tmux kill-window -t ={session} --force" {
		t.Errorf("Cleanup = %q, want local value (local should override global)", *result.Cleanup)
	}
}

func TestLoad_Cleanup_OmittedLocalInheritsGlobal(t *testing.T) {
	globalYAML := "provider: github\ncleanup: \"tmux kill-window -t ={session}\"\n"
	localYAML := "repo: owner/repo\n"

	result := mustLoadConfig(t, globalYAML, localYAML)

	if result.Cleanup == nil {
		t.Fatal("Cleanup should not be nil when set in global config and omitted locally")
	}
	if *result.Cleanup != "tmux kill-window -t ={session}" {
		t.Errorf("Cleanup = %q, want global value (omission should inherit global)", *result.Cleanup)
	}
}

func TestCleanupValue_NilReturnsEmpty(t *testing.T) {
	cfg := Config{}
	if cfg.CleanupValue() != "" {
		t.Errorf("CleanupValue() = %q, want empty string (default when nil)", cfg.CleanupValue())
	}
}

func TestCleanupValue_SetReturnsValue(t *testing.T) {
	cleanup := "tmux kill-window -t ={session}"
	cfg := Config{Cleanup: &cleanup}
	if cfg.CleanupValue() != "tmux kill-window -t ={session}" {
		t.Errorf("CleanupValue() = %q, want %q", cfg.CleanupValue(), "tmux kill-window -t ={session}")
	}
}

// --- Mouse config tests (#192) ---

func TestMouseValue_NilDefaultsToTrue(t *testing.T) {
	cfg := Config{}
	if !cfg.MouseValue() {
		t.Error("MouseValue() = false when Mouse is nil, want true (mouse enabled by default)")
	}
}

func TestMouseValue_ExplicitFalseReturnsFalse(t *testing.T) {
	enabled := false
	cfg := Config{Mouse: &enabled}
	if cfg.MouseValue() {
		t.Error("MouseValue() = true when Mouse is explicitly false, want false")
	}
}

func TestMouseValue_ExplicitTrueReturnsTrue(t *testing.T) {
	enabled := true
	cfg := Config{Mouse: &enabled}
	if !cfg.MouseValue() {
		t.Error("MouseValue() = false when Mouse is explicitly true, want true")
	}
}

// --- Cenci config tests (#257) ---

func TestLoad_Cenci_ParsesFromYAML(t *testing.T) {
	yamlContent := "provider: github\ncenci: false\n"

	result := mustLoadConfig(t, yamlContent, "")

	if result.Cenci == nil {
		t.Fatal("Cenci should not be nil when set in config")
	}
	if *result.Cenci != false {
		t.Errorf("Cenci = %v, want false", *result.Cenci)
	}
	if result.CenciValue() {
		t.Error("CenciValue() = true when cenci is explicitly false, want false")
	}
}

func TestLoad_Cenci_DefaultsWhenOmitted(t *testing.T) {
	yamlContent := "provider: github\n"

	result := mustLoadConfig(t, yamlContent, "")

	if result.Cenci != nil {
		t.Errorf("Cenci should be nil when omitted, got %v", *result.Cenci)
	}
	if !result.CenciValue() {
		t.Error("CenciValue() = false when omitted, want true (default)")
	}
}

func TestLoad_Cenci_LocalOverridesGlobal(t *testing.T) {
	globalYAML := "provider: github\ncenci: false\n"
	localYAML := "cenci: true\n"

	result := mustLoadConfig(t, globalYAML, localYAML)

	if result.Cenci == nil {
		t.Fatal("Cenci should not be nil when set in local config")
	}
	if !*result.Cenci {
		t.Error("Cenci = false, want true (local should override global)")
	}
}

func TestCenciValue_NilDefaultsToTrue(t *testing.T) {
	cfg := Config{}
	if !cfg.CenciValue() {
		t.Error("CenciValue() = false when Cenci is nil, want true (cenci enabled by default)")
	}
}

func TestCenciValue_ExplicitFalseReturnsFalse(t *testing.T) {
	enabled := false
	cfg := Config{Cenci: &enabled}
	if cfg.CenciValue() {
		t.Error("CenciValue() = true when Cenci is explicitly false, want false")
	}
}

func TestCenciValue_ExplicitTrueReturnsTrue(t *testing.T) {
	enabled := true
	cfg := Config{Cenci: &enabled}
	if !cfg.CenciValue() {
		t.Error("CenciValue() = false when Cenci is explicitly true, want true")
	}
}

// --- UpdateCheck config tests (#444) ---

func TestLoad_UpdateCheck_ParsesFromYAML(t *testing.T) {
	yamlContent := "provider: github\nupdate_check: false\n"

	result := mustLoadConfig(t, yamlContent, "")

	if result.UpdateCheck == nil {
		t.Fatal("UpdateCheck should not be nil when set in config")
	}
	if *result.UpdateCheck != false {
		t.Errorf("UpdateCheck = %v, want false", *result.UpdateCheck)
	}
	if result.UpdateCheckValue() {
		t.Error("UpdateCheckValue() = true when update_check is explicitly false, want false")
	}
}

func TestLoad_UpdateCheck_DefaultsWhenOmitted(t *testing.T) {
	yamlContent := "provider: github\n"

	result := mustLoadConfig(t, yamlContent, "")

	if result.UpdateCheck != nil {
		t.Errorf("UpdateCheck should be nil when omitted, got %v", *result.UpdateCheck)
	}
	if !result.UpdateCheckValue() {
		t.Error("UpdateCheckValue() = false when omitted, want true (default)")
	}
}

func TestLoad_UpdateCheck_LocalOverridesGlobal(t *testing.T) {
	globalYAML := "provider: github\nupdate_check: false\n"
	localYAML := "update_check: true\n"

	result := mustLoadConfig(t, globalYAML, localYAML)

	if result.UpdateCheck == nil {
		t.Fatal("UpdateCheck should not be nil when set in local config")
	}
	if !*result.UpdateCheck {
		t.Error("UpdateCheck = false, want true (local should override global)")
	}
}

func TestUpdateCheckValue_NilDefaultsToTrue(t *testing.T) {
	cfg := Config{}
	if !cfg.UpdateCheckValue() {
		t.Error("UpdateCheckValue() = false when UpdateCheck is nil, want true (update check enabled by default)")
	}
}

func TestUpdateCheckValue_ExplicitFalseReturnsFalse(t *testing.T) {
	enabled := false
	cfg := Config{UpdateCheck: &enabled}
	if cfg.UpdateCheckValue() {
		t.Error("UpdateCheckValue() = true when UpdateCheck is explicitly false, want false")
	}
}

func TestUpdateCheckValue_ExplicitTrueReturnsTrue(t *testing.T) {
	enabled := true
	cfg := Config{UpdateCheck: &enabled}
	if !cfg.UpdateCheckValue() {
		t.Error("UpdateCheckValue() = false when UpdateCheck is explicitly true, want true")
	}
}

// --- SystemUsage config tests (#677) ---

func TestLoad_SystemUsage_DefaultsToTrueWhenOmitted(t *testing.T) {
	result := mustLoadConfig(t, "provider: github\n", "")

	if result.SystemUsage != nil {
		t.Errorf("SystemUsage should be nil when omitted, got %v", *result.SystemUsage)
	}
	if !result.SystemUsageValue() {
		t.Error("SystemUsageValue() = false when system_usage is omitted, want true (default)")
	}
}

func TestLoad_SystemUsage_ExplicitFalse(t *testing.T) {
	result := mustLoadConfig(t, "provider: github\nsystem_usage: false\n", "")

	if result.SystemUsage == nil {
		t.Fatal("SystemUsage should not be nil when set in config")
	}
	if result.SystemUsageValue() {
		t.Error("SystemUsageValue() = true when system_usage is explicitly false, want false")
	}
}

func TestLoad_SystemUsage_ExplicitTrue(t *testing.T) {
	result := mustLoadConfig(t, "provider: github\nsystem_usage: true\n", "")

	if !result.SystemUsageValue() {
		t.Error("SystemUsageValue() = false when system_usage is explicitly true, want true")
	}
}

func TestLoad_SystemUsage_LocalFalseOverridesGlobalTrue(t *testing.T) {
	result := mustLoadConfig(t, "provider: github\nsystem_usage: true\n", "system_usage: false\n")

	if result.SystemUsageValue() {
		t.Error("SystemUsageValue() = true, want false (local false should override global true)")
	}
}

func TestLoad_SystemUsage_LocalTrueOverridesGlobalFalse(t *testing.T) {
	result := mustLoadConfig(t, "provider: github\nsystem_usage: false\n", "system_usage: true\n")

	if !result.SystemUsageValue() {
		t.Error("SystemUsageValue() = false, want true (local true should override global false)")
	}
}

func TestSystemUsageValue_NilDefaultsToTrue(t *testing.T) {
	cfg := Config{}
	if !cfg.SystemUsageValue() {
		t.Error("SystemUsageValue() = false when SystemUsage is nil, want true (segment enabled by default)")
	}
}

// --- layout config (mobile compact UI, 9/9) ---

func TestLoad_Layout_DefaultsToAutoWhenOmitted(t *testing.T) {
	result := mustLoadConfig(t, "provider: github\n", "")

	if result.Layout != nil {
		t.Errorf("Layout should be nil when omitted, got %q", *result.Layout)
	}
	if got := result.LayoutValue(); got != LayoutAuto {
		t.Errorf("LayoutValue() = %q, want %q (default)", got, LayoutAuto)
	}
}

func TestLoad_Layout_ExplicitValues(t *testing.T) {
	for _, want := range []string{LayoutAuto, LayoutCompact, LayoutWide} {
		t.Run(want, func(t *testing.T) {
			result := mustLoadConfig(t, "provider: github\nlayout: "+want+"\n", "")

			if got := result.LayoutValue(); got != want {
				t.Errorf("LayoutValue() = %q, want %q", got, want)
			}
		})
	}
}

func TestLoad_Layout_LocalOverridesGlobal(t *testing.T) {
	result := mustLoadConfig(t, "layout: wide\n", "layout: compact\n")

	if got := result.LayoutValue(); got != LayoutCompact {
		t.Errorf("LayoutValue() = %q, want %q (local should override global)", got, LayoutCompact)
	}
}

func TestLoad_Layout_GlobalInheritedWhenLocalOmits(t *testing.T) {
	result := mustLoadConfig(t, "layout: compact\n", "provider: github\n")

	if got := result.LayoutValue(); got != LayoutCompact {
		t.Errorf("LayoutValue() = %q, want %q (global should be inherited)", got, LayoutCompact)
	}
}

// An unrecognized value (including an empty one) is a typo, not a request for
// the default; the error names the file that holds it and the key.
func TestLoad_Layout_InvalidValueRejectedNamingFileAndKey(t *testing.T) {
	cases := []struct {
		name, global, local, wantFile string
	}{
		{"global typo", "layout: sideways\n", "", "global.yml"},
		{"local typo", "", "layout: sideways\n", "local.yml"},
		{"local empty value", "", "layout: \"\"\n", "local.yml"},
		{"local wrong case", "", "layout: Compact\n", "local.yml"},
		{"local typo over valid global", "layout: wide\n", "layout: tiny\n", "local.yml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadConfigFromStrings(t, tc.global, tc.local)
			if err == nil {
				t.Fatal("Load() returned no error for an invalid layout, want one")
			}
			for _, want := range []string{tc.wantFile, "layout"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not name %q", err, want)
				}
			}
		})
	}
}

func TestLayoutValue_NilDefaultsToAuto(t *testing.T) {
	if got := (Config{}).LayoutValue(); got != LayoutAuto {
		t.Errorf("LayoutValue() = %q when Layout is nil, want %q", got, LayoutAuto)
	}
}

// --- glyphs config (mobile UI polish, 1/5) ---

func TestLoad_Glyphs_DefaultsToAutoWhenOmitted(t *testing.T) {
	result := mustLoadConfig(t, "provider: github\n", "")

	if result.Glyphs != nil {
		t.Errorf("Glyphs should be nil when omitted, got %q", *result.Glyphs)
	}
	if got := result.GlyphsValue(); got != GlyphsAuto {
		t.Errorf("GlyphsValue() = %q, want %q (default)", got, GlyphsAuto)
	}
}

func TestLoad_Glyphs_ExplicitValues(t *testing.T) {
	for _, want := range []string{GlyphsAuto, GlyphsNerd, GlyphsPlain} {
		t.Run(want, func(t *testing.T) {
			result := mustLoadConfig(t, "provider: github\nglyphs: "+want+"\n", "")

			if got := result.GlyphsValue(); got != want {
				t.Errorf("GlyphsValue() = %q, want %q", got, want)
			}
		})
	}
}

func TestLoad_Glyphs_LocalOverridesGlobal(t *testing.T) {
	result := mustLoadConfig(t, "glyphs: nerd\n", "glyphs: plain\n")

	if got := result.GlyphsValue(); got != GlyphsPlain {
		t.Errorf("GlyphsValue() = %q, want %q (local should override global)", got, GlyphsPlain)
	}
}

func TestLoad_Glyphs_GlobalInheritedWhenLocalOmits(t *testing.T) {
	result := mustLoadConfig(t, "glyphs: plain\n", "provider: github\n")

	if got := result.GlyphsValue(); got != GlyphsPlain {
		t.Errorf("GlyphsValue() = %q, want %q (global should be inherited)", got, GlyphsPlain)
	}
}

// An unrecognized value (including an empty one) is a typo, not a request for
// the default; the error names the file that holds it and the key.
func TestLoad_Glyphs_InvalidValueRejectedNamingFileAndKey(t *testing.T) {
	cases := []struct {
		name, global, local, wantFile string
	}{
		{"global typo", "glyphs: emoji\n", "", "global.yml"},
		{"local typo", "", "glyphs: emoji\n", "local.yml"},
		{"local empty value", "", "glyphs: \"\"\n", "local.yml"},
		{"local wrong case", "", "glyphs: Plain\n", "local.yml"},
		{"local typo over valid global", "glyphs: nerd\n", "glyphs: nerdy\n", "local.yml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadConfigFromStrings(t, tc.global, tc.local)
			if err == nil {
				t.Fatal("Load() returned no error for an invalid glyphs value, want one")
			}
			for _, want := range []string{tc.wantFile, "glyphs"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not name %q", err, want)
				}
			}
		})
	}
}

func TestGlyphsValue_NilDefaultsToAuto(t *testing.T) {
	if got := (Config{}).GlyphsValue(); got != GlyphsAuto {
		t.Errorf("GlyphsValue() = %q when Glyphs is nil, want %q", got, GlyphsAuto)
	}
}
