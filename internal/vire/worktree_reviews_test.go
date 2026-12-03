package vire

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewCatalogGroupsExternalWorktreesAndScopesActions(t *testing.T) {
	repo := testRepo(t)
	writeTest(t, repo.root, "app.txt", "Example app")
	commitTest(t, repo, "Base")
	external := filepath.Join(t.TempDir(), "feature checkout")
	gitTest(t, repo, "worktree", "add", "-b", "feature", external)
	worktree, err := openRepo(external)
	if err != nil {
		t.Fatal(err)
	}
	clonePath := filepath.Join(t.TempDir(), filepath.Base(repo.root))
	gitTest(t, repo, "clone", "--local", repo.root, clonePath)
	clone, err := openRepo(clonePath)
	if err != nil {
		t.Fatal(err)
	}
	hub := reviewHub{dir: t.TempDir()}
	main := inboxReview(t, worktree.root, "main")
	linked := inboxReview(t, worktree.root, "feature")
	working := linked.draftStore()
	working.repo = worktree
	if _, err := working.update(func(r *Review) error {
		r.Round, r.Working = 1, true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	other := inboxReview(t, clone.root, "main")
	for _, s := range []store{main, working, other} {
		if _, err := hub.register(s); err != nil {
			t.Fatal(err)
		}
	}
	// Older registrations did not keep a checkout path.
	if err := writeJSON(hub.registration(reviewRouteID(linked)), reviewRegistration{Root: linked.repo.root, Branch: linked.branch}); err != nil {
		t.Fatal(err)
	}
	registered, err := hub.registeredReview(reviewRouteID(working))
	if err != nil || registered.repo.checkout != worktree.checkout {
		t.Fatalf("the working review lost its checkout: %+v, %v", registered, err)
	}

	const host = "127.0.0.1:12345"
	const origin = "http://" + host
	key := token()
	prefix := "/" + key + "/"
	handler := hub.handler(host, key, func() {})
	request := func(method, path, source string, status int, body ...string) string {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, origin+path, strings.NewReader(strings.Join(body, "")))
		r.Header.Set("Origin", source)
		r.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, status)
		}
		return w.Body.String()
	}
	catalog := request(http.MethodGet, prefix+"reviews", "", http.StatusOK)
	if strings.Contains(catalog, worktree.checkout) || strings.Contains(catalog, worktree.root) {
		t.Fatal("the catalog included an absolute checkout path")
	}
	var groups []repositoryReviews
	if err := json.Unmarshal([]byte(catalog), &groups); err != nil || len(groups) != 2 {
		t.Fatalf("the linked worktree should group with the repository and the clone should stay separate: %+v, %v", groups, err)
	}
	var group repositoryReviews
	for _, candidate := range groups {
		if candidate.ID == repositoryID(worktree.root) {
			group = candidate
		}
	}
	if len(group.Worktrees) != 2 || !group.Worktrees[0].Primary ||
		len(group.Worktrees[0].Reviews) != 1 || group.Worktrees[0].Reviews[0].Branch != "main" ||
		len(group.Worktrees[1].Reviews) != 2 || group.Worktrees[1].Reviews[0].Branch != "feature" ||
		group.Worktrees[1].Reviews[1].Branch != "feature · Working tree" {
		t.Fatalf("reviews appeared under the wrong worktree: %+v", group)
	}
	worktreeURL := "worktree/" + group.Worktrees[1].ID + "/"
	request(http.MethodGet, "/"+worktreeURL+"path", "", http.StatusNotFound)
	if got := request(http.MethodGet, prefix+worktreeURL+"path", "", http.StatusOK); got != worktree.checkout {
		t.Fatalf("got checkout path %q, want %q", got, worktree.checkout)
	}
	request(http.MethodPost, prefix+worktreeURL+"delete-reviews", "https://example.test", http.StatusForbidden)
	request(http.MethodPost, prefix+worktreeURL+"delete-reviews", origin, http.StatusNoContent, testReviewDeletionBody(t, linked, working))
	for _, s := range []store{linked, working} {
		if _, err := os.Stat(s.dir); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("the selected worktree still has review data: %v", err)
		}
	}
	for _, s := range []store{main, other} {
		if _, ok := hub.lookup(reviewRouteID(s)); !ok {
			t.Fatal("deleting worktree reviews affected another checkout")
		}
	}
	if got, err := os.ReadFile(filepath.Join(worktree.checkout, "app.txt")); err != nil || string(got) != "Example app" {
		t.Fatalf("deleting reviews affected the worktree files: %q, %v", got, err)
	}
}
