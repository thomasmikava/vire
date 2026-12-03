package vire

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofrs/flock"
)

const maxRepositoryInstructions = 8000

type repositorySettings struct {
	Root           string                 `json:"root"`
	Instructions   string                 `json:"instructions,omitempty"`
	CaptureMode    string                 `json:"captureMode,omitempty"`
	ReviewAccounts map[string]codeAccount `json:"reviewAccounts,omitempty"`
}

func repositoryID(root string) string { return digest([]byte(filepath.Clean(root))) }

func (h reviewHub) repositorySettingsPath(id string) string {
	return filepath.Join(h.dir, "repositories", id+".json")
}

func (h reviewHub) readRepositorySettings(id string) (repositorySettings, error) {
	var settings repositorySettings
	f, err := os.Open(h.repositorySettingsPath(id))
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	defer f.Close()
	if err := decode(f, &settings); err != nil {
		return repositorySettings{}, err
	}
	if !filepath.IsAbs(settings.Root) || repositoryID(settings.Root) != id {
		return repositorySettings{}, errors.New("invalid saved repository settings")
	}
	return settings, nil
}

func (h reviewHub) savedRepositorySettings() ([]repositorySettings, error) {
	entries, err := os.ReadDir(filepath.Join(h.dir, "repositories"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var saved []repositorySettings
	for _, entry := range entries {
		id, jsonFile := strings.CutSuffix(entry.Name(), ".json")
		if !jsonFile || entry.IsDir() || !hexID(id, 64) {
			continue
		}
		if settings, err := h.readRepositorySettings(id); err == nil && settings.Root != "" {
			saved = append(saved, settings)
		}
	}
	return saved, nil
}

func (h reviewHub) reviewInstructions(root string) (string, error) {
	settings, err := h.readRepositorySettings(repositoryID(root))
	return settings.Instructions, err
}

func (h reviewHub) updateRepositorySettings(root string, edit func(*repositorySettings)) error {
	path := h.repositorySettingsPath(repositoryID(root))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	lock := flock.New(path + ".lock")
	if err := lock.Lock(); err != nil {
		return err
	}
	defer lock.Close()
	settings, err := h.readRepositorySettings(repositoryID(root))
	if err != nil {
		return err
	}
	settings.Root = root
	edit(&settings)
	if settings.Instructions != "" || settings.CaptureMode != "" || len(settings.ReviewAccounts) != 0 {
		return writeJSON(path, settings)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Agents can write the review in their workspace. The hub owns local
// repository settings and can persist the preference after linking succeeds.
func (h reviewHub) savePendingCodeAccounts(s store) error {
	state, err := s.readCodeThreads()
	if err != nil || len(state.PendingAccounts) == 0 {
		return err
	}
	return s.updateCodeThreads(func(_ Review, current *codeThreads) error {
		if len(current.PendingAccounts) == 0 {
			return nil
		}
		if err := h.updateRepositorySettings(s.repo.root, func(settings *repositorySettings) {
			if settings.ReviewAccounts == nil {
				settings.ReviewAccounts = make(map[string]codeAccount)
			}
			for repository, preference := range current.PendingAccounts {
				if _, exists := settings.ReviewAccounts[repository]; preference.Explicit || !exists {
					settings.ReviewAccounts[repository] = preference.Account
				}
			}
		}); err != nil {
			return err
		}
		current.PendingAccounts = nil
		return nil
	})
}

func (h reviewHub) serveRepository(w http.ResponseWriter, r *http.Request, resource, origin string) {
	id, action, slash := strings.Cut(resource, "/")
	readable := action == "instructions" || action == "path" || action == "capture-mode"
	if !slash || !hexID(id, 64) || (!readable && action != "delete-reviews") {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPost && action != "path" {
		if !acceptPagePost(w, r, origin) {
			return
		}
	} else if r.Method != http.MethodGet || !readable {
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
	for _, s := range reviews {
		if repositoryID(s.repo.root) == id {
			matches = append(matches, s)
		}
	}
	if action == "delete-reviews" {
		h.serveReviewSetDeletion(w, r, matches)
		return
	}

	settings, err := h.readRepositorySettings(id)
	if err != nil {
		http.Error(w, "Vire could not load the repository settings.", http.StatusInternalServerError)
		return
	}
	if settings.Root == "" {
		if len(matches) == 0 {
			locations := make(reviewLocations)
			for _, s := range reviews {
				if location := locations.forStore(s); repositoryID(location.root) == id {
					settings.Root = location.root
					break
				}
			}
			if settings.Root == "" {
				http.NotFound(w, r)
				return
			}
		} else {
			settings.Root = matches[0].repo.root
		}
	}
	if action == "path" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, settings.Root)
		return
	}
	if action == "capture-mode" {
		h.serveCaptureMode(w, r, settings)
		return
	}
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"instructions": settings.Instructions})
		return
	}

	var update struct {
		Instructions *string `json:"instructions"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	if err := decode(r.Body, &update); err != nil || update.Instructions == nil {
		http.Error(w, "Vire could not read the AI review instructions.", http.StatusBadRequest)
		return
	}
	if utf8.RuneCountInString(*update.Instructions) > maxRepositoryInstructions {
		http.Error(w, "Use 8,000 characters or fewer.", http.StatusBadRequest)
		return
	}
	err = h.updateRepositorySettings(settings.Root, func(settings *repositorySettings) {
		settings.Instructions = *update.Instructions
		if strings.TrimSpace(settings.Instructions) == "" {
			settings.Instructions = ""
		}
	})
	if err != nil {
		http.Error(w, "Vire could not save the AI review instructions.", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h reviewHub) serveCaptureMode(w http.ResponseWriter, r *http.Request, settings repositorySettings) {
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"mode": settings.captureMode()})
		return
	}
	var update struct {
		Mode string `json:"mode"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := decode(r.Body, &update); err != nil || update.Mode != captureAsk && update.Mode != captureAutomatic {
		http.Error(w, "Choose when Vire should ask before running.", http.StatusBadRequest)
		return
	}
	if err := h.setCaptureMode(settings.Root, update.Mode); err != nil {
		http.Error(w, "Vire could not save screenshot settings.", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h reviewHub) serveReviewSetDeletion(w http.ResponseWriter, r *http.Request, matches []store) {
	var confirmed reviewDeletion
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := decode(r.Body, &confirmed); err != nil {
		http.Error(w, "Confirm which reviews to delete.", http.StatusBadRequest)
		return
	}
	timeout := 2 * time.Second
	if confirmed.Cleanup != nil {
		timeout = 45 * time.Second
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(50 * time.Second))
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	if err := h.cleanConfirmedReviews(ctx, matches, &confirmed); err != nil {
		var cleanupFailure worktreeCleanupError
		switch {
		case errors.Is(err, errReviewDeletionChanged):
			http.Error(w, err.Error(), http.StatusPreconditionFailed)
		case errors.Is(err, errReviewDeliveryActive):
			http.Error(w, err.Error(), http.StatusConflict)
		case errors.Is(err, errCaptureWorktreeCleanup):
			http.Error(w, errCaptureWorktreeCleanup.Error(), http.StatusConflict)
		case errors.Is(err, errReviewContainsCheckout):
			http.Error(w, errReviewContainsCheckout.Error(), http.StatusConflict)
		case errors.As(err, &cleanupFailure):
			http.Error(w, err.Error(), http.StatusConflict)
		case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			http.Error(w, "A review is busy. Try again when the current operation finishes.", http.StatusConflict)
		default:
			http.Error(w, "Vire could not delete the selected reviews.", http.StatusInternalServerError)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
