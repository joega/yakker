# Phase 8A · Yakker 1.11.3 and Desktop Beta 2

**Decision — proceed to a corrective Beta 3. Hold RC1.** The main listening and recording workflows have equivalents. The highest risks are changes made through two clients, restoring the wrong metadata, and errors that leave the player or preferences in a misleading state. All seven new regression probes failed on the merged build. The [Phase 8B follow-up](phase-8b.md) fixes all seven on the development branch. The published Beta 2 still has these defects.

| Review | What it covers |
|---|---|
| [Listening and desktop controls](phase-8a-listening.md) | Station management, formats, recovery, rewind, accessibility, settings, platform controls |
| [Recording and saved audio](phase-8a-library.md) | Schedules, simultaneous edits, storage, restore, bookmarks, clips and recorder lifetime |
| [Engine and desktop code quality](phase-8a-quality.md) | Playback state, background work, concurrency and failure handling |
| [Rerun the probes](../../tools/desktop/audit/) | Isolated tests with explicit pass conditions for Beta 3 |

## What was compared

- Stable means [v1.11.3](https://github.com/joega/yakker/tree/v1.11.3) at `959107e`, including the host that handles updates. Desktop means [v2.0.0-beta.2](https://github.com/joega/yakker/tree/v2.0.0-beta.2) at `c802cf9`. We compared both the staged Linux widget and the Gio player. A capability in the engine alone does not establish UI parity.
- [Merge 2b22328](https://github.com/joega/yakker/commit/2b22328) has the previous main and exact Beta 2 tag as parents. It retains the 30 incoming commits. Only the README conflicted. Both release pins and the 1.11.3 instructions came from main. The merged tree differs from Beta 2 only in documentation and pins.
- The [original parity review](../desktop-parity.md) describes Beta 1. Full view on first launch, saved view selection, station search and keyboard browsing, choosing another station to record, clip rename and a full Omarchy popup all made it into Beta 2. The unchanged catalog has 37 entries. Loading the list does not test station availability.

## What to fix first

| Order | Reproduced on merged Linux code | Acceptance condition |
|---|---|---|
| 1 | The Backups field can show B while confirmation restores the earlier preview of A. | Invalidate confirmation on file or snapshot changes. Show the reviewed source, warnings and counts. Require a new preview. |
| 2 | Saving a stale Gio draft recreates a schedule deleted in the widget. | Preserve the revision from when editing started. Reject missing targets and offer reload. Test edits in both directions, including storage and clips. |
| 3 | A favorite action replaces malformed desktop.json with defaults. | Protect every save after a failed read until explicit repair or reset. Preserve original bytes. |
| 4 | Removing a tuned custom station in the split GUI leaves the old engine active under a fallback station label. | Resolve the current ID and stream at the owner before publishing new state. Preserve playback for metadata-only edits. |
| 5 | An injected missing ID blocks the playback completion queue across Stop. | Retire confirmed missing entries, still retry temporary failures and allow playback changes. |
| 6 | An injected progress write failure leaves a loaded playhead without output. | Start with a recoverable warning or unwind the entire failed start. Verify the next Play works. |
| 7 | Local recording sleep protection resets when the recorder reopens. | Retain the user choice across engine restart, including the difference between local and login recorder. |

The first three deserve immediate attention because users can lose metadata or unknowingly restore a schedule. Until corrected, review a backup again after changing its path, avoid editing the same schedule from both clients, and preserve an unreadable preferences file before making further changes.

**Also review before Beta 3.** Serialize destructive library actions and backend handoff at the owner. Investigate the read-ahead race and prevent library data from reaching desktop logs. Handle Retry now during backoff, explain expired rewind, and cancel obsolete previews. These are source findings with proposed checks in the linked reports. The normal race suites did not demonstrate the suspected handoff race.

## Installation, updates and operational parity

| Area | 1.11.3 | Desktop Beta 2 and remaining work |
|---|---|---|
| Installation and dependencies | Stable Linux AMD64 and ARM64 widget archives. Uses external playback and media utilities. | Linux x86-64 AppImage with bundled engine, Windows x64 ZIP and two Mac ZIPs. No desktop ARM64 Linux release. Desktop still relies on OS audio and desktop services. Document supported custom stream formats. |
| Managed Omarchy | Original bar slot hosts the optional Desktop player. Middle-click opens stable updates. One-time welcome, daily opted-in checks and explicit confirmation. | Managed updates belong to the 1.11.3 host. Direct widget installation has a different rollback mechanism and middle-click seeks. Both target the same Desktop plugin directory. Prevent accidental cross-installs or explain recovery before replacing files. |
| Standalone updates | Stable checks and verified archive selection. Stable and beta preferences are independent. | Gio displays its version in Settings. Direct AppImage and ZIP users replace builds manually. Add an update link and channel information. Treat the separate Linux login recorder as an additional installed copy. |
| Command line and support | The original TUI, independent listen command, widget management and redacted report are separate workflows. | The [Go player CLI](../../tools/go-player/README.md) is a separate build. Desktop lacks a drop-in replacement for the old TUI and updater commands. Gio Support writes a local report. Decide which legacy commands remain supported and document them. |
| Data and rollback | Original data, schedules, plugin backups and service can remain active alongside Desktop. | Import is explicit and requires an empty target for library metadata. Audio may be shared. Imported schedules start paused. Rolling back the widget does not reconcile library edits. Warn before deleting shared audio or enabling duplicate schedules. |
| Windows and macOS | No original native targets. | Tray or menu bar provides background operation while the owner runs. Verify actual login, sleep, media keys, output switching and signing before general release. Windows is unsigned and Mac builds use ad hoc signatures without notarization. |

### Release engineering findings

1. **Before RC1, design the channel transition.** The [shipped beta parser](https://github.com/joega/yakker/blob/v1.11.3/internal/tool/beta.go#L21-L54) accepts only numbered 2.0.0 betas starting at Beta 2. RC and final tags fail validation. The [stable check](https://github.com/joega/yakker/blob/v1.11.3/internal/tool/update_state.go#L229-L256) compares GitHub Latest against a separate widget pin. If Desktop becomes Latest ahead of that pin, an up-to-date stable widget can remain in the publishing state. Rehearse Beta 2 → Beta 3 → RC → final, stable-only users and rollback with disposable release metadata before changing Latest.
2. **Keep the two build inputs explicit.** The root manifest on main is 1.11.0. The stable widget is built from the 1.11.3 tag and the Desktop version comes from [VERSION](../../tools/desktop/VERSION). The [stager](../../tools/desktop/omarchy/stage.py) applies a textual patch to root QML. It passed on main. As a compatibility experiment, staging directly from an export of 1.11.3 failed 11 hunks across BarWidget, Panel, RecordingsView and RadioService. This experiment does not affect the shipped install. Extract shared components or pin the base explicitly before synchronizing branches. Guard release builds against publishing the root manifest by mistake.
3. **Bound retained beta backups.** [Managed installs](https://github.com/joega/yakker/blob/v1.11.3/internal/tool/beta_install.go#L184-L226) reuse the original rollback receipt while creating another directory for each outgoing beta. The previous tree remains outside that receipt. Track ownership and provide tested retention and cleanup rules that preserve user changes and the active rollback target.
4. **Build the actual Linux deliverable in CI.** The root [Linux workflow](../../.github/workflows/ci.yml) builds legacy archives. [Native desktop CI](../../.github/workflows/desktop-native.yml) covers Windows and both Mac architectures. Add a Linux staged engine, Gio, AppImage and widget job, with captured diagnostic output and explicit endurance triggers. The root Go module does not include the nested player and desktop modules. The old experimental [bridge rehearsal](../../tools/desktop/omarchy/bridge/README.md) requires the 1.11.0 pin and cannot validate today's release channel.

## Verification

The merge commit passed [Linux checks](https://github.com/joega/yakker/actions/runs/50420221861) on Go 1.26 and 1.27, [full and compact native UI checks](https://github.com/joega/yakker/actions/runs/50420222051), and [Windows x64, Intel Mac and Apple Silicon builds and tests](https://github.com/joega/yakker/actions/runs/50420221835). Linux included legacy upgrade and rollback, recording recovery, and background capture across restarts. The later documentation and opt-in audit fixtures did not change shipping code or rerun CI.

- The shipped 1.11.3 AMD64 widget and public Beta 2 passed the opt-in check, manual confirmation, listening preference copy, bar switch, simulated playback hold and rollback in a disposable Quickshell session. The test used a temporary notification receiver and simulated shell eligibility responses.
- The root `make check`, staged engine build and race tests, staged Gio vet and race tests, and [platform checks](../../tools/desktop/check-platforms.sh) passed. Staging matters because the engine CLI embeds generated credits and station data. Cross-compilation checks alone do not exercise native devices.
- Both Omarchy staging tests passed. A fresh AppImage build passed extraction, direct install, rollback, reinstall and launcher checks. A private Quickshell smoke test loaded 37 stations through the real controller. The published AMD64 and ARM64 archives and Beta 2 AppImage matched the size and SHA-256 in both preserved pins using local release copies.
- The rebuilt AppImage was also 8,653,304 bytes but its digest differed. The extracted executable differed in 78 bytes, all in the GNU and Go build-ID sections. Other extracted file contents matched. Keep using the published checksum.
- The normal suites and the seven intentionally failing, opt-in probes cover different paths. Two probes inject backend errors. The station-removal probe observes owner state with an in-memory engine. The others use disposable files and real handlers. No test accessed a personal library.
- Physical audio, battery use, suspend/resume, accessibility tools, overnight endurance, all live stations, the reported workspace warning on the affected laptop and a public Beta 3 upgrade remain unverified in this phase.
