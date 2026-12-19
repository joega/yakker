# Phase 8B · Desktop regression fixes

All seven [Phase 8A probes](../../tools/desktop/audit/) failed on the merged Beta 2 baseline at `15c235d`. All seven pass on the Phase 8B branch with the original fixtures unchanged. These fixes ship in [Beta 3](beta-3.md). The published Beta 2 downloads still contain the audited behavior.

## Changes and regression coverage

| Failure | What protects the user | Ordinary suite coverage |
|---|---|---|
| Wrong backup restored | Confirmation is bound to the reviewed path or snapshot and the token returned by that same request. Review shows warnings and retained entries. Restore reloads storage settings. | TestBackupReviewSourceAndStorage, TestBackupReviewReplacedBeforeRefresh |
| Deleted schedule recreated | The editor checks the original target and revision at review. The recorder checks the revision again at commit. Reopen a conflicted draft. | TestLibraryDraftSchedule |
| Damaged settings overwritten | Failed reads disable writes from both clients. Repair or move `desktop.json` and restart to resume saving. | TestListeningInvalidFile, TestUnreadableOwnerPreferences |
| Live audio mislabeled | The owner stops a deleted stream, reconnects an edited URL and retains saved playback on catalog changes. | TestStationPlaybackEdits |
| Deleted part blocks playback | Discard only the exact missing-recording response for queued completions. Keep transient failures ordered for retry. | TestDeletedCompletion, TestCompletionRetry |
| Failed start leaves a loaded deck | Validate the initial progress write before replacing the queue or starting read-ahead. A failed replacement keeps the previous queue. | TestFailedInitialCheckpoint |
| Sleep protection lost on restart | Local and login recorders share a private preference. Persist each change before applying it. | TestLocalSleepPreference, TestLoginOwnership |

## Concurrent edits and background work

- Both transports check deletion and restore against the owner's playhead, serialized with playback and recorder replacement. Pipe input and output stay outside that lock. Multipart playback synchronizes backend replacement with lazy file lookups.
- Storage edits compare original values. Clip edits carry a separate version because renaming and relinking do not advance the schedule revision. Either client can reject a stale rename. An unrelated clip edit can also require reopening the editor.
- The widget runs one preview decoder at a time and keeps only the latest pending request. Stop clears pending work and cancels the active context. An already blocked source read must return before its replacement can begin. Explicit exports are independent.
- Desktop commands suppress CLI output. A subprocess test checks both streams for a private URL, bookmark and clip path.

**Upgrading an existing Linux installation.** Update the desktop widget and the login recorder together with the player. Use **Update recorder** in Settings if a previously installed service is still running. Older services lack the clip version and atomic preview response. Gio refuses those unverified edits or confirmations. An older widget must be refreshed to send a rename token. The stable 1.11.3 widget and its data remain separate.

## Verification

- Root formatting, vet, module verification and race tests passed. The separately staged player, engine and Gio suites passed vet and race tests. The seven original probes can be [rerun from the repository root](../../tools/desktop/audit/README.md).
- The isolated D-Bus run covered tray registration, portal requests and recorder ownership with a test systemctl. Focused desktop race tests passed 10 repetitions, player tests 15 and the blocked deletion versus owner replacement test 30.
- Local MP3 streams exercised disk rewind, export, library reopen, simultaneous once and weekly schedules, stream loss, owner restart and playback across recovered parts.
- All 70 top-level Linux Gio cases passed under the race detector across the private bus run and four fixture-dependent reruns. The hidden player rejected quit during capture and reopened 70.27 seconds of playable scheduled audio.
- The Linux x86-64 AppImage passed launcher installation and removal. In isolated Sway sessions, Quickshell passed fixture rename and real-owner smoke checks. A timed recording kept the same ID across a workspace change, shell restart and GUI close.
- Portable Linux tests and Windows and macOS amd64 and arm64 Go compilation and Gio dependency selection passed. This run did not verify native Windows or macOS GUI builds, physical suspend, real login startup or availability of the 37 public streams.
