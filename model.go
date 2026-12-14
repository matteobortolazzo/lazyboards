package main

import (
	"crypto/sha256"
	"encoding/hex"
	"hash/fnv"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/matteobortolazzo/lazyboards/internal/action"
	"github.com/matteobortolazzo/lazyboards/internal/cenciwatch"
	"github.com/matteobortolazzo/lazyboards/internal/config"
	"github.com/matteobortolazzo/lazyboards/internal/debuglog"
	gitdetect "github.com/matteobortolazzo/lazyboards/internal/git"
	"github.com/matteobortolazzo/lazyboards/internal/keymap"
	"github.com/matteobortolazzo/lazyboards/internal/provider"
	"github.com/matteobortolazzo/lazyboards/internal/sysstat"
	"github.com/muesli/termenv"
)

// Package-level styles.
var (
	activeBorderTitleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	inactiveBorderTitleStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	selectedCardStyle        = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15"))
	// mutedRowStyle renders non-selected rows across every list-like surface
	// (#478) -- the counterpart to selectedCardStyle in the selectedRowStyle
	// choke point. Reuses gray 245, matching cardNumberStyle/subIssueStyle.
	mutedRowStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	leftPanelStyle        = lipgloss.NewStyle().BorderStyle(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("15"))
	rightPanelStyle       = lipgloss.NewStyle().BorderStyle(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240"))
	outerStyle            = lipgloss.NewStyle().BorderStyle(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240"))
	helpStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	prIndicatorStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("183"))
	workingIndicatorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("215"))
	// Agent status badge styles (cenci card badges). All statuses render
	// as a single mark in plain foreground color -- no reverse/background --
	// so the badges read as one consistent family.
	agentRunningStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
	agentDoneStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	agentStoppedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	agentNeedInputStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	agentFailedStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	// PR status badge styles (#431), same single-mark/solid-color family as
	// the agent status badges above. prIndicatorStyle (defined above) remains
	// the neutral/unknown fallback for the board glyph.
	prMergeableStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	prConflictingStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	prBlockedStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("215"))
	prDraftStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	cardNumberStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	// subIssueStyle renders GitHub's native sub-issue relationship lines
	// (#460) -- both the parent/has-children and child/is-sub-issue lines --
	// in a single muted gray, deliberately distinct from PR purple (183) and
	// the agent/action status hues so structural metadata isn't misread as
	// status.
	subIssueStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	// progressCompleteStyle marks a fully-complete progress bar (e.g.
	// milestone/sub-issue completion), reusing the same success green (114)
	// as agentDoneStyle/prMergeableStyle/gitAddedStyle/statusSuccessStyle,
	// deliberately distinct from PR purple (183) and the other status hues.
	progressCompleteStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	hintKeyStyle          = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15"))
	hintDescStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	// barButtonStyles are the two shades the tall action bar alternates between,
	// so neighbouring full-width blocks read as separate buttons without a gap
	// cell. Each sets both its background and foreground, so the block is
	// legible whatever theme the terminal uses.
	barButtonStyles = [2]lipgloss.Style{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("238")),
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("242")),
	}
	// Git status segment styles (status bar), lazygit-style but muted to match
	// the rest of the palette: additions green, deletions red, push/pull
	// (ahead/behind) share one gentle orange since they're both just "sync"
	// state, not a warning.
	gitAddedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	gitDeletedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	gitAheadStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("215"))
	gitBehindStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("215"))
	// Status bar message styles use a dedicated renderer with forced ANSI256
	// so that colored messages always render, even in non-TTY environments.
	statusRenderer     = newStatusRenderer()
	statusErrorStyle   = statusRenderer.NewStyle().Foreground(lipgloss.Color("203"))
	statusWarningStyle = statusRenderer.NewStyle().Foreground(lipgloss.Color("222"))
	statusSuccessStyle = statusRenderer.NewStyle().Foreground(lipgloss.Color("114"))
	// dispatchSegmentStyle colors the normal ("on", no error) dispatch loop
	// status bar segment. The failing (LastError set) variant reuses
	// statusErrorStyle instead, consistent with other error states in the
	// status bar.
	dispatchSegmentStyle = statusRenderer.NewStyle().Foreground(lipgloss.Color("75"))
	// filterSegmentStyle colors the active-filter status-bar segment (#654),
	// deliberately distinct from PR purple (183) and dispatch blue (75).
	filterSegmentStyle = statusRenderer.NewStyle().Foreground(lipgloss.Color("140"))
)

// filterGlyph marks the active-filter status-bar segment (#654).
const filterGlyph = "⚑"

// filterSegmentNameMaxLen bounds the named selection shown in the active-filter
// status-bar segment's full form, mirroring milestoneStatusTitleMaxLen's
// precedent (mode_handlers.go).
const filterSegmentNameMaxLen = 20

// newStatusRenderer creates a lipgloss renderer with ANSI256 forced,
// so status bar messages always display colors regardless of TTY detection.
func newStatusRenderer() *lipgloss.Renderer {
	r := lipgloss.NewRenderer(io.Discard)
	r.SetColorProfile(termenv.ANSI256)
	return r
}

// labelPalette contains 8 muted 256-color ANSI codes for label coloring.
var labelPalette = []lipgloss.Color{
	lipgloss.Color("168"), // rose
	lipgloss.Color("114"), // green
	lipgloss.Color("75"),  // blue
	lipgloss.Color("222"), // gold
	lipgloss.Color("174"), // salmon
	lipgloss.Color("152"), // mauve
	lipgloss.Color("80"),  // teal
	lipgloss.Color("215"), // orange
}

// semanticLabelColors maps common label names (lowercase) to specific palette colors.
var semanticLabelColors = map[string]lipgloss.Color{
	"bug":           lipgloss.Color("168"),
	"critical":      lipgloss.Color("168"),
	"feature":       lipgloss.Color("114"),
	"enhancement":   lipgloss.Color("114"),
	"design":        lipgloss.Color("75"),
	"question":      lipgloss.Color("75"),
	"docs":          lipgloss.Color("222"),
	"documentation": lipgloss.Color("222"),
	"infra":         lipgloss.Color("174"),
	"ops":           lipgloss.Color("174"),
	"chore":         lipgloss.Color("152"),
	"refactor":      lipgloss.Color("152"),
	"test":          lipgloss.Color("80"),
	"testing":       lipgloss.Color("80"),
	"backend":       lipgloss.Color("215"),
	"ui":            lipgloss.Color("215"),
}

// labelColor returns a deterministic color for a label.
// If the label has a provider-supplied hex color, it is used directly.
// Otherwise, semantic labels get fixed colors; unknown labels use FNV-32 hash.
func labelColor(label Label) lipgloss.Color {
	if label.Color != "" {
		return lipgloss.Color("#" + label.Color)
	}
	lower := strings.ToLower(label.Name)
	if c, ok := semanticLabelColors[lower]; ok {
		return c
	}
	h := fnv.New32a()
	h.Write([]byte(lower))
	return labelPalette[h.Sum32()%uint32(len(labelPalette))]
}

// boardMode represents the current interaction mode of the board.
type boardMode int

const (
	normalMode boardMode = iota
	createMode
	creatingMode
	loadingMode
	errorMode
	configMode
	prPickerMode
	searchMode
	helpMode
	labelConfirmMode
	closeConfirmMode
	// trustConfirmMode is the in-app re-approval prompt (#640): entered by
	// main.go, before Update() is ever called, when the local config is
	// untrusted but the trust store already holds an entry for a previous
	// version of this same repo identity (trustConfirmEntry, main.go).
	// There is no keypress that enters this mode -- it has no
	// b.Update case that transitions into it.
	trustConfirmMode
	commentMode
	deleteMode
	filterMode
	// filterSearchMode is the filter picker's type-to-narrow query input:
	// the picker stays on screen while Board.filterQuery has focus.
	filterSearchMode
	assignMode
	gitPanelMode
	dispatchMode
	prListMode
	milestoneListMode
	agentListMode
	// actionMenuMode is the action menu (mobile compact UI): a cursor list of
	// the active keymap's built-in commands, opened by enter from the card list
	// or the detail panel and run through dispatchBinding.
	actionMenuMode
)

const (
	statusMessageDuration     = 3 * time.Second
	longStatusMessageDuration = 30 * time.Second
	noneAssignee              = "(none)"
)

const (
	cenciWatchInitialBackoff = 1 * time.Second
	cenciWatchMaxBackoff     = 30 * time.Second
)

// cenciWatchClearThreshold is the number of consecutive cenci-watch watcher
// errors, with no intervening successful snapshot, required before the
// dispatch status-bar segment is cleared live. A lone transient blip (1
// error) is tolerated since the reconnect backoff ladder self-heals within
// ~1s; only a second consecutive error clears the segment (#333).
const cenciWatchClearThreshold = 2

// gitStatusPollInterval is the fixed interval for the background git status
// poll (a fallback for out-of-app changes), independent of any fetch/refresh
// completion so it can't spin on an ambiguous read result.
const gitStatusPollInterval = 12 * time.Second

// sysUsagePollInterval is the fixed interval for the host CPU/memory poll
// behind the status bar's system-usage segment (#677). A fixed constant, like
// gitStatusPollInterval -- there is no config key for it. Board.sysPollInterval
// carries it so tests can shorten it.
const sysUsagePollInterval = 2 * time.Second

// metadataTTLMultiplier and minMetadataTTL together determine how long
// collaborators/authenticated-user/repo-labels are cached before an
// automatic refresh cycle (periodic tick, post-action auto-refresh) is
// allowed to re-fetch them. The TTL is a multiple of refreshInterval, floored
// at minMetadataTTL so a short refresh_interval (e.g. 1m) can't cause
// metadata thrash. Explicit user actions (manual 'r', config save, error
// retry) always bypass this TTL and force a full metadata fetch.
const (
	metadataTTLMultiplier = 6
	minMetadataTTL        = 30 * time.Minute
)

// Agent window status values reported by the cenci-watch daemon (plain strings).
// Not every status is named here — "done", "stopped", and "idle" are used as
// literals elsewhere (agentStatusSymbol, agentCounts) matching view.go's
// existing convention.
const (
	agentStatusRunning   = "running"
	agentStatusNeedInput = "need-input"
	agentStatusFailed    = "failed"
)

// filterType represents the category of a filter selection.
type filterType int

const (
	filterTypeNone filterType = iota
	filterByLabel
	filterByAssignee
	filterByMilestone
	filterByHierarchy
	filterByDependency
)

// Fixed row values of the Hierarchy filter category. They are app-defined
// (not card data); the picker adds the card glyph at render time only.
// Leaves is the actionable work: a card with no open sub-issues, whether it is
// standalone, a child, or a parent whose sub-issues are all closed.
const (
	hierarchyParentsValue   = "Parents"
	hierarchySubIssuesValue = "Sub-issues"
	hierarchyLeavesValue    = "Leaves"
)

// Fixed row values of the Dependencies filter category, app-defined like the
// Hierarchy rows. Blocked means at least one open blocker (BlockedByCount,
// GitHub's open-only count); Unblocked is its complement, so a card whose
// blockers are all closed -- or that never had any -- is Unblocked.
const (
	dependencyBlockedValue   = "Blocked"
	dependencyUnblockedValue = "Unblocked"
)

// filterItem represents a single selectable row in the filter picker.
type filterItem struct {
	itemType filterType
	value    string
}

// filterGroup is one category tab of the filter picker: its rows, all of
// itemType, under an app-defined title.
type filterGroup struct {
	itemType filterType
	title    string
	items    []filterItem
}

// filterSelection is a single (category, value) entry in a Board's active
// filter set (#652). filterSet stores these as an ordered slice -- deterministic
// iteration, copy-safe under BubbleTea's value-copied Board, and comparable
// elements for slices.Equal in tests.
type filterSelection struct {
	itemType filterType
	value    string
}

// filterSet is the set of active filter selections. It is always replaced
// wholesale (a fresh slice or nil), never appended-to or element-mutated in
// place, since Board is copied by value through every Update() handler.
type filterSet []filterSelection

// LinkedPR represents a pull request linked to a card.
//
// IsDraft/Mergeable/MergeStateStatus/State mirror provider.LinkedPR's raw
// GitHub fields verbatim; deriving a status/glyph/style from them is
// presentation logic that lives in view.go (prStatus, prStatusSymbol,
// prStatusStyle).
type LinkedPR struct {
	Number           int
	Title            string
	URL              string
	Branch           string
	IsDraft          bool
	Mergeable        string
	MergeStateStatus string
	State            string
}

// Blocker mirrors provider.Blocker's raw GitHub fields verbatim: a single
// issue from a card's blockedBy connection (#628, #630). Deriving a
// human-facing status glyph/style, or comparing RepoNameWithOwner against
// the board's own configured repo to detect a cross-repo blocker, is
// presentation logic that lives in view.go, not here.
type Blocker struct {
	Number            int
	State             string
	URL               string
	RepoNameWithOwner string
}

// Milestone represents a repository-wide GitHub milestone shown in the
// Milestones modal (i), independent of any board card. Distinct from
// Card.Milestone (a plain string naming the milestone a card belongs to,
// used for filter matching) -- this type carries the full aggregate data
// (progress, counts, due date, URL) for the repo-wide modal. Mirrors
// provider.Milestone field-for-field via mapMilestones, matching the
// LinkedPR/mapLinkedPRs convention.
type Milestone struct {
	Title              string
	URL                string
	DueOn              *time.Time
	OpenIssueCount     int
	ClosedIssueCount   int
	ProgressPercentage float64
}

// Label represents a card label with an optional hex color.
type Label struct {
	Name  string
	Color string
}

// Assignee represents a user assigned to a card.
type Assignee struct {
	Login string
}

// Card represents a single Kanban card (e.g., a GitHub issue).
//
// ParentNumber/SubIssueCount/SubIssueCompleted mirror provider.Card's
// sub-issue relationship fields (#460, #475): ParentNumber is this card's
// parent issue number (0 if none), SubIssueCount is this card's sub-issue
// count (0 if none), and SubIssueCompleted is how many of those sub-issues
// are closed (0 if none).
//
// BlockedByCount/TotalBlockedByCount/BlockingCount/TotalBlockingCount/
// Blockers mirror provider.Card's issue-dependency fields (#628, #630)
// verbatim: BlockedByCount/BlockingCount are GitHub's open-only counts,
// TotalBlockedByCount/TotalBlockingCount include closed issues too, and
// Blockers is the bounded (first 10) list of issues blocking this one, with
// no state filtering or dedup applied.
type Card struct {
	Number            int
	Title             string
	Labels            []Label
	Body              string
	URL               string
	LinkedPRs         []LinkedPR
	Assignees         []Assignee
	Milestone         string
	CreatedAt         time.Time
	ParentNumber      int
	SubIssueCount     int
	SubIssueCompleted int

	BlockedByCount      int
	TotalBlockedByCount int
	BlockingCount       int
	TotalBlockingCount  int
	Blockers            []Blocker
}

// refreshTickMsg is sent when the periodic refresh timer fires. gen is the
// Board.refreshTickGen the tick was scheduled under; handleRefreshTick ignores
// any tick that is not the most recently scheduled one.
type refreshTickMsg struct {
	gen uint64
}

// cleanupFollowUpTickMsg is sent when a cleanup follow-up fetch timer fires.
// gen is the Board.followUpGen the tick was scheduled under; a stale one does
// nothing. It is independent of refreshInterval.
type cleanupFollowUpTickMsg struct {
	gen uint64
}

// actionResultMsg is sent when an async shell action completes.
type actionResultMsg struct {
	success bool
	message string
}

// agentSnapshotMsg is sent when the cenci-watch watcher delivers a new state snapshot.
type agentSnapshotMsg struct {
	snapshot *cenciwatch.StateSnapshot
}

// cenciWatchErrorMsg is sent when reading from the cenci-watch watcher fails.
type cenciWatchErrorMsg struct {
	err error
}

// cenciWatchRetryMsg is sent when the cenci-watch reconnect backoff timer fires.
type cenciWatchRetryMsg struct{}

// gitStatusMsg is sent when a git status read completes (success or failure).
type gitStatusMsg struct {
	status gitdetect.Status
	err    error
}

// gitStatusTickMsg is sent when the background git status poll timer fires.
type gitStatusTickMsg struct{}

// sysUsageMsg is sent when a host CPU/memory read completes (success or
// failure). It carries the raw sample; the CPU percentage is derived in Update
// from the previous sample, so the reader stays stateless (#677).
type sysUsageMsg struct {
	sample sysstat.Sample
	err    error
}

// sysUsageTickMsg is sent when the host-usage poll timer fires.
type sysUsageTickMsg struct{}

// configSavedMsg is sent when a config file has been saved successfully. It
// carries the provider name and "owner/repo" that were just written: a
// BoardProvider is bound to one owner/repo at construction, so the handler
// needs them to rebuild the provider and retarget the board. Without that,
// saving a different repo only refreshes the previous one.
type configSavedMsg struct {
	provider string
	repo     string
	// savedFilters is the target repository's persisted filter set, read from
	// the runtime-state file by saveConfigCmd so handleConfigSaved can restore
	// it on a repo switch without doing disk I/O in Update (#664).
	savedFilters []config.FilterSelection
	// savedSortNewestFirst is the target repository's resolved sort direction
	// (per-repo state, then legacy global state, then the board's own
	// configSortNewestFirst), read the same way as savedFilters so
	// handleConfigSaved can apply it without doing disk I/O in Update.
	savedSortNewestFirst bool
}

// configSaveErrorMsg is sent when saving a config file fails.
type configSaveErrorMsg struct{ err error }

// sortOrderSavedMsg is sent when the sort direction has been persisted to the
// runtime-state file successfully.
type sortOrderSavedMsg struct{}

// sortOrderSaveErrorMsg is sent when persisting the sort direction fails.
type sortOrderSaveErrorMsg struct{ err error }

// filtersSavedMsg is sent when the active filter set has been persisted to the
// runtime-state file successfully (or a newer save superseded it). It is silent.
type filtersSavedMsg struct{}

// filtersSaveErrorMsg is sent when persisting the active filter set fails.
type filtersSaveErrorMsg struct{ err error }

// prevCardInfo stores a card's column position and metadata for departure detection.
type prevCardInfo struct {
	colIdx int
	title  string
	labels []string
	// missingSeen marks a card already absent from one fetch; a missing card
	// only counts as departed once it stays missing on a second consecutive
	// fetch, so transient fetch glitches don't trigger cleanup.
	missingSeen bool
	// movedSeen marks a card already observed in a different column on one
	// fetch; a moved card only counts as departed once the move holds on a
	// second consecutive fetch, so a single bad fetch that misplaces cards
	// (e.g. a dropped-label fallback) can't trigger cleanup board-wide.
	movedSeen bool
}

// Column represents a Kanban column containing cards.
type Column struct {
	Title        string
	Cards        []Card
	Cursor       int
	ScrollOffset int
}

// boardFetchedMsg is sent when the provider successfully returns board data.
type boardFetchedMsg struct {
	board             provider.Board
	collaborators     []provider.Assignee
	authenticatedUser string
	collaboratorErr   error
	repoLabels        []string
	labelErr          error
	// metadataRequested records whether this fetch cycle asked fetchBoardCmd
	// to include collaborators/authenticated-user/labels, so the handler
	// knows whether to advance lastMetadataFetch.
	metadataRequested bool
	// openPRs is the repo-wide open pull request listing fetched alongside
	// the board (every cycle, not TTL-gated), feeding the status-bar PR
	// indicator. openPRsFetched distinguishes a successful listing — even an
	// empty one — from a failed/absent fetch (non-fatal, like metadata): when
	// false, the handler keeps the previously known count.
	openPRs        []provider.LinkedPR
	openPRsFetched bool
}

// boardFetchErrorMsg is sent when the provider fails to fetch board data.
type boardFetchErrorMsg struct {
	err error
}

// cardCreatedMsg is sent when the provider successfully creates a card.
type cardCreatedMsg struct {
	card provider.Card
}

// cardCreateErrorMsg is sent when the provider fails to create a card.
type cardCreateErrorMsg struct {
	err error
}

// editorFinishedMsg is sent when the external editor process closes.
type editorFinishedMsg struct {
	editedContent   string
	originalContent string
	card            Card
	err             error
}

// cardUpdatedMsg is sent when the provider successfully updates a card.
type cardUpdatedMsg struct {
	card provider.Card
}

// cardUpdateErrorMsg is sent when the provider fails to update a card.
type cardUpdateErrorMsg struct {
	err error
}

// labelCreatedMsg is sent when a label has been created successfully.
type labelCreatedMsg struct{}

// labelCreateErrorMsg is sent when creating a label fails.
type labelCreateErrorMsg struct{ err error }

// labelConfirmState groups fields related to the label confirmation prompt.
type labelConfirmState struct {
	card          Card
	title         string
	body          string
	allLabels     []string
	unknownLabels []string
	currentIdx    int
}

// closeConfirmState groups fields related to the close-card confirmation prompt.
type closeConfirmState struct {
	card Card
}

// trustConfirmState groups fields for the stale-trust re-approval prompt
// (trustConfirmMode, #640): the untrusted local config's current hash, the
// repo identity it was matched against (config.TrustEntry.Path, resolved by
// resolveTrustIdentity), and the stale entry's Note carried forward for
// display and preservation on accept.
type trustConfirmState struct {
	hash     string
	identity string
	note     string
}

// cardClosedMsg is sent when a card has been closed successfully.
type cardClosedMsg struct {
	card Card
}

// cardCloseErrorMsg is sent when closing a card fails.
type cardCloseErrorMsg struct {
	err error
}

// deleteStep represents which step of the two-step delete-confirm flow is active.
type deleteStep int

const (
	deleteStepComment deleteStep = iota
	deleteStepConfirm
)

// deleteState groups fields related to the delete-confirm modal's two steps:
// an optional-comment step and a retype-to-confirm step.
type deleteState struct {
	card         Card
	step         deleteStep
	commentInput textinput.Model
	confirmInput textinput.Model
	mismatchMsg  string
}

// deleteCommentPostedMsg is sent when addCommentForDeleteCmd successfully
// posts the delete flow's optional comment.
type deleteCommentPostedMsg struct {
	card Card
}

// deleteCommentErrorMsg is sent when addCommentForDeleteCmd fails to post the
// delete flow's optional comment. The delete must not proceed.
type deleteCommentErrorMsg struct {
	err error
}

// cardDeletedMsg is sent when deleteCardCmd successfully deletes a card.
type cardDeletedMsg struct {
	card Card
}

// cardDeleteErrorMsg is sent when deleteCardCmd fails to delete a card.
type cardDeleteErrorMsg struct {
	err error
	// commentPosted is true when this failure was reached via the
	// comment-then-delete chain (the comment successfully posted before
	// DeleteCard failed), indicating a partial-success state.
	commentPosted bool
}

// commentState groups fields related to the comment input modal.
type commentState struct {
	input             textinput.Model
	pendingAction     config.Action
	pendingCard       Card
	boardScope        bool
	prScope           bool
	fromDetailFocused bool
}

// pendingPRAction carries a scope: pr action (and any comment already
// gathered for it) while the PR picker is open, awaiting the user's PR
// selection. A nil pendingPRAction on Board means the picker's Enter key
// falls back to its original open-URL behavior.
type pendingPRAction struct {
	action  config.Action
	comment string
}

// assignItem represents a single entry in the assignee picker list.
type assignItem struct {
	login      string
	isAssigned bool
	isMe       bool
}

// assignState groups fields related to the assignee picker modal.
type assignState struct {
	items  []assignItem
	cursor int
}

// assigneesUpdatedMsg is sent when assignees have been updated successfully.
type assigneesUpdatedMsg struct {
	card provider.Card
}

// assigneesUpdateErrorMsg is sent when updating assignees fails.
type assigneesUpdateErrorMsg struct {
	err error
}

// gitPanelItem represents a single entry in the git panel picker list. action
// is the resolved config.Action key resolves to in the ModeGitPanel registry
// table (keymap_panels.go's gitPanelItemsFromKeymap), so runGitPanelCommand's
// CommandGitPanelRun can dispatch the cursor-selected entry without a second
// keymap lookup by key.
type gitPanelItem struct {
	// key is exempt from sanitizeSingleLine: every key value originates
	// from a ParseSequence-canonicalized Entry.Sequence table key (same
	// exemption rationale as Hint.Key in statusbar.go), so it can never
	// carry hostile content.
	key    string
	name   string
	action config.Action
}

// gitPanelState groups fields related to the git panel modal.
type gitPanelState struct {
	items  []gitPanelItem
	cursor int
}

// actionMenuItem is one row of the action menu. A separator row has an empty
// label and a zero binding; every other row carries the binding dispatchBinding
// runs when the row is chosen.
type actionMenuItem struct {
	label   string
	key     string
	binding keymap.Binding
}

// actionMenuState groups fields related to the action menu modal. origin is
// the mode the menu was opened from (ModeNormal or ModeDetail): it picks the
// dispatcher a chosen row runs through.
type actionMenuState struct {
	items  []actionMenuItem
	cursor int
	origin keymap.Mode
}

// prListEntry is one row in the global PR list: a linked PR together with the
// card and column it belongs to, so rows stay disambiguated across the board.
type prListEntry struct {
	pr          LinkedPR
	cardNumber  int
	columnTitle string
}

// prListState groups fields related to the global PR list modal.
//
// Rendering/handling precedence: loading -> err -> loaded. While loading,
// entries holds the card-linked fallback aggregated from the board; when the
// repo-wide fetch succeeds, entries is replaced with every open PR in the
// repository; on error, the fallback entries are kept and err records the
// sanitized failure.
type prListState struct {
	entries    []prListEntry
	cursor     int
	loading    bool
	err        string
	generation uint64
}

// openPRsMsg is sent when fetchOpenPRsCmd finishes listing the repository's
// open pull requests for the PR list modal.
type openPRsMsg struct {
	prs        []provider.LinkedPR
	err        error
	generation uint64
}

// milestoneListState groups fields related to the Milestones modal.
//
// Rendering/handling precedence: loading -> err -> loaded. Unlike
// prListState, there is no card-linked fallback: entries stays empty (nil)
// in both the loading and err states, and is only populated on a successful
// fetch -- this is one fast repo-wide query with no board-derived substitute
// (a board-derived row would have no counts, no progress and no URL).
type milestoneListState struct {
	entries    []Milestone
	cursor     int
	loading    bool
	err        string
	generation uint64
}

// milestonesFetchedMsg is sent when fetchMilestonesCmd finishes listing the
// repository's open milestones for the Milestones modal.
type milestonesFetchedMsg struct {
	milestones []provider.Milestone
	err        error
	generation uint64
}

// agentListEntry is one row in the agents list modal: a cenci-watch window
// together with the board card it joins to. cardNumber is 0 when the window
// name doesn't join to any visible card (same join rule as
// agentStatusForNumber).
type agentListEntry struct {
	window      cenciwatch.WindowState
	machine     *cenciwatch.HerdrMachine // informational row when no terminal fits or is present
	cardNumber  int
	columnTitle string
}

// agentListState groups fields related to the agents list modal. Rows are not
// stored: they are derived live from the streamed snapshot by
// agentListEntries(), so the cursor must be re-clamped wherever the snapshot
// is replaced while the modal is open. cardNumber, when non-zero, scopes the
// modal to that card's windows (the multi-window case of the s jump); 0 is
// the global w modal.
type agentListState struct {
	cursor     int
	cardNumber int
	// Follow the selected program through Watch's attention-first ordering.
	core *cenciwatch.CoreRef
	name string
	lost bool
}

// Agents-modal state messages, shared by viewAgentListModal and
// handleAgentJumpKey's zero-window branch so the modal and the s jump report
// the same cenciwatch state the same way.
const (
	agentListMsgNotEnabled = "cenci-watch is not enabled"
	agentListMsgWaiting    = "Waiting for cenci-watch daemon..."
	agentListMsgNoWindows  = "No agent windows"
)

// dispatchState groups fields related to the agent dispatch modal.
type dispatchState struct {
	loading    bool
	err        string
	running    bool
	repo       string
	dir        string
	enrolled   bool
	lastResult string
	lastLines  []string

	// loop is the daemon-owned background dispatch loop state, decoded
	// verbatim from the "loop" object in `cenci dispatch status --json`
	// (ticket #313). Upstream, that object is the same producer type as the
	// socket snapshot's "dispatch" object (cenci's watch.DispatchState), so
	// both wire boundaries decode into the one cenciwatch.DispatchState type
	// (#402). The dispatch modal renders this state and also toggles it on/off
	// via the built-in 'l' key (a confirmed toggleLoopCmd, #433). loop is nil
	// only when the top-level "loop" key was
	// entirely absent from the decoded JSON (a cenci binary that
	// predates this feature); in that case loopErr holds a guard message.
	loop    *cenciwatch.DispatchState
	loopErr string

	// confirmingLoop is true while the modal is showing the two-step
	// confirmation prompt for a loop on/off toggle. The loop is a persistent,
	// fleet-wide daemon setting shared by every enrolled repo, so flipping it
	// is gated behind an explicit y/n confirm in BOTH directions (#433).
	confirmingLoop bool
}

// dispatchStatusMsg is sent when queryDispatchStatusCmd finishes querying
// cenci for the current repo's dispatch enrollment status. loop carries the
// CLI's "loop" object, decoded into the shared cenciwatch.DispatchState
// wire type (see dispatchState.loop).
type dispatchStatusMsg struct {
	repo     string
	dir      string
	enrolled bool
	loop     *cenciwatch.DispatchState
	err      string
}

// dispatchEnrollMsg is sent when toggleEnrollCmd finishes enrolling or
// unenrolling the current repo with cenci.
type dispatchEnrollMsg struct {
	err string
}

// dispatchRunMsg is sent when dispatchOnceCmd finishes running a fleet-wide
// dispatch pass.
type dispatchRunMsg struct {
	result string
	err    string
	lines  []string
}

// dispatchLoopToggleMsg is sent when toggleLoopCmd finishes turning the
// fleet-wide dispatch loop on or off. Like dispatchEnrollMsg it only carries
// an exec-status error; the authoritative new loop state is obtained by a
// follow-up queryDispatchStatusCmd re-query, not from the toggle's stdout.
type dispatchLoopToggleMsg struct {
	err string
}

// configState groups fields related to the config modal.
type configState struct {
	providerOptions []string
	providerIndex   int
	repoInput       textinput.Model
	focus           int
	localPath       string
	firstLaunch     bool
	configSaved     bool
}

// createState groups fields related to the create-card modal.
type createState struct {
	titleInput      textarea.Model
	labelInput      textinput.Model
	assigneeOptions []string // ["(none)", "user (me)", "collab1", ...]
	assigneeIndex   int      // currently selected index
	pendingAssignee string   // login to assign after card creation
	focus           int      // 0=title, 1=label, 2=assignee
}

// Board is the top-level model implementing tea.Model.
type Board struct {
	Columns            []Column
	ActiveTab          int
	Width              int
	Height             int
	mode               boardMode
	validationErr      string
	provider           provider.BoardProvider
	spinner            spinner.Model
	loadErr            string
	statusBar          StatusBar
	loaded             bool
	defaultActions     map[string]config.Action
	columnConfigs      []config.ColumnConfig
	executor           action.Executor
	repoOwner          string
	repoName           string
	providerName       string
	sessionMaxLen      int
	normalHints        []Hint
	comment            commentState
	assign             assignState
	config             configState
	create             createState
	detailFocused      bool
	detailScrollOffset int
	prPickerIndex      int
	pendingPRAction    *pendingPRAction
	// pendingSeq holds the canonical, space-separated keys typed so far of an
	// unfinished multi-key sequence (e.g. "P" while waiting for the "f" of
	// "P f") -- stored in keymap.Sequence.String()'s canonical form, not the
	// rune-concatenated "Pf". Since #489 this is the registry's own
	// pending-sequence state (keymap_dispatch.go's dispatchKey/
	// handlePendingSeqKey): built-ins and inline actions both participate,
	// on any key, upper or lower -- there is no separate uppercase-only gate
	// anymore. While non-empty, normal-mode/detail-focused key handling
	// routes every key to handlePendingSeqKey. pendingSeqAlt records whether
	// Alt was held on any key of the sequence, so Alt+prefix triggers
	// comment mode exactly like Alt on a single-key action.
	pendingSeq    string
	pendingSeqAlt bool
	// pendingRefs holds the selected card's references (body #N refs plus
	// the card's open blockers) while the nav.reference (default "g r")
	// which-key prompt is active (see handleReferenceNavKey/
	// handlePendingRefKey/cardReferences in references.go). It is a
	// dedicated state, not a reuse of pendingSeq, so reference labels
	// ('a'-'z') can never collide with or be swallowed by an unrelated
	// in-flight keymap sequence.
	pendingRefs     []cardRef
	refreshing      bool
	refreshInterval time.Duration
	// refreshTickGen numbers the periodic refresh timer chain: every
	// scheduleRefreshTick call bumps it, so only the most recently scheduled
	// tick acts and a manual refresh never leaves a second chain running.
	refreshTickGen uint64
	// followUpGen numbers the cleanup follow-up fetch tick the same way.
	// handleBoardFetched bumps it on every fetch (cancelling any outstanding
	// follow-up) and resetRepoScopedState bumps it on a repo switch.
	followUpGen uint64
	// followUpDelay is how long after a Guard C/D deferral the confirming
	// fetch runs. NewBoard sets cleanupFollowUpDelay; tests shorten it.
	followUpDelay     time.Duration
	lastMetadataFetch time.Time
	metadataTTL       time.Duration
	prevCards         map[int]prevCardInfo
	// cleanupBreakerWarning holds a status-bar warning set by
	// detectDepartures when the cleanup circuit breaker trips. It's a
	// transient hand-off: handleBoardFetched applies it as the timed status
	// message right after "Board refreshed"/"Filter has no matches" (which
	// would otherwise clobber it, since SetTimedMessage mutates the status
	// bar synchronously), then clears it. Empty means no trip occurred.
	cleanupBreakerWarning string
	// startupWarning holds a status-bar warning seeded from Config.Notices at
	// startup (e.g. an untrusted-local-config strip notice, #568). It's a
	// one-shot transient hand-off mirroring cleanupBreakerWarning: consumed
	// as a timed status message on the first successful board fetch
	// (handleBoardFetched, update.go), then cleared. Empty means nothing to
	// show.
	startupWarning              string
	searchQuery                 string
	searchInput                 textinput.Model
	helpScrollOffset            int
	helpFromDetailFocused       bool
	workingLabel                string
	mouseEnabled                bool
	layoutPref                  layoutPref
	glyphPref                   glyphPref
	labelConfirm                labelConfirmState
	closeConfirm                closeConfirmState
	trustConfirm                trustConfirmState
	delete                      deleteState
	filterGroups                []filterGroup
	filterTab                   int
	filterCursor                int
	filterQuery                 textinput.Model
	filters                     filterSet
	collaborators               []Assignee
	authenticatedUser           string
	repoLabels                  []string
	cenciWatcher                cenciwatch.Watcher
	agentSnapshot               *cenciwatch.StateSnapshot
	herdrHost                   bool
	herdrUnavailable            bool
	herdrWatcher                cenciwatch.Watcher
	cenciSnapshot               *cenciwatch.StateSnapshot // separate tmux state when displaying Herdr agents
	displayAgents               []cenciwatch.WindowState  // projected once per update, never for cleanup or commands
	agentBackoff                time.Duration
	cenciWatchConsecutiveErrors int
	// tmuxSession is the tmux session name this lazyboards instance runs in,
	// resolved once at startup (empty when not inside tmux). The agents list is
	// scoped to it so an instance surfaces only the agents in its own session
	// (#410); empty means "not in tmux", which disables the scoping.
	tmuxSession string
	gitReader   gitdetect.Reader
	// sysReader reads the host CPU/memory counters for the status-bar
	// system-usage segment (#677). nil disables the feature: no poll, no
	// segment. main() sets it after NewBoard, via sysReaderFor.
	sysReader sysstat.Reader
	// sysPrevSample is the baseline the next sample's CPU delta is computed
	// against. nil until the first successful read; kept across a read error
	// so the next successful read yields a delta immediately.
	sysPrevSample *sysstat.Sample
	// sysPollInterval is the delay between host-usage polls. NewBoard sets
	// sysUsagePollInterval; tests shorten it.
	sysPollInterval time.Duration
	gitPanel        gitPanelState
	actionMenu      actionMenuState
	prList          prListState
	milestoneList   milestoneListState
	agentList       agentListState
	dispatch        dispatchState
	// openPRCount is the repo-wide open-PR total shown by the status-bar PR
	// indicator, updated by every successful ListOpenPRs result (board fetch
	// cycles and the v modal's fetch). -1 is the "never fetched" sentinel:
	// prIndicatorCount falls back to the card-linked sum until the first
	// successful listing, mirroring prListState's fallback precedence.
	openPRCount int
	// sortNewestFirst controls the board-wide card sort order applied by
	// sortColumns: true sorts every column newest-created-first, false
	// oldest-first (the default, #503). Toggled at runtime by the 'u' key
	// (#412) and seeded at startup by config.ResolveSortNewestFirst, keyed
	// per repository. handleConfigSaved's repo-switch retarget branch
	// reassigns it too, from the target repository's own resolved
	// direction.
	sortNewestFirst bool
	// configSortNewestFirst is the config file's sort_order-field default
	// only (cfg.SortNewestFirstValue(), with no repo or state-file layer
	// applied) -- seeded once from cfg at startup by seedFromState and
	// reused by handleConfigSaved's repo-switch retarget branch, since
	// neither has a config.Config in hand later to recompute
	// SortNewestFirstValue() from.
	configSortNewestFirst bool
	// statePath is the runtime-state file the 'u' toggle persists the sort
	// direction to (config.DefaultStatePath, #503). Empty means "nowhere to
	// save": toggling still works, it just won't survive a restart.
	statePath string
	// stateSaves orders this process's runtime-state saves (sort direction and
	// per-repo filters, #664). A pointer allocated in NewBoard so every Board
	// copy shares one sequence, like keys.
	stateSaves *stateSaveSeq
	// trustPath is the resolved trust-store file path (config.DefaultTrustPath,
	// #568), threaded into saveConfigCmd so an in-app config Save() carries
	// trust forward across the local config file rewrite (config.Save's
	// carry-forward). Empty means no trust store is available to update.
	trustPath string
	// updateCheckEnabled mirrors config.Config.UpdateCheckValue(): whether
	// Init() should kick off the startup version-update check (#444).
	updateCheckEnabled bool
	// keys is the active, immutable, resolved keymap that dispatchKey/
	// handlePendingSeqKey/registryHints consult (#489). *keymap.Keymap never
	// mutates after keymap.Resolve constructs it, so it is safe to share
	// across Board's value copies without a deep copy. NewBoard seeds it with
	// the built-in defaults (config.DefaultKeymap); main.go layers the loaded
	// config's own keymaps: on top once at startup, with the fully resolved
	// config.ResolveKeymap result via withKeymap.
	keys *keymap.Keymap
	// providerFactory builds a BoardProvider for a provider name and an
	// owner/repo pair. Providers are bound to one repository at construction,
	// so retargeting the board at a repo saved in the config modal requires
	// building a new one; main.go injects this after NewBoard (like statePath
	// and tmuxSession) so the factory can reuse the already-authenticated API
	// clients. Nil means "cannot retarget at runtime": a repo change then
	// reports that rather than silently refreshing the previous repo.
	providerFactory func(providerName, owner, repo string) (provider.BoardProvider, error)
}

// splitRepo splits a "owner/repo" identifier into its two halves. ok is false
// unless both halves are present and non-empty.
func splitRepo(repo string) (owner, name string, ok bool) {
	parts := strings.SplitN(repo, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// NewBoard creates a Board in loadingMode (or configMode if firstLaunch).
// Call Init() to start fetching data.
func NewBoard(p provider.BoardProvider, defaultActions map[string]config.Action, columnConfigs []config.ColumnConfig, executor action.Executor, repoOwner, repoName, providerName string, sessionMaxLen int, refreshInterval time.Duration, workingLabel string, mouseEnabled bool, firstLaunch bool, watcher cenciwatch.Watcher, gitReader gitdetect.Reader, updateCheckEnabled bool) Board {
	ti := textarea.New()
	ti.Placeholder = "Title"
	ti.CharLimit = 0
	ti.ShowLineNumbers = false
	ti.KeyMap.InsertNewline.SetEnabled(false)

	li := textinput.New()
	li.Placeholder = "Label"
	li.CharLimit = 50

	s := spinner.New()
	s.Spinner = spinner.Dot

	// Seed the active keymap with the built-in defaults. main.go layers the
	// loaded config's keymaps: on top via withKeymap once config.Load() has
	// produced it; a Board built without that step (tests, the first-launch
	// config modal) still dispatches every built-in command.
	keys, err := config.DefaultKeymap()
	if err != nil {
		// Unreachable in practice: the built-in default tables always
		// resolve against themselves. Log rather than leave keys nil.
		debuglog.Errorf("keymap: failed to resolve the built-in default tables: %v", err)
	}

	ri := textinput.New()
	ri.Placeholder = "owner/repo"
	ri.CharLimit = 100
	ri.Width = configRepoInputWidth

	si := textinput.New()
	si.Placeholder = "Search..."
	si.CharLimit = 100
	si.Prompt = "/ "

	fq := textinput.New()
	fq.CharLimit = 100
	fq.Prompt = "/ "
	// Bound the visible text so a long query scrolls horizontally on one
	// line: viewFilterModal reserves exactly one line for it. The trailing
	// cell is the cursor's.
	fq.Width = modalContentWidth(filterModalWidth) - lipgloss.Width(fq.Prompt) - 1

	metadataTTL := refreshInterval * metadataTTLMultiplier
	if metadataTTL < minMetadataTTL {
		metadataTTL = minMetadataTTL
	}

	b := Board{
		mode:               loadingMode,
		stateSaves:         newStateSaveSeq(),
		provider:           p,
		spinner:            s,
		defaultActions:     defaultActions,
		columnConfigs:      columnConfigs,
		executor:           executor,
		repoOwner:          repoOwner,
		repoName:           repoName,
		providerName:       providerName,
		sessionMaxLen:      sessionMaxLen,
		refreshInterval:    refreshInterval,
		followUpDelay:      cleanupFollowUpDelay,
		sysPollInterval:    sysUsagePollInterval,
		metadataTTL:        metadataTTL,
		workingLabel:       workingLabel,
		mouseEnabled:       mouseEnabled,
		cenciWatcher:       watcher,
		gitReader:          gitReader,
		openPRCount:        -1,
		updateCheckEnabled: updateCheckEnabled,
		keys:               keys,
		config: configState{
			providerOptions: []string{"github", "azure-devops"},
			providerIndex:   0,
			repoInput:       ri,
			localPath:       config.DefaultLocalPath,
			firstLaunch:     firstLaunch,
		},
		create: createState{
			titleInput: ti,
			labelInput: li,
		},
		searchInput: si,
		filterQuery: fq,
	}

	// Card-scope hints are omitted because no columns/cards are loaded yet;
	// rebuildNormalHints adds them after the first board fetch.
	b.rebuildNormalHints()
	b.statusBar = NewStatusBar(b.normalHints)

	if firstLaunch {
		b.enterConfigMode()
	}

	return b
}

// metadataDue reports whether collaborators/authenticated-user/repo-labels
// should be re-fetched: either they have never been fetched, or the
// metadataTTL has elapsed since the last successful metadata fetch.
func (b Board) metadataDue() bool {
	return b.lastMetadataFetch.IsZero() || time.Since(b.lastMetadataFetch) >= b.metadataTTL
}

// enterConfigMode sets up configMode with pre-populated values from runtime.
func (b *Board) enterConfigMode() {
	b.mode = configMode
	b.config.focus = 0
	b.validationErr = ""
	b.config.repoInput.Blur()
	b.syncModalInputWidths()

	if b.repoOwner != "" && b.repoName != "" {
		b.config.repoInput.SetValue(b.repoOwner + "/" + b.repoName)
	} else {
		b.config.repoInput.SetValue("")
	}

	b.config.providerIndex = 0
	for i, opt := range b.config.providerOptions {
		if opt == b.providerName {
			b.config.providerIndex = i
			break
		}
	}
}

// enterGitPanel opens the git menu modal, populating its items from the
// ModeGitPanel registry table (keymap_panels.go's gitPanelItemsFromKeymap).
// b.defaultActions (config.DefaultGitActions() when the working tree is a
// git repo, nil/empty otherwise) is consulted only as the "is this a git
// repo" availability gate -- it no longer supplies the item list itself, so
// if no default git actions are available this is a no-op and the panel
// does not open.
func (b *Board) enterGitPanel() {
	if len(b.defaultActions) == 0 {
		return
	}

	b.gitPanel = gitPanelState{items: b.gitPanelItemsFromKeymap(), cursor: 0}
	b.mode = gitPanelMode
	b.statusBar.SetActionHints(b.gitPanelHints())
}

// enterActionMenu opens the action menu from origin (ModeNormal or
// ModeDetail), mirroring enterGitPanel: build the rows, put the cursor on the
// first non-separator row, set the mode and the menu's hint bar. With nothing
// to list it shows a timed message instead and stays where it is.
func (b *Board) enterActionMenu(origin keymap.Mode) tea.Cmd {
	items := b.actionMenuItems(origin)
	if len(items) == 0 {
		return b.statusBar.SetTimedMessage("No actions available", StatusInfo, statusMessageDuration)
	}
	b.actionMenu = actionMenuState{items: items, cursor: 0, origin: origin}
	b.mode = actionMenuMode
	b.statusBar.SetActionHints(b.actionMenuHints())
	return nil
}

// enterPRList opens the global PR list modal, which surveys every open PR in
// the repository. The card-linked PRs aggregated here (across all columns and
// cards, deliberately ignoring any active search/filter) render immediately
// as a fallback while the caller's repo-wide fetch (fetchOpenPRsCmd) is in
// flight; handleOpenPRsFetched then replaces them with the full repo-wide
// list. Fallback order is column, then card, then PR within the card. It
// always opens, even with no linked PRs, so the modal can render its
// loading/empty states.
func (b *Board) enterPRList() {
	generation := b.prList.generation + 1
	var entries []prListEntry
	for _, col := range b.Columns {
		for _, card := range col.Cards {
			for _, pr := range card.LinkedPRs {
				if pr.State == "CLOSED" || pr.State == "MERGED" {
					continue
				}
				entries = append(entries, prListEntry{
					pr:          pr,
					cardNumber:  card.Number,
					columnTitle: col.Title,
				})
			}
		}
	}

	b.prList = prListState{entries: entries, cursor: 0, loading: true, generation: generation}
	b.mode = prListMode
	b.statusBar.SetActionHints(b.prListHints())
}

// enterMilestoneList opens the repo-wide Milestones modal (i). Unlike
// enterPRList there is no card-linked fallback to seed: entries starts nil
// and stays that way until fetchMilestonesCmd's result lands (see
// milestoneListState's doc comment). It always opens, even before any
// milestones are known, so the modal can render its loading state.
func (b *Board) enterMilestoneList() {
	generation := b.milestoneList.generation + 1
	b.milestoneList = milestoneListState{entries: nil, cursor: 0, loading: true, generation: generation}
	b.mode = milestoneListMode
	b.statusBar.SetActionHints(b.milestoneListHints())
}

// enterAgentList opens the global agents list modal. Rows are derived live
// from the stored cenci-watch snapshot (agentListEntries), so unlike
// enterPRList there is no fetch to start and no generation to track. It
// always opens, even with no watcher or snapshot, so the modal can render its
// unavailable/empty states.
func (b *Board) enterAgentList() {
	b.enterAgentListScoped(0)
}

// enterAgentListForCard opens the agents list modal scoped to the given
// card's windows — the multi-window case of the s jump.
func (b *Board) enterAgentListForCard(number int) {
	b.enterAgentListScoped(number)
}

func (b *Board) enterAgentListScoped(cardNumber int) {
	b.agentList = agentListState{cursor: 0, cardNumber: cardNumber}
	b.mode = agentListMode
	b.selectAgentRow(b.agentListEntries())
}

func (b *Board) moveAgentSelection(rows []agentListEntry, cursor int) {
	// An edge-clamped wheel event must not accept a replacement row.
	if cursor != b.agentList.cursor {
		b.agentList.cursor = cursor
		b.selectAgentRow(rows)
	}
}

func (b *Board) selectAgentRow(rows []agentListEntry) {
	s := &b.agentList
	s.core, s.name, s.lost = nil, "", false
	if s.cursor >= 0 && s.cursor < len(rows) {
		w := rows[s.cursor].window
		s.core, s.name = w.Core, w.WindowName
	}
	b.statusBar.SetActionHints(b.agentRowHints(rows))
}

// createModalWidth returns the modal width for the create-card dialog: 60% of
// the terminal width (min 20) in the wide layout, the full clamped width in
// the compact one, where 60% of a phone-sized terminal leaves no room to type.
func (b Board) createModalWidth() int {
	if b.compact() {
		return b.modalWidth(b.Width)
	}
	w := b.Width * 60 / 100
	if w < 20 {
		w = 20
	}
	return w
}

// recalcCreateInputs updates the title textarea and label input widths and
// the textarea height based on current terminal dimensions and content.
func (b *Board) recalcCreateInputs() {
	modalWidth := b.createModalWidth()
	// renderModal uses Padding(1, 2): 2 chars left + 2 chars right = 4 chars padding
	// Plus border: 1 char left + 1 char right = 2 chars
	// Total horizontal overhead = 6
	// The textarea.Width() getter subtracts the prompt width (2 chars for "> "),
	// so we add that back when calling SetWidth to get the desired Width() value.
	innerWidth := modalWidth - 6
	if innerWidth < 1 {
		innerWidth = 1
	}

	promptWidth := lipgloss.Width(b.create.titleInput.Prompt)
	b.create.titleInput.SetWidth(innerWidth + promptWidth)
	b.create.labelInput.Width = innerWidth

	// Auto-expand textarea height based on visual (wrapped) line count.
	// LineCount() returns logical lines (separated by newlines), but since
	// newline insertion is disabled, we need to count wrapped visual lines.
	contentWidth := b.create.titleInput.Width()
	if contentWidth < 1 {
		contentWidth = 1
	}
	visualLines := 0
	value := b.create.titleInput.Value()
	if value == "" {
		visualLines = 1
	} else {
		for _, line := range strings.Split(value, "\n") {
			w := lipgloss.Width(line)
			if w == 0 {
				visualLines++
			} else {
				visualLines += (w + contentWidth - 1) / contentWidth
			}
		}
	}
	maxHeight := b.Height * 50 / 100
	if maxHeight < 1 {
		maxHeight = 1
	}
	if visualLines > maxHeight {
		visualLines = maxHeight
	}
	b.create.titleInput.SetHeight(visualLines)
}

// compactWidthThreshold is the terminal width below which the single-pane
// compact layout replaces the two-pane one. Height never activates it.
const compactWidthThreshold = 80

// layoutPref is the user's layout preference. The zero value is layoutAuto, so
// a Board that never sets it picks the layout from its width alone. main.go's
// layoutPrefFor sets it from the layout: config key.
type layoutPref int

const (
	layoutAuto layoutPref = iota
	layoutCompact
	layoutWide
)

// compact reports whether the single-pane compact layout is active. It is the
// only place the activation rule lives: View, the mouse handlers and
// layoutDimensions all ask it.
func (b Board) compact() bool {
	switch b.layoutPref {
	case layoutCompact:
		return true
	case layoutWide:
		return false
	}
	return b.Width > 0 && b.Width < compactWidthThreshold
}

// compactShowsDetail reports whether the compact layout renders the detail
// pane instead of the card list. Search always shows the list: the search
// input and its live results live in viewCardList. It is a render and
// hit-test rule only and must never change b.detailFocused, which search keeps
// true so leaving it returns to the detail screen.
func (b Board) compactShowsDetail() bool {
	return b.detailFocused && b.mode != searchMode
}

// compactLayout is the row map of the compact layout, shared by the renderer
// and the hit-testing code so neither recomputes the geometry.
type compactLayout struct {
	headerY int // column header row, always 0
	bodyY   int // first row of the card list or card detail, always 1
	bodyH   int // body rows, at least 1
	statusY int // status bar row
	barY    int // first action bar row, -1 while the bar is hidden
	barH    int // action bar rows: 0 (hidden), 1 or compactTallBarRows
}

// The action bar's height ladder, defined here and nowhere else: below
// compactBarMinHeight the bar is hidden and its rows go back to the body; from
// there up to compactTallBarMinHeight it is one row of [Label] buttons; from
// compactTallBarMinHeight up it is compactTallBarRows rows of full-width blocks
// a thumb can hit.
const (
	compactBarMinHeight     = 16
	compactTallBarMinHeight = 24
	compactTallBarRows      = 3
)

// compactRows computes the compact row map: header, body, status bar, the
// tappable action bar (only with mouse input on and room for it), and a blank
// bottom guard row (the same guard the two-pane layout keeps).
func (b Board) compactRows() compactLayout {
	rows := compactLayout{headerY: 0, bodyY: 1, barY: -1}
	if b.mouseEnabled {
		switch {
		case b.Height >= compactTallBarMinHeight:
			rows.barH = compactTallBarRows
		case b.Height >= compactBarMinHeight:
			rows.barH = 1
		}
	}
	extra := b.extraStatusRows(b.Width)
	rows.bodyH = max(1, b.Height-3-rows.barH-extra)
	rows.statusY = rows.bodyY + rows.bodyH
	if rows.barH > 0 {
		rows.barY = rows.statusY + 1 + extra
	}
	return rows
}

// layoutDimensions computes the panel layout dimensions.
// panelHeight = terminal height - outer border (2) - help bar (1) - panel borders (2) - bottom row guard (1) = Height - 6.
// leftContentWidth = left panel content area (40% of inner width, minus border).
// rightContentWidth = right panel content area (remaining width, minus border).
// In the compact layout both panes are borderless and full width.
func (b Board) layoutDimensions() (panelHeight, leftContentWidth, rightContentWidth int) {
	if b.compact() {
		return b.compactRows().bodyH, b.Width, b.Width
	}
	innerWidth := b.Width - 2
	leftTotal := innerWidth * 2 / 5
	leftContentWidth = leftTotal - 2
	rightTotal := innerWidth - leftTotal
	rightContentWidth = rightTotal - 2
	panelHeight = b.Height - 6 - b.extraStatusRows(innerWidth)
	if panelHeight < 1 {
		panelHeight = 1
	}
	return
}

// rebuildNormalHints reconstructs b.normalHints from the active keymap: the
// curated built-in specs (help/new/edit) plus the scope-gated, config-order
// inline-action hints, both derived by registryHints (keymap_dispatch.go)
// from b.keys so a remap/unbind is reflected automatically (#489).
func (b *Board) rebuildNormalHints() {
	b.normalHints = b.registryHints(keymap.ModeNormal)
}

// rebuildDetailHints reconstructs and applies the status bar hints shown
// when the detail panel is focused, via the same registry-derived builder
// rebuildNormalHints uses (registryHints, keymap_dispatch.go) so the
// detail-focused bar carries the same "?" help pointer and scope-gated
// custom-action merge the card-list bar does. Unlike normalHints, the
// result isn't cached on Board: every call site that (re-)enters detail
// focus needs a fresh rebuild anyway (the gating depends on the selected
// card/column, which can change while unfocused), so there's no separate
// "restore the last-built hints" caller to justify a field.
func (b *Board) rebuildDetailHints() {
	b.statusBar.SetActionHints(b.registryHints(keymap.ModeDetail))
}

// mapSlice transforms each element of in with f, returning nil when in is
// empty (never an empty non-nil slice) so callers preserve nil-vs-empty
// semantics for downstream comparisons.
func mapSlice[T, U any](in []T, f func(T) U) []U {
	if len(in) == 0 {
		return nil
	}
	result := make([]U, len(in))
	for i, v := range in {
		result[i] = f(v)
	}
	return result
}

// sortFold stably sorts s in place by the case-folded (strings.ToLower) key
// returned by key, so entries differing only by case keep their original
// relative order (deterministic display ordering, see #477).
func sortFold[T any](s []T, key func(T) string) {
	sort.SliceStable(s, func(i, j int) bool {
		return strings.ToLower(key(s[i])) < strings.ToLower(key(s[j]))
	})
}

// sortFoldStrings stably sorts a []string case-insensitively in place.
func sortFoldStrings(s []string) {
	sortFold(s, func(v string) string { return v })
}

func mapLinkedPRs(prs []provider.LinkedPR) []LinkedPR {
	return mapSlice(prs, func(pr provider.LinkedPR) LinkedPR {
		return LinkedPR{
			Number:           pr.Number,
			Title:            pr.Title,
			URL:              pr.URL,
			Branch:           pr.Branch,
			IsDraft:          pr.IsDraft,
			Mergeable:        pr.Mergeable,
			MergeStateStatus: pr.MergeStateStatus,
			State:            pr.State,
		}
	})
}

// mapBlockers converts provider-layer blockers to app-layer Blocker values,
// mirroring the LinkedPR/mapLinkedPRs convention.
func mapBlockers(blockers []provider.Blocker) []Blocker {
	return mapSlice(blockers, func(bl provider.Blocker) Blocker {
		return Blocker{
			Number:            bl.Number,
			State:             bl.State,
			URL:               bl.URL,
			RepoNameWithOwner: bl.RepoNameWithOwner,
		}
	})
}

// mapMilestones converts provider-layer milestones to app-layer Milestone
// values, mirroring the LinkedPR/mapLinkedPRs convention.
func mapMilestones(milestones []provider.Milestone) []Milestone {
	return mapSlice(milestones, func(m provider.Milestone) Milestone {
		return Milestone{
			Title:              m.Title,
			URL:                m.URL,
			DueOn:              m.DueOn,
			OpenIssueCount:     m.OpenIssueCount,
			ClosedIssueCount:   m.ClosedIssueCount,
			ProgressPercentage: m.ProgressPercentage,
		}
	})
}

func mapLabels(labels []provider.Label) []Label {
	return mapSlice(labels, func(l provider.Label) Label {
		return Label{Name: l.Name, Color: l.Color}
	})
}

func mapAssignees(assignees []provider.Assignee) []Assignee {
	return mapSlice(assignees, func(a provider.Assignee) Assignee {
		return Assignee{Login: a.Login}
	})
}

// mapProviderCard converts a provider.Card to a main-package Card.
func mapProviderCard(c provider.Card) Card {
	return Card{
		Number:            c.Number,
		Title:             c.Title,
		Labels:            mapLabels(c.Labels),
		Body:              c.Body,
		URL:               c.URL,
		LinkedPRs:         mapLinkedPRs(c.LinkedPRs),
		Assignees:         mapAssignees(c.Assignees),
		Milestone:         c.Milestone,
		CreatedAt:         c.CreatedAt,
		ParentNumber:      c.ParentNumber,
		SubIssueCount:     c.SubIssueCount,
		SubIssueCompleted: c.SubIssueCompleted,

		BlockedByCount:      c.BlockedByCount,
		TotalBlockedByCount: c.TotalBlockedByCount,
		BlockingCount:       c.BlockingCount,
		TotalBlockingCount:  c.TotalBlockingCount,
		Blockers:            mapBlockers(c.Blockers),
	}
}

// sortColumns reorders every column's Cards slice by CreatedAt, direction
// controlled by b.sortNewestFirst (#412). Uses sort.SliceStable so cards with
// equal (or zero) CreatedAt values keep the provider's original order. This
// is a pure reorder -- it never touches any column's Cursor; callers that
// invoke it while a cursor should track a specific card must resolve and
// restore that cursor themselves (see docs/list-cursor-invariants.md).
func (b *Board) sortColumns() {
	for i := range b.Columns {
		cards := b.Columns[i].Cards
		sort.SliceStable(cards, func(x, y int) bool {
			if b.sortNewestFirst {
				return cards[x].CreatedAt.After(cards[y].CreatedAt)
			}
			return cards[x].CreatedAt.Before(cards[y].CreatedAt)
		})
	}
}

// selectedCard returns the card currently under the cursor, accounting for
// active search and global filters. When either is active, the cursor indexes
// into the filtered list; otherwise it indexes into the raw column cards.
func (b *Board) selectedCard() Card {
	cards := b.visibleCards()
	if len(cards) == 0 {
		return Card{}
	}
	cursor := b.Columns[b.ActiveTab].Cursor
	if cursor >= len(cards) {
		return cards[len(cards)-1]
	}
	if cursor < 0 {
		return cards[0]
	}
	return cards[cursor]
}

// visibleCards returns the active column's cards after applying any active
// search query or global filter.
func (b *Board) visibleCards() []Card {
	if len(b.Columns) == 0 || b.ActiveTab < 0 || b.ActiveTab >= len(b.Columns) {
		return nil
	}
	if b.searchQuery != "" || b.hasActiveFilters() {
		return b.filteredCards()
	}
	return b.Columns[b.ActiveTab].Cards
}

// hasActiveFilters reports whether b.filters has any selections. It replaces
// the old activeFilterType != filterTypeNone guard: an empty set is
// "unfiltered", while any non-empty set (even one holding an empty-value
// selection that matches nothing) is "active".
func (b *Board) hasActiveFilters() bool {
	return len(b.filters) > 0
}

// cardMatchesSelection returns true if card matches a single filter
// selection. Uses case-insensitive comparison (strings.EqualFold) per
// lessons-learned at every comparison. An empty selection value never
// matches anything, even a card whose own field is also empty (Q5) -- the
// milestone case already got this for free via the pre-existing
// card.Milestone == "" early return, but label/assignee need it stated
// explicitly since a card can carry a literal empty-name label/assignee
// entry. The default branch (an unknown or filterTypeNone category placed
// directly in the set) returns false -- an unknown category matches
// nothing, distinct from the *empty set* matching everything at the
// filterSet.matches level.
func cardMatchesSelection(card Card, sel filterSelection) bool {
	if sel.value == "" {
		return false
	}
	switch sel.itemType {
	case filterByLabel:
		for _, label := range card.Labels {
			if strings.EqualFold(label.Name, sel.value) {
				return true
			}
		}
		return false
	case filterByAssignee:
		for _, a := range card.Assignees {
			if strings.EqualFold(a.Login, sel.value) {
				return true
			}
		}
		return false
	case filterByMilestone:
		if card.Milestone == "" {
			return false
		}
		return strings.EqualFold(card.Milestone, sel.value)
	case filterByHierarchy:
		switch {
		case strings.EqualFold(sel.value, hierarchyParentsValue):
			return card.SubIssueCount > 0
		case strings.EqualFold(sel.value, hierarchySubIssuesValue):
			return card.ParentNumber > 0
		case strings.EqualFold(sel.value, hierarchyLeavesValue):
			return card.SubIssueCompleted >= card.SubIssueCount
		default:
			return false
		}
	case filterByDependency:
		switch {
		case strings.EqualFold(sel.value, dependencyBlockedValue):
			return card.BlockedByCount > 0
		case strings.EqualFold(sel.value, dependencyUnblockedValue):
			return card.BlockedByCount == 0
		default:
			return false
		}
	default:
		return false
	}
}

// matches returns true if card matches the filter set: OR within a category,
// AND across categories with at least one selection. An empty set matches
// everything. Groups selections by itemType (whatever category is actually
// present in fs, including an unrecognized/filterTypeNone one placed
// directly in the set -- cardMatchesSelection's default branch returns false
// for it, so a card never matches such a selection, distinct from the
// *empty set* matching everything) and requires at least one match per
// group.
func (fs filterSet) matches(card Card) bool {
	matchedByCategory := make(map[filterType]bool, len(fs))
	for _, sel := range fs {
		if _, seen := matchedByCategory[sel.itemType]; !seen {
			matchedByCategory[sel.itemType] = false
		}
		if cardMatchesSelection(card, sel) {
			matchedByCategory[sel.itemType] = true
		}
	}
	for _, matched := range matchedByCategory {
		if !matched {
			return false
		}
	}
	return true
}

// matchesGlobalFilter returns true if a card matches the active global filter.
func (b *Board) matchesGlobalFilter(card Card) bool {
	return b.filters.matches(card)
}

// filteredCards returns the cards in the active column that match the current
// global filter and search query. If neither is active, all cards are returned.
func (b *Board) filteredCards() []Card {
	if b.ActiveTab < 0 || b.ActiveTab >= len(b.Columns) {
		return nil
	}
	searchActive := b.searchQuery != ""
	var seeds searchSeeds
	if searchActive {
		q := normalizeSearchQuery(b.searchQuery)
		seeds = collectSearchSeeds(b.Columns, q)
	}
	return b.filteredCardsIn(b.ActiveTab, seeds, searchActive)
}

// filteredCardsIn returns the cards in the given column that match the
// current global filter and, when searchActive is true, the search query
// via the given (board-wide) seeds. This is the shared matching
// implementation filteredCards delegates to for the active column, and
// borderTitleCounts delegates to for every column -- so filter+search
// matching behaves identically regardless of which column is being
// displayed. seeds is ignored when searchActive is false. Returns nil if
// colIdx is out of range.
func (b *Board) filteredCardsIn(colIdx int, seeds searchSeeds, searchActive bool) []Card {
	if colIdx < 0 || colIdx >= len(b.Columns) {
		return nil
	}
	cards := b.Columns[colIdx].Cards

	// Apply global filter first.
	if b.hasActiveFilters() {
		var filtered []Card
		for _, card := range cards {
			if b.matchesGlobalFilter(card) {
				filtered = append(filtered, card)
			}
		}
		cards = filtered
	}

	// Then apply search filter.
	if !searchActive {
		return cards
	}
	var result []Card
	for _, card := range cards {
		if matchesSearch(card, seeds) {
			result = append(result, card)
		}
	}
	return result
}

// totalFilteredCards returns the total number of cards across all columns
// that match the active global filter. Returns 0 if no filter is active
// or no cards match.
func (b *Board) totalFilteredCards() int {
	total := 0
	for i := range b.Columns {
		count := b.filteredCardsForColumn(i)
		if count > 0 {
			total += count
		}
	}
	return total
}

// filteredCardsForColumn returns the number of cards in the given column
// that match the active global filter. Returns -1 if no filter is active.
func (b *Board) filteredCardsForColumn(colIdx int) int {
	if !b.hasActiveFilters() {
		return -1
	}
	if colIdx < 0 || colIdx >= len(b.Columns) {
		return 0
	}
	count := 0
	for _, card := range b.Columns[colIdx].Cards {
		if b.matchesGlobalFilter(card) {
			count++
		}
	}
	return count
}

// contains reports whether fs holds a selection matching (itemType, value),
// using strings.EqualFold per Q7 -- the same case-insensitive comparison
// convention as cardMatchesSelection and collectFilterItems' dedup, so a
// milestone toggled from the Milestones modal and the same milestone's
// picker row always resolve to one selection.
func (fs filterSet) contains(itemType filterType, value string) bool {
	for _, sel := range fs {
		if sel.itemType == itemType && strings.EqualFold(sel.value, value) {
			return true
		}
	}
	return false
}

// countOf returns how many selections in fs belong to itemType (the filter
// picker's per-tab badge).
func (fs filterSet) countOf(itemType filterType) int {
	n := 0
	for _, sel := range fs {
		if sel.itemType == itemType {
			n++
		}
	}
	return n
}

// toggled returns a fresh filterSet with sel added if absent, or removed
// (case-insensitively, matching contains) if already present. It never
// mutates fs's backing array -- Board is copied by value through every
// Update() handler, so a pre-toggle snapshot of b.filters must never
// observe a later mutation (docs/list-cursor-invariants.md's "always
// replaced wholesale" invariant, restated on filterSet's own doc comment).
func (fs filterSet) toggled(sel filterSelection) filterSet {
	if fs.contains(sel.itemType, sel.value) {
		next := make(filterSet, 0, len(fs))
		for _, existing := range fs {
			if existing.itemType == sel.itemType && strings.EqualFold(existing.value, sel.value) {
				continue
			}
			next = append(next, existing)
		}
		return next
	}
	next := make(filterSet, len(fs), len(fs)+1)
	copy(next, fs)
	return append(next, sel)
}

// clampAfterFilterChange is the single cursor/scroll clamp seam
// (docs/list-cursor-invariants.md) for any mutation of b.filters, extracted
// verbatim from the deleted applyFilter's clamping tail. The active-tab
// guard exists for future repo-derived callers that may invoke this on a
// board with no columns yet (e.g. before the first fetch).
func (b *Board) clampAfterFilterChange() {
	if len(b.Columns) == 0 || b.ActiveTab < 0 || b.ActiveTab >= len(b.Columns) {
		return
	}
	filtered := b.filteredCards()
	col := &b.Columns[b.ActiveTab]
	if len(filtered) == 0 {
		col.Cursor = 0
	} else if col.Cursor >= len(filtered) {
		col.Cursor = len(filtered) - 1
	}
	col.ScrollOffset = 0
	b.clampScrollOffset()
}

// toggleFilter toggles a single (itemType, value) selection into or out of
// b.filters (#653) and clamps the active column's cursor/scroll via
// clampAfterFilterChange -- the surviving choke point after applyFilter's
// deletion (its replace-the-whole-set semantics have zero production callers
// once every entry point toggles). It returns the Cmd that persists the new
// set (#664), nil when there is nothing to persist to.
func (b *Board) toggleFilter(itemType filterType, value string) tea.Cmd {
	b.filters = b.filters.toggled(filterSelection{itemType: itemType, value: value})
	b.clampAfterFilterChange()
	b.refreshFilterStatus()
	return b.filterSaveCmd()
}

// filterCategories maps each persistable filterType to its on-disk category
// string. Written out explicitly so the filterType integers never reach disk.
var filterCategories = map[filterType]string{
	filterByLabel:      config.FilterCategoryLabel,
	filterByAssignee:   config.FilterCategoryAssignee,
	filterByMilestone:  config.FilterCategoryMilestone,
	filterByHierarchy:  config.FilterCategoryHierarchy,
	filterByDependency: config.FilterCategoryDependency,
}

// filterSetToState converts fs to its on-disk form, in ordered() order so the
// file content is deterministic. A selection with no on-disk category is
// dropped.
func filterSetToState(fs filterSet) []config.FilterSelection {
	var out []config.FilterSelection
	for _, sel := range fs.ordered() {
		category, ok := filterCategories[sel.itemType]
		if !ok {
			continue
		}
		out = append(out, config.FilterSelection{Category: category, Value: sel.value})
	}
	return out
}

// filterSetFromState converts persisted selections back to a filterSet,
// keeping every value exactly as saved. Unknown categories cannot occur
// (config.LoadState rejects them) but are skipped defensively.
func filterSetFromState(sels []config.FilterSelection) filterSet {
	var fs filterSet
	for _, sel := range sels {
		for ft, category := range filterCategories {
			if category == sel.Category {
				fs = append(fs, filterSelection{itemType: ft, value: sel.Value})
			}
		}
	}
	return fs
}

// repoStateKey is the state-file key for the repository this board tracks, ""
// when it has no repo identity.
func (b *Board) repoStateKey() string {
	return config.FilterRepoKey(b.providerName, b.repoOwner, b.repoName)
}

// filterSaveCmd returns the Cmd that persists the current filter set for the
// tracked repository (#664), or nil when there is no state path or no repo
// identity (filters then last for the session only). The set and key are
// captured now, so a save in flight when the repo changes still writes the
// repo it was issued for.
func (b *Board) filterSaveCmd() tea.Cmd {
	key := b.repoStateKey()
	if b.statePath == "" || key == "" {
		return nil
	}
	return saveFiltersCmd(b.statePath, b.stateSaves, b.stateSaves.ticket(filtersGateKey(key)), key, filterSetToState(b.filters))
}

// restoreSavedFilters replaces b.filters with a persisted set (startup and
// repo-switch restore). It never saves: restoring is not a user change, and a
// saved selection no card carries is kept exactly as saved.
func (b *Board) restoreSavedFilters(sels []config.FilterSelection) {
	b.filters = filterSetFromState(sels)
	b.clampAfterFilterChange()
	b.refreshFilterStatus()
}

// clearFilter resets the global filter state and clamps cursor/scroll for the
// active column. It returns the Cmd that persists the empty set (#664).
func (b *Board) clearFilter() tea.Cmd {
	b.filters = nil
	if len(b.Columns) > 0 && b.ActiveTab < len(b.Columns) {
		col := &b.Columns[b.ActiveTab]
		if col.Cursor >= len(col.Cards) {
			col.Cursor = len(col.Cards) - 1
			if col.Cursor < 0 {
				col.Cursor = 0
			}
		}
		col.ScrollOffset = 0
	}
	b.refreshFilterStatus()
	return b.filterSaveCmd()
}

// ordered returns a sorted COPY of fs, ordered by (itemType, strings.ToLower
// (value)) ascending. It never mutates fs's backing array, matching
// filterSet's "always replaced wholesale" convention.
func (fs filterSet) ordered() filterSet {
	sorted := make(filterSet, len(fs))
	copy(sorted, fs)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].itemType != sorted[j].itemType {
			return sorted[i].itemType < sorted[j].itemType
		}
		return strings.ToLower(sorted[i].value) < strings.ToLower(sorted[j].value)
	})
	return sorted
}

// refreshFilterStatus recomputes the status-bar active-filter segment from
// b.filters (#654) and stores it via StatusBar.SetFilterStatus. Called at the
// production choke points that mutate b.filters: toggleFilter and clearFilter
// (both here), resetRepoScopedState (update.go), and restoreSavedFilters (here,
// used by main.go's startup seeding and handleConfigSaved's repo-switch
// restore, #664).
func (b *Board) refreshFilterStatus() {
	full, compact := formatFilterSegment(b.filters)
	b.statusBar.SetFilterStatus(full, compact)
}

// searchQuery holds the normalized forms of a raw search query: text is the
// lowercased raw query used for title/label matching, and number is the
// same query with exactly one leading '#' stripped, used for number
// comparisons. An empty stripped form means the query was "#" (or empty)
// and all number comparisons must be skipped -- otherwise
// strings.Contains(s, "") would match every card.
type searchQuery struct {
	text   string
	number string
}

// normalizeSearchQuery lowercases the raw query and derives its
// number-comparison form by stripping exactly one leading '#'.
func normalizeSearchQuery(raw string) searchQuery {
	lowered := strings.ToLower(raw)
	return searchQuery{
		text:   lowered,
		number: strings.TrimPrefix(lowered, "#"),
	}
}

// matchesSearchDirect returns true if a card matches the search query on its
// own -- title, label, own number, or ParentNumber (all case-insensitive).
// Title and label matching use the raw (unstripped) query text; number
// comparisons use the '#'-stripped form and are skipped entirely when that
// form is empty. ParentNumber == 0 (the "no parent" sentinel) never
// participates in the ParentNumber comparison.
func matchesSearchDirect(card Card, q searchQuery) bool {
	if strings.Contains(strings.ToLower(card.Title), q.text) {
		return true
	}
	for _, label := range card.Labels {
		if strings.Contains(strings.ToLower(label.Name), q.text) {
			return true
		}
	}
	if q.number != "" {
		if strings.Contains(strconv.Itoa(card.Number), q.number) {
			return true
		}
		if card.ParentNumber > 0 && strings.Contains(strconv.Itoa(card.ParentNumber), q.number) {
			return true
		}
	}
	return false
}

// searchSeeds holds the board-wide lookup sets built once per filteredCards
// call: numbers is the set of card numbers that directly match the search
// query, and parents is the set of non-zero ParentNumber values held by
// those matching cards.
type searchSeeds struct {
	numbers map[int]bool
	parents map[int]bool
}

// collectSearchSeeds scans every card across all columns (unfiltered by the
// active global filter -- seeding is board-wide and independent of what's
// currently displayed) and builds the seed lookup sets used by matchesSearch
// to expand direct matches to their immediate sub-issue relatives.
func collectSearchSeeds(cols []Column, q searchQuery) searchSeeds {
	seeds := searchSeeds{numbers: map[int]bool{}, parents: map[int]bool{}}
	for _, col := range cols {
		for _, card := range col.Cards {
			if !matchesSearchDirect(card, q) {
				continue
			}
			seeds.numbers[card.Number] = true
			if card.ParentNumber > 0 {
				seeds.parents[card.ParentNumber] = true
			}
		}
	}
	return seeds
}

// matchesSearch returns true if a card should be shown for the given search
// query's seeds: it is either a direct match itself (seeds.numbers), the
// child of a direct match (its ParentNumber is a seed's number), or the
// parent of a direct match (its own number is a seed's ParentNumber). Both
// expansion rules reference seeds only, never other expanded cards, so
// expansion is exactly one hop.
func matchesSearch(card Card, seeds searchSeeds) bool {
	if seeds.numbers[card.Number] {
		return true
	}
	if card.ParentNumber > 0 && seeds.numbers[card.ParentNumber] {
		return true
	}
	if seeds.parents[card.Number] {
		return true
	}
	return false
}

// clearSearch resets the search state: clears the query, input, and resets
// cursor/scroll for the active column.
func (b *Board) clearSearch() {
	b.searchQuery = ""
	b.searchInput.SetValue("")
	b.searchInput.Blur()
	col := &b.Columns[b.ActiveTab]
	col.Cursor = 0
	col.ScrollOffset = 0
}

// collectFilterGroups scans all columns for unique labels, assignees, and
// milestones, plus trailing Hierarchy (Parents / Sub-issues) and Dependencies
// (Blocked / Unblocked, only when some card is blocked) categories (rows in
// fixed order, each listed only when a card qualifies), returning one
// filterGroup per non-empty category in fixed tab order.
func (b *Board) collectFilterGroups() []filterGroup {
	// Build a set of column titles for exclusion (case-insensitive).
	columnNames := make(map[string]bool, len(b.Columns))
	for _, col := range b.Columns {
		columnNames[strings.ToLower(col.Title)] = true
	}

	// Collect unique labels (case-insensitive dedup), excluding column names.
	labelSeen := make(map[string]bool)
	var labels []string
	for _, col := range b.Columns {
		for _, card := range col.Cards {
			for _, label := range card.Labels {
				lower := strings.ToLower(label.Name)
				if columnNames[lower] {
					continue
				}
				if !labelSeen[lower] {
					labelSeen[lower] = true
					labels = append(labels, label.Name)
				}
			}
		}
	}

	// Collect unique assignees (case-insensitive dedup).
	assigneeSeen := make(map[string]bool)
	var assignees []string
	for _, col := range b.Columns {
		for _, card := range col.Cards {
			for _, a := range card.Assignees {
				lower := strings.ToLower(a.Login)
				if !assigneeSeen[lower] {
					assigneeSeen[lower] = true
					assignees = append(assignees, a.Login)
				}
			}
		}
	}

	// Collect unique milestones (case-insensitive dedup), skipping empty values.
	milestoneSeen := make(map[string]bool)
	var milestones []string
	for _, col := range b.Columns {
		for _, card := range col.Cards {
			if card.Milestone == "" {
				continue
			}
			lower := strings.ToLower(card.Milestone)
			if !milestoneSeen[lower] {
				milestoneSeen[lower] = true
				milestones = append(milestones, card.Milestone)
			}
		}
	}

	// Hierarchy and Dependencies rows are present when any card on the board
	// qualifies. The Dependencies section additionally needs at least one
	// blocked card: with none, Unblocked would match every card, a no-op row
	// that would also keep the picker open on a board with nothing to filter.
	// Leaves follows the same reasoning: it needs both a leaf and a non-leaf.
	var hasParents, hasSubIssues, hasLeaf, hasNonLeaf, hasBlocked, hasUnblocked bool
	for _, col := range b.Columns {
		for _, card := range col.Cards {
			if card.SubIssueCount > 0 {
				hasParents = true
			}
			if card.SubIssueCompleted >= card.SubIssueCount {
				hasLeaf = true
			} else {
				hasNonLeaf = true
			}
			if card.ParentNumber > 0 {
				hasSubIssues = true
			}
			if card.BlockedByCount > 0 {
				hasBlocked = true
			} else {
				hasUnblocked = true
			}
		}
	}

	sortFoldStrings(labels)
	sortFoldStrings(assignees)
	sortFoldStrings(milestones)

	var groups []filterGroup
	addGroup := func(itemType filterType, title string, values []string) {
		if len(values) == 0 {
			return
		}
		items := make([]filterItem, len(values))
		for i, v := range values {
			items[i] = filterItem{itemType: itemType, value: v}
		}
		groups = append(groups, filterGroup{itemType: itemType, title: title, items: items})
	}

	addGroup(filterByLabel, "Labels", labels)
	addGroup(filterByAssignee, "Assignees", assignees)
	addGroup(filterByMilestone, "Milestones", milestones)

	var hierarchy []string
	if hasParents {
		hierarchy = append(hierarchy, hierarchyParentsValue)
	}
	if hasSubIssues {
		hierarchy = append(hierarchy, hierarchySubIssuesValue)
	}
	if hasLeaf && hasNonLeaf {
		hierarchy = append(hierarchy, hierarchyLeavesValue)
	}
	addGroup(filterByHierarchy, "Hierarchy", hierarchy)

	var dependencies []string
	if hasBlocked {
		dependencies = append(dependencies, dependencyBlockedValue)
		if hasUnblocked {
			dependencies = append(dependencies, dependencyUnblockedValue)
		}
	}
	addGroup(filterByDependency, "Dependencies", dependencies)

	return groups
}

// visibleFilterItems returns the active filter tab's rows narrowed by the
// picker's query (case-insensitive substring of the row value): what the
// picker's cursor indexes, toggles, and renders. Empty when there are no
// groups or no row matches.
func (b *Board) visibleFilterItems() []filterItem {
	if b.filterTab < 0 || b.filterTab >= len(b.filterGroups) {
		return nil
	}
	items := b.filterGroups[b.filterTab].items
	query := strings.ToLower(b.filterQuery.Value())
	if query == "" {
		return items
	}
	var matched []filterItem
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.value), query) {
			matched = append(matched, item)
		}
	}
	return matched
}

// clearFilterQuery empties and blurs the picker's query input.
func (b *Board) clearFilterQuery() {
	b.filterQuery.SetValue("")
	b.filterQuery.Blur()
}

// openFilterPicker loads the picker's groups and starts on the first tab
// holding an active selection (else the first tab), cursor on its first row,
// with an empty query.
func (b *Board) openFilterPicker(groups []filterGroup) {
	b.clearFilterQuery()
	b.syncModalInputWidths()
	b.filterGroups = groups
	b.filterTab = 0
	b.filterCursor = 0
	for i, g := range groups {
		if b.filters.countOf(g.itemType) > 0 {
			b.filterTab = i
			break
		}
	}
}

// switchFilterTab moves to the next (or previous) category tab, wrapping at
// both ends, and resets the cursor to the tab's first row.
func (b *Board) switchFilterTab(next bool) {
	if len(b.filterGroups) == 0 {
		return
	}
	b.filterTab = moveCursor(b.filterTab, len(b.filterGroups), next)
	b.filterCursor = 0
}

// refreshFilterGroups rebuilds the picker's groups from refreshed board data,
// keeping the active tab by category when it still exists (else the first
// tab) and clamping the cursor into the active tab's rows.
func (b *Board) refreshFilterGroups() {
	var activeType filterType
	if b.filterTab >= 0 && b.filterTab < len(b.filterGroups) {
		activeType = b.filterGroups[b.filterTab].itemType
	}
	b.filterGroups = b.collectFilterGroups()
	b.filterTab = 0
	for i, g := range b.filterGroups {
		if g.itemType == activeType {
			b.filterTab = i
			break
		}
	}
	b.filterCursor = clampCursorToLength(b.filterCursor, len(b.visibleFilterItems()))
}

// collectKnownLabels returns a set of all label names (lowercased) across the board.
func (b *Board) collectKnownLabels() map[string]bool {
	known := make(map[string]bool)
	for _, col := range b.Columns {
		for _, card := range col.Cards {
			for _, label := range card.Labels {
				known[strings.ToLower(label.Name)] = true
			}
		}
	}
	// Include the repository's full label set so labels that exist but are not
	// attached to any visible card are still recognized as known.
	for _, name := range b.repoLabels {
		known[strings.ToLower(name)] = true
	}
	return known
}

// agentStatusForNumber returns the cenci window state whose name joins to
// the given ticket number, or nil if no snapshot is stored yet or no window
// matches. A window joins when its name is exactly "<number>" or starts with
// "<number>-" (cenci names dispatched windows "<number>-<skill>", e.g.
// "230-refine"). The trailing "-" is a boundary, so card #23 never matches
// "230-...". This is backward-compatible with cenci's older
// "<number>-<title-slug>" names. When several windows share the number, an
// active one (running / need_input) wins over any other status, else the first
// match in snapshot order.
func (b Board) agentStatusForNumber(number int) *cenciwatch.WindowState {
	snapshot := b.tmuxAgentSnapshot()
	if snapshot == nil {
		return nil
	}
	num := strconv.Itoa(number)
	prefix := num + "-"
	var match *cenciwatch.WindowState
	for i := range snapshot.Windows {
		w := &snapshot.Windows[i]
		if w.WindowName != num && !strings.HasPrefix(w.WindowName, prefix) {
			continue
		}
		if w.Status == agentStatusRunning || w.Status == agentStatusNeedInput {
			return w
		}
		if match == nil {
			match = w
		}
	}
	return match
}

// emptyAgentMessage explains an empty agents list or a card jump without a match.
func (b Board) emptyAgentMessage(cardNumber int) string {
	message := agentListMsgNoWindows
	if b.herdrHost {
		switch {
		case b.herdrUnavailable:
			return "Herdr agents unavailable"
		case b.agentSnapshot == nil:
			return "Waiting for Herdr..."
		}
		message = "No Herdr agents"
	} else {
		switch {
		case b.cenciWatcher == nil:
			return agentListMsgNotEnabled
		case b.agentSnapshot == nil:
			return agentListMsgWaiting
		}
	}
	if cardNumber > 0 {
		message += " for #" + strconv.Itoa(cardNumber)
	}
	return message
}

// agentListEntries derives the agents list modal rows from the stored
// snapshot: every tracked window in snapshot order — matched to a card or not
// — annotated with the board card its name joins to. The join is the inverse
// of agentStatusForNumber's rule (window name "<number>" or "<number>-..."),
// so the modal and the card badges never disagree about which card a window
// belongs to.
func (b Board) agentListEntries() []agentListEntry {
	windows := b.sessionScopedWindows()
	entries := make([]agentListEntry, 0, len(windows))
	for _, w := range windows {
		num, joined := b.agentCardNumber(w, b.agentList.cardNumber)
		if b.agentList.cardNumber != 0 && !joined {
			continue
		}
		entry := agentListEntry{window: w}
		if joined {
			if ci, ii, found := b.findCard(num); found {
				entry.cardNumber = b.Columns[ci].Cards[ii].Number
				entry.columnTitle = b.Columns[ci].Title
			}
		}
		entries = append(entries, entry)
	}
	if s := b.tmuxAgentSnapshot(); b.agentList.cardNumber == 0 && s != nil && s.Herdr != nil {
		for i := range s.Herdr.Machines {
			if m := &s.Herdr.Machines[i]; len(m.Agents) == 0 {
				entries = append(entries, agentListEntry{machine: m})
			}
		}
	}
	return entries
}

// Card badges and g a use the same display matches as the agents modal.
func (b Board) cardAgentWindows(number int) []cenciwatch.WindowState {
	var windows []cenciwatch.WindowState
	for _, w := range b.sessionScopedWindows() {
		if _, ok := b.agentCardNumber(w, number); ok {
			windows = append(windows, w)
		}
	}
	return windows
}

// sessionScopedWindows shares the same display rows across cards and the modal.
func (b Board) sessionScopedWindows() []cenciwatch.WindowState {
	if b.displayAgents != nil {
		return b.displayAgents
	}
	return b.collectAgentWindows()
}

// Keep native workspace discovery and tmux session scoping independent of
// Watch's all-machine Core view. Never append to either input snapshot.
func (b Board) collectAgentWindows() []cenciwatch.WindowState {
	var scoped []cenciwatch.WindowState
	if b.herdrHost && b.agentSnapshot != nil {
		scoped = append(scoped, b.agentSnapshot.Windows...)
	}
	s := b.tmuxAgentSnapshot()
	if s == nil {
		return scoped
	}
	for _, w := range s.DisplayWindows() {
		if w.Core != nil {
			// A broken stream immediately invalidates Core activity and focus.
			if b.cenciWatchConsecutiveErrors > 0 {
				w.Core.Stale, w.Status = true, "unknown"
			}
		} else if b.herdrHost || b.tmuxSession != "" && w.Session != b.tmuxSession {
			continue
		}
		scoped = append(scoped, w)
	}
	return scoped
}

// Check the ticket first so rendering every card only hashes the repository
// for matching numbers. A zero filter means the full Agents list.
func (b Board) agentCardNumber(w cenciwatch.WindowState, filter int) (int, bool) {
	n, ok := ticketNumberFromWindowName(w.WindowName)
	if !ok || filter != 0 && n != filter {
		return 0, false
	}
	if core := w.Core; core != nil {
		if core.Stale || core.RepoKey == "" || b.providerName != "github" || b.repoOwner == "" || b.repoName == "" {
			return 0, false
		}
		sum := sha256.Sum256([]byte(strings.ToLower(b.repoOwner + "/" + b.repoName)))
		if hex.EncodeToString(sum[:16]) != core.RepoKey {
			return 0, false
		}
	} else if b.herdrHost && (b.repoOwner == "" || b.repoName == "" || !strings.EqualFold(w.HerdrRepo, b.repoOwner+"/"+b.repoName)) {
		return 0, false
	}
	return n, true
}

// ticketNumberFromWindowName parses the ticket number a window name joins to:
// the whole name ("42") or the segment before the first "-" ("42-implement").
// Reports false for non-numeric names, mirroring agentStatusForNumber's
// boundary rule so "420-x" never joins ticket #42. The round-trip check
// rejects non-canonical spellings Atoi would accept ("007", "+7"): they fail
// agentStatusForNumber's exact string match, so accepting them here would
// make the modal claim a card the badge join disagrees with.
func ticketNumberFromWindowName(name string) (int, bool) {
	num := name
	if i := strings.IndexByte(name, '-'); i >= 0 {
		num = name[:i]
	}
	n, err := strconv.Atoi(num)
	if err != nil || n <= 0 || strconv.Itoa(n) != num {
		return 0, false
	}
	return n, true
}

// focusAgent runs Herdr outside the update loop, or selects the tmux window
// and switches the client to its session.
func (b *Board) focusAgent(w cenciwatch.WindowState) tea.Cmd {
	if w.Core != nil {
		return focusCoreAgentCmd(*w.Core, w.WindowName)
	}
	if b.herdrHost {
		return focusHerdrAgentCmd(w)
	}
	target := action.ShellEscape(w.Session + ":" + w.WindowIndex)
	session := action.ShellEscape(w.Session)
	output, err := b.executor.RunShell("tmux select-window -t " + target + " && tmux switch-client -t " + session)
	if err != nil {
		message := strings.TrimSpace(output)
		if message == "" {
			message = err.Error()
		}
		return b.statusBar.SetTimedMessage("Error: "+message, StatusError, statusMessageDuration)
	}
	return b.statusBar.SetTimedMessage("Switched to "+w.WindowName, StatusSuccess, statusMessageDuration)
}

// agentWindowRef identifies an agent in the modal by its Herdr pane ID or
// its tmux session and window index.
func agentWindowRef(w cenciwatch.WindowState) string {
	switch {
	case w.HerdrPaneID != "":
		return w.HerdrPaneID
	case w.Session != "" && w.WindowIndex != "":
		return w.Session + ":" + w.WindowIndex
	case w.Session != "":
		return w.Session
	default:
		return w.WindowIndex
	}
}

// agentCounts returns how many live agent windows are in each of the six
// states the cenci-watch daemon reports (running, need-input, done, failed,
// stopped, idle). It iterates sessionScopedWindows() — the same session scope
// as agentListEntries (#410) — so the status-bar tally always matches exactly
// what the agents modal lists: a window in a different tmux session than this
// lazyboards instance is excluded, matched to a board card or not. When no
// snapshot is stored (cenci off/absent), all six counts are naturally zero.
func (b Board) agentCounts() (running, needInput, done, failed, stopped, idle int) {
	for _, w := range b.sessionScopedWindows() {
		switch w.Status {
		case agentStatusRunning:
			running++
		case agentStatusNeedInput:
			needInput++
		case "done":
			done++
		case agentStatusFailed:
			failed++
		case "stopped":
			stopped++
		case "idle":
			idle++
		}
	}
	return
}

// prCounts sums the linked pull requests across every card in every column —
// the card-linked fallback prIndicatorCount shows until a repo-wide open-PR
// listing succeeds. It is a raw count of linked PRs with no open/merged/closed
// filtering: LinkedPR now carries a State field (see enterPRList, which does
// filter it for the PR list modal fallback), but filtering prCounts's
// aggregate by state is out of scope for this ticket (#449).
func (b Board) prCounts() int {
	total := 0
	for _, col := range b.Columns {
		for _, card := range col.Cards {
			total += len(card.LinkedPRs)
		}
	}
	return total
}

// prIndicatorCount returns the count for the status-bar PR indicator: the
// repo-wide open-PR total (the same population the v modal lists) once any
// ListOpenPRs fetch has succeeded, falling back to the card-linked sum before
// that. This mirrors prListState's precedence, where card-linked entries are
// the fallback until the repo-wide listing arrives; a later failed listing
// keeps the last known total rather than reverting to the fallback.
func (b Board) prIndicatorCount() int {
	if b.openPRCount >= 0 {
		return b.openPRCount
	}
	return b.prCounts()
}

// Init defers to startupCmds() for the normal case. It short-circuits to nil
// for two startup-time interactive prompts that must not race a concurrent
// board fetch: firstLaunch's config modal, and trustConfirmMode's re-approval
// prompt (#640). Without this second early return, Init() would fire
// fetchBoardCmd while the prompt is up, and handleBoardFetched's
// non-refreshing branch -- which sets b.mode = normalMode unconditionally,
// with no mode guard (update.go) -- would silently yank the user out of the
// prompt mid-decision the moment the first boardFetchedMsg arrived. Skipping
// the fetch here means that message can never be produced in the first
// place, which is why this file does not also add a guard inside
// handleBoardFetched itself: patching a function that central, run on every
// refresh cycle, is unnecessary once the race is prevented at its source.
// Both handleTrustConfirmCommand's skip/accept transitions call startupCmds()
// directly once the prompt is resolved, so the deferred fetch/watchers still
// run -- just after the decision instead of racing it.
//
// The host CPU/memory poll (#677) is the one thing that starts here, on every
// branch including both early returns: it has no board-fetch race to avoid, so
// the segment is live behind the first-launch modal and the trust prompt too.
// It is deliberately not part of startupCmds(), which the trust transitions
// re-run -- that would leave a second tick chain refreshing the segment twice
// per interval. With no reader the poll is nil, so Init() returns exactly what
// it did before.
func (b Board) Init() tea.Cmd {
	poll := b.startSysUsagePoll()
	if b.config.firstLaunch || b.mode == trustConfirmMode {
		return poll
	}
	if poll == nil {
		return b.startupCmds()
	}
	return tea.Batch(b.startupCmds(), poll)
}

// startSysUsagePoll starts the host CPU/memory poll chain (#677): an immediate
// read plus the first tick. It returns a literal nil when no reader is
// configured (disabled, or a platform with no reader), so Init()'s Cmd is
// unchanged for such boards. Only Init() calls it -- startupCmds() is re-run by
// the trust-confirm transitions and must never start a second chain.
func (b Board) startSysUsagePoll() tea.Cmd {
	if b.sysReader == nil {
		return nil
	}
	return tea.Batch(fetchSysUsageCmd(b.sysReader), scheduleSysUsageTick(b))
}

// startupCmds is the full set of commands a normal startup issues: the
// initial board fetch, plus every background watcher/poller Init() would
// otherwise start (cenci-watch subscription, git status polling, the
// update-availability check). Extracted from Init() (#640) so
// trustConfirmMode's post-decision transition (runTrustConfirmCommand,
// mode_handlers.go) can defer into the exact same startup sequence Init()
// itself would have run, rather than reimplementing a partial subset of it.
func (b Board) startupCmds() tea.Cmd {
	cmd := tea.Batch(b.spinner.Tick, fetchBoardCmd(b.provider, true))
	if b.cenciWatcher != nil {
		cmd = tea.Batch(cmd, subscribeCenciWatchCmd(b.cenciWatcher))
	}
	if b.herdrWatcher != nil {
		cmd = tea.Batch(cmd, readHerdrAgents(b.herdrWatcher))
	}
	if b.gitReader != nil {
		cmd = tea.Batch(cmd, fetchGitStatusCmd(b.gitReader, "."), scheduleGitStatusTick(b))
	}
	if shouldCheckForUpdate(appVersion(), b.updateCheckEnabled) {
		// Always targets lazyboards' own repo, not the board's tracked repo
		// (b.repoOwner/b.repoName may be an entirely different project).
		cmd = tea.Batch(cmd, checkForUpdateCmd(lazyboardsRepoOwner, lazyboardsRepoName))
	}
	return cmd
}

func (b Board) tmuxAgentSnapshot() *cenciwatch.StateSnapshot {
	if b.herdrHost {
		return b.cenciSnapshot
	}
	return b.agentSnapshot
}
