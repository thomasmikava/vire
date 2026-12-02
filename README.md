# Vire

Vire gives a team lead a review of what a branch changes for users. The review shows behavior, screenshots, decisions and data changes in plain language. It runs locally. Your own coding agent reads the diff and ticket, writes the cards, and starts the independent pass. The Vire binary accepts those records, checks coverage, captures evidence, and serves the review.

## Start a review

Build the macOS binary and put it on your PATH. Git is the only dependency for diff and review commands. Evidence capture also needs a local Docker-compatible engine and a prepared image.

```sh
go build -o bin/vire ./cmd/vire
docker build -t vire-capture:dev .
```

In the project, run `vire init` once. Open a chat in that project and ask **“review branch BRANCH with Vire”**. The chat prepares the review and works out how to capture the real app. You approve the capture plan on the review page before the app runs. With the local Codex or Claude Code CLI, a separate agent handles questions and change requests from the page. Once you finish a round, the page defaults to newly changed material when the agent refreshes the branch.

`vire init` installs the four Vire skills into the agent directories already present at the repo root. Create `.agents/` for Codex or `.claude/` for Claude Code before running init if you want to add that host. When `.claude/` is present, init also adds a Stop hook that asks for missing records on configured paths. An agent without hooks can run the same check. Vire has no service integrations for ticket lookup or for posting PR comments.

## Set up capture

`vire schema capture-setup` describes the settings an agent can supply for one review. Send them as JSON on stdin to `vire capture plan --setup`. Vire saves them with the review, uses them on both revisions, and requires a fresh approval when the plan changes. The setup can use project defaults and add masks and redactions. The reviewer controls database copies, accounts, and outside services.

`vire schema config`, `vire schema flow`, `vire schema record`, and `vire schema review` describe the other JSON formats. The checked-in fixtures include full project examples.

Records can also carry a `headline` (one plain sentence) and `journeys`: the states a user moves through, with a happy path, branches, screenshots, cards and side effects. The review page opens on a Summary with the flow canvas. Each change below it has Side by side, Swipe and Pixel diff views, and the reviewer can Approve, Ask a question or Request a change. Vire computes changed and same states from pixel diffs.

| File | Contents |
| --- | --- |
| `.vire/config.json` | Optional project defaults for review scope and reusable capture settings. |
| `.vire/flows/*.json` | Committed product maps with stable surface IDs. Use one map per product area and link larger areas through nested maps. |
| `.vire/config.local.json` | Ignored reviewer choices for database copies, account creation, and approved services. |
| `.vire/reviews/` | Ignored branch reviews, screenshots, feedback, and temporary checkouts. |

Commands are JSON argument arrays, with optional per-OS arrays. The built-in capture runner uses Linux containers on every desktop OS. Derive a project image from the Vire image to add the project's runtime and prepared dependencies. The runtime has Playwright's pinned Chromium headless shell. Capture launches the image by its local content ID and runs with a loopback-only network. Vire can expose a local HTTP relay for each reviewer-approved HTTPS test destination. Use the URL of that relay in the app's test config. Local catchers can run inside the sandbox.

The start and seed commands receive `VIRE_PORT`, `VIRE_DATA_DIR`, `VIRE_COMMIT` and `VIRE_CLOCK`. Place persistent test data beneath `VIRE_DATA_DIR`. Each scenario attempt gets its own test data. Save browser sessions on a per-revision, per-role basis during a run. Login steps can read named test secrets through `passEnv`. A role that requires a second login step needs either a test-only switch or a configured `totp` step with a test-account secret. The screenshots mask configured selectors, password inputs, and `data-vire-mask` elements. Set `webFonts` to required CSS font strings such as `"400 16px Montserrat"`. Capture reports a runtime failure if a configured web font cannot load. The `redact` field accepts regular expressions for text previews.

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
vire snapshot --branch BRANCH
vire capture plan --branch BRANCH
vire capture plan --branch BRANCH --setup < setup.json
vire capture --branch BRANCH --wait
vire review --branch BRANCH
vire review --branch BRANCH --json
vire reviews
vire agent listen --host codex --branch BRANCH --no-open
vire agent listen --host claude --branch BRANCH --no-open
vire inbox --branch BRANCH --follow
vire inbox --branch BRANCH --wait
vire agent status --branch BRANCH
vire agent connect --branch BRANCH -- WAKE_COMMAND ...
vire agent disconnect --branch BRANCH
vire reply --branch BRANCH --question ID --claim TOKEN < answer.txt
vire reply --branch BRANCH --request ID --claim TOKEN < reply.txt
vire lines --branch BRANCH --request ID
vire reply --branch BRANCH --lines ID --claim TOKEN < ranges.json
vire notes --branch BRANCH --item ID
vire feedback --branch BRANCH
vire feedback --branch BRANCH --out NEW_DIRECTORY
vire export --branch BRANCH --out NEW_DIRECTORY
vire clean --branch BRANCH
```

Use `--base REF` to choose a different base. Run `vire snapshot --branch BRANCH` to save staged, unstaged, and non-ignored untracked changes from the checked-out branch. Use `--working` with diff, record, check, review, capture, and feedback commands to work on that review. Use `record --working --reviewer` to preserve the original author declarations. **Refresh snapshot** in Changed files or rerun `vire snapshot` after fixes. The independent pass's read-only diff carries hunks and commit IDs. Vire keeps unchanged cards and feedback, flags changed cards, and records removals. It recaptures changed scenarios and reruns the visual sweep. A rebase recaptures every scenario and retains screenshot feedback where the masked image still matches.

Quick Review opens on rollout findings and evidence gaps. Reviewers can request a fix or accept the risk on each finding. `vire check` reports missing screenshot evidence for changed visual states and exits with a draft status while required captures are missing. Reviewers can see the affected states, review the draft, and explicitly waive missing evidence with a reason. Use `vire check --coverage-only` for the coding-time card check.

`vire check` also reports `flowGaps` when a recorded changed screen has no link from a summary flow. The skill uses this list to check that each affected role and task is represented.

`vire reviews` opens your saved reviews. The home page groups them by Git repository and shows linked worktrees in their own sections, even when they live elsewhere on disk. It shows when each review was last saved or whether it is currently being prepared. Click the branch name in the header to open the list from a live review. All live reviews use the same local server on port 41851. Their URLs stay the same as branches update or the server restarts. `vire clean` removes one review. Use `--working` to select its working-tree review.

The Vire skill prepares the review in the chat that received the request. After recording the review, `vire agent listen` connects a separate session for questions and change requests from the page. Vire starts that session on the first pending item and resumes it for later feedback. Use `--working` for a working-tree review and `--no-open` to print the link. For explicitly requested background preparation, use `vire agent start`. The [Codex CLI](https://learn.chatgpt.com/docs/non-interactive-mode) and [Claude Code CLI](https://code.claude.com/docs/en/headless) supply the session launch and resume commands.

From a repository's menu on the reviews page, choose **AI review instructions** to save local guidance for Vire's AI reviewer. Vire reads it for preparation and follow-up turns. Other agents can read it with `vire instructions` from the repository. Each worktree's menu offers **Copy absolute path** and **Delete all reviews** for that checkout.

`vire inbox` delivers a question or change request as a JSON line, with the card, evidence, and earlier replies. Use `--follow` to stream events or `--wait` for one event. `vire reply` places the agent's response in the card conversation. The page keeps feedback queued if the agent is disconnected.

For other agent hosts, register a trusted local wake command for the saved agent session. The connection applies to one review and survives restarts. Connecting can deliver feedback already waiting. Disconnecting stops future wakes. Vire runs the command from the repository root with `VIRE_REVIEW_ROOT`, `VIRE_REVIEW_BRANCH`, and `VIRE_WAKE_EVENT` in its environment. The wake event identifies the feedback, and the agent reads it through the inbox.

For a saved [Codex CLI session](https://learn.chatgpt.com/docs/developer-commands?surface=cli) or [Claude Code session](https://code.claude.com/docs/en/cli-reference), set `SESSION_ID` to the exact session ID. Set `PROMPT` to an instruction to read the Vire feedback skill and handle queued feedback for `BRANCH`, using that branch’s name in the instruction. The session needs permission to run `vire inbox` and `vire reply` in this repository. Use the command for your agent.

```sh
vire agent connect --branch "$BRANCH" -- codex exec --sandbox workspace-write resume "$SESSION_ID" "$PROMPT"
vire agent connect --branch "$BRANCH" -- claude -p --resume "$SESSION_ID" "$PROMPT"
```

`vire feedback` writes Markdown and JSON under the review folder. The optional output path creates a separate bundle. `vire export` writes an offline bundle. Open its `index.html` directly or attach the directory as an artifact.

Use **Add note** on a review item for private context. Notes stay with the item and its version in the local review. The agent can look up an item's notes on demand with `vire notes`, using `--working` for a saved working tree. Questions and change requests use the separate feedback inbox.

Use **Find exact lines** in an item's code view to ask the agent to narrow the selected file's linked changes. The request starts in the same inbox as questions. Vire reuses the result while the item revision and file diff still match.

## Fixtures

Run `python3 fixtures/demo.py .proof/demo` to create two disposable Git repositories with local branches, synthetic data, tickets, and initial author records. Use `--no-author` to test reconstruction from a diff alone.

- The web project has `withdraw-requests` and `room-access`. The withdrawal branch intentionally omits an unrelated Help page change from the author record.
- The API-only project has `available-seats`. Its response is captured through the same product using only project config.

`go test ./...` covers Git fingerprints, uncommitted author drafts, round updates, the independent comparison, and selective capture. Set `GOOS` and `GOARCH` when cross-building. The same CLI code builds for macOS, Linux, and Windows. The desktop walkthrough is exercised on macOS. See [the fixture acceptance results](fixtures/PROOF.md).
