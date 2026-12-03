package vire

import (
	"sort"
	"strconv"
	"strings"
)

// Keep coverage only for lines that Git maps unchanged between revisions and
// that are still changed on the same side of the new review diff.
func carryFileViews(s store, previous Review, review *Review) {
	if len(previous.FileViews) == 0 && len(previous.FilePartViews) == 0 {
		return
	}
	oldRepo, oldRefs := sourceComparison(s, previous)
	repo, refs := sourceComparison(s, *review)
	if len(oldRefs) != 2 || len(refs) != 2 {
		return
	}
	oldFiles, err := oldRepo.diffPaths(oldRefs)
	if err != nil {
		return
	}
	oldByPath := make(map[string]gitPath)
	for _, file := range oldFiles {
		if previous.FileViews[file.current] == file.fingerprint || previous.FilePartViews[file.current].Fingerprint == file.fingerprint {
			oldByPath[file.current] = file
		}
	}
	if len(oldByPath) == 0 {
		return
	}
	files, err := repo.diffPaths(refs)
	if err != nil {
		return
	}
	for _, file := range files {
		old, ok := oldByPath[file.current]
		if !ok || file.fingerprint == old.fingerprint || file.previous != old.previous || file.change[0] != old.change[0] || file.change[0] == 'T' ||
			review.FileViews[file.current] == file.fingerprint || review.FilePartViews[file.current].Fingerprint == file.fingerprint {
			continue
		}
		prior := previous.FilePartViews[old.current]
		whole := previous.FileViews[old.current] == old.fingerprint
		if !whole && len(prior.Ranges) == 0 {
			continue
		}
		carryFileView(oldRepo, oldRefs, old, repo, refs, file, mergedLineRanges(prior.Ranges), whole, review)
	}
}

func carryFileView(oldRepo repository, oldRefs []string, old gitPath, repo repository, refs []string, file gitPath, viewed []lineRange, whole bool, review *Review) {
	names := []string{file.current}
	if file.previous != "" {
		names = append(names, file.previous)
	}
	patch, err := repo.diffPatch(refs, "0", names...)
	if err != nil {
		return
	}
	full := mergedLineRanges(changedLineRanges(patch))
	if len(full) == 0 {
		return
	}
	oldPatch, err := oldRepo.diffPatch(oldRefs, "0", names...)
	if err != nil {
		return
	}
	edits := viewEdits(oldPatch)
	if len(edits) == 0 {
		return
	}
	var kept []lineRange
	for _, side := range []struct {
		name     string
		old, new gitFileVersion
	}{
		{"before", old.before, file.before},
		{"after", old.after, file.after},
	} {
		lineMap, ok := readViewLineMap(repo, side.old, side.new)
		if !ok {
			continue
		}
		for _, edit := range edits {
			start, lines := edit.before, edit.removed
			if side.name == "after" {
				start, lines = edit.after, edit.added
			}
			for i, text := range lines {
				number := start + i
				if !whole && !viewContainsLine(viewed, side.name, number) {
					continue
				}
				mapped, unchanged := lineMap.line(number, text)
				if unchanged && viewContainsLine(full, side.name, mapped) {
					kept = append(kept, lineRange{Side: side.name, Start: mapped, End: mapped})
				}
			}
		}
	}
	if len(kept) > 0 {
		delete(review.FileViews, file.current)
		part := filePartView{Fingerprint: file.fingerprint, Ranges: mergedLineRanges(kept)}
		saveFilePartView(review, file, part, full, diffExtraChanges.Match(patch))
	}
}

// Search ranges sorted by side, then start. Ranges on each side are disjoint.
func viewContainsLine(ranges []lineRange, side string, number int) bool {
	i := sort.Search(len(ranges), func(i int) bool {
		r := ranges[i]
		return r.Side > side || r.Side == side && r.End >= number
	})
	return i < len(ranges) && ranges[i].Side == side && ranges[i].Start <= number
}

type viewEdit struct {
	before, after  int
	removed, added []string
}

func viewEdits(patch []byte) []viewEdit {
	var edits []viewEdit
	var edit *viewEdit
	for line := range strings.SplitSeq(string(patch), "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			edit = nil
		case strings.HasPrefix(line, "@@ "):
			m := lineLookupHeader.FindStringSubmatch(line)
			if m == nil {
				edit = nil
				continue
			}
			before, _ := strconv.Atoi(m[1])
			after, _ := strconv.Atoi(m[4])
			// A zero-line side names the line just before the insertion point.
			if m[3] == "0" {
				before++
			}
			if m[6] == "0" {
				after++
			}
			edits = append(edits, viewEdit{before: before, after: after})
			edit = &edits[len(edits)-1]
		case edit != nil && strings.HasPrefix(line, "-"):
			edit.removed = append(edit.removed, line[1:])
		case edit != nil && strings.HasPrefix(line, "+"):
			edit.added = append(edit.added, line[1:])
		}
	}
	return edits
}

type viewLineMap struct {
	edits   []viewEdit
	touched map[string]bool
}

func readViewLineMap(repo repository, old, next gitFileVersion) (viewLineMap, bool) {
	if old.object == next.object {
		return viewLineMap{}, true
	}
	if !strings.HasPrefix(old.mode, "100") || !strings.HasPrefix(next.mode, "100") {
		return viewLineMap{}, false
	}
	patch, err := repo.diffPatch([]string{old.object, next.object}, "0")
	if err != nil {
		return viewLineMap{}, false
	}
	edits := viewEdits(patch)
	mapping := viewLineMap{edits: edits, touched: make(map[string]bool)}
	for _, edit := range edits {
		for _, line := range edit.removed {
			mapping.touched[strings.TrimSuffix(line, "\r")] = true
		}
		for _, line := range edit.added {
			mapping.touched[strings.TrimSuffix(line, "\r")] = true
		}
	}
	return mapping, len(edits) > 0
}

func (m viewLineMap) line(number int, text string) (int, bool) {
	// If another copy of this exact line was added or removed, Git can
	// align it to a different occurrence. Leave those matches unviewed.
	if m.touched[strings.TrimSuffix(text, "\r")] {
		return 0, false
	}
	i := sort.Search(len(m.edits), func(i int) bool { return m.edits[i].before > number })
	if i == 0 {
		return number, true
	}
	edit := m.edits[i-1]
	end := edit.before + len(edit.removed)
	return number + edit.after + len(edit.added) - end, number >= end
}
