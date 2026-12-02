# Vire product requirements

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
- For a committed review, compare the saved Git revisions. When reviewing the checked-out base branch with uncommitted work, include staged changes, unstaged changes, and untracked files in the count and comparison.
- Show the linked file count on an item's **View code** button. Clicking the button or a link under **Details → Source files** opens the item source files modal. Limit the file list to that item's linked changes and select the file the reviewer clicked.
- Put a search field with a magnifying-glass icon in the file navigator on the page and in the modal. Match both current and previous paths. Keep the selected file visibly marked with a square-edged row.
- Offer **Tree view** and **List view** in the three-dot file-view menu. Put it next to search in the file navigator and on the **Source files** row in Details. Default to Tree view and remember the choice across all file lists and browser restarts.
- Start folders expanded. Remember individual folder choices in the file navigator for the same review across browser and app restarts. Keep the folder choices in **Details → Source files** independent of the navigator and scoped to the individual review item.
- Show matching Git status letters in the navigator and in Details, including `A` for added and `M` for modified. Align the arrows on clickable source files along the right edge.
- Use a close icon in every modal, with **Close** as its accessible name.

## Text diffs

- Offer inline and side-by-side comparisons, and remember the selected layout. Use GitHub-style light and dark syntax highlighting for supported languages.
- Let reviewers reveal unchanged context above, below, and between changes in batches of up to 50 lines. Preserve line numbering and highlighting when expanding context. Hide the raw hunk divider once the displayed lines are continuous.

## Image diffs

- Preview changed images in both the **Changed files** page and the item source files modal. Support PNG, APNG, JPEG, GIF, WebP, SVG, BMP, ICO, and AVIF files up to 20 MiB per version.
- Default to a side-by-side comparison at a common scale, with the dimensions of each version visible. Offer **Swipe** with a movable divider and **Onion skin** with an adjustable opacity slider.
- For an added or deleted image, show the available version. Let reviewers switch between the preview and the text diff when SVG source changes. Show a clear message when an image preview is unavailable.
