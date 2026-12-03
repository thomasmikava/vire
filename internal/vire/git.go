package vire

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

type repository struct{ root, checkout, alternateObjects string }
type gitWorktree struct {
	path, branch, head, lockReason string
	detached, locked               bool
}

func openRepo(cwd string) (repository, error) {
	temp := repository{root: cwd}
	path, err := temp.git("rev-parse", "--show-toplevel")
	if err != nil {
		return repository{}, err
	}
	temp.checkout = trimLine(path)
	worktrees, err := temp.worktrees()
	if err != nil {
		return repository{}, err
	}
	if len(worktrees) > 0 {
		temp.root = worktrees[0].path
	}
	return temp, nil
}

func trimLine(s []byte) string { return strings.TrimSuffix(strings.TrimSuffix(string(s), "\n"), "\r") }

func (r repository) git(args ...string) ([]byte, error) { return r.gitAt(r.root, args...) }

func gitCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	return cmd
}

func (r repository) command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := gitCommand(ctx, dir, args...)
	if r.alternateObjects != "" {
		cmd.Env = append(cmd.Env, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+alternateObjectPath(r.alternateObjects))
	}
	return cmd
}

func (r repository) gitAt(dir string, args ...string) ([]byte, error) {
	cmd := r.command(context.Background(), dir, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func (r repository) resolve(ref string) (string, error) {
	value, err := r.git("rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	return trimLine(value), err
}

func (r repository) branch(ref string) (string, error) {
	if ref != "" {
		return strings.TrimPrefix(ref, "refs/heads/"), nil
	}
	value, err := r.gitAt(r.checkout, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return "", errors.New("use --branch when the checkout has no current branch")
	}
	return trimLine(value), nil
}

func (r repository) worktrees() ([]gitWorktree, error) {
	out, err := r.git("worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var result []gitWorktree
	for _, entry := range strings.Split(string(out), "\x00\x00") {
		fields := strings.Split(entry, "\x00")
		path, ok := strings.CutPrefix(fields[0], "worktree ")
		if !ok {
			continue
		}
		tree := gitWorktree{path: path}
		for _, field := range fields[1:] {
			if branch, ok := strings.CutPrefix(field, "branch refs/heads/"); ok {
				tree.branch = branch
			} else if head, ok := strings.CutPrefix(field, "HEAD "); ok {
				tree.head = head
			} else if reason, ok := strings.CutPrefix(field, "locked "); ok {
				tree.locked = true
				tree.lockReason = reason
			} else if field == "locked" {
				tree.locked = true
			} else if field == "detached" {
				tree.detached = true
			}
		}
		result = append(result, tree)
	}
	return result, nil
}

func (r repository) reviewCheckout(branch, head string) (repository, bool) {
	worktrees, err := r.worktrees()
	if err != nil {
		return repository{}, false
	}
	for _, tree := range worktrees {
		if tree.branch != "" && tree.branch == branch && (head == "" || tree.head == head) {
			return repository{root: tree.path, checkout: tree.path}, true
		}
	}
	return repository{}, false
}

func (r repository) commits(branch, base string, working bool) (Commits, error) {
	c := Commits{BaseRef: base}
	if c.BaseRef == "" {
		for _, candidate := range []string{"main", "master"} {
			if _, err := r.resolve(candidate); err == nil {
				c.BaseRef = candidate
				break
			}
		}
	}
	if c.BaseRef == "" {
		return c, errors.New("specify --base or set base in .vire/config.json")
	}
	var err error
	c.Base, err = r.resolve(c.BaseRef)
	if err != nil {
		return c, err
	}
	ref := branch
	if working {
		ref = "HEAD"
		r.root = r.checkout
	}
	c.Head, err = r.resolve(ref)
	if err != nil {
		return c, err
	}
	out, err := r.git("merge-base", c.Base, c.Head)
	c.MergeBase = trimLine(out)
	return c, err
}

type Hunk struct {
	ID          string `json:"id"`
	Fingerprint string `json:"fingerprint"`
	Path        string `json:"path"`
	OldPath     string `json:"oldPath,omitempty"`
	Patch       string `json:"patch"`
	UserVisible bool   `json:"userVisible"`
}

type gitPath struct {
	change, current, previous, fingerprint string
	before, after                          gitFileVersion
}

type gitFileVersion struct{ mode, object string }

var reviewDiffArgs = []string{"--literal-pathspecs", "-c", "core.quotePath=false", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--find-renames", "--diff-algorithm=myers"}

func (r repository) diffPaths(refs []string) ([]gitPath, error) {
	listArgs := append(slices.Clone(reviewDiffArgs), "--raw", "--no-abbrev", "-z")
	names, err := r.git(append(listArgs, refs...)...)
	if err != nil {
		return nil, err
	}
	var paths []gitPath
	fields := strings.Split(strings.TrimSuffix(string(names), "\x00"), "\x00")
	for i := 0; i < len(fields) && fields[i] != ""; {
		metadata := fields[i]
		record := strings.Fields(metadata)
		if len(record) != 5 || i+1 >= len(fields) {
			return nil, errors.New("incomplete Git file record")
		}
		path := gitPath{
			change: record[4], current: fields[i+1],
			before: gitFileVersion{strings.TrimPrefix(record[0], ":"), record[2]},
			after:  gitFileVersion{record[1], record[3]},
		}
		i += 2
		if strings.HasPrefix(path.change, "R") || strings.HasPrefix(path.change, "C") {
			if i >= len(fields) {
				return nil, errors.New("incomplete Git rename record")
			}
			path.previous, path.current = path.current, fields[i]
			i++
		}
		if len(refs) == 2 {
			// Git's raw record includes both modes, full object IDs, and the change type.
			path.fingerprint = digest([]byte(strings.Join([]string{metadata, path.previous, path.current}, "\x00")))
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func (r repository) diffPatch(refs []string, context string, paths ...string) ([]byte, error) {
	args := append(slices.Clone(reviewDiffArgs), "--patch", "--unified="+context, "--inter-hunk-context=0", "--submodule=short")
	args = append(args, refs...)
	return r.git(append(append(args, "--"), paths...)...)
}

func (r repository) untrackedPaths() ([]string, error) {
	out, err := r.git("ls-files", "--others", "--exclude-standard", "-z", "--", ".", ":(exclude).vire/reviews")
	if len(out) == 0 || err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), nil
}

func (r repository) openWorktreeFile(name string) (*os.File, fs.FileInfo, error) {
	root, err := os.OpenRoot(r.root)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	path := filepath.FromSlash(name)
	info, err := root.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, info, nil
	}
	file, err := root.Open(path)
	return file, info, err
}

func (r repository) readWorktreeFile(name string, limit int64) (fs.FileMode, []byte, error) {
	file, info, err := r.openWorktreeFile(name)
	if err != nil {
		return 0, nil, err
	}
	mode := info.Mode()
	if file == nil {
		return mode, nil, nil
	}
	defer file.Close()
	if limit > 0 && info.Size() > limit {
		return mode, nil, nil
	}
	var reader io.Reader = file
	if limit > 0 {
		reader = io.LimitReader(file, limit+1)
	}
	content, err := io.ReadAll(reader)
	return mode, content, err
}

func untrackedHunks(count map[string]int, name string, mode fs.FileMode, content []byte, patterns []string) []Hunk {
	path := gitPath{change: "A", current: name}
	if !mode.IsRegular() {
		return []Hunk{makeHunk(count, path, "Added "+mode.String(), patterns, true)}
	}
	hunks := []Hunk{makeHunk(count, path, "new file mode 100644\n", patterns, true)}
	if len(content) > 0 {
		patch := "@@ new file @@\n+" + strings.ReplaceAll(strings.TrimSuffix(string(content), "\n"), "\n", "\n+")
		hunks = append(hunks, makeHunk(count, path, patch, patterns, false))
	}
	return hunks
}

func (r repository) hunks(c Commits, patterns []string, working bool) ([]Hunk, error) {
	refs := []string{c.MergeBase, c.Head}
	if working {
		refs = refs[:1]
		r.root = r.checkout
	}
	paths, err := r.diffPaths(refs)
	if err != nil {
		return nil, err
	}
	out, err := r.diffPatch(refs, "0")
	if err != nil {
		return nil, err
	}
	blocks := fileHeader.Split(string(out), -1)[1:]
	var result []Hunk
	count := map[string]int{}
	for _, path := range paths {
		sections := 1
		if path.change == "T" {
			// Git represents a type change as separate deletion and addition patches.
			sections = 2
		}
		if len(blocks) < sections {
			return nil, errors.New("Git returned inconsistent name and patch data; retry the command")
		}
		for _, block := range blocks[:sections] {
			result = append(result, patchHunks(count, path, "diff --git "+block, patterns)...)
		}
		blocks = blocks[sections:]
	}
	if len(blocks) != 0 {
		return nil, errors.New("Git returned inconsistent name and patch data; retry the command")
	}
	if working {
		untracked, err := r.untrackedPaths()
		if err != nil {
			return nil, err
		}
		for _, name := range untracked {
			if !visiblePath(name, patterns) {
				continue
			}
			mode, content, err := r.readWorktreeFile(name, 0)
			if err != nil {
				return nil, err
			}
			result = append(result, untrackedHunks(count, name, mode, content, patterns)...)
		}
	}
	return result, nil
}

var fileHeader = regexp.MustCompile("(?m)^diff --git ")
var hunkHeader = regexp.MustCompile("(?m)^@@ ")

func patchHunks(count map[string]int, path gitPath, block string, patterns []string) []Hunk {
	var result []Hunk
	starts := hunkHeader.FindAllStringIndex(block, -1)
	headerEnd := len(block)
	if len(starts) > 0 {
		headerEnd = starts[0][0]
	}
	meta := block[:headerEnd]
	if len(starts) == 0 || path.previous != "" || path.change == "A" || path.change == "D" || path.change == "T" || strings.Contains(meta, "old mode ") {
		result = append(result, makeHunk(count, path, meta, patterns, true))
	}
	for next, span := range starts {
		end := len(block)
		if next+1 < len(starts) {
			end = starts[next+1][0]
		}
		result = append(result, makeHunk(count, path, block[span[0]:end], patterns, false))
	}
	return result
}

func makeHunk(occurrences map[string]int, path gitPath, patch string, patterns []string, meta bool) Hunk {
	var content strings.Builder
	content.WriteString(path.previous + "\x00" + path.current + "\x00")
	lines := strings.Split(patch, "\n")
	for _, line := range lines {
		if meta {
			if strings.Contains(line, " mode ") || strings.HasPrefix(line, "rename ") || strings.HasPrefix(line, "copy ") ||
				strings.HasPrefix(line, "Binary files ") || strings.HasPrefix(line, "Added ") ||
				(strings.Contains(patch, "Binary files ") && strings.HasPrefix(line, "index ")) {
				content.WriteString(strings.TrimSpace(line) + "\n")
			}
		} else if strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") {
			content.WriteString(strings.Map(func(r rune) rune {
				if unicode.IsSpace(r) {
					return -1
				}
				return r
			}, line) + "\n")
		}
	}
	if meta {
		content.WriteString(path.change[:1])
	}
	finger := digest([]byte(content.String()))
	occurrences[finger]++
	return Hunk{ID: fmt.Sprintf("%s.%d", finger[:24], occurrences[finger]), Fingerprint: finger, Path: path.current, OldPath: path.previous, Patch: patch, UserVisible: visiblePath(path.current, patterns) || visiblePath(path.previous, patterns)}
}

func visiblePath(name string, patterns []string) bool {
	if name == "" {
		return false
	}
	for _, pattern := range patterns {
		if globMatch(pattern, name) {
			return true
		}
	}
	return false
}

func globMatch(pattern, value string) bool {
	parts := strings.Split(pattern, "/")
	components := strings.Split(value, "/")
	var match func([]string, []string) bool
	match = func(p, v []string) bool {
		if len(p) == 0 {
			return len(v) == 0
		}
		if p[0] == "**" {
			return match(p[1:], v) || len(v) > 0 && match(p, v[1:])
		}
		if len(v) == 0 {
			return false
		}
		matched, _ := filepath.Match(p[0], v[0])
		return matched && match(p[1:], v[1:])
	}
	return match(parts, components)
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
