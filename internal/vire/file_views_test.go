package vire

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestFileViewsSurviveReviewRerun(t *testing.T) {
	r := testRepo(t)
	t.Chdir(r.root)
	writeTest(t, r.root, "docs/guide.txt", "before\n")
	writeTest(t, r.root, "views/form.txt", "before\n")
	writeTest(t, r.root, "old.txt", "delete this file\n")
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "feature")
	writeTest(t, r.root, "docs/guide.txt", "updated guide\n")
	writeTest(t, r.root, "views/form.txt", "updated form\n")
	gitTest(t, r, "rm", "old.txt")
	commitTest(t, r, "first revision")

	runReview := func() {
		t.Helper()
		// These are the refresh and record commands used by the independent reviewer.
		for _, command := range [][]string{{"diff", "--branch", "feature"}, {"record", "--branch", "feature", "--reviewer"}} {
			if err := run(context.Background(), command, strings.NewReader("{}"), io.Discard); err != nil {
				t.Fatalf("vire %s: %v", command[0], err)
			}
		}
	}
	runReview()
	s := newStore(r, "feature")
	hub := reviewHub{dir: t.TempDir()}
	id, err := hub.register(s)
	if err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:12345"
	const origin = "http://" + host
	key := token()
	newHandler := func() http.Handler { return hub.handler(host, key, func() {}) }
	handler := newHandler()
	request := func(method, resource, body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, origin+"/"+key+"/"+reviewPath(id)+resource, strings.NewReader(body))
		if method == http.MethodPost {
			req.Header.Set("Origin", origin)
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, resource, w.Code, status, w.Body)
		}
		return w.Body.Bytes()
	}
	get := func(resource string, output any) {
		t.Helper()
		if err := json.Unmarshal(request(http.MethodGet, resource, "", http.StatusOK), output); err != nil {
			t.Fatal(err)
		}
	}
	load := func() (Review, map[string]string) {
		t.Helper()
		var review Review
		get("api", &review)
		query := url.Values{"base": {review.Commits.MergeBase}, "head": {review.Commits.Head}}
		var listing changedSources
		get("changes?"+query.Encode(), &listing)
		files := make(map[string]string, len(listing.Files))
		for _, file := range listing.Files {
			if !hexID(file.Fingerprint, 64) {
				t.Fatalf("missing comparison fingerprint for %s", file.Path)
			}
			files[file.Path] = file.Fingerprint
		}
		return review, files
	}
	mark := func(path, fingerprint string, viewed bool, status int) {
		t.Helper()
		body, err := json.Marshal(fileViewRequest{Path: path, Fingerprint: fingerprint, Viewed: &viewed})
		if err != nil {
			t.Fatal(err)
		}
		request(http.MethodPost, "file-view", string(body), status)
	}

	first, files := load()
	for _, path := range []string{"docs/guide.txt", "views/form.txt", "old.txt"} {
		mark(path, files[path], true, http.StatusNoContent)
	}
	mark("docs/guide.txt", files["docs/guide.txt"], true, http.StatusNoContent)
	if marked, _ := load(); marked.roundStatus() != "in-progress" {
		t.Fatal("marking a file viewed did not start the round")
	}
	request(http.MethodPost, "round", `{"round":1}`, http.StatusNoContent)

	writeTest(t, r.root, "views/form.txt", "edited in the second round\n")
	writeTest(t, r.root, "old.txt", "delete this file\n")
	writeTest(t, r.root, "new.txt", "new in the second round\n")
	commitTest(t, r, "advance branch")
	runReview()
	handler = newHandler()

	second, updated := load()
	if second.Commits.Head == first.Commits.Head || second.Round != 2 || second.ReviewedRound != 1 || len(updated) != 3 {
		t.Fatalf("expected the new comparison and round: commits=%+v round=%d finished=%d, files=%v", second.Commits, second.Round, second.ReviewedRound, updated)
	}
	if second.FileViews["docs/guide.txt"] != updated["docs/guide.txt"] {
		t.Fatal("an unrelated commit and review rerun dropped the guide's viewed mark")
	}
	if second.roundStatus() != "not-started" {
		t.Fatal("a carried file-view mark started the new round")
	}
	form := second.FilePartViews["views/form.txt"]
	if second.FileViews["views/form.txt"] != "" || form.Fingerprint != updated["views/form.txt"] ||
		!slices.Equal(form.Ranges, []lineRange{{Side: "before", Start: 1, End: 1}}) {
		t.Fatalf("the form's new text should need another look while its unchanged removal stays viewed: %+v", form)
	}
	if second.FileViews["new.txt"] != "" || updated["old.txt"] != "" {
		t.Fatal("new files start unviewed and reverted changes leave the file list")
	}
	mark("views/form.txt", files["views/form.txt"], true, http.StatusConflict)
	mark("old.txt", files["old.txt"], false, http.StatusConflict)
	mark("docs/guide.txt", files["docs/guide.txt"], false, http.StatusNoContent)
	mark("views/form.txt", updated["views/form.txt"], true, http.StatusNoContent)
	third, _ := load()
	if third.FileViews["docs/guide.txt"] != "" || third.FileViews["views/form.txt"] != updated["views/form.txt"] ||
		third.roundStatus() != "in-progress" {
		t.Fatalf("expected the explicit unmark and mark to persist: %+v", third.FileViews)
	}
	request(http.MethodPost, "round", `{"round":2}`, http.StatusConflict)
	request(http.MethodPost, "round", `{"round":1,"allowUnviewed":true}`, http.StatusConflict)
	request(http.MethodPost, "round", `{"round":2,"allowUnviewed":true}`, http.StatusNoContent)
}

func TestFileViewsUseSavedWorkingSnapshot(t *testing.T) {
	r := testRepo(t)
	t.Chdir(r.root)
	writeTest(t, r.root, "docs/guide.txt", "before\n")
	commitTest(t, r, "base")
	if err := run(context.Background(), []string{"diff", "--branch", "main"}, strings.NewReader(""), io.Discard); err != nil {
		t.Fatal(err)
	}
	s := newStore(r, "main")
	writeTest(t, r.root, "docs/guide.txt", "edited guide\n")
	writeTest(t, r.root, "asset.bin", "\x00\x01")
	const origin = "http://localhost"
	request := func(method, resource, body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, origin+"/"+resource, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		(reviewHub{}).serveReview(w, req, s, strings.SplitN(resource, "?", 2)[0], origin)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, resource, w.Code, status, w.Body)
		}
		return w.Body.Bytes()
	}
	load := func() (Review, changedSources) {
		t.Helper()
		var review Review
		if err := json.Unmarshal(request(http.MethodGet, "api", "", http.StatusOK), &review); err != nil {
			t.Fatal(err)
		}
		url := "changes?" + (url.Values{"base": {review.Commits.MergeBase}, "head": {review.Commits.Head}}).Encode()
		var files changedSources
		if err := json.Unmarshal(request(http.MethodGet, url, "", http.StatusOK), &files); err != nil || len(files.Files) != 2 {
			t.Fatalf("expected two files: %+v, %v", files, err)
		}
		return review, files
	}
	mark := func(file changedSource, status int) {
		t.Helper()
		viewed := true
		data, err := json.Marshal(fileViewRequest{Path: file.Path, Fingerprint: file.Fingerprint, Viewed: &viewed})
		if err != nil {
			t.Fatal(err)
		}
		request(http.MethodPost, "file-view", string(data), status)
	}
	_, live := load()
	if !live.Working || live.Saved || live.Files[0].Fingerprint != "" {
		t.Fatalf("the live worktree should be displayed without fingerprints: %+v", live)
	}
	liveFile := live.Files[0]
	liveFile.Fingerprint = strings.Repeat("a", 64)
	mark(liveFile, http.StatusConflict)

	request(http.MethodPost, "snapshot", `{"adopt":true}`, http.StatusNoContent)
	_, saved := load()
	if !saved.Working || !saved.Saved || saved.Files[0].Path != "asset.bin" {
		t.Fatalf("expected a saved comparison with the binary file: %+v", saved)
	}
	for _, file := range saved.Files {
		mark(file, http.StatusNoContent)
	}
	writeTest(t, r.root, "asset.bin", "\x00\x02")
	_, beforeRefresh := load()
	if beforeRefresh.Files[0].Fingerprint != saved.Files[0].Fingerprint {
		t.Fatal("an unsaved binary edit changed the reviewed comparison")
	}
	request(http.MethodPost, "snapshot", `{}`, http.StatusNoContent)
	after, updated := load()
	if updated.Files[0].Fingerprint == after.FileViews["asset.bin"] || updated.Files[1].Fingerprint != after.FileViews["docs/guide.txt"] {
		t.Fatalf("expected only the edited binary to need another look: %+v, marks=%v", updated, after.FileViews)
	}
}

func TestFolderViewsRespectComparisonAndCardScope(t *testing.T) {
	r := testRepo(t)
	const first = "ui/payment.txt"
	const nested = "ui/receipt/template.txt"
	const sibling = "ui-kit/theme.txt"
	writeTest(t, r.root, "ui/untouched.txt", "unchanged\n")
	for _, path := range []string{first, nested, sibling} {
		writeTest(t, r.root, path, "before\n")
	}
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "feature")
	for _, path := range []string{first, nested, sibling} {
		writeTest(t, r.root, path, "after\n")
	}
	commitTest(t, r, "reviewed change")
	s := newStore(r, "feature")
	commits, hunks := snapshot(t, r, "feature", "main")
	if _, err := s.update(func(review *Review) error {
		syncReview(review, commits, hunks, nil, nil, false)
		review.Cards = []Card{{ID: "payment", Sources: []string{first, sibling}, Revision: 1}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	const origin = "http://localhost"
	mark := func(request folderViewRequest, status int) {
		t.Helper()
		body, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, origin+"/folder-view", strings.NewReader(string(body)))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		(reviewHub{}).serveReview(w, req, s, "folder-view", origin)
		if w.Code != status {
			t.Fatalf("folder-view returned %d, want %d: %s", w.Code, status, w.Body)
		}
	}
	assertMarks := func(paths ...string) {
		t.Helper()
		review, err := s.read()
		if err != nil {
			t.Fatal(err)
		}
		if len(review.FileViews) != len(paths) {
			t.Fatalf("expected the marked files %v, got %v", paths, review.FileViews)
		}
		for _, path := range paths {
			if !hexID(review.FileViews[path], 64) {
				t.Fatalf("expected %s to be marked, got %v", path, review.FileViews)
			}
		}
	}

	viewed, unviewed := true, false
	request := folderViewRequest{Folder: "ui", Base: commits.MergeBase, Head: commits.Head, Viewed: &viewed}
	mark(request, http.StatusNoContent)
	mark(request, http.StatusNoContent)
	assertMarks(first, nested)

	request.Card, request.Revision, request.Viewed = "payment", 0, &unviewed
	mark(request, http.StatusConflict)
	assertMarks(first, nested)
	request.Revision = 1
	mark(request, http.StatusNoContent)
	assertMarks(nested)

	writeTest(t, r.root, first, "changed in a new revision\n")
	commitTest(t, r, "advance comparison")
	newCommits, newHunks := snapshot(t, r, "feature", "main")
	if _, err := s.update(func(review *Review) error {
		syncReview(review, newCommits, newHunks, nil, nil, false)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	request.Card, request.Viewed = "", &viewed
	mark(request, http.StatusConflict)
	assertMarks(nested)
	request.Head, request.Viewed = newCommits.Head, &unviewed
	mark(request, http.StatusNoContent)
	assertMarks()
}
