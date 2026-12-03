package vire

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var errCaptureWorktreeCleanup = errors.New("Vire could not clean up a temporary capture worktree. Try again.")
var errReviewContainsCheckout = errors.New("A Git worktree is inside this review folder. Move it before deleting the review.")

func (s store) captureWorktreeRoot() string { return filepath.Join(s.dir, "w") }

func (s store) captureWorktreeReason(path string) string {
	return "Vire screenshot capture " + reviewRouteID(s) + "/" + filepath.Base(path)
}

func (s store) createCaptureWorktree(ctx context.Context, path, commit string) error {
	cmd := s.repo.command(ctx, s.repo.root, "-c", "core.hooksPath="+os.DevNull, "worktree", "add",
		"--detach", "--lock", "--reason", s.captureWorktreeReason(path), "--", path, commit)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("create capture worktree: %w %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (s store) removeCaptureWorktree(ctx context.Context, path string) error {
	// Git can remove the registration even if an interrupted cleanup already
	// removed the directory. Verify the backlink if anything still exists.
	if info, err := os.Lstat(path); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%w The capture path changed.", errCaptureWorktreeCleanup)
		}
		gitFile, err := os.Lstat(filepath.Join(path, ".git"))
		if err != nil || !gitFile.Mode().IsRegular() {
			return fmt.Errorf("%w The checkout at the capture path changed.", errCaptureWorktreeCleanup)
		}
		admin, err := s.repo.gitAt(path, "rev-parse", "--absolute-git-dir")
		if err != nil {
			return fmt.Errorf("%w %v", errCaptureWorktreeCleanup, err)
		}
		locked, err := os.ReadFile(filepath.Join(trimLine(admin), "locked"))
		if err != nil || trimLine(locked) != s.captureWorktreeReason(path) {
			return fmt.Errorf("%w The checkout at the capture path changed.", errCaptureWorktreeCleanup)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w %v", errCaptureWorktreeCleanup, err)
	}
	cmd := s.repo.command(ctx, s.repo.root, "worktree", "remove", "--force", "--force", "--", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w %v %s", errCaptureWorktreeCleanup, err, strings.TrimSpace(string(output)))
	}
	return nil
}

// Hold the review's capture lock while recovering interrupted runs.
func (s store) recoverCaptureWorktrees(ctx context.Context, deleting bool) error {
	if _, err := os.Stat(filepath.Join(s.repo.root, ".git")); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	trees, err := s.repo.worktrees()
	if err != nil {
		return err
	}
	root := s.captureWorktreeRoot()
	var cleanupErr error
	for _, tree := range trees {
		if err := ctx.Err(); err != nil {
			return errors.Join(cleanupErr, err)
		}
		path := filepath.Clean(tree.path)
		owned := tree.detached && filepath.Dir(path) == root &&
			hexID(filepath.Base(path), 12) && tree.lockReason == s.captureWorktreeReason(path)
		if owned {
			cleanupErr = errors.Join(cleanupErr, s.removeCaptureWorktree(ctx, path))
		} else if deleting {
			relative, err := filepath.Rel(s.dir, path)
			if err == nil && filepath.IsLocal(relative) {
				cleanupErr = errors.Join(cleanupErr, errReviewContainsCheckout)
			}
		}
	}
	return cleanupErr
}

func (s store) recoverIdleCaptureWorktrees(ctx context.Context) error {
	lock := s.lockFile("capture")
	defer lock.Close()
	available, err := lock.TryLock()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !available {
		return err
	}
	return s.recoverCaptureWorktrees(ctx, false)
}
