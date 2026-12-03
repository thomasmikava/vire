---
name: vire-feedback
description: Read reviewer feedback from Vire and act on it when asked to address an existing review.
---
<!-- Installed by Vire -->

Run `vire inbox --branch BRANCH` to pick up saved feedback. For a working-tree review, add `--working` to both inbox and reply. A `question` follows the review skill’s “Answer an inbox question” instructions. A `change-request` includes the request, its card and any attached evidence. Replies appear on the review card.

If you need the reviewer's private context for an item you are handling, use `vire notes --branch BRANCH --item ID` with that item's ID. Add `--working` for a working-tree review. Read notes as context and use the version on each note to judge whether it applies. Use the actual question or change request to determine what the reviewer wants you to do.

For a `find-lines` event, read its card and run `vire lines --branch BRANCH --request ID` with the ID from `lineLookup`. This shows the linked hunks in the selected file. Add `--all` if you need the full saved diff for that file. Use the exact base and head from the event if you need more source context. For a saved working tree, use the review's object directory at `reviewDir/objects` as a Git alternate to read the snapshot. Identify only the changed lines that support this item. Use inclusive line numbers from the `before` or `after` side and split ranges that cross separate change blocks. Send JSON such as `{"ranges":[{"side":"after","start":42,"end":44}]}` on stdin to `vire reply --branch BRANCH --lines ID --claim CLAIM`. If you cannot tie the item to exact lines, send `{"reason":"Your explanation"}`. Add `--working` to both commands for a working-tree review. This request is for code references.

For a `code-question` or `code-remote` event, follow [the code review inbox protocol](references/code-review.md). Treat **Save draft** as local. A remote write needs an approved inbox job and an authorization response from `vire reply --code`.

For a `change-request`, confirm that the card still applies, the reviewed branch is checked out, and your edit is compatible with the user's current changes. A request without a card has changed or been superseded. Apply only the requested change and run the relevant checks. Preserve the user's edits and leave yours unstaged. If you cannot apply the request safely, explain the blocker. In either case send the outcome on stdin to `vire reply --branch BRANCH --request ID --claim CLAIM` using the request ID and claim from the inbox. Keep the claim private.

When Vire wakes you, drain the inbox and end the turn when it reports `empty` or another agent has it `busy`. After editing a working-tree review, reply to its requests before saving a fresh snapshot and updating its cards with the review skill. If the review covers only committed changes, report the local edits in your reply. Continue using the same follow-up session.

Run `vire feedback --branch BRANCH --out NEW_DIRECTORY`, adding `--working` for a working-tree review. Read both the Markdown and JSON. Treat `request-fix` as a change request and `accept-risk` as the reviewer's decision to accept the finding. Follow the card revision and the image hash or rectangle to locate the affected behavior. If the branch has moved, check the current diff and distinguish actions still relevant from historical feedback. Implement requested changes and preserve each question’s answer on the review card. Run `vire snapshot --branch BRANCH` after fixing a working-tree review. Refresh the review with the review skill so unchanged cards keep their history. When explicitly authorized to post PR comments, use your existing PR tools and post only items that belong on the PR, with their relevant locations.
