# Yakker 2.0 Release Candidate 1

RC1 brings update checks to the standalone player and lets existing Omarchy users follow Desktop beyond Beta 4. [Yakker 1.11.4](https://github.com/joega/yakker/releases/tag/v1.11.4) remains the stable widget release.

## Downloads

[Linux x86-64 AppImage](https://github.com/joega/yakker/releases/download/v2.0.0-rc.1/Yakker-2.0.0-rc.1-linux-x86_64.AppImage) · [Windows x64](https://github.com/joega/yakker/releases/download/v2.0.0-rc.1/Yakker-2.0.0-rc.1-windows-x64.zip) · [Mac Apple Silicon](https://github.com/joega/yakker/releases/download/v2.0.0-rc.1/Yakker-2.0.0-rc.1-macos-arm64.zip) · [Mac Intel](https://github.com/joega/yakker/releases/download/v2.0.0-rc.1/Yakker-2.0.0-rc.1-macos-amd64.zip) · [SHA256SUMS](https://github.com/joega/yakker/releases/download/v2.0.0-rc.1/SHA256SUMS)

The packages include the audio engine. You do not need mpv or FFmpeg. Windows builds are unsigned. Mac builds are ad hoc signed without Apple notarization.

## Standalone player

Open **Settings** and select **Updates** beside the version. Choose **Check now** or turn on **Daily** to check GitHub while the window is open. Checks start in **Manual** mode. **Preview** includes betas, release candidates and stable builds. **Stable** waits for the first stable Desktop release. Dismiss an alert to hide that version.

To upgrade from Beta 4, finish recordings and quit Yakker, including the tray or menu bar. Replace the app with the matching download. Keep the old copy for rollback. On Linux check **Settings → Storage** for a separate login recorder that needs updating.

## Omarchy

Middle-click the managed bar icon or open **Settings → Listening → App updates**. Choose **Check now → Update and restart** to get **1.11.4** first. Older widgets stop at Beta 4. The upgrade keeps existing opt-ins. On Linux x86-64, enable checks if needed, finish recordings, stop playback and close the full player. Choose **Check Desktop** and confirm **Install Desktop** or **Update Desktop**.

To return to the stable widget, pause Desktop schedules, finish recordings and close the player. Middle-click the managed icon and confirm **Roll back Desktop**. Both libraries stay in place. [Installation and migration](https://github.com/joega/yakker/blob/v2.0.0-rc.1/README.md#omarchy).

## Testing RC1

Please try live rewind, saving clips, reopening the player and recording a scheduled show. [Report a problem](https://github.com/joega/yakker/issues) with your OS, build, station and steps to reproduce it. Regional restrictions and sports blackouts can affect individual streams.

[Changes since Beta 4](https://github.com/joega/yakker/compare/v2.0.0-beta.4...v2.0.0-rc.1)
