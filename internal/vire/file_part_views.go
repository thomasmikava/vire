package vire

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
)

type filePartView struct {
	Fingerprint string      `json:"fingerprint"`
	Ranges      []lineRange `json:"ranges,omitempty"`
	Metadata    bool        `json:"metadata,omitempty"`
}

var errInvalidViewedRanges = errors.New("Choose changed lines in this file.")
var diffExtraChanges = regexp.MustCompile(`(?m)^(old mode |new mode |GIT binary patch|Binary files )`)

func mergedLineRanges(ranges []lineRange) []lineRange {
	ordered := slices.Clone(ranges)
	slices.SortFunc(ordered, func(a, b lineRange) int {
		if order := cmp.Compare(a.Side, b.Side); order != 0 {
			return order
		}
		return cmp.Compare(a.Start, b.Start)
	})
	var merged []lineRange
	for _, line := range ordered {
		if len(merged) > 0 {
			last := &merged[len(merged)-1]
			if last.Side == line.Side && line.Start-last.End <= 1 {
				last.End = max(last.End, line.End)
				continue
			}
		}
		merged = append(merged, line)
	}
	return merged
}

// Both inputs are ordered and disjoint within each side.
func subtractLineRanges(from, removed []lineRange) []lineRange {
	var remaining []lineRange
	first := 0
	for _, span := range from {
		for first < len(removed) && (removed[first].Side < span.Side ||
			removed[first].Side == span.Side && removed[first].End < span.Start) {
			first++
		}
		emptied := false
		for _, cut := range removed[first:] {
			if cut.Side != span.Side || cut.Start > span.End {
				break
			}
			if cut.Start > span.Start {
				remaining = append(remaining, lineRange{Side: span.Side, Start: span.Start, End: cut.Start - 1})
			}
			if cut.End >= span.End {
				emptied = true
				break
			}
			span.Start = cut.End + 1
		}
		if !emptied {
			remaining = append(remaining, span)
		}
	}
	return remaining
}

func updateFilePartView(review *Review, repo repository, refs []string, path gitPath, ranges []lineRange, viewed bool) error {
	if len(ranges) == 0 || slices.ContainsFunc(ranges, func(line lineRange) bool {
		return (line.Side != "before" && line.Side != "after") || line.Start < 1 || line.End < line.Start
	}) {
		return errInvalidViewedRanges
	}
	paths := []string{path.current}
	if path.previous != "" {
		paths = append(paths, path.previous)
	}
	patch, err := repo.diffPatch(refs, "0", paths...)
	if err != nil {
		return err
	}
	full := mergedLineRanges(changedLineRanges(patch))
	selected := mergedLineRanges(ranges)
	if len(subtractLineRanges(selected, full)) > 0 {
		return errInvalidViewedRanges
	}
	part := review.FilePartViews[path.current]
	if part.Fingerprint != path.fingerprint {
		part = filePartView{Fingerprint: path.fingerprint}
	}
	hasMetadata := diffExtraChanges.Match(patch)
	if review.FileViews[path.current] == path.fingerprint {
		part.Ranges, part.Metadata = full, hasMetadata
	}
	if viewed {
		part.Ranges = mergedLineRanges(append(part.Ranges, selected...))
	} else {
		part.Ranges = subtractLineRanges(part.Ranges, selected)
	}
	saveFilePartView(review, path, part, full, hasMetadata)
	return nil
}

func saveFilePartView(review *Review, path gitPath, part filePartView, full []lineRange, hasMetadata bool) {
	delete(review.FilePartViews, path.current)
	if (!hasMetadata || part.Metadata) && slices.Equal(part.Ranges, full) {
		if review.FileViews == nil {
			review.FileViews = make(map[string]string)
		}
		review.FileViews[path.current] = path.fingerprint
		return
	}
	if review.FileViews[path.current] == path.fingerprint {
		delete(review.FileViews, path.current)
	}
	if len(part.Ranges) > 0 || part.Metadata {
		if review.FilePartViews == nil {
			review.FilePartViews = make(map[string]filePartView)
		}
		review.FilePartViews[path.current] = part
	}
}
