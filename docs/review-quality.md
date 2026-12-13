# How Vire checks a review

A screenshot can be ready while the review still has unanswered questions. Run `vire check --branch BRANCH` for the missing changes, screenshot readiness, editing suggestions and `quality`. During development, `--coverage-only` still checks just the changes that need cards or a reason for dismissal.

## Plan the evidence

Give a fresh reader the read-only diff first. Ask it to identify affected tasks, plausible release problems, exceptions and the smallest tests that would settle them. Keep that reader available for a second look later. The primary reviewer checks the project’s own guidance, history and linked requirements, then writes the cases in the project’s vocabulary.

Start with the question that would settle the headline. Vire reports the first check on the first item with checks in reading order as `quality.main`. Record the opening card, its scenario and this question as soon as they are clear. Run the approved capture while writing the remaining items. Each behavior, data change, state and finding needs a question. Include a decision if its outcome is presented as tested. The following fragments assume a card named `import` with a `repeat-import` scenario.

```json
{
  "checks": [
    {
      "id": "duplicate",
      "card": "import",
      "question": "How many copies remain after the same file is imported twice?",
      "scenario": "repeat-import"
    }
  ]
}
```

One scenario may answer multiple questions. A successful first import is a useful control but cannot answer the question about a repeat import. Compare the same task on both revisions. If the task cannot be exercised, give a specific `gap` and keep the card inferred or unverified. For a blocked main check, also give an `attempt` describing what you tried and what prevented a direct result. Order each item's gaps by consequence. The first is visible on the item and all are in Technical details.

Consider screens that use a changed service even when their own files stayed the same. Record `screen: true` on the relevant independent finding. Link the affected card in `visualStates` with the decisive screenshot first. A command reporting browser behavior cannot serve as a screenshot. For a new screen with no comparable action, explain why in `newState` on its head-only check.

If an existing screen can safely be tested only on the updated version, give the reason in `beforeUnavailable` on its isolated web scenario. Omit `afterOnly`. Link the screenshot normally. Use it to support a claim describing what you observed, without `answers`. Keep the comparison as a gap. Vire labels the image **Updated version only** and keeps the missing comparison in the draft. To complete it, remove the reason when the original version becomes testable, run both sides and check the result.

Omit `checks` on incremental edits to retain the plan. Supplying it replaces the list. For each independent outcome, use `card` to link its item if the ID differs from the key. Add `concern` for a material exception and `check` for the corresponding test. Use `dismissed` with a specific reason if the outcome does not apply.

## Read the actual results

A successful capture attaches the artifact. Inspect it before claiming an outcome. Include a claim like this in the complete updated card.

```json
{
  "text": "Importing the file twice now saves one copy instead of two.",
  "status": "verified",
  "answers": "duplicate",
  "evidence": ["capture:repeat-import"],
  "example": true
}
```

Only a current result from the planned scenario can answer the check. Cite that artifact in the card’s `evidence` too. Omit `answers` for controls or other supporting facts. Reusing the same current result on a second item still requires a separate interpretation. Set the card’s own status after checking the whole outcome. Show an example alongside the explanation for a risk, product decision, data change or flagged exception. A measured result can serve as the example. Label hypothetical cases as inferred or unverified.

Vire warns when a selected screenshot pair or the main text result is identical. Check whether the output shows the effect under review. Sometimes a match is the desired result. If the comparison stopped at setup, try the affected action. When a full task is unavailable, a permitted smaller comparison with the actual component can establish part of the result. Say exactly where it stops.

## Explain secondary effects

Write one report. If a consequence calls for its own decision, give it a separate item. Otherwise, keep it on the task it affects. For example, a tool that sorts equal scores by submission time may change which row a spreadsheet picks.

```json
{
  "effect": "A spreadsheet that uses the first row may pick a different winner.",
  "text": "If two entries both score 90, the earlier submission now appears first. This only affects tied scores.",
  "status": "inferred"
}
```

The claim’s `effect` is visible in both modes. Its `text` appears in Detailed or when the reviewer chooses **Explain this item**. Both statements share the same status and evidence. Keep the main example in a separate claim with `example: true`. Use the card’s optional `explanation` for additional reasoning. Leave routine checks in supporting claims. A simple change can stand on its own.

## Read the finished report

Read the summary, titles and each item in Concise. Verify that every material exception, risk and decision is understandable there. In Detailed, check that the extra explanation adds a useful reason, example or condition. Name simulations in the visible example. Remove jargon, repeated sentences and any conclusions that go beyond the observed result.

Run `vire check`. Resolve the issues and give the independent reader the finished report, the evidence and `quality.revision`. Ask for specific omissions and corrections. Have it recheck relevant edits. When it has reviewed the final version, record `{"finalPass":{"revision":"REVISION"}}` separately with `vire record`. If an independent pass was impossible, add an `unavailable` reason inside `finalPass`. Vire checks the recorded revision and references. Your agent is responsible for actually obtaining an independent reading and judging what the evidence proves.

Run `vire check --branch BRANCH --final`. A pending check exits with code 2. A complete review has no outstanding requirements. A limited review has explicit constraints, such as an untested outcome, a reviewer waiver or an unavailable reader. Share those constraints with the review link. Changing the report, comparison or evidence requires another reading. Marking an item reviewed and leaving feedback do not.
