# Vire

Vire gives a team lead a review of what a branch changes for users. The review shows behavior, screenshots, decisions and data changes in plain language. It runs locally. Your own coding agent reads the diff and ticket, writes the cards, and starts the independent pass. The Vire binary accepts those records, checks coverage, captures evidence, and serves the review.

## Start a review

Build the macOS binary and put it on your PATH. Git is the only dependency for diff and review commands. Evidence capture also needs a local Docker-compatible engine and a prepared image.

```sh
go build -o bin/vire ./cmd/vire
docker build -t vire-capture:dev .
```

In the project, run `vire init` once. Open a chat in that project with an agent and ask it to set up Vire. Confirm the config it proposes. Open a fresh chat and ask **“review branch BRANCH with Vire”**. The first capture, and any change to its plan, needs your approval on the review page. Once you finish a round, the page defaults to newly changed material when the agent refreshes the branch.

The four installed skills cover setup, author records, branch reviews, and reviewer feedback. Both supported skill directories receive the same files. In Claude Code the Stop hook asks for missing records on configured paths. An agent without hooks can run the same check. Vire has no service integrations for ticket lookup or for posting PR comments.

## Set up capture

`vire schema config`, `vire schema flow`, `vire schema record`, and `vire schema review` describe the JSON formats. The checked-in fixtures include full project examples.

| File | Contents |
| --- | --- |
| `.vire/config.json` | Base branch, user-visible path patterns, capture image, startup and readiness, seed commands, roles, viewports, locales, clock, masks, and key screens for the visual sweep. |
| `.vire/flows/*.json` | Committed product maps with stable surface IDs. Use one map per product area and link larger areas through nested maps. |
| `.vire/config.local.json` | Ignored reviewer choices for database copies, account creation, and approved services. |
| `.vire/reviews/` | Ignored branch reviews, screenshots, feedback, and temporary checkouts. |

Commands are JSON argument arrays, with optional per-OS arrays. The built-in capture runner uses Linux containers on every desktop OS. Derive a project image from the Vire image to add the project's runtime and prepared dependencies. The runtime has Playwright's pinned Chromium headless shell. Capture launches the image by its local content ID and runs with a loopback-only network. Vire can expose a local HTTP relay for each reviewer-approved HTTPS test destination. Use the URL of that relay in the app's test config. Local catchers can run inside the sandbox.

The start and seed commands receive `VIRE_PORT`, `VIRE_DATA_DIR`, `VIRE_COMMIT` and `VIRE_CLOCK`. Place persistent test data beneath `VIRE_DATA_DIR`. Each scenario attempt gets its own test data. Save browser sessions on a per-revision, per-role basis during a run. Login steps can read named test secrets through `passEnv`. A role that requires a second login step needs either a test-only switch or a configured `totp` step with a test-account secret. The screenshots mask configured selectors, password inputs, and `data-vire-mask` elements. The `redact` field accepts regular expressions for text previews.

`isolated` is the database default. Set `database` to `copy` and `copyFrom` to a test database file or consistent snapshot directory if you need more representative data. For a database that runs as a separate server, create a consistent test dump and restore it from the copied snapshot in the seed commands. Use `accounts` to choose `existing` or `create` per role. Creation uses the project's configured test-account command.

Most projects use Vire's temporary Git worktrees. A project with its own sandbox-internal provisioning can supply a `checkout` command in the capture image, plus its own `start` and `stop` commands. The checkout command gets the exact Git archive at `VIRE_SOURCE_ARCHIVE` and provisions it in the container's `/project` directory. The same offline capture and approval apply.

## CLI reference

```text
vire init
vire diff --branch BRANCH
vire diff --branch BRANCH --read-only --changed
vire record --branch BRANCH < record.json
vire record --branch BRANCH --author < author-record.json
vire check --branch BRANCH
vire capture plan --branch BRANCH
vire capture --branch BRANCH --wait
vire review --branch BRANCH
vire review --branch BRANCH --json
vire feedback --branch BRANCH
vire feedback --branch BRANCH --out NEW_DIRECTORY
vire export --branch BRANCH --out NEW_DIRECTORY
vire clean --branch BRANCH
```

Use `--base REF` to choose a different base. For changes still in the author's checkout, use `--working` with `diff`, `record`, and `check`. The independent pass's read-only diff command provides hunks and commit IDs. It carries no author records. On later rounds Vire keeps unchanged card IDs and their feedback, flags changed cards, and records removals. Vire recaptures changed card scenarios and reruns the visual sweep. A rebase recaptures every scenario and retains screenshot feedback where the masked image still matches.

`vire feedback` writes Markdown and JSON under the review folder. The optional output path creates a separate bundle. `vire export` writes an offline bundle. Open its `index.html` directly or attach the directory as an artifact. `vire clean` stops the branch's review page and removes its local material.

## Fixtures

Run `python3 fixtures/demo.py .proof/demo` to create two disposable Git repositories with local branches, synthetic data, tickets, and initial author records. Use `--no-author` to test reconstruction from a diff alone.

- The web project has `withdraw-requests` and `room-access`. The withdrawal branch intentionally omits an unrelated Help page change from the author record.
- The API-only project has `available-seats`. Its response is captured through the same product using only project config.

`go test ./...` covers Git fingerprints, uncommitted author drafts, round updates, the independent comparison, and selective capture. Set `GOOS` and `GOARCH` when cross-building. The same CLI code builds for macOS, Linux, and Windows. The desktop walkthrough is exercised on macOS. See [the fixture acceptance results](fixtures/PROOF.md).
