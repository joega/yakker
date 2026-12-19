# Isolated upgrade acceptance

Run from a Git checkout with Go 1.26+, mpv, FFmpeg with libopus, and the pinned
v1.9.0, v1.9.4, and v1.10.0 source commits available.

```sh
make acceptance
```

The opt-in test is also available directly, with a new report path:

```sh
YAKKER_TEST_UPGRADE_ACCEPTANCE=1 \
YAKKER_UPGRADE_ACCEPTANCE_REPORT="$PWD/build/upgrade-acceptance.json" \
go test -race ./internal/tool -run '^TestUpgradeAcceptance$' -count=1 -v
```

Report files are created exclusively, so choose a new path for each run. Ordinary
`make check` compiles the harness but skips this slower acceptance test. CI uses
`fetch-depth: 0` and runs it on Go 1.27. The test uses the local Git history.

## What runs

- Build the legacy helper and controller from pinned v1.9.0 source commit
  `133211645a407b1cf8a1c11dc8b06d06445dc906` and v1.9.4 source commit
  `4a10ccb59e9313f77458d9683ef2e146e88cc521`.
- Snapshot the current working tree, including uncommitted files, into a clean
  temporary Git repository. Build both Linux archives and verify their pin and
  complete runtime inventories. These are synthetic fixture builds, not release
  artifacts to publish.
- Run the legacy updater against local HTTPS latest-release, pin, checksum and
  archive fixtures. Certificate verification stays enabled; a temporary test CA
  and loopback-only proxy are passed to child processes only. No production
  endpoint override or TLS bypass is added to Yakker.
- Restart actual old/new recording controllers through a private desktop adapter.
  Its new-version startup launches the real startup-maintenance command and
  retries while the old worker holds its lock. Retention must keep exactly the
  newest two of four backups, even with daily checks disabled.
- Simulate failed startup, require rollback to the exact original managed
  runtime, and verify that all four backups remain.
- Pause the real updater after atomic exchange and its activated journal, send
  SIGKILL to that fixture process, and relaunch the installed controller. Startup
  cleanup must leave the unfinished journal and all backups intact. The real
  `--automatic` startup check must request recovery with daily checks disabled;
  `--recover` must restore the exact original runtime and ready controller.
- Upgrade from v1.9.4 with a playable Opus recording. Compare the audio byte
  for byte, verify Library can still resolve it, and decode it after the upgrade.
- Start with the published v1.10.0 shell-owned recorder. Verify an active
  capture holds the update, then apply the update after stopping it.
- With the v1.10.0 background recorder, keep the same loopback capture running
  during a widget upgrade and during a rollback after simulated startup failure.
  Confirm the upgraded widget leaves the recorder refresh pending until idle,
  then restart the isolated service using the replacement executable.
- In both recording modes, save and decode a clip and save a named bookmark.
  Replay an interrupted activation through the recovery worker. Verify the
  restored v1.10.0 controller can still play the source recording, the audio
  and annotations survive byte for byte, and a fresh candidate loads them.
- Check preferences, recording metadata, custom stations and recording storage
  for changes, along with controller readiness, version, volume and mute state.
  Saved schedules and recording history are nonempty; scheduler cursor/revision
  bookkeeping may advance normally across restart, while user metadata must match.
- Kill real legacy workers during an incomplete HTTPS archive download and
  during staged-plugin validation. The original runtime and replacement journal
  must remain untouched; a subsequent actual update must complete and retain the
  newest two backups. Abruptly abandoned temporary staging is not deleted by this
  test's production worker; the isolated fixture is removed during test cleanup.
- Refuse a second worker while the first is downloading, then require the first
  worker to complete normally after the local server resumes.
- Seed the valid prepared-journal state before replacement and run the current
  compiled recovery helper against the legacy installation. It must recover
  without replacing the original runtime or pruning backups. An independently
  seeded malformed journal must be rejected and preserved byte-for-byte.

## Isolation and limits

Every runtime, install, backup, original-source marker, HOME and XDG directory is
inside a private temporary fixture. Desktop command names resolve to the test
executable's adapter, which rejects commands outside that fixture. No live
Omarchy IPC, shell restart, user configuration or audible playback is used.
Release traffic stays on loopback; normal Go dependency downloads may occur
during the build if modules are not cached. Fixtures and processes are cleaned
up after each run, including failure.

The adapter supplies desktop restart/IPC and manifest validation; it does not
validate QML rendering or the compositor. Run
`python3 tools/test-recordings-ui.py --output /tmp/yakker-native-qa` on an Omarchy
host for native controls, repeated update navigation and Escape handling after
Settings returns to Library or Schedules. Physical
suspend, power loss and physical ARM64 playback remain separate acceptance work.

## Managed 1.11.4 to 1.11.5

On Linux x86-64, put the published 1.11.4 amd64 archive, the two candidate
1.11.5 archives and checksums, and the pinned Desktop 2.0.0 and 2.1.0-beta.1
AppImages in `dist`. Run from the clean candidate commit.

```sh
YAKKER_WIDGET_COMMIT=$(git rev-parse HEAD) go test -race -count=1 -v ./internal/tool -run '^TestManagedWidgetUpgrade$'
```

The isolated shell starts the old controller, installs managed Desktop 2.0.0,
reports Desktop as GitHub Latest and offers the new host via the 1.x pin.
The old updater verifies and installs the new host. Its replacement checks
Stable, chooses Preview, installs the beta, verifies the original rollback
slot, switches back to Stable without a downgrade and restores the 1.x bar.
