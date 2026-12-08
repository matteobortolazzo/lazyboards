package keymap

import "testing"

// TestActionMenuSets_IDsExistInCatalogue is the drift guard for the two
// hand-maintained id sets: a renamed or deleted command must not leave a stale
// entry that silently hides (or gates) nothing.
func TestActionMenuSets_IDsExistInCatalogue(t *testing.T) {
	sets := map[string]map[CommandID]bool{
		"menuHidden":   menuHidden,
		"cardCommands": cardCommands,
	}
	for name, set := range sets {
		for id := range set {
			if _, ok := FindCommand(id); !ok {
				t.Errorf("%s contains %q, which is not in the command catalogue", name, id)
			}
		}
	}
}

// TestShownInActionMenu_HidesNavigationAndTheOpener pins the hidden set's
// intent by family rather than by a copied list: every cursor/column/scroll
// navigation id and the menu's own opener is hidden, every other command the
// normal table binds is shown.
func TestShownInActionMenu_HidesNavigationAndTheOpener(t *testing.T) {
	hiddenFamilies := []CommandID{
		CommandNavCursorDown, CommandNavCursorUp, CommandNavColumnNext, CommandNavColumnPrev,
		CommandNavColumn1, CommandNavColumn9, CommandNavDetailFocus, CommandDetailBlur,
		CommandDetailScrollDown, CommandDetailScrollUp, CommandViewActionMenu,
	}
	for _, id := range hiddenFamilies {
		if ShownInActionMenu(id) {
			t.Errorf("ShownInActionMenu(%q) = true, want false", id)
		}
	}
	for _, id := range []CommandID{CommandCardEdit, CommandBoardFilter, CommandViewGitPanel, CommandQuit, CommandNavReference} {
		if !ShownInActionMenu(id) {
			t.Errorf("ShownInActionMenu(%q) = false, want true", id)
		}
	}
}

// TestRequiresCard_CoversTheCardActingCommands pins that every card.* command
// that acts on the selected card (everything but card.new) and the two go-to
// navigations require a card.
func TestRequiresCard_CoversTheCardActingCommands(t *testing.T) {
	for _, id := range []CommandID{
		CommandCardEdit, CommandCardOpenTicket, CommandCardOpenPR, CommandCardClose,
		CommandCardDelete, CommandCardAssign, CommandNavReference, CommandNavAgent,
	} {
		if !RequiresCard(id) {
			t.Errorf("RequiresCard(%q) = false, want true", id)
		}
	}
	for _, id := range []CommandID{CommandCardNew, CommandBoardFilter, CommandHelp, CommandQuit} {
		if RequiresCard(id) {
			t.Errorf("RequiresCard(%q) = true, want false", id)
		}
	}
}

// TestViewActionMenu_BoundToEnterInNormalAndDetail pins the opener's default
// binding and its catalogue label.
func TestViewActionMenu_BoundToEnterInNormalAndDetail(t *testing.T) {
	for _, mode := range []Mode{ModeNormal, ModeDetail} {
		binding, ok := Defaults().Modes[mode]["enter"]
		if !ok || binding.Kind != BindingCommand || binding.Command != CommandViewActionMenu {
			t.Errorf("%s default for enter = %+v, want a command binding to %q", mode, binding, CommandViewActionMenu)
		}
	}
	cmd, ok := FindCommand(CommandViewActionMenu)
	if !ok || cmd.Desc == "" {
		t.Errorf("FindCommand(%q) = %+v, %v, want a catalogued command with a Desc", CommandViewActionMenu, cmd, ok)
	}
}

// TestKeyBarGapDefaults pins the key-bar-first default bindings (mobile compact
// UI, 6/9): a phone key bar sends these named keys without a letter keyboard.
func TestKeyBarGapDefaults(t *testing.T) {
	cases := []struct {
		mode Mode
		key  string
		want CommandID
	}{
		{ModeNormal, "home", CommandNavCursorFirst},
		{ModeNormal, "end", CommandNavCursorLast},
		{ModeDetail, "pgdown", CommandDetailPageDown},
		{ModeDetail, "pgup", CommandDetailPageUp},
		{ModeHelp, "pgdown", CommandHelpScrollDown},
		{ModeHelp, "pgup", CommandHelpScrollUp},
		{ModeError, "enter", CommandErrorRetry},
		{ModeCloseConfirm, "enter", CommandCloseConfirmConfirm},
		{ModeLabelConfirm, "enter", CommandLabelConfirmCreate},
	}
	for _, tc := range cases {
		binding, ok := Defaults().Modes[tc.mode][tc.key]
		if !ok || binding.Kind != BindingCommand || binding.Command != tc.want {
			t.Errorf("%s default for %q = %+v, want a command binding to %q", tc.mode, tc.key, binding, tc.want)
		}
	}
}

// TestKeyBarGapCommands_CataloguedAndMenuHidden pins that the four new ids are
// catalogued with a label, and that the action menu never lists them: they are
// key-press navigation, like the cursor and scroll commands they extend.
func TestKeyBarGapCommands_CataloguedAndMenuHidden(t *testing.T) {
	for _, id := range []CommandID{CommandNavCursorFirst, CommandNavCursorLast, CommandDetailPageDown, CommandDetailPageUp} {
		if cmd, ok := FindCommand(id); !ok || cmd.Desc == "" {
			t.Errorf("FindCommand(%q) = %+v, %v, want a catalogued command with a Desc", id, cmd, ok)
		}
		if ShownInActionMenu(id) {
			t.Errorf("ShownInActionMenu(%q) = true, want false", id)
		}
	}
}
