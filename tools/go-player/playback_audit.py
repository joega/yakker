"""End-to-end checks using the disposable recording_audit recovery library."""
import json
from pathlib import Path
import subprocess
import time

from audit import validate_clip


def exercise(args, env, root, ctl, stop, start, url):
    def run(*actions, station=None, expect_error=None):
        command = [*args, "-null", *([station] if station else ["-library"])]
        with subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                              stderr=subprocess.PIPE, text=True, env=env, cwd=root) as proc:
            try:
                for action in actions:
                    if isinstance(action, str):
                        print(action, file=proc.stdin, flush=True)
                    else:
                        time.sleep(action)
                out, err = proc.communicate("quit\n", timeout=10)
            finally:
                if proc.poll() is None:
                    proc.kill()
        print(out, err, file=transcript, flush=True)
        assert proc.returncode == 0, (out, err)
        if expect_error:
            assert expect_error in err, (out, err)
        else:
            assert not [line for line in err.splitlines() if not line.startswith("Audio output")], err
        return [json.loads(line) for line in out.splitlines() if line.startswith(("{", "["))]

    def recovered():
        return sorted((r for r in ctl("recordings") if r["label"] == "Recovery"),
                      key=lambda r: r["startedAt"])

    with (root / "listening.log").open("w") as transcript:
        parts = recovered()
        assert len(parts) == 4
        first, second, crash, last = parts
        show = first["showId"]
        weekly = next(r for r in ctl("recordings") if r["label"] == "Weekly")
        rid = weekly["id"]
        shows, = run("shows recovery")
        assert len(shows) == 1 and shows[0]["playable"] == 4
        ordered, = run("parts " + show)
        assert [r["id"] for r in ordered] == [r["id"] for r in parts]
        marks, status = run(f"play {rid}", "pause", "seek 2.125", "speed 1.5",
                            "bookmark Opening argument", "status")
        assert status["paused"] and status["position"] == 2.125
        mark = marks[0]
        assert mark["name"] == "Opening argument" and mark["position"] == 2.125
        stop()
        # The library can open offline without the service or a live station.
        status, marks = run(f"play {rid}", "pause", "status", "bookmarks")
        assert abs(status["position"] - 2.125) < .15 and marks[0] == mark, (status, marks)
        start()
        status, = run("jump " + mark["id"], "pause", "status")
        assert abs(status["position"] - 2.125) < .15
        print("PASS offline resume and bookmark across recorder and client restart", flush=True)

        path = root / "Saved quote.opus"
        status, clips = run(f"play {rid}", "pause", "speed 2", "volume 0", "mute",
                            "preview-clip 0.25 1.75", 0.3, "stop-preview", "status",
                            f"extract 0.25 1.75 {path}", "clips")
        assert abs(status["position"] - 2.125) < .3 and status["paused"]
        assert validate_clip(path, 72000) > 0
        clip = clips[0]
        assert clip["sourceRecordingId"] == rid and clip["sourceStart"] == .25
        assert clip["durationSeconds"] == 1.5 and clip["playable"]
        before = path.read_bytes()
        run(f"play {rid}", f"extract 0.25 1.75 {path}", expect_error="file exists")
        assert before == path.read_bytes()
        run(f"play {rid}", "extract 0 0.49 invalid.opus", expect_error="0.5 to 120")
        assert not (root / "invalid.opus").exists()
        status, source = run("play-clip " + clip["id"], .45, "status",
                             "source " + clip["id"], "pause", "status")
        assert status["clip"] and .1 < status["position"] < 1
        assert source["id"] == rid and abs(source["position"] - .25) < .15
        child = root / "trimmed.opus"
        child_list, = run("play-clip " + clip["id"], "pause", f"extract .25 .75 {child}", "clips")
        subclip = next(c for c in child_list if c["title"] == "trimmed")
        assert subclip["sourceRecordingId"] == rid and subclip["sourceStart"] == .5
        assert validate_clip(child, 24000) > 0
        moved = child.rename(root / "relocated.opus")
        wrong = root / "wrong.opus"
        wrong.write_bytes(path.read_bytes())
        run(f'locate-clip {subclip["id"]} {wrong}', expect_error="match the saved clip")
        run(f'locate-clip {subclip["id"]} {moved}', "remove-clip " + subclip["id"])
        assert moved.is_file()
        previous = root / "last.opus"
        marks, = run(f"play {rid}", "pause", "seek 3", f"clip 2 {previous}",
                     "unmark " + mark["id"], "bookmarks")
        assert not marks and validate_clip(previous) > 0
        print("PASS source-time preview, exact exports, playback, source jump and removal", flush=True)

        status, = run(f"restart {show}", "speed 2", .85, "pause", "status")
        assert status["id"] == second["id"] and status["speed"] == 2, status
        rows = recovered()
        assert rows[0]["playbackCompleted"] and rows[0]["resumePosition"] == 0
        assert abs(rows[1]["resumePosition"] - status["position"]) < .001
        resumed, = run(f"play {show}", "pause", "status")
        assert resumed["id"] == second["id"] and abs(resumed["position"]-status["position"]) < .15
        # Remove a middle fixture temporarily to verify skip and show selection.
        audio = Path(second["folder"]) / second["filename"]
        hidden = audio.with_suffix(".hidden")
        audio.rename(hidden)
        try:
            head, = run(f"play {show}", "pause", "status")
            assert head["id"] == crash["id"] and head["position"] < .15
        finally:
            hidden.rename(audio)
        length = sum(row["durationSeconds"] for row in parts)
        done, = run(f"restart {show}", "speed 2", length/2 + .8, "status")
        assert done["id"] == last["id"] and done["completed"], done
        assert all(row["playbackCompleted"] for row in recovered())
        print("PASS four linked parts, missing middle part, crash audio, continuation and completion", flush=True)

        # Kill only the client after its periodic checkpoint, without quit.
        with subprocess.Popen([*args, "-null", "-library"], env=env, cwd=root,
                              stdin=subprocess.PIPE, stdout=transcript, stderr=transcript,
                              text=True) as client:
            try:
                print("restart " + rid, file=client.stdin, flush=True)
                deadline = time.monotonic()+7
                while time.monotonic() < deadline:
                    time.sleep(.2)
                    row = next(r for r in ctl("recordings") if r["id"] == rid)
                    if row["resumePosition"] > 4:
                        break
                assert 4 < row["resumePosition"] < 7, row
            finally:
                client.kill()
                client.wait()
        restored, = run(f"play {rid}", "pause", "status")
        assert abs(restored["position"]-row["resumePosition"]) < .15
        print("PASS periodic checkpoint after abrupt player exit", flush=True)

        run(f"play {rid}", "pause", "seek 1.25", "live", 0.5, "status", station=url)
        assert "behind live" in (root / "listening.log").read_text()
        print("PASS return to live", flush=True)
