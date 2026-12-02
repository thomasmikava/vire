package vire

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed skills
var skills embed.FS

func initProject(repo repository, out io.Writer) error {
	for _, destination := range []string{".agents", ".claude"} {
		err := fs.WalkDir(skills, "skills", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			target := filepath.Join(repo.root, destination, filepath.FromSlash(path))
			old, err := os.ReadFile(target)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			data, err := skills.ReadFile(path)
			if err != nil {
				return err
			}
			if old != nil && !bytes.Equal(old, data) && !bytes.Contains(old, []byte("Installed by Vire")) {
				return fmt.Errorf("skill %s already exists and is not managed by Vire", target)
			}
			if bytes.Equal(old, data) {
				return nil
			}
			return writeAtomic(target, data)
		})
		if err != nil {
			return err
		}
	}
	gitignore := filepath.Join(repo.root, ".gitignore")
	contents, err := os.ReadFile(gitignore)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	old := string(contents)
	for _, line := range []string{"/.vire/reviews/", "/.vire/config.local.json"} {
		found := false
		for candidate := range strings.SplitSeq(old, "\n") {
			if strings.TrimSpace(candidate) == line {
				found = true
				break
			}
		}
		if !found {
			if old != "" && !strings.HasSuffix(old, "\n") {
				old += "\n"
			}
			old += line + "\n"
		}
	}
	if old != string(contents) {
		if err := writeAtomic(gitignore, []byte(old)); err != nil {
			return err
		}
	}
	if err := installHook(repo.root); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Installed the Vire skills and Claude Code stop hook. Ask your agent to set up Vire in this project.")
	return err
}

const stopHookCommand = "vire check --stop-hook"

func installHook(root string) error {
	path := filepath.Join(root, ".claude", "settings.json")
	settings := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &settings); err != nil {
			return fmt.Errorf(".claude/settings.json: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if settings == nil {
		return errors.New(".claude/settings.json must be an object")
	}
	hooks := map[string]json.RawMessage{}
	if raw := settings["hooks"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &hooks); err != nil {
			return err
		}
		if hooks == nil {
			return errors.New("Claude hooks must be an object")
		}
	}
	var stop []json.RawMessage
	if raw := hooks["Stop"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &stop); err != nil {
			return err
		}
	}
	for _, entry := range stop {
		var group struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		}
		if err := json.Unmarshal(entry, &group); err == nil {
			for _, h := range group.Hooks {
				if h.Command == stopHookCommand {
					return nil
				}
			}
		}
	}
	stop = append(stop, json.RawMessage(`{"hooks":[{"type":"command","command":"vire check --stop-hook","timeout":15}]}`))
	hooks["Stop"], err = json.Marshal(stop)
	if err != nil {
		return err
	}
	settings["hooks"], err = json.Marshal(hooks)
	if err != nil {
		return err
	}
	return writeJSON(path, settings)
}

func encode(out io.Writer, value any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}
