# Engine and desktop code quality

[Phase 8A summary and priorities](phase-8a.md)

The standalone Go engine, listener and Gio owner/window split do not ship in the stable 1.11.3 archives. The highest risks in Beta 2 (`c802cf9`) are at the boundaries between audio playback, persistent progress and recorder ownership. Linux probes reproduced the first three findings. The last two are source findings. No real sound device, desktop session, station or login service was used for the reproductions.

## High · Deleted parts can block all subsequent playback changes

`tools/go-player/listen.go:97–101,113–121,225–233` and `internal/recording/manager.go:413–455`. Completion writes are retried in order. A permanent “recording not found” leaves the ID at the front of the queue. Even Stop retains that entry. Every subsequent queue change first retries it and returns before loading the new recording. Tuning live also calls Stop and propagates its error.

A plausible trigger is deleting part A after playback crosses into B but before the next checkpoint. The desktop only guards the current part (`tools/desktop/recording_details.go:133–135`), while the deck holds undrained completion events. **TestAuditCompletion** seeds the resulting queue and simulates a missing ID. After checkpoint and Stop, a fresh change failed with `recording not found, queued [deleted exists]`. The test proves the persistent failure state, not the timing of a real deletion.

Distinguish permanent removal from transient failures, using a typed backend result or a successful snapshot to confirm absence. Retire only the missing ID and preserve ordering for surviving parts. Add a multipart test that deletes A before draining, verifies B is checkpointed and then tunes live. Keep the existing transient retry test.

## High · Deleting the playing station can relabel its stream

`tools/desktop/settings.go:198–209`, `bridge.go:150–160` and `transport.go:47–59`. In a split window the owner accepts the new catalog and selects the fallback station before the child checks whether to stop playback. Applying the returned index has already replaced the child's current station. The stop condition is false and the old player remains active. The displayed station and recording target can now differ from the audio being heard.

**TestAuditDeleteTuned** uses the actual owner/GUI pipe protocol, a temporary catalog and an in-memory engine standing in for an active stream. After deleting the selected custom station and querying state, the result was `still playing after removal, now labelled builtin`. It checks retained engine state, not audible samples. The shared split-window code also builds for macOS and Windows. Only Linux was exercised.

Have the owner reconcile the previous live station ID and URL against the accepted catalog and stop the removed or replaced source before publishing the new state. Test deletion of the current and a preceding station, URL edits and unrelated saved playback.

## Medium · Failed initial progress write leaves a half-started deck

`tools/go-player/listen.go:204–233`, `engine/deck.go:55–73` and `tools/desktop/session.go:292–299`. A successful load installs the new queue and starts read-ahead. The subsequent forced checkpoint can fail, causing the session to skip audio startup. The resulting nonempty playhead takes precedence over the normal start path in Toggle. A long queue can also retain an open file and a worker blocked on its 50-block channel until replacement or Stop.

**TestAuditFailedStart** uses a real temporary Opus file and a backend that allows lookup but fails the progress write. It observed `play returned write failed, head "one", active false`. Keep the deck and output transition consistent. Either treat the checkpoint as a retryable warning and start output, or roll back the prepared queue. Exercise both an idle session and replacement of running audio.

## Medium · Multipart read-ahead can race recorder handoff

`tools/go-player/listen.go:195–209` creates path closures that dereference the mutable listener backend. `tools/go-player/engine/deck.go:65,92–110` executes later closures on the queue goroutine. Linux login-recorder handoff replaces that interface in `tools/desktop/service_ui.go:53–65` without joining or synchronizing with that reader. The desktop UI lock does not cover read-ahead. This is a source-level race finding, without a race-detector reproduction.

Use a synchronized backend accessor with an explicit handoff lifetime, or rebuild the queue at the heard position on ownership change. A simple capture of the old interface can still direct a later part to a closed manager. Extend TestLoginOwnership with a multipart queue under `-race` and gate the second path lookup across both handoff directions.

## Medium · Superseded widget previews keep decoding

`tools/desktop/widget_library_linux.go:267–272,342–376`, `tools/desktop/cuts.go:46–59` and `tools/go-player/engine/frozen.go:146–156`. Linux widget preview requests increment a serial so stale results are discarded, but every accepted request starts a worker using the panel context. Stop invalidates the serial without canceling the work. A 120-second stereo selection alone requires 23,040,000 bytes of decoded PCM at 48 kHz. Multiple outstanding previews can overlap, and shutdown waits for the workers. This is a calculated allocation per full preview, not a measured peak.

Cancel superseded previews and bound concurrent decoding. Keep explicit exports independent. Stress-test repeated preview, edge adjustment, stop and shutdown with a delayed reader, asserting a bounded worker count and no stale audio.

## Verification and maintenance

The staged Linux desktop passed TestDelayedRefresh, TestStationPreferences, TestTemporaryReplay and TestLinuxGUITransport. All three added audit tests failed as described. The engine selection passed 12 top-level tests covering deck transitions and replacement, disk wrap and recovery, concurrent playback/export, deferred encoding and capture bounds. TestDiskFullRingSoak and TestDiskStation skipped because the opt-in soak and station input were absent.

The [reproduction guide](../../tools/desktop/audit/) includes these tests, the library and settings probes, and a runner for a fresh Linux desktop build. All seven should pass once the defects are fixed.

The desktop build copies selected package-main adapters from the player module (`tools/desktop/build.sh:8–13`). A root-module test run alone misses these paths. Keep independent engine and staged Gio checks, including failure injection at the interface between listener and session. Moving the shared listener and progress logic into an importable package would let both clients exercise the same interface without maintaining a source-copy list.
