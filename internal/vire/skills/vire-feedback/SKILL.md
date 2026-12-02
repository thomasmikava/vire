---
name: vire-feedback
description: Read reviewer feedback from Vire and act on it when asked to address an existing review.
---
<!-- Installed by Vire -->

Run `vire inbox --branch BRANCH` to pick up saved questions. Follow the review skill’s “Answer an inbox question” instructions. Continue until the inbox reports `empty` or another agent has it `busy`. Replies appear on the review card.

When Vire wakes you to answer questions, use the requested branch and finish the turn after draining the inbox. This leaves the reviewing session ready for its next wake. Follow the implementation workflow below when the user asks you to address requested changes.

Run `vire feedback --branch BRANCH --out NEW_DIRECTORY`. Read both the Markdown and JSON. Follow the card revision and the image hash or rectangle to locate the affected behavior. If the branch has moved, check the current diff and distinguish actions still relevant from historical feedback. Implement requested changes and preserve each question’s answer on the review card. Refresh the review with the review skill so unchanged cards keep their history. When explicitly authorized to post PR comments, use your existing PR tools and post only items that belong on the PR, with their relevant locations.
