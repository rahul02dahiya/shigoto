#!/usr/bin/python3
"""A deterministic protocol example. No actual AI or network requests."""
import json
import pathlib
import sys
from datetime import datetime, timezone

request = json.load(sys.stdin)
seq = 0


def emit(kind, payload):
    global seq
    seq += 1
    print(json.dumps({
        "v": 1, "runId": request["runId"], "seq": seq, "type": kind,
        "ts": datetime.now(timezone.utc).isoformat(), "payload": payload,
    }), flush=True)


emit("started", {})
if request.get("modeId") == "code" and "write_workspace" in request.get("allowedTools", []):
    pathlib.Path("shigoto-offline-fixture.txt").write_text(
        "Deterministic fixture only; no model invoked.\n", encoding="utf-8")
    emit("log", {"text": "Wrote a fixture file in the retained worktree."})
else:
    emit("log", {"text": "Read-only fixture; no files changed."})
emit("completed", {"fixture": True, "tests": "not_run"})
