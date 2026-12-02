# Vire

Vire gives a team lead a review of what a branch changes for users. The review shows behavior, screenshots, decisions and data changes in plain language. It runs locally. Your own coding agent reads the diff and ticket, writes the cards, and starts the independent pass. The Vire binary accepts those records, checks coverage, captures evidence, and serves the review.

## Start a review

Build the macOS binary and put it on your PATH. Git is the only dependency for diff and review commands. Evidence capture also needs a local Docker-compatible engine and a prepared image.

```sh
go build -o bin/vire ./cmd/vire
docker build -t vire-capture:dev .
```

In the project, run `vire init` once. Open a chat in that project with an agent and ask it to set up Vire. Confirm the config it proposes. Ask **“review branch BRANCH with Vire”**. With the local Codex or Claude Code CLI, the skill hands off to a dedicated reviewer and returns the review URL while that reviewer works. The first capture, and any change to its plan, needs your approval on the review page. Ask questions on a review card and read the dedicated reviewer’s replies there. Once you finish a round, the page defaults to newly changed material when the agent refreshes the branch.

`vire init` installs the four Vire skills into the agent directories already present at the repo root. Create `.agents/` for Codex or `.claude/` for Claude Code before running init if you want to add that host. When `.claude/` is present, init also adds a Stop hook that asks for missing records on configured paths. An agent without hooks can run the same check. Vire has no service integrations for ticket lookup or for posting PR comments.

## Set up capture

`vire schema config`, `vire schema flow`, `vire schema record`, and `vire schema review` describe the JSON formats. The checked-in fixtures include full project examples.

Records can also carry a `headline` (one plain sentence) and `journeys`: the states a user moves through, with a happy path, branches, screenshots, cards and side effects. The review page opens on a Summary with the flow canvas. Each change below it has Side by side, Swipe and Pixel diff views, and the reviewer can Approve, Ask a question or Request a change. Vire computes changed and same states from pixel diffs.

| File | Contents |
| --- | --- |
| `.vire/config.json` | Base branch, user-visible path patterns, capture image, startup and readiness, seed commands, roles, viewports, locales, clock, masks, and key screens for the visual sweep. |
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
vire capture plan --branch BRANCH
vire capture --branch BRANCH --wait
vire review --branch BRANCH
vire review --branch BRANCH --json
vire reviews
vire agent start --host codex --branch BRANCH --no-open
vire agent start --host claude --branch BRANCH --no-open
vire inbox --branch BRANCH --follow
vire inbox --branch BRANCH --wait
vire agent status --branch BRANCH
vire agent connect --branch BRANCH -- WAKE_COMMAND ...
vire agent disconnect --branch BRANCH
vire reply --branch BRANCH --question ID --claim TOKEN < answer.txt
vire feedback --branch BRANCH
vire feedback --branch BRANCH --out NEW_DIRECTORY
vire export --branch BRANCH --out NEW_DIRECTORY
vire clean --branch BRANCH
```

Use `--base REF` to choose a different base. For changes still in the author's checkout, use `--working` with `diff`, `record`, and `check`. The independent pass's read-only diff command provides hunks and commit IDs. It carries no author records. On later rounds Vire keeps unchanged card IDs and their feedback, flags changed cards, and records removals. Vire recaptures changed card scenarios and reruns the visual sweep. A rebase recaptures every scenario and retains screenshot feedback where the masked image still matches.

`vire reviews` opens the list of reviews you have opened, grouped by repository. Click the branch name in the header to open the list from a live review. All live reviews use the same local server on port 41851. Their URLs stay the same as branches update or the server restarts. `vire clean` removes the selected review and its entry in the list.

`vire agent start` queues preparation on the shared Vire server and opens the review page. Use `--no-open` to get the URL without opening the browser. The reviewer runs in a separate saved session with your installed agent's login and permissions. When a question arrives, Vire resumes the same session for a reply turn. A new review request after the branch has moved queues an update with the same reviewer. The page shows whether the background reviewer is preparing or paused. You can rerun `vire agent start` to retry a paused review, or disconnect the reviewer to stop future turns. The [Codex CLI](https://learn.chatgpt.com/docs/non-interactive-mode) and [Claude Code CLI](https://code.claude.com/docs/en/headless) supply the session launch and resume commands.

From a repository's menu on the reviews page, choose **AI review instructions** to save local guidance for Vire's AI reviewer. Vire reads it for preparation and follow-up turns. Other agents can read it with `vire instructions` from the repository. **Delete all reviews** removes the repository's listed reviews after confirmation and preserves its review instructions.

`vire inbox` delivers a pending question as a JSON line, with the original card revision, evidence, and earlier replies on the card. Use `--follow` with an agent monitor that can receive repeated events in the reviewing chat. A plain shell can use `--wait` to wait for one question. `vire reply` places the answer in the local card conversation. The page shows **No agent connected** when neither a listener nor a wake connection is available, and keeps saved questions queued.

For follow-ups after the chat goes idle, register a trusted local wake command for the exact saved agent session. The connection is specific to the repository and branch and survives review server restarts. Connecting can deliver questions already waiting. Disconnecting stops future wakes. Vire runs the chosen command from the repository root with `VIRE_REVIEW_ROOT`, `VIRE_REVIEW_BRANCH`, and `VIRE_WAKE_EVENT` in its environment. A wake event contains a question identifier. The reviewing agent reads the saved question through the inbox and uses its existing agent login and permissions.

For a saved [Codex CLI session](https://learn.chatgpt.com/docs/developer-commands?surface=cli) or [Claude Code session](https://code.claude.com/docs/en/cli-reference), set `SESSION_ID` to the exact session ID. Set `PROMPT` to an instruction to read the Vire feedback skill and answer queued questions for `BRANCH`, using that branch’s name in the instruction. The session needs permission to run `vire inbox` and `vire reply` in this repository. Use the command for your agent.

```sh
vire agent connect --branch "$BRANCH" -- codex exec --sandbox workspace-write resume "$SESSION_ID" "$PROMPT"
vire agent connect --branch "$BRANCH" -- claude -p --resume "$SESSION_ID" "$PROMPT"
```

`vire feedback` writes Markdown and JSON under the review folder. The optional output path creates a separate bundle. `vire export` writes an offline bundle. Open its `index.html` directly or attach the directory as an artifact.

## Fixtures

Run `python3 fixtures/demo.py .proof/demo` to create two disposable Git repositories with local branches, synthetic data, tickets, and initial author records. Use `--no-author` to test reconstruction from a diff alone.

- The web project has `withdraw-requests` and `room-access`. The withdrawal branch intentionally omits an unrelated Help page change from the author record.
- The API-only project has `available-seats`. Its response is captured through the same product using only project config.

`go test ./...` covers Git fingerprints, uncommitted author drafts, round updates, the independent comparison, and selective capture. Set `GOOS` and `GOARCH` when cross-building. The same CLI code builds for macOS, Linux, and Windows. The desktop walkthrough is exercised on macOS. See [the fixture acceptance results](fixtures/PROOF.md).
