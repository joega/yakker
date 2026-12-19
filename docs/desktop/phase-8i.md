# Phase 8I · Release candidate review

The 1.11.4 widget and Desktop 2.0.0-rc.1 have separate release tags.
Use the [RC1 guide](rc-1.md) for the upgrade sequence and the
[widget guide](../releases/1.11.4.md) for returning to the original bar slot.

## Regression coverage

- Verified all seven public widget files against local SHA-256 and size.
  The four original 1.11.0 through 1.11.3 updaters accepted the candidate
  inventories and passed installation, rollback, tampering and prerelease checks.
- Exercised the published 1.11.3 → 1.11.4 update in a private home with
  Beta 4 already installed and a simulated shell restart. The checksums of
  the Desktop controller and listening settings remained unchanged. The
  managed slot, opt-in and rollback option survived.
- Ran 94 Gio tests under the Linux race detector with a private D-Bus,
  local audio, hidden scheduled capture, recording recovery and library tests.
  Private Sway checks covered first launch, keyboard station selection,
  compact restart, recording details, weekday review, clip rename and
  removal, preservation of exported audio, and paused background playback.
- Tested a Beta 4 recording during a proposed RC1 installation. The update
  failed safely while capturing. Installation succeeded after stopping.
  Rollback refused a busy player and preserved the completed audio after
  returning to the original widget. This used a local stream and simulated
  update transport and shell status.

## Follow-up before stable

- Linux recording notices request the theme's generic audio icon
  (`audio-x-generic`). On Omarchy this can appear as a pixelated green note.
  Use the Yakker waveform at notification resolution, including from the
  background recorder when the AppImage has no installed launcher. Compare
  start, stop, recovery and failure notices at normal and fractional scaling
  on Omarchy, GNOME and KDE. Check title, station, duration and truncation.
  The original widget separately requests `audio-radio`.
- Check real speakers, device changes, sleep and wake, screen readers,
  mounted AppImage launch and the downloaded ZIPs on physical systems.
  Hosted tests and isolated shells cover only part of those paths.
- Windows code signing and Apple notarization remain open. Run a separate
  endurance session when convenient. No overnight result is implied here.

## Distribution checks

The [native workflow](https://github.com/joega/yakker/actions/runs/50508057350)
passed on Linux x86-64, Windows x64, Intel Mac and Apple Silicon. The
[Linux checks](https://github.com/joega/yakker/actions/runs/50508058208)
and [native UI checks](https://github.com/joega/yakker/actions/runs/50508058202)
passed on the same commit. The combined artifact matched an independent
assembly of the four native job uploads. Verified Windows build 10, Mac
build 15, all five download links and checksums.

The exact CI AppImage passed a pinned installation and rollback with the
1.11.4 bridge and the active recording test above. In a private Sway session
a simulated future update opened the new settings page, dismissal persisted
and changing channels kept manual checks selected. In nested Hyprland a
Quickshell restart recovered the same ongoing recording after 12 seconds.

## Public channel verification

The five [RC1 release files](https://github.com/joega/yakker/releases/tag/v2.0.0-rc.1)
matched the CI downloads by size and SHA-256, before and after publication.
[Widget 1.11.4](https://github.com/joega/yakker/releases/tag/v1.11.4)
remained GitHub Latest. Only the Desktop preview pin advanced.

The first check briefly returned Beta 4 after promotion. GitHub's raw feed
advertised a 300-second cache lifetime. Once refreshed, the released 1.11.4
updater installed RC1 over the existing managed Beta 4 slot, confirmed the
controller version and restored the original widget. Listening preferences
matched their initial checksum after both transitions. A second test with
the released archive in private Quickshell verified daily and welcome
notifications, listening import, busy-player refusal and successful rollback.
