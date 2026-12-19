# Phase 9H · Opt-in Preview updates

The [2.0.1 upgrade guide](2.0.1.md) describes the maintenance build.
These instructions require the corresponding release and channel promotion.
[Windows CPU measurements](phase-9h-windows.md) are tracked separately.

![Yakker 2.0.1 offering Beta 1 in Settings with Install, Download, Check now and Dismiss](phase-9h-preview.png)

## Who gets which offer

| Installed reader | Stable | Preview |
| --- | --- | --- |
| Desktop 2.0.0 | desktop-stable.json | desktop-lock.json, held on 2.0.x |
| Widget 1.11.4 | desktop-lock.json | Upgrade the host first via release-lock.json |
| Desktop 2.0.1 or widget 1.11.5 | desktop-stable.json | desktop-preview.json |
| Desktop 2.1 Beta 1 | desktop-stable.json | desktop-preview.json, manual download via Releases |

Keep the 1.x host, 2.0 maintenance branch and 2.1 development branch separate.
A 2.0.1 publication advances Stable and the legacy 2.0 feed. It must leave
the newer Preview pin intact. The 1.11.5 archives have their own release pin.
Only publish their digests after verifying the public files. Follow the
[release procedure](../../packaging/README.md). Use at least Mac bundle build
20 in the next 2.1 release.

## Checks

- A private Sway session exercised the packaged 2.0.1 player. It started on
  Stable, found Beta 1 on Preview, cancelled an install, downloaded the real
  AppImage and matched its SHA-256 against the published package.
- The update tests substitute release responses to check channel changes,
  redirects, oversize bodies, cancellation, checksum failures and the full
  recorder handoff. The scheduler is reserved after the transfer. A busy
  recorder or an existing backup leaves the current image in place.
- A separate rehearsal used the public Beta 1 download and the local
  maintenance build's digest for the outgoing copy. Both the replacement
  and restored AppImage reported their expected versions. Local Linux checks
  used extraction without a FUSE mount. The launcher continued to reference
  the same filename through replacement and restoration.
- The 2.0.1 reader opened a 30-minute, 9 MiB clip fixture added by the tagged
  Beta 1 reader. A subsequent edit was readable on returning to Beta 1.
- The 1.11.4 host upgrade used isolated release responses and real archives.
  The bar retained its original slot and listening settings. A separate
  live feed check installed Beta 1 in a private Quickshell session, blocked
  rollback during simulated playback and returned to the original widget.
  ARM64 archive checks do not establish playback on physical ARM hardware.

## Verification boundaries

The selected feed is checked again when the user requests a download.
Only the expected release filename for the current OS and architecture is
accepted. Packages are limited to 32 MiB. GitHub checksums detect incomplete
or changed files. Linux additionally checks the repository pin's size and
hash. The checksums are hosted by the publisher and provide no independent
signature. Windows and Mac downloads retain their OS internet-origin metadata.
