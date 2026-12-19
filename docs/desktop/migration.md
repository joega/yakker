# Moving from the 1.11 widget to Yakker desktop

The first launch leaves the widget alone. Use **Settings → Support** in the full player when you want to transfer data. Each section has its own review and confirmation.

## Stations and favorites

On the computer running the widget, select **Review stations**. Check the counts and choose **Confirm import**. This reads the custom stations and Yakker bar entries in the user configuration folder. On Linux those are normally `~/.config/yakker/stations.json` and `~/.config/omarchy/shell.json`.

- New stations retain their name, stream URL, city, country and website. Widget favorites are added to the desktop favorites.
- An existing stream URL reuses the existing station. Conflicting identifiers, invalid addresses and URLs with embedded user credentials are skipped.
- Review again if you change the widget data between review and confirmation. Neither widget file is edited.
- Your desktop volume, station selection, timer, notifications and background preferences stay as they were.

## Recording library

**Back up your audio separately.** The import references the original files. Deleting a recording from one app can leave it unavailable in the other. Moving a metadata export between computers does not transfer the audio or translate paths.

1. Finish captures. In the 1.11 widget, open **Settings → Storage → Recording metadata → Export**. Keep this JSON file private. It contains local paths and stream URLs.
2. Stop desktop playback. In the desktop app, open **Settings → Support**, choose the exported JSON and select **Review library**. Use an empty desktop library. This import refuses to replace existing recordings, schedules and clips.
3. Check the counts, including missing audio. **Confirm import** brings over the storage settings, schedules, recordings, listening positions, bookmarks and clip links. It leaves all imported schedules paused.
4. Verify the folder and limits under **Storage**. Check saved playback and use **Clips → Edit** to reconnect moved clips. Pause the matching rules on the widget before enabling desktop schedules to avoid duplicate captures.

The import needs a checksummed export. A raw `recordings.json` lacks the separate clip and bookmark index. **Backups** remains the recovery workflow for an existing desktop library. Restoring a backup can replace schedules and storage settings.

## Support reports

Under **Settings → Support**, select **Refresh** to check the recorder, then **Save report** and **Show in folder**. Each save creates a new local JSON file in the desktop data folder. Yakker sends nothing automatically.

The report includes the app version, operating system, architecture, playback and recorder state, capture counts and settings, and error flags. It omits station names, URLs, device names, paths, schedule contents, logs and raw errors. Inspect the file before sharing it.

## Compatibility check

On Linux, a test export created by the recorder from the `v1.11.0` tag contained a weekly schedule, a recording with a 12-second resume point, a named bookmark and a clip linked at 16 seconds. After the temporary audio files were removed, the desktop preview reported two missing files. Confirming the import retained the resume point, bookmark, clip link and relocation option, and left the schedule disabled. This checked metadata recovery with missing files. It did not test moving audio across operating systems.
