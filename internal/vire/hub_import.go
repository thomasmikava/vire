package vire

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofrs/flock"
)

// Old clients located the catalog through the process environment. Import each
// discovered catalog once, leaving the reviews and their evidence in place.
func (h reviewHub) importLegacyHub(dir string) error {
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}
	mark := filepath.Join(h.dir, "imports", digest([]byte(dir))+".json")
	if _, err := os.Stat(mark); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(mark), 0700); err != nil {
		return err
	}
	lock := flock.New(mark + ".lock")
	defer lock.Close()
	if err := lock.Lock(); err != nil {
		return err
	}
	if _, err := os.Stat(mark); err == nil {
		return nil
	}
	old := reviewHub{dir: dir}
	settings, err := old.savedRepositorySettings()
	if err != nil {
		return err
	}
	for _, entry := range settings {
		if err := importJSON(h.repositorySettingsPath(repositoryID(entry.Root)), entry); err != nil {
			return err
		}
	}
	reviews, err := old.registeredReviews()
	if err != nil {
		return err
	}
	for _, s := range reviews {
		info, err := os.Stat(filepath.Join(s.dir, "review.json"))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if connection, err := old.readConnection(s); err == nil && connection.ID != "" {
			if connection.Environment == nil {
				connection.Environment = agentEnvironment()
			}
			if err := importJSON(h.connectionPath(s), connection); err != nil {
				return err
			}
		}
		entry := reviewRegistration{Root: s.repo.root, Checkout: s.repo.checkout, Branch: s.branch, Draft: s.draftPath()}
		if err := importJSON(h.registration(reviewRouteID(s)), entry); err != nil {
			return err
		}
	}
	return writeJSON(mark, dir)
}

func importJSON(path string, value any) error {
	data, err := jsonDocument(value)
	if err != nil {
		return err
	}
	err = publishFile(path, data, os.Link)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	return err
}

func (h reviewHub) importedHubs() ([]reviewHub, error) {
	dir := filepath.Join(h.dir, "imports")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var hubs []reviewHub
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !hexID(id, 64) || !entry.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		var path string
		if err == nil && json.Unmarshal(data, &path) == nil && filepath.IsAbs(path) && digest([]byte(path)) == id {
			hubs = append(hubs, reviewHub{dir: path})
		}
	}
	return hubs, nil
}
