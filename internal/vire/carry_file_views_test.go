package vire

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestViewedLinesCarryAcrossCommitsAndRebase(t *testing.T) {
	repo := testRepo(t)
	t.Chdir(repo.root)
	const base = "one\ntwo\nthree\nfour\nfive\nsix\nseven\nheader\nalpha\nseparator\nbeta\ntail\n"
	paths := []string{"whole.txt", "partial.txt"}
	for _, path := range paths {
		writeTest(t, repo.root, path, base)
	}
	writeTest(t, repo.root, "repeat.txt", "header\ntail\n")
	commitTest(t, repo, "base")
	gitTest(t, repo, "switch", "-c", "feature")
	first := strings.NewReplacer("alpha", "alpha reviewed", "beta", "beta reviewed").Replace(base)
	for _, path := range paths {
		writeTest(t, repo.root, path, first)
	}
	writeTest(t, repo.root, "repeat.txt", "header\nrepeat\ntail\n")
	commitTest(t, repo, "reviewed changes")

	s := newStore(repo, "feature")
	refresh := func() (Review, map[string]string) {
		t.Helper()
		if err := run(context.Background(), []string{"diff", "--branch", "feature"}, strings.NewReader(""), io.Discard); err != nil {
			t.Fatal(err)
		}
		review, err := s.read()
		if err != nil {
			t.Fatal(err)
		}
		files, err := repo.diffPaths([]string{review.Commits.MergeBase, review.Commits.Head})
		if err != nil {
			t.Fatal(err)
		}
		fingerprints := make(map[string]string)
		for _, file := range files {
			fingerprints[file.current] = file.fingerprint
		}
		return review, fingerprints
	}
	_, marks := refresh()
	viewed := true
	for _, path := range []string{"whole.txt", "partial.txt", "repeat.txt"} {
		request := fileViewRequest{Path: path, Fingerprint: marks[path], Viewed: &viewed}
		if path == "partial.txt" {
			request.Ranges = &[]lineRange{{Side: "after", Start: 9, End: 9}}
		}
		if err := setFileViewed(s, request); err != nil {
			t.Fatal(err)
		}
	}

	second := strings.NewReplacer("header\n", "intro\nheader\n", "beta reviewed", "beta edited").Replace(first)
	for _, path := range paths {
		writeTest(t, repo.root, path, second+"append\n")
	}
	writeTest(t, repo.root, "repeat.txt", "repeat\nheader\nrepeat\ntail\n")
	commitTest(t, repo, "add more and edit a reviewed line")
	updated, fingerprints := refresh()
	check := func(r Review, fingerprints map[string]string, path string, want ...lineRange) {
		t.Helper()
		part := r.FilePartViews[path]
		if r.FileViews[path] == fingerprints[path] || part.Fingerprint != fingerprints[path] || !slices.Equal(part.Ranges, want) {
			t.Fatalf("%s: expected coverage %+v on %s, got %+v", path, want, fingerprints[path], part)
		}
	}
	check(updated, fingerprints, "whole.txt", lineRange{"after", 10, 10}, lineRange{"before", 9, 9}, lineRange{"before", 11, 11})
	check(updated, fingerprints, "partial.txt", lineRange{"after", 10, 10})
	if count, err := unviewedFiles(s, updated); count != 3 || err != nil {
		t.Fatalf("all three files still need review, got %d: %v", count, err)
	}
	if updated.FileViews["repeat.txt"] == fingerprints["repeat.txt"] || len(updated.FilePartViews["repeat.txt"].Ranges) > 0 {
		t.Fatal("an ambiguous repeated line should need a fresh review")
	}

	gitTest(t, repo, "switch", "main")
	for _, path := range paths {
		writeTest(t, repo.root, path, "upstream\n"+base)
	}
	commitTest(t, repo, "shift the base")
	gitTest(t, repo, "switch", "feature")
	gitTest(t, repo, "rebase", "main")
	rebased, fingerprints := refresh()
	check(rebased, fingerprints, "whole.txt", lineRange{"after", 11, 11}, lineRange{"before", 10, 10}, lineRange{"before", 12, 12})
	check(rebased, fingerprints, "partial.txt", lineRange{"after", 11, 11})
}
