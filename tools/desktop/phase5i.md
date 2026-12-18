# Phase 5I • Native desktop CI

[Standalone desktop](../../.github/workflows/desktop-native.yml) builds one
test ZIP per architecture on GitHub-hosted runners. Each job checks the
host architecture, compiles the real Gio player and runs the recording,
engine and desktop tests. Jobs are independent so one platform can fail
without cancelling the other two.

| Runner | Target | Test package |
| --- | --- | --- |
| Windows Server 2025 with UCRT64 | Windows x64 | Yakker.exe with licenses and checksum |
| macOS 15 Intel | macOS amd64 | Intel Yakker.app |
| macOS 15 Apple Silicon | macOS arm64 | Apple Silicon Yakker.app |

Run it from a pull request or a push to main. The dedicated Phase 5I
test branch also runs on push. On the default branch,
choose **Actions → Standalone desktop → Run workflow** for
manual runs. No signing credentials are required. Each successful
job uploads its ZIP and SHA-256 file as a build artifact. Download the
artifact for your architecture, extract the outer archive, verify the
inner ZIP against the adjacent checksum and extract that ZIP. Logs are
separate artifacts. Retention is seven days.

In the extracted artifact directory, use `shasum -a 256 -c *.zip.sha256`
on macOS. On Windows, compare the result of `Get-FileHash *.zip -Algorithm SHA256`
in PowerShell with the digest in `Get-Content *.zip.sha256`. Extract the
inner ZIP only if the digests match.

The Windows executable is unsigned. Each macOS app is ad hoc signed
and checked after extraction. These are development builds without
Developer ID or notarization. CI does not publish a release or change
the user's installation. A native job exercises the runner's OS and
toolchain, while speaker output, physical media keys, device switching,
sleep and wake, Gatekeeper distribution and long-term resource usage
still need field verification.

## Reproduction

Use the checkout root, Go 1.26.x and Python 3. The staging script copies
the platform adapters and shared sources into build/native-desktop.
Use separate checkouts for concurrent builds. The codec archives are
verified against pinned SHA-256 hashes. The synthetic two-second MP3
fixture in tools/ci was generated with the tone recipe in
[windows-qa.sh](windows-qa.sh). Tests serve it on loopback with silent
output and a temporary library. No live station, speaker or FFmpeg
installation is required for playback.

- **Windows** — use the workflow's MSYS2 UCRT64 packages with native Go
  and Python on PATH, then run `bash tools/ci/desktop-windows.sh`.
- **Mac** — use Xcode and pkg-config, then run
  `bash tools/ci/desktop-macos.sh arm64` on Apple Silicon or
  `bash tools/ci/desktop-macos.sh amd64` on Intel.

Builds and logs are under build/native-ci. The desktop radio test
exercises playback, rewind and recording. The packaged smoke test
checks first layout, frame progress, expansion and seeking. Windows
jobs report a warning when D3D11 hardware or a notification area is
unavailable and skip only the corresponding integration cases.
On GitHub-hosted Windows runners with Explorer, CI also drives open,
save and folder dialogs, Explorer reveal and simulated media keys.
These interactions stay disabled by default on developer machines.
