---
name: vire-record
description: Record Vire behavior changes, ticket decisions, states, data changes, and capture scenarios while implementing a change.
---
<!-- Installed by Vire -->

Run `vire diff --working`. For committed author records use `vire diff --branch BRANCH` and `vire record --branch BRANCH --author`. Use `vire schema record` for JSON input to `vire record --working`. Use exact hunk IDs from the diff. Keep each card ID stable across edits, use a stable behavior key such as `cancel-order`, and use the persisted map node ID for its surface.

In plain language, record what users did before and can do now, and the role, surface, and trigger. Record the cases the ticket left open, alternatives, and choices. Explain data changes, existing records, migrations and deletion. Link cards and checked states to replayable scenarios. Agent observations from diff analysis are inferred. Vire assigns verified status after a successful capture. See the review skill for scenario examples. For a hunk in a visible path with no user impact, record a dismissal with the specific reason.

Update the committed product maps when surfaces and triggers change. Run `vire check --working` before finishing. Claude Code runs the same check as a Stop hook. Fix missing coverage or explain the blocker to the user.
