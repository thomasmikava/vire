package vire

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRecoverCaptureWorktreesUsesOwnershipAndCaptureLock(t *testing.T) {
	s, commits := codeReviewFixture(t, false)
	owned := addTestCaptureWorktree(t, s, "000000000001", commits.Head)
	unmarked := filepath.Join(s.captureWorktreeRoot(), "000000000002")
	gitTest(t, s.repo, "worktree", "add", "--detach", unmarked, commits.Head)
	outside := filepath.Join(t.TempDir(), "000000000003")
	gitTest(t, s.repo, "worktree", "add", "--detach", "--lock", "--reason", s.captureWorktreeReason(outside), outside, commits.Head)
	if err := os.WriteFile(filepath.Join(owned, "runner-data"), []byte("Scratch data"), 0600); err != nil {
		t.Fatal(err)
	}

	lock, err := s.lock("capture")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := s.recoverIdleCaptureWorktrees(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(owned); err != nil {
		t.Fatalf("recovery touched an active capture: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.recoverIdleCaptureWorktrees(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertCaptureWorktreeRemoved(t, s, owned)
	for _, path := range []string{unmarked, outside} {
		if _, err := os.Stat(filepath.Join(path, "example.txt")); err != nil {
			t.Fatalf("recovery touched an unowned checkout: %v", err)
		}
	}
}

func TestDeleteReviewRecoversCaptureWorktrees(t *testing.T) {
	s, commits := codeReviewFixture(t, true)
	owned := addTestCaptureWorktree(t, s, "000000000001", commits.Head)
	missing := addTestCaptureWorktree(t, s, "000000000002", commits.MergeBase)
	if err := os.RemoveAll(missing); err != nil {
		t.Fatal(err)
	}
	h := reviewHub{dir: t.TempDir()}
	if err := h.cleanReview(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	assertCaptureWorktreeRemoved(t, s, owned)
	assertCaptureWorktreeRemoved(t, s, missing)
	if _, err := os.Stat(s.dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected the review to be deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.repo.root, "example.txt")); err != nil {
		t.Fatalf("deletion touched the main checkout: %v", err)
	}
}

func TestDeleteReviewPreservesAnUnownedOrReplacedCheckout(t *testing.T) {
	for _, replacement := range []bool{false, true} {
		name := "unowned Git worktree"
		if replacement {
			name = "replaced capture folder"
		}
		t.Run(name, func(t *testing.T) {
			s, commits := codeReviewFixture(t, false)
			path := filepath.Join(s.captureWorktreeRoot(), "000000000001")
			want := errReviewContainsCheckout
			if replacement {
				addTestCaptureWorktree(t, s, filepath.Base(path), commits.Head)
				if err := os.RemoveAll(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
				want = errCaptureWorktreeCleanup
			} else {
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				gitTest(t, s.repo, "worktree", "add", "--detach", path, commits.Head)
			}
			file := filepath.Join(path, "my-work")
			if err := os.WriteFile(file, []byte("Keep this"), 0600); err != nil {
				t.Fatal(err)
			}
			h := reviewHub{dir: t.TempDir()}
			if err := h.cleanReview(t.Context(), s); !errors.Is(err, want) {
				t.Fatalf("expected deletion to stop: %v", err)
			}
			if _, err := os.Stat(filepath.Join(s.dir, "review.json")); err != nil {
				t.Fatalf("deletion removed the review: %v", err)
			}
			if data, err := os.ReadFile(file); err != nil || string(data) != "Keep this" {
				t.Fatalf("deletion touched user files: %q, %v", data, err)
			}
		})
	}
}

func addTestCaptureWorktree(t *testing.T, s store, name, commit string) string {
	t.Helper()
	path := filepath.Join(s.captureWorktreeRoot(), name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if s.draftPath() {
		s.repo = s.snapshotRepository()
	}
	if err := s.createCaptureWorktree(t.Context(), path, commit); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertCaptureWorktreeRemoved(t *testing.T, s store, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("capture worktree directory remains: %v", err)
	}
	trees, err := s.repo.worktrees()
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(trees, func(tree gitWorktree) bool { return filepath.Clean(tree.path) == path }) {
		t.Fatalf("Git still lists the removed worktree: %s", path)
	}
}
