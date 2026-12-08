// Fixture backlog for the phone queue prototype (index.html). A plain script, so
// it loads from file:// with no request and no module. All names are placeholders,
// all hosts sit under example.invalid, and nothing here is a real session URL.
//
// Row fields
//   repo, number, title    what the row shows (title is untrusted text)
//   status                 the cenci-watch window status for this story's window
//                          ("need-input", "done", ...) or "absent" for no window
//   host, hostOnline       where the run lives and whether that host answers
//   snapshotTimestamp      time of the last snapshot that carried this status
//   daemonRunning          dispatch.daemon_running at that snapshot
//   session                the window name (<number>-<slug>) to select by hand
//   destination            how the confirmation reaches the run:
//                            "verified native destination" or
//                            "select named session"
//
// Destination kinds follow the cenci start/reopen contract (cenci#1646, read
// 2026-12-08): runs are keyed by repository identity plus issue number, so a
// repo-qualified identity exists and the two #42 runs can each be reopened at a
// verified native destination. That issue is still open and lazyboards' own
// window join is number-only (model.go agentStatusForNumber), so rows without a
// verified run fall back to selecting a named session.
// Caveat: "verified native destination" assumes cenci#1646 ships a repo-qualified
// identity; that is unimplemented today, so every VERIFIED row is conditional.
(function () {
  var VERIFIED = "verified native destination";
  var NAMED = "select named session";

  var rows = [
    {
      repo: "alpha-org/queue-alpha", number: 42,
      title: "Export dialog loses the selected date range",
      status: "need-input", host: "runner-a.example.invalid", hostOnline: true,
      snapshotTimestamp: "2026-12-08T09:58:00Z", daemonRunning: true,
      session: "42-refine", destination: { kind: VERIFIED }
    },
    {
      repo: "beta-org/queue-beta", number: 42,
      title: "Retry policy ignores the configured back-off",
      status: "need-input", host: "runner-b.example.invalid", hostOnline: true,
      snapshotTimestamp: "2026-12-08T09:59:00Z", daemonRunning: true,
      session: "42-refine", destination: { kind: VERIFIED }
    },
    {
      repo: "alpha-org/queue-alpha", number: 57,
      title: "Offline sync wording is confusing",
      status: "need-input", host: "runner-a.example.invalid", hostOnline: true,
      snapshotTimestamp: "2026-12-08T07:50:00Z", daemonRunning: true,
      session: "57-refine", destination: { kind: NAMED, name: "57-refine" }
    },
    {
      repo: "beta-org/queue-beta", number: 58,
      title: "Cache invalidation after a settings change",
      status: "need-input", host: "runner-b.example.invalid", hostOnline: true,
      snapshotTimestamp: "2026-12-08T09:55:00Z", daemonRunning: false,
      session: "58-refine", destination: { kind: NAMED, name: "58-refine" }
    },
    {
      repo: "alpha-org/queue-alpha", number: 61,
      title: "Reminder emails are sent twice",
      status: "need-input", host: "runner-off.example.invalid", hostOnline: false,
      snapshotTimestamp: "2026-12-08T09:30:00Z", daemonRunning: true,
      session: "61-refine", destination: { kind: NAMED, name: "61-refine" }
    },
    {
      repo: "alpha-org/queue-alpha", number: 9,
      title: "Finished story that must not be listed",
      status: "done", host: "runner-a.example.invalid", hostOnline: true,
      snapshotTimestamp: "2026-12-08T09:50:00Z", daemonRunning: true,
      session: "9-refine", destination: { kind: VERIFIED }
    },
    {
      repo: "beta-org/queue-beta", number: 70,
      title: "Let people reorder the saved filters from the settings screen and keep the order after a restart, including when the list was edited on another device while this one was offline for several days",
      status: "absent", host: "runner-b.example.invalid", hostOnline: true,
      snapshotTimestamp: "2026-12-08T09:59:00Z", daemonRunning: true,
      session: "70-refine", destination: { kind: VERIFIED }
    },
    {
      repo: "alpha-org/queue-alpha", number: 71,
      title: "<script>alert(1)</script> Importer chokes on empty rows",
      status: "absent", host: "runner-a.example.invalid", hostOnline: true,
      snapshotTimestamp: "2026-12-08T09:59:00Z", daemonRunning: true,
      session: "71-refine", destination: { kind: VERIFIED }
    },
    {
      repo: "beta-org/queue-beta", number: 72,
      title: "Short title",
      status: "absent", host: "runner-b.example.invalid", hostOnline: true,
      snapshotTimestamp: "2026-12-08T09:59:00Z", daemonRunning: true,
      session: "72-refine", destination: { kind: VERIFIED }
    }
  ];

  window.QUEUE_SCENARIOS = {
    // Selected by location.hash: index.html (default) or index.html#empty.
    "default": { now: "2026-12-08T10:00:00Z", staleAfterMinutes: 30, rows: rows },
    "empty": { now: "2026-12-08T10:00:00Z", staleAfterMinutes: 30, rows: [] }
  };
})();
