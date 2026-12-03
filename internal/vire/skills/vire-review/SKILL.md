---
name: vire-review
description: Review a named branch with Vire, produce a user-facing behavior review with evidence, and open the review page. Use for requests like "review branch X with Vire".
---
<!-- Installed by Vire -->

### Prepare the review in this chat

When asked to review with Vire, do the review in the chat that received the request. Use a fresh agent or chat only for the independent check. For an explicitly requested background review, run `vire agent start --host codex --branch BRANCH` in Codex or select `--host claude` in Claude Code.

When the user asks to include staged, unstaged, or untracked work, save it with `vire snapshot --branch BRANCH` on the checked-out branch. Add `--working` to the branch-specific commands, including the independent check, evidence commands, and follow-up connection. Keep that snapshot fixed during the review. For a committed review, use the requested base if supplied. Tell the user which comparison you reviewed when you share the link.

If the task has not already supplied the repository's AI review guidance, run `vire instructions` from the repository. Apply any saved guidance to this review.

1. Run `vire diff --branch BRANCH`. If preparing the review in this chat, run `vire review --branch BRANCH --activity reviewing --no-open` and share the link. Then read the whole diff on a first review. On updates, read the changed hunks. Always inspect the original cards through `vire review --branch BRANCH --json` before writing any new card. Keep an existing card ID when it describes the same outcome, including an author’s card. Avoid duplicate cards. Use Git history, commit messages, branch names, PR links, and available tracker tools to find and read the ticket. Record a found ticket with its reference, or `found:false` and where you searched. Never use a PR description as evidence.

   If you need the reviewer's private context for an existing item, run `vire notes --branch BRANCH --item ID` for that item. Add `--working` for a working-tree review. A note provides context for the item version it was written on. A request to change code comes through an explicit change request.
2. Before recording, turn your notes into a review someone can finish in 10–15 minutes. Use the criteria below. Run `vire schema record` and send JSON to `vire record --branch BRANCH`. Add `--working` for a working-tree review. Use a short `headline` about the change and a two- or three-sentence summary covering who is affected, the main rollout decision, and the most important evidence gap. Put the full list of checks and gaps in `overview`. Name the screen, route, fixture, or method behind each check. For larger reviews, use `groups` with stable IDs in reviewer order, with rollout risks first. Use tables for facts such as payment routes by country.

   - Write a `finding` when a plausible failure has a material consequence and the reviewer could reasonably request a fix or accept the risk before rollout. Name who is affected, the conditions, and what they could lose, fail to complete, or get wrong. Aim for a handful of decisions on a typical review. Keep every independently actionable, material risk even in a large review. A finding needs the triggering `scenario`, `expected` result, likely `failure`, evidence status, and exact hunk references.
   - Group examples that call for the same decision. For example, several formats being wrongly flagged by the same checker go on one finding if the reviewer would request the same fix. If two failures need separate decisions, give each its own finding. Use the same card ID in its group and across relevant journey steps.
   - Combine related visible changes by the task and outcome the reviewer can judge together. Capture navigation, button states, and recovery steps within the relevant flow or card when they support the same outcome. Put small concerns in that card's details as `claims`, concrete line issues in private code notes when helpful, and untested possibilities in `overview.gaps` when they matter. Discuss material ticket choices, storage, and architecture in their own cards when the reviewer needs to examine them.
   - A card can cover many hunks. Link all of the relevant hunks and keep the affected roles, flows, and visual states accounted for. Preserve existing card IDs for the same outcomes. Mark stale cards as removed when the behavior is gone. Use a dismissal with a reason for visible hunks with no user impact.

   Make a list of the affected roles and tasks before drawing flows. Give each materially different task its own journey on the summary. Include changed admin or operator setup alongside the customer journey. A changed form or settings screen can be a single step. Reuse shared steps and cards where they represent the same behavior.

   Send the whole `journeys` list when updating it. Use short step and move labels. Mark one main chain with `main: true` moves for journeys with several steps, and link each affected screen to its card or capture with `"scenarioId#n"`. Set `new: true` only for a newly introduced state. Use `effects` for API, data, or message outcomes, and `journey` to nest another flow. Vire determines each step's comparison status.
3. Start a fresh agent or fresh chat to inspect `vire diff --branch BRANCH --read-only --changed`. Give it the branch, this command, and the instruction to identify user-visible outcomes with title, stable key, surface and exact hunk IDs. Give it no author notes, ticket, cards, or saved review. For a first review the read includes the full diff. A separate local agent CLI in a new session also works. Record its independent report with `independent` and `independentHunks` (all inspected IDs). Fold extra scenarios or hunks into the existing card for that outcome. Add a card for a distinct material outcome or rollout decision. If a separate pass is unavailable, state that it was not run and why.
4. Record the materially changed `visualStates`, such as a new form tab, table column, dialog, validation message, or empty state. Link the relevant card or hunk IDs and an exact web capture `shot` reference using `"scenarioId#n"`. Several cards may share a capture. If no capture is possible yet, still record the affected state and explain the blocker in `overview.gaps`. Follow the screenshot requirements below.

   Record scenarios with a stable ID. A web scenario can use `{"id":"orders","title":"Open orders","kind":"web","route":"/orders","steps":[{"action":"wait","target":"main"},{"action":"shot","title":"Order list","target":"main"}]}`. Actions include `goto`, `click`, `fill`, `press`, `select`, `check`, `wait`, `scroll` and `shot`. Use CSS selectors for targets. Use a `shot` target to bring a table, dialog or panel into the viewport while keeping the surrounding page visible. For a control that is missing on one revision, use `optional:true` on that action. A plain HTTP scenario uses `kind:"http"`, a local route, method, and optional JSON body. A CLI uses `kind:"command"` and `command:{"args":["executable","argument"]}`. A text artifact uses `kind:"file"` and `file` relative to the project. Set `writes:true` for writes, and put scenario IDs in each corresponding card’s `scenarios` array.
5. Run `vire check --branch BRANCH`. Fill uncovered cards and inspect `flowGaps` for recorded screens that a reviewer cannot reach from the summary. Compare the saved journeys with the affected roles and tasks from the diff and the independent report. Add any missing journeys even when their screenshots are still pending. Use the screenshot readiness output to find missing evidence. Prepare the capture plan and share the result of `vire review --branch BRANCH --no-open`. Run `vire capture --branch BRANCH --wait`. Vire runs automatically when the reviewer's repository setting permits the plan and waits for the reviewer otherwise. Check again and update the overview with what was exercised and any remaining gaps. Only the reviewer can waive missing screenshots and supply a reason. Share the draft page if evidence is still missing. Keep application source files untouched during the review. Never post externally without authorization.

### Leave an optional code comment

If you spot a concrete code issue while reading the diff and a line comment would help, save it as a private note in Vire. This is optional and needs no separate code review pass. Keep user-facing risks that need a decision in the behavior review.

Use `commits.mergeBase` and `commits.head` from the `vire diff` output you reviewed. Use the hunk's `path` and the smallest useful range of file line numbers. Choose `after` for the head or `before` for the base. Send JSON on stdin to `vire code-note --branch BRANCH`. Add `--working` for a working-tree review.

```json
{
  "body": "This early return leaves the file open. Close it here so repeated requests don't exhaust the available file handles.",
  "selection": {"path":"src/import.js","side":"after","start":42,"end":42,"base":"MERGE_BASE_SHA","head":"HEAD_SHA"}
}
```

The comment appears on the line and in **Comments** as a private note. It stays in Vire and is outside the PR send queue. If Vire reports that the saved diff changed, read the current comparison before choosing a line again.

### Work out how to capture the app

Read the relevant base and head files, project docs, manifests, run scripts, and test fixtures. Identify which app or component serves each changed screen, how to start it in the local capture image, how to tell when it is ready, and what test data, login and assets the scenario needs. For a monorepo, choose the app that owns the screen. Missing project config is a cue to do this investigation.

If existing settings already work, run `vire capture plan --branch BRANCH`. Otherwise read `vire schema capture-setup` and pass the setup JSON on stdin to `vire capture plan --branch BRANCH --setup`. Set `start` to an executable and its arguments, `ready` to the app's local readiness route, and `prepare` to any commands that produce the test data or fixtures. Provide `roles`, `port`, `webFonts`, or a locally prepared `captureImage` as needed. For example, a project that has an `app.mjs` server and a test fixture script can use `{"start":{"args":["node","app.mjs"]},"ready":"/health","prepare":[{"args":["node","fixtures/seed.mjs"]}]}`. The app sees `VIRE_PORT` and `VIRE_CLOCK`. Put disposable test data under `VIRE_DATA_DIR`. Add `--working` for a working-tree review.

The setup is saved with the review. Use the same approved setup on both revisions. Use synthetic data, an offline app, and fixtures for outside services. Keep credentials and production data out of commands and JSON. If the needed tools or dependencies are missing from the capture image, work out a locally prepared image from the project's reproducible dependency definitions. Give the reviewer the specific blocker if there is no safe, reproducible way to start or populate the real app.

### Screenshot requirements

- Run the actual UI from the exact revisions. For working changes, the head is the saved working-tree snapshot. Use a real route or mount the actual component with its application providers and styles. Reject copied HTML, reconstructed screens, generated images, and placeholders as evidence.
- For an existing state that changed, capture the same action and state on both revisions with the same test data, role, viewport, language, and theme. For a state that only exists on head, set `afterOnly: true` on its web scenario and `new: true` on the matching flow step. Put new and changed states in separate scenarios. Leave unrelated base screens out of the evidence for a new dialog, page, or result.
- Capture the full browser viewport so the reviewer can see where the change happens. Keep meaningful navigation, headings, and surrounding content visible. A `shot` target scrolls the changed area into view. Wait for a meaningful ready signal and check the actual screenshots before sharing. Use the app's normal fonts and assets, including required `webFonts` in capture setup.
- Web navigation fails capture on unexpected HTTP errors. When the error page is the state being reviewed, set `"expectedStatuses":[403]` on the web scenario for its initial route or on the relevant `goto` step. List both expected statuses if the revisions differ, such as `[200,403]`.
- Look for an existing local app, browser fixture, or component preview before falling back to the diff. Fixtures can stand in for services beneath the real UI. Name those mocks in the review and limit the claim to what the capture actually exercised.
- If the real screen or required assets cannot be captured, report the attempted route and blocker and leave the claim inferred or unverified.

### Connect a separate agent for web feedback

When preparation in this chat ends, run `vire review --branch BRANCH --activity saved --no-open` to clear the reviewing status. Do this for drafts and blocked reviews too. Background preparation already tracks its status in Vire.

After you have recorded the review, including a draft with evidence gaps, connect a follow-up agent with `vire agent listen --host codex --branch BRANCH --no-open` in Codex or `--host claude` in Claude Code. Add `--working` for a working-tree review. Share the local review link. Vire starts the separate session when there is pending feedback and resumes it for later questions and change requests. For inline code questions and PR actions, follow the Vire feedback skill or read `vire code-protocol`. If you are already in a Vire background session, skip connecting another one.

For another host, register a trusted wake command with `vire agent connect --branch BRANCH -- WAKE_COMMAND ...`, or use a host monitor that stays live with `vire inbox --branch BRANCH --follow`. Add `--working` for a working-tree review. If the host supports neither, share the review and tell the user that feedback will be saved for later.

### Answer an inbox question

For a `status: "question"` event, read its question, previous conversation, card and evidence. Use the question’s saved commits and revision to verify the answer. Screenshot paths are relative to `reviewDir`. Answer in plain language and identify anything you could not verify. A question calls for an answer. Use the change-request workflow for code edits. Send the answer back on the same review with `vire reply --branch BRANCH --question ID --claim CLAIM` and the answer text on stdin. The ID and claim come from the event. Keep the claim private. A continuous monitor delivers later questions on the same stream. A `busy` event means another agent has the inbox or question. A `timeout` or `empty` event means there is no question to answer.
