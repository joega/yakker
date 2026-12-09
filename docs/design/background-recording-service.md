# Background recording service design

Run scheduled captures independently of the Omarchy shell. While background
recording is enabled and the user session is running, closing the popup,
restarting the shell, or removing the widget should leave captures running.
Keep the current shell-owned recorder available when the service is disabled.

## Ownership and interface

- Run a separate recorder under the systemd user manager. It owns the scheduling
  loop, encoder children, recording metadata, and the sleep inhibitor. Keep mpv
  and live playback in the shell controller. Use restart-on-failure with a
  bounded restart rate and allow the recorder time to flush audio on shutdown.
- Have both the shell-owned recorder and service acquire the same exclusive lock
  alongside the recording index before inspection or mutation. Use a private
  runtime Unix socket for the service, verify the peer UID, and bound request
  sizes and timeouts. If the service is enabled but unavailable, show the error
  and keep the client from starting a second scheduler.
- Reuse the existing recording commands and durable occurrence ledger across the
  boundary. Negotiate a protocol version during connection and send a current
  snapshot before accepting mutations. Keep revision guards and use the recorder
  to validate recording IDs and paths when handing playback to the client.
- Store opt-in and sleep preferences with the service so they apply while there
  is no widget. Expose readiness, capture activity, and last failure through
  the same interface. A reconnect should refresh the view without starting a
  capture, resetting a schedule, or repeating notifications.

## User controls and upgrades

**Stop capture** stops one recording and retains playable partial audio.
Pausing a schedule affects future runs. **Disable background recording** waits
for an idle handoff. If a capture is active, let it finish or use **Stop capture**
before disabling. With the widget available, hand future schedules back to the
shell-owned recorder. **Remove widget** leaves an opted-in service running.
The installed service controller offers a terminal command to check or disable
the service after widget removal.

Enable and disable by handing off ownership while idle. If the service fails
to start, report the failure and leave ownership unambiguous before offering
a fallback. Keep the service executable under a stable, service-owned install
path so replacing the plugin cannot interrupt a running recorder. Managed
widget bundles advertise their recording protocol in the verified inventory.
While background recording is enabled, the updater verifies that both the new
widget and its rollback target can use the configured service. Recovery checks
the target again before restoring a backup. The updater reserves the widget
without pausing the background scheduler, and waits for the restarted widget
to reconnect. Replacing the service itself requires disabling and enabling it
while idle. Any incompatible data migration needs a verified backup and an
idle handoff.

## Acceptance before rollout

| Scenario | Expected result |
| --- | --- |
| Close the widget, then restart or kill the shell | Existing capture continues and the widget reconnects to the same session. |
| Start two recorder owners or connect stale clients | One writer owns the index. Stale or incompatible commands fail explicitly. |
| Crash the recorder during a capture | Supervision restarts it and the ledger links the remainder without duplicating completed occurrences. |
| Force suspend and resume | Show the interruption and resume only while still inside the capture window. |
| Log out during capture or disable the service | Finalize retained audio and release sleep protection. Require explicit opt-in for any future logged-out behavior. |
| Upgrade or roll back during a recording window | Apply a compatible client update or defer a recorder replacement until idle. Preserve recording data. |

The first service iteration should start on login and stop with the user
manager. Automatic wake and running after logout need separate design and
acceptance checks.

On an Omarchy desktop, the isolated test can use the real user manager.

```sh
python3 tools/test-background-recording.py --transient-systemd \
  --controller ./yakker-controller --output /tmp/yakker-background-recording-qa
```

The test uses a uniquely named temporary unit, loopback audio, and private data.
It kills the test recorder mid-capture and checks automatic restart, partial
audio, and the occurrence ledger. The live shell and installed Yakker stay up.
Login startup and a live shell restart are separate checks.
