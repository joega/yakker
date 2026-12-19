# Switch from the 1.11 bar widget to Yakker Desktop

The two widgets have different plugin IDs. Installing the desktop widget leaves the 1.11 widget and its library in place. The new bar controls and the full desktop window share one player and one 2.0 library.

**Using 1.11.3 in the original bar slot?** Keep that slot in place. Middle-click for stable settings, update checks and rollback. Use the [managed rollback instructions](../../../docs/releases/1.11.3.md) instead of removing the bar entry. The following import and audio precautions apply to both installation methods.

### Switching installation methods

The standalone installer and the 1.11 beta updater use the same Desktop plugin directory.
Current development builds check the 1.11 rollback receipt before direct installation or rollback.
If the receipt is active or pending, finish the managed update or roll back through the original widget first.
An unreadable receipt also blocks direct replacement. Keep the receipt and backup directories intact.
The check uses jq when the receipt exists. Older AppImages can overwrite this slot without warning.

## Before importing

1. Finish any recordings in 1.11. Open **Settings → Storage → Recording metadata → Export…** and keep the JSON file private. It includes local paths and stream URLs. Back up your audio separately.
2. Leave the old bar entry in place while importing favorites. The desktop app reads favorites from that entry. Stop playback in both apps.
3. Launch the full 2.0 player, or choose **Open Yakker Desktop** in the new popup. In **Settings → Support**, choose **Review stations** and then **Confirm import** to add new stations and favorites.
4. On the same page, choose **Open…** or enter the full path to the exported JSON. Choose **Review library**, check the counts and missing files, then **Confirm import**. Use the complete 1.11 export. A raw recording index omits clips and bookmarks.

The import requires an empty 2.0 library and replaces its storage settings. If you have already saved recordings, clips or schedules in 2.0, keep both libraries and see the [desktop migration guide](../../../docs/desktop/migration.md) before using **Backups**. Restoring a backup can replace schedules and storage settings.

## Verify before switching

- Check **Settings → Storage** for the folder and limits. Play a recording, jump to a bookmark, and play a clip from the bar. Both versions reference the original audio files. Deleting a recording in either version can make it unavailable in the other.
- Imported schedules start paused. Disable the corresponding 1.11 schedules before enabling them in 2.0. Check the old background recorder too, since it can outlive the old bar widget.
- **Separate bar entries only.** After verifying the new widget, you can remove the old entry from the bar. To switch back, first finish active captures and pause 2.0 schedules. Return to the old widget and review its schedules. Changes made after import stay in each version's own library.
