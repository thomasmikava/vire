package vire

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWorkingSnapshotPreservesExactDiffAndCaptureHead(t *testing.T) {
	ctx := context.Background()
	r := testRepo(t)
	writeTest(t, r.root, "ui/first.txt", "old first\n")
	writeTest(t, r.root, "ui/second.txt", "old second\n")
	writeTest(t, r.root, "deleted.txt", "remove me\n")
	writeTest(t, r.root, ".gitignore", "ignored.txt\n")
	commitTest(t, r, "base")
	sourceHead := gitTest(t, r, "rev-parse", "HEAD")
	writeTest(t, r.root, "ui/first.txt", "staged first\n")
	gitTest(t, r, "add", "ui/first.txt")
	writeTest(t, r.root, "ui/second.txt", "working second\n")
	writeTest(t, r.root, "new.bin", "\x00\x01\x02")
	writeTest(t, r.root, "ignored.txt", "not in a snapshot")
	writeTest(t, r.root, ".vire/config.local.json", `{"database":"isolated"}`)
	if err := os.Remove(filepath.Join(r.root, "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	beforeIndex, err := os.ReadFile(filepath.Join(r.root, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}

	s := newStore(r, "main").draftStore()
	config := Config{Visible: []string{"ui/**"}}
	first, err := refreshWorkingReview(ctx, s, config, "main", false)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Working || first.Commits.MergeBase != sourceHead || first.Commits.Head == sourceHead {
		t.Fatalf("expected immutable snapshot comparison, got %+v", first.Commits)
	}
	if _, err := r.resolve(first.Commits.Head); err == nil {
		t.Fatal("snapshot escaped into the source object database")
	}
	if gitTest(t, r, "rev-parse", "HEAD") != sourceHead {
		t.Fatal("source HEAD changed")
	}
	afterIndex, err := os.ReadFile(filepath.Join(r.root, ".git", "index"))
	if err != nil || !bytes.Equal(beforeIndex, afterIndex) {
		t.Fatal("snapshot changed the source index")
	}
	for _, path := range []string{"ignored.txt", ".vire/config.local.json"} {
		if _, err := s.snapshotRepository().git("cat-file", "-e", first.Commits.Head+":"+path); err == nil {
			t.Fatalf("private or ignored file %s entered the snapshot", path)
		}
	}
	patch, err := os.ReadFile(s.patchPath(first.Commits))
	if err != nil || !strings.Contains(string(patch), "GIT binary patch") ||
		!strings.Contains(string(patch), "deleted file mode") || !strings.Contains(string(patch), "+staged first") {
		t.Fatalf("saved patch is incomplete: %v\n%s", err, patch)
	}

	hunks, err := s.snapshotRepository().hunks(first.Commits, config.Visible, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.update(func(review *Review) error {
		for i, path := range []string{"ui/first.txt", "ui/second.txt"} {
			n := slices.IndexFunc(hunks, func(h Hunk) bool { return h.Path == path })
			if n < 0 {
				t.Fatalf("missing hunk for %s", path)
			}
			id := []string{"first", "second"}[i]
			review.Cards = append(review.Cards, Card{
				ID: id, Kind: "behavior", Status: "verified", Hunks: []string{hunks[n].ID}, Sources: []string{path}, Scenarios: []string{id}, Revision: 1, Round: review.Round, Change: "new",
			})
			review.Evidence = append(review.Evidence, Evidence{ID: id, Scenario: id, Status: "verified"})
		}
		review.AllCapture = false
		review.Feedback = []Feedback{{ID: "saved-feedback", Card: "first", Revision: 1}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	writeTest(t, r.root, "ui/second.txt", "after saving second\n")
	list := func(c Commits) changedSources {
		t.Helper()
		w := httptest.NewRecorder()
		query := url.Values{"base": {c.MergeBase}, "head": {c.Head}}
		serveSourceDiff(w, httptest.NewRequest(http.MethodGet, "/changes?"+query.Encode(), nil), s)
		var result changedSources
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK {
			t.Fatalf("changed files: %v, %d %s", err, w.Code, w.Body)
		}
		return result
	}
	if result := list(first.Commits); !result.Working || !result.Saved || len(result.Files) != 4 {
		t.Fatalf("expected four saved changes, got %+v", result)
	}
	before := testSourceImageRequest(t, s, first.Commits, "ui/second.txt", "", http.StatusOK)
	if !strings.Contains(before.Body.String(), "working second") || strings.Contains(before.Body.String(), "after saving second") {
		t.Fatalf("diff read live edits: %s", before.Body)
	}
	materialized := filepath.Join(t.TempDir(), "capture")
	gitTest(t, s.snapshotRepository(), "worktree", "add", "--detach", materialized, first.Commits.Head)
	t.Cleanup(func() { gitTest(t, s.snapshotRepository(), "worktree", "remove", "--force", materialized) })
	if data, err := os.ReadFile(filepath.Join(materialized, "ui", "second.txt")); err != nil || string(data) != "working second\n" {
		t.Fatalf("capture checkout did not use the saved head: %q, %v", data, err)
	}
	archive := filepath.Join(t.TempDir(), "capture.tar")
	if err := archiveRevision(ctx, s.snapshotRepository(), first.Commits.Head, archive); err != nil {
		t.Fatal(err)
	}
	read, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	tr := tar.NewReader(read)
	for {
		header, err := tr.Next()
		if err != nil {
			t.Fatal("saved first file missing from capture archive:", err)
		}
		if header.Name == "ui/first.txt" {
			data, err := io.ReadAll(tr)
			if err != nil || string(data) != "staged first\n" {
				t.Fatalf("incorrect saved file in capture archive: %q, %v", data, err)
			}
			break
		}
	}

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/snapshot", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost")
	(reviewHub{}).serveReview(w, req, s, "snapshot", "http://localhost")
	if w.Code != http.StatusNoContent {
		t.Fatalf("refresh snapshot: %d %s", w.Code, w.Body)
	}
	next, err := s.read()
	if err != nil {
		t.Fatal(err)
	}
	if next.Commits.Head == first.Commits.Head || next.Round != first.Round+1 ||
		next.Cards[0].Revision != 1 || next.Cards[0].Status != "verified" || next.Cards[1].Change != "pending" ||
		next.Evidence[0].Status != "verified" || next.Evidence[1].Status != "unverified" || next.Feedback[0].ID != "saved-feedback" {
		t.Fatalf("refresh lost unchanged work or kept changed evidence current: %+v", next)
	}
	again, err := refreshWorkingReview(ctx, s, config, "", false)
	if err != nil || again.Commits != next.Commits || again.Round != next.Round {
		t.Fatalf("unchanged snapshot should be idempotent: %v %+v", err, again.Commits)
	}
}

func TestWorkingSnapshotAdoptsMatchingLegacyReviewInPlace(t *testing.T) {
	ctx := context.Background()
	r := testRepo(t)
	writeTest(t, r.root, "ui/form.txt", "old form\n")
	commitTest(t, r, "base")
	writeTest(t, r.root, "ui/form.txt", "new form\n")
	c, err := r.commits("main", "main", true)
	if err != nil {
		t.Fatal(err)
	}
	config := Config{Visible: []string{"ui/**"}}
	hunks, err := r.hunks(c, config.Visible, true)
	if err != nil || len(hunks) != 1 {
		t.Fatalf("legacy working comparison: %v %+v", err, hunks)
	}
	card := Card{
		ID: "form", Title: "Form changes", Kind: "behavior", Status: "inferred", Hunks: []string{hunks[0].ID}, Sources: []string{hunks[0].Path}, Revision: 7, Round: 4, Change: "new",
	}
	card.Fingerprint, _ = cardFingerprint(card.Hunks, lookupHunks(hunks))
	s := newStore(r, "main")
	previous, err := s.update(func(review *Review) error {
		review.Commits = c
		review.Round = 4
		review.ReviewedRound = 3
		review.Cards = []Card{card}
		review.Feedback = []Feedback{{ID: "existing", Card: card.ID}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	hub := reviewHub{dir: t.TempDir()}
	id, err := hub.register(s)
	if err != nil {
		t.Fatal(err)
	}
	writeTest(t, r.root, "ui/form.txt", "unmatched edit\n")
	if _, err := refreshWorkingReview(ctx, s, config, "", true); err == nil {
		t.Fatal("adopted mismatched live content")
	}
	backupPath := filepath.Join(s.dir, "review.before-snapshot.json")
	if _, err := os.Stat(backupPath); !os.IsNotExist(err) {
		t.Fatalf("failed adoption wrote a backup: %v", err)
	}
	writeTest(t, r.root, "ui/form.txt", "new form\n")
	next, err := refreshWorkingReview(ctx, s, config, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if !next.Working || next.Round != previous.Round || next.ReviewedRound != previous.ReviewedRound ||
		next.Cards[0].Revision != card.Revision || next.Feedback[0].ID != "existing" {
		t.Fatalf("adoption changed the review history: %+v", next)
	}
	if found, ok := hub.lookup(id); !ok || found.dir != s.dir {
		t.Fatal("adoption changed the review URL identity")
	}
	selected, err := s.workingStore()
	if err != nil || selected.dir != s.dir {
		t.Fatal("--working would not address the adopted store")
	}
	backup, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	var saved Review
	if err := decode(bytes.NewReader(backup), &saved); err != nil || saved.Commits != previous.Commits || saved.Working {
		t.Fatalf("wrong adoption backup: %v, %+v", err, saved.Commits)
	}
}
