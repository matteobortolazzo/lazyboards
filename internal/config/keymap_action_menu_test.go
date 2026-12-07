package config

import (
	"strings"
	"testing"

	"github.com/matteobortolazzo/lazyboards/internal/keymap"
)

// --- mobile compact UI (3/9): action_menu keymap registry scaffolding ---
//
// action_menu is cataloged ahead of its runtime wiring (the next PR in the
// stack adds the opener, board state, dispatch and view), following the
// trust_confirm precedent (keymap_trust_confirm_test.go). This package cannot
// see Board/handler-level dispatch (it doesn't import package main), so these
// tests prove the config layer's own surface: defaults resolve, a user
// override wins, an explicit unbind is honoured, and a command id foreign to
// the mode, an inline action, or a key sequence is rejected at load time
// rather than silently no-opped at runtime.

// actionMenuKeymap loads yamlContent through the real Load -> ResolveKeymap
// pipeline, failing the test on any unexpected error. action_menu bindings
// are BindingCommand, never a shell sink, so global-vs-local is immaterial.
func actionMenuKeymap(t *testing.T, yamlContent string) *keymap.Keymap {
	t.Helper()
	cfg, err := loadConfigFromStrings(t, yamlContent, "")
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}
	km, err := ResolveKeymap(&cfg)
	if err != nil {
		t.Fatalf("ResolveKeymap() returned unexpected error: %v", err)
	}
	return km
}

// TestLoad_ActionMenu_DefaultsResolve pins the built-in table with no user
// override present: esc/left close, enter runs, down/j and up/k navigate.
func TestLoad_ActionMenu_DefaultsResolve(t *testing.T) {
	km := actionMenuKeymap(t, "provider: github\n")

	cases := []struct {
		key  string
		want keymap.CommandID
	}{
		{"esc", keymap.CommandActionMenuClose},
		{"left", keymap.CommandActionMenuClose},
		{"enter", keymap.CommandActionMenuRun},
		{"down", keymap.CommandActionMenuNext},
		{"j", keymap.CommandActionMenuNext},
		{"up", keymap.CommandActionMenuPrev},
		{"k", keymap.CommandActionMenuPrev},
	}
	for _, tc := range cases {
		result := km.Lookup(keymap.ModeActionMenu, "", keymap.Sequence{keymap.Key(tc.key)})
		if result.Outcome != keymap.OutcomeMatch {
			t.Fatalf("Lookup(action_menu, %q) outcome = %v, want OutcomeMatch", tc.key, result.Outcome)
		}
		if result.Binding.Command != tc.want {
			t.Errorf("Lookup(action_menu, %q) = %q, want %q", tc.key, result.Binding.Command, tc.want)
		}
	}
}

// TestLoad_ActionMenu_UserOverrideWins pins that a keymaps.action_menu entry
// replaces the default binding for that key.
func TestLoad_ActionMenu_UserOverrideWins(t *testing.T) {
	km := actionMenuKeymap(t, `provider: github
keymaps:
  action_menu:
    j: action_menu.close
`)
	result := km.Lookup(keymap.ModeActionMenu, "", keymap.Sequence{keymap.Key("j")})
	if result.Outcome != keymap.OutcomeMatch || result.Binding.Command != keymap.CommandActionMenuClose {
		t.Errorf("Lookup(action_menu, \"j\") = %+v, want the override to action_menu.close", result)
	}
}

// TestLoad_ActionMenu_ExplicitUnbindHonoured pins that a "~" entry removes
// only that key -- the mode's other default keys stay intact.
func TestLoad_ActionMenu_ExplicitUnbindHonoured(t *testing.T) {
	km := actionMenuKeymap(t, `provider: github
keymaps:
  action_menu:
    left: ~
`)
	result := km.Lookup(keymap.ModeActionMenu, "", keymap.Sequence{keymap.Key("left")})
	if result.Outcome != keymap.OutcomeNoMatch {
		t.Errorf("Lookup(action_menu, \"left\") outcome = %v after unbind, want OutcomeNoMatch", result.Outcome)
	}

	result = km.Lookup(keymap.ModeActionMenu, "", keymap.Sequence{keymap.Key("esc")})
	if result.Outcome != keymap.OutcomeMatch || result.Binding.Command != keymap.CommandActionMenuClose {
		t.Errorf("Lookup(action_menu, \"esc\") = %+v, want it unaffected by the \"left\" unbind", result)
	}
}

// TestLoad_ActionMenu_ForeignCommandRejectedAtLoad pins that a command id
// valid elsewhere in the catalog but foreign to action_menu fails Load()
// itself, not a runtime no-op.
func TestLoad_ActionMenu_ForeignCommandRejectedAtLoad(t *testing.T) {
	yamlContent := `provider: github
keymaps:
  action_menu:
    z: nav.cursor_down
`
	_, err := loadConfigFromStrings(t, yamlContent, "")
	if err == nil {
		t.Fatal("Load() returned nil error, want error for a command foreign to action_menu")
	}
	assertCapabilityError(t, err, "keymaps.action_menu", `"z"`, "nav.cursor_down")
}

// TestLoad_ActionMenu_InlineActionRejectedAtLoad pins that the menu's own
// key table never accepts an inline (custom) action: its dispatch seam only
// resolves BindingCommand.
func TestLoad_ActionMenu_InlineActionRejectedAtLoad(t *testing.T) {
	_, err := loadConfigFromStrings(t, capabilityActionYAML(keymap.ModeActionMenu, "z"), "")
	if err == nil {
		t.Fatal("Load() returned nil error, want error for an inline action in keymaps.action_menu")
	}
	assertCapabilityError(t, err, "keymaps.action_menu", `"z"`, "never dispatches inline actions")
}

// TestLoad_ActionMenu_KeySequenceRejectedAtLoad pins that a multi-key
// sequence is rejected: the menu resolves a single key by exact match only.
func TestLoad_ActionMenu_KeySequenceRejectedAtLoad(t *testing.T) {
	yamlContent := `provider: github
keymaps:
  action_menu:
    "g x": action_menu.close
`
	_, err := loadConfigFromStrings(t, yamlContent, "")
	if err == nil {
		t.Fatal("Load() returned nil error, want error for a key sequence in keymaps.action_menu")
	}
	if !strings.Contains(err.Error(), "keymaps.action_menu") || !strings.Contains(err.Error(), "single keys only") {
		t.Errorf("error = %q, want it to name keymaps.action_menu and the single-key restriction", err.Error())
	}
}
