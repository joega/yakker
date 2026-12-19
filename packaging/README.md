# Updater release pin

`release-lock.json` is the supported stable release selected by the updater.
It binds a tag and full source commit to the sizes and SHA-256 digests of both
Linux binary archives. The GitHub latest-release API is informational; it never
selects an unpinned download for installation.

Version 1.9.0 introduces the updater and runtime inventory. Users of 1.8.1 or
earlier must install 1.9.0 manually once. Future updates require the inventory
and source metadata produced by the current release builder.

For each future stable release:

1. Commit the release's version, notes and code; build from that clean commit.
   `make release TARGET_ARCH=amd64` and `make release TARGET_ARCH=arm64` produce
   archives with source revision, dirty-state metadata and `INVENTORY.json`.
2. Push the commit and release tag, then publish the two binary archives and
   their individual checksum files together with the normal source archive
   and checksum set.
3. Generate the supported pin from those exact local binary archives:

   ```sh
   go run ./tools/release-pin --commit FULL_RELEASE_COMMIT > /tmp/yakker-release-lock.json
   ```

   The generator checks both architectures, their full inventories, versions,
   source revisions, and clean-build metadata. It refuses a mismatched or dirty
   build. Verify GitHub's uploaded digests match those local archives.
4. Replace `packaging/release-lock.json` with that generated file, review it,
   and commit it separately. A local pin commit may be prepared before publishing;
   push it to main only after the release assets have been published and verified.
   The release tag stays on the clean source commit used for the archives, before
   the pin commit. The updater waits during the interval between release
   publication and the pin becoming available on main.

Do not build the archives again after generating their pin. A new archive
requires a new verification and pin review. Preserve the old pin if publication
or verification fails. The release pin is repository-controlled verification;
it is not a separate signing authority or a reproducible-build attestation.

## Desktop channel for the Omarchy widget

The 1.x widget installer accepts only verified 1.x archive pins. When Desktop
becomes GitHub Latest the widget continues to follow the 1.x pin.

The separate Linux x86-64 Desktop channel uses separate files on main. Keep
`beta-lock.json` compatible with widgets through 1.11.3 by leaving it on
the last supported numbered beta. Widget 1.11.4 reads `desktop-lock.json`,
which uses the same schema and accepts 2.0.0-beta.2 onward, 2.0.0-rc.1
onward and stable 2.0.x. Keep 2.1 offers off both older feeds.

Widget 1.11.5 reads `desktop-stable.json` by default and rejects beta and
RC offers on Stable. Explicit **Use Preview** selects `desktop-preview.json`
on main. Channel changes clear cached offers. A newer installed preview stays
in place until Stable catches up. The original Desktop opt-in and rollback
receipt carry over from 1.11.4. Keep the last 2.0 pin
available to 1.11.4. Advance each pin only after verifying the public
AppImage size and SHA-256. Never reuse a version for a different build.
Checks and installation are separate, and installation requires confirmation.

To rehearse the pinned AppImage before publishing a channel change on an
Omarchy x86-64 host, run the following with an absolute path to your download.

```sh
YAKKER_TEST_DESKTOP_APPIMAGE=/absolute/path/to/Yakker.AppImage go test -count=1 -run '^TestPinnedDesktopArchive$' ./internal/tool
```

This uses a temporary HOME, the real Omarchy validator and embedded controller,
a local HTTP fixture and simulated desktop holds. It checks installation and
rollback without changing the live bar.
