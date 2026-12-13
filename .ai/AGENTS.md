# Developing Vire

Edit `.ai/AGENTS.md` and regenerate both agent guides with `content-factory --agents --claude`. The generated files are `AGENTS.md` and `.claude/CLAUDE.md`.

When a task establishes or corrects a development rule that future agents should follow, record it in `.ai/AGENTS.md` and regenerate both guides before finishing. Record product behavior in `REQUIREMENTS.md` and detailed release procedures in `docs/releasing.md`. Keep personal and machine-specific details local.

## Product and code

- Read `REQUIREMENTS.md` for product behavior and update it when that behavior changes. Vire helps reviewers understand what a change does to users, screens, and data. The user's agent does the AI work. Vire runs locally and requires no model credentials.
- Keep Vire repository-agnostic. Use Go for shared CLI and server logic and keep OS-specific code small. Leave existing local reviews and feedback on disk when changing storage or installing a development build. Keep the home page usable when a saved review has an incompatible format. Older reviews need not open after a format change.
- Edit the skills Vire ships in `internal/vire/skills/`. Those are the instructions installed by `vire init` in a reviewed repository. Write shipped prompts for any project. Keep customer roles, product vocabulary, specific branches and fixture assumptions out of them. Use varied examples and cover projects without a browser UI. This guide is for development in the Vire repository.
- When a task needs a UX critique, spawn an independent GPT-6.3 Astra agent with extra-high reasoning (`gpt-6.3-astra`, `xhigh`). Start with a fresh context and the screenshot alone. Before sharing the diagnosis or intended reading order, ask the agent what it thinks changed, what drew attention, what remains uncertain and where the primary action will take it. Then ask for a critical assessment grounded in the visible evidence. Test the revision with realistic copy on desktop and mobile. For substantial reading-order changes, use a fresh independent reader to check comprehension. Treat these judgments as hypotheses, not observed user behavior.
- Keep the flow renderer shared across the embedded review, the static export, and the landing page. Its shared assets live in `site/assets/`.
- When benchmarking review quality, have a fresh independent judge compare anonymized reports for the same change. Hide authors, versions, timing, prior verdicts and your preferred result. Ask which one is more trustworthy for sign-off, what it misses and why. Measure elapsed time separately. Use existing reports and focused fixture checks to diagnose problems, then batch improvements before spending another full review.
- Run `go test ./...` for Go changes. Exercise UI and capture changes through the normal review entry points with the synthetic repositories in `fixtures/`. See `fixtures/PROOF.md` for the acceptance checks.

## Publishing

- When asked to publish, follow `docs/releasing.md`. The release workflow packages the exact version tag and creates a draft. Publish after both Mac packages pass Apple notarization and Gatekeeper and the staged release checksums match the uploaded downloads.
- Resolve the signing identities and notarization profile from the authorized Mac's Keychain. Keep credentials, private paths, signing material, and scratch artifacts outside the repository. Use generic examples in tracked instructions and public release notes.
- Verify the public release, landing page download links, and Homebrew formula after publication.
