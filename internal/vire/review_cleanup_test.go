package vire

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type cleanupFixture struct {
	hub      reviewHub
	repo     repository
	store    store
	location reviewLocation
}

func testCleanupFixture(t *testing.T) cleanupFixture {
	t.Helper()
	repo := testRepo(t)
	writeTest(t, repo.root, "app.txt", "Example app")
	commitTest(t, repo, "Base")
	path := filepath.Join(t.TempDir(), "feature checkout")
	gitTest(t, repo, "worktree", "add", "-b", "feature", path)
	linked, err := openRepo(path)
	if err != nil {
		t.Fatal(err)
	}
	hub := reviewHub{dir: t.TempDir()}
	s := inboxReview(t, repo.root, "feature")
	s.repo = linked
	if _, err := hub.register(s); err != nil {
		t.Fatal(err)
	}
	return cleanupFixture{hub, repo, s, make(reviewLocations).forStore(s)}
}

func (f cleanupFixture) plan(t *testing.T) worktreeCleanupPlan {
	t.Helper()
	plan, err := f.hub.worktreeCleanupPreview(t.Context(), f.location)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func (f cleanupFixture) confirmation(t *testing.T, stamp string, selected ...store) reviewDeletion {
	t.Helper()
	if len(selected) == 0 {
		selected = []store{f.store}
	}
	var confirmation reviewDeletion
	if err := json.Unmarshal([]byte(testReviewDeletionBody(t, selected...)), &confirmation); err != nil {
		t.Fatal(err)
	}
	confirmation.Cleanup = &cleanupRequest{Worktree: f.location.id(), Stamp: stamp}
	return confirmation
}

func (f cleanupFixture) scratch(t *testing.T, label string) reviewResource {
	t.Helper()
	state, err := f.hub.readCleanupState(f.location.id())
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.hub.prepareReviewResource(t.Context(), f.store, f.location, state, "scratch", label)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestWorktreeDeleteCleansReadyResourcesAndWaitsForSetup(t *testing.T) {
	f := testCleanupFixture(t)
	base := f.plan(t)
	r := f.scratch(t, "Test database")
	data := f.hub.resourceDirectory(f.location.id(), r.ID)
	writeTest(t, data, "test.sqlite", "disposable data")
	if plan := f.plan(t); plan.Stamp != "" || !strings.Contains(plan.Blocker, "still being set up") {
		t.Fatalf("setup should prevent deletion: %+v", plan)
	}
	request := f.confirmation(t, base.Stamp)
	if err := f.hub.cleanConfirmedReviews(t.Context(), []store{f.store}, &request); err == nil {
		t.Fatal("started deleting while the database was being set up")
	}
	if err := f.hub.resourceCommand(t.Context(), f.store, "ready", "", "", r.ID, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	plan := f.plan(t)
	if plan.Stamp == "" || len(plan.Resources) != 1 || plan.Resources[0].Location != data {
		t.Fatalf("unexpected cleanup plan: %+v", plan)
	}
	key, origin := token(), "http://127.0.0.1:12345"
	handler := f.hub.handler("127.0.0.1:12345", key, func() {})
	post := func(originHeader string) *httptest.ResponseRecorder {
		body, err := jsonDocument(f.confirmation(t, plan.Stamp))
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, origin+"/"+key+"/"+reviewPath(reviewRouteID(f.store))+"delete", strings.NewReader(string(body)))
		r.Header.Set("Origin", originHeader)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if response := post("http://example.test"); response.Code != http.StatusForbidden {
		t.Fatalf("unexpected response to foreign origin: %d", response.Code)
	}
	if response := post(origin); response.Code != http.StatusNoContent {
		t.Fatalf("cleanup failed: %d %s", response.Code, response.Body)
	}
	for _, path := range []string{data, f.location.checkout, f.store.dir} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("cleanup left %s: %v", path, err)
		}
	}
	if _, err := f.repo.resolve("feature"); err != nil {
		t.Fatal("the worktree removal also removed the Git branch")
	}
}

func TestWorktreeCleanupRefusesNewReviewsAndLocalChanges(t *testing.T) {
	f := testCleanupFixture(t)
	stamp := f.plan(t).Stamp
	writeTest(t, f.location.checkout, "app.txt", "Uncommitted edits")
	request := f.confirmation(t, stamp)
	if err := f.hub.cleanConfirmedReviews(t.Context(), []store{f.store}, &request); err == nil || !strings.Contains(err.Error(), "local changes") {
		t.Fatalf("dirty worktree should be preserved: %v", err)
	}
	writeTest(t, f.location.checkout, "app.txt", "Example app")
	working := f.store.draftStore()
	if _, err := working.update(func(r *Review) error { r.Round, r.Working = 1, true; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := f.hub.register(working); err != nil {
		t.Fatal(err)
	}
	if err := f.hub.cleanConfirmedReviews(t.Context(), []store{f.store}, &request); !errors.Is(err, errReviewDeletionChanged) {
		t.Fatalf("new second review should block partial worktree cleanup: %v", err)
	}
	request = f.confirmation(t, f.plan(t).Stamp, f.store, working)
	if err := f.hub.cleanConfirmedReviews(t.Context(), []store{f.store, working}, &request); err != nil {
		t.Fatal(err)
	}
}

func TestWorktreeCleanupRetriesAnInterruptedResourceRemoval(t *testing.T) {
	f := testCleanupFixture(t)
	first := f.scratch(t, "First database")
	second := f.scratch(t, "Second database")
	for _, r := range []reviewResource{first, second} {
		if err := f.hub.resourceCommand(t.Context(), f.store, "ready", "", "", r.ID, nil, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	secondDir := f.hub.resourceDirectory(f.location.id(), second.ID)
	if err := os.Rename(secondDir, secondDir+"-saved"); err != nil {
		t.Fatal(err)
	}
	writeTest(t, secondDir, "unrelated.txt", "Keep this file")
	request := f.confirmation(t, f.plan(t).Stamp)
	err := f.hub.cleanConfirmedReviews(t.Context(), []store{f.store}, &request)
	if err == nil || !strings.Contains(err.Error(), "Already cleaned up: First database") {
		t.Fatalf("partial cleanup should be reported: %v", err)
	}
	if _, err := f.store.read(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{f.store.dir, f.location.checkout, filepath.Join(secondDir, "unrelated.txt")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Rename(secondDir, secondDir+"-unrelated"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(secondDir+"-saved", secondDir); err != nil {
		t.Fatal(err)
	}
	if err := f.hub.cleanConfirmedReviews(t.Context(), []store{f.store}, &request); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(secondDir+"-unrelated", "unrelated.txt")); err != nil {
		t.Fatal("cleanup removed a resource without the correct ownership marker")
	}
}

func TestWorktreeCleanupStopsManagedServerAndItsChildren(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("host process groups are supported on macOS and Linux")
	}
	f := testCleanupFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- f.hub.runReviewProcess(ctx, f.store, f.location, "Test server",
			[]string{"sh", "-c", "sleep 30 & printf ready > \"$VIRE_DATA_DIR/ready\"; wait"}, io.Discard)
	}()
	var ready bool
	for !ready && ctx.Err() == nil {
		state, err := f.hub.readCleanupState(f.location.id())
		if err != nil {
			t.Fatal(err)
		}
		for _, resource := range state.Resources {
			_, err := os.Stat(filepath.Join(f.hub.resourceDirectory(f.location.id(), resource.ID), "data", "ready"))
			ready = resource.Phase == "ready" && err == nil
		}
		if !ready {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !ready {
		t.Fatal("test server did not start")
	}
	request := f.confirmation(t, f.plan(t).Stamp)
	if err := f.hub.cleanConfirmedReviews(ctx, []store{f.store}, &request); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("test server process group did not stop")
	}
}
