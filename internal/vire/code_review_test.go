package vire

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testSourcePNG(t *testing.T, width, height int) string {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return data.String()
}

func testSourceImageRequest(t *testing.T, s store, commits Commits, file, side string, status int) *httptest.ResponseRecorder {
	t.Helper()
	query := url.Values{"base": {commits.MergeBase}, "head": {commits.Head}, "file": {file}}
	if side != "" {
		query.Set("image", side)
	}
	w := httptest.NewRecorder()
	serveSourceDiff(w, httptest.NewRequest("GET", "/changes?"+query.Encode(), nil), s)
	if w.Code != status {
		t.Fatalf("%s %s returned %d, want %d", file, side, w.Code, status)
	}
	return w
}

func TestSourceImageUsesReviewedRevisions(t *testing.T) {
	r := testRepo(t)
	before, after := testSourcePNG(t, 3, 5), testSourcePNG(t, 6, 8)
	writeTest(t, r.root, "image.png", before)
	writeTest(t, r.root, "old.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`)
	writeTest(t, r.root, "removed.png", before)
	writeTest(t, r.root, "unchanged.png", before)
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "feature")
	writeTest(t, r.root, "image.png", after)
	gitTest(t, r, "mv", "old.svg", "new.svg")
	gitTest(t, r, "rm", "removed.png")
	writeTest(t, r.root, "fake.svg", "<html></html>")
	commitTest(t, r, "reviewed change")
	commits, hunks := snapshot(t, r, "feature", "main")
	s := newStore(r, "feature")
	if _, err := s.update(func(review *Review) error {
		syncReview(review, commits, hunks, nil, nil, false)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	writeTest(t, r.root, "image.png", testSourcePNG(t, 1, 1))
	commitTest(t, r, "after the reviewed snapshot")

	get := func(file, side string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return testSourceImageRequest(t, s, commits, file, side, status)
	}
	var diff sourceDiff
	if err := json.Unmarshal(get("image.png", "", 200).Body.Bytes(), &diff); err != nil {
		t.Fatal(err)
	}
	if diff.Images == nil || !diff.Images.Before || !diff.Images.After {
		t.Fatalf("missing previews in file comparison: %+v", diff)
	}
	for _, side := range []struct{ name, want string }{{"before", before}, {"after", after}} {
		w := get("image.png", side.name, 200)
		if w.Header().Get("Content-Type") != "image/png" || w.Body.String() != side.want {
			t.Fatalf("incorrect %s image data", side.name)
		}
	}
	oldSVG, newSVG := get("new.svg", "before", 200), get("new.svg", "after", 200)
	if oldSVG.Body.String() != newSVG.Body.String() || oldSVG.Header().Get("Content-Type") != "image/svg+xml" ||
		!strings.Contains(oldSVG.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatal("the renamed SVG did not serve its sandboxed preview from both paths")
	}
	get("removed.png", "before", 200)
	get("removed.png", "after", 404)
	get("unchanged.png", "before", 404)
	get("fake.svg", "after", 404)
	get("image.png", "other", 404)
}

func TestSourceImageUsesWorkingTree(t *testing.T) {
	r := testRepo(t)
	before, after := testSourcePNG(t, 3, 5), testSourcePNG(t, 6, 8)
	writeTest(t, r.root, "edited.png", before)
	commitTest(t, r, "base")
	commits, _ := snapshot(t, r, "main", "main")
	s := newStore(r, "main")
	if _, err := s.update(func(review *Review) error {
		syncReview(review, commits, nil, nil, nil, false)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	writeTest(t, r.root, "edited.png", after)
	writeTest(t, r.root, "new.png", after)
	for _, preview := range []struct{ file, side, want string }{
		{"edited.png", "before", before}, {"edited.png", "after", after}, {"new.png", "after", after},
	} {
		if got := testSourceImageRequest(t, s, commits, preview.file, preview.side, 200).Body.String(); got != preview.want {
			t.Fatalf("wrong image data for %s %s", preview.file, preview.side)
		}
	}
	testSourceImageRequest(t, s, commits, "new.png", "before", 404)
}

func TestSourceDiffUsesReviewSnapshotAndIncludesUnlinkedFiles(t *testing.T) {
	r := testRepo(t)
	const renamed = "views/new name.txt"
	base := "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n"
	writeTest(t, r.root, "views/old.txt", base)
	writeTest(t, r.root, "private.txt", "unchanged file\n")
	writeTest(t, r.root, "remove.txt", "removed file\n")
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "feature")
	gitTest(t, r, "mv", "views/old.txt", renamed)
	writeTest(t, r.root, renamed, strings.Replace(base, "seven", "reviewed change", 1))
	writeTest(t, r.root, "[literal].txt", "unlinked change\n")
	writeTest(t, r.root, "l.txt", "another changed file\n")
	gitTest(t, r, "rm", "remove.txt")
	commitTest(t, r, "first round")
	commits, hunks := snapshot(t, r, "feature", "main")
	s := newStore(r, "feature")
	if _, err := s.update(func(review *Review) error {
		syncReview(review, commits, hunks, nil, nil, false)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	writeTest(t, r.root, renamed, "branch advanced\n")
	commitTest(t, r, "later commit")
	writeTest(t, r.root, renamed, "worktree edit\n")

	get := func(query url.Values, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		serveSourceDiff(w, httptest.NewRequest("GET", "/changes?"+query.Encode(), nil), s)
		if w.Code != want {
			t.Fatalf("got %d, want %d: %s", w.Code, want, w.Body)
		}
		return w
	}
	query := url.Values{"base": {commits.MergeBase}, "head": {commits.Head}}
	var listing changedSources
	if err := json.Unmarshal(get(query, 200).Body.Bytes(), &listing); err != nil {
		t.Fatal(err)
	}
	want := []changedSource{{Path: "[literal].txt", Status: "A"}, {Path: "l.txt", Status: "A"}, {Path: "remove.txt", Status: "D"},
		{Path: renamed, OldPath: "views/old.txt", Status: "R"}}
	sameSource := func(got, expected changedSource) bool {
		return hexID(got.Fingerprint, 64) && got.Path == expected.Path &&
			got.OldPath == expected.OldPath && got.Status == expected.Status
	}
	if listing.Working || !slices.EqualFunc(listing.Files, want, sameSource) {
		t.Fatalf("got files %+v, want %+v", listing, want)
	}
	query.Set("file", renamed)
	var diff sourceDiff
	if err := json.Unmarshal(get(query, 200).Body.Bytes(), &diff); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff.Patch, "\n six\n-seven\n+reviewed change\n eight\n") || strings.Contains(diff.Patch, "branch advanced") {
		t.Fatalf("wrong comparison: %s", diff.Patch)
	}
	if diff.Before != base || diff.After != strings.Replace(base, "seven", "reviewed change", 1) {
		t.Fatal("syntax context did not come from the two reviewed revisions of the renamed file")
	}
	contextQuery := url.Values{"base": {commits.MergeBase}, "head": {commits.Head}, "file": {renamed},
		"context": {"1"}, "before": {"8"}, "after": {"8"}, "count": {"2"}}
	var extra diffContext
	if err := json.Unmarshal(get(contextQuery, 200).Body.Bytes(), &extra); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(extra.Lines, []string{"eight", "nine"}) || !extra.More {
		t.Fatalf("wrong context from the saved rename: %+v", extra)
	}
	contextQuery.Set("before", "7")
	contextQuery.Set("after", "7")
	get(contextQuery, 409)
	contextQuery.Set("count", "51")
	get(contextQuery, 400)
	var ids []string
	for _, h := range hunks {
		if h.Path == renamed {
			ids = append(ids, h.ID)
		}
	}
	if len(diff.Hunks) != 2 || !slices.Equal(ids, []string{diff.Hunks[0].ID, diff.Hunks[1].ID}) || diff.Hunks[1].Header != "@@ -7 +7 @@ six" {
		t.Fatalf("wrong hunk mapping: ids=%v diff=%+v", ids, diff.Hunks)
	}
	query.Set("file", "[literal].txt")
	if got := get(query, 200).Body.String(); !strings.Contains(got, "+unlinked change") || strings.Contains(got, "another changed file") {
		t.Fatalf("the file path was not matched literally: %s", got)
	}
	query.Set("file", "private.txt")
	get(query, 404)
	query.Set("head", gitTest(t, r, "rev-parse", "HEAD"))
	get(query, 409)
}

func TestSourceDiffMapsBothPartsOfATypeChange(t *testing.T) {
	r := testRepo(t)
	writeTest(t, r.root, "file", "old content\n")
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "feature")
	path := filepath.Join(r.root, "file")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("new target", path); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	commitTest(t, r, "type change")
	commits, hunks := snapshot(t, r, "feature", "main")
	refs := []string{commits.MergeBase, commits.Head}
	paths, err := r.diffPaths(refs)
	if err != nil || len(paths) != 1 || paths[0].change != "T" {
		t.Fatalf("wrong type change: %v %v", paths, err)
	}
	diff, err := r.sourceDiff(refs, paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(hunks) != 4 || !slices.EqualFunc(hunks, diff.Hunks, func(h Hunk, linked sourceHunk) bool { return h.ID == linked.ID }) {
		t.Fatalf("wrong hunk mapping: hunks=%+v diff=%+v", hunks, diff.Hunks)
	}
}

func TestSourceDiffOnBaseBranchIncludesWorkingTree(t *testing.T) {
	r := testRepo(t)
	writeTest(t, r.root, "views/edited.txt", "before\n")
	writeTest(t, r.root, ".gitignore", "ignored.txt\n")
	commitTest(t, r, "base")
	commits, _ := snapshot(t, r, "main", "main")
	s := newStore(r, "main")
	if _, err := s.update(func(review *Review) error {
		syncReview(review, commits, nil, nil, nil, false)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	writeTest(t, r.root, "views/edited.txt", "unstaged edit\n")
	writeTest(t, r.root, "views/staged.txt", "staged file\n")
	gitTest(t, r, "add", "views/staged.txt")
	writeTest(t, r.root, "views/untracked.txt", "new file\nsecond line")
	writeTest(t, r.root, "ignored.txt", "ignored file\n")

	get := func(file string, result any) {
		t.Helper()
		query := url.Values{"base": {commits.MergeBase}, "head": {commits.Head}}
		if file != "" {
			query.Set("file", file)
		}
		w := httptest.NewRecorder()
		serveSourceDiff(w, httptest.NewRequest("GET", "/changes?"+query.Encode(), nil), s)
		if w.Code != 200 {
			t.Fatalf("got %d: %s", w.Code, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
			t.Fatal(err)
		}
	}
	var listing changedSources
	get("", &listing)
	want := []changedSource{{Path: "views/edited.txt", Status: "M"}, {Path: "views/staged.txt", Status: "A"}, {Path: "views/untracked.txt", Status: "A"}}
	if !listing.Working || !slices.Equal(listing.Files, want) {
		t.Fatalf("wrong working-tree diff: %+v", listing)
	}
	var edited sourceDiff
	get("views/edited.txt", &edited)
	if !strings.Contains(edited.Patch, "-before\n+unstaged edit") {
		t.Fatalf("wrong working-tree patch: %s", edited.Patch)
	}
	if edited.Before != "before\n" || edited.After != "unstaged edit\n" {
		t.Fatal("syntax context did not include the working tree")
	}
	var added sourceDiff
	get("views/untracked.txt", &added)
	hunks, err := r.hunks(commits, []string{"views/**"}, true)
	if err != nil {
		t.Fatal(err)
	}
	linked := slices.IndexFunc(hunks, func(h Hunk) bool { return h.Path == "views/untracked.txt" && strings.HasPrefix(h.Patch, "@@ ") })
	if linked < 0 || len(added.Hunks) != 2 || added.Hunks[1].ID != hunks[linked].ID || added.Hunks[1].Header != "@@ -0,0 +1,2 @@" ||
		!strings.Contains(added.Patch, "+new file\n+second line\n\\ No newline at end of file") {
		t.Fatalf("wrong untracked patch: %+v", added)
	}

	gitTest(t, r, "switch", "-c", "another-branch")
	get("", &listing)
	if listing.Working || len(listing.Files) != 0 {
		t.Fatalf("review included another branch's working tree: %+v", listing)
	}
}

func TestDiffContextReadsShiftedLinesFromLargeWorkingFile(t *testing.T) {
	r := testRepo(t)
	const path = "large.txt"
	line := func(number int) string { return fmt.Sprintf("%04d %s", number, strings.Repeat("a", 64)) }
	var base strings.Builder
	for i := 1; i <= 2000; i++ {
		fmt.Fprintln(&base, line(i))
	}
	writeTest(t, r.root, path, base.String())
	commitTest(t, r, "base")
	commits, _ := snapshot(t, r, "main", "main")
	s := newStore(r, "main")
	if _, err := s.update(func(review *Review) error {
		syncReview(review, commits, nil, nil, nil, false)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	writeTest(t, r.root, path, "inserted header\n"+base.String())
	query := url.Values{"base": {commits.MergeBase}, "head": {commits.Head}, "file": {path},
		"context": {"1"}, "before": {"1900"}, "after": {"1901"}, "count": {"50"}}
	get := func() diffContext {
		t.Helper()
		w := httptest.NewRecorder()
		serveSourceDiff(w, httptest.NewRequest("GET", "/changes?"+query.Encode(), nil), s)
		if w.Code != 200 {
			t.Fatalf("got %d: %s", w.Code, w.Body)
		}
		var result diffContext
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if result := get(); len(result.Lines) != 50 || result.Lines[0] != line(1900) || result.Lines[49] != line(1949) || !result.More {
		t.Fatalf("wrong context at shifted lines: %+v", result)
	}
	query.Set("before", "1999")
	query.Set("after", "2000")
	if result := get(); !slices.Equal(result.Lines, []string{line(1999), line(2000)}) || result.More {
		t.Fatalf("wrong context at the end of the file: %+v", result)
	}
}
