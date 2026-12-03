package vire

import (
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
)

type reviewLocation struct {
	root, checkout string
}

// Load Git's worktree list once per storage root during a catalog or action request.
type reviewLocations map[string][]gitWorktree

func (locations reviewLocations) forStore(s store) reviewLocation {
	root, checkout := s.repo.root, s.repo.checkout
	trees, cached := locations[root]
	if !cached {
		trees, _ = s.repo.worktrees()
		locations[root] = trees
	}
	if len(trees) > 0 {
		root = trees[0].path
	}
	if checkout == "" {
		checkout = s.repo.root
	}
	if s.repo.checkout == "" || !slices.ContainsFunc(trees, func(tree gitWorktree) bool { return tree.path == checkout }) {
		for _, tree := range trees {
			if tree.branch != "" && tree.branch == s.branch {
				checkout = tree.path
				break
			}
		}
	}
	return reviewLocation{filepath.Clean(root), filepath.Clean(checkout)}
}

func (location reviewLocation) id() string {
	return digest([]byte(location.root + "\x00" + location.checkout))
}

func (h reviewHub) serveWorktree(w http.ResponseWriter, r *http.Request, resource, origin string) {
	id, action, slash := strings.Cut(resource, "/")
	if !slash || !hexID(id, 64) || (action != "path" && action != "delete-reviews" && action != "cleanup") {
		http.NotFound(w, r)
		return
	}
	if action == "delete-reviews" && r.Method == http.MethodPost {
		if !acceptPagePost(w, r, origin) {
			return
		}
	} else if (action != "path" && action != "cleanup") || r.Method != http.MethodGet {
		http.Error(w, "Method rejected", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reviews, err := h.registeredReviews()
	if err != nil {
		http.Error(w, "The review list is unavailable.", http.StatusInternalServerError)
		return
	}
	var matches []store
	var checkout string
	locations := make(reviewLocations)
	for _, s := range reviews {
		if location := locations.forStore(s); location.id() == id {
			checkout = location.checkout
			matches = append(matches, s)
		}
	}
	if action == "delete-reviews" {
		h.serveReviewSetDeletion(w, r, matches)
		return
	}
	if action == "cleanup" {
		h.serveWorktreeCleanup(w, r, matches)
		return
	}
	if checkout == "" {
		settings, err := h.savedRepositorySettings()
		if err != nil {
			http.Error(w, "The review list is unavailable.", http.StatusInternalServerError)
			return
		}
		for _, repo := range settings {
			s := store{repo: repository{root: repo.Root, checkout: repo.Root}}
			if location := locations.forStore(s); location.id() == id {
				checkout = location.checkout
				break
			}
		}
	}
	if checkout == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, checkout)
}
