# Phone queue study (#685)

Question: does a small two-list queue (`Needs your input`, `New`) on a phone save enough effort over
the shipped compact Lazyboards board plus Claude's session list to justify maintaining a web surface?

This study compares two routes on the same three tasks:

- **Terminal route**: the real `lazyboards` binary in the compact layout (#679, #680), driven by the
  shipped keys and taps, with agent statuses served by `docs/demo-cenci-fake.py`.
- **Web route**: the fixture-backed prototype in `docs/mobile-queue-prototype/`.

Every step that happens inside the Claude mobile app is `emulated`: the app was not available, so those
steps are listed and counted but never observed. The study evidence is a mix of **observed** results
(real binary through a pty, prototype DOM stepped in node) and **inferred** results (read from code); each
claim below says which it is.

## Gaps in the evidence

Recorded once, here; they apply to every section.

- **No browser.** The prototype was never rendered. No viewport, 320px width, grayscale screenshot or
  network-panel check exists. What exists instead: a static grep (no `http`, `fetch`, `XMLHttpRequest`,
  `<link`, `@import`, `url(`, `innerHTML` or `insertAdjacentHTML` in `index.html` or `fixtures.js`),
  `node --check` on `fixtures.js`, and a node DOM stepping of the page's own script (72 checks, all
  pass, including prototype-key hashes, a missing `fixtures.js`, a row without a destination, a hash
  change with the sheet open and a render failure clearing the Requested section). The founder's physical-phone review covers viewport, grayscale and network-panel checks.
- **No tmux.** The terminal route's window jump ends in `Error: sh: 1: tmux: not found` here, so landing
  on the tmux window itself was not observed. "Terminal required" for that jump is inferred from
  `switchToAgentWindow` in `model.go`.
- **No Claude mobile app.** Refinement and answering are `emulated`.
- **No physical phone.** Touch behavior was driven with SGR mouse sequences, not fingers.
- **No open `#42` card in either readable repository.** Both `#42` issues are closed, so the `#42` tasks
  went through the agents list (`A`), as the ticket allows (`agentListEntries`).
- **No colour capture.** The throwaway terminal emulator ignores colour; colour claims come from the raw
  SGR bytes the binary wrote.

## 1. Routes and viewports

| Route | Viewport |
|---|---|
| Terminal compact board | `44x40` terminal cells (compact layout, three-row action bar) |
| Web queue prototype | `390x844` CSS px (not rendered here, see the gaps above) |

Observations, at most three per route:

Terminal route (observed at `44x40`):

1. One pane shows at a time with a three-row full-width bar (`Menu`, `Search`, `Filter`, `Refresh`, `Help`) and no key hints on the status row.
2. An agents-list row shows only `session:index`, window name and agent (for example `queue-study-a:2  57-refine  claude`), never `task_name`.
3. Taps work on cards, the bar and the `Menu` sheet, but the agents modal ignores them, so `j` and `enter` need a keyboard.

Web route (prototype; 1 and 3 observed by DOM stepping, 2 read from `index.html`):

1. `Needs your input` is stacked above `New`, and each row has a mono `owner/name #n` line, a two-line-clamped title and one button (`Resume` or `Refine`).
2. CSS declares a 44px minimum height for the action button and a bottom-sheet confirmation naming `owner/name#n` and its destination kind, none of it rendered here.
3. A fixture title containing `<script>alert(1)</script>` stays literal text (`textContent` only) with no alert firing in the DOM stepping.

## 2. Walkthrough

Counting rules (the same for both routes; the cheapest path observed for each route is the one counted):

- **taps**: touch taps on the route's own surface. Wheel or swipe steps are not taps; they appear in the
  notes. The web route's confirmation handoff (`Resume`/`Refine`, then `Confirm`) happens on the web
  surface, so its 2 taps are counted. The terminal route's equivalent handoff happens inside the Claude
  app (`emulated`), so it is not counted as taps. Compare the routes on *finding*: the web route needs
  0 taps to find a waiting story and 2 taps for the handoff; the terminal route needs 1 typed character
  (`A`) to find it and hands off inside the Claude app. The tap totals alone are not like-for-like.
- **typed characters**: every key press sent to the route, printable or named (`enter`, `esc`, `tab`).
- **app switches**: phone-level switches between apps, from the task's start state until the Claude app is
  in front. The final switch into the Claude app is counted (the app itself is `emulated`).
- **copy/paste actions**: copies or pastes the route's own surface requires. Anything inside the Claude app
  is an emulated step, not counted here.
- **wrong-session selections**: selections of the other repository's session. Rule: the walk may use only
  what the screen shows, and the target is the second repository's `#42`.
- **terminal required**: whether the route needs a terminal app on the phone.
- **emulated steps**: number of steps inside the Claude mobile app (opening the app counts as one).

Task definitions. Every task ends with the Claude app in front.

- **select an unrefined story**: start with the queue or board open; end with a `New` story chosen.
- **find a question after switching apps**: start in another app; end with the story awaiting your
  answer identified and the Claude app in front.
- **reopen the correct #42 when two repositories have a #42**: start with the queue or board open; end
  with the second repository's `#42` session reached.

| # | Route | Task | taps | app switches | typed characters | copy/paste actions | wrong-session selections | terminal required | emulated steps |
|---|---|---|---|---|---|---|---|---|---|
| 1 | Terminal compact board | select an unrefined story | 1 | 1 | 0 | 0 | 0 | yes | 2 |
| 2 | Terminal compact board | find a question after switching apps | 0 | 2 | 1 | 0 | 0 | yes | 2 |
| 3 | Terminal compact board | reopen the correct #42 when two repositories have a #42 | 0 | 1 | 3 | 0 | 1 (inferred) | yes | 2 |
| 4 | Web queue prototype | select an unrefined story | 2 | 1 | 0 | 0 | 0 | no | 1 |
| 5 | Web queue prototype | find a question after switching apps | 2 | 2 | 0 | 0 | 0 | no | 1 |
| 6 | Web queue prototype | reopen the correct #42 when two repositories have a #42 | 2 | 1 | 0 | 0 | 0 (assumes cenci#1646 ships) | no | 1 |

### Notes per row

Row 1 (terminal, select an unrefined story). Observed: launched against the cenci repository, whose `New`
column holds 9 cards. One tap on the first card row opened its detail (`title: #1398 ...`). There is no
built-in Refine action on the board, so the story is only selected here. Emulated (2): open the Claude app,
start the refinement there by hand. Anything typed in the Claude app is excluded.

Row 2 (terminal, find a question). Observed: with no input the status row already reads `!1` (one window
needs input) and the board does not say which story. `A` (1 typed character) opens the agents list; the
need-input window shows as `! queue-study-a:2  57-refine  claude`. No card `#57` is open on the board, so no
card badge exists for it; only `A` names it. Finding costs 1 typed character and 0 taps; the handoff
happens inside the Claude app (`emulated`, not counted). Touch-only alternative, observed: tap `Menu`, 8
wheel steps to reach `Agents (cenci)`, tap that row: 2 taps + 8 wheel steps, 0 typed. Emulated (2): open
the Claude app, find and open that session in its list. The need-input marker is the glyph `!` (and colour); there is no
text label such as `Waiting on you`.

Row 3 (terminal, reopen the correct #42). Observed: `A`, `j`, `enter` (3 typed characters, 0 taps; a tap on
the agents modal's second row changed nothing, and `task_name` is decoded by
`internal/cenciwatch/snapshot.go` but never rendered anywhere in the app). The
agents list shows two rows that differ only in the tmux session label (`queue-study-a:1  42-refine` and
`queue-study-b:1  42-refine`); the text after `42-refine` is identical. The default cursor starts on row 1
(`enterAgentListScoped` sets `cursor: 0`; inferred from code), which is the first repository's window by the
snapshot's `task_name`, a field the screen never shows. A walk that follows only the screen and wants the
second repository's `#42` therefore cannot confirm that row 2 is the right one: counted as 1 wrong-session
selection by the rule above. That `1` is **inferred** from the rule, not observed: in the live walk `j`
selected the row that the snapshot's `task_name` marks as the second repository's, i.e. the intended one
(the tmux jump itself was not observed), but the screen alone could not confirm it.
The two `#42` windows in this snapshot are `running` (first repository) and `idle` (second repository); the
web fixtures give both `#42` rows `need-input`. The routes use different `#42` statuses by construction,
because the terminal route reaches the windows through the agents list, which lists every status. Under the
prototype's own rule (`KNOWN_NOT_QUEUED`) a `running` or `idle` row appears in neither list, so the
prototype would hide both of this snapshot's `#42` sessions; an `idle` session may be waiting at a prompt,
and a live version must decide how to treat `idle`/`running` sessions that are actually waiting. `enter` ended in `Error: sh: 1: tmux: not found` here (no tmux in this
environment). Switching the board to the other repository first, through the shipped config modal (`c`,
`tab`, `ctrl+u`, 27 typed characters, `enter`: 31 key presses, then `A`), left the agents list
byte-identical (observed): the join does not depend on the repository. That variant is not counted in the
table because it does not change the outcome.
Emulated (2): open the Claude app, pick the right one of two sessions named `42-refine`.

Row 4 (web, select an unrefined story). Observed by DOM stepping: tap `Refine` on the first `New` row
(`beta-org/queue-beta#70`), the sheet opens, tap `Confirm`: 2 taps. The live version would hand over to the
Claude app; the prototype stops at the confirmation. Emulated (1): the Claude app opens at the returned
destination.

Row 5 (web, find a question). Observed by DOM stepping: the first `Needs your input` row
(`alpha-org/queue-alpha#42`) is labelled `Waiting on you` with 0 taps to find it; the 2 counted taps
(`Resume`, `Confirm`) are the handoff, counted because the confirmation sheet is on the web surface. The
terminal route's handoff is inside the Claude app (`emulated`, not counted), so compare finding (0 taps
against 1 typed character), not the tap totals. App switches: 1 to return to the browser, 1 into the Claude
app. Emulated (1): the question open in the Claude app.

Row 6 (web, reopen the correct #42). Observed by DOM stepping: tapping `Resume` on
`beta-org/queue-beta#42` opens a sheet reading `Resume beta-org/queue-beta#42?` and
`Destination: verified native destination`; the other repository's name never appears. 2 taps, 0 wrong
selections. The `0` is conditional: it holds only because the fixtures assume cenci#1646 ships a
repo-qualified identity (unimplemented today, see sections 3 to 5). With today's number-only join the row
would also be `select named session` and show 1 wrong-session selection, like row 3. Emulated (1).

## 3. Data sources

Sources: the GitHub board gives the column label. cenci-watch gives, per window, `status`
(`idle`, `running`, `done`, `stopped`, `need-input`, `failed`, from `internal/cenciwatch/snapshot.go`), and
per snapshot `dispatch.daemon_running` and `timestamp`.

| State | GitHub board signal (column label) | cenci-watch signal (`status`; `dispatch.daemon_running`; snapshot `timestamp`) | List the row lands in | Action | Destination kind |
|---|---|---|---|---|---|
| Offline host | `Refined` (unchanged) | no snapshot arrives; last seen `need-input`; last seen `true`; last seen time is old | `Needs your input`, labelled `Host offline` | `Resume`, disabled | none |
| Finished story | any column (for example `In Review`) | `done`; `true`; fresh | none | none | none |
| Stale status | `Refined` | `need-input`; `false`, or `timestamp` older than 30 minutes (prototype rule) | `Needs your input`, labelled `Status unknown` | `Resume` | `select named session` |
| Run awaiting input | `Refined` | `need-input`; `true`; fresh | `Needs your input`, labelled `Waiting on you` | `Resume` | `verified native destination` (conditional) |
| No session | `New` | no window whose name joins the number; `true`; fresh | `New` | `Refine` | `verified native destination` (conditional, fresh launch) |

Conditional means: only if cenci#1646 ships a repo-qualified run identity and returns a native URL (or at
least a confirmed in-app name) for the exact run, and Lazyboards or the runner consumes it. Today no
Refine start exists in Lazyboards and the join is number-only (section 4). If the documented Claude
interface does not return a URL, the same cells become `select named session`.

Statuses `idle`, `running`, `stopped` and `failed` appear in neither prototype list (`KNOWN_NOT_QUEUED` in
`index.html`). That hides a `failed` refinement entirely; a live version needs an explicit decision for
it. Another gap: the prototype checks host liveness only for rows that have a window, so a `New` row on an
offline host would show an enabled `Refine`; a live runner must refuse a start while its host is offline.

More known gaps in the prototype's rules (limitations of the fixtures, not claims about a live version):

- A story last seen `running` or `idle` on an offline host, with a stopped watcher or in a stale snapshot is
  dropped by the `KNOWN_NOT_QUEUED` check before the offline/stale labels apply, so it appears in neither
  list instead of showing `Host offline` or `Status unknown`.
- `idle` and `running` rows that are really waiting at a prompt are hidden too. The terminal route's
  snapshot gives its two `#42` windows `running` and `idle` while the web fixtures give both `#42` rows
  `need-input`; the routes differ on purpose, and the prototype would hide the terminal snapshot's `#42`
  sessions (see row 3).
- A `need-input` row with no `dispatch` block is treated as a healthy running daemon: the prototype reads
  `daemonRunning` from the fixture, and a missing value is not `false`.

### What the real binary showed for each state (observed, `44x40`)

- **Offline host.** With no cenci socket the status row has no agent counts, and `A` reads
  `Waiting for cenci-watch daemon...`. The board cannot tell "host offline" from "daemon not running".
- **Finished story.** A `done` window on a card shows `claude ✓` under the card and `✓1` in the status
  row. Nothing hides it.
- **Stale status.** The `⟳ dispatch` text is the same with `daemon_running` true or false. Only the colour
  differs: the raw bytes carry `38;5;75` when running and `38;5;203` when not (`formatDispatchSegment`,
  `statusbar.go`). In grayscale the two are indistinguishable. A snapshot with `timestamp` set to 2020 left
  the board unchanged: the card badge and counts looked the same as with a fresh one.
  **The old-`timestamp` stale rule is prototype-only.** No production Go code reads `StateSnapshot.Timestamp`
  (a search of every non-test `.go` file finds no `.Timestamp` read; only `statusbar.go` and `view.go` read
  `DispatchState.DaemonRunning`). The board must not be described as detecting stale status from
  `timestamp`; the terminal route shows a stopped daemon only through the colour of that one segment.
- **Run awaiting input.** A `need-input` window joined to a card on the board shows `claude !` under the
  card and `!1` in the status row. A `need-input` window whose number matches no card on the board shows
  only the `!1` count and its agents-list row.
- **No session.** `g a` on a card with no window shows the timed message `No agent windows for #1568`.

## 4. The number-only window join

The terminal board joins a card to a window by ticket number alone, never by repository.

- `agentStatusForNumber(number)` in `model.go` returns the first window named exactly `<number>` or starting
  with `<number>-`; when several match, a `running` or `need-input` window wins over any other, otherwise the
  first in snapshot order. It returns one window, so a card badge cannot carry a repository.
- `ticketNumberFromWindowName` in `model.go` parses the number back out of a window name (the whole name or
  the segment before the first `-`). `agentListEntries` and `cardAgentWindows` use the same rule, so the
  badge, the agents modal and the jump never disagree about the number, and none of them can tell two
  repositories apart.
- `sessionScopedWindows` returns every window outside tmux; inside tmux it returns only the board's own tmux
  session (inferred from code; not observed, no tmux here). A run in another tmux session is then not listed
  at all.
- `handleAgentJumpKey` in `mode_handlers.go`: zero windows reports so, exactly one window switches tmux
  directly with no confirmation of which repository it belongs to, two or more open the agents modal scoped
  to the card (`enterAgentListForCard`). Inferred from code for the `#42` case (no open `#42` card exists to
  press `g a` on); the unscoped agents modal was observed.
- `WindowState` (`snapshot.go`) has `session`, `window_index`, `window_name`, `task_name`, `status`, `agent`
  and `manually_named`. There is no repository field, so the board has nothing to qualify the join with.

**What the join allows in the two-`#42` case: `select named session`, never `verified native destination`.**
With the snapshot that holds two `42-refine` windows, the modal (observed) lists both and the user picks by
tmux session label; `task_name` is not shown. Even a single `42-refine` window from the other repository
would badge and jump from this repository's `#42` card with no warning (inferred from the join rule).
`verified native destination` needs a repo-qualified identity that the current wire contract does not carry.

## 5. The cenci#1646 contract

Read on **2026-12-08** with `gh issue view 1646 --repo matteobortolazzo/cenci`
(<https://github.com/matteobortolazzo/cenci/issues/1646>). State: **OPEN**, blocked by cenci#1645,
blocking cenci#1647. Its acceptance criteria are a contract that is not implemented yet; nothing in this
study is shipped behavior because of it.

What the criteria say, in this study's terms:

- Runs are identified by repository identity, issue number, workflow and owning host/run, and the result
  tells a board whether the launch is fresh, active, still starting, finished or indeterminate. A different
  repository's same issue number is an independent run.
- Simultaneous requests for the same ticket on the same host are serialized; a repeat while a run is active
  returns the original session identity and reopening instructions (the existing run, never a second one).
- When a documented Claude interface provides it, the native URL for the exact run is returned privately to
  the caller; otherwise only the in-app name or local terminal handle is reported. A URL is never guessed
  from a local session id and the latest conversation is never selected.
- A lost connection keeps active and unknown distinct, and a confirmed exit releases the record before any
  new launch.

Effect on this study: the prototype's two `#42` rows are marked `verified native destination` because that
contract names a repository-qualified identity. Rows without a verified run use `select named session`.
Both are conditional on cenci#1646 shipping and on Lazyboards (or a runner) consuming it, which the
number-only join in section 4 does not do today.

## 6. Live version sketch

Written whatever the recommendation. Nothing here ships in this PR: no service, endpoint or tunnel is added.

**Reaching only its own runner.** The page is served by the runner itself (the host that holds the
repository checkouts and the cenci-watch socket), not by a shared service. A phone is paired to one runner
out of band, for example by a code shown on that host's terminal. The pairing yields a credential scoped to
that runner and revocable from it, stored on the phone. The runner accepts only credentials it issued;
there is no account that spans runners, so a phone paired to runner A cannot name or reach runner B.
Transport is encrypted and the runner is not exposed beyond the link the user already uses to reach it.

**Limiting a request.** The request carries exactly three fields: `owner/name`, issue number, and an
operation that is either `start` or `reopen`. The runner rejects anything else with no side effect: no
command text, path, session id or shell string is accepted from the phone. It checks that the repository is
on the runner's authorized list, that the issue number is one it currently lists for that repository, and
that the operation is allowed for the ticket's current state; the runner re-reads eligibility itself and
never trusts the phone's view. It resolves the run by repository identity plus issue number (the cenci#1646
contract), never by the bare number.

**A repeated tap.** Requests are serialized per repository, issue and host. A second tap on the same row
while a run is active returns the existing run's identity and reopening instructions, never a second run.
The prototype mirrors this: a repeat `Resume` reopens the same confirmation and the `Requested` list keeps one
entry per `owner/name#n` (observed by DOM stepping). A confirmed exit releases the record before a new start.

**What stays local.** Configured shell actions (`type: shell` inline actions in `.lazyboards.yml`), cleanup
commands, local terminal handles and private session URLs stay on the runner as local trusted data. The
phone never receives any of them. The response carries the state label, the destination
kind and a display name only.

**Browser surface.** Requirements for a later slice, none built here:

- Untrusted GitHub titles (and labels, repository names) reach the page only as text (`textContent`, as
  the prototype does), under a strict Content-Security-Policy that forbids inline script from data and any
  third-party origin.
- The request endpoint needs CSRF and origin checks, so a page on another origin cannot make the paired
  phone's browser send a `start` or `reopen`.
- The runner credential's storage location on the phone (and how it is kept out of URLs and logs) and its
  expiry must be specified before pairing ships.
- The local-shell trust gate (`internal/config/trust_strip.go`) covers local-origin `type: shell` keymap
  bindings and `cleanup:` commands in an untrusted `.lazyboards.yml`; it does not cover every inline action
  (for example `type: url` bindings are never stripped), so the runner must not treat "passed the trust gate"
  as "safe to run for a phone request". The request carries no command text at all (above).

**Open question for the founder.** Section 5's contract returns the native URL privately to *its caller*,
while this section keeps private session URLs off the phone. For the phone, `verified native destination`
therefore means the runner verified that the run belongs to that repository and issue, and the phone gets
an in-app session name that includes both. How the Claude app opens that exact session without a URL is not
settled by cenci#1646 and was not tested here.

## 7. Decision

**Recommended: defer**

Basis (row numbers refer to the walkthrough table in section 2):

- Rows 1 and 4: the terminal route selects an unrefined story in 1 tap (the card); the web prototype counts
  2 taps (`Refine`, then `Confirm`, the handoff on the web surface, whereas the terminal route's handoff is
  inside the Claude app, `emulated`, not counted). Neither starts a refinement today.
- Rows 2 and 5: finding the story awaiting an answer costs 1 typed character (`A`) on the terminal route
  and 0 taps on the web route (the first `Needs your input` row); the web route then counts 2 taps for the
  handoff, the terminal route hands off inside the Claude app (`emulated`, not counted). Both have 2 app
  switches. Finding is cheap on both, so the routes are about equal here.
- Rows 3 and 6: the only difference is wrong-session selections, 1 against 0, and it is **inferred** (rule
  and code reading), not measured. It holds only while the web destination is `verified native
  destination`, which assumes cenci#1646 ships a repo-qualified identity; that issue is OPEN and
  unimplemented, and Lazyboards or a runner would also have to consume it. Under today's number-only join
  (section 4) row 6 would also show 1 wrong-session selection and both routes would end at `select named
  session`.
- Rows 1 to 3 vs 4 to 6, column "terminal required": `yes` against `no`. This is the one durable advantage
  of the web route. It matters only if the founder does not already carry a terminal on the phone; the
  ticket's premise is that the compact board is already in use.
- The web route also adds a runner-side service with phone authentication (section 6). The gain shown here
  does not cover that cost today.

All six rows come from an emulated walk with fixtures and a fake daemon: no Claude app, no physical phone,
no browser. They are evidence for a defer, not proof of the web route's real-phone behavior.

What would change the recommendation: cenci#1646 shipping with a repo-qualified identity that Lazyboards can
consume (a smaller alternative is to show the repository in the agents row and in the card badge on the
compact board first), or the founder's physical-phone review finding the terminal route unusable.

Final decision (founder, physical phone): pending — founder to record during PR review

## 8. Live slices

None listed. The recommendation is `defer`, and a slice list is only written when the founder's final
decision above is `ship`. If it becomes `ship`, each slice must stay at or below about 300 changed lines and
cover only story selection and reopening the native interview.

## 9. How to reproduce

Prototype (no server, no network): open `docs/mobile-queue-prototype/index.html` from `file://`. Add the hash
`#empty` (`index.html#empty`) to show both empty-list placeholders (`Nothing needs you right now`,
`No new stories`). Any other hash shows the line `Unknown scenario "<hash>", showing default` above the
lists, and a missing `fixtures.js`, a malformed scenario or a throwing row shows `Queue data failed to load` (the cause goes to the browser console) instead of empty lists. Checks used here: `node --check docs/mobile-queue-prototype/fixtures.js` and a node DOM
stepping of the page script.

Terminal route, from the repository root:

1. Build outside the tree: `go build -o <scratch>/lazyboards .` (set `GOPATH`, `GOCACHE` and `GOMODCACHE`
   to a writable temp directory).
2. Make a private runtime directory: `XDG_RUNTIME_DIR=$(mktemp -d)` (mode 0700).
3. Serve the study snapshot:
   `DEMO_CENCI_SNAPSHOT=$PWD/docs/mobile-queue-prototype/cenci-snapshot.json python3 docs/demo-cenci-fake.py`
   with that `XDG_RUNTIME_DIR`. With `DEMO_CENCI_SNAPSHOT` unset the built-in demo snapshot is served as
   before; an unreadable file (an empty path included) exits non-zero with one stderr line. The fake
   validates only the top-level shape (an object whose `windows`, if present, is a list), not each
   window, `dispatch` or `summary` field, so a field-level typo in a custom snapshot is not diagnosed.
4. Start the board with `CENCI_SOCKET_DIR=$XDG_RUNTIME_DIR/cenci` (absolute: the board's socket search does
   not probe `$XDG_RUNTIME_DIR` itself), a throwaway `HOME`, and a temporary working directory whose
   `.lazyboards.yml` holds only `provider: github`, `repo: owner/name` and `update_check: false`, so no
   trust prompt appears. The GitHub token comes from the environment (`GITHUB_TOKEN`) or `gh auth token`;
   it is never written down.
5. At 44 columns by 40 rows: tap the first card; press `A`; press `A`, `j`, `enter`; tap `Menu` and wheel
   down to `Agents`.

The pty driver used for the counts is a throwaway Python script (stdlib `pty`, a minimal terminal parser,
window size set with `TIOCSWINSZ`, SGR mouse sequences for taps). It is not committed. The board asks the
terminal for its background colour (`OSC 11`) and cursor position (`CSI 6n`) at start and waits for the
answers, so a driver must reply to both. A repository switch uses `c`, `tab` (focus the repo field),
`ctrl+u`, the typed name and `enter`.

Fixture hosts are placeholders under `example.invalid`; no real session URL, host name or token appears in
the study or the prototype.
