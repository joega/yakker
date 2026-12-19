# Phase 7 · Omarchy on the desktop engine

[Install the widget](../README.md#optional-omarchy-quickshell-companion) · [Migrate from 1.11](migration.md) · [Managed updates](../../../docs/releases/1.11.4.md) · [Compare resources](bench.md)

## Scope

The packaged Desktop widget uses the 1.11 bar, artwork, tooltip, anchored player, keyboard controls and searchable picker. It adds a shortcut to the full window and shares the Go player's station catalog, favorites, volume, live rewind, sleep timer, recording status, library, bookmarks, speed, clip editor and recurring schedules. The popup can rename a clip without renaming its audio file. Use the desktop window for importing 1.11 data and collecting support information. The old mpv diagnostics, app backup and 1.x update cards are omitted from the 2.0 widget. Recording metadata controls remain.

The Desktop build uses the shared QML on main. For a stable widget build use the release tag `v1.11.4`. Its QML and update service differ from the Desktop staging inputs. The packaging step stages the module under `io.github.joega.yakker-gio` using a zero-fuzz patch against shared QML. Run the staging tests whenever the original widget changes. The older lightweight companion in the desktop source tree remains available for legacy regression tests.

## Phase 9B live controls

With the Listen popup focused, use **Ctrl+1**, **Ctrl+2** or **Ctrl+3** to
replay 10, 30 or 60 seconds from the playhead. **Ctrl+S** saves up to
30 seconds before the playhead directly to Clips. **C** still opens the
editor with a recent selection, and **Clip…** opens the full selection.
These actions require available rewind audio.

**Ctrl+B** adds a temporary bookmark. **Ctrl+J** plays from the newest
one. Use the arrows to select another mark, press its time to jump, or
choose **Remove**. Marks belong to the live player and expire with the
buffer. The newest 32 survive a Quickshell restart while the owner stays
on the same station. The desktop window sees the same marks.

The fixture smoke test exercises all six shortcuts and the bookmark buttons.
The packaged recovery test adds a mark during recording, kills Quickshell,
closes the GUI, then reattaches, jumps to that mark, saves a playable clip,
removes the mark and replays ten seconds before finishing the recording.

## Process lifetime

Quickshell runs the packaged executable with `-quickshell` as a JSON-lines adapter. It connects to the same library's engine over a Linux abstract Unix socket with a UID and data-directory hash. Both ends check peer credentials. The GUI child continues to use inherited pipes. Only an owner started for the widget suppresses the extra tray icon. A previously started desktop owner keeps its own close preferences.

The first response includes the catalog and library. Later responses omit unchanged lists. The owner retains the playback device, compressed disk history and recorder when its window closes or the shell disappears. Restarting the engine itself loses live rewind. The separately installed login recorder is the option for schedules that must survive engine shutdown.

## Local verification on 2026-12-18

- The x86-64 AppImage measured 8,653,304 bytes. The embedded engine and widget helper share one executable in the image. Packaging checked extraction, launcher install and removal, an upgrade from the lightweight companion, rollback and reinstall with a separate legacy directory left intact.
- The staged module passed Omarchy validation and loaded 37 catalog entries. Fixture and real-engine runs exercised the popup, picker, volume, settings, schedules and library. A fixture exercised inline rename and a Go test verified the actual library mutation. These tests used local audio and did not stream all 37 live stations.
- Headless Sway and nested Hyprland each played a paced local MP3 and began a real recording. The test opened Gio, changed workspaces, killed Quickshell, waited six seconds, returned and closed Gio. A new Quickshell process saw the same capture ID with more than 12 seconds buffered, paused, rewound, returned live, stopped capture and verified the recording was playable.
- The full Linux Gio suite with local audio, private D-Bus and the hidden scheduled capture passed. Three race-detector passes covered widget, listening and GUI transport tests. The portable Gio tests passed. See the [benchmark conditions](bench.md) before comparing memory.
- The [updater rehearsal](bridge/README.md) passed with the tagged 1.11.0 updater, both pinned source archives and a simulated GitHub transport. Only x86-64 received the Desktop payload. No release, production pin, user bar or login service was changed.

The test sessions used silent output and disposable homes. These checks predate the [published transition](../../../docs/releases/1.11.4.md). The managed updater now checks a separate Desktop pin. Physical audio and login behavior still need device-specific testing.

## Reproduce from the repository root

```sh
python3 -B tools/desktop/omarchy/test_stage.py
tools/desktop/appimage.sh
bash tools/desktop/omarchy/smoke.sh
bash tools/desktop/omarchy/smoke.sh build/desktop/yakker-gio
tools/desktop/omarchy/recovery.sh build/desktop/Yakker-x86_64.AppImage
YAKKER_COMPOSITOR=hyprland tools/desktop/omarchy/recovery.sh build/desktop/Yakker-x86_64.AppImage
```

The shell tests require Omarchy, Quickshell, D-Bus and Sway. The nested Hyprland check uses KWin, Hyprland and jq. Set `YAKKER_QA_PREFIX` to the isolated KWin installation prefix if needed. No desktop reconfiguration is required.
