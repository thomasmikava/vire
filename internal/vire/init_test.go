package vire

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitInstallsOnlyInExistingAgentDirectories(t *testing.T) {
	const reviewSkill = "skills/vire-review/SKILL.md"
	for _, test := range []struct {
		name   string
		dirs   []string
		want   []string
		absent []string
	}{
		{"Codex", []string{".agents"}, []string{".agents/" + reviewSkill, ".gitignore"}, []string{".claude"}},
		{"Claude Code", []string{".claude"}, []string{".claude/" + reviewSkill, ".claude/settings.json", ".gitignore"}, []string{".agents"}},
		{"both", []string{".agents", ".claude"}, []string{".agents/" + reviewSkill, ".claude/" + reviewSkill, ".claude/settings.json", ".gitignore"}, nil},
		{"neither", nil, nil, []string{".agents", ".claude", ".gitignore"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			for _, dir := range test.dirs {
				if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
					t.Fatal(err)
				}
			}
			err := initProject(repository{root: root}, io.Discard)
			if len(test.dirs) == 0 {
				if err == nil || !strings.Contains(err.Error(), "repository root") {
					t.Fatalf("expected setup instructions, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			for _, name := range test.want {
				if _, err := os.Stat(filepath.Join(root, name)); err != nil {
					t.Error(err)
				}
			}
			for _, name := range test.absent {
				if _, err := os.Lstat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("expected %s to be absent, got %v", name, err)
				}
			}
		})
	}
}
