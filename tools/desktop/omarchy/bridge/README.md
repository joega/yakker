# Historical Phase 7 updater rehearsal

**This experiment predates the shipped updater.** Follow the [1.11.3 instructions](../../../../docs/releases/1.11.3.md) for the current opt-in channel. The proposed 1.12.0 package below was never the production handoff. The rehearsal expects the **1.11.0** pin and refuses the current checkout. To reproduce it, use a separate checkout of `v2.0.0-beta.2` with the original archives. Keep the published pins on main unchanged.

The shipped updater checks GitHub's latest stable release, the matching release lock on main, checksums, inventory, architecture and recording protocol. It expects the original plugin ID and a matching controller version after shell restart. Marking a Desktop beta as a prerelease keeps it off that channel.

## Historical design

1. Once a transition release is available, open Settings → Listening → App updates on a managed 1.11 widget. Stop listening and choose **Check now**, then **Update and restart**. The existing updater can refuse edits, imminent recordings or incompatible background services. Leave custom installations alone.
2. Return to App updates. The proposed 1.12.0 package retains the original controller and widget. On x86-64, choose **Install Yakker Desktop** and confirm within 15 seconds. Wait for recordings to finish first. This installs or replaces the separate Desktop widget, with its own executable. It leaves the bar layout alone. No extra download or FUSE mount is needed. The arm64 package retains 1.x functionality without the Desktop offer until a native payload is available.
3. Before opening Desktop, optionally choose **Copy listening settings**. This creates a private Desktop settings file only if missing. It copies the selected bundled station, favorites, volume, mute, rewind and recording alert preferences. Custom stations, sleep protection, existing recordings, bookmarks, clips and schedules stay with the original widget. Desktop keeps its own library. Existing Desktop settings are never merged or replaced.
4. Add **Yakker Desktop** in bar settings. Use one player at a time. Keep the original widget or its background service running for existing schedules. Avoid scheduling the same show twice. Test a recording in Desktop before moving recurring work.

To switch back, finish recordings, disable any schedules you added to Desktop, quit the Desktop background player and remove its bar entry. Use the original widget again. If needed, re-enable it in bar settings. The old updater automatically restores the old widget if the transition fails its startup checks. The Desktop installer's separate `--rollback` option restores a previous *Desktop widget* when one exists.

## Run the isolated rehearsal

Use a Linux x86-64 machine with the 1.11.0 source tag, both original pinned Linux archives in `dist/` (or pass `--legacy DIR`), the Go toolchain, Python 3.9+, GNU tar, and a trusted local Phase 7 AppImage. Obtain the expected image SHA-256 from the reviewed build. AppImage extraction executes the supplied image.

```sh
python3 tools/desktop/omarchy/bridge/package.py \
  --image build/desktop/Yakker-x86_64.AppImage --sha256 "$EXPECTED_SHA256" --smoke
```

The default run generates both archives in a temporary directory, verifies them with the **tagged 1.11.0 code**, then runs its real check, install, rollback and integrity logic with an in-memory GitHub transport and simulated shell restarts. It exercises the enabled background recorder protocol, damaged bytes, a failed startup and rejection of prereleases. No installed widget or release pin is changed.

`--smoke` additionally requires Omarchy, Quickshell, jq and headless Sway. It starts the original controller, checks its reported version and catalog, and drives the packaged update card with simulated listening and recording states in a private session. It exercises the real installer and checks opt-in import, existing settings, invalid input and symlinks. A real logged-in shell restart and live background capture still need release testing.

## Release constraints

The package command discards rehearsal artifacts. For a future reviewed stable 2.x build on a clean checkout, `--candidate NEW_DIRECTORY` requires the smoke test and retains both archives, their checksum sidecars and a candidate lock. Build information records the bridge commit and original binary source commit separately. Never publish rehearsal output. The tool neither creates a GitHub release nor changes the live lock.

The 1.12.0 version is a proposal. Before any rollout, verify both assets and source distribution, test a real managed install and recovery, then coordinate the **latest stable** tag and corresponding lock. A later stable 2.x release that lacks compatible legacy archives will end discovery for users who skipped this step. Keep a matching compatibility package on later stable releases or provide a documented manual path. These are updater bundles. A manual 1.11 CLI install uses a fixed file list and omits the handoff payload.
