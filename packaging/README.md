# Updater release pin

`release-lock.json` is the supported stable release selected by the updater.
It binds a tag and full source commit to the sizes and SHA-256 digests of both
Linux binary archives. The GitHub latest-release API is informational; it never
selects an unpinned download for installation.

Version 1.9.0 introduces the updater and runtime inventory. Users of 1.8.1 or
earlier must install 1.9.0 manually once. Future updates require the inventory
and source metadata produced by the current release builder.

Keep Desktop as GitHub Latest when releasing a 1.x widget update.

1. Commit the release's version, notes and code. Build from that clean commit.
   `make release TARGET_ARCH=amd64` and `make release TARGET_ARCH=arm64` produce
   archives with source revision, dirty-state metadata and `INVENTORY.json`.
2. Push the commit and release tag, then publish the two binary archives and
   their individual checksum files together with the normal source archive
   and checksum set. Mark the widget release with `--latest=false`.
3. Generate the supported pin from those exact local binary archives:

   ```sh
   go run ./tools/release-pin --commit FULL_RELEASE_COMMIT > /tmp/yakker-release-lock.json
   ```

   The generator checks both architectures, their full inventories, versions,
   source revisions, and clean-build metadata. It refuses a mismatched or dirty
   build. Verify GitHub's uploaded digests match those local archives.
4. Replace `packaging/release-lock.json` with that generated file, review it,
   and commit it separately. Push it to main only after publishing and
   verifying the release assets.
   The release tag stays on the clean source commit used for the archives, before
   the pin commit. The updater continues to offer the previous verified
   widget until the new pin is available on main.

Do not build the archives again after generating their pin. A new archive
requires a new verification and pin review. Preserve the old pin if publication
or verification fails. The repository controls verification. The pin provides no independent
publisher signature or reproducible-build attestation.

## Desktop release process

The two products have separate upgrade paths. The 1.x widget remains the host
for its own installations. New Desktop installations use the AppImage or ZIPs.
Do not merge the widget release branch over the desktop source tree.

| File on main | Readers | Publication rule |
| --- | --- | --- |
| release-lock.json | Original widget updater | Only the verified 1.x widget archives |
| beta-lock.json | Opted-in widgets through 1.11.3 | Frozen at 2.0.0-beta.4 |
| desktop-lock.json | Widget 1.11.4 and older standalone Preview readers | Keep on 2.0.x |
| desktop-preview.json | Updated managed widget and standalone Preview | Betas, release candidates and stable versions |
| desktop-stable.json | Standalone Stable, including 2.0.0 | Stable versions only |

### Preparing for 2.1

1. Seed `desktop-preview.json` with the verified 2.0.0 pin before clients use
   it. Keep the original 1.x pin and the Beta 4 file separate. Desktop pin
   generation never writes either one.
2. Offer the new Preview reader in a 2.0.x maintenance release first.
   Existing standalone Preview users check `desktop-lock.json` until they
   install that release. Those who stay on 2.0.0 can also select **Stable**
   to see 2.1.0 once it ships.
3. Publish a compatible 1.x widget update before offering managed 2.1
   installs. Widget 1.11.4 rejects 2.1 version numbers. Keep its 2.0.x
   channel reachable and test the host upgrade with a managed 2.0 copy,
   including rollback to the original bar slot.
4. Mark 2.1.0-beta.N and 2.1.0-rc.N as GitHub prereleases. Only
   `desktop-preview.json` advances. Publish 2.1.0 and subsequent stable
   2.1.x patches as Latest and advance both Preview and Stable. Number
   prereleases from 1 through 9999999. Patch numbers also have seven digits
   at most. Only the first release of a minor series gets previews.
5. A later 2.0.x fix updates `desktop-lock.json` and any other Desktop
   channels still on 2.0. After 2.1.0 ships, use `--latest=false` for such
   fixes to keep GitHub Latest on the newer series. Always run the pin
   generator against up-to-date channel files from main.

Keep previous downloads available for rollback. Fix defective public
releases with a higher version. Never replace existing release files.

### Build and review

Set the desktop VERSION, advance both numeric Windows versions and the macOS
bundle build number and check the Windows prerelease flag. Review notes,
screenshots, links and signing status. Use a fresh version for each public
build. Builds that reuse a published version are for rehearsal only.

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
Test the proposed pin with the matching managed widget before promotion.
Verify a fresh install, upgrade from an earlier version, refusal during a
recording and rollback. Check that 1.11.4 can still read `desktop-lock.json`
after a 2.1 release. Check all download links.
The widget trusts repository pins. SHA-256 detects changed files but does
not provide a separate publisher signature.
