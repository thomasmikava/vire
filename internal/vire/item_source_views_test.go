package vire

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestItemSourceMenusUpdateOnlyLinkedBlocks(t *testing.T) {
	repo := testRepo(t)
	const first, second, unlinked, sibling = "ui/pay.txt", "ui/nested/receipt.txt", "ui/unlinked.txt", "ui-kit/theme.txt"
	const before = "one\nold first\nthree\nfour\nfive\nsix\nold second\neight\n"
	for _, path := range []string{first, second, unlinked, sibling} {
		writeTest(t, repo.root, path, before)
	}
	commitTest(t, repo, "base")
	gitTest(t, repo, "switch", "-c", "feature")
	for _, path := range []string{first, second, unlinked, sibling} {
		writeTest(t, repo.root, path, strings.ReplaceAll(before, "old ", "new "))
	}
	commitTest(t, repo, "change two blocks per file")
	commits, hunks := snapshot(t, repo, "feature", "main")
	card := Card{ID: "checkout", Revision: 3, Sources: []string{first, second, unlinked, sibling}}
	for _, h := range hunks {
		if h.Path != unlinked && strings.Contains(h.Patch, "+new first") {
			card.Hunks = append(card.Hunks, h.ID)
		}
	}
	s := newStore(repo, "feature")
	if _, err := s.update(func(r *Review) error {
		syncReview(r, commits, hunks, nil, nil, false)
		r.Cards = []Card{card}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	const origin = "http://localhost"
	request := func(method, route, query, body string, status int) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, origin+"/"+route+query, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		(reviewHub{}).serveReview(w, r, s, route, origin)
		if w.Code != status {
			t.Fatalf("%s returned %d, want %d: %s", route, w.Code, status, w.Body)
		}
		return w.Body.Bytes()
	}
	query := url.Values{"base": {commits.MergeBase}, "head": {commits.Head}, "card": {card.ID}, "revision": {"3"}}
	var linked map[string][]lineRange
	if err := json.Unmarshal(request(http.MethodGet, "changes", "?"+query.Encode(), "", http.StatusOK), &linked); err != nil {
		t.Fatal(err)
	}
	selected := []lineRange{{Side: "after", Start: 2, End: 2}, {Side: "before", Start: 2, End: 2}}
	if len(linked) != 3 || !slices.Equal(linked[first], selected) || len(linked[unlinked]) > 0 {
		t.Fatalf("unexpected item source ranges: %+v", linked)
	}

	files, err := repo.diffPaths([]string{commits.MergeBase, commits.Head})
	if err != nil {
		t.Fatal(err)
	}
	viewed, unviewed := true, false
	for _, file := range files {
		if file.current == first {
			if err := setFileViewed(s, fileViewRequest{Path: first, Fingerprint: file.fingerprint, Viewed: &viewed}); err != nil {
				t.Fatal(err)
			}
		}
	}
	mark := func(input itemSourceViewRequest, status int) {
		t.Helper()
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		request(http.MethodPost, "item-source-view", "", string(body), status)
	}
	check := func(path string, want ...lineRange) {
		t.Helper()
		r, err := s.read()
		if err != nil {
			t.Fatal(err)
		}
		if r.FileViews[path] != "" || !slices.Equal(r.FilePartViews[path].Ranges, want) {
			t.Fatalf("%s coverage: got %+v, want %+v", path, r.FilePartViews[path].Ranges, want)
		}
	}

	mark(itemSourceViewRequest{Card: card.ID, Revision: 2, Base: commits.MergeBase, Head: commits.Head, Folder: "ui", Viewed: &unviewed}, http.StatusConflict)
	input := itemSourceViewRequest{Card: card.ID, Revision: 3, Base: commits.MergeBase, Head: commits.Head, Path: first, Viewed: &unviewed}
	mark(input, http.StatusNoContent)
	other := []lineRange{{Side: "after", Start: 7, End: 7}, {Side: "before", Start: 7, End: 7}}
	check(first, other...)

	input.Path, input.Folder, input.Viewed = "", "ui", &viewed
	mark(input, http.StatusNoContent)
	check(second, selected...)
	check(unlinked)
	check(sibling)
	input.Viewed = &unviewed
	mark(input, http.StatusNoContent)
	check(first, other...)
	check(second)
}
