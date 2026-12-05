# Vire

**See what a code change does for users.**

Vire turns a Git branch into a local review with before-and-after screenshots, user flows, and product decisions in plain language. Use it before you approve a pull request to see what users will notice and catch decisions the ticket left open.

## Start a review

On macOS, install the prebuilt CLI with Homebrew. [Vire’s Homebrew tap](https://github.com/thomasmikava/homebrew-vire)

```sh
brew install thomasmikava/vire/vire
```

1. [Install Vire](https://thomasmikava.github.io/vire/#download) and make sure Git is installed. Run `vire --version` in a new terminal to check the installation.
2. In your project, create `.agents/` for Codex or `.claude/` for Claude Code if needed, then run `vire init`.
3. Open an AI chat in your project and ask **“Review branch feature/checkout with Vire.”** Your agent shares a review where you can compare changes, ask questions, and request fixes.

In **Changed files**, select a line to read its discussion, draft a comment, or ask AI. Use **Comments** to jump to a thread. **Review N drafts** opens the preview where you can link the PR, check the posting account, and send selected comments together. Draft locally before the PR exists or while the agent is disconnected.

For screenshots, start Docker and use the command in the [release notes](https://github.com/thomasmikava/vire/releases/latest) to build the capture image for your Vire version. From a source checkout, run `docker build -t vire-capture:dev .`.

To build the CLI from source, install Go and run `go install ./cmd/vire` from a Vire checkout. Make sure Go’s bin directory is on your `PATH`.

[Setup guide](internal/vire/skills/vire-setup/SKILL.md) · [Fixture walkthrough](fixtures/PROOF.md)

## Landing page

The static site in [`site/`](site/index.html) uses screenshots from the synthetic workshop fixture and shares its interactive diagram with the review app. Preview it locally with `python3 -m http.server --directory site`.

The [Pages workflow](.github/workflows/pages.yml) publishes only `site/` when it changes on `main`. Set the repository’s Pages source to **GitHub Actions** when enabling the site.

## Releases

Push a version tag such as `v0.1.5` from `main`. The [release workflow](.github/workflows/release.yml) packages Apple silicon and Intel Macs, x64 and ARM64 Windows PCs, and x64 and ARM64 Linux. It creates a draft with the packages and `SHA256SUMS` after the checks pass. The landing page uses GitHub’s latest-release links, which depend on the download filenames staying the same across releases.

On the signing Mac, download the draft assets to a local directory. With both Developer ID identities and a `notarytool` profile in Keychain, sign the checked Mac archives with Python 3.11 or later.

```sh
python3 scripts/package-release.py --os darwin --tag "$tag" --mac-archives "$draft_dir" --out "$signed_dir" \
  --developer-id-application "$application_identity" --developer-id-installer "$installer_identity" \
  --notary-profile Vire
```

Replace the four Mac downloads in the draft with the signed files. Regenerate `SHA256SUMS` from the final downloads and replace the draft’s checksum file. Confirm that both installers pass Gatekeeper, update the release notes, and publish the draft as the latest release. Keep signing keys and notarization credentials in the signing Mac’s Keychain.

The Homebrew tap pins the macOS CLI archives from each release. Its workflow checks for new releases hourly. Run **Update Vire formula** in the [tap’s Actions tab](https://github.com/thomasmikava/homebrew-vire/actions) to update it immediately after publishing.
