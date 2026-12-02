# Vire product requirements

## Product and agent workflow

- Help a reviewer understand what a change does to users, screens, and stored data. Use plain language and keep source code behind an explicit action.
- Ship a standalone CLI, a local review page, and skills. The user's agent reads the diff and ticket, describes the change, finds a repeatable capture setup, and runs an independent pass. The CLI handles Git, checks, capture, storage, and exports. Vire requires zero model credentials.
- Keep project knowledge in the repository, its approved capture setup, and the agent's investigation. Support reviews of branches that were developed without Vire. Use the same skills for Codex and Claude Code and expose every workflow through the CLI for other agents. Use the same card coverage check in the Claude Code stop hook and in agents that run the check directly.
- Prepare the review in the chat where the user asks for it. Use a separate agent for the independent check. After preparation, connect a separate session for questions and change requests from the page. Start that session on the first pending item and reuse it for later feedback. Allow background preparation when the user explicitly asks for it.
- Build from one Go codebase with the review page embedded. Test macOS first and keep Windows and Linux builds possible. Target a review page load under two seconds and a typical capture under five minutes.

## Repositories and saved reviews

- Use one local review server with stable review links. The **Vire** logo opens the home page. Let reviewers switch between saved reviews from the review page.
- Give each Git repository a separate container with a clear header. Group its linked worktrees under that repository even when they live elsewhere on disk. Give each checkout its own menu for **Copy absolute path** and **Delete all reviews**.
- Scope individual deletion to the selected review, including when a committed review and a working-tree review have the same branch name. Scope bulk deletion to the listed reviews in the selected checkout. Git branches, worktree files, and repository instructions are outside the deletion scope.
- Show when each review was last saved with compact units such as `14m ago`, `2h 15m ago`, and `1d 2h ago`. Show **Reviewing…** during preparation and update the status and age without requiring a reload.
- Store one set of personal **AI review instructions** per Git repository in Vire's local application data. Share these instructions across its checkouts and expose them in the repository's menu and through `vire instructions`. Use the repository's existing guidance for team-wide rules.
- Keep review files, capture assets, and feedback local and outside Git. Support parallel reviews across repositories, branches, and working snapshots. Offer a self-contained shared review and a separate feedback export.

## Review scope and updates

- Store the base, merge base, and head. A working-tree review saves and displays the actual patch, including staged changes, unstaged changes, and unignored untracked files. Use the saved snapshot for the diff and capture. Let the reviewer explicitly refresh it after fixes.
- Identify unchanged cards by diff hunk content across new commits and rebases. Ignore line numbers, whitespace, and line endings in the fingerprint. Keep unchanged cards' feedback and notes. Mark changed items, show removed items, and use stable card IDs across updates. Refresh the summary, map, and evidence for the affected parts.
- Have the independent agent read the diff without the author's notes or cards. Compare its findings with the author's declarations and show undeclared user-visible changes. Use configured user-visible paths for the card coverage check.

## Review summary and flows

- Start Summary with a short description of what changed and who is affected. Put the flows immediately after it. Keep detailed group lists, tables, and verification notes available through the full review or an explicit action.
- Describe the affected role, surface, trigger, and before-and-after behavior on each behavior card. For decisions, show the case, choice, alternatives, and reason. Distinguish ticket requirements, developer decisions, and contradictions. Say when the agent found no ticket.
- Explain stored data, migrations, backfills, existing records, deletion, and undo in plain words. Summarize architecture choices that affect users. Show which edge cases were checked, which remain unverified, and why.
- Give materially different roles and tasks their own flow containers on the same page. Include changed admin and operator tasks alongside customer journeys. Use a single step for a settings change when that covers the task. Before sharing the review, compare the flows with the affected roles and tasks. Use `vire check` to find recorded screens that are missing from the flows.
- Keep reusable product maps in the repository. Keep flows small and nest larger areas. Highlight changed surfaces and link each step to its review items and evidence.
- Keep one Flow heading and one shared legend. Use short labels, keep links readable, and link findings to their relevant steps and canonical cards. Let reviewers pan in both directions and zoom up to 200% using the controls, a modifier with the mouse wheel, or a trackpad pinch.
- Put rollout risks first in the review queue. Show a finding's scenario, expected result, likely or observed failure, and evidence status upfront. Keep its screenshots and source files one click away.
- Make **Before** and **Now** easy to see. Use the same readable typography for scenario, expected result, and failure. Use red for warnings and failures, yellow for changes and emphasis, and a dashed gray outline on flow steps with missing screenshots.

## Evidence and capture

- Label each claim **Verified** when evidence comes from the running app, **Inferred** when it comes from the diff, or **Unverified** when it rests on the author's report. Use readable request and response examples or file previews for non-visual changes. Show the meaningful differences and offer the full text on demand.
- Capture the actual app from the exact base and head, including the saved snapshot for working-tree changes. Use the same scenario, synthetic data, role, viewport, locale, and theme on both sides. Use the app's normal fonts, styles, and assets. Freeze the clock, disable animations, mask personal or unstable values, and mark flaky captures. Use a sweep of key screens to catch effects elsewhere.
- Let the agent inspect the project and propose startup commands, fixtures, and seed data for one review. Save that setup with the capture plan. Project capture defaults are optional. Show the plan and require the reviewer's approval before the first run and whenever the plan changes.
- Run capture in disposable checkouts with isolated test data. Let the reviewer control test accounts, database copies, and permitted outside services. Block outside calls by default. Keep production credentials and live data outside capture.
- Require paired screenshots for materially changed visual states. Show a compact **Draft · screenshots missing** control on Summary and put the details in its dialog. Let the reviewer waive missing evidence with a visible reason. Copied agent prompts point to the current readiness check for the missing list.
- Open screenshots directly from their thumbnails in a centered modal. Offer direct **Before**, **After**, and comparison controls. Left and Right select the corresponding images. Support click outside and Escape to dismiss. Offer a swipe divider and changed-pixel highlight for paired images.

## Reviewer feedback and private notes

- Let the reviewer approve, ask a question, or request a change on an item. Use **Request fix** and **Accept risk** for findings. Let the reviewer mark an area of a screenshot when leaving feedback. Surface unresolved findings before finishing the round.
- Save page feedback locally and show agent replies on the same item. Keep pending questions and requests queued. If the agent is disconnected, show a distinct status and an obvious **Copy prompt** action. Return its label from **Copied** to **Copy prompt** after about 2–3 seconds.
- Give every review item an **Add note** action. Keep notes editable and tied to the item version, with earlier versions accessible. Keep notes private to the local review and exclude them from shared exports. Let the agent look up notes on demand as context. Questions and explicit change requests wake the agent.

## Review navigation

- When changes are waiting for review, Start review opens the first change awaiting a decision.
- Reloading a review returns the reviewer to the selected card or visual sweep result. In Summary, it restores the selected flow and step, including an expanded flow.
- The review URL also restores the selected evidence, comparison mode, swipe divider, and whether Details or Reviewed earlier is open. A person opening that URL sees the same view of the same review.
- Browser Back and Forward move between cards, flows, and summary steps. Adjusting the evidence viewer or expanding a panel updates the current history entry.
- If a branch update removes the selected card, Vire opens Summary. If a flow, step, or piece of evidence is unavailable, the page falls back to the available content. A review URL with no selection opens Summary.
- The URL contains navigation choices only. Unsent feedback, in-progress marks, and open screenshot dialogs belong to the current page. Submitted feedback remains with the review.

## Details panel

- Remember each item's explicit expanded or collapsed choice within its review across browser and app restarts. A saved item choice takes precedence over the global default.
- The latest explicit Details toggle in any review sets the global default for items without a saved choice. With no saved default, Details starts collapsed.
- A review URL that specifies the Details state opens as shared. Following a link or navigating to an item leaves the saved choices intact.

## Changed files and item source files

- Keep **Changed files** and its count visible in review navigation. Open the full file comparison on a dedicated page that includes changes outside the selected review item. Preserve the selected file in the page URL.
- For a committed review, compare the saved Git revisions. For a working-tree review, show the count and comparison from its saved patch.
- Show the linked file count on an item's **View code** button. Clicking the button or a link under **Details → Source files** opens the item source files modal. Limit the file list to that item's linked changes and select the file the reviewer clicked.
- Put a search field with a magnifying-glass icon in the file navigator on the page and in the modal. Match both current and previous paths. Keep the selected file visibly marked with a square-edged row.
- Offer **Tree view** and **List view** in the three-dot file-view menu. Put it next to search in the file navigator and on the **Source files** row in Details. Default to Tree view and remember the choice across all file lists and browser restarts.
- Start folders expanded. Remember individual folder choices in the file navigator for the same review across browser and app restarts. Keep the folder choices in **Details → Source files** independent of the navigator and scoped to the individual review item.
- Show matching Git status letters in the navigator and in Details, including `A` for added and `M` for modified. Align the arrows on clickable source files along the right edge.
- Use a close icon in every modal, with **Close** as its accessible name.

## Text diffs

- Offer inline and side-by-side comparisons, and remember the selected layout. Use GitHub-style light and dark syntax highlighting for supported languages.
- Let reviewers reveal unchanged context above, below, and between changes in batches of up to 50 lines. Preserve line numbering and highlighting when expanding context. Hide the raw hunk divider once the displayed lines are continuous.
- In the item source files modal, offer a scope switch with **Full diff**, **Relevant blocks**, and **Exact lines**. Default to the linked blocks with nearby context, or to the full diff when the file has no linked lines. Make unavailable scopes clear.
- Highlight the selected scope in yellow and show how many changed lines are hidden when a narrower scope leaves out changes. Keep the selection neutral when it covers the full diff.
- Use the same numbered **Show … lines above** and **Show … lines below** controls in the full diff, linked-block view, and exact-line view. In focused views, stop each expansion at the next hidden change.
- **Viewed** applies to the changes in the current diff view. Mark the whole file from the full diff, the linked changes from the linked-block view, or the selected lines from the exact-line view. Clearing the mark removes coverage for that view.
- Combine viewed ranges across review items. Show partial coverage until every change in the file is viewed, and count the file as fully viewed once coverage is complete.
- Mark viewed lines in the diff gutter wherever the file is opened, including another item's code view and **Changed files**. Show the marks independently for additions and removals, and show how many changed lines in the current view are viewed.
- Carry **Viewed** forward when an unchanged line can be matched on the same side of the diff after an update, including when its line number moves. Leave new, edited, and ambiguous changes unchecked.
- Offer **Next unviewed change** in the diff to jump between unchecked changes in the current scope while keeping the surrounding lines visible.

### Exact line lookup

- Use the **Exact lines** segment as the only entry point. When no result is saved, explain what the agent will read and ask for confirmation before starting the lookup through the background agent inbox. Canceling keeps the current scope.
- Give the agent the review item and its linked blocks first. Let it read more of the saved diff when needed. Check returned ranges against the changed lines in that file. If the agent cannot identify the lines, show its reason alongside the available diff.
- Save the result with the review. Reuse it while the item revision and file diff still match. Open **Exact lines** when a result is available, highlight the exact lines, and let the reviewer switch to **Relevant blocks** or **Full diff**.
- Keep requests queued when the agent is unavailable. Show the connection box in the code view with a **Copy prompt** button so the reviewer can connect an agent and continue the lookup.

## Image diffs

- Preview changed images in both the **Changed files** page and the item source files modal. Support PNG, APNG, JPEG, GIF, WebP, SVG, BMP, ICO, and AVIF files up to 20 MiB per version.
- Default to a side-by-side comparison at a common scale, with the dimensions of each version visible. Offer **Swipe** with a movable divider and **Onion skin** with an adjustable opacity slider.
- For an added or deleted image, show the available version. Let reviewers switch between the preview and the text diff when SVG source changes. Show a clear message when an image preview is unavailable.
