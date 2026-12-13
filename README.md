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

Start with the summary and follow the review in order. Open an item to see what changed, then scroll through its before-and-after comparisons. Risks and product choices appear next to the changes they concern. Click the circle beside an informational item or use **Mark as reviewed** to track your place. Click again to undo. Ask about the whole review or a single item. On a later round, Summary highlights what changed since your review.

**Concise** shows the main change, secondary effects, examples and risks. Choose **Explain this item** for more context on one change, or **Detailed** for the whole review. Both views use the same saved evidence and keep your progress.

In **Changed files**, select a line to read its discussion, draft a comment, or ask AI. Use **Comments** to jump to a thread. **Review N drafts** opens the preview where you can link the PR, check the posting account, and send selected comments together. Draft locally before the PR exists or while the agent is disconnected.

For screenshots, start Docker and use the command in the [release notes](https://github.com/thomasmikava/vire/releases/latest) to build the capture image for your Vire version. From a source checkout, run `docker build -t vire-capture:dev .`.

To build the CLI from source, install Go and run `go install ./cmd/vire` from a Vire checkout. Make sure Go’s bin directory is on your `PATH`.

[Setup guide](internal/vire/skills/vire-setup/SKILL.md) · [Review quality checks](docs/review-quality.md) · [Reuse a capture setup and diagnose retries](docs/capture.md) · [Fixture walkthrough](fixtures/PROOF.md)

## Development

Run `go test ./...` to check the Go code. The contributor instructions for Codex and Claude Code share one source in [`.ai/AGENTS.md`](.ai/AGENTS.md). After editing it, regenerate both checked-in guides with `content-factory --agents --claude` or `npx --yes content-factory@1.2.0 --agents --claude`.

## Landing page

The static site in [`site/`](site/index.html) uses screenshots from the synthetic workshop fixture and shares its interactive diagram with the review app. Preview it locally with `python3 -m http.server --directory site`.

The [Pages workflow](.github/workflows/pages.yml) publishes only `site/` when it changes on `main`. Set the repository’s Pages source to **GitHub Actions** when enabling the site.

## Releases

Version tags trigger the [release workflow](.github/workflows/release.yml) to build the downloads and open a draft. The [release runbook](docs/releasing.md) covers Mac signing and notarization, publishing the verified assets, and checking the landing page and Homebrew tap.
