# Native UI regression gates

`Native UI checks` runs on every push and pull request without path filters.
The disposable Arch container image is pinned by digest; package repositories
use the frozen 2026-12-08 Arch snapshot. The Qt packages are version-checked,
Quickshell is downloaded from the official Omarchy package server with a pinned
SHA-256 and size bound, and Omarchy controls are checked out at the exact v4.6.0
commit. Runtime pins are recorded in `tools/ci/native-runtime.json`. Keep the
container, archive date and Omarchy ref in the workflow synchronized with it.

The script runs as an unprivileged user:

```sh
OMARCHY_PATH=/path/to/the/pinned/omarchy bash tools/ci/run-native.sh
```

It exercises three suites against production QML and real isolated controllers:

- Full interactions, including backup/export/import/restore, repeated updates,
  Escape/focus, recording playback and error handling.
- Compact layouts and keyboard visibility at narrow/short sizes and larger fonts.
- A corrupt-index startup: backup controls stay available, preview lists actual
  audio availability, confirmed restore repairs the index, and focus returns to
  a stable control without starting playback.

Every run has private HOME and XDG directories. Desktop session bus, display and
Hyprland variables are removed; Qt uses offscreen software rendering. Only local
fixture audio is used. No installed plugin is edited or restarted. Go may fetch
build dependencies when they are not cached. File dialogs are tested through
their selected-file handlers; native OS picker interaction is a separate check.

`build/native-ui` retains the runtime manifest, complete runner/QML logs and
screenshots, including on timeout/failure. The pinned upload action retains CI
artifacts for seven days. These are fixture data, never the user's library.
Qt uses the native Omarchy components with a test window in place of its
compositor-facing popup; offscreen CI does not replace live compositor checks,
screen-reader testing or physical ARM64 validation.

The Linux Go 1.27 job also runs all eight real recording-recovery scenarios and
the isolated upgrade acceptance suite. Reports and local recording fixtures are
uploaded as recovery evidence even on failure. The other Go matrix entry still
runs the regular race and real-player checks.

When changing pins, verify official package URLs/checksums and action commits,
run actionlint, run all three native suites with the matching controls/runtime,
and review the screenshots. Update the frozen package snapshot and Qt/Quickshell
together to avoid private Qt ABI mismatches.
