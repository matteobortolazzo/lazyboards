package keymap

// Command ids for the git panel and dispatch modal surfaces cataloged by
// #508 PR 1, plus the action menu's four (mobile compact UI 3/9). The git panel's six lazygit-style action keys (P/p/f/m/s/S) are
// not commands -- they resolve to inline Action bindings seeded from
// config.DefaultGitActions(), duplicated as literals in defaults_panel.go
// since internal/keymap must not import internal/config (binding.go).
const (
	CommandGitPanelClose CommandID = "git_panel.close"
	CommandGitPanelRun   CommandID = "git_panel.run"
	CommandGitPanelNext  CommandID = "git_panel.next"
	CommandGitPanelPrev  CommandID = "git_panel.prev"

	CommandActionMenuClose CommandID = "action_menu.close"
	CommandActionMenuRun   CommandID = "action_menu.run"
	CommandActionMenuNext  CommandID = "action_menu.next"
	CommandActionMenuPrev  CommandID = "action_menu.prev"

	CommandDispatchClose        CommandID = "dispatch.close"
	CommandDispatchToggleEnroll CommandID = "dispatch.toggle_enroll"
	CommandDispatchOnce         CommandID = "dispatch.once"
	CommandDispatchToggleLoop   CommandID = "dispatch.toggle_loop"
	CommandDispatchConfirmLoop  CommandID = "dispatch.confirm_loop"
	CommandDispatchCancelLoop   CommandID = "dispatch.cancel_loop"
)

// panelCommands is the Command catalogue entries for the git panel and
// dispatch modal. catalog.go merges this into the package-level catalog.
var panelCommands = []Command{
	{CommandGitPanelClose, "Cancel"},
	{CommandGitPanelRun, "Run"},
	{CommandGitPanelNext, "Navigate"},
	{CommandGitPanelPrev, "Navigate"},

	{CommandActionMenuClose, "Cancel"},
	{CommandActionMenuRun, "Run"},
	{CommandActionMenuNext, "Navigate"},
	{CommandActionMenuPrev, "Navigate"},

	{CommandDispatchClose, "Close"},
	{CommandDispatchToggleEnroll, "Enroll/Unenroll"},
	{CommandDispatchOnce, "Dispatch once"},
	{CommandDispatchToggleLoop, "Toggle loop on/off (all enrolled repos)"},
	{CommandDispatchConfirmLoop, "Confirm loop toggle"},
	{CommandDispatchCancelLoop, "Cancel loop toggle"},
}
