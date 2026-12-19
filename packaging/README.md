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

## Desktop release process

The two products have separate upgrade paths. The 1.x widget remains the host
for its own installations. New Desktop installations use the AppImage or ZIPs.
Do not merge the widget release branch over the desktop source tree.

| File on main | Readers | Publication rule |
| --- | --- | --- |
| release-lock.json | Original widget updater | Only the verified 1.x widget archives |
| beta-lock.json | Opted-in widgets through 1.11.3 | Numbered betas only. Freeze at the last compatible beta |
| desktop-lock.json | Opted-in 1.11.4 widgets and standalone Preview | Beta, then RC, then stable 2.0.x in ascending order |
| desktop-stable.json | Standalone Stable | Empty version until 2.0.0, then stable releases only |

### Transition order

1. Land the Desktop channel files on main with the published Beta 4 digest.
   Until this happens the test builds can see a missing feed on GitHub.
2. Release the 1.11.4 bridge separately from its clean 1.x source, following
   the original archive procedure above. Make it GitHub Latest and update
   only the 1.x release pin on main once both architectures are verified.
   Keep that tag discoverable through the migration window. Older widget
   updaters use Latest for discovery. Someone who skips the bridge may need
   the tagged 1.11.4 manual installer after Latest changes.
3. Keep previews marked as GitHub prereleases. Publish stable Desktop with
   Latest disabled while older installations still need to find the bridge.
   Link directly to the Desktop tag and assets. Switching Latest to 2.x
   later is a separate decision requiring explicit legacy migration guidance.
   Widget 1.11.4 can still use the 1.x pin when Latest points to Desktop.
4. Keep the last working release available. Reverting an installed desktop
   uses a saved artifact or the widget rollback control. Fix a defective
   public release with a higher version. Never silently replace a tag's files.

### Build and review

Set the desktop VERSION, advance both numeric Windows versions and the macOS
bundle build number and check the Windows prerelease flag. Review notes,
screenshots, links and signing status. Use a fresh version for each public
build. A test run carrying the existing Beta 4 number is for rehearsal only.

Run **Standalone desktop** on the exact reviewed commit. Linux CI builds,
extracts and tests the AppImage, launcher, Omarchy plugin and hidden recorder.
Windows and both Mac jobs test their native packages. The final job validates
the four sets of sidecars and executable formats and emits a five-file
desktop-distribution artifact. CI has read-only repository permissions.
Use the matching clean Linux checkout within seven days of a successful run.

```sh
tools/ci/desktop-distribution.sh "$RUN_ID" build/reviewed
```

This checks the run's source, independently reassembles its packages and
compares the combined artifact. Keep the five files together. Review each
package on a clean installation, including real audio, sleep/wake and device
changes. Linux testing without FUSE leaves mounted launch to verify. Windows
is unsigned and macOS is ad hoc signed without notarization. Document those
limitations before sharing. Signing or repackaging later invalidates checksums.
Any signing step must precede the tests and final assembly.

### Publish and advance feeds

Tag the reviewed source commit. Create a draft with those five files, confirm
the tag and prerelease/Latest settings above, review and publish manually.
No workflow publishes or promotes an update. After publication, compare the
public release to the saved CI files and generate candidate pins:

```sh
version=$(cat tools/desktop/VERSION)
gh release view "v$version" --repo joega/yakker \
  --json tagName,isDraft,isPrerelease,url,assets > build/public-desktop.json
python3 -B tools/ci/desktop_release.py pins build/reviewed \
  --metadata build/public-desktop.json --output build/proposed-pins
```

Review against the current pins on main before committing the generated
files separately. The tool rejects a draft, mismatched channel, missing or
extra assets, digest or size mismatch, downgrade or same-version replacement.
For verification without pin output, use `verify` and omit `--output`.
Repeat the pinned AppImage installation and rollback in the 1.11.4 checkout
with the proposed Desktop lock before promoting it. Check all download links.
The widget trusts repository pins. SHA-256 detects changed files but does
not provide a separate publisher signature.
