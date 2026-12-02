package vire

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const maxRepositoryInstructions = 8000

type repositorySettings struct {
	Root         string `json:"root"`
	Instructions string `json:"instructions"`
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

func (h reviewHub) serveRepository(w http.ResponseWriter, r *http.Request, resource, origin string) {
	id, action, slash := strings.Cut(resource, "/")
	if !slash || !hexID(id, 64) || (action != "instructions" && action != "delete-reviews") {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPost {
		if !acceptPagePost(w, r, origin) {
			return
		}
	} else if r.Method != http.MethodGet || action != "instructions" {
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
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := h.cleanReviews(ctx, matches); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				http.Error(w, "A review is busy. Try again when the current operation finishes.", http.StatusConflict)
			} else {
				http.Error(w, "Vire could not delete all saved reviews for this repository.", http.StatusInternalServerError)
			}
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	settings, err := h.readRepositorySettings(id)
	if err != nil {
		http.Error(w, "Vire could not load the AI review instructions.", http.StatusInternalServerError)
		return
	}
	if settings.Root == "" {
		if len(matches) == 0 {
			http.NotFound(w, r)
			return
		}
		settings.Root = matches[0].repo.root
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
	path := h.repositorySettingsPath(id)
	if strings.TrimSpace(*update.Instructions) == "" {
		err = os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	} else {
		settings.Instructions = *update.Instructions
		err = writeJSON(path, settings)
	}
	if err != nil {
		http.Error(w, "Vire could not save the AI review instructions.", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
