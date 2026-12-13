package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/matteobortolazzo/lazyboards/internal/action"
	"github.com/matteobortolazzo/lazyboards/internal/config"
	"github.com/matteobortolazzo/lazyboards/internal/debuglog"
	gitutil "github.com/matteobortolazzo/lazyboards/internal/git"
)

// dispatchActionWithAlt dispatches act, entering comment mode first when Alt
// was held and the action's template uses {comment} (the Alt+key comment
// overload). For a key sequence the Alt flag is sticky (keymap_dispatch.go's
// pendingSeqAlt), but Alt held on a non-final key only reaches here when
// every binding under that prefix is an inline action (altFallbackEligible);
// under a mixed prefix the Alt keystroke resolves to nothing rather than
// firing a built-in. The final key is the reliable place to hold Alt.
func (b Board) dispatchActionWithAlt(act config.Action, alt bool) (tea.Model, tea.Cmd) {
	if alt && strings.Contains(act.Template(), "{comment}") {
		// Resolve the pending card (if card-scope or pr-scope) before
		// touching any state, so a "no card visible" refusal leaves b
		// untouched.
		var pendingCard Card
		if act.Scope != "board" {
			if len(b.visibleCards()) == 0 {
				return b, nil
			}
			pendingCard = b.selectedCard()
		}
		ci := textinput.New()
		ci.Placeholder = "Comment..."
		ci.CharLimit = 2000
		b.comment = commentState{
			input:             ci,
			pendingAction:     act,
			pendingCard:       pendingCard,
			boardScope:        act.Scope == "board",
			prScope:           act.Scope == "pr",
			fromDetailFocused: b.detailFocused,
		}
		b.detailFocused = false
		b.mode = commentMode
		b.statusBar.SetActionHints(b.commentHints())
		return b, b.comment.input.Focus()
	}
	// No Alt, or Alt on an action without {comment} -- execute normally.
	return b.dispatchResolvedAction(act)
}

// prScopeUnavailable reports whether act is scope: pr but the currently
// selected card has no linked PRs to run it against. This is the single
// shared dispatch-time pr gate consulted by both dispatchBinding
// (keymap_dispatch.go, normal-mode/detail registry dispatch) and
// closeGitMenuAndDispatch (update.go, the Git Menu's inline-action dispatch)
// so both entry paths refuse a 0-linked-PR pr-scope action identically and
// silently, before handlePRActionKeyWithComment's case 0 (defensive-only) is
// ever reached. config.DefaultScope normalizes an empty Scope to "card" so a
// hand-built Scope: "" fixture can't slip past this gate.
func (b Board) prScopeUnavailable(act config.Action) bool {
	return config.DefaultScope(act.Scope) == "pr" && len(b.selectedCard().LinkedPRs) == 0
}

// dispatchResolvedAction runs act against the currently selected card (or the
// whole board for board scope), applying the same scope gating used by both
// the plain-key and Alt+key custom-action dispatch paths.
func (b Board) dispatchResolvedAction(act config.Action) (tea.Model, tea.Cmd) {
	if act.Scope == "board" {
		return b.handleBoardActionKey(act)
	}
	if len(b.visibleCards()) == 0 {
		return b, nil
	}
	if act.Scope == "pr" {
		return b.handlePRActionKey(act, b.selectedCard())
	}
	return b.handleActionKey(act, b.selectedCard())
}

// dispatchExpandedAction expands act's URL/command template with vars and
// executes it (url -> OpenURL, shell -> runShellCmd). This is the shared leaf
// dispatch shared by every action scope (card, board, pr).
func (b Board) dispatchExpandedAction(act config.Action, vars map[string]string) (tea.Model, tea.Cmd) {
	switch act.Type {
	case "url":
		urlVars := action.BuildURLSafeVars(vars)
		expanded := action.ExpandTemplate(act.URL, urlVars)
		if err := b.executor.OpenURL(expanded); err != nil {
			cmd := b.statusBar.SetTimedMessage("Error: "+err.Error(), StatusError, statusMessageDuration)
			return b, cmd
		}
		return b, nil
	case "shell":
		shellVars := action.BuildShellSafeVars(vars)
		expanded := action.ExpandTemplate(act.Command, shellVars)
		// window:/cwd: are expanded from the RAW variable map and escaped as
		// whole tokens by action.TmuxNewWindow/WithDir. Using shellVars here
		// would double-escape them: their values are single arguments
		// lazyboards assembles itself, not fragments of a command line the
		// user wrote.
		cwd := action.ExpandTemplate(act.Cwd, vars)
		if act.Window != "" {
			window := action.ExpandTemplate(act.Window, vars)
			// A board running directly in a Herdr pane opens a Herdr tab;
			// tmux nested inside Herdr reports herdrHost false and keeps
			// the tmux path below.
			if b.herdrHost {
				cmd := b.statusBar.SetTimedMessage("Running...", StatusInfo, longStatusMessageDuration)
				return b, tea.Batch(cmd, openHerdrTabCmd(window, cwd, expanded, act.Focus))
			}
			if !insideTmux() {
				cmd := b.statusBar.SetTimedMessage("Not inside tmux or Herdr: window actions need one", StatusError, statusMessageDuration)
				return b, cmd
			}
			cmd := b.statusBar.SetTimedMessage("Running...", StatusInfo, longStatusMessageDuration)
			return b, tea.Batch(cmd, runShellCmd(b.executor, action.TmuxNewWindow(window, cwd, expanded, act.Focus)))
		}
		expanded = action.WithDir(cwd, expanded)
		if act.Terminal {
			// No "Running..." message: the board is about to be suspended,
			// and the command's own output is what the user watches instead.
			return b, runShellTerminalCmd(b.executor, expanded)
		}
		cmd := b.statusBar.SetTimedMessage("Running...", StatusInfo, longStatusMessageDuration)
		return b, tea.Batch(cmd, runShellCmd(b.executor, expanded))
	}
	// Defensive-only: validateActionValue (internal/config/config.go) rejects
	// any action.Type other than "url"/"shell" at config load time, so this
	// branch is unreachable from a validated config. It exists to surface
	// feedback (instead of silently no-oping) if a hand-built fixture ever
	// bypasses that validation.
	debuglog.Errorf("action %q has unresolved type %q (config validation bypassed)", act.Name, act.Type)
	cmd := b.statusBar.SetTimedMessage("Unknown action type", StatusWarning, statusMessageDuration)
	return b, cmd
}

func (b Board) handleActionKeyWithComment(act config.Action, card Card, comment string) (tea.Model, tea.Cmd) {
	labelNames := make([]string, len(card.Labels))
	for i, l := range card.Labels {
		labelNames[i] = l.Name
	}
	window := b.resolveWindowName(card.Number, card.Title)
	vars := action.BuildTemplateVars(card.Number, card.Title, labelNames, b.repoOwner, b.repoName, b.providerName, b.sessionMaxLen, comment, window)
	return b.dispatchExpandedAction(act, vars)
}

func (b Board) handleBoardActionKeyWithComment(act config.Action, comment string) (tea.Model, tea.Cmd) {
	vars := action.BuildBoardTemplateVars(b.repoOwner, b.repoName, b.providerName, comment)
	return b.dispatchExpandedAction(act, vars)
}

// runPRAction is the leaf dispatcher for a scope: pr action against a
// specific card and one of its linked PRs. It layers PR-specific template
// variables on top of the card-scope base vars, then dispatches through
// dispatchExpandedAction like every other scope.
func (b Board) runPRAction(act config.Action, card Card, pr LinkedPR, comment string) (tea.Model, tea.Cmd) {
	labelNames := make([]string, len(card.Labels))
	for i, l := range card.Labels {
		labelNames[i] = l.Name
	}
	window := b.resolveWindowName(card.Number, card.Title)
	baseVars := action.BuildTemplateVars(card.Number, card.Title, labelNames, b.repoOwner, b.repoName, b.providerName, b.sessionMaxLen, comment, window)
	return b.runPRActionWithVars(act, pr, baseVars)
}

// runPRActionWithVars layers the PR-specific template variables (including
// on-demand {pr_worktree} resolution) on top of baseVars and dispatches act.
// Shared by runPRAction (card-derived base vars) and the PR list modal's
// card-less dispatch path.
func (b Board) runPRActionWithVars(act config.Action, pr LinkedPR, baseVars map[string]string) (tea.Model, tea.Cmd) {
	prWorktree := ""
	if strings.Contains(act.Template(), "{pr_worktree}") {
		var err error
		prWorktree, err = b.resolvePRWorktree(pr.Branch)
		if err != nil {
			cmd := b.statusBar.SetTimedMessage("Error: "+err.Error(), StatusError, statusMessageDuration)
			return b, cmd
		}
	}
	vars := action.BuildPRTemplateVars(baseVars, pr.Number, pr.Title, pr.URL, pr.Branch, prWorktree)
	return b.dispatchExpandedAction(act, vars)
}

// runPRListAction dispatches act (already resolved through the pr_list
// registry table and scope-gated to scope: pr by handlePRListModeKey, Q2)
// against the selected PR row in the PR list modal. Rows linked to a board
// card dispatch with the same full card+PR template variables as a
// normal-mode scope: pr action; unlinked rows expand the card-derived
// variables ({number}, {title}, {tags}, {session}, {window}) to empty
// strings since there is no card to derive them from. The modal stays open
// so several PRs can be acted on in a row.
func (b Board) runPRListAction(act config.Action) (tea.Model, tea.Cmd) {
	if len(b.prList.entries) == 0 || b.prList.cursor >= len(b.prList.entries) {
		return b, nil
	}
	entry := b.prList.entries[b.prList.cursor]

	if entry.cardNumber != 0 {
		if ci, i, ok := b.findCard(entry.cardNumber); ok {
			return b.runPRAction(act, b.Columns[ci].Cards[i], entry.pr, "")
		}
	}

	baseVars := action.BuildTemplateVars(0, "", nil, b.repoOwner, b.repoName, b.providerName, b.sessionMaxLen, "", "")
	for _, cardVar := range []string{"number", "title", "tags", "session", "window"} {
		baseVars[cardVar] = ""
	}
	return b.runPRActionWithVars(act, entry.pr, baseVars)
}

// resolvePRWorktree returns the registered worktree for branch. Git's
// porcelain output is used instead of assuming a project-specific directory
// convention.
func (b Board) resolvePRWorktree(branch string) (string, error) {
	stdout, stderr, err := b.executor.RunShellOutput("git worktree list --porcelain")
	if err != nil {
		detail := strings.TrimSpace(stderr)
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("could not list Git worktrees: %s", detail)
	}
	worktree := gitutil.WorktreeForBranch(stdout, branch)
	if worktree == "" {
		return "", fmt.Errorf("no Git worktree found for branch %q", branch)
	}
	return worktree, nil
}

// handlePRActionKeyWithComment implements the full 0/1/2+ linked-PR
// precedence for a scope: pr action, mirroring handlePROpenKey (the
// built-in "p" key's precedence anchor):
//   - 0 PRs: no-op (defensive; prScopeUnavailable's shared pr-scope gate,
//     consulted by both dispatchBinding (keymap_dispatch.go) and
//     closeGitMenuAndDispatch (update.go), should already refuse this before
//     it ever reaches here).
//   - 1 PR: runs the action immediately against that PR's data.
//   - 2+ PRs: stashes the action (and any comment) as pendingPRAction and
//     opens prPickerMode; the picker's Enter key consumes it.
func (b Board) handlePRActionKeyWithComment(act config.Action, card Card, comment string) (tea.Model, tea.Cmd) {
	switch len(card.LinkedPRs) {
	case 0:
		debuglog.Errorf("scope:pr action %q dispatched against a card with 0 linked PRs (dispatchBinding's pr-scope gate bypassed)", act.Name)
		cmd := b.statusBar.SetTimedMessage("No linked PRs", StatusWarning, statusMessageDuration)
		return b, cmd
	case 1:
		return b.runPRAction(act, card, card.LinkedPRs[0], comment)
	default:
		b.pendingPRAction = &pendingPRAction{action: act, comment: comment}
		b.prPickerIndex = 0
		b.mode = prPickerMode
		b.statusBar.SetActionHints(b.prPickerHints())
		return b, nil
	}
}

func (b Board) handlePRActionKey(act config.Action, card Card) (tea.Model, tea.Cmd) {
	return b.handlePRActionKeyWithComment(act, card, "")
}

func (b Board) handleActionKey(act config.Action, card Card) (tea.Model, tea.Cmd) {
	return b.handleActionKeyWithComment(act, card, "")
}

func (b Board) handleBoardActionKey(act config.Action) (tea.Model, tea.Cmd) {
	return b.handleBoardActionKeyWithComment(act, "")
}
