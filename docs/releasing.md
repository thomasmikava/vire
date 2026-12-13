# Releasing Vire

The [release workflow](../.github/workflows/release.yml) packages Apple silicon and Intel Macs, x64 and ARM64 Windows PCs, and x64 and ARM64 Linux. It tests the binaries and Windows installer, then creates a GitHub Release draft with eight downloads and `SHA256SUMS`. The signing Mac finalizes the draft. The Windows installers are unsigned.

## Build the draft

1. Select the intended commit from `main` and run `go test ./...`. Confirm the GitHub destination and account. Use only changes meant for this release.
2. Choose the next unused `vMAJOR.MINOR.PATCH` tag, tag the selected commit, and push that tag. If the intended release already has a tag and draft, verify their commit and resume from the draft.
3. Wait for **Release Vire** to pass for that tag. Verify the draft points to the expected tag and contains the packages and checksum file.

## Sign on a Mac

Use Python 3.11 or later and Apple command-line tools. On the signing Mac, set `release_repo` to the authorized GitHub `OWNER/REPO` and `tag` to the release tag. Set `draft_dir` and `signed_dir` to separate, empty staging directories in private, persistent storage outside the checkout. The operating system can clear its temporary directories while Apple's review is pending.

Use the Developer ID Application and Developer ID Installer identities from the intended Apple team in the local Keychain. Set `application_identity` and `installer_identity` to their identity names and `notary_profile` to the Keychain profile name. If a profile needs to be created, run `xcrun notarytool store-credentials "$notary_profile"` and follow the prompts. Keep credentials in Keychain and certificate exports, machine-specific paths, and signing artifacts outside Git.

```sh
gh release download "$tag" --repo "$release_repo" --dir "$draft_dir"
(cd "$draft_dir" && shasum -a 256 -c SHA256SUMS)

python3 scripts/package-release.py --os darwin --tag "$tag" \
  --mac-archives "$draft_dir" --out "$signed_dir" \
  --developer-id-application "$application_identity" \
  --developer-id-installer "$installer_identity" \
  --notary-profile "$notary_profile"
```

Run the signing command from the Vire repository root. It checks the CI archives, signs the CLI binaries and installers, submits both packages to Apple, and attaches each accepted notarization ticket to its `.pkg`. It produces the two `.pkg` files and two matching CLI archives.

If the local wait times out, check `xcrun notarytool history --keychain-profile "$notary_profile"`. Apple can still be processing the submission. `xcrun notarytool wait "$submission_id" --keychain-profile "$notary_profile"` waits on the original submission. Stapling requires the exact submitted package. Preserve it and its matching signed binary if the signing process is still running. If the temporary files are gone, report that and rebuild only when needed. For a rejected submission, read its `notarytool log` to diagnose the failure. Keep the release in draft until both packages are accepted and validated.

## Replace the Mac downloads and publish

1. Verify both installers with `xcrun stapler validate "$package"` and `spctl --assess --type install --verbose "$package"`. Verify the binaries in the CLI archives with `codesign --verify --strict` and check `vire --version` for the native architecture.
2. In a separate staging directory, copy the eight verified draft downloads and replace just the four Mac files with the signed files. Keep the filenames used by the workflow. From that directory, run `shasum -a 256 Vire-* > SHA256SUMS`, then `shasum -a 256 -c SHA256SUMS`.
3. Confirm the GitHub release is still a draft. From the staging directory, replace the Mac downloads and manifest.

   ```sh
   gh release upload "$tag" --repo "$release_repo" --clobber \
     Vire-macOS-Apple-Silicon.pkg Vire-macOS-Apple-Silicon.tar.gz \
     Vire-macOS-Intel.pkg Vire-macOS-Intel.tar.gz SHA256SUMS
   ```

4. Download the draft again into an empty directory. Check that the downloaded manifest matches the staging manifest and verifies all eight downloaded files. Keep the draft available for retry if any upload or check fails.
5. Prepare release notes that describe what changed, link to the installation instructions, state the installer signing status, and include the capture image command for the exact tag. Pass the notes file to the publish command.

   ```sh
   gh release edit "$tag" --repo "$release_repo" --verify-tag \
     --draft=false --latest --notes-file "$notes_file"
   ```

## Verify distribution

- Confirm the tag is public and marked as the latest release. Verify that the [landing page](https://thomasmikava.github.io/vire/#download) downloads resolve to that tag. The [Pages workflow](../.github/workflows/pages.yml) publishes `site/` when it changes on `main`. Keep its signing and installation copy accurate.
- The [Homebrew tap](https://github.com/thomasmikava/homebrew-vire) checks the latest release hourly. Run **Update Vire formula** in its Actions tab to update it immediately. Confirm that the formula points to the new tag and has the checksums of the signed CLI archives for both Mac architectures.
