#!/usr/bin/env python3
"""Deterministic Quickshell peer for smoke.sh. Reject unsolicited configuration."""
import json
from pathlib import Path
import sys

assert sys.argv[1:] == ["-quickshell"]
stations = json.loads(Path(__file__).with_name("stations.json").read_text())
state = dict(stations=stations, station=stations[0], volume=42, muted=False, favorites=["wbz-fm"],
             state="playing", wanted=True, bufferMinutes=30, dvr=True, bufferEnd=90, position=90,
             recordingNotifications=True, recordingStartNotifications=False,
             recordings=dict(activeCount=1, available=True, settings={}, recordings=[], clips=[], schedules=[]))
expected = ["status", "volume", "volume", "skip", "favorite", "recordingNotifications",
            "recordingStartNotifications", "openDesktop"]
for line in sys.stdin:
    command = json.loads(line)
    action = command["action"]
    if action == "quit":
        break
    assert expected and action == expected.pop(0), command
    state["serial"] = command["serial"]
    if action == "volume":
        state["volume"] = command["value"]
    elif action == "skip":
        assert command["value"] == -30
    elif action == "favorite":
        assert command["stationId"] == "wbz-fm" and not command["enabled"]
        state["favorites"] = []
    elif action.startswith("recording"):
        state[action] = command["enabled"]
    print(json.dumps(state), flush=True)
    state.pop("stations", None)
    state.pop("recordings", None)
