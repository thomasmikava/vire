---
name: vire-feedback
description: Read reviewer feedback from Vire and act on it when asked to address an existing review.
---
<!-- Installed by Vire -->

Run `vire feedback --branch BRANCH --out NEW_DIRECTORY`. Read both the Markdown and JSON. Follow the card revision and the image hash or rectangle to locate the affected behavior. If the branch has moved, check the current diff and distinguish actions still relevant from historical feedback. Implement requested changes and explain answers to questions in plain language. Refresh the review with the review skill so unchanged cards keep their history. When explicitly authorized to post PR comments, use your existing PR tools and post only items that belong on the PR, with their relevant locations.
