package vire

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestViewedRangesAccumulateAndClearOnlyTheSelection(t *testing.T) {
	r := testRepo(t)
	const file = "checkout.txt"
	old := "one\nold first\nold second\nfour\nfive\nsix\nseven\nold other\nnine\n"
	writeTest(t, r.root, file, old)
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "precise")
	writeTest(t, r.root, file, strings.ReplaceAll(old, "old ", "new "))
	commitTest(t, r, "checkout")
	commits, _ := snapshot(t, r, "precise", "main")
	paths, err := r.diffPaths([]string{commits.MergeBase, commits.Head})
	if err != nil || len(paths) != 1 {
		t.Fatalf("unexpected fixture diff: %+v %v", paths, err)
	}
	s := newStore(r, "precise")
	if _, err := s.update(func(r *Review) error { r.Round, r.Commits = 1, commits; return nil }); err != nil {
		t.Fatal(err)
	}
	mark := func(viewed bool, ranges *[]lineRange) {
		t.Helper()
		if err := setFileViewed(s, fileViewRequest{Path: file, Fingerprint: paths[0].fingerprint, Viewed: &viewed, Ranges: ranges}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(total int, ranges []lineRange) {
		t.Helper()
		r, err := s.read()
		if err != nil {
			t.Fatal(err)
		}
		if count, err := unviewedFiles(s, r); err != nil || count != total {
			t.Fatalf("expected %d unviewed files, got %d: %v", total, count, err)
		}
		part, partial := r.FilePartViews[file]
		if partial != (len(ranges) > 0) || !slices.Equal(part.Ranges, ranges) {
			t.Fatalf("expected partial coverage %v, got %+v", ranges, part)
		}
	}
	linked := []lineRange{{Side: "after", Start: 2, End: 3}, {Side: "before", Start: 2, End: 3}}
	exactAfter := []lineRange{{Side: "after", Start: 8, End: 8}}
	exactBefore := []lineRange{{Side: "before", Start: 8, End: 8}}
	mark(true, &linked)
	check(1, linked)
	mark(true, &exactAfter)
	check(1, []lineRange{linked[0], exactAfter[0], linked[1]})
	mark(true, &exactBefore)
	check(0, nil)
	mark(false, &exactAfter)
	check(1, []lineRange{linked[0], linked[1], exactBefore[0]})
	mark(true, &exactAfter)
	check(0, nil)
	mark(false, &linked)
	check(1, []lineRange{exactAfter[0], exactBefore[0]})
	mark(true, nil)
	check(0, nil)
	mark(false, nil)
	check(1, nil)

	viewed := true
	unchanged := []lineRange{{Side: "after", Start: 3, End: 8}}
	err = setFileViewed(s, fileViewRequest{Path: file, Fingerprint: paths[0].fingerprint, Viewed: &viewed, Ranges: &unchanged})
	if !errors.Is(err, errInvalidViewedRanges) {
		t.Fatalf("accepted unchanged lines as viewed: %v", err)
	}
	check(1, nil)
}

func TestDisplayedRangesThatCoverAWholeFileCountAsViewed(t *testing.T) {
	r := testRepo(t)
	const file = "new.txt"
	writeTest(t, r.root, "base.txt", "original\n")
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "precise")
	writeTest(t, r.root, file, "added\n")
	commitTest(t, r, "add file")
	commits, _ := snapshot(t, r, "precise", "main")
	paths, err := r.diffPaths([]string{commits.MergeBase, commits.Head})
	if err != nil || len(paths) != 1 {
		t.Fatalf("unexpected fixture diff: %+v %v", paths, err)
	}
	s := newStore(r, "precise")
	if _, err := s.update(func(r *Review) error { r.Round, r.Commits = 1, commits; return nil }); err != nil {
		t.Fatal(err)
	}
	viewed := true
	ranges := []lineRange{{Side: "after", Start: 1, End: 1}}
	if err := setFileViewed(s, fileViewRequest{Path: file, Fingerprint: paths[0].fingerprint, Viewed: &viewed, Ranges: &ranges}); err != nil {
		t.Fatal(err)
	}
	review, err := s.read()
	if err != nil || review.FileViews[file] != paths[0].fingerprint || len(review.FilePartViews) != 0 {
		t.Fatalf("a focused view of every change should mark the file: %+v %+v %v", review.FileViews, review.FilePartViews, err)
	}
}
