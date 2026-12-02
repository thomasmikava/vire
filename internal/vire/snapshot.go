package vire

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func (s store) draftStore() store {
	if !s.draftPath() {
		s.dir += ".draft"
	}
	return s
}

func (s store) draftPath() bool { return strings.HasSuffix(s.dir, ".draft") }

func (s store) workingStore() (store, error) {
	review, err := s.read()
	if err != nil || review.Working {
		return s, err
	}
	return s.draftStore(), nil
}

func (s store) snapshotRepository() repository {
	r := s.repo
	r.alternateObjects = filepath.Join(s.dir, "objects")
	return r
}

func alternateObjectPath(path string) string {
	if strings.ContainsRune(path, os.PathListSeparator) || strings.HasPrefix(path, `"`) {
		return strconv.Quote(path)
	}
	return path
}

// Use a private index and object directory. The working copy, user index and
// branch refs never change, and uncommitted blobs never enter the source Git DB.
func (s store) saveWorkingCommit(ctx context.Context, checkout repository, parent string) (string, error) {
	common, err := checkout.git("rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	paths := []string{"--", ".", ":(exclude).vire/reviews", ":(exclude).vire/config.local.json"}
	stage, err := checkout.git(append([]string{"ls-files", "--stage", "-z"}, paths...)...)
	if err != nil {
		return "", err
	}
	files, err := checkout.git(append([]string{"ls-files", "--cached", "--others", "--exclude-standard", "-z"}, paths...)...)
	if err != nil {
		return "", err
	}
	objects := s.snapshotRepository().alternateObjects
	if err := os.MkdirAll(objects, 0700); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(s.dir, "snapshot-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	env := []string{
		"GIT_INDEX_FILE=" + filepath.Join(tmp, "index"),
		"GIT_OBJECT_DIRECTORY=" + objects,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=" + alternateObjectPath(filepath.Join(trimLine(common), "objects")),
		"GIT_AUTHOR_NAME=Vire", "GIT_AUTHOR_EMAIL=snapshot@vire.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z",
		"GIT_COMMITTER_NAME=Vire", "GIT_COMMITTER_EMAIL=snapshot@vire.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z",
	}
	git := func(input []byte, args ...string) (string, error) {
		cmd := gitCommand(ctx, checkout.root, append([]string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}, args...)...)
		cmd.Env = append(cmd.Env, env...)
		cmd.Stdin = bytes.NewReader(input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("save working snapshot: git %s: %w %s", args[0], err, strings.TrimSpace(stderr.String()))
		}
		return trimLine(out), nil
	}
	if _, err := git(nil, "read-tree", "--empty"); err != nil {
		return "", err
	}
	if _, err := git(stage, "update-index", "-z", "--index-info"); err != nil {
		return "", err
	}
	if len(files) > 0 {
		// Pass the exact tracked and unignored paths, including deleted index
		// entries. Git add treats an ignored directory as an error if it sees
		// its name in an exclusion pathspec.
		if _, err := git(files, "--literal-pathspecs", "add", "-A", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
			return "", err
		}
	}
	tree, err := git(nil, "write-tree")
	if err != nil {
		return "", err
	}
	actual, err := checkout.resolve("HEAD")
	if err != nil || actual != parent {
		return "", errors.New("the checkout moved while saving the working snapshot; retry")
	}
	return git(nil, "commit-tree", tree, "-p", parent, "-m", "Vire working tree snapshot", "--no-gpg-sign")
}

func snapshotPatch(repo repository, commits Commits) ([]byte, error) {
	args := append(slices.Clone(reviewDiffArgs), "--patch", "--binary", "--full-index", commits.MergeBase, commits.Head, "--")
	return repo.git(args...)
}

func (s store) patchPath(commits Commits) string {
	id := digest([]byte(commits.MergeBase + "\x00" + commits.Head))[:24]
	return filepath.Join(s.dir, "patches", id+".patch")
}

func refreshWorkingReview(ctx context.Context, s store, config Config, base string, adopt bool) (Review, error) {
	checkout, ok := s.repo.reviewCheckout(s.branch, "")
	if !ok {
		return Review{}, errors.New("check out the review branch before saving its working snapshot")
	}
	return s.update(func(r *Review) error {
		if base == "" {
			base = r.Commits.BaseRef
		}
		if base == "" {
			base = config.Base
		}
		commits, err := checkout.commits(s.branch, base, true)
		if err != nil {
			return err
		}
		if adopt {
			if r.Working || r.Round == 0 || r.Commits.Head != r.Commits.MergeBase || r.Commits.Head != commits.Head || r.Commits.Base != commits.Base {
				return errors.New("only an existing same-commit review on this checkout can adopt a working snapshot")
			}
		} else if !s.draftPath() && !r.Working {
			return errors.New("choose --adopt to keep the existing review page when converting it to a working snapshot")
		}
		parent := commits.Head
		commits.Head, err = s.saveWorkingCommit(ctx, checkout, parent)
		if err != nil {
			return err
		}
		repo := s.snapshotRepository()
		hunks, err := repo.hunks(commits, config.Visible, false)
		if err != nil {
			return err
		}
		if r.Working && r.Commits == commits {
			syncVisualChanges(r, hunks, config)
			return nil
		}
		if adopt {
			lookup := lookupHunks(hunks)
			for _, card := range r.Cards {
				if len(card.Hunks) == 0 || card.Change == "removed" || card.Change == "pending" {
					continue
				}
				if fp, ok := cardFingerprint(card.Hunks, lookup); !ok || fp != card.Fingerprint {
					return fmt.Errorf("existing card %q does not match the saved working changes", card.ID)
				}
			}
		}
		patch, err := snapshotPatch(repo, commits)
		if err != nil {
			return err
		}
		if err := writeAtomic(s.patchPath(commits), patch); err != nil {
			return err
		}
		flows, err := flowFiles(repo, commits.Head)
		if err != nil {
			return err
		}
		oldFlows, err := flowFiles(repo, commits.MergeBase)
		if err != nil {
			return err
		}
		oldRound := r.Round
		if adopt {
			if err := writeJSON(filepath.Join(s.dir, "review.before-snapshot.json"), *r); err != nil {
				return err
			}
		}
		r.Working = true
		syncReview(r, commits, hunks, flows, oldFlows, adopt)
		syncVisualChanges(r, hunks, config)
		if adopt {
			// A proven matching legacy review gains a saved comparison, while
			// its existing card rounds and feedback remain in place.
			r.Round = oldRound
		}
		staleWorkingEvidence(r)
		return nil
	})
}

func staleWorkingEvidence(r *Review) {
	for i := range r.Cards {
		card := &r.Cards[i]
		if slices.ContainsFunc(card.Scenarios, func(id string) bool { return slices.Contains(r.CaptureDirty, id) }) {
			withhold(card)
		}
	}
	for i := range r.Evidence {
		e := &r.Evidence[i]
		if slices.Contains(r.CaptureDirty, e.Scenario) {
			e.Status = "unverified"
			e.Problem = "The working snapshot changed and this scenario needs a new capture."
		}
	}
}
