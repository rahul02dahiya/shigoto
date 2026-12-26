#!/usr/bin/python3
"""Deterministic review demonstration for offline_fixture.py only."""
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
context = request.get("review", {})
expected = pathlib.Path("shigoto-offline-fixture.txt")
accepted = (
    request.get("modeId") == "review"
    and request.get("allowedTools") == ["read"]
    and bool(context.get("snapshotHash"))
    and expected.is_file()
    and expected.read_text(encoding="utf-8") == "Deterministic fixture only; no model invoked.\n"
)
emit("log", {"text": "Checked a deterministic fixture only; not an AI code review."})
emit("completed", {
    "reviewVerdict": "approve" if accepted else "changes_requested",
    "fixture": True,
})
