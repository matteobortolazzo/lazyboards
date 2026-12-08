#!/usr/bin/env python3
"""Fake cenci broadcast socket for the README GIF recording.

Serves scripted StateSnapshot NDJSON lines (the daemon's public wire format,
see internal/cenciwatch/snapshot.go) on
$XDG_RUNTIME_DIR/cenci/cenci.sock, so the demo board shows live
agent badges, status-bar counts, and the dispatch segment without running
real agents. Started by demo.tape's hidden setup inside a throwaway
XDG_RUNTIME_DIR; it dies with the recording shell.

Window names join demo-repo cards by ticket-number prefix: keep them in sync
with the issues seeded by demo-repo-seed.sh (#7/#8 Implementing, #4 Refined).

Optional override: set DEMO_CENCI_SNAPSHOT to the absolute path of a JSON file
holding one StateSnapshot to serve that snapshot instead of the built-in one
(for example mobile-queue-prototype/cenci-snapshot.json). With it unset the
built-in snapshot is served byte-for-byte as before. A missing file, invalid
JSON, JSON that is not an object, or a non-list "windows" prints one line to
stderr and exits non-zero before the runtime directory is created and before any
existing socket is removed or bound.

The board's socket search no longer probes $XDG_RUNTIME_DIR itself, so point it
at the directory this script binds:
  CENCI_SOCKET_DIR=$XDG_RUNTIME_DIR/cenci
"""
import json
import os
import socket
import sys
import threading
import time

def window(name, status, task):
    return {
        "session": "demo",
        "window_index": "1",
        "window_name": name,
        "task_name": task,
        "status": status,
        "agent": "claude",
        "manually_named": True,
    }


snapshot = {
    "timestamp": "2026-01-01T00:00:00Z",
    "windows": [
        window("7-implement", "running", "Implement conflict resolution UI"),
        window("8-implement", "need-input", "Fix flaky auth middleware test"),
        window("4-design", "done", "Design nested tags"),
    ],
    "summary": {
        "total": 3,
        "idle": 0,
        "running": 1,
        "done": 1,
        "stopped": 0,
        "need_input": 1,
        "failed": 0,
    },
    "dispatch": {
        "enabled": True,
        "daemon_running": True,
        "interval": "5m",
        "pass_running": False,
        "last_run_at": "2026-01-01T00:00:00Z",
        "last_dispatched": 2,
        "last_skipped": 1,
    },
}
override_path = os.environ.get("DEMO_CENCI_SNAPSHOT")
if override_path is not None:
    try:
        with open(override_path) as f:
            snapshot = json.load(f)
    except (OSError, ValueError) as err:
        sys.exit("demo-cenci-fake: cannot load DEMO_CENCI_SNAPSHOT: %s" % err)
    if not isinstance(snapshot, dict) or not isinstance(snapshot.get("windows", []), list):
        sys.exit(
            "demo-cenci-fake: DEMO_CENCI_SNAPSHOT must hold one JSON object "
            "whose windows (if present) is a list"
        )
line = (json.dumps(snapshot) + "\n").encode()

# Only touch the runtime directory and any existing socket once the snapshot
# is known good, so a bad override leaves no side effects behind.
sock_dir = os.path.join(os.environ["XDG_RUNTIME_DIR"], "cenci")
os.makedirs(sock_dir, mode=0o700, exist_ok=True)
sock_path = os.path.join(sock_dir, "cenci.sock")
if os.path.exists(sock_path):
    os.unlink(sock_path)


def serve(conn):
    try:
        while True:
            conn.sendall(line)
            time.sleep(1)
    except OSError:
        pass
    finally:
        conn.close()


srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
srv.bind(sock_path)
os.chmod(sock_path, 0o600)
srv.listen(4)
while True:
    conn, _ = srv.accept()
    threading.Thread(target=serve, args=(conn,), daemon=True).start()
