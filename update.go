package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/matteobortolazzo/lazyboards/internal/action"
	"github.com/matteobortolazzo/lazyboards/internal/config"
	"github.com/matteobortolazzo/lazyboards/internal/debuglog"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
	"github.com/matteobortolazzo/lazyboards/internal/sysstat"
)

func (b Board) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Persist the stack of any panic in the update loop before BubbleTea's
	// recovery restores the terminal and wipes it from view. RecoverCrash
	// re-panics, so BubbleTea's own handling is unchanged.
	defer debuglog.RecoverCrash("Update")

	switch msg := msg.(type) {
	case clearStatusMsg:
		b.statusBar.ClearMessage()
		return b, nil

	case updateCheckMsg:
		if msg.err == nil && versionNewer(appVersion(), msg.latest) {
			b.statusBar.SetStickyMessage(
				"Update available: "+appVersion()+" → "+msg.latest+" · run go install github.com/matteobortolazzo/lazyboards@latest",
				StatusInfo,
			)
		}
		return b, nil

	case refreshTickMsg:
		return b.handleRefreshTick(msg)

	case cleanupFollowUpTickMsg:
		return b.handleCleanupFollowUpTick(msg)

	case herdrFocusMsg:
		cmd := b.statusBar.SetTimedMessage(msg.message, msg.level, statusMessageDuration)
		if msg.locator != "" {
			b.statusBar.focusLocator = sanitizeSingleLine(msg.locator)
			b.clampScrollOffset()
		}
		return b, cmd

	case herdrSnapshotMsg:
		if msg.err != nil && !b.herdrUnavailable {
			debuglog.Errorf("Herdr agent list: %v", msg.err)
		}
		b.herdrUnavailable = msg.err != nil
		b.agentSnapshot = msg.snapshot
		b.refreshAgentList()
		if b.herdrWatcher == nil {
			return b, nil
		}
		return b, readHerdrAgents(b.herdrWatcher)

	case agentSnapshotMsg:
		if b.herdrHost {
			b.cenciSnapshot = msg.snapshot
		} else {
			b.agentSnapshot = msg.snapshot
		}
		// Reset the backoff to the zero sentinel so the ladder restarts at the
		// initial delay (1s) on the next error, not a doubled value.
		b.agentBackoff = 0
		// A successful read means the watcher is healthy again: reset the
		// consecutive-error counter so a future error is treated as the first
		// (tolerated) strike, not a continuation of a prior run of errors.
		b.cenciWatchConsecutiveErrors = 0
		b.refreshAgentList()
		b.statusBar.SetDispatchStatus(formatDispatchSegment(msg.snapshot.Dispatch))
		if b.cenciWatcher == nil {
			return b, nil
		}
		return b, subscribeCenciWatchCmd(b.cenciWatcher)

	case cenciWatchErrorMsg:
		b.cenciWatchConsecutiveErrors++
		if b.cenciWatchConsecutiveErrors == 1 {
			b.refreshAgentList()
		}
		debuglog.Errorf("cenci: %v", msg.err)
		if b.cenciWatchConsecutiveErrors >= cenciWatchClearThreshold {
			b.statusBar.SetDispatchStatus("")
		}
		if b.agentBackoff <= 0 {
			b.agentBackoff = cenciWatchInitialBackoff
		} else {
			b.agentBackoff *= 2
			if b.agentBackoff > cenciWatchMaxBackoff {
				b.agentBackoff = cenciWatchMaxBackoff
			}
		}
		cmd := b.scheduleCenciWatchRetry()
		return b, cmd

	case cenciWatchRetryMsg:
		if b.cenciWatcher == nil {
			return b, nil
		}
		return b, subscribeCenciWatchCmd(b.cenciWatcher)

	case gitStatusMsg:
		if msg.err != nil {
			b.statusBar.SetGitStatus("")
			return b, nil
		}
		b.statusBar.SetGitStatus(formatGitSegment(msg.status))
		return b, nil

	case gitStatusTickMsg:
		if b.gitReader == nil {
			return b, nil
		}
		return b, tea.Batch(fetchGitStatusCmd(b.gitReader, "."), scheduleGitStatusTick(b))

	case sysUsageMsg:
		return b.handleSysUsage(msg), nil

	case sysUsageTickMsg:
		if b.sysReader == nil {
			return b, nil
		}
		return b, tea.Batch(fetchSysUsageCmd(b.sysReader), scheduleSysUsageTick(b))

	case boardFetchedMsg:
		if b.mode == trustConfirmMode {
			// Defensive pin, not the actual fix: Init() returns nil while
			// mode == trustConfirmMode (model.go), so fetchBoardCmd is never
			// issued and this message should be structurally unreachable in
			// production. Guarding the call site (rather than patching
			// handleBoardFetched's own unconditional b.mode = normalMode,
			// update.go) keeps that shared, every-refresh-cycle function
			// untouched while still pinning the invariant if the guard above
			// is ever weakened.
			return b, nil
		}
		return b.handleBoardFetched(msg)

	case openPRsMsg:
		return b.handleOpenPRsFetched(msg)

	case milestonesFetchedMsg:
		return b.handleMilestonesFetched(msg)

	case boardFetchErrorMsg:
		if b.refreshing {
			b.refreshing = false
			cmd := b.statusBar.SetTimedMessage("Refresh failed: "+provider.SanitizeError(msg.err), StatusError, statusMessageDuration)
			if tickCmd := b.scheduleRefreshTick(); tickCmd != nil {
				cmd = tea.Batch(cmd, tickCmd)
			}
			return b, cmd
		}
		b.mode = errorMode
		// provider.SanitizeError classifies rate-limit/GitHub errors but
		// falls through to raw err.Error() for anything else, which can
		// carry untrusted server/network text -- flatten before storing so
		// view.go's error screen never renders it raw.
		b.loadErr = sanitizeSingleLine(provider.SanitizeError(msg.err))
		b.statusBar.SetActionHints(b.errorHints())
		return b, nil

	case cardCreatedMsg:
		return b.handleCardCreated(msg)

	case cardCreateErrorMsg:
		// See the boardFetchErrorMsg case above for why this needs
		// sanitizeSingleLine.
		b.validationErr = sanitizeSingleLine(provider.SanitizeError(msg.err))
		b.mode = createMode
		b.recalcCreateInputs()
		cmd := b.create.titleInput.Focus()
		b.create.labelInput.Blur()
		return b, cmd

	case configSavedMsg:
		if b.config.firstLaunch {
			b.config.configSaved = true
			return b, tea.Quit
		}
		return b.handleConfigSaved(msg)

	case configSaveErrorMsg:
		// See the boardFetchErrorMsg case above for why this needs
		// sanitizeSingleLine.
		b.validationErr = sanitizeSingleLine(provider.SanitizeError(msg.err))
		b.mode = configMode
		return b, nil

	case trustAcceptedMsg:
		return b.handleTrustAccepted(msg)

	case trustAcceptErrorMsg:
		// Stays in trustConfirmMode: the store write (or the reload against
		// it) failed, so the board must not proceed half-reloaded. The user
		// can retry 't' or fall back to 's'/esc.
		cmd := b.statusBar.SetTimedMessage("Trust error: "+sanitizeSingleLine(msg.err.Error()), StatusError, statusMessageDuration)
		return b, cmd

	case sortOrderSavedMsg:
		// Persisting the sort direction is background bookkeeping — success
		// is silent, so 'u' doesn't post a status message on every press.
		return b, nil

	case sortOrderSaveErrorMsg:
		// The board is already re-sorted; only the "remember this" half
		// failed, so say exactly that rather than implying the sort broke.
		return b, b.statusBar.SetTimedMessage(
			fmt.Sprintf("Could not save sort order: %s", provider.SanitizeError(msg.err)),
			StatusError, statusMessageDuration)

	case filtersSavedMsg:
		// Like sortOrderSavedMsg: bookkeeping, silent on success.
		return b, nil

	case filtersSaveErrorMsg:
		// The in-memory filters are untouched; only the "remember this" half
		// failed.
		return b, b.statusBar.SetTimedMessage(
			"Could not save filters: "+sanitizeSingleLine(provider.SanitizeError(msg.err)),
			StatusError, statusMessageDuration)

	case actionResultMsg:
		level := StatusSuccess
		if !msg.success {
			level = StatusError
		}
		cmd := b.statusBar.SetTimedMessage(msg.message, level, statusMessageDuration)
		// Broad refresh (per plan Q2): re-read git status after every successful
		// action, not just actions tagged as git-related.
		if msg.success && b.gitReader != nil {
			cmd = tea.Batch(cmd, fetchGitStatusCmd(b.gitReader, "."))
		}
		return b, cmd

	case cleanupResultMsg:
		if msg.count == 0 {
			return b, nil
		}
		if msg.failed > 0 {
			text := "Cleanup failed: " + msg.firstErr
			if more := msg.failed - 1; more > 0 {
				text += fmt.Sprintf(" (+%d more)", more)
			}
			cmd := b.statusBar.SetTimedMessage(text, StatusError, statusMessageDuration)
			return b, cmd
		}
		cmd := b.statusBar.SetTimedMessage(fmt.Sprintf("Cleaned up %d sessions", msg.count), StatusSuccess, statusMessageDuration)
		return b, cmd

	case dispatchStatusMsg:
		b.dispatch.loading = false
		if msg.err != "" {
			b.dispatch.err = msg.err
			return b, nil
		}
		b.dispatch.repo = msg.repo
		b.dispatch.dir = msg.dir
		b.dispatch.enrolled = msg.enrolled
		b.dispatch.err = ""
		b.dispatch.loop = msg.loop
		if msg.loop == nil {
			b.dispatch.loopErr = "cenci version too old for loop status — upgrade to use this feature"
		} else {
			b.dispatch.loopErr = ""
		}
		return b, nil

	case dispatchEnrollMsg:
		if msg.err != "" {
			b.dispatch.loading = false
			b.dispatch.err = msg.err
			return b, nil
		}
		// enroll/unenroll only reports exit status; re-query status to get the
		// authoritative enrolled state. Keep loading=true until that lands.
		return b, queryDispatchStatusCmd(b.executor)

	case dispatchRunMsg:
		b.dispatch.running = false
		if msg.err != "" {
			b.dispatch.err = msg.err
		} else {
			b.dispatch.lastResult = msg.result
			b.dispatch.lastLines = msg.lines
		}
		return b, nil

	case dispatchLoopToggleMsg:
		if msg.err != "" {
			b.dispatch.loading = false
			b.dispatch.err = msg.err
			return b, nil
		}
		// The toggle only reports exit status; re-query for the authoritative
		// loop state. Keep loading=true until that lands (mirrors dispatchEnrollMsg).
		return b, queryDispatchStatusCmd(b.executor)

	case spinner.TickMsg:
		if b.mode == loadingMode || b.mode == creatingMode || b.refreshing {
			var cmd tea.Cmd
			b.spinner, cmd = b.spinner.Update(msg)
			return b, cmd
		}
		return b, nil

	case editorFinishedMsg:
		return b.handleEditorFinished(msg)

	case cardUpdatedMsg:
		return b.handleCardUpdated(msg)

	case cardUpdateErrorMsg:
		cmd := b.statusBar.SetTimedMessage("Update error: "+provider.SanitizeError(msg.err), StatusError, statusMessageDuration)
		return b, cmd

	case labelCreatedMsg:
		return b.handleLabelCreated()

	case labelCreateErrorMsg:
		// An "already exists" result is benign: the label is present in the repo,
		// so treat it as a successful creation and continue the card update.
		if errors.Is(msg.err, provider.ErrLabelExists) {
			return b.handleLabelCreated()
		}
		b.mode = normalMode
		cmd := b.statusBar.SetTimedMessage("Error: "+provider.SanitizeError(msg.err), StatusError, statusMessageDuration)
		return b, cmd

	case assigneesUpdatedMsg:
		return b.handleAssigneesUpdated(msg)

	case assigneesUpdateErrorMsg:
		cmd := b.statusBar.SetTimedMessage("Assign error: "+provider.SanitizeError(msg.err), StatusError, statusMessageDuration)
		return b, cmd

	case cardClosedMsg:
		return b.handleCardClosed(msg)

	case cardCloseErrorMsg:
		b.mode = normalMode
		cmd := b.statusBar.SetTimedMessage("Close error: "+provider.SanitizeError(msg.err), StatusError, statusMessageDuration)
		return b, cmd

	case deleteCommentPostedMsg:
		return b, deleteCardCmd(b.provider, msg.card, true)

	case deleteCommentErrorMsg:
		b.mode = normalMode
		cmd := b.statusBar.SetTimedMessage("Comment error: "+provider.SanitizeError(msg.err), StatusError, statusMessageDuration)
		return b, cmd

	case cardDeletedMsg:
		return b.handleCardDeleted(msg)

	case cardDeleteErrorMsg:
		b.mode = normalMode
		if msg.commentPosted {
			cmd := b.statusBar.SetTimedMessage("Comment posted, but delete failed: "+provider.SanitizeError(msg.err), StatusError, longStatusMessageDuration)
			return b, cmd
		}
		cmd := b.statusBar.SetTimedMessage("Delete error: "+provider.SanitizeError(msg.err), StatusError, statusMessageDuration)
		return b, cmd

	case tea.MouseMsg:
		if !b.mouseEnabled {
			return b, nil
		}
		return b.handleMouseMsg(msg)

	case tea.KeyMsg:
		// ctrl+c always quits regardless of mode. This pre-check is also the
		// only quit path for loadingMode/creatingMode specifically: those
		// two modes have no keymap.Mode constant and return b, nil
		// immediately below, before any handler runs -- so the shared
		// universalDispatch seam (keymap_dispatch.go, #589's dispatch-layer
		// source of truth for app.quit) structurally cannot reach them.
		// Removing this pre-check would strand a user with no way to quit
		// during the initial board fetch.
		if msg.String() == "ctrl+c" {
			return b, tea.Quit
		}

		// Any keypress dismisses the sticky update-available notice, without
		// swallowing the key -- its own normal action still runs below.
		b.statusBar.ClearStickyMessage()

		// Dismiss a full-screen locator before accepting board actions.
		// The active keymap still decides which binding quits.
		if b.focusResultOnly() {
			b.statusBar.ClearMessage()
			b.cancelPendingInput()
			mode := keymap.ModeNormal
			if b.detailFocused {
				mode = keymap.ModeDetail
			}
			result := b.keys.Lookup(mode, b.activeColumnTitle(), keymap.Sequence{keymap.Key(msg.String())})
			cmd, _ := b.universalDispatch(result.Binding)
			return b, cmd
		}

		switch b.mode {
		case loadingMode, creatingMode:
			return b, nil
		case errorMode:
			return b.handleErrorModeKey(msg)
		case createMode:
			return b.handleCreateModeKey(msg)
		case configMode:
			return b.handleConfigModeKey(msg)
		case prPickerMode:
			return b.handlePRPickerModeKey(msg)
		case searchMode:
			return b.handleSearchModeKey(msg)
		case helpMode:
			return b.handleHelpModeKey(msg)
		case labelConfirmMode:
			return b.handleLabelConfirmModeKey(msg)
		case closeConfirmMode:
			return b.handleCloseConfirmModeKey(msg)
		case trustConfirmMode:
			return b.handleTrustConfirmModeKey(msg)
		case commentMode:
			return b.handleCommentModeKey(msg)
		case deleteMode:
			return b.handleDeleteModeKey(msg)
		case filterMode:
			return b.handleFilterModeKey(msg)
		case filterSearchMode:
			return b.handleFilterSearchModeKey(msg)
		case assignMode:
			return b.handleAssignModeKey(msg)
		case gitPanelMode:
			return b.handleGitPanelKey(msg)
		case prListMode:
			return b.handlePRListModeKey(msg)
		case milestoneListMode:
			return b.handleMilestoneListModeKey(msg)
		case agentListMode:
			return b.handleAgentListModeKey(msg)
		case dispatchMode:
			return b.handleDispatchModeKey(msg)
		case actionMenuMode:
			return b.handleActionMenuKey(msg)
		default:
			return b.handleNormalModeKey(msg)
		}

	case tea.WindowSizeMsg:
		b.Width = msg.Width
		b.Height = msg.Height
		b.syncModalInputWidths()
		var cmd tea.Cmd
		if b.mode == createMode {
			b.recalcCreateInputs()
			// Reset viewport after height change (see keystroke path comment).
			_ = b.create.titleInput.View()
			b.create.titleInput, cmd = b.create.titleInput.Update(nil)
		}
		if len(b.Columns) > 0 {
			b.clampScrollOffset()
		}
		return b, cmd
	}
	return b, nil
}

// handleSysUsage applies one host CPU/memory read to the status bar (#677).
// The CPU percentage needs two samples, so the first read only stores the
// baseline and leaves the segment hidden -- never "cpu 0%". A read error hides
// the segment silently (no status message, like gitStatusMsg) but keeps the
// baseline, so the next successful read shows the segment again straight away.
// A non-advancing total (counter reset, e.g. after suspend) leaves the rendered
// segment as it is and rebases on the new sample. The tick chain is untouched:
// it is driven by sysUsageTickMsg alone. resetRepoScopedState never clears this
// segment -- host usage is not repo-scoped.
func (b Board) handleSysUsage(msg sysUsageMsg) Board {
	if msg.err != nil {
		b.statusBar.ClearSysUsage()
		return b
	}
	sample := msg.sample
	prev := b.sysPrevSample
	b.sysPrevSample = &sample
	if prev == nil {
		return b
	}
	pct, ok := sysstat.CPUPercent(*prev, sample)
	if !ok {
		return b
	}
	b.statusBar.SetSysUsage(sysstat.NewUsage(pct, sample))
	return b
}

func (b Board) handleRefreshTick(msg refreshTickMsg) (tea.Model, tea.Cmd) {
	if msg.gen != b.refreshTickGen {
		return b, nil
	}
	if b.refreshInterval <= 0 {
		return b, nil
	}
	if b.mode != normalMode || b.refreshing {
		// scheduleRefreshTick mutates b (generation bump), so it must run in
		// its own statement: in `return b, b.scheduleRefreshTick()` Go does not
		// specify whether b is copied before or after the call.
		cmd := b.scheduleRefreshTick()
		return b, cmd
	}
	b.refreshing = true
	return b, tea.Batch(b.spinner.Tick, fetchBoardCmd(b.provider, b.metadataDue()))
}

// scheduleRefreshTick starts the next periodic refresh timer and bumps
// refreshTickGen, which invalidates any previously scheduled tick so only one
// timer chain ever exists. The bump happens even when auto-refresh is off.
// Callers must invoke it as its own statement before returning b.
func (b *Board) scheduleRefreshTick() tea.Cmd {
	b.refreshTickGen++
	if b.refreshInterval <= 0 {
		return nil
	}
	gen := b.refreshTickGen
	return tea.Tick(b.refreshInterval, func(time.Time) tea.Msg {
		return refreshTickMsg{gen: gen}
	})
}

// cleanupFollowUpDelay is how long after a fetch that left a departure on the
// Guard C/D debounce the confirming follow-up fetch runs. Hardcoded (no config
// surface), like the circuit-breaker thresholds.
const cleanupFollowUpDelay = 10 * time.Second

// scheduleCleanupFollowUp cancels any outstanding follow-up tick by bumping
// followUpGen and, when a departure is pending confirmation, schedules a new
// one. It runs regardless of refreshInterval. Callers must invoke it as its
// own statement before returning b.
func (b *Board) scheduleCleanupFollowUp(pending bool) tea.Cmd {
	b.followUpGen++
	if !pending {
		return nil
	}
	debuglog.Log("cleanup: follow-up fetch scheduled")
	gen := b.followUpGen
	return tea.Tick(b.followUpDelay, func(time.Time) tea.Msg {
		return cleanupFollowUpTickMsg{gen: gen}
	})
}

// handleCleanupFollowUpTick runs the confirming fetch for a pending cleanup
// departure. Check order matters: a stale tick does nothing; a tick that finds
// a fetch in flight is dropped (that fetch's result re-runs detectDepartures
// and schedules a new follow-up if one is still needed); outside normal mode
// it reschedules without fetching, mirroring handleRefreshTick's mode gating.
func (b Board) handleCleanupFollowUpTick(msg cleanupFollowUpTickMsg) (tea.Model, tea.Cmd) {
	if msg.gen != b.followUpGen {
		return b, nil
	}
	if b.refreshing {
		debuglog.Log("cleanup: follow-up fetch dropped: fetch in flight")
		return b, nil
	}
	if b.mode != normalMode {
		cmd := b.scheduleCleanupFollowUp(true)
		return b, cmd
	}
	b.refreshing = true
	return b, tea.Batch(b.spinner.Tick, fetchBoardCmd(b.provider, b.metadataDue()))
}

// scheduleCenciWatchRetry returns a tea.Cmd that fires an cenciWatchRetryMsg
// after the current backoff duration, so the watcher can be re-subscribed.
func (b Board) scheduleCenciWatchRetry() tea.Cmd {
	return tea.Tick(b.agentBackoff, func(time.Time) tea.Msg {
		return cenciWatchRetryMsg{}
	})
}

// filterNoMatchesMessage renders the active-filter no-matches warning with
// board.filter's currently bound key, resolved against the effective
// normal-mode table for the active column. When board.filter is unbound the
// instruction clause is dropped entirely rather than advertising a dead key.
func (b Board) filterNoMatchesMessage() string {
	entries := b.keys.Entries(keymap.ModeNormal, b.activeColumnTitle())
	key := commandInstructionKey(entries, keymap.CommandBoardFilter)
	if key == "" {
		return "Filter has no matches"
	}
	return fmt.Sprintf("Filter has no matches — press %s to open the filter picker", key)
}

// handleConfigSaved reloads the board after the config modal writes a new
// provider/repo. A BoardProvider is bound to one owner/repo at construction,
// so when either changed the provider must be rebuilt before fetching --
// reusing the old one re-fetches the previous repository and makes the save
// look like it did nothing. Failures (a malformed identifier, a provider the
// factory can't build) return to configMode with the reason rather than
// leaving the board pointed somewhere the config no longer describes.
func (b Board) handleConfigSaved(msg configSavedMsg) (tea.Model, tea.Cmd) {
	owner, name, ok := splitRepo(msg.repo)
	if !ok {
		b.validationErr = "Repository must be in owner/repo format"
		b.mode = configMode
		return b, nil
	}

	if msg.provider == b.providerName && owner == b.repoOwner && name == b.repoName {
		// Nothing to retarget -- the existing provider already serves this
		// repo, so this is a plain reload.
		b.mode = loadingMode
		return b, tea.Batch(b.spinner.Tick, fetchBoardCmd(b.provider, true))
	}

	if b.providerFactory == nil {
		b.validationErr = "Cannot switch repository at runtime — restart lazyboards to use the saved configuration"
		b.mode = configMode
		return b, nil
	}

	p, err := b.providerFactory(msg.provider, owner, name)
	if err != nil {
		// See the boardFetchErrorMsg case in Update for why this needs
		// sanitizeSingleLine.
		b.validationErr = sanitizeSingleLine(provider.SanitizeError(err))
		b.mode = configMode
		return b, nil
	}

	b.provider = p
	b.providerName = msg.provider
	b.repoOwner = owner
	b.repoName = name
	b.resetRepoScopedState()
	// Restore the new repository's saved filters (#664) and resolved sort
	// direction. resetRepoScopedState stays an in-memory reset that
	// never saves, so the previous repository's entries are untouched;
	// neither restore saves either. b.Columns is still empty here (just
	// cleared above), so the sort direction only takes visible effect once
	// the fetch below completes and handleBoardFetched's sortColumns() call
	// reads the now-updated field.
	b.restoreSavedFilters(msg.savedFilters)
	b.sortNewestFirst = msg.savedSortNewestFirst
	b.mode = loadingMode
	return b, tea.Batch(b.spinner.Tick, fetchBoardCmd(b.provider, true))
}

// handleTrustAccepted applies acceptTrustCmd's successful result (#640):
// unlike handleConfigSaved, which never re-resolves the keymap (config.Save
// only ever changes provider/repo), this is a reload of the keymap and
// column cleanup config -- the two fields config.Load actually changes once
// stripping stops being necessary. b.withKeymap both replaces the active
// table and rebuilds every hint bar, mirroring main.go's own startup
// sequence (config.Load -> config.ResolveKeymap -> board.withKeymap), the
// only other place that exact chain exists. Deliberately does NOT touch
// b.repoOwner/repoName/providerName/provider/defaultActions or call
// resetRepoScopedState -- accepting a trust re-approval is not a repo
// retarget, and none of those fields are affected by local-config trust.
func (b Board) handleTrustAccepted(msg trustAcceptedMsg) (tea.Model, tea.Cmd) {
	b = b.withKeymap(msg.keys)
	b.columnConfigs = msg.cfg.Columns
	b.trustConfirm = trustConfirmState{}
	// Defensive: the reload should produce zero Notices now that nothing
	// needs stripping, but handle a residual notice the same way main.go's
	// own startup seeding does rather than assuming it can never happen.
	b.startupWarning = ""
	if len(msg.cfg.Notices) > 0 {
		b.startupWarning = strings.Join(msg.cfg.Notices, "; ")
	}
	b.mode = loadingMode
	return b, b.startupCmds()
}

// resetRepoScopedState drops every piece of board state that describes the
// previously tracked repository, so a switch starts from a clean slate instead
// of mixing the old repo's data into the new one's first fetch.
//
// prevCards matters most: every card of the old repo is absent from the new
// one, so leaving the map in place makes each of them read as a departure and
// fires the columns' cleanup commands against cards that never moved. The
// metadata fields are cleared for the same reason the TTL stamp is -- the new
// repo's collaborators/labels must be re-fetched, not inherited -- and the
// filter/search selections are cleared because they name labels, assignees and
// milestones that only existed in the old repository.
//
// startupWarning is deliberately left alone: it describes how this run's
// config was loaded (e.g. an untrusted-local-config strip notice, #568), not
// the repository being tracked, and it must still reach the status bar on the
// first successful fetch even if that fetch is the one after a repo switch.
func (b *Board) resetRepoScopedState() {
	b.Columns = nil
	b.ActiveTab = 0
	b.prevCards = nil
	b.followUpGen++ // cancels any outstanding cleanup follow-up; prevCards is gone
	b.cleanupBreakerWarning = ""

	b.collaborators = nil
	b.authenticatedUser = ""
	b.repoLabels = nil
	b.lastMetadataFetch = time.Time{}
	b.openPRCount = -1
	b.loadErr = ""

	b.detailFocused = false
	b.detailScrollOffset = 0
	b.prPickerIndex = 0
	b.pendingPRAction = nil
	b.clearPendingSeq()
	b.clearPendingRefs()

	b.searchQuery = ""
	b.searchInput.SetValue("")
	b.filters = nil
	b.filterGroups = nil
	b.filterTab = 0
	b.filterCursor = 0
	b.clearFilterQuery()
	b.refreshFilterStatus()

	b.prList = prListState{}
	b.milestoneList = milestoneListState{}
}

func (b Board) handleBoardFetched(msg boardFetchedMsg) (tea.Model, tea.Cmd) {
	// A refresh can change columns/cards, invalidating a pending key
	// sequence's candidates and its hint bar (which the rebuilt hints below
	// would clobber anyway) -- cancel it.
	b.clearPendingSeq()
	b.clearPendingRefs()

	cols := make([]Column, len(msg.board.Columns))
	for i, pc := range msg.board.Columns {
		cards := make([]Card, len(pc.Cards))
		for j, c := range pc.Cards {
			cards[j] = mapProviderCard(c)
		}
		cols[i] = Column{Title: pc.Title, Cards: cards}
	}

	// Build new card position map and detect departures for cleanup.
	newCards := buildCardMap(cols)
	cleanupCmd, cleanupPending := b.detectDepartures(newCards)
	// Always called (bumps followUpGen to cancel an outstanding follow-up);
	// only returns a Cmd when a Guard C/D deferral is waiting on confirmation.
	followUpCmd := b.scheduleCleanupFollowUp(cleanupPending)
	b.prevCards = newCards

	// Store collaborators if provided (non-fatal error handling).
	if msg.collaboratorErr == nil && msg.collaborators != nil {
		b.collaborators = mapAssignees(msg.collaborators)
	}
	if msg.authenticatedUser != "" {
		b.authenticatedUser = msg.authenticatedUser
	}
	// Store the repo label set (non-fatal). Placed before the refreshing/
	// non-refreshing split so both paths retain it. Guarded on non-nil (like
	// collaborators above), not just labelErr == nil: when a fetch cycle
	// skips metadata (includeMetadata=false), msg.labelErr is nil by zero
	// value too, so without the non-nil check a metadata-skipped refresh
	// would wipe the previously-known label set.
	if msg.labelErr == nil && msg.repoLabels != nil {
		b.repoLabels = msg.repoLabels
	}
	if msg.metadataRequested {
		b.lastMetadataFetch = time.Now()
	}
	// Adopt the repo-wide open-PR total only from a successful listing
	// (openPRsFetched=true covers the legitimate empty list); on a failed or
	// absent fetch the previous count is kept, so the indicator degrades to
	// stale rather than wrong — the same non-fatal treatment as metadata.
	if msg.openPRsFetched {
		b.openPRCount = len(msg.openPRs)
	}

	if b.refreshing {
		// Preserve the selected card (by Number) and the active column's
		// scroll offset. The cursor indexes visibleCards() -- the
		// filter/search-aware list -- so the selection is resolved through
		// it on both sides of the swap, never through the raw col.Cards.
		savedNumber := -1
		savedCursor := 0
		savedScroll := 0
		if len(b.visibleCards()) > 0 {
			savedNumber = b.selectedCard().Number
			savedCursor = b.Columns[b.ActiveTab].Cursor
			savedScroll = b.Columns[b.ActiveTab].ScrollOffset
		}

		b.Columns = cols
		b.sortColumns()
		b.refreshing = false

		// Rebuild filter groups from refreshed data (labels/assignees may have changed).
		b.refreshFilterGroups()

		// Clamp ActiveTab if columns were reduced.
		if b.ActiveTab >= len(b.Columns) {
			b.ActiveTab = len(b.Columns) - 1
			if b.ActiveTab < 0 {
				b.ActiveTab = 0
			}
		}

		// A refresh mid-read must not reset the detail panel's scroll
		// position unless the selected card actually changed underneath it
		// -- otherwise every periodic/manual refresh yanks a reader back to
		// the top of the card they're in the middle of reading.
		sameCardSelected := false
		if b.ActiveTab < len(b.Columns) {
			col := &b.Columns[b.ActiveTab]
			cards := b.visibleCards()
			if savedNumber >= 0 {
				for i, card := range cards {
					if card.Number == savedNumber {
						col.Cursor = i
						sameCardSelected = true
						break
					}
				}
			}
			if !sameCardSelected {
				// The selected card left the view (closed, moved column, or
				// no longer matches): stay at its old position, clamped.
				col.Cursor = savedCursor
				if col.Cursor >= len(cards) {
					col.Cursor = len(cards) - 1
					if col.Cursor < 0 {
						col.Cursor = 0
					}
				}
			}
			// clampScrollOffset below re-validates the restored offset against
			// the refreshed list, pulling it back if the cursor fell out of view.
			col.ScrollOffset = savedScroll
		}
		if !sameCardSelected {
			b.detailScrollOffset = 0
		}

		b.clampScrollOffset()
		b.rebuildNormalHints()
		b.restoreFocusHints()

		// Show no-matches hint if filter is active and zero cards match across all columns.
		var cmd tea.Cmd
		if b.hasActiveFilters() && b.totalFilteredCards() == 0 {
			cmd = b.statusBar.SetTimedMessage(b.filterNoMatchesMessage(), StatusWarning, statusMessageDuration)
		} else {
			cmd = b.statusBar.SetTimedMessage("Board refreshed", StatusSuccess, statusMessageDuration)
		}
		if b.cleanupBreakerWarning != "" {
			// Applied after the refreshed/filter message above so it isn't
			// clobbered -- SetTimedMessage mutates the status bar synchronously.
			cmd = b.statusBar.SetTimedMessage(b.cleanupBreakerWarning, StatusWarning, statusMessageDuration)
			b.cleanupBreakerWarning = ""
		}
		if b.startupWarning != "" {
			// Applied last so it isn't clobbered by the messages above --
			// SetTimedMessage mutates the status bar synchronously.
			cmd = b.statusBar.SetTimedMessage(b.startupWarning, StatusWarning, statusMessageDuration)
			b.startupWarning = ""
		}
		if cleanupCmd != nil {
			cmd = tea.Batch(cmd, cleanupCmd)
		}
		if followUpCmd != nil {
			cmd = tea.Batch(cmd, followUpCmd)
		}
		if tickCmd := b.scheduleRefreshTick(); tickCmd != nil {
			cmd = tea.Batch(cmd, tickCmd)
		}
		if b.gitReader != nil {
			cmd = tea.Batch(cmd, fetchGitStatusCmd(b.gitReader, "."))
		}
		return b, cmd
	}

	b.Columns = cols
	b.sortColumns()
	b.mode = normalMode
	b.detailScrollOffset = 0
	b.detailFocused = false

	// Rebuild filter groups from new data.
	b.refreshFilterGroups()

	// Reset cursor/scroll for all columns when filter is active.
	if b.hasActiveFilters() {
		for i := range b.Columns {
			b.Columns[i].Cursor = 0
			b.Columns[i].ScrollOffset = 0
		}
	}

	var cmd tea.Cmd
	b.rebuildNormalHints()
	b.statusBar.SetActionHints(b.normalHints)
	// A restored filter (#664) can match nothing on the very first fetch, so
	// the no-matches warning is shown then too; "Board refreshed" stays
	// reserved for refreshes of an already-loaded board.
	if b.hasActiveFilters() && b.totalFilteredCards() == 0 {
		cmd = b.statusBar.SetTimedMessage(b.filterNoMatchesMessage(), StatusWarning, statusMessageDuration)
	} else if b.loaded {
		cmd = b.statusBar.SetTimedMessage("Board refreshed", StatusSuccess, statusMessageDuration)
	}
	if b.cleanupBreakerWarning != "" {
		// Applied after the refreshed/filter message above so it isn't
		// clobbered -- SetTimedMessage mutates the status bar synchronously.
		cmd = b.statusBar.SetTimedMessage(b.cleanupBreakerWarning, StatusWarning, statusMessageDuration)
		b.cleanupBreakerWarning = ""
	}
	if b.startupWarning != "" {
		// Applied last so it isn't clobbered by the messages above --
		// SetTimedMessage mutates the status bar synchronously.
		cmd = b.statusBar.SetTimedMessage(b.startupWarning, StatusWarning, statusMessageDuration)
		b.startupWarning = ""
	}
	b.loaded = true
	if cleanupCmd != nil {
		cmd = tea.Batch(cmd, cleanupCmd)
	}
	if followUpCmd != nil {
		cmd = tea.Batch(cmd, followUpCmd)
	}
	if tickCmd := b.scheduleRefreshTick(); tickCmd != nil {
		cmd = tea.Batch(cmd, tickCmd)
	}
	if b.gitReader != nil {
		cmd = tea.Batch(cmd, fetchGitStatusCmd(b.gitReader, "."))
	}
	return b, cmd
}

// buildCardMap creates a map from card number to its column position and metadata.
func buildCardMap(cols []Column) map[int]prevCardInfo {
	m := make(map[int]prevCardInfo)
	for i, col := range cols {
		for _, card := range col.Cards {
			names := make([]string, len(card.Labels))
			for j, l := range card.Labels {
				names[j] = l.Name
			}
			m[card.Number] = prevCardInfo{
				colIdx: i,
				title:  card.Title,
				labels: names,
			}
		}
	}
	return m
}

// detectDepartures compares previous card positions with new positions and
// returns a tea.Cmd to run cleanup commands for cards that left their columns.
// The bool reports whether a Guard C or D deferral left at least one departure
// waiting on the two-fetch debounce, so the caller can schedule a follow-up
// fetch; Guard A/B deferrals deliberately do not set it.
func (b *Board) detectDepartures(newCards map[int]prevCardInfo) (tea.Cmd, bool) {
	if b.prevCards == nil || b.executor == nil {
		return nil, false
	}

	var commands []string
	pending := false
	for cardNum, prev := range b.prevCards {
		cleanup := b.columnCleanup(prev.colIdx)
		if cleanup == "" {
			continue
		}

		newInfo, exists := newCards[cardNum]
		if exists && newInfo.colIdx == prev.colIdx {
			continue // card stayed in same column
		}

		// Departure detected, but cleanup must never kill a window whose agent
		// is still working. Each guard defers instead of skipping: carrying the
		// prev entry into newCards (assigned to b.prevCards by the caller)
		// re-detects the same departure on the next fetch.

		// Guard A — cenci liveness: join by ticket number, so a title
		// rewrite (refine edits titles) can't hide a live agent's window.
		if b.agentSessionBusy(cardNum) {
			// A miss or move observed here still counts toward Guards C/D's
			// debounce, so cleanup runs on the first fetch after the agent
			// finishes rather than waiting an extra cycle once it's free.
			prev.missingSeen = prev.missingSeen || !exists
			prev.movedSeen = prev.movedSeen || (exists && newInfo.colIdx != prev.colIdx)
			newCards[cardNum] = prev
			debuglog.Log(fmt.Sprintf("cleanup: #%d deferred: agent busy", cardNum))
			continue
		}

		// Guard B — working label: marks an in-flight agent even when
		// cenci is off or its snapshot lags behind. Only reached when
		// exists && moved (the same-column case already continued above).
		if exists && b.hasWorkingLabel(newInfo.labels) {
			prev.movedSeen = true
			newCards[cardNum] = prev
			debuglog.Log(fmt.Sprintf("cleanup: #%d deferred: working label", cardNum))
			continue
		}

		// Guard C — missing-card debounce: a card can vanish from a single
		// fetch without leaving its column (e.g. pagination shifting while
		// issues close mid-fetch), so require two consecutive misses.
		if !exists && !prev.missingSeen {
			prev.missingSeen = true
			newCards[cardNum] = prev
			pending = true
			debuglog.Log(fmt.Sprintf("cleanup: #%d deferred: missing debounce", cardNum))
			continue
		}

		// Guard D — moved-column debounce: a card can be misplaced by a
		// single bad fetch (e.g. a dropped-label fallback moving it to
		// column 0), so require the move to hold across two consecutive
		// fetches before cleanup fires. Guards A/B above accumulate
		// movedSeen too, so a liveness-deferred move still fires on the
		// first fetch after the agent becomes free, mirroring Guard C's
		// missing-card debounce semantics.
		if exists && !prev.movedSeen {
			prev.movedSeen = true
			newCards[cardNum] = prev
			pending = true
			debuglog.Log(fmt.Sprintf("cleanup: #%d deferred: moved debounce", cardNum))
			continue
		}

		// Card departed — expand template and collect command.
		window := b.resolveWindowName(cardNum, prev.title)
		vars := action.BuildTemplateVars(cardNum, prev.title, prev.labels, b.repoOwner, b.repoName, b.providerName, b.sessionMaxLen, "", window)
		expanded := action.ExpandTemplate(cleanup, action.BuildShellSafeVars(vars))
		commands = append(commands, expanded)
	}

	if len(commands) == 0 {
		return nil, pending
	}

	trackedCount := len(b.prevCards)
	if cleanupCircuitBreakerTripped(len(commands), trackedCount) {
		// A single bad fetch that misplaces or drops many cards at once
		// (e.g. a label-fetch failure resetting columns to the fallback) is
		// far more likely than that many agents genuinely finishing in the
		// same refresh cycle. Skip every cleanup for this fetch rather than
		// firing any of them -- intentionally conservative: these cards
		// already passed the move/missing debounce and now sit at their new
		// position in newCards, so they won't automatically re-trigger
		// cleanup unless they move again. The warning is applied by the
		// caller, not here -- see cleanupBreakerWarning's doc comment.
		debuglog.Errorf("cleanup circuit breaker tripped: %d cleanups for %d tracked cards", len(commands), trackedCount)
		b.cleanupBreakerWarning = fmt.Sprintf("Cleanup skipped: %d cleanups looked implausible for one fetch", len(commands))
		return nil, pending
	}

	return runCleanupCmds(b.executor, commands), pending
}

// cleanupCircuitBreakerMinCount and cleanupCircuitBreakerFraction are
// hardcoded (no config surface): a fetch with this many cleanup commands, or
// this fraction of all tracked cards, is treated as an implausible mass
// departure rather than genuine agent completions.
const (
	cleanupCircuitBreakerMinCount = 5
	cleanupCircuitBreakerFraction = 0.5
)

// cleanupCircuitBreakerTripped reports whether cmdCount would-fire cleanup
// commands for a single fetch is implausible given trackedCount tracked
// cards: either the absolute floor is met, or cmdCount exceeds half of all
// tracked cards on a smaller board.
func cleanupCircuitBreakerTripped(cmdCount, trackedCount int) bool {
	if cmdCount >= cleanupCircuitBreakerMinCount {
		return true
	}
	return trackedCount > 0 && float64(cmdCount) > cleanupCircuitBreakerFraction*float64(trackedCount)
}

// agentSessionBusy reports whether the cenci window joined to the card
// number has an agent that is running or waiting for input. Fails closed
// (reports busy) when cenci is enabled but no snapshot has been
// delivered yet -- daemon down/restarting, or a startup race -- so cleanup
// never fires against stale "not busy" information. Always false when
// cenci is off/absent (no watcher configured).
func (b *Board) agentSessionBusy(cardNum int) bool {
	if b.cenciWatcher != nil && b.tmuxAgentSnapshot() == nil {
		return true
	}
	ws := b.agentStatusForNumber(cardNum)
	if ws == nil {
		return false
	}
	return ws.Status == agentStatusRunning || ws.Status == agentStatusNeedInput
}

// resolveWindowName resolves the {window} template variable: the live
// cenci window name joined to cardNum by ticket-number prefix (see
// agentStatusForNumber), falling back to the {session} value when no
// snapshot is stored or no window matches.
func (b Board) resolveWindowName(cardNum int, title string) string {
	if ws := b.agentStatusForNumber(cardNum); ws != nil && ws.WindowName != "" {
		return ws.WindowName
	}
	return action.BuildSessionName(cardNum, title, b.sessionMaxLen)
}

// hasWorkingLabel reports whether any label matches the configured working
// label (case-insensitive). Always false when no working label is configured.
func (b *Board) hasWorkingLabel(labels []string) bool {
	if b.workingLabel == "" {
		return false
	}
	for _, l := range labels {
		if strings.EqualFold(l, b.workingLabel) {
			return true
		}
	}
	return false
}

// findCard searches all columns, in column then card order, for a card whose
// Number matches. Returns the column and card index of the first match found
// and ok=true, or ok=false if no card has that number.
func (b *Board) findCard(number int) (colIdx, cardIdx int, ok bool) {
	for ci := range b.Columns {
		for i := range b.Columns[ci].Cards {
			if b.Columns[ci].Cards[i].Number == number {
				return ci, i, true
			}
		}
	}
	return 0, 0, false
}

// columnCleanup returns the cleanup command for the column at colIdx, matched by title.
func (b *Board) columnCleanup(colIdx int) string {
	if colIdx >= len(b.Columns) {
		return ""
	}
	colTitle := b.Columns[colIdx].Title
	for _, cc := range b.columnConfigs {
		if strings.EqualFold(cc.Name, colTitle) {
			return cc.CleanupValue()
		}
	}
	return ""
}

// handleOpenPRsFetched applies the repo-wide open-PR fetch result to the PR
// list modal, following the prListState precedence (loading -> err ->
// loaded). Results are scoped to a modal generation, so a response that lands
// after the user closes or reopens the modal cannot overwrite the current
// request. On success, entries are replaced with the repo-wide list in
// provider order, each PR annotated with the first board card that links it
// (cardNumber 0 marks an unlinked PR); on error, the card-linked fallback
// entries built by enterPRList are kept.
func (b Board) handleOpenPRsFetched(msg openPRsMsg) (tea.Model, tea.Cmd) {
	// A successful current-generation listing is fresh repo-wide data whether
	// or not the modal is still open, so the status-bar PR indicator adopts
	// its total before the modal-state guard below. Stale generations (an
	// older request superseded by a newer one) are still dropped: they could
	// arrive out of order and roll the count backwards.
	if msg.err == nil && msg.generation == b.prList.generation {
		b.openPRCount = len(msg.prs)
	}
	if b.mode != prListMode || msg.generation != b.prList.generation {
		return b, nil
	}
	b.prList.loading = false
	if msg.err != nil {
		b.prList.err = provider.SanitizeError(msg.err)
		return b, nil
	}

	type cardRef struct {
		cardNumber  int
		columnTitle string
	}
	refs := make(map[int]cardRef)
	for _, col := range b.Columns {
		for _, card := range col.Cards {
			for _, pr := range card.LinkedPRs {
				if _, ok := refs[pr.Number]; !ok {
					refs[pr.Number] = cardRef{cardNumber: card.Number, columnTitle: col.Title}
				}
			}
		}
	}

	entries := make([]prListEntry, 0, len(msg.prs))
	for _, pr := range mapLinkedPRs(msg.prs) {
		ref := refs[pr.Number]
		entries = append(entries, prListEntry{
			pr:          pr,
			cardNumber:  ref.cardNumber,
			columnTitle: ref.columnTitle,
		})
	}
	b.prList.entries = entries
	b.prList.cursor = clampCursorToLength(b.prList.cursor, len(entries))
	return b, nil
}

// handleMilestonesFetched applies the repo-wide milestone fetch result to the
// Milestones modal, following milestoneListState's precedence (loading ->
// err -> loaded). Results are scoped to a modal generation, and dropped
// outright if the modal isn't open, so a response that lands after the user
// closes or reopens the modal cannot overwrite the current request --
// mirroring handleOpenPRsFetched's guard. On success entries are sorted due
// date ascending (nil due date last), ties broken case-insensitively by
// title via sortFold, and the cursor is clamped to the new length; on error
// entries stay empty and err records the sanitized failure -- there is no
// fallback to keep, unlike prListState (see milestoneListState's doc
// comment).
func (b Board) handleMilestonesFetched(msg milestonesFetchedMsg) (tea.Model, tea.Cmd) {
	if b.mode != milestoneListMode || msg.generation != b.milestoneList.generation {
		return b, nil
	}
	b.milestoneList.loading = false
	if msg.err != nil {
		b.milestoneList.err = provider.SanitizeError(msg.err)
		return b, nil
	}

	entries := mapMilestones(msg.milestones)
	sortFold(entries, func(m Milestone) string { return m.Title })
	sort.SliceStable(entries, func(i, j int) bool {
		di, dj := entries[i].DueOn, entries[j].DueOn
		if di == nil {
			return false
		}
		if dj == nil {
			return true
		}
		return di.Before(*dj)
	})
	b.milestoneList.entries = entries
	b.milestoneList.cursor = clampCursorToLength(b.milestoneList.cursor, len(entries))
	return b, nil
}

func (b Board) handleCardCreated(msg cardCreatedMsg) (tea.Model, tea.Cmd) {
	const targetCol = 0 // create mode has no column picker; new cards always land here
	created := mapProviderCard(msg.card)
	if created.CreatedAt.IsZero() {
		// Fail-safe for a provider that omits the creation timestamp: the
		// card was just created, so it must sort to the newest end. A zero
		// time sorts *before* everything and would park it at the oldest end
		// in both directions instead.
		created.CreatedAt = time.Now()
	}
	b.Columns[targetCol].Cards = append(b.Columns[targetCol].Cards, created)
	// Re-sort so the new card lands at its sorted position rather than at
	// the tail (top under newest-first, bottom under oldest-first). This is
	// a pure reorder that never touches a cursor, so the cursor resolution
	// below is what puts the selection back on the new card.
	b.sortColumns()
	b.create.titleInput.SetValue("")
	b.create.labelInput.SetValue("")
	b.validationErr = ""
	b.mode = normalMode

	// Focus the newly created card: switch to its column, drop any active
	// search/filter that could hide it, then select it explicitly -- this
	// runs after clearSearch/clearFilter because they reset the column
	// cursor to 0, which we then override to point at the new card. The
	// cursor is resolved by Number, not by the append index, because the
	// re-sort above has just moved the card (#412;
	// docs/list-cursor-invariants.md).
	b.ActiveTab = targetCol
	b.clearSearch()
	clearSaveCmd := b.clearFilter()
	col := &b.Columns[targetCol]
	col.Cursor = 0
	for i, c := range col.Cards {
		if c.Number == created.Number {
			col.Cursor = i
			break
		}
	}
	b.onCursorMoved()

	var cmd tea.Cmd
	if b.create.pendingAssignee != "" {
		cmd = tea.Batch(
			b.statusBar.SetTimedMessage("Setting assignee...", StatusInfo, longStatusMessageDuration),
			setAssigneesCmd(b.provider, msg.card.Number, []string{b.create.pendingAssignee}),
		)
		b.create.pendingAssignee = ""
	}
	return b, tea.Batch(cmd, clearSaveCmd)
}

func (b Board) handleEditorFinished(msg editorFinishedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		cmd := b.statusBar.SetTimedMessage("Error: "+msg.err.Error(), StatusError, statusMessageDuration)
		return b, cmd
	}
	if msg.editedContent == "" || msg.editedContent == msg.originalContent {
		cmd := b.statusBar.SetTimedMessage("Edit cancelled", StatusWarning, statusMessageDuration)
		return b, cmd
	}
	title, labels, body, err := parseFrontmatter(msg.editedContent)
	if err != nil {
		cmd := b.statusBar.SetTimedMessage("Error: "+err.Error(), StatusError, statusMessageDuration)
		return b, cmd
	}

	// Check for unknown labels.
	known := b.collectKnownLabels()
	var unknownLabels []string
	for _, l := range labels {
		if !known[strings.ToLower(l)] {
			unknownLabels = append(unknownLabels, l)
		}
	}

	if len(unknownLabels) > 0 {
		b.mode = labelConfirmMode
		b.labelConfirm = labelConfirmState{
			card:          msg.card,
			title:         title,
			body:          body,
			allLabels:     labels,
			unknownLabels: unknownLabels,
			currentIdx:    0,
		}
		return b, nil
	}

	return b, updateCardCmd(b.provider, msg.card.Number, title, body, labels)
}

// handleCardDeleted removes the deleted card from its column and, unless a
// cleanup guard blocks it (agent busy or working label present), fires the
// column's cleanup command immediately -- no debounce, mirroring
// handleCardClosed's full guard precedence in full (#174/#234 lessons). The
// prevCards entry is unconditionally deleted regardless of guard outcome.
func (b Board) handleCardDeleted(msg cardDeletedMsg) (tea.Model, tea.Cmd) {
	b.clearPendingSeq()
	b.clearPendingRefs()

	cardNum := msg.card.Number
	labelNames := make([]string, len(msg.card.Labels))
	for j, l := range msg.card.Labels {
		labelNames[j] = l.Name
	}

	var cleanupCmd tea.Cmd
	if ci, i, ok := b.findCard(cardNum); ok {
		cleanup := b.columnCleanup(ci)
		if cleanup != "" && b.executor != nil && !b.agentSessionBusy(cardNum) && !b.hasWorkingLabel(labelNames) {
			window := b.resolveWindowName(cardNum, msg.card.Title)
			vars := action.BuildTemplateVars(cardNum, msg.card.Title, labelNames, b.repoOwner, b.repoName, b.providerName, b.sessionMaxLen, "", window)
			expanded := action.ExpandTemplate(cleanup, action.BuildShellSafeVars(vars))
			cleanupCmd = runCleanupCmds(b.executor, []string{expanded})
		}
		b.Columns[ci].Cards = append(b.Columns[ci].Cards[:i], b.Columns[ci].Cards[i+1:]...)
		if b.Columns[ci].Cursor >= len(b.Columns[ci].Cards) {
			b.Columns[ci].Cursor = len(b.Columns[ci].Cards) - 1
			if b.Columns[ci].Cursor < 0 {
				b.Columns[ci].Cursor = 0
			}
		}
	}

	delete(b.prevCards, cardNum)

	b.clampScrollOffset()
	b.rebuildNormalHints()
	cmd := b.statusBar.SetTimedMessage("Card deleted", StatusSuccess, statusMessageDuration)
	if cleanupCmd != nil {
		cmd = tea.Batch(cmd, cleanupCmd)
	}
	return b, cmd
}

// handleCardClosed removes the closed card from its column and, unless a
// cleanup guard blocks it (agent busy or working label present), fires the
// column's cleanup command immediately -- no debounce, unlike detectDepartures'
// background-fetch departure detection. The prevCards entry is unconditionally
// deleted regardless of guard outcome (locked decision #347 Q2: a guard-blocked
// close always deletes, it never defers).
func (b Board) handleCardClosed(msg cardClosedMsg) (tea.Model, tea.Cmd) {
	b.clearPendingSeq()
	b.clearPendingRefs()

	cardNum := msg.card.Number
	labelNames := make([]string, len(msg.card.Labels))
	for j, l := range msg.card.Labels {
		labelNames[j] = l.Name
	}

	var cleanupCmd tea.Cmd
	if ci, i, ok := b.findCard(cardNum); ok {
		cleanup := b.columnCleanup(ci)
		if cleanup != "" && b.executor != nil && !b.agentSessionBusy(cardNum) && !b.hasWorkingLabel(labelNames) {
			window := b.resolveWindowName(cardNum, msg.card.Title)
			vars := action.BuildTemplateVars(cardNum, msg.card.Title, labelNames, b.repoOwner, b.repoName, b.providerName, b.sessionMaxLen, "", window)
			expanded := action.ExpandTemplate(cleanup, action.BuildShellSafeVars(vars))
			cleanupCmd = runCleanupCmds(b.executor, []string{expanded})
		}
		b.Columns[ci].Cards = append(b.Columns[ci].Cards[:i], b.Columns[ci].Cards[i+1:]...)
		if b.Columns[ci].Cursor >= len(b.Columns[ci].Cards) {
			b.Columns[ci].Cursor = len(b.Columns[ci].Cards) - 1
			if b.Columns[ci].Cursor < 0 {
				b.Columns[ci].Cursor = 0
			}
		}
	}

	delete(b.prevCards, cardNum)

	b.clampScrollOffset()
	b.rebuildNormalHints()
	cmd := b.statusBar.SetTimedMessage("Card closed", StatusSuccess, statusMessageDuration)
	if cleanupCmd != nil {
		cmd = tea.Batch(cmd, cleanupCmd)
	}
	return b, cmd
}

func (b Board) handleLabelCreated() (tea.Model, tea.Cmd) {
	b.labelConfirm.currentIdx++
	if b.labelConfirm.currentIdx < len(b.labelConfirm.unknownLabels) {
		// More unknown labels to confirm.
		return b, nil
	}
	// All labels created, proceed with update.
	b.mode = normalMode
	lc := b.labelConfirm
	return b, updateCardCmd(b.provider, lc.card.Number, lc.title, lc.body, lc.allLabels)
}

func (b Board) handleCardUpdated(msg cardUpdatedMsg) (tea.Model, tea.Cmd) {
	if ci, i, ok := b.findCard(msg.card.Number); ok {
		b.Columns[ci].Cards[i] = Card{
			Number:    msg.card.Number,
			Title:     msg.card.Title,
			Body:      msg.card.Body,
			URL:       msg.card.URL,
			Labels:    mapLabels(msg.card.Labels),
			LinkedPRs: b.Columns[ci].Cards[i].LinkedPRs,
			Assignees: b.Columns[ci].Cards[i].Assignees,
			CreatedAt: b.Columns[ci].Cards[i].CreatedAt,
		}
	}
	cmd := b.statusBar.SetTimedMessage("Card updated", StatusSuccess, statusMessageDuration)
	return b, cmd
}

// restoreModeHints resets the status bar hints after leaving commentMode,
// restoring detail-panel focus if the comment was triggered from there
// (mirrors the helpFromDetailFocused pattern).
func (b *Board) restoreModeHints() {
	if b.comment.fromDetailFocused {
		b.detailFocused = true
	}
	b.restoreFocusHints()
}

// restoreFocusHints restores the status-bar hint bar for the board's current
// focus state: the detail-panel hints when b.detailFocused, otherwise the
// normal card-list hints. Consolidates the
// `if b.detailFocused { rebuildDetailHints() } else { SetActionHints(normalHints) }`
// idiom shared by every mode-exit site a detail-panel-delegated command
// (#588) can now reach -- entering a mode from the detail panel must leave
// it focused, so exiting that mode must restore the detail hint bar instead
// of unconditionally falling back to the card-list one.
func (b *Board) restoreFocusHints() {
	if b.detailFocused {
		b.rebuildDetailHints()
		return
	}
	b.statusBar.SetActionHints(b.normalHints)
}

// moveCursor returns cursor moved one step within [0, length-1], cycling
// around the ends: down from the last item wraps to the first, up from the
// first item wraps to the last. Lists with 0 or 1 items are a no-op (cursor
// is returned unchanged, avoiding a divide-by-zero).
func moveCursor(cursor, length int, down bool) int {
	if length <= 1 {
		return cursor
	}
	if down {
		return (cursor + 1) % length
	}
	return (cursor - 1 + length) % length
}

// clampCursorToLength renormalizes cursor into [0, length-1], snapping an
// out-of-range cursor to the nearest valid index (length-1 above the range,
// 0 below it). Shared by clampCursor's renormalization step and by fetch
// handlers that replace a list with a possibly-shorter one (e.g.
// handleOpenPRsFetched, handleMilestonesFetched).
func clampCursorToLength(cursor, length int) int {
	if cursor >= length {
		cursor = length - 1
	}
	if cursor < 0 {
		cursor = 0
	}
	return cursor
}

// clampCursor returns cursor moved one step within [0, length-1], STOPPING at
// the ends instead of wrapping: down from the last item stays at the last
// item, up from the first item stays at the first item. This is the
// mouse-wheel sibling of moveCursor -- wheel-driven cursor movement must not
// wrap, unlike keyboard j/k. Do not change this to wrap; that would
// reintroduce the exact behavior wheel scrolling is meant to avoid. Lists
// with 0 or 1 items are a no-op.
func clampCursor(cursor, length int, down bool) int {
	// Renormalize an already out-of-range cursor first (e.g. a live refresh
	// shrank the underlying list while it was out of view): snap it into
	// [0, length-1] before applying the one-step wheel move below. Without
	// this, an out-of-range cursor at the tail (cursor == length, moving
	// down) never gets corrected because the one-step logic only handles
	// in-range cursors.
	cursor = clampCursorToLength(cursor, length)
	if length <= 1 {
		return cursor
	}
	if down {
		if cursor < length-1 {
			return cursor + 1
		}
		return cursor
	}
	if cursor > 0 {
		return cursor - 1
	}
	return cursor
}

// dispatchGitMenuAction closes the git menu and runs act: the keymap.Action
// a ModeGitPanel registry lookup resolved (from
// keymap_panels.go's handleGitPanelKey, for a direct-dispatch key press).
func (b Board) dispatchGitMenuAction(act keymap.Action) (tea.Model, tea.Cmd) {
	return b.closeGitMenuAndDispatch(configActionFromKeymap(act))
}

// closeGitMenuAndDispatch closes the git menu and runs act through
// dispatchResolvedAction, the same board/card/pr scope router used by
// ordinary normal-mode and Alt-key custom-action dispatch -- not through the
// normal-mode registry dispatch in keymap_dispatch.go itself, since git menu
// keys are menu-scoped: normal-mode custom actions on the same letter never
// shadow them (and vice versa). A scope: pr action with 0 linked PRs on the
// selected card is refused silently via the shared prScopeUnavailable gate
// (action_dispatch.go), mirroring dispatchBinding's normal-mode pr-scope
// gate, before dispatchResolvedAction ever runs -- so a card/pr-scope git
// menu action resolves against the selected card exactly like a normal-mode
// custom action would.
func (b Board) closeGitMenuAndDispatch(act config.Action) (tea.Model, tea.Cmd) {
	b.mode = normalMode
	b.restoreFocusHints()
	if b.prScopeUnavailable(act) {
		return b, nil
	}
	return b.dispatchResolvedAction(act)
}

func (b Board) handleAssigneesUpdated(msg assigneesUpdatedMsg) (tea.Model, tea.Cmd) {
	updated := mapProviderCard(msg.card)
	if ci, i, ok := b.findCard(updated.Number); ok {
		b.Columns[ci].Cards[i].Assignees = updated.Assignees
	}
	cmd := b.statusBar.SetTimedMessage("Assignees updated", StatusSuccess, statusMessageDuration)
	return b, cmd
}

func (b Board) handlePROpenKey(card Card) (tea.Model, tea.Cmd) {
	switch len(card.LinkedPRs) {
	case 0:
		cmd := b.statusBar.SetTimedMessage("No linked PRs", StatusWarning, statusMessageDuration)
		return b, cmd
	case 1:
		pr := card.LinkedPRs[0]
		if err := b.executor.OpenURL(pr.URL); err != nil {
			cmd := b.statusBar.SetTimedMessage("Error: "+err.Error(), StatusError, statusMessageDuration)
			return b, cmd
		}
		cmd := b.statusBar.SetTimedMessage(fmt.Sprintf("Opened PR #%d", pr.Number), StatusSuccess, statusMessageDuration)
		return b, cmd
	default:
		b.prPickerIndex = 0
		b.mode = prPickerMode
		b.statusBar.SetActionHints(b.prPickerHints())
		return b, nil
	}
}

func (b Board) handleTicketOpenKey() (tea.Model, tea.Cmd) {
	if len(b.Columns) == 0 {
		return b, nil
	}
	if len(b.visibleCards()) == 0 {
		return b, nil
	}
	card := b.selectedCard()

	if card.URL == "" {
		cmd := b.statusBar.SetTimedMessage("URL not available", StatusWarning, statusMessageDuration)
		return b, cmd
	}

	if err := b.executor.OpenURL(card.URL); err != nil {
		cmd := b.statusBar.SetTimedMessage("Error: "+err.Error(), StatusError, statusMessageDuration)
		return b, cmd
	}

	msg := fmt.Sprintf("Opened #%d", card.Number)
	cmd := b.statusBar.SetTimedMessage(msg, StatusSuccess, statusMessageDuration)
	return b, cmd
}

func (b Board) handleDetailFocusedKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return b.dispatchKey(keymap.ModeDetail, msg)
}

// runDetailCommand runs the built-in detail-panel command id resolves to.
// Case bodies are transcribed verbatim from the pre-#489 switch msg.String()
// (moved here unchanged, guard-for-guard, including the detailFocused=false
// side effect every mode-leaving case must apply).
func (b Board) runDetailCommand(id keymap.CommandID) (tea.Model, tea.Cmd) {
	if idx, ok := navColumnIndex(id); ok {
		if idx < len(b.Columns) {
			b.detailFocused = false
			b.Columns[idx].Cursor = 0
			b.switchColumn(idx)
		}
		return b, nil
	}

	switch id {
	case keymap.CommandCardEdit:
		if len(b.visibleCards()) == 0 {
			return b, nil
		}
		return b, openEditorCmd(b.selectedCard())
	case keymap.CommandBoardRefresh:
		if b.refreshing {
			return b, nil
		}
		b.refreshing = true
		return b, tea.Batch(b.spinner.Tick, fetchBoardCmd(b.provider, true))
	case keymap.CommandCardOpenTicket:
		return b.handleTicketOpenKey()
	case keymap.CommandNavReference:
		return b.handleReferenceNavKey()
	case keymap.CommandCardOpenPR:
		if len(b.visibleCards()) == 0 {
			return b, nil
		}
		return b.handlePROpenKey(b.selectedCard())
	case keymap.CommandHelp:
		b.helpFromDetailFocused = true
		b.detailFocused = false
		b.helpScrollOffset = 0
		b.mode = helpMode
		b.statusBar.SetActionHints(b.helpHints())
		return b, nil
	case keymap.CommandViewActionMenu:
		// Explicit case (not the runNormalCommand fall-through): the menu must
		// remember it was opened from the detail panel.
		cmd := b.enterActionMenu(keymap.ModeDetail)
		return b, cmd
	case keymap.CommandDetailBlur:
		b.detailFocused = false
		b.statusBar.SetActionHints(b.normalHints)
	case keymap.CommandDetailScrollDown:
		b.scrollDetailDown()
	case keymap.CommandDetailScrollUp:
		if b.detailScrollOffset > 0 {
			b.detailScrollOffset--
		}
	case keymap.CommandDetailPageDown:
		b.pageDetail(true)
	case keymap.CommandDetailPageUp:
		b.pageDetail(false)
	case keymap.CommandNavColumnNext:
		b.detailFocused = false
		b.switchColumn((b.ActiveTab + 1) % len(b.Columns))
	case keymap.CommandNavColumnPrev:
		b.detailFocused = false
		b.switchColumn((b.ActiveTab - 1 + len(b.Columns)) % len(b.Columns))
	default:
		// Every other built-in command id -- anything runNormalCommand
		// accepts that isn't one of the explicit cases above -- delegates to
		// runNormalCommand unchanged: none of its cases blur the detail
		// panel (detailFocused stays whatever it already was), mirroring the
		// existing precedent that inline board/card actions dispatched while
		// ModeDetail is active never touch detailFocused either.
		return b.runNormalCommand(id)
	}
	return b, nil
}

// scrollDetailDown increments the detail panel scroll offset by one line,
// respecting the rendered content height and panel dimensions. Uses
// renderDetailLines (view.go) -- the same helper viewCardDetail renders
// with -- so the scroll bound and the rendered view cannot drift out of
// sync (docs/view-state-consistency.md).
func (b *Board) scrollDetailDown() {
	if len(b.visibleCards()) == 0 {
		return
	}
	if b.detailScrollOffset < b.detailMaxOffset() {
		b.detailScrollOffset++
	}
}

// detailMaxOffset is the largest detail scroll offset that still has body
// lines to reveal. The "▲" indicator takes a line once the body is scrolled,
// so the visible window is one line shorter whenever the offset is positive.
// scrollDetailDown and pageDetail share this bound so the two cannot disagree.
func (b *Board) detailMaxOffset() int {
	panelHeight, _, contentWidth := b.layoutDimensions()
	totalLines := len(renderDetailLines(b.selectedCard(), contentWidth))
	availableLines := panelHeight
	if b.detailScrollOffset > 0 {
		availableLines--
		if availableLines < 1 {
			availableLines = 1
		}
	}
	return max(totalLines-availableLines, 0)
}

// pageDetail scrolls the detail body by one page (the visible height less one
// line of overlap), never past detailMaxOffset and never above the top.
func (b *Board) pageDetail(down bool) {
	if len(b.visibleCards()) == 0 {
		return
	}
	panelHeight, _, _ := b.layoutDimensions()
	page := max(panelHeight-1, 1)
	if !down {
		b.detailScrollOffset = max(b.detailScrollOffset-page, 0)
		return
	}
	// The bound depends on the current offset (see detailMaxOffset); a page
	// from the top is limited by the unscrolled window, and one more step is
	// still allowed once the "▲" row has shortened the window.
	for step := 0; step < page && b.detailScrollOffset < b.detailMaxOffset(); step++ {
		b.detailScrollOffset++
	}
}

// onCursorMoved resets the detail scroll position, clamps the card list
// scroll offset to the new cursor position, and rebuilds/reapplies the
// normal-mode action hints (the hint set can depend on the selected card,
// e.g. scope:pr custom actions only show when the card has linked PRs).
// Only appropriate for callers displaying normal-mode hints -- search mode's
// arrow-key navigation does NOT use this helper; see the F3 commit message
// for why (calling it there would clobber the search-mode hint bar).
func (b *Board) onCursorMoved() {
	// Keyboard keys are consumed by a pending key sequence, so only mouse
	// events can move the cursor mid-sequence -- the selected card (and with
	// it the pr-scope gating of the sequence's candidates) changed, and the
	// hint reset below replaces the pending hint bar, so cancel the sequence
	// to keep handler state and view in sync. The same applies to a pending
	// reference-navigation prompt: the selected card (and its references)
	// changed, so cancel that too.
	b.clearPendingSeq()
	b.clearPendingRefs()
	b.detailScrollOffset = 0
	b.clampScrollOffset()
	b.rebuildNormalHints()
	b.restoreFocusHints()
}

func (b *Board) switchColumn(idx int) {
	b.ActiveTab = idx
	b.Columns[b.ActiveTab].ScrollOffset = 0
	b.onCursorMoved()
}

// helpMaxScrollOffset computes the maximum scroll offset for the help modal content.
func (b Board) helpMaxScrollOffset() int {
	content := b.buildHelpContent()
	contentLines := strings.Split(content, "\n")
	// Match viewHelpModal layout: modal overhead 8, reserve 2 for hints bar + blank line.
	modalHeight := b.Height - 8
	if modalHeight < 5 {
		modalHeight = 5
	}
	visibleLines := modalHeight - 2
	if visibleLines < 1 {
		visibleLines = 1
	}
	maxOffset := len(contentLines) - visibleLines
	if maxOffset < 0 {
		maxOffset = 0
	}
	return maxOffset
}

// closeHelp exits helpMode and restores the previous mode (normal or detail-focused).
func (b *Board) closeHelp() {
	b.mode = normalMode
	if b.helpFromDetailFocused {
		b.detailFocused = true
	}
	b.restoreFocusHints()
}

func (b *Board) refreshAgentList() {
	b.displayAgents = b.collectAgentWindows()
	b.clampScrollOffset() // Badges above the selected card can change height.
	// Clamp on snapshot changes (docs/list-cursor-invariants.md) and
	// keep hints in sync with the current selection. An empty list can
	// still offer the last address of a previously selected Core program.
	if b.mode == agentListMode {
		rows := b.agentListEntries()
		s := &b.agentList
		s.cursor = clampCursorToLength(s.cursor, len(rows))
		if s.core == nil {
			b.selectAgentRow(rows)
			return
		}
		// A replacement at the same address must not inherit Enter. Keep
		// the original identity until it returns or the user moves again.
		s.lost = true
		for i, row := range rows {
			c := row.window.Core
			if c != nil && c.ID == s.core.ID && c.Terminal == s.core.Terminal &&
				c.Machine == s.core.Machine && c.Local == s.core.Local && c.Helper == s.core.Helper &&
				row.window.WindowName == s.name && c.RepoKey == s.core.RepoKey {
				s.cursor, s.lost = i, false
				break
			}
		}
		b.statusBar.SetActionHints(b.agentRowHints(rows))
	}
}
