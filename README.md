# lazyboards

A terminal Kanban board inspired by [lazygit](https://github.com/jesseduffield/lazygit).

Built with [BubbleTea](https://github.com/charmbracelet/bubbletea) and [lipgloss](https://github.com/charmbracelet/lipgloss).

![lazyboards demo](docs/demo.gif)

## Features

- Vim-style navigation across columns and cards
- Split-pane layout: card list + detail panel with markdown rendering
- Edit cards in your editor with YAML frontmatter (title, labels, body)
- Card creation via modal form with label and assignee fields
- Assign and unassign collaborators to cards
- Search cards by title, label, or number (`#637` and `637` are equivalent) and filter by label, assignee, milestone, hierarchy (parents / sub-issues), or dependencies (blocked / unblocked); a match also surfaces that card's parent and sub-issues (one hop, board-loaded relatives only)
- Active filter selections are always visible in the status bar via a `⚑` segment (see [Filter Segment](#filter-segment))
- PR linking with picker modal
- Milestones modal: every open milestone in the repository with progress bar, counts, and due date, `Enter` to filter the board by milestone (`m`)
- Custom actions: open URLs or run shell commands bound to any key (not just Shift+key — see [Keymaps](#keymaps)) or multi-key sequences (neovim-style prefix keys), with column cleanup on departure — run a command in the background, in the [foreground](#terminal-actions) so you can watch it, or in a [tmux window](#window-actions) of its own
- Mouse support: scroll, click tabs, click cards
- Auto-detection of provider and repo from git remote
- In-app configuration UI (first-launch flow or press `c`)
- Board refresh (manual and periodic background refresh)
- Agent dispatch panel: enroll repos and trigger fleet-wide dispatch (`D`)
- Press `A` to list agents across Herdr machines and your current workspace or tmux session, or `g a` to find the selected card’s agent.
- Help popup with full keybinding reference (`?`)
- Error screen with retry support
- Responsive terminal resizing

## Contents

- [Install](#install)
- [Quick Start](#quick-start)
- [How It Works](#how-it-works)
- [Configuration](#configuration)
  - [Keymaps](#keymaps)
  - [Trust Model](#trust-model)
  - [Column Cleanup](#column-cleanup)
- [Editing Cards](#editing-cards)
- [Custom Actions](#custom-actions)
- [Keybindings](#keybindings)
  - [Keybinding migration](#keybinding-migration)
- [Compact Layout](#compact-layout)
- [Using lazyboards on a phone](#using-lazyboards-on-a-phone)
- [Mouse Support](#mouse-support)
- [Build from Source](#build-from-source)
- [Releases](#releases)
- [License](#license)

## Install

```
go install github.com/matteobortolazzo/lazyboards@latest
```

Check the installed version:

```
lazyboards --version
```

## Quick Start

1. `cd` into a git repository with a GitHub remote
2. Run `lazyboards`
3. The provider and repo are auto-detected from your git remote

### Authentication

If you have the [GitHub CLI](https://cli.github.com/) installed, lazyboards uses your existing authentication automatically:

```
gh auth login
```

Alternatively, set a token manually:

```
export GITHUB_TOKEN=your_token_here
```

### First Launch

On first launch without a local config, an interactive configuration popup guides you through setup. You can also open it at any time with `c`.

Saving from the popup writes the local config and reloads the board against the repository you entered — switching repositories takes effect immediately, no restart needed. The repository must be given as `owner/repo`; anything else is rejected before it reaches the config file.

## How It Works

Cards are GitHub issues. Each column maps to a label — an issue with the label "Implementing" appears in the Implementing column. When a card has multiple matching labels, it appears in the rightmost matching column. Cards without a matching label default to the first column.

Linked pull requests come from two sources, unioned: GitHub's closing-PR relationship (supported closing keywords such as `Fixes #123`, `Closes #123`, and `Resolves #123`, plus links added manually through GitHub's Development sidebar) and any other open PR that mentions the issue number anywhere (e.g. `Related to #123`, or this project's own `Stack: 2/3 — depends on #123`). Closed or merged PRs are excluded from mentions so a stale reference doesn't leave a dead link behind. Press `p` to open a linked PR, or pick from multiple.

Each linked PR renders on its own line beneath the card title, prefixed with the purple  PR marker followed by a glyph colored by that PR's status: gray `●` draft, green `✓` mergeable, red `✗` conflicting, yellow `●` checks still running, yellow `!` blocked (behind base or needs review). A card with several linked PRs shows one line per PR — each with its own status, not a single collapsed worst-of-all glyph — so stacked PRs stay individually visible. While GitHub is still computing a PR's mergeability, the glyph keeps its neutral color rather than guessing. Live agent windows render the same way: one line per non-idle window beneath the title. The same purple-prefixed, colored glyph prefixes each row in the PR list (`P`) modal; the PR picker (`p`) modal shows the same status glyph without the purple marker, blank there instead of neutral when status isn't known yet. These status glyphs keep their full color on every card and every PR list row, focused or not, so a glance across the board shows which tickets have an agent or a linked PR attached. Muting applies to row *text*: a non-selected card title, and every non-selected row across the PR list, filter, assignee, git menu, and agents list modals, renders gray; the currently selected/focused row stays bold white.

A card with open GitHub issue-dependency blockers renders a `󰂭` status line in warning-hued orange, naming up to 3 open blockers by number — `owner/repo#N` when the blocker lives in a different repo, or a bare `#N` when it's in the board's own tracked repo — followed by a `+N` remainder for any open blockers beyond the 3 named. This line is width-fitted to the card's available width: at narrower widths it drops named blockers one at a time (rolling each into the `+N` count) until it fits, degrading all the way to just the glyph plus the total `+N` count if nothing else fits. It renders first, ahead of every other status line.

The opposite direction renders too: a card that blocks other open issues shows a `󰳘` line with the count of issues waiting on it (e.g. `󰳘 3`), in the same muted gray as the sub-issue lines rather than the warning hue — other work waiting on this ticket is structural context, not a reason to avoid picking it up. Both counts are GitHub's open-only counts, so a card whose blockers (or whose blocked dependents) have all closed shows no line at all. A card that's both blocked and blocking shows both lines, blocked-by first.

If a card has GitHub's native sub-issue relationships, they render as muted gray status lines above the agent/PR lines: a `󰙅` line shows a parent card's completed/total sub-issue count (e.g. `󰙅 2/3`), and a `󱞫` line shows a child card's parent issue number (e.g. `󱞫 #12`). A card that's both a parent and a child shows both lines, parent first; a card with neither relationship shows no extra line. (In the [compact layout](#compact-layout) these parts share one ` · `-joined line instead of separate ones, sub-issue parts first, then blocked-by, then blocking.) The full status-line order beneath a card's title is: blocked-by line, then blocking line, then sub-issue line(s), then agent line(s), then PR line(s) — dependency state first, then structure, then activity. Sub-issue lines are gray by design on every card. Agent badges, PR status glyphs, and the per-label color dots next to a card title keep their assigned colors on non-focused cards too — only the title text mutes — preserving cross-card color-coded scanning.

**Glyph sets.** The marks above (linked PR, sub-issue parent/child, blocked-by, blocking, and the working-label spinner after a card title) are Nerd Font glyphs by default. A terminal font without them, such as most phone terminal apps, draws empty boxes, so a plain set built from widely available Unicode exists too, one cell wide each like their Nerd counterparts: `⇄` linked PR (card PR lines, PR list rows, the status-bar PR count and its help legend), `⊞` sub-issue parent, `↳` sub-issue child, `⊘` blocked-by (also the Blocked row of the filter picker), `⊣` blocking, `↻` working spinner. The `glyphs` config key chooses the set: `auto` (the default) uses the plain set in the [compact layout](#compact-layout) and the Nerd Font set otherwise, so the two-pane layout looks exactly as before; `nerd` or `plain` force one set in both layouts. Rows of the filter picker's Hierarchy tab follow the same set.

The board auto-refreshes in the background (default: every 5 minutes). Press `r` for an immediate refresh.

### Dispatch Panel

Press `D` to open the agent dispatch panel for the repo you're currently in. It shows whether the repo is enrolled with the cenci-watch daemon and lets you toggle enrollment with `Enter`.

Once a repo is enrolled, `o` triggers a dispatch run — but this is **fleet-wide**: it dispatches across *all* enrolled repos, not just the one currently open. The panel shows a summary of the last run (dispatched/skipped counts) after it completes.

The panel also shows a "Loop" line reporting the daemon-owned background dispatch loop's state (off, on with its interval, daemon not running, no runs yet, or the last run's dispatched/skipped counts and any error). Press `l` to toggle the loop on or off. Because the loop is **fleet-wide and persistent** — it keeps dispatching across *every* enrolled repo on a timer until turned off — the toggle asks for confirmation in both directions (`y` to confirm, `n`/`Esc` to cancel) and names the blast radius before you commit. The toggle is offered only when cenci can report the loop's current state; against a cenci binary too old to report it, the panel shows the Loop line without the `l` affordance.

This split is deliberate and holds across the app: continuously *displaying* live cenci state (agent badges, this Loop line, the status-bar dispatch segment) is built in, and so are the dispatch panel's own mutating controls (enroll/unenroll, dispatch-once, and the loop toggle) — each acts on cenci's own repo/fleet state through a single modal key. Anything else that shells out to cenci with app-specific templating is yours to bind as a [custom action](#custom-actions). When the cenci-watch daemon connection is up (`cenci: true`), the Loop line updates live from the daemon's pushed state; on disconnect it falls back to the result of the last `cenci dispatch status` query made when the panel opened.

See the [Dispatch keybindings](#dispatch-cenci) for the full key reference.

### Example: cenci + cenci-watch

This walks through wiring lazyboards to a real [cenci-watch](https://github.com/matteobortolazzo/cenci/tree/main/watch) daemon from [cenci](https://github.com/matteobortolazzo/cenci), so cards move through `New` → `Refined` → `Planned` → `In Review` with agents doing the work.

1. **Install and run the daemon.** Use the [cenci installer](https://github.com/matteobortolazzo/cenci#readme) (`curl -fsSL https://raw.githubusercontent.com/matteobortolazzo/cenci/main/install.sh | bash`), then start the daemon once:

   ```
   cenci daemon &
   ```

   The daemon owns the broadcast socket that lazyboards' agent-status badges and dispatch panel both read from.

2. **Enroll the repo.** From inside the repo, either run `cenci dispatch enroll` yourself, or open lazyboards and press `D` then `Enter` — enrollment is idempotent either way, and only affects the currently open repo.

3. **Wire per-column actions to `cenci run`** in `~/.config/lazyboards/config.yml` (global) or `.lazyboards.yml` (per-project):

   ```yaml
   cenci: true
   session_max_length: 40 # matches cenci's window-name cap
   cleanup: "tmux kill-window -t ={window} 2>/dev/null || true"

   columns:
     - name: New
     - name: Refined
     - name: Planned
     - name: In Review

   keymaps:
     columns:
       New:
         R: { name: Refine, type: shell, command: "cenci run refine {number} --model sonnet -- {comment}" }
       Refined:
         D: { name: Design, type: shell, command: "cenci run design {number} --model sonnet -- {comment}" }
         I: { name: Implement, type: shell, command: "cenci run implement {number} --model sonnet -- {comment}" }
       Planned:
         I: { name: Implement, type: shell, command: "cenci run implement {number} --model sonnet -- {comment}" }
       In Review:
         W: { name: Open worktree, type: shell, scope: pr, command: 'tmux new-window -d -n pr-{pr_number} "cd {pr_worktree}"' }
   ```

   Pressing `R` on a `New` card runs `cenci run refine 42 -- <comment>` in a detached tmux window named `42-refine`. The live ▶/✓ badge matches that window by its `42-` prefix, and the top-level `cleanup` command reaps the window once the card leaves the column — see [Column Cleanup](#column-cleanup). When the agent's PR lands the card in `In Review`, `W` opens its worktree in a fresh tmux window so you can review and run it locally — append the project's run command (`ng serve`, `dotnet run`, …) in a per-project `.lazyboards.yml` (see [Action Scope](#action-scope)).

   Note: the `Refined` overlay's `D:` (Design) action shadows the built-in `D` (`view.dispatch`) while that column is active — column overlays always win over the global default for their own column, by design (see [Keymaps](#keymaps)). `W:` (Open worktree) is a plain uppercase custom action with no built-in collision of its own.

   Jumping to a card's agent window is built in — no custom action needed. Press `g a` on a card to jump straight to its agent's tmux window (a picker opens if several windows match), or press `A` to open the full Agents modal listing every cenci-watch window.

4. **Let cenci pick up approved plans automatically.** Once a ticket reaches `Planned` with an approved `.plans/<id>-*.md` file, `cenci dispatch` will run it for you — fleet-wide, across every enrolled repo. Trigger a single pass from the panel with `o`, or turn the recurring loop on/off with `l` (see the [Dispatch Panel](#dispatch-panel)). Tune concurrency, quiet hours, and per-agent budgets in cenci's own `dispatch` config block (`$XDG_CONFIG_HOME/cenci/config.json`) — see the [cenci README](https://github.com/matteobortolazzo/cenci/tree/main/watch#configuration-1) for the full reference.

## Configuration

Lazyboards auto-detects the provider and repository from your git remote. To override, create a `.lazyboards.yml` in your project root:

```yaml
provider: github
repo: owner/repo
```

### Global Config

Place shared settings in `~/.config/lazyboards/config.yml` for options that apply across all your projects. Local config (`.lazyboards.yml`) merges on top, with local values taking priority.

**Note:** `provider`, `repo`, and `project` are project-specific and cannot be set in global config — they come from `.lazyboards.yml` or git remote auto-detection.

**Note on `columns`:** scalar fields and the `keymaps` tables merge across the two files, but the `columns` list does not — defining `columns` locally replaces the global list entirely (column order is the board layout, so it always comes from one file). To override a single column's cleanup, re-list every column name locally; bare `- name:` entries still inherit that column's global cleanup, so nothing else needs restating. Per-column key bindings live in `keymaps.columns.<name>` and merge normally (see [Column-Specific Actions](#column-specific-actions)).

### Config Reference

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `provider` | string | *(auto-detected)* | `github` (local config only) |
| `repo` | string | *(auto-detected)* | `owner/repo` (local config only) |
| `refresh_interval` | int | `5` | Minutes between auto-refresh (`0` to disable; the [column cleanup](#column-cleanup) follow-up fetch still runs when it is `0`) |
| `session_max_length` | int | `40` | Max characters for the `{session}` template variable |
| `working_label` | string | `"Working"` | Label that shows a working indicator on cards |
| `mouse` | bool | `true` | Enable mouse support |
| `cenci` | bool | `true` | Read tmux agents, Herdr Core machines and live dispatch state from cenci-watch. Native Herdr workspace discovery works independently. |
| `update_check` | bool | `true` | Check for newer lazyboards releases on startup and show a sticky notice when one is available |
| `system_usage` | bool | `true` | Show live host CPU and memory usage in the status bar (Linux only; see [System Usage Segment](#system-usage-segment)) |
| `layout` | string | `auto` | `auto`, `compact` or `wide`: `auto` switches to the single-pane [compact layout](#compact-layout) below 80 columns; `compact` or `wide` force one layout at any width (local config over global; any other value is rejected at startup, naming the file) |
| `glyphs` | string | `auto` | `auto`, `nerd` or `plain`: the glyph set for card status lines, filter rows and the status-bar PR count (see [Glyph sets](#how-it-works)). `auto` uses plain Unicode glyphs in the [compact layout](#compact-layout) and Nerd Font glyphs otherwise; `nerd` or `plain` force one set in both layouts (local config over global; any other value is rejected at startup, naming the file) |
| `sort_order` | string | `oldest` | Card sort direction by creation date: `oldest` or `newest` created first (board-wide; sets the starting direction, and `s` toggles it) |
| `cleanup` | string | — | Default cleanup command applied to every column that doesn't set its own (see [Column Cleanup](#column-cleanup)) |
| `columns` | list | `[New, Refined, Implementing]` | Column definitions (name, cleanup) |
| `keymaps` | map | — | Per-mode and per-column key bindings: command ids, inline actions, or `~` to unbind (see [Keymaps](#keymaps)) |

Inline action fields (`keymaps.<mode>.<key>` mappings): `name`, `type` (`url`/`shell`), `url`, `command`, `scope` (`card`/`board`/`pr` — see [Action Scope](#action-scope)), plus the shell-only run-mode fields `terminal` (see [Terminal Actions](#terminal-actions)) and `window`/`cwd`/`focus` (see [Window Actions](#window-actions)).

**Note on new cards:** a card you create with `n` is placed at its sorted position in the first column right away — at the top under newest-first, at the bottom under oldest-first — rather than being appended to the bottom regardless of direction. The cursor follows it there.

**Note on remembered state:** pressing `s` to flip the sort order writes your choice to `~/.config/lazyboards/state.yml`, so it survives a restart — separately for each repository (provider plus `owner/repo`), so each repository comes back with its own remembered sort direction after a restart or when you switch to it in the config modal. Your active [filters](#filter) are saved there too, per repository, the same way. That file is written by lazyboards alone — your config files are never rewritten. The precedence is: this repository's own remembered direction, then a direction remembered before repositories were tracked separately (a pre-existing global value), then `sort_order`, then the built-in default. Delete `state.yml` to go back to the configured default sort order and to clear every remembered filter across all repositories.

### Keymaps

Every key press in lazyboards resolves through a single `keymaps:` namespace: one table per mode, plus per-column overlays. Each entry is `keymaps.<mode>.<key>`, where the right-hand side is one of:

<!-- keymap-schema-example:start -->
```yaml
keymaps:
  normal:
    q: app.quit          # a built-in command id (see the per-mode tables in Keybindings)
    O:                   # an inline action mapping (see Custom Actions)
      name: Open issue
      type: url
      url: "https://github.com/{repo_owner}/{repo_name}/issues/{number}"
    n: ~                 # explicit unbind: `~` (or `null`, or an empty value)
```
<!-- keymap-schema-example:end -->

A key is any BubbleTea key notation exactly as shown in the Keybindings tables (`q`, `ctrl+a`, `alt+enter`, `shift+tab`, ...). A key **sequence** is space-separated (`"g d"`), the canonical form of a neovim-style prefix binding — see [Key Sequences (Prefix Keys)](#key-sequences-prefix-keys) below. A bound key that is a strict prefix of another bound key in the same table (e.g. `R` and `R f` both bound) is a load-time config error, since the shorter key could never dispatch — Lookup always waits for a continuation key once a prefix is pending.

`keymaps:` is the only key-binding syntax. A config declaring a top-level `actions:` key, or an `actions:` key on any `columns:` entry, **fails to load** — the error names the file and the offending key.

<!-- keymap-bindable-modes:start -->
Bindable modes: `normal`, `detail`, `create`, `error`, `config`, `pr_picker`, `search`, `help`, `label_confirm`, `close_confirm`, `comment`, `delete`, `filter`, `filter_search`, `assign`, `git_panel`, `dispatch`, `pr_list`, `milestone_list`, `agent_list`, `action_menu`, `trust_confirm`. See [Keybindings](#keybindings) for each mode's shipped command-id table.
<!-- keymap-bindable-modes:end -->

**Mode capabilities:** not every mode's dispatch seam can do everything a binding might ask of it. Multi-key sequences dispatch only in `normal`, `detail`, and per-column `keymaps.columns.<name>` overlays — every other mode resolves a single key by exact match only. Inline actions dispatch only in `normal`, `detail`, `git_panel`, `pr_list` (restricted there to `scope: pr` actions, never inferred — see [Pull Requests](#pull-requests)), and `keymaps.columns.<name>` overlays — every other mode can only bind a built-in command id. A bare printable-rune key (a single character, no modifier) is rejected in `create`, `config`, `search`, `comment`, `delete`, and `filter_search` — those modes' text inputs swallow every printable keystroke before any lookup runs; a named key (`enter`, `esc`, `ctrl+n`, ...) or an `alt+<rune>` form is exempt and binds normally. A binding one of these seams can never reach is a load-time config error, not a silent no-op — see [`docs/keymaps.md#mode-capability-matrix`](docs/keymaps.md#mode-capability-matrix) for the full per-mode matrix.

**Merge and precedence:** local config (`.lazyboards.yml`) merges over global config (`~/.config/lazyboards/config.yml`) per key — a mode or column the local file never mentions at all inherits the global table wholesale; an explicitly empty local table (`keymaps.normal: {}`) means "inherit nothing from global," not "unbind the built-in defaults" — unbinding a specific built-in still requires an explicit `~` entry for that key. Once merged, the resulting user config always wins over the built-in defaults, key by key — a user binding overrides a default with the same key, and every default key the user config doesn't mention is left untouched.

**Column overlays:** `keymaps.columns.<name>` binds keys scoped to one column, matched case-insensitively. Column overlays apply to `normal` and `detail` only — no other mode can be overlaid per column. The full precedence for a bound key inside a column is `default-mode < default-column < user-mode < user-column`: a column's own user binding wins over everything, then a mode-wide user binding, then a column's own default, then the mode-wide default.

**`ctrl+c` is special:** binding *or* unbinding `ctrl+c` anywhere in a key or sequence, in any mode or column table, is a load-time config error. `ctrl+c` always force-quits regardless of table contents — it is checked before any table lookup runs, so nothing can ever intercept it.

**`app.quit` may be bound in any mode:** unlike other built-in commands, `app.quit` isn't limited to the four modes that ship it by default (`normal`, `detail`, `help`, `error` — see their tables in [Keybindings](#keybindings)). It's a universal command, valid and dispatchable in every bindable mode listed above, without changing any of those four defaults. Outside `normal`/`detail`, dispatch is single-key only — a multi-key sequence bound to `app.quit` in any other mode's table is a documented no-op, since those modes' key-resolution seams have no pending-sequence machinery.

**Security note:** `.lazyboards.yml` is repo-local and is typically checked into the repository, so it is attacker-controlled the moment you clone someone else's repo. Any key — including built-in lowercase keys like `j`, `k`, or `q` — can be rebound to an inline action. A `type: url` action, or a rebind onto a catalogued built-in command id, applies immediately regardless of trust. A `type: shell` action is inert until you explicitly run `lazyboards trust` for that exact file content — an untrusted repo's `.lazyboards.yml` loads and applies its non-executing settings normally, but every shell-executing construct it declares (inline `keymaps:` shell bindings, `cleanup:`/`columns[].cleanup`) is silently stripped before it can run. See [Trust Model](#trust-model) for the full mechanism, and note that this does not cover a rebind of a destructive built-in (e.g. `card.delete`) onto an innocuous key — every destructive built-in still sits behind its own confirm step.

### Trust Model

`lazyboards trust` marks the current directory's `.lazyboards.yml` (by exact
content hash) as trusted, so its `type: shell` constructs are honored; `lazyboards
untrust` revokes that. Both are argument-free, idempotent, and never touch
your global `~/.config/lazyboards/config.yml`. The trust store lives at
`~/.config/lazyboards/trust.yml`. Editing and saving a trusted config through
the in-app config modal (`c`) carries its trust forward automatically — it
never grants trust on its own, only preserves it across the rewrite.

When `.lazyboards.yml` is untrusted but you've trusted a previous version of
this same repo before (any commit, rebase, branch/worktree switch, or config
regen that changes the file's bytes), lazyboards shows an in-app re-approval
prompt at startup instead of forcing you to quit and re-run `lazyboards
trust`: press `t` to trust the new content now (writes the new hash and
reloads instantly, no restart) or `s`/esc to skip (today's silent-strip
behavior, unchanged). A genuinely first-ever untrusted repo never shows this
prompt — see [Trust Config](#trust-config) for the keybindings and
[`docs/trust-model.md`](docs/trust-model.md#repo-identity-path-is-not-part-of-the-trust-decision)
for how the "same repo" identity is determined. See
[`docs/trust-model.md`](docs/trust-model.md) for the full mechanism (what
counts as a sink, hash identity, store format, and the residual risk this
model deliberately doesn't cover).

### Column Cleanup

Run a command automatically when a card leaves a column (it must be seen gone or moved on two fetches in a row, see below):

```yaml
columns:
  - name: New
    cleanup: 'tmux kill-window -t {window} 2>/dev/null || true'
  - name: Refined
```

The `cleanup` command uses the same [template variables](#template-variables) as custom actions. It runs when a card moves to another column or disappears.

To guard against a single bad fetch (for example pagination shifting or a dropped label), a departure only counts once it holds across two fetches in a row. When a fetch leaves a departure waiting for that second confirmation, lazyboards runs one follow-up fetch about 10 seconds later, so a single manual refresh normally leads to cleanup shortly afterwards instead of waiting for the next auto-refresh. The follow-up runs even when `refresh_interval` is `0`. A card whose agent is still working (a busy cenci window or the working label) is held back and waits for the regular refresh instead.

If you're running cenci, prefer `cenci close {number}` over a raw `tmux kill-window`:

```yaml
cleanup: 'cenci close {number}'
```

`cenci close` asks the daemon for the window's exact `session:index` target instead of guessing a name, so it reaps the right window regardless of which tmux session it's running in. It also refuses to kill a window whose agent is still `running` or waiting for input (unless passed `--force`), exits non-zero without touching tmux if the daemon is unreachable, and exits `0` when no window matches (safe to run even if the agent already finished). No `|| true` needed.

cenci's daemon also closes the windows of finished tickets on its own (see [matteobortolazzo/cenci#1249](https://github.com/matteobortolazzo/cenci/issues/1249)), which covers departures lazyboards missed, for example because it was closed or restarted before the second confirming fetch. `cleanup:` is the fast path, not the only one.

`tmux kill-window -t {window}` still works, but has a sharp edge: a bare window name is resolved by tmux **only within lazyboards' own tmux session**. If the agent's window lives in a different session, the kill silently no-ops; if you run one lazyboards instance per session, each instance only ever reaps windows in its own session. Prefer `{window}` over `{session}` for this target — cenci names dispatched windows `{number}-{skill}` (e.g. `230-refine`), not the reconstructed `{session}` name — but be aware of the cross-session limitation either way.

Set a top-level `cleanup` to apply the same command to every column that doesn't define its own:

```yaml
cleanup: 'tmux kill-window -t {window} 2>/dev/null || true'
columns:
  - name: New
  - name: Refined
    cleanup: ''                          # explicitly disables cleanup for this column
  - name: Implementing
    cleanup: 'docker stop {window}'      # overrides the top-level default
```

A column's own `cleanup` (including an explicit empty string) always wins over the top-level default. Global and local config follow the usual precedence: a local top-level `cleanup` overrides global, and omitting it locally inherits the global value.

## Editing Cards

Press `e` to edit the selected card in your editor (`$VISUAL`, `$EDITOR`, or `vi`). The card opens as a temporary file with YAML frontmatter:

```yaml
---
title: Fix login timeout
labels: bug, urgent
---
The login page times out after 30 seconds when...
```

Save and close to apply changes. Leave the title blank to cancel. If you add labels that don't exist yet, lazyboards prompts you to create them.

## Custom Actions

Bind keys to URL or shell actions in your config. Any key, uppercase or lowercase, can bind a built-in command or an inline action — a user binding always wins over a default. Normal mode's shipped defaults aren't lowercase-only: `D`/`P`/`A`/`G` ship as the wider-scope uppercase siblings of their lowercase counterparts (`D`ispatch vs. `d`elete, `P`R list vs. `p`R open, `A`gents list vs. `g a` go-to-agent, `G`it menu — see [Normal Mode](#normal-mode)), and rebinding any of them still lets a user binding win over the default. The built-in git shortcuts inside the [Git Menu](#git-menu) itself are scoped to their own modal, independent of whatever normal mode binds on the same key. The dispatch panel's own cenci controls (enroll, dispatch-once, loop on/off) are built in — see the [Dispatch Panel](#dispatch-panel) — so you only need custom actions for cenci commands the panel doesn't cover:

```yaml
keymaps:
  normal:
    O:
      name: Open issue
      type: url
      url: "https://github.com/{repo_owner}/{repo_name}/issues/{number}"
    B:
      name: Branch
      type: shell
      command: "git checkout -b {number}-{title}"
```

Declare the same key under `keymaps.detail` to make it available while the [detail panel](#detail-panel) is focused as well.

Press the key to execute the action on the selected card. Custom actions and their `Alt`-held [comment-mode](#comment-mode) overload work identically whether the card list or the [detail panel](#detail-panel) is focused.

Every custom action is also a row in the [action menu](#action-menu) (`enter`), so it can be run with the arrow keys alone, including multi-key sequences. A menu row behaves exactly like the key press (scope, linked-PR handling, `terminal:`/`window:` and column-specific bindings all apply), except that there is no `Alt` modifier: a `{comment}` action runs without a comment.

### Key Sequences (Prefix Keys)

When single keys run out — a monorepo where you want to run several projects from a PR, say — bind multi-key sequences, neovim-style. A key is a sequence when it names more than one key, space-separated; every key of the sequence, including the first, can be any letter or digit (uppercase or lowercase) — not just uppercase, since any key can bind a built-in command or an inline action, and built-in commands can participate in a sequence too, not just custom actions:

```yaml
keymaps:
  normal:
    "R f":
      name: "Run frontend"
      type: shell
      scope: pr
      command: 'tmux new-window -d -n fe-{pr_number} "cd {pr_worktree}/frontend && npm run dev"'
    "R b":
      name: "Run backend"
      type: shell
      scope: pr
      command: 'tmux new-window -d -n be-{pr_number} "cd {pr_worktree}/backend && dotnet run"'
    "R w":
      name: "Run worker"
      type: shell
      scope: pr
      command: 'tmux new-window -d -n wk-{pr_number} "cd {pr_worktree}/worker && go run ."'
```

Press `R` and the status bar switches to a which-key style list of everything the prefix can complete to (`R f: Run frontend | R b: Run backend | R w: Run worker | esc: cancel`); press the next key to run it. While a sequence is pending it owns the keyboard — built-in keys like `j`/`k` act as continuation keys, not navigation. `Esc` cancels, as does any key that doesn't match a bound sequence. Holding `Alt` on any key of the sequence gives the same [comment-first flow](#comment-mode) as `Alt+key` on a single-key action — though on a non-final key it only resolves when every binding under that prefix is an inline action.

Sequences can be any length (`"R f"`, `"R F a 1"`, ...) and follow all the usual action rules: scopes, template variables, per-column overrides, and gating (a prefix whose only completions are `pr`-scope won't even open on a card with no linked PRs). One constraint is validated at startup: a key can't be a strict prefix of another key that can be active at the same time — a standalone `P` action plus a `"P f"` sequence is a config error, because `P` could then never fire.

### Template Variables

| Variable | Scope | Description |
|----------|-------|-------------|
| `{number}` | card, pr | Issue number |
| `{title}` | card, pr | Slugified title (lowercase, hyphens) |
| `{tags}` | card, pr | Comma-separated labels |
| `{session}` | card, pr | `{number}-{title}`, capped at `session_max_length` |
| `{window}` | card, pr | Live cenci window name for the card (joined by ticket-number prefix), falling back to `{session}` when no agent window is live |
| `{comment}` | all | User-entered comment (see [Comment Mode](#comment-mode)) |
| `{repo_owner}` | all | Repository owner |
| `{repo_name}` | all | Repository name |
| `{provider}` | all | Provider name (e.g., `github`) |
| `{pr_branch}` | pr | Linked PR's branch name |
| `{pr_number}` | pr | Linked PR's number |
| `{pr_url}` | pr | Linked PR's URL |
| `{pr_title}` | pr | Slugified linked PR title (lowercase, hyphens) |
| `{pr_worktree}` | pr | Absolute path of the registered Git worktree for the linked PR's branch |

Shell commands automatically escape template variables with POSIX single quotes to prevent injection.

`{pr_branch}`, `{pr_number}`, `{pr_url}`, `{pr_title}`, and `{pr_worktree}` are only available in `pr`-scope actions — using them in a `card`- or `board`-scope action is a config validation error. `{pr_worktree}` is resolved from `git worktree list` when the action runs; if the PR branch has no registered local worktree, the action reports an error instead of running from an unintended directory.

Actions that include `{comment}` support the same [Comment Mode](#comment-mode) first-then-run flow regardless of scope: press the key, type a comment, submit — then the action's normal scope resolution runs (immediate for `card`/`board`, and for `pr` immediate with 1 linked PR or via the PR picker with 2+).

### Action Scope

Actions default to `scope: "card"` when the template references a ticket-specific placeholder (a card-specific variable — `{number}`, `{title}`, `{tags}`, `{session}`, `{window}` — or a PR-specific variable, `{pr_*}`). If `scope` is omitted and the template references none of those, it now defaults to `scope: "board"` instead — most `url`/`command` templates without a card variable are board-wide by nature (a dashboard link, a deploy command), and setting `scope: "card"` isn't the useful behavior for a template that never uses the selected card. Set `scope: "board"` explicitly for a board-scope action anyway if you prefer to be explicit, or when the default inference doesn't apply (e.g. you want `card` scope but the template happens not to reference a card variable). Board-scope actions — inferred or explicit — cannot use card-specific variables (`{number}`, `{title}`, `{tags}`, `{session}`, `{window}`) or PR-specific variables (`{pr_branch}`, `{pr_number}`, `{pr_url}`, `{pr_title}`, `{pr_worktree}`).

Set `scope: "pr"` for actions that operate on a card's linked pull request — a stricter cousin of `card` scope that additionally requires the selected card to have at least one linked PR. With 0 linked PRs the action is unavailable (no-op, absent from hints). With exactly 1 linked PR it runs immediately against that PR's data. With 2+ linked PRs it opens the same PR-picker modal used by the built-in `p` key; selecting a PR runs the action against that PR's data. `pr`-scope actions can use both card-specific variables (`{number}`, `{title}`, `{tags}`, `{session}`, `{window}`) and the [PR-specific template variables](#template-variables) (`{pr_branch}`, `{pr_number}`, `{pr_url}`, `{pr_title}`, `{pr_worktree}`).

A typical PR action opens the card's worktree and runs the project, so reviewing a PR is one keypress on the card:

```yaml
keymaps:
  columns:
    In Review:
      W:
        name: Run worktree
        type: shell
        scope: pr
        command: 'tmux new-window -d -n pr-{pr_number} "cd {pr_worktree} && ng serve"'
```

Swap `ng serve` for whatever the project runs — `dotnet run`, `npm run dev`, `go run .`, `make dev`. `{pr_worktree}` finds the PR branch's registered Git worktree, so the action does not depend on a worktree directory naming convention. Since the run command is project-specific, define it in that project's `.lazyboards.yml`; a global `~/.config/lazyboards/config.yml` can keep a command-agnostic variant (open the worktree only, no run step) that works everywhere.

Long-running or foreground shell commands will block that action's key slot until the command exits. Give anything long-running (like the `ng serve` example above) a [`window:`](#window-actions) so it runs in a tmux window of its own, or [`terminal: true`](#terminal-actions) when you want to watch it run to completion.

### Terminal Actions

A plain `type: shell` action runs with its output buffered and thrown away: the status bar reports `Done` or a one-line error, and nothing the command printed is ever shown. That's fine for `git fetch`, and useless for anything you need to watch.

Add `terminal: true` to hand the command the real terminal instead:

```yaml
keymaps:
  columns:
    In Review:
      T:
        name: Test worktree
        type: shell
        scope: pr
        cwd: "{pr_worktree}"
        terminal: true
        command: "go test ./..."
```

Pressing `T` clears the board, runs `go test ./...` in the foreground with full output, colors, and keyboard input, and restores the board when the command exits. The status bar then reports success or the exit error. No tmux involved — it works over a plain SSH session.

`terminal: true` is valid only on `type: shell` (a `type: url` action opens a browser, it never runs a command); declaring it elsewhere is a load-time config error. Every other action rule is unchanged: scopes, template variables, escaping, key sequences, per-column overrides, and the `Alt`-held [comment overload](#comment-mode) all behave exactly as they do for a buffered shell action. Trust is unchanged too — it is still a `type: shell` action, so an untrusted `.lazyboards.yml` has it stripped like any other shell binding (see [Trust Model](#trust-model)).

Choose between the two long-running patterns by what you need afterwards:

| Need | Use |
|------|-----|
| Watch it to completion, then get the board back (tests, a build, a one-off script, an interactive command) | `terminal: true` |
| Keep it running alongside the board (dev server, API, worker, log tail) | `window:`, see [Window Actions](#window-actions) |

A `terminal: true` action owns the terminal until it exits, so don't point one at a process that never returns — the board is unreachable until you stop it.

### Window Actions

For a process that should keep running while you go back to the board — a dev server, an API, a worker, a log tail — give the action a `window:` and lazyboards opens a tmux window for it (or a Herdr tab, when the board runs directly in a Herdr pane):

```yaml
keymaps:
  columns:
    In Review:
      W: { name: Open worktree,  type: shell, scope: pr,
           window: "pr-{pr_number}", cwd: "{pr_worktree}" }
      S: { name: Serve worktree, type: shell, scope: pr,
           window: "pr-{pr_number}", cwd: "{pr_worktree}", command: "go run ." }
```

| Field | Meaning |
|-------|---------|
| `window` | Window name. Its presence is what makes the action open a window. Template-expanded. |
| `cwd` | Directory the command runs in. Template-expanded. Works on **every** shell action — windowed, `terminal: true`, and plain buffered alike. |
| `focus` | `true` switches to the new window; the default leaves it detached and keeps you on the board. |
| `command` | Optional when `window` is set — a window with just a `cwd` opens a shell there (the `W` example above). |

lazyboards assembles the `tmux new-window` invocation itself and escapes the window name, the directory, and the command as single arguments — so a card title, branch name, or path containing spaces, quotes, `;`, or `$(…)` can't break out of the command line. That's the main reason to prefer these fields over writing the tmux call by hand.

`cwd` on its own (no `window`) is just as useful, and replaces the `cd X && ` prefix:

```yaml
T: { name: Test worktree, type: shell, scope: pr,
     cwd: "{pr_worktree}", terminal: true, command: "go test ./..." }
```

Window actions need tmux or Herdr. Running directly in a Herdr pane, the action opens a new tab in the board's workspace, labelled with the window name and started in `cwd`, then runs the command there. The tab closes when the command exits, just as a tmux window would. lazyboards passes each value to Herdr as a separate argument, and the command reaches the tab's shell through the `LAZYBOARDS_WINDOW_COMMAND` environment variable, so it is never typed into that shell. A tmux session running inside Herdr uses tmux. Anywhere else, the status bar reports `Not inside tmux or Herdr` rather than tmux's own error. `window:` and `terminal: true` are mutually exclusive (one detaches the command, the other hands it this terminal), as is `focus:` without a `window:`; both are load-time config errors. Other multiplexers aren't supported yet.

Anything the fields can't express is still a plain `command:` — they're a shortcut for the common shape, not a replacement for writing your own shell.

### Git Menu

Inside a git repository with a remote, press `G` to open the **Git Menu** — six built-in board-scope git shortcuts with lazygit-style keys, no config required:

| Key | Action | Command |
|-----|--------|---------|
| `P` | Push | `git push` |
| `p` | Pull (rebase) | `git pull --rebase` |
| `f` | Fetch | `git fetch` |
| `m` | Mergetool | `git mergetool` |
| `s` | Stash push | `git stash push` |
| `S` | Stash pop | `git stash pop` |

Inside the menu, press an action's key to run it immediately (like lazygit), or navigate with `j`/`k` and press `enter`; `esc` cancels. The keys are scoped to the menu: they do nothing in normal mode, so a custom `P` [action](#custom-actions) bound in normal mode and the menu's Push coexist without conflict — any key, uppercase or not, can bind a normal-mode custom action independently of what the Git Menu binds inside its own modal. The menu is also listed in the `?` help popup and only opens inside a git repo.

Custom inline actions bound via `keymaps.git_panel` honor `board`/`card`/`pr` scope exactly like normal-mode actions: `card`-scope templates resolve against the selected card, and `pr`-scope templates follow the same 0/1/2+ linked-PR precedence and PR picker as elsewhere — 0 linked PRs refuses silently (no status message), 1 runs immediately, 2+ opens the PR picker.

### Status Bar Prefix (agent + PR counts)

At the left of the status bar, an always-visible prefix summarizes the whole repository: agent-status counts (`▶N` running, `!N` awaiting input) followed by the repo-wide open-PR total (` N`, using the same PR glyph shown on cards). Each token is omitted when its count is zero, and the prefix disappears entirely when all are zero. Because the prefix is reserved before anything else, it stays visible through timed status messages and is never truncated to make room for hints or the right-aligned git/dispatch/system-usage segments.

Agent counts use the same scope as the `A` list, including agents without a matching card. The PR total counts every open PR in the repository — the same set the `P` [open-PR list](#pull-requests) shows — not just PRs linked to cards. Until the first repo-wide listing succeeds (or if it isn't available), the PR token falls back to the card-linked sum; afterwards a failed refresh keeps the last known total rather than dropping the token.

### Git Status Segment

Inside a git repository with a remote, the status bar shows a compact, right-aligned, plain-ASCII git segment: current branch, staged/unstaged file counts, and commits ahead/behind upstream — e.g. `main +2~1 ↑3↓0`. The `↑N↓N` portion is omitted when the branch has no upstream configured. The segment is hidden entirely (no error shown) outside a git repo, when there's no remote, or on narrow terminals where there isn't room — hints always keep priority over the segment.

The segment refreshes on board start, after every board refresh, after any successful action, and on a background poll every ~12s to catch changes made outside the app.

### Dispatch Status Segment

When the cenci-watch daemon reports the background dispatch loop enabled, the status bar shows a `⟳ dispatch` segment, right-aligned to the left of the git segment (see [Git Status Segment](#git-status-segment) for priority rules — the dispatch segment is dropped ahead of the filter and git segments on narrow terminals). It's sourced live from the cenci-watch subscription, so it appears and disappears immediately as the loop is toggled or the daemon becomes unreachable — no restart needed. If the last dispatch pass failed, the segment renders in red instead of its normal color. A single transient watcher reconnect blip is tolerated and does not clear the segment; it only clears after a second consecutive watcher error with no successful reconnect in between.

Set `LAZYBOARDS_DEBUG_LOG=<path>` to append watcher connection errors (including tolerated blips) to a file at `<path>`, one timestamped line per error — useful for diagnosing daemon connectivity issues. Unset (the default), this is a complete no-op: no file is created and there's no overhead.

### Filter Segment

When at least one [filter](#filter) selection is active, the status bar shows a `⚑` segment, left of the dispatch and git segments (leftmost in the tail — before dispatch, before git). Its full form names the first selection, e.g. `⚑ bug`, appending ` +N` for each additional selection (omitted at exactly one selection, e.g. two selections renders `⚑ bug +1`). A Hierarchy selection is named by its plain label with no card glyph (`⚑ Parents`, `⚑ Sub-issues`, `⚑ Leaves`) and sorts after label, assignee, and milestone selections (alphabetically among the Hierarchy rows); a Dependencies selection is likewise plain (`⚑ Blocked`, `⚑ Unblocked`) and sorts last. When the full form doesn't fit, it degrades to a compact `⚑ <total>` form showing just the selection count. It renders nothing at all when no filter is active.

Under width contention, the status bar's tail segments degrade in this order: drop the system-usage segment first, then the dispatch segment, then degrade the filter segment from its full named form to the compact form, then drop the git segment.

### System Usage Segment

On Linux, the status bar shows a compact, plain-ASCII segment with the host machine's live CPU and memory usage — e.g. `cpu 12% mem 6.1/15.6G`: CPU busy percent (0–100) across all cores, then memory used/total in GiB, where used is `MemTotal − MemAvailable`. It is the rightmost segment, right of the git segment, and refreshes every 2 seconds. CPU is measured between two readings, so the segment stays hidden until the second reading (about 2 seconds after startup). If `/proc` can't be read, the segment is cleared silently (no error message) and reappears on the next successful read. It is not shown on macOS or Windows, and hints always keep priority over it. Set `system_usage: false` in the global or local config to turn it off.

### Crash Reports

If lazyboards panics, the stack trace is normally printed to stderr as the terminal is restored — where the altscreen switch tends to wipe it before you can read it. To make crashes diagnosable, lazyboards also appends each panic (timestamp, call site, panic value, and full stack trace) to `~/.config/lazyboards/crash.log`, alongside your config. This is always on and needs no configuration; the file and its parent directory are created on demand at crash time, so nothing is written during normal operation. After a crash, attach the latest entry from that file when reporting the issue.

### Column-Specific Actions

Bind a key under `keymaps.columns.<name>` to scope it to one column, overriding whatever that key does board-wide:

```yaml
columns:
  - name: New
  - name: Refined

keymaps:
  columns:
    New:
      R:
        name: Refine ticket
        type: shell
        command: 'tmux new-window -d -n {session} "claude --comment {comment}"'
```

Column names are matched case-insensitively and need not appear in `columns:` — the overlay applies to whichever board column carries that title. Any key — one that binds a built-in command by default, or an inline action — can be overridden this way; a column-scoped binding wins over both the global default and the global user binding for that key. Column overlays apply to `normal` and `detail` only.

Local and global `keymaps.columns.<name>` tables merge by key like every other keymap table: local keys win, global-only keys are kept, and a column the local file never mentions inherits the global table wholesale (see [Keymaps](#keymaps)).

### Comment Mode

Actions that include `{comment}` in their template can be triggered with **Alt held** to open a text input first:

```yaml
keymaps:
  normal:
    b:
      name: Annotate
      type: shell
      command: 'gh issue comment {number} --body {comment}'
```

Press `b` to run with an empty comment. Press `Alt+b` to type a comment first, then `Enter` to submit.

The modifier is just **Alt**. You only ever add Shift when the bound key is itself uppercase — `Alt+Shift+A` is simply how you type `alt+A` for a key bound as `A`. Pre-[`keymaps:`](#keymaps) documentation described this as "Alt+Shift+key" because custom-action keys were then restricted to `A-Z`; now that any key can bind an inline action, a lowercase binding takes plain `Alt+<key>`.

For a [key sequence](#key-sequences-prefix-keys), the Alt flag is sticky: hold it on any key and the comment-first flow triggers once the sequence completes. The **final** key is the reliable place to hold it, because an earlier key only resolves when *every* binding under that prefix is an inline action. With a mixed prefix — say `"u p"` bound to the built-in `card.open_pr` alongside `"u c"` bound to an action — `Alt+u` does nothing, while `u` then `Alt+c` works.

That refusal is the rule, not an edge case: the Alt overload resolves to an inline action or to nothing, and can never fire a built-in command. Binding `alt+<key>` explicitly on a key whose alt-free form is already a `{comment}` action is a load-time config error naming both, since the explicit binding would shadow the implicit overload.

#### macOS: enabling the Alt modifier

On macOS the Option key is a **compose key** by default: `⌥B` types `∫`, `⌥C` types `ç`. When Option composes, the terminal never sends the `ESC` prefix that lazyboards reads as Alt, so `Alt+b` arrives as a plain `∫` and the comment input never opens.

This cannot be fixed in lazyboards. Composition happens in macOS before the bytes reach the terminal, and a composed `ç` is byte-identical to typing `ç` directly — by the time lazyboards sees the key, the modifier is gone. Nor can it be worked around in `keymaps:`: the comment overload is triggered by the Alt modifier on the keystroke, not by a bindable key, so there is no alt-free mapping that opens the comment input. You have to tell your terminal to send Option as Meta:

| Terminal | Setting |
|----------|---------|
| Terminal.app | Settings → Profiles → Keyboard → **Use Option as Meta key** |
| iTerm2 | Settings → Profiles → Keys → General → Left/Right Option key → **Esc+** |
| Ghostty | `macos-option-as-alt = true` in `~/.config/ghostty/config` |
| kitty | `macos_option_as_alt yes` in `~/.config/kitty/kitty.conf` |
| WezTerm | `send_composed_key_when_left_alt_is_pressed = false` |
| Alacritty | `option_as_alt = "Both"` under `[window]` |
| VS Code | `"terminal.integrated.macOptionIsMeta": true` |

Verify the terminal before suspecting lazyboards — run `cat -v` and press `⌥B`:

```
^[b     # correct: Option is sending Meta
∫       # Option is still composing; the setting above is not applied
```

Note that this applies to the whole terminal profile, not just lazyboards: with Option as Meta you can no longer type accented characters (`é`, `ñ`, `ç`) in that profile. If you need both, enable the setting on a dedicated profile and run lazyboards there.

Over SSH and inside tmux the same rule holds — only the setting of the terminal you are physically typing into matters.

### Tmux Integration

Open a new tmux window for each card:

```yaml
keymaps:
  normal:
    T:
      name: Tmux window
      type: shell
      window: "{session}"
```

The `{session}` variable generates a tmux-friendly name (e.g., `42-fix-login-bug`), capped at `session_max_length` (default: 40). Punctuation and non-ASCII characters in the title are dropped (not hyphenated).

Agent-status matching (the live ▶/✓/… badges) does **not** rely on this name. Cards join cenci windows by **ticket-number prefix**: a card matches a window whose name is exactly the card number or starts with `<number>-` (cenci names dispatched windows `<number>-<skill>`, e.g. `230-refine`). The `-` boundary keeps card #23 from matching `230-…`, and the scheme is backward-compatible with cenci's older `<number>-<title-slug>` names.

You rarely need to write `tmux new-window` by hand any more: [`window:`/`cwd:`/`focus:`](#window-actions) build and escape that invocation for you, and [`terminal: true`](#terminal-actions) covers watch-to-completion commands with no multiplexer at all. Write the tmux call yourself when you need something those fields don't cover — splits, an existing window, `send-keys`, or shell logic around the command like the plan-file examples above.

Use `{window}` (not `{session}`) when an action or `cleanup` command needs to target that live cenci window by name — for example `tmux kill-window -t {window}` to reap it. `{session}` still generates the reconstructed name above and is the right choice for actions that create a window before cenci has dispatched one.

## Keybindings

Press `?` at any time to open the in-app help popup.

### Normal Mode

Every row below is a shipped default; any key (including the ones already
listed here) can also be rebound, unbound, or given a [custom
action](#custom-actions) or [key sequence](#key-sequences-prefix-keys) via
`keymaps.normal` — a user binding always wins over a default. The shipped
defaults follow neovim-style mnemonics: lowercase keys are the primary,
single-purpose commands; `g` is a go-prefix for "go to X" navigation
sequences (`g a`, `g r`); and uppercase keys are the wider-scope siblings of
their lowercase counterpart (`D`ispatch vs. `d`elete, `P`R list vs. `p`R
open, `A`gents list vs. `g a` go-to-agent, `G`it menu). See [Keybinding
migration](#keybinding-migration) if you're upgrading from a pre-#502
config and want the old keys back.

| Key | Command | Action |
|-----|---------|--------|
| `enter` | `view.action_menu` | Menu: opens the [action menu](#action-menu), a list of the commands below you run with arrows and `enter` |
| `?` | `app.help` | Help |
| `q` | `app.quit` | Quit |
| `ctrl+c` | — | Force quit (always active; cannot be rebound or unbound) |
| `n` | `card.new` | New card |
| `e` | `card.edit` | Edit card |
| `c` | `app.config` | Configuration |
| `o` | `card.open_ticket` | Open ticket |
| `g r` | `nav.reference` | Go to referenced issue (offers the card's `#N` body references plus its open blockers; a cross-repo blocker opens its own URL instead of jumping) |
| `r` | `board.refresh` | Refresh board |
| `p` | `card.open_pr` | Open PR |
| `x` | `card.close` | Close card (with confirmation) |
| `d` | `card.delete` | Delete card permanently (with two-step confirmation) |
| `P` | `view.pr_list` | Open PRs (all open PRs in the repo) |
| `m` | `view.milestone_list` | Milestones (all open milestones in the repo) |
| `A` | `view.agent_list` | List agents across Herdr machines and the current workspace or tmux session |
| `g a` | `nav.agent` | Go to the selected card’s agent, with a picker for multiple matches |
| `/` | `board.search` | Search |
| `a` | `card.assign` | Assign collaborator |
| `G` | `view.git_panel` | Git menu |
| `D` | `view.dispatch` | (cenci) Dispatch |
| `s` | `board.sort_order` | Toggle sort order (oldest/newest created first; board-wide, applies to all columns; remembered per repository across restarts) |
| `f` | `board.filter` | Filter (selections remembered per repository across restarts) |
| `l` / `right` (→) | `nav.detail_focus` | Detail panel |
| `j` / `down` (↓) | `nav.cursor_down` | Next card |
| `k` / `up` (↑) | `nav.cursor_up` | Previous card |
| `home` / `end` | `nav.cursor_first` / `nav.cursor_last` | First / last card (of the cards the active filter and search leave visible) |
| `tab` | `nav.column_next` | Next column |
| `shift+tab` | `nav.column_prev` | Previous column |
| `1`-`9` | `nav.column_1` … `nav.column_9` | Jump to column |
| `alt+key` | — | Comment action (see [Comment Mode](#comment-mode); macOS: [enable the Alt modifier](#macos-enabling-the-alt-modifier)) |

### Detail Panel

Labels and assignees display alphabetically (case-insensitive). Any key can
also be rebound, unbound, or given a [custom action](#custom-actions) or [key
sequence](#key-sequences-prefix-keys) via `keymaps.detail`, same as [Normal
Mode](#normal-mode).

| Key | Command | Action |
|-----|---------|--------|
| `enter` | `view.action_menu` | Menu: opens the [action menu](#action-menu), which also offers every [normal-mode](#normal-mode) command from here |
| `e` | `card.edit` | Edit card |
| `h` / `left` (←) / `esc` | `detail.blur` | Back to card list |
| `j` / `down` (↓) | `detail.scroll_down` | Scroll body down |
| `k` / `up` (↑) | `detail.scroll_up` | Scroll body up |
| `pgdown` / `pgup` | `detail.page_down` / `detail.page_up` | Page the body down / up (one screen less a line; never past the last line) |
| `tab` | `nav.column_next` | Next column |
| `shift+tab` | `nav.column_prev` | Previous column |
| `1`-`9` | `nav.column_1` … `nav.column_9` | Jump to column |
| `o` | `card.open_ticket` | Open ticket |
| `g r` | `nav.reference` | Go to referenced issue (offers the card's `#N` body references plus its open blockers; a cross-repo blocker opens its own URL instead of jumping) |
| `p` | `card.open_pr` | Open PR |
| `r` | `board.refresh` | Refresh |
| `q` | `app.quit` | Quit |
| `?` | `app.help` | Help |
| `alt+key` | — | Comment action (see [Comment Mode](#comment-mode); macOS: [enable the Alt modifier](#macos-enabling-the-alt-modifier)) |

### Create Mode

The assignee field cycles through `(none)`, then you (`<user> (me)`), then the
remaining collaborators sorted alphabetically (case-insensitive).

| Key | Command | Action |
|-----|---------|--------|
| `esc` | `create.cancel` | Cancel |
| `tab` | `create.next_field` | Next field |
| `left` (←) | `create.assignee_prev` | Previous assignee |
| `right` (→) | `create.assignee_next` | Next assignee |
| `enter` | `create.submit` | Submit |

### Config Mode

| Key | Command | Action |
|-----|---------|--------|
| `esc` | `config.cancel` | Cancel (quit on first launch) |
| `tab` | `config.next_field` | Next field |
| `left` (←) | `config.provider_prev` | Previous provider |
| `right` (→) | `config.provider_next` | Next provider |
| `enter` | `config.save` | Save |

### PR Picker

| Key | Command | Action |
|-----|---------|--------|
| `left` (←) | `pr_picker.prev` | Previous PR |
| `right` (→) | `pr_picker.next` | Next PR |
| `enter` | `pr_picker.select` | Select |
| `esc` | `pr_picker.close` | Cancel |

### Pull Requests

Opened with `P` from normal mode. Lists every **open PR in the repository**,
not just those linked to a board card. While the repo-wide fetch is in
flight, the card-linked PRs (aggregated across all columns and cards,
regardless of any active search/filter) render immediately as a fallback; if
the fetch fails, that fallback is kept with an explicit note. PRs linked to
a card show the owning column and card next to the title; unlinked PRs are
listed plainly.

Keys bound via `keymaps.pr_list` run `scope: pr` [custom
actions](#custom-actions) against the selected PR, with the same template
variables as a normal-mode dispatch. On a PR with no linked card, the card-derived
variables (`{number}`, `{title}`, `{tags}`, `{session}`, `{window}`) expand
to empty strings. Per-column action overrides and the `Alt` comment variant
are not available inside the modal. Every `keymaps.pr_list` inline action's
effective scope must resolve to exactly `pr` — scope is never inferred to
`pr`, so a scope-omitted (or `card`/`board`-scope) action bound there is a
load-time config error, not a silent no-op.

| Key | Command | Action |
|-----|---------|--------|
| `esc` | `pr_list.close` | Cancel |
| `enter` | `pr_list.open` | Open selected PR |
| `j` / `down` (↓) | `pr_list.next` | Navigate |
| `k` / `up` (↑) | `pr_list.prev` | Navigate |

### Milestones

Opened with `m` from normal mode. Lists every **open milestone in the
repository** on one line each: title, a block progress bar, percentage,
`closed/total` issue counts, and its due date (or `no due date` when unset).
Three states: `Loading milestones...` while the fetch is in flight, the list
on success, and `Couldn't load milestones` (no rows) on error.

`enter` toggles the selected milestone into the board's active filter set and
leaves the modal open, matching the filter picker's multi-select semantics.
`o` opens the milestone's GitHub URL in your browser without closing the modal.

| Key | Command | Action |
|-----|---------|--------|
| `esc` | `milestone_list.close` | Cancel |
| `enter` | `milestone_list.filter` | Toggle filter (remembered per repository across restarts) |
| `j` / `down` (↓) | `milestone_list.next` | Navigate |
| `k` / `up` (↑) | `milestone_list.prev` | Navigate |
| `o` | `milestone_list.open` | Open in browser |

### Agents

`A` lists agents. In tmux, cenci-watch windows are limited to the current session and labeled `session:index`. Outside either host the list includes windows across sessions.

With `cenci: true` and a compatible cenci-watch daemon using the same account and Core session as Herdr Desktop, the list also includes Herdr terminals across all connected machines, even inside tmux. A local `t1` and a remote `box/t1` are separate terminals. Helpers share their terminal’s row and count. A blocked helper gives the row `!` and a failure takes priority with `✗`. Offline, login and stale indicators explain lost connections. Stale rows keep their last locator and lose their activity badge until Watch reconnects. A truncated snapshot marks the list as incomplete.

When Watch marks a Herdr terminal as finished, LazyBoards removes its completed run from card badges, the agent count, `A` and `g a`. A completed turn stays visible while its tab is open. Failures and interruptions stay visible for review.

Core agents get a card badge and appear in `g a` only when their ticket number and repository key match this GitHub board. For example, `42-implement` from `acme/repo` cannot match #42 in another repository. The key is the first 16 bytes of SHA-256 of lowercase `owner/repo`, encoded as lowercase hex. Missing keys leave the agent visible in `A`. These observations never supply cleanup targets, shell-action variables, dispatch decisions or authorization.

In a Herdr pane, lazyboards automatically reads agents in the pane’s workspace, including when `cenci: false`. Running lazyboards inside tmux nested in Herdr selects tmux. A Herdr agent links to card #42 when its working directory belongs to the board’s GitHub repository and its reported title is `42` or begins with `42-`, such as `42-refine`. Agents from other repositories and panes with no identifiable checkout still appear in `A`. An unknown status appears as `?` in the list and contributes no activity badge or count.

Press `Enter` to focus the selected agent. From a card, `g a` goes directly to a single match, opens a picker for several matches, or shows a message when there are none.

On narrow screens, badges can shorten long machine names. Highlight a row in `A` or the `g a` picker to read the full address across multiple lines. On very short screens the focus result can temporarily fill the screen. Wait for it to clear or press a key to dismiss it. While it fills the screen, taps and card actions are disabled. The quit key still works.

For a Core terminal, LazyBoards rechecks the selected program’s ID, full address and any ticket and repository labels against a fresh Watch snapshot before asking Herdr Desktop to focus it. Desktop focus is optional and requires `herdr-app` on your `PATH`. For example, a confirmed remote selection runs `herdr-app do agent.focus --terminal box/t1`. If Desktop is unavailable or the selection can no longer be confirmed, the status bar shows the last known address. Opening or refreshing the list never runs a focus command.

The selection follows a Core program when a new alert reorders the list. If the program disappears or its ticket or repository changes, `Enter` shows the last known address. Move the cursor or reopen the list to select another agent.

| Key | Command | Action |
|-----|---------|--------|
| `esc` | `agent_list.close` | Cancel |
| `enter` | `agent_list.go_to_window` | Focus the selected agent or show its terminal address |
| `j` / `down` (↓) | `agent_list.next` | Navigate |
| `k` / `up` (↑) | `agent_list.prev` | Navigate |

### Comment Mode

| Key | Command | Action |
|-----|---------|--------|
| `esc` | `comment.cancel` | Cancel |
| `enter` | `comment.submit` | Submit |

### Delete

Opened with `d` from normal mode. Permanently deletes the selected card via
the provider (not a column move) after a two-step confirmation. Cards with
any linked PR cannot be deleted — the status bar shows an error and the card
list stays unchanged. Step 1 accepts an optional comment (blank is fine);
step 2 requires retyping the card's number exactly before the delete fires.
`enter` resolves to the same `delete.submit` command at both steps — step 1
continues to the confirm step, step 2 fires the delete once the retyped
number matches. A mismatched retype shows an inline error and stays on the
confirm step; `esc` at either step cancels the whole flow, discarding any
comment typed.

| Key | Command | Action |
|-----|---------|--------|
| `enter` | `delete.submit` | Continue to confirm step / confirm delete (must match the card number) |
| `esc` | `delete.cancel` | Cancel |

### Close Confirm

Opened with `x` from normal mode. A lighter one-step confirmation than
Delete — it moves the card to the closed state via the provider rather than
deleting it outright.

| Key | Command | Action |
|-----|---------|--------|
| `y` / `enter` | `close_confirm.confirm` | Confirm close (the prompt keeps showing `(y/n)`; closing is reversible on GitHub) |
| `n` / `esc` | `close_confirm.cancel` | Cancel |

### Label Confirm

Entered automatically after saving an [edited card](#editing-cards) that adds
labels lazyboards doesn't already know about. Confirms one unknown label at a
time; once every unknown label is resolved, the edit is applied.

| Key | Command | Action |
|-----|---------|--------|
| `y` / `enter` | `label_confirm.create` | Create this label, continue to the next unknown label (or apply the edit if none remain) |
| `n` / `esc` | `label_confirm.cancel` | Cancel the whole edit |

### Trust Config

The in-app stale-trust re-approval prompt — see [Trust Model](#trust-model).
Not entered by any keypress: lazyboards shows it at startup, in place of the
normal loading screen, when `.lazyboards.yml` is untrusted but you've
trusted a previous version of this same repo before.

| Key | Command | Action |
|-----|---------|--------|
| `t` | `trust_confirm.trust` | Trust now |
| `s` / `esc` | `trust_confirm.skip` | Skip |

### Filter

The picker shows one category per tab — Labels, Assignees, Milestones,
Hierarchy, and Dependencies, in that order (only categories with at least one
value get a tab), built from the cards currently on the board. A tab with active
selections carries a badge with their count, e.g. `Labels (2)`; the tab row
wraps onto more lines when it doesn't fit the modal. `h`/`l` (also `←`/`→` and
`shift+tab`/`tab`) switch tabs, wrapping at both ends and moving the cursor to
the new tab's first row. The picker opens on the first tab that holds a
selection, else on the first tab. Entries within each tab are sorted
alphabetically (case-insensitive), except Hierarchy and Dependencies.

A tab with more rows than fit the terminal scrolls with the cursor, showing `▲`
/ `▼` when rows are hidden above / below, so the modal never grows past the
screen. A refresh while the picker is open keeps the current tab (falling back
to the first tab if its category disappeared) and keeps the cursor in range.

The Hierarchy tab follows Milestones and has up to three rows, in this fixed
order: `󰙅 Parents` (cards with sub-issues, the ones showing the `󰙅 N/M` line),
`󱞫 Sub-issues` (cards that have a parent, the ones showing the `󱞫 #N` line), and
`Leaves` (the work you can actually pick up: every card with no open sub-issues
— standalone cards, sub-issues without children of their own, and parents whose
sub-issues are all closed). Parents and Sub-issues are listed only when at least
one card on the board qualifies; Leaves only when the board has both a leaf and
a non-leaf, since otherwise it would match every card. Selecting Parents and
Sub-issues together means "has any sub-issue relationship", so standalone cards
drop out; a card that is both a parent and a sub-issue matches either row.
Combine Leaves with Dependencies' `Unblocked` to see only work that can start
now. Like any other category, Hierarchy combines with the rest using AND.

The Dependencies tab is always last and is shown only when at least one card
on the board is blocked. It has up to two rows, in this fixed order: `󰂭 Blocked`
(cards with at least one open blocker, the ones showing the `󰂭` blocked-by line)
and `Unblocked` (every other card, including one whose blockers are all closed).
Selecting both rows matches every card. Dependencies combines with the other
categories using AND.

`f` always opens the picker, even while a filter is already active — it never
clears it. `enter` toggles the selection on/off for the row under the cursor,
re-applying the filter to the board immediately and leaving the modal open;
selected rows show a `*` prefix. `c` clears every selection at once (also
leaving the modal open).

`/` starts typing a query that narrows the active tab's rows to those whose
value contains it (case-insensitive substring). The `/ <query>` line shows
while typing and whenever a query is set; the query persists across tab
switches, and a tab with no matching rows shows "No matches". `enter` keeps the
query and returns to the list (so `enter` again toggles a narrowed row), `esc`
clears it, and closing the picker clears it too. Tab badges still count
selections, not matches.

The active selection set is always visible in the status bar — see [Filter
Segment](#filter-segment).

Every change to the selection set is saved for the current repository in
`~/.config/lazyboards/state.yml` (see the [remembered state
note](#config-reference)), including the automatic clears when a reference jump
hides its target or a newly created card takes focus. On the next launch the
same set is active before the first fetch. A saved selection that no card
carries any more (a deleted label, say) is kept as saved: it still shows in the
`⚑` segment and `c` removes it. A failed save shows a "Could not save filters"
message and leaves the filter active for the session. Deleting `state.yml`
resets every repository's filters.

| Key | Command | Action |
|-----|---------|--------|
| `esc` | `filter.close` | Cancel |
| `enter` | `filter.select` | Toggle selection |
| `c` | `filter.clear_all` | Clear all |
| `j` / `down` (↓) | `filter.next` | Navigate |
| `k` / `up` (↑) | `filter.prev` | Navigate |
| `l` / `right` (→) / `tab` | `filter.next_category` | Next category tab |
| `h` / `left` (←) / `shift+tab` | `filter.prev_category` | Previous category tab |
| `/` | `filter.search` | Search |

While typing a query (`filter_search` mode), all letters and digits type into
the query:

| Key | Command | Action |
|-----|---------|--------|
| `enter` | `filter_search.apply` | Apply (keep query) |
| `esc` | `filter_search.cancel` | Clear query |
| `down` (↓) / `ctrl+n` | `filter_search.next` | Navigate |
| `up` (↑) / `ctrl+p` | `filter_search.prev` | Navigate |

### Search

| Key | Command | Action |
|-----|---------|--------|
| `enter` | `search.apply` | Apply search |
| `esc` | `search.cancel` | Clear search |
| `down` (↓) / `ctrl+n` | `search.next_result` | Navigate results |
| `up` (↑) / `ctrl+p` | `search.prev_result` | Navigate results |
| `tab` | `search.next_column` | Exit search and switch to next column |
| `shift+tab` | `search.prev_column` | Exit search and switch to previous column |

All letters and digits type into the query (queries match titles, labels, and card numbers; a leading `#` is stripped, so `#637` behaves like `637`). A match on any card also surfaces that card's immediate parent and sub-issues, in both directions — searching an epic by title reveals its sub-issues, and searching a sub-issue by title, label, or number reveals its epic. Expansion is one hop only and only sees relatives that are loaded on the board (open issues in a configured column); a closed or off-board relative isn't surfaced this way, though a card whose parent isn't loaded still matches directly when the query matches its parent's number.

### Assign

You stay pinned first in the list; the remaining collaborators are sorted
alphabetically (case-insensitive) below.

| Key | Command | Action |
|-----|---------|--------|
| `esc` | `assign.close` | Cancel |
| `enter` | `assign.toggle` | Toggle assignee |
| `j` / `down` (↓) | `assign.next` | Navigate |
| `k` / `up` (↑) | `assign.prev` | Navigate |

### Git Menu

Opened with `G` from normal mode.

| Key | Command | Action |
|-----|---------|--------|
| `esc` | `git_panel.close` | Cancel |
| `enter` | `git_panel.run` | Run selected |
| `j` / `down` (↓) | `git_panel.next` | Navigate |
| `k` / `up` (↑) | `git_panel.prev` | Navigate |
| `P` | — (inline action) | Push |
| `p` | — (inline action) | Pull (rebase) |
| `f` | — (inline action) | Fetch |
| `m` | — (inline action) | Mergetool |
| `s` | — (inline action) | Stash push |
| `S` | — (inline action) | Stash pop |

### Action Menu

Opened with `enter` from the card list or the detail panel. It lists the
built-in commands and [custom actions](#custom-actions) bound in the active
keymap, so every letter-key and `g x` sequence command is reachable with only
the arrow keys, `enter` and `esc` (useful on a phone or any keyboard-light
terminal). Choosing a row runs that command exactly as pressing its key would;
the right-hand column shows the key that does it.

Rows come from the keymap, never from a fixed list: a label is the command's
name (or the action's `name`), a rebound command shows its new key, and an
unbound command has no row. They are grouped, with a rule between groups:
custom actions first (in the status bar's order, for the active column: a
column's own bindings appear only there and a column unbind removes the global
row), then commands that act on the selected card (hidden while no card is
visible), then board and view commands, then app commands (help,
configuration, quit). A custom action is listed only when its key would run it
right now: a card-scope action needs a visible card and a `scope: pr` action a
linked PR on the selected one. Navigation keys (cursor, column and scroll
movement) are not listed, nor is the menu itself. Opened from the detail panel,
the menu also offers every normal-mode command and custom action, preferring
the detail-panel binding when a key sequence is bound in both. The Git menu row
appears only inside a git repository.

In the two-pane layout the menu is a centered box. In the [compact
layout](#compact-layout) it is a sheet anchored to the bottom of the screen at
full width, drawn over the board it was opened from, under a heavy rule and an
`Actions` title. On a terminal at least 24 rows tall (the height of the
three-row action bar) the rows are spaced: each item is two lines high, and a
tap on the item's line or on the blank line under it runs it. The sheet leaves
at least 3 rows of the board visible above it, so a tap outside to close it is
always possible; when the items do not all fit they scroll a whole item at a
time with `▲`/`▼` indicators, always keeping the selected item fully visible.
Below 24 rows the rows are one line each and scroll the same way. Group rules,
the title, the indicators and the hint line are inert; a tap above the sheet
closes it. The sheet never grows past the terminal: on a very short terminal
its title and hint line give way before the rows do.

The bindings below are rebindable under `keymaps: action_menu:`. Only built-in
commands can be bound here (no inline actions, no key sequences).

| Key | Command | Action |
|-----|---------|--------|
| `esc` / `left` (←) | `action_menu.close` | Cancel |
| `enter` | `action_menu.run` | Run |
| `j` / `down` (↓) | `action_menu.next` | Navigate |
| `k` / `up` (↑) | `action_menu.prev` | Navigate |

### Dispatch (cenci)

Opened with `D` from normal mode. See [Dispatch Panel](#dispatch-panel) for
what enrollment and a dispatch run actually do.

| Key | Command | Action |
|-----|---------|--------|
| `esc` | `dispatch.close` | Close |
| `enter` | `dispatch.toggle_enroll` | Enroll/Unenroll current repo |
| `o` | `dispatch.once` | Dispatch once (all enrolled repos) |
| `l` | `dispatch.toggle_loop` | Toggle dispatch loop on/off (all enrolled repos) |
| `y` | `dispatch.confirm_loop` | Confirm the loop toggle (only while a loop-toggle confirmation is pending) |
| `n` | `dispatch.cancel_loop` | Cancel the loop toggle (only while a loop-toggle confirmation is pending) |

### Help

Opened with `?` from normal mode or the detail panel.

| Key | Command | Action |
|-----|---------|--------|
| `esc` / `?` | `help.close` | Close |
| `j` / `down` (↓) / `pgdown` | `help.scroll_down` | Scroll down |
| `k` / `up` (↑) / `pgup` | `help.scroll_up` | Scroll up |
| `q` | `app.quit` | Quit |

### Error Mode

| Key | Command | Action |
|-----|---------|--------|
| `r` / `enter` | `error.retry` | Retry loading |
| `q` | `app.quit` | Quit |

### Keybinding migration

#502 remapped nine Normal Mode defaults to neovim-style mnemonics (see the
[Normal Mode](#normal-mode) table above for the full current list):

| Command | Old key | New key |
|---|---|---|
| `card.delete` | `t` | `d` |
| `view.dispatch` | `d` | `D` |
| `nav.reference` | `m` | `g r` |
| `view.milestone_list` | `i` | `m` |
| `nav.agent` | `s` | `g a` |
| `board.sort_order` | `u` | `s` |
| `view.pr_list` | `v` | `P` |
| `view.agent_list` | `w` | `A` |
| `view.git_panel` | `g` | `G` |

Every other default key (`q ? c n e o p x a r / f l j k tab shift+tab 1`-`9`,
and every Detail Panel/modal key) kept its pre-#502 binding — only the nine
commands above moved, so any config that doesn't already bind one of the old
keys above needs no changes.

If you bind a sequence under `D`/`P`/`A`/`G`, or bind `g` itself, unbind the
colliding default first — e.g. `P: ~` — otherwise `config.Load` rejects the
config with a prefix-conflict error (a key that's also a bound default can
never dispatch once a longer sequence shares its prefix).

To restore every pre-#502 key exactly as it worked before, add this to your
`keymaps:` block (global `~/.config/lazyboards/config.yml` or per-project
`.lazyboards.yml`):

<!-- legacy-keymaps-restore:start -->
```yaml
keymaps:
  normal:
    t: card.delete
    d: view.dispatch
    m: nav.reference
    i: view.milestone_list
    s: nav.agent
    u: board.sort_order
    v: view.pr_list
    w: view.agent_list
    g: view.git_panel
    "g a": ~
    "g r": ~
    D: ~
    P: ~
    A: ~
    G: ~
  detail:
    m: nav.reference
    "g r": ~
```
<!-- legacy-keymaps-restore:end -->

## Compact Layout

When the terminal is narrower than 80 columns (a phone terminal, a narrow tmux pane), lazyboards drops the two-pane layout for one borderless pane at a time. Height never switches the layout, and at 80 columns or wider nothing changes. The `layout` config key overrides this (`layout: compact` always, `layout: wide` never; the default is `auto`). The compact layout also swaps the Nerd Font glyphs for plain Unicode ones (the `glyphs` key, see [Glyph sets](#how-it-works)).

- **Header**: one row showing only the active column, `< In Progress (3)  2/4 >` (title, card count, position). While a filter or search is active the count takes the filtered form `(2/3) ●`, as in the tab bar.
- **List screen**: the card list at full width, with the status bar below. To fit more cards on a narrow screen, a card's sub-issue (parent count, parent reference), blocked-by and blocking status parts share one line, joined by ` · ` with structure first and dependencies after, e.g. `⊞ 1/3 · ↳ #7 · ⊘ #6068 · ⊣ 2`; each part keeps its colour, the blocked-by part gives up named blockers first when the line is too narrow, and the whole line is cut with `…` rather than wrapped. A card with a single part shows just that part, and agent and PR lines stay on their own rows. On a terminal at least 24 rows tall (the height of the three-row action bar) one blank row separates consecutive cards, never above the first or after the last; shorter terminals keep the cards packed. Taps on the blank row do nothing.
- **Detail screen**: `right` opens the selected card full screen; `left` or `esc` goes back to the list; `up`/`down` scroll the body; `tab`/`shift+tab` switch column and return to the list.
- **Search** always shows the list, so the query and its live results stay visible; leaving search returns to where you were.
- **Touch** (needs [mouse support](#mouse-support); everything also works from the keyboard): the scroll wheel follows whichever screen is showing. Tap the left or right third of the header to switch to the previous or next column (the middle third does nothing); tap a card to open it full screen; on the detail screen the body is not tappable. With mouse support on, a bar of tappable buttons sits at the bottom, each running the same command as its key and each shown only while that command is bound: Menu, Search, Filter, Refresh and Help on the list; Back, Menu, Edit and Open on the detail screen. On a terminal at least 24 rows tall the bar is three rows high and spans the full width: the width is divided evenly among the buttons, each a filled block with its label centered, neighbouring blocks in alternating shades, and a tap anywhere in a block (all three rows) presses it. From 16 to 23 rows it is a single row of `[Menu] [Search] [Filter] [Refresh] [Help]` text buttons, and below 16 rows there is no bar. The bar takes exactly its rows from the card list, and while it is shown the status bar drops its key hints (the buttons replace them) and gives the width to the agent and PR counts and the filter, dispatch, git and system-usage segments; messages still show, hints return when there is no bar (a short terminal, `mouse: false`), in modals and search, and while a key sequence is pending. Buttons that do not fit the width (each needs its label plus two cells) are dropped from the right, and the bar is blank while a modal or search is open. Set `mouse: false` to reclaim the rows. In the [action menu](#action-menu) a tap on a row runs it and a tap outside closes it; in this layout the menu is a bottom sheet with two-line, thumb-sized rows on a terminal at least 24 rows tall.

## Using lazyboards on a phone

lazyboards runs unchanged in a phone terminal client; the [compact layout](#compact-layout) takes over on narrow screens. A few tips:

- **Give the terminal the phone's width.** With herdr mobile, enable *Resize Session* so the session's pty is resized to the phone's screen. Without it the pty keeps its desktop size and lazyboards lays out for that width, not the phone's. If a client cannot resize the pty, set `layout: compact` to force the single-pane layout whatever the width.
- **Everything is reachable from the key bar** (arrows, Tab, Enter, Esc) without the on-screen keyboard:

  | Goal | Keys |
  |------|------|
  | Move between cards | `Up` / `Down` |
  | Switch column | `Tab` (wraps), `Shift+Tab` |
  | Read a card | `Right`; `Up`/`Down` scroll, `PgUp`/`PgDn` page |
  | Back to the list | `Left` or `Esc` |
  | Any card or board command, any custom action | `Enter` to open the [action menu](#action-menu), `Up`/`Down`, `Enter` |
  | Filter | `Enter`, pick *Filter*, then arrows / `Enter` / `Esc` inside the picker |
  | Close a card | `Enter`, pick *Close card*, `Enter` to confirm or `Esc` to cancel |
  | Retry after a load error | `Enter` |
  | Leave any modal | `Esc` |

  Typing (a new card, search, a comment, the delete confirmation) needs the on-screen keyboard.
- **Taps are optional.** If your client forwards taps as mouse events, keep `mouse: true` (the default); every flow above also works without them. A client that does not forward taps can set `mouse: false`.
- **Landscape shows more.** Rotating the phone to landscape gives roughly 90 to 110 columns, which uses the regular two-pane layout; set `layout: compact` to keep the single-pane screens there, or `layout: wide` to use two panes at any width.

```yaml
layout: auto   # auto | compact | wide
mouse: true
```

## Mouse Support

Mouse support is enabled by default. Disable it in your config:

```yaml
mouse: false
```

- **Scroll wheel** on card list: navigate up/down
- **Scroll wheel** on detail panel: scroll body
- **Scroll wheel** in modals (PR list, milestones list, agents list, filter picker, assign picker, git menu, PR picker, help): move the row cursor up/down, clamped at the first/last item (does not wrap); the filter picker skips header rows, and the help modal scrolls its viewport instead
- **Click** column tabs: switch columns
- **Click** a card: select it
- **Click** a row in the action menu (`Enter`, in every layout): run it, exactly like moving the cursor there and pressing `Enter`; a click on a rule, the title, the hints or the menu's own border does nothing, and a click outside the menu closes it (in the compact layout's bottom sheet, a click on the blank line under an item runs that item, and a click above the sheet closes it). Clicks in every other modal are ignored

In the [compact layout](#compact-layout) taps work as described there (header thirds, cards and the action bar) instead of tab and card clicks.

## Build from Source

Requires Go 1.25 or later.

```
git clone https://github.com/matteobortolazzo/lazyboards.git
cd lazyboards
go build
```

Run tests:

```
go test ./...
```

## Releases

Releases are cut automatically. Every push to `main` runs the **Version Bump**
workflow, which computes the next [semantic version](https://semver.org) from
the latest `v*` tag and the triggering commit's [conventional-commit](https://www.conventionalcommits.org)
type:

| Commit | Bump |
|--------|------|
| `feat!:` / `<type>(scope)!:` / `BREAKING CHANGE` | major |
| `feat:` / `feat(scope):` | minor |
| anything else (`fix`, `docs`, `chore`, …) | patch |

It then tags the commit and dispatches the **Release** workflow, which builds
cross-platform archives with GoReleaser (injecting the exact version via
`-ldflags -X main.version=…`) and publishes a GitHub Release. The running
binary reports its version with `lazyboards --version`.

## License

[MIT](LICENSE)
