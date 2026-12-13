package vire

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type changedSource struct {
	Path        string `json:"path"`
	OldPath     string `json:"oldPath,omitempty"`
	Status      string `json:"status"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

type changedSources struct {
	Files   []changedSource `json:"files"`
	Working bool            `json:"working"`
	Saved   bool            `json:"saved,omitempty"`
}

type fileViewRequest struct {
	Path        string       `json:"path"`
	Fingerprint string       `json:"fingerprint"`
	Viewed      *bool        `json:"viewed"`
	Ranges      *[]lineRange `json:"ranges,omitempty"`
}

type folderViewRequest struct {
	Folder   string `json:"folder"`
	Base     string `json:"base"`
	Head     string `json:"head"`
	Card     string `json:"card,omitempty"`
	Revision int    `json:"revision,omitempty"`
	Viewed   *bool  `json:"viewed"`
}

var errFileComparisonChanged = errors.New("This file changed. Review its latest diff and mark it again.")
var errFolderComparisonChanged = errors.New("This folder's changes were updated. Check the latest file list and try again.")
var errFileViewsNeedSnapshot = errors.New("Save a working snapshot to mark files as viewed.")

// Commits and saved working snapshots are immutable. Older reviews of the
// checked-out base can still display live changes, which cannot be marked.
func sourceComparison(s store, review Review) (repository, []string) {
	base, head := review.Commits.MergeBase, review.Commits.Head
	if (!hexID(base, 40) && !hexID(base, 64)) || (!hexID(head, 40) && !hexID(head, 64)) {
		return repository{}, nil
	}
	refs := []string{base, head}
	if review.Working {
		return s.snapshotRepository(), refs
	}
	if base == head {
		if checkout, ok := s.repo.reviewCheckout(review.Branch, head); ok {
			return checkout, refs[:1]
		}
	}
	return s.repo, refs
}

func setFileViewed(s store, request fileViewRequest) error {
	return updateFileViews(s, *request.Viewed, request.Ranges, func(_ *Review, paths []gitPath) ([]gitPath, error) {
		index := slices.IndexFunc(paths, func(path gitPath) bool {
			return path.current == request.Path && path.fingerprint == request.Fingerprint
		})
		if index < 0 {
			return nil, errFileComparisonChanged
		}
		return paths[index : index+1], nil
	})
}

func setFolderViewed(s store, request folderViewRequest) error {
	return updateFileViews(s, *request.Viewed, nil, func(review *Review, paths []gitPath) ([]gitPath, error) {
		if review.Commits.MergeBase != request.Base || review.Commits.Head != request.Head {
			return nil, errFolderComparisonChanged
		}
		var sources map[string]bool
		if request.Card != "" {
			index := slices.IndexFunc(review.Cards, func(card Card) bool {
				return card.ID == request.Card && card.Revision == request.Revision && card.Change != "removed"
			})
			if index < 0 {
				return nil, errFolderComparisonChanged
			}
			sources = make(map[string]bool, len(review.Cards[index].Sources))
			for _, source := range review.Cards[index].Sources {
				sources[source] = true
			}
		}
		prefix := request.Folder + "/"
		matches := slices.DeleteFunc(paths, func(path gitPath) bool {
			return !strings.HasPrefix(path.current, prefix) || sources != nil && !sources[path.current]
		})
		if len(matches) == 0 {
			return nil, errFolderComparisonChanged
		}
		return matches, nil
	})
}

func updateFileViews(s store, viewed bool, ranges *[]lineRange, selectPaths func(*Review, []gitPath) ([]gitPath, error)) error {
	_, err := s.update(func(review *Review) error {
		repo, refs := sourceComparison(s, *review)
		if review.Round == 0 || len(refs) == 0 {
			return errFileComparisonChanged
		}
		if len(refs) == 1 {
			return errFileViewsNeedSnapshot
		}
		paths, err := repo.diffPaths(refs)
		if err != nil {
			return err
		}
		targets, err := selectPaths(review, paths)
		if err != nil {
			return err
		}
		if viewed && review.FileViews == nil {
			review.FileViews = make(map[string]string, len(targets))
		}
		for _, target := range targets {
			if ranges != nil {
				if err := updateFilePartView(review, repo, refs, target, *ranges, viewed); err != nil {
					return err
				}
				continue
			}
			delete(review.FilePartViews, target.current)
			if viewed {
				review.FileViews[target.current] = target.fingerprint
			} else {
				delete(review.FileViews, target.current)
			}
		}
		if viewed {
			review.StartedRound = review.Round
		}
		return nil
	})
	return err
}

func unviewedFiles(s store, review Review) (int, error) {
	repo, refs := sourceComparison(s, review)
	if len(refs) != 2 {
		return 0, nil
	}
	paths, err := repo.diffPaths(refs)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, path := range paths {
		if review.FileViews[path.current] != path.fingerprint {
			count++
		}
	}
	return count, nil
}

type sourceHunk struct {
	ID     string `json:"id"`
	Header string `json:"header,omitempty"`
}

type sourceDiff struct {
	Patch  string        `json:"patch"`
	Hunks  []sourceHunk  `json:"hunks"`
	Before string        `json:"before,omitempty"`
	After  string        `json:"after,omitempty"`
	Images *sourceImages `json:"images,omitempty"`
}

type sourceImages struct {
	Before bool `json:"before,omitempty"`
	After  bool `json:"after,omitempty"`
}

const (
	maxSyntaxSource = 128 << 10
	maxSourceImage  = 20 << 20
)

func syntaxSource(data []byte) string {
	if len(data) > maxSyntaxSource || bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return ""
	}
	return string(data)
}

func (r repository) syntaxBlob(commit, path string) string {
	return syntaxSource(r.sourceBlob(context.Background(), commit, path, maxSyntaxSource))
}

func (r repository) sourceBlob(ctx context.Context, commit, path string, limit int) []byte {
	object := commit + ":" + path
	size, err := r.command(ctx, r.root, "cat-file", "-s", object).Output()
	if err != nil {
		return nil
	}
	n, err := strconv.Atoi(trimLine(size))
	if err != nil || n > limit {
		return nil
	}
	data, err := r.command(ctx, r.root, "cat-file", "blob", object).Output()
	if err != nil || len(data) > limit {
		return nil
	}
	return data
}

func serveSourceDiff(w http.ResponseWriter, r *http.Request, s store) {
	w.Header().Set("Cache-Control", "no-store")
	review, err := s.read()
	if err != nil || review.Round == 0 {
		http.Error(w, "Review is unavailable", http.StatusNotFound)
		return
	}
	base, head := review.Commits.MergeBase, review.Commits.Head
	query := r.URL.Query()
	if query.Get("base") != base || query.Get("head") != head {
		http.Error(w, "The review commits have changed", http.StatusConflict)
		return
	}
	repo, refs := sourceComparison(s, review)
	if len(refs) == 0 {
		http.Error(w, "The review has no Git comparison", http.StatusNotFound)
		return
	}
	if query.Has("card") && !query.Has("file") {
		revision, err := strconv.Atoi(query.Get("revision"))
		card := sourceReviewCard(review, query.Get("card"), revision)
		if err != nil || card == nil {
			http.Error(w, errItemSourceChanged.Error(), http.StatusConflict)
			return
		}
		ranges, err := itemSourceRanges(repo, refs, *card)
		if err != nil {
			http.Error(w, "The linked changes are unavailable.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = encode(w, ranges)
		return
	}
	working := len(refs) == 1
	paths, err := repo.diffPaths(refs)
	if err != nil {
		http.Error(w, "The changed files are unavailable", http.StatusInternalServerError)
		return
	}
	var untracked []string
	if working {
		untracked, err = repo.untrackedPaths()
		if err != nil {
			http.Error(w, "The working-tree files are unavailable", http.StatusInternalServerError)
			return
		}
	}
	if !query.Has("file") {
		files := make([]changedSource, 0, len(paths)+len(untracked))
		seen := make(map[string]bool, len(paths))
		for _, path := range paths {
			seen[path.current] = true
			files = append(files, changedSource{Path: path.current, OldPath: path.previous, Status: path.change[:1], Fingerprint: path.fingerprint})
		}
		for _, path := range untracked {
			if !seen[path] {
				files = append(files, changedSource{Path: path, Status: "A"})
			}
		}
		if working {
			slices.SortFunc(files, func(a, b changedSource) int { return strings.Compare(a.Path, b.Path) })
		}
		w.Header().Set("Content-Type", "application/json")
		_ = encode(w, changedSources{Files: files, Working: working || review.Working, Saved: review.Working})
		return
	}
	file := query.Get("file")
	index := slices.IndexFunc(paths, func(path gitPath) bool { return path.current == file })
	if query.Has("context") {
		if index < 0 || !strings.Contains("MRC", paths[index].change[:1]) {
			http.Error(w, "The file has no sides to compare", http.StatusNotFound)
			return
		}
		serveDiffContext(w, r, repo, refs, paths[index])
		return
	}
	tracked := index >= 0
	var path gitPath
	if tracked {
		path = paths[index]
	} else if slices.Contains(untracked, file) {
		path = gitPath{change: "A", current: file}
	} else {
		http.Error(w, "The file is unavailable in this review", http.StatusNotFound)
		return
	}
	if query.Has("image") {
		serveSourceImage(w, r, repo, refs, path, query.Get("image"))
		return
	}
	var diff sourceDiff
	if tracked {
		diff, err = repo.sourceDiff(refs, path)
	} else {
		diff, err = repo.untrackedSourceDiff(file)
	}
	if err != nil {
		http.Error(w, "The file comparison is unavailable", http.StatusInternalServerError)
		return
	}
	images := sourceImages{Before: sourceImageType(sourceImagePath(path, "before")) != "",
		After: sourceImageType(sourceImagePath(path, "after")) != ""}
	if images.Before || images.After {
		diff.Images = &images
	}
	w.Header().Set("Content-Type", "application/json")
	_ = encode(w, diff)
}

func sourceImagePath(path gitPath, side string) string {
	switch side {
	case "before":
		if path.change == "A" {
			return ""
		}
		if path.previous != "" {
			return path.previous
		}
	case "after":
		if path.change == "D" {
			return ""
		}
	default:
		return ""
	}
	return path.current
}

func sourceImageType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".apng":
		return "image/png"
	case ".jpg", ".jpeg", ".jpe", ".jfif":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	case ".avif":
		return "image/avif"
	}
	return ""
}

func matchesSourceImage(data []byte, mediaType string) bool {
	switch mediaType {
	case "image/svg+xml":
		data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
		x := xml.NewDecoder(bytes.NewReader(data[:min(len(data), 64<<10)]))
		for {
			token, err := x.Token()
			if err != nil {
				return false
			}
			if root, ok := token.(xml.StartElement); ok {
				return root.Name.Space == "http://www.w3.org/2000/svg" && root.Name.Local == "svg"
			}
		}
	case "image/avif":
		return len(data) >= 16 && string(data[4:8]) == "ftyp" && (string(data[8:12]) == "avif" || string(data[8:12]) == "avis")
	default:
		return http.DetectContentType(data) == mediaType
	}
}

func serveSourceImage(w http.ResponseWriter, r *http.Request, repo repository, refs []string, path gitPath, side string) {
	name := sourceImagePath(path, side)
	mediaType := sourceImageType(name)
	if mediaType == "" {
		http.NotFound(w, r)
		return
	}
	var data []byte
	switch {
	case side == "before":
		data = repo.sourceBlob(r.Context(), refs[0], name, maxSourceImage)
	case len(refs) == 1:
		_, data, _ = repo.readWorktreeFile(name, maxSourceImage)
	default:
		data = repo.sourceBlob(r.Context(), refs[1], name, maxSourceImage)
	}
	if len(data) > maxSourceImage || !matchesSourceImage(data, mediaType) {
		http.NotFound(w, r)
		return
	}
	// SVG is displayed as an image. Apply a sandbox to direct navigation too.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

type diffContext struct {
	Lines []string `json:"lines"`
	More  bool     `json:"more"`
}

func serveDiffContext(w http.ResponseWriter, r *http.Request, repo repository, refs []string, path gitPath) {
	q := r.URL.Query()
	oldStart, oldErr := strconv.Atoi(q.Get("before"))
	newStart, newErr := strconv.Atoi(q.Get("after"))
	count, countErr := strconv.Atoi(q.Get("count"))
	if oldErr != nil || newErr != nil || countErr != nil || oldStart < 1 || newStart < 1 || count < 1 || count > 50 {
		http.Error(w, "Choose a valid line range", http.StatusBadRequest)
		return
	}
	previous := path.previous
	if previous == "" {
		previous = path.current
	}
	ctx := r.Context()
	before, err := repo.blobContext(ctx, refs[0], previous, oldStart, count)
	if err != nil {
		http.Error(w, "The before lines are unavailable", http.StatusConflict)
		return
	}
	var after diffContext
	if len(refs) == 1 {
		file, _, openErr := repo.openWorktreeFile(path.current)
		err = openErr
		if file != nil {
			defer file.Close()
			after, err = readDiffContext(file, newStart, count)
		} else if err == nil {
			err = errors.New("not a regular working file")
		}
	} else {
		after, err = repo.blobContext(ctx, refs[1], path.current, newStart, count)
	}
	if err != nil || !slices.Equal(before.Lines, after.Lines) {
		http.Error(w, "The unchanged lines are unavailable", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = encode(w, diffContext{Lines: after.Lines, More: before.More && after.More})
}

func (r repository) blobContext(ctx context.Context, commit, path string, start, count int) (diffContext, error) {
	cmd := r.command(ctx, r.root, "cat-file", "blob", commit+":"+path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return diffContext{}, err
	}
	if err := cmd.Start(); err != nil {
		stdout.Close()
		return diffContext{}, err
	}
	result, readErr := readDiffContext(stdout, start, count)
	stdout.Close()
	waitErr := cmd.Wait()
	if readErr == nil && !result.More {
		readErr = waitErr
	}
	return result, readErr
}

func readDiffContext(input io.Reader, start, count int) (diffContext, error) {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	lines := make([]string, 0, count)
	for line := 1; scanner.Scan(); line++ {
		if line < start {
			continue
		}
		if len(lines) == count {
			return diffContext{Lines: lines, More: true}, nil
		}
		if !utf8.Valid(scanner.Bytes()) || bytes.IndexByte(scanner.Bytes(), 0) >= 0 {
			return diffContext{}, errors.New("non-text source line")
		}
		lines = append(lines, scanner.Text())
	}
	return diffContext{Lines: lines}, scanner.Err()
}

func (r repository) untrackedSourceDiff(path string) (sourceDiff, error) {
	mode, content, err := r.readWorktreeFile(path, 0)
	if err != nil {
		return sourceDiff{}, err
	}
	hunks := untrackedHunks(make(map[string]int), path, mode, content, nil)
	diff := sourceDiff{Hunks: []sourceHunk{{ID: hunks[0].ID}}}
	if len(hunks) == 1 {
		return diff, nil
	}
	if strings.ContainsRune(string(content), 0) {
		diff.Patch = "Binary files differ\n"
		return diff, nil
	}
	_, body, _ := strings.Cut(hunks[1].Patch, "\n")
	header := fmt.Sprintf("@@ -0,0 +1,%d @@", strings.Count(body, "\n")+1)
	diff.Patch = header + "\n" + body + "\n"
	if content[len(content)-1] != '\n' {
		diff.Patch += "\\ No newline at end of file\n"
	}
	diff.Hunks = append(diff.Hunks, sourceHunk{ID: hunks[1].ID, Header: header})
	diff.After = syntaxSource(content)
	return diff, nil
}

func (r repository) sourceDiff(refs []string, path gitPath) (sourceDiff, error) {
	paths := []string{path.current}
	if path.previous != "" {
		paths = append(paths, path.previous)
	}
	patch, err := r.diffPatch(refs, "3", paths...)
	if err != nil {
		return sourceDiff{}, err
	}
	// Card hunk IDs are computed from Git's zero-context patch, even when
	// the viewer combines nearby changes in a block with context lines.
	plain, err := r.diffPatch(refs, "0", paths...)
	if err != nil {
		return sourceDiff{}, err
	}
	diff := sourceDiff{Patch: string(patch)}
	count := make(map[string]int)
	for _, block := range fileHeader.Split(string(plain), -1)[1:] {
		for _, h := range patchHunks(count, path, "diff --git "+block, nil) {
			var header string
			if strings.HasPrefix(h.Patch, "@@ ") {
				header, _, _ = strings.Cut(h.Patch, "\n")
			}
			diff.Hunks = append(diff.Hunks, sourceHunk{ID: h.ID, Header: header})
		}
	}
	// Start highlighting at the beginning of each side when full text fits,
	// so a hunk can inherit syntax state from lines outside the displayed patch.
	if hunkHeader.Match(patch) {
		if path.change != "A" {
			previous := path.previous
			if previous == "" {
				previous = path.current
			}
			diff.Before = r.syntaxBlob(refs[0], previous)
		}
		if path.change != "D" {
			if len(refs) == 1 {
				_, data, err := r.readWorktreeFile(path.current, maxSyntaxSource)
				if err == nil {
					diff.After = syntaxSource(data)
				}
			} else {
				diff.After = r.syntaxBlob(refs[1], path.current)
			}
		}
	}
	return diff, nil
}
