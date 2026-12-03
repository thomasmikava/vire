# Vire

**See what a code change does for users.**

Vire turns a Git branch into a local review with before-and-after screenshots, user flows, and product decisions in plain language. Use it before you approve a pull request to see what users will notice and catch decisions the ticket left open.

## Start a review

1. With Go and Git installed, run `go install ./cmd/vire` from the Vire checkout. Make sure Go’s bin directory is on your `PATH`.
2. In your project, create `.agents/` for Codex or `.claude/` for Claude Code if needed, then run `vire init`.
3. Open an AI chat in your project and ask **“Review branch feature/checkout with Vire.”** Your agent shares a review where you can compare changes, ask questions, and request fixes.

In **Changed files**, select a line to read its discussion, draft a comment, or ask AI. Use **Comments** to jump to a thread. **Review N drafts** opens the preview where you can link the PR, check the posting account, and send selected comments together. Draft locally before the PR exists or while the agent is disconnected.

For screenshots, run `docker build -t vire-capture:dev .` from the Vire checkout with Docker running.

[Setup guide](internal/vire/skills/vire-setup/SKILL.md) · [Fixture walkthrough](fixtures/PROOF.md)

## Landing page

The static site in [`site/`](site/index.html) uses screenshots from the synthetic workshop fixture and shares its interactive diagram with the review app. Preview it locally with `python3 -m http.server --directory site`.

The [Pages workflow](.github/workflows/pages.yml) publishes only `site/` when it changes on `main`. Set the repository’s Pages source to **GitHub Actions** when enabling the site.
