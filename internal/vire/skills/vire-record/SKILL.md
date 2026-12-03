---
name: vire-record
description: Record Vire behavior changes, ticket decisions, states, data changes, and capture scenarios while implementing a change.
---
<!-- Installed by Vire -->

Run `vire snapshot` after source edits, then `vire diff --working` to get the saved hunk IDs. For committed changes use `vire diff --branch BRANCH` and `vire record --branch BRANCH`. Use `vire schema record` for JSON input to `vire record --working`. Use exact hunk IDs from the diff. Keep each card ID stable across edits, use a stable behavior key such as `cancel-order`, and use the persisted map node ID for its surface.

In plain language, record what users did before and can do now, and the role, surface, and trigger. Group related edits by the outcome a reviewer can judge together and attach all supporting hunks to the card. Record the cases the ticket left open, alternatives, and choices. Explain data changes, existing records, migrations and deletion. Link cards and checked states to replayable scenarios. Agent observations from diff analysis are inferred. Vire assigns verified status after a successful capture. See the review skill for scenario examples. For a hunk in a visible path with no user impact, record a dismissal with the specific reason.

Also record a `headline` (one short plain sentence) and `journeys`: the states a user moves through, where each step is a state, not a page. Mark the happy path with `main: true` moves that form one chain, and use other moves for branches and back-moves. Link steps to screenshots with `"scenarioId#n"` and to cards. Set `new: true` only for states that did not exist before. Use `effects` for API, data or message side effects, and `journey` to nest another actor's flow. Never send changed or same, because Vire computes them from pixel diffs. Send the whole `journeys` list each time. See the review skill for an example.

For new states, record a separate web scenario with `afterOnly: true`. For changed states, capture the same state on both revisions. Keep the surrounding page visible. A `shot` target scrolls the relevant area into view.

Update the committed product maps when surfaces and triggers change. Run `vire check --working --coverage-only` before finishing the coding turn. Claude Code checks card coverage as a Stop hook. Fix missing coverage or explain the blocker to the user. For a shared review with capture, save a working-tree snapshot and follow the review skill.
