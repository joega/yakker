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
