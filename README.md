# Vire

**See what a code change does for users.**

Vire turns a Git branch into a local review with before-and-after screenshots, user flows, and product decisions in plain language. Use it before you approve a pull request to see what users will notice and catch decisions the ticket left open.

## Start a review

1. With Go and Git installed, run `go install ./cmd/vire` from the Vire checkout. Make sure Go’s bin directory is on your `PATH`.
2. In your project, create `.agents/` for Codex or `.claude/` for Claude Code if needed, then run `vire init`.
3. Open an AI chat in your project and ask **“Review branch feature/checkout with Vire.”** Your agent shares a review where you can compare changes, ask questions, and request fixes.

For screenshots, run `docker build -t vire-capture:dev .` from the Vire checkout with Docker running.

[Setup guide](internal/vire/skills/vire-setup/SKILL.md) · [Fixture walkthrough](fixtures/PROOF.md)
