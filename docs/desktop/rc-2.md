# Yakker 2.0 Release Candidate 2

Recording alerts now use Yakker’s waveform and show the station and saved duration. Recovered recordings distinguish resumed parts, and failed recordings explain what happened.

![Example recording alerts on Omarchy](https://raw.githubusercontent.com/joega/yakker/v2.0.0-rc.2/docs/desktop/phase-8j-notifications.png)

The compact player leaves more room for the station picker, unavailable seek controls dim, and Settings gives Updates its own button.

[Yakker 1.11.4](https://github.com/joega/yakker/releases/tag/v1.11.4) remains the stable widget release.

## Downloads

[Linux x86-64 AppImage](https://github.com/joega/yakker/releases/download/v2.0.0-rc.2/Yakker-2.0.0-rc.2-linux-x86_64.AppImage) · [Windows x64](https://github.com/joega/yakker/releases/download/v2.0.0-rc.2/Yakker-2.0.0-rc.2-windows-x64.zip) · [Mac Apple Silicon](https://github.com/joega/yakker/releases/download/v2.0.0-rc.2/Yakker-2.0.0-rc.2-macos-arm64.zip) · [Mac Intel](https://github.com/joega/yakker/releases/download/v2.0.0-rc.2/Yakker-2.0.0-rc.2-macos-amd64.zip) · [SHA256SUMS](https://github.com/joega/yakker/releases/download/v2.0.0-rc.2/SHA256SUMS)

The packages include the audio engine. You do not need mpv or FFmpeg. Windows builds are unsigned. Mac builds are ad hoc signed without Apple notarization.

## Standalone player

Open **Settings** and select **Updates** at the top. Choose **Check now** or turn on **Daily** to check GitHub while the window is open. Checks start in **Manual** mode. **Preview** includes betas, release candidates and stable builds. **Stable** waits for the first stable Desktop release. Dismiss an alert to hide that version.

To upgrade from RC1 or a beta, finish recordings and quit Yakker, including the tray or menu bar. Replace the app with the matching download. Keep the old copy for rollback. On Linux check **Settings → Storage** for a separate login recorder that needs updating.

## Omarchy

Middle-click the managed bar icon or open **Settings → Listening → App updates**. If you are running a widget older than 1.11.4, choose **Check now → Update and restart** first. Older widgets stop at Beta 4. The upgrade keeps existing opt-ins. On Linux x86-64, enable checks if needed, finish recordings, stop playback and close the full player. Choose **Check Desktop** and confirm **Install Desktop** or **Update Desktop**.

To return to the stable widget, pause Desktop schedules, finish recordings and close the player. Middle-click the managed icon and confirm **Roll back Desktop**. Both libraries stay in place. [Installation and migration](https://github.com/joega/yakker/blob/v2.0.0-rc.2/README.md#omarchy).

## Testing RC2

Please try recording with the window closed, check the saved alert and play back the result. [Report a problem](https://github.com/joega/yakker/issues) with your OS, build, station and steps to reproduce it. Regional restrictions and sports blackouts can affect individual streams.

[Changes since RC1](https://github.com/joega/yakker/compare/v2.0.0-rc.1...v2.0.0-rc.2)
