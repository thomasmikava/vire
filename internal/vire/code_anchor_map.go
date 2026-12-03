package vire

import (
	"os"
	"strings"
)

// Cache Git comparisons across the drafts shown in one preview. Matching a
// new patch suggests a location. The Git objects establish its line history.
type codeAnchorMap struct {
	repo  repository
	paths map[[2]string]map[string]gitPath
	lines map[[2]gitFileVersion]*viewLineMap
}

func newCodeAnchorMap(s store) *codeAnchorMap {
	repo := s.repo
	snapshot := s.snapshotRepository()
	if info, err := os.Stat(snapshot.alternateObjects); err == nil && info.IsDir() {
		repo = snapshot
	}
	return &codeAnchorMap{repo: repo, paths: make(map[[2]string]map[string]gitPath), lines: make(map[[2]gitFileVersion]*viewLineMap)}
}

func (m *codeAnchorMap) file(base, head, name string) (gitPath, bool) {
	key := [2]string{base, head}
	if !codeCommit(base) || !codeCommit(head) {
		return gitPath{}, false
	}
	paths, cached := m.paths[key]
	if !cached {
		paths = make(map[string]gitPath)
		if files, err := m.repo.diffPaths(key[:]); err == nil {
			for _, file := range files {
				paths[file.current] = file
			}
		}
		m.paths[key] = paths
	}
	file, ok := paths[name]
	return file, ok
}

func (m *codeAnchorMap) fileVersions(original, candidate codeAnchor) ([2]gitFileVersion, bool) {
	var versions [2]gitFileVersion
	before, ok := m.file(original.Base, original.Head, original.Path)
	if !ok {
		return versions, false
	}
	after, ok := m.file(candidate.Base, candidate.Head, candidate.Path)
	if !ok {
		return versions, false
	}
	oldCommit, newCommit := original.Head, candidate.Head
	oldPath, newPath := before.current, after.current
	oldFile, newFile := before.after, after.after
	if original.Side == "before" {
		oldCommit, newCommit = original.Base, candidate.Base
		if before.previous != "" {
			oldPath = before.previous
		}
		if after.previous != "" {
			newPath = after.previous
		}
		oldFile, newFile = before.before, after.before
	}
	if oldPath != newPath {
		file, found := m.file(oldCommit, newCommit, newPath)
		if !found || !strings.HasPrefix(file.change, "R") || file.previous != oldPath {
			return versions, false
		}
	}
	return [2]gitFileVersion{oldFile, newFile}, true
}

func (m *codeAnchorMap) lineMap(original, candidate codeAnchor) *viewLineMap {
	key, ok := m.fileVersions(original, candidate)
	if !ok {
		return nil
	}
	mapping, cached := m.lines[key]
	if !cached {
		oldFile, newFile := key[0], key[1]
		if lines, valid := readViewLineMap(m.repo, oldFile, newFile); valid &&
			strings.HasPrefix(oldFile.mode, "100") && strings.HasPrefix(newFile.mode, "100") {
			mapping = &lines
		}
		m.lines[key] = mapping
	}
	return mapping
}

func (m *codeAnchorMap) position(original, candidate codeAnchor) (int, bool) {
	mapping := m.lineMap(original, candidate)
	if mapping == nil || len(original.Lines) == 0 {
		return 0, false
	}
	start, unchanged := mapping.line(original.Start, original.Lines[0])
	if !unchanged {
		return 0, false
	}
	for i, text := range original.Lines[1:] {
		number, unchanged := mapping.line(original.Start+i+1, text)
		if !unchanged || number != start+i+1 {
			return 0, false
		}
	}
	return start, true
}
