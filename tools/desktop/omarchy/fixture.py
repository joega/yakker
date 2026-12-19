#!/usr/bin/env python3
"""Deterministic Quickshell peer for smoke.sh. Reject unsolicited configuration."""
import json
from pathlib import Path
import sys

assert sys.argv[1:] == ["-quickshell"]
stations = json.loads(Path(__file__).with_name("stations.json").read_text())
state = dict(stations=stations, station=stations[0], volume=42, muted=False, favorites=["wbz-fm"],
             clipSource=73, quickSerial=0, state="paused", paused=True, wanted=True, bufferExpired=True, activeBufferMinutes=30, bufferMinutes=30, dvr=True, bufferEnd=90, position=90,
             recordingNotifications=True, recordingStartNotifications=False,
             recordings=dict(activeCount=1, available=True, revision=3, clipVersion="first", settings={}, recordings=[],
                             clips=[dict(id="clip-1", title="Old title", stationName="Radio", playable=True,
                                         createdAt="2026-10-10T16:04:00Z", durationSeconds=12)], schedules=[]))
library = state["recordings"]
expected = ["status", "replay", "replay", "replay", "markLive", "quickSave", "jumpLive", "jumpLive", "removeLive", "editClip", "configure", "play", "volume", "volume", "skip", "favorite", "recordingNotifications",
            "recordingStartNotifications", "openDesktop"]
for line in sys.stdin:
    command = json.loads(line)
    action = command["action"]
    if action == "quit":
        break
    assert expected and action == expected.pop(0), command
    state["serial"] = command["serial"]
    if action in ("replay", "quickSave", "markLive", "jumpLive", "removeLive"):
        assert command["source"] == 73
        if action == "replay":
            assert command["value"] == [10, 30, 60][command["serial"] - 2]
        elif action == "markLive":
            state["liveMarks"] = [{"id": 5, "position": 77}]
        elif action == "quickSave":
            state.update(quickSerial=2, quickMessage="Saved to Clips")
        elif action == "jumpLive":
            assert command["value"] == (0 if command["serial"] == 7 else 5)
        elif action == "removeLive":
            assert command["value"] == 5
            state["liveMarks"] = []
    elif action == "editClip":
        assert command["revision"] == 3 and command["id"] == "clip-1" and command["token"] == "first"
        assert command["clip"]["title"] == "New title"
        library["clips"][0]["title"] = "New title"
        library["clipVersion"] = "second"
        state.update(recordings=library, recordingMutationSerial=command["serial"], recordingMutationOK=True)
    elif action == "configure":
        assert command["bufferMinutes"] == 5
        state.update(bufferMinutes=5, paused=False, state="retrying", error="Unsupported audio · try MP3 or AAC")
    elif action == "play":
        state.update(state="playing", error="", bufferExpired=False)
    elif action == "volume":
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
