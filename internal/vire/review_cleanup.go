package vire

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

type worktreeCleanupError string

func (e worktreeCleanupError) Error() string { return string(e) }

type cleanupRequest struct {
	Worktree string `json:"worktree"`
	Stamp    string `json:"stamp"`
}

type cleanupState struct {
	Resources    []reviewResource `json:"resources,omitempty"`
	RemovalStamp string           `json:"removalStamp,omitempty"`
}

type cleanupResourceView struct {
	Label    string `json:"label"`
	Location string `json:"location,omitempty"`
	Status   string `json:"status,omitempty"`
}

type worktreeCleanupPlan struct {
	Path      string                `json:"path"`
	Stamp     string                `json:"stamp,omitempty"`
	Blocker   string                `json:"blocker,omitempty"`
	Removed   bool                  `json:"removed,omitempty"`
	Resources []cleanupResourceView `json:"resources,omitempty"`
	location  reviewLocation
	state     cleanupState
}

func (h reviewHub) cleanupDir(id string) string { return filepath.Join(h.dir, "worktree-cleanup", id) }

func (h reviewHub) lockWorktreeCleanup(ctx context.Context, id string) (*flock.Flock, error) {
	if !hexID(id, 64) {
		return nil, errReviewDeletionChanged
	}
	dir := h.cleanupDir(id)
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return nil, err
	}
	lock := flock.New(dir + ".lock")
	ok, err := lock.TryLockContext(ctx, 30*time.Millisecond)
	if err != nil || !ok {
		lock.Close()
		if err != nil {
			return nil, err
		}
		return nil, context.DeadlineExceeded
	}
	return lock, nil
}

func (h reviewHub) readCleanupState(id string) (cleanupState, error) {
	var state cleanupState
	file, err := os.Open(filepath.Join(h.cleanupDir(id), "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	defer file.Close()
	err = decode(file, &state)
	if err != nil {
		return state, err
	}
	for _, r := range state.Resources {
		if !hexID(r.ID, 16) || !slices.Contains([]string{"scratch", "process", "docker-container", "docker-volume", "manual"}, r.Kind) ||
			!slices.Contains([]string{"creating", "ready", "done"}, r.Phase) {
			return state, errors.New("invalid saved review resource")
		}
	}
	return state, err
}

func (h reviewHub) saveCleanupState(id string, state cleanupState) error {
	return writeJSON(filepath.Join(h.cleanupDir(id), "state.json"), state)
}

func (h reviewHub) serveWorktreeCleanup(w http.ResponseWriter, r *http.Request, matches []store) {
	if len(matches) == 0 {
		http.NotFound(w, r)
		return
	}
	location := make(reviewLocations).forStore(matches[0])
	plan, err := h.worktreeCleanupPreview(r.Context(), location)
	if err != nil {
		http.Error(w, "Vire could not check this worktree.", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = encode(w, plan)
}

func (h reviewHub) worktreeCleanupPreview(ctx context.Context, location reviewLocation) (worktreeCleanupPlan, error) {
	plan := worktreeCleanupPlan{Path: location.checkout, location: location}
	state, err := h.readCleanupState(location.id())
	if err != nil {
		return plan, err
	}
	plan.state = state
	pending := false
	for _, resource := range state.Resources {
		status := resource.Phase
		if resource.Kind == "manual" {
			status = "manual"
		}
		pending = pending || status == "creating"
		where := ""
		switch resource.Kind {
		case "scratch", "process":
			where = h.resourceDirectory(location.id(), resource.ID)
		case "docker-container", "docker-volume":
			where = resource.dockerName()
		}
		plan.Resources = append(plan.Resources, cleanupResourceView{resource.Label, where, status})
	}
	if location.checkout == location.root {
		plan.Blocker = "This is the main checkout."
		return plan, nil
	}
	hubs, err := h.importedHubs()
	if err != nil {
		return plan, err
	}
	for _, old := range hubs {
		previous, err := old.readCleanupState(location.id())
		if err != nil {
			return plan, err
		}
		if slices.ContainsFunc(previous.Resources, func(resource reviewResource) bool { return resource.Phase != "done" }) {
			plan.Blocker = "A previous Vire setup still tracks test resources for this checkout. Clean those up before removing the worktree."
			return plan, nil
		}
	}
	repo := repository{root: location.root}
	trees, err := repo.worktrees()
	if err != nil {
		return plan, err
	}
	index := slices.IndexFunc(trees, func(tree gitWorktree) bool { return filepath.Clean(tree.path) == location.checkout })
	if index < 0 {
		if _, err := os.Lstat(location.checkout); errors.Is(err, os.ErrNotExist) && state.RemovalStamp != "" {
			plan.Stamp, plan.Removed = state.RemovalStamp, true
		} else {
			plan.Blocker = "Git can’t find this linked worktree."
		}
		return plan, nil
	}
	if index == 0 || trees[index].locked {
		plan.Blocker = "Unlock this linked worktree in Git before removing it."
		return plan, nil
	}
	if pending {
		plan.Blocker = "A review resource is still being set up. Finish setup and reopen Delete."
		return plan, nil
	}
	if status, err := repo.command(ctx, location.checkout, "-c", "core.fsmonitor=false", "status", "--porcelain", "--untracked-files=normal").Output(); err != nil {
		return plan, err
	} else if len(status) > 0 {
		plan.Blocker = "This worktree has local changes. Keep or clear them before removing it."
		return plan, nil
	}
	gitFile, err := os.Lstat(filepath.Join(location.checkout, ".git"))
	if err != nil || !gitFile.Mode().IsRegular() {
		plan.Blocker = "Git’s link to this worktree changed."
		return plan, nil
	}
	link, err := os.ReadFile(filepath.Join(location.checkout, ".git"))
	if err != nil {
		return plan, err
	}
	resources := slices.Clone(state.Resources)
	for i := range resources {
		// A completed step keeps its identity so the same confirmation can be retried.
		resources[i].Phase = ""
	}
	stamp, err := json.Marshal([]any{location.id(), trees[index].head, trees[index].branch, gitFile.ModTime(), string(link), resources})
	if err != nil {
		return plan, err
	}
	plan.Stamp = digest(stamp)
	return plan, nil
}

func (h reviewHub) confirmWorktreeCleanup(ctx context.Context, request cleanupRequest, dirs []string, confirmed map[string]string) (worktreeCleanupPlan, error) {
	var empty worktreeCleanupPlan
	if len(dirs) == 0 || !hexID(request.Stamp, 64) {
		return empty, errReviewDeletionChanged
	}
	reviews, err := h.registeredReviews()
	if err != nil {
		return empty, err
	}
	locations := make(reviewLocations)
	var location reviewLocation
	count := 0
	for _, s := range reviews {
		candidate := locations.forStore(s)
		if candidate.id() != request.Worktree {
			continue
		}
		if info, err := os.Stat(filepath.Join(s.dir, "review.json")); errors.Is(err, os.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
			continue
		} else if err != nil {
			return empty, err
		}
		if _, allowed := confirmed[reviewRouteID(s)]; !allowed || !slices.Contains(dirs, s.dir) {
			return empty, errReviewDeletionChanged
		}
		location = candidate
		count++
	}
	if count != len(dirs) {
		return empty, errReviewDeletionChanged
	}
	plan, err := h.worktreeCleanupPreview(ctx, location)
	if err != nil {
		return empty, err
	}
	if plan.Blocker != "" {
		return empty, cleanupBlocked(plan.Blocker)
	}
	if plan.Stamp != request.Stamp {
		return empty, errReviewDeletionChanged
	}
	return plan, nil
}

func cleanupBlocked(message string) error { return worktreeCleanupError(message) }

func (h reviewHub) runWorktreeCleanup(ctx context.Context, plan worktreeCleanupPlan) error {
	id := plan.location.id()
	if err := h.cleanReviewResources(ctx, id, &plan.state); err != nil {
		return err
	}
	if plan.Removed {
		return nil
	}
	plan.state.RemovalStamp = plan.Stamp
	if err := h.saveCleanupState(id, plan.state); err != nil {
		return err
	}
	repo := repository{root: plan.location.root}
	cmd := repo.command(ctx, repo.root, "-c", "core.fsmonitor=false", "worktree", "remove", "--", plan.Path)
	if output, err := cmd.CombinedOutput(); err != nil {
		return cleanupBlocked("Git couldn’t remove the worktree. " + strings.TrimSpace(string(output)))
	}
	return nil
}

func (h reviewHub) finishWorktreeCleanup(id string) {
	state, err := h.readCleanupState(id)
	if err != nil {
		return
	}
	state.Resources = slices.DeleteFunc(state.Resources, func(r reviewResource) bool { return r.Phase == "done" })
	state.RemovalStamp = ""
	if len(state.Resources) > 0 {
		_ = h.saveCleanupState(id, state)
		return
	}
	dir := h.cleanupDir(id)
	_ = os.Remove(filepath.Join(dir, "state.json"))
	_ = os.Remove(filepath.Join(dir, "resources"))
	_ = os.Remove(dir)
}
