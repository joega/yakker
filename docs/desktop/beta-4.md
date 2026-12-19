# Yakker 2.0 Beta 4

[Download for Linux, Windows or macOS](../../README.md#get-the-beta) · [Update or roll back on Omarchy](../../README.md#omarchy)

## Listen live

The full player opens on first launch. Choose a station on the left and press
Play. Select **Compact** to shrink the window. In compact mode, click the
station name to change stations, **…** for extra controls or **Full player**
to return to the library. Ctrl+E switches views. Yakker remembers your choice.

Both views show the station logo and a locally drawn skyline for supported
cities. On Omarchy the player follows theme changes. Hover over the waveform
to preview a position, drag to rewind, or choose **Go live**. To save a
highlight, open **Clip**, drag the two handles and preview the selection.

## Record a show

Choose **New recording**. You can select another station without interrupting
what you hear. Pick 15, 30 or 60 minutes, or type a duration up to 720 minutes.
The estimate shows when recording should finish and how many slots are busy.

![Starting a 30-minute recording in Beta 4](beta-4-record.png)

Open **Details** to compare the planned show, padded window and actual
capture. During recording, the countdown includes padding. Afterward you
can resume playback, restart, or inspect gaps between recovered parts.

## Plan a recurring capture

Choose **Schedule → New schedule → Weekly**. Pick weekdays, weekends, every
day or individual days. Set the start and end, time zone and padding.
**Review capture** shows the next recording window, estimated space and
any warnings. Select **Save schedule** to commit the rule. Keep the computer
awake and the [recorder running](../../README.md#recording-with-the-window-closed).

![Weekday schedule review with the next capture and estimated disk use](beta-4-review.png)

## Make it yours

Open **Settings** below the station list. **Listening** groups rewind, the
sleep timer and the default recording length. **Storage** shows library
usage and recording limits. The available background options vary by platform.

![Listening settings on Linux](beta-4-settings.png)

## Upgrade and rollback

Finish recordings before switching versions. For a managed Omarchy install,
middle-click the bar icon and use **Check beta → Update Desktop beta**.
To return to 1.11.3, pause Desktop schedules, stop playback, close the
window and choose **Roll back Desktop**. Both libraries stay in place.

For a standalone install, quit the app including any tray or menu bar
process. Replace the application and keep the previous copy for rollback.
Back up recordings separately from metadata. If both libraries share audio,
deleting a file affects both. Enable a schedule in only one recorder.

See the [player redesign](phase-8f.md), [dialog and CPU investigation](phase-8g.md)
and [native package checks](https://github.com/joega/yakker/actions/runs/50503470965).
