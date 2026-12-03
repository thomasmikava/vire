package vire

import (
	"fmt"
	"net/http"
	"slices"
	"time"
)

type codeDraftView struct {
	codeDraft
	Position *codeAnchor `json:"position,omitempty"`
	Remote   *codeAnchor `json:"remote,omitempty"`
	Blocked  string      `json:"blocked,omitempty"`
	Sending  bool        `json:"sending,omitempty"`
}

type codeThreadView struct {
	codeThread
	Position *codeAnchor `json:"position,omitempty"`
}

type codeThreadsView struct {
	Drafts      []codeDraftView  `json:"drafts"`
	Local       []codeThreadView `json:"local"`
	Remote      *codeSnapshot    `json:"remote,omitempty"`
	CheckedAt   time.Time        `json:"checkedAt,omitzero"`
	PRViews     map[string]bool  `json:"prViews,omitempty"`
	Targets     []codeTarget     `json:"targets,omitempty"`
	Accounts    []codeAccount    `json:"accounts,omitempty"`
	AccountHost string           `json:"accountHost,omitempty"`
	Receipts    []codeReceipt    `json:"receipts,omitempty"`
	Notice      string           `json:"notice,omitempty"`
	Busy        string           `json:"busy,omitempty"`
	Preview     string           `json:"preview,omitempty"`
	Updated     bool             `json:"updated,omitempty"`
	PRUpdated   bool             `json:"prUpdated,omitempty"`
}

func (s store) codeThreadsView(r Review, state codeThreads) codeThreadsView {
	view := codeThreadsView{Notice: state.Notice, Targets: state.Targets, Accounts: state.Accounts,
		Receipts: state.Receipts, AccountHost: state.AccountHost, CheckedAt: state.CheckedAt, PRViews: state.PRViews, Drafts: []codeDraftView{}, Local: []codeThreadView{}}
	if state.Job != nil {
		view.Busy = state.Job.Action
	}
	if state.Remote != nil {
		remote := *state.Remote
		remote.Files = slices.Clone(remote.Files)
		for i := range remote.Files {
			remote.Files[i].Patch = ""
		}
		view.Remote = &remote
		view.Updated = remote.Base != r.Commits.MergeBase || remote.Head != r.Commits.Head
		view.PRUpdated = view.Updated && state.PRUpdated
		if !state.RefreshNeeded {
			view.Preview = state.previewID()
		}
	}
	repo, refs := sourceComparison(s, r)
	var paths []gitPath
	loadedPaths := false
	patches := map[string]string{}
	history := newCodeAnchorMap(s)
	position := func(a codeAnchor) *codeAnchor {
		if len(refs) != 2 || len(a.Lines) == 0 {
			return nil
		}
		if a.Base == refs[0] && a.Head == refs[1] {
			return &a
		}
		if !loadedPaths {
			paths, _ = repo.diffPaths(refs)
			loadedPaths = true
		}
		var files []codeRemoteFile
		for _, file := range paths {
			if !a.matchesFile(file.current, file.previous, refs[0], refs[1], history) {
				continue
			}
			patch, cached := patches[file.current]
			if !cached {
				patch, _ = s.localCodePatch(r, file.current)
				patches[file.current] = patch
			}
			if patch != "" {
				files = append(files, codeRemoteFile{file.current, file.previous, patch})
			}
		}
		if moved, ok := a.move(files, refs[0], refs[1], history); ok {
			return &moved
		}
		return nil
	}
	for _, local := range state.Local {
		view.Local = append(view.Local, codeThreadView{local, position(local.Anchor)})
	}
	for _, draft := range state.Drafts {
		write, problem := state.draftWrite(draft, history)
		var remote *codeAnchor
		if problem == "" {
			remote = &write.Anchor
		}
		view.Drafts = append(view.Drafts, codeDraftView{draft, position(draft.Anchor), remote, problem, state.sending(draft.ID)})
	}
	return view
}

func (h reviewHub) serveCodeThreads(w http.ResponseWriter, r *http.Request, s store, path string) {
	now := time.Now().UTC()
	if r.Method == http.MethodPost {
		var action codeAction
		if err := decode(r.Body, &action); err != nil {
			http.Error(w, "Send a code review action.", http.StatusBadRequest)
			return
		}
		if action.Action == "send" || action.Action == "resolve" || action.Action == "reopen" {
			presence, err := h.reviewAgentPresence(s)
			if err != nil || !presence.Listening && presence.Answering == "" && (presence.Wake == "" || presence.Wake == "failed") {
				http.Error(w, "Connect an agent, then confirm the review again.", http.StatusConflict)
				return
			}
		}
		if err := h.applyCodeAction(s, action, now); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	review, err := s.read()
	if err != nil || review.Round == 0 {
		http.Error(w, "This review is gone.", http.StatusNotFound)
		return
	}
	state, version, err := s.codeThreadsVersion()
	if err != nil {
		http.Error(w, "Vire could not load code comments.", http.StatusInternalServerError)
		return
	}
	if state.Job != nil && !now.Before(state.Job.Expires) {
		err = s.updateCodeThreads(func(_ Review, current *codeThreads) error {
			current.expireWrite(now)
			return nil
		})
		if err == nil {
			state, version, err = s.codeThreadsVersion()
		}
		if err != nil {
			http.Error(w, "Vire could not update the delivery state.", http.StatusInternalServerError)
			return
		}
	}
	if path == "code-threads" && len(state.PendingAccounts) > 0 && h.savePendingCodeAccounts(s) == nil {
		state, version, err = s.codeThreadsVersion()
		if err != nil {
			http.Error(w, "Vire could not reload code comments.", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if path == "code-pr-diff" {
		query := r.URL.Query()
		if !state.matchesPR(codeSelection{Head: query.Get("head"), Base: query.Get("base"), Target: query.Get("target")}) {
			http.Error(w, "Open the latest PR comparison.", http.StatusConflict)
			return
		}
		file := r.URL.Query().Get("path")
		for _, change := range state.Remote.Files {
			if change.Path == file {
				_ = encode(w, s.codePRFileView(review, state, change))
				return
			}
		}
		http.NotFound(w, r)
		return
	}
	tag := fmt.Sprintf(`"%s"`, digest([]byte(version+":"+review.Commits.MergeBase+":"+review.Commits.Head)))
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_ = encode(w, s.codeThreadsView(review, state))
}

type codePRFileView struct {
	codeRemoteFile
	Viewed     []lineRange `json:"viewed,omitempty"`
	New        []lineRange `json:"new,omitempty"`
	FileViewed bool        `json:"fileViewed,omitempty"`
}

type codeLineContext struct {
	line   string
	before codePatchLine
	after  codePatchLine
}

func (s store) codePRFileView(review Review, state codeThreads, file codeRemoteFile) codePRFileView {
	remote := state.Remote
	view := codePRFileView{codeRemoteFile: file}
	override, marked := state.PRViews[file.Path]
	carried, hasCarried := state.PRViewedRanges[file.Path]
	changedLines := 0
	repo, refs := sourceComparison(s, review)
	var previous *gitPath
	var priorPatch string
	if len(refs) == 2 {
		paths, _ := repo.diffPaths(refs)
		for _, path := range paths {
			if path.current == file.Path || path.current == file.OldPath ||
				path.previous != "" && path.previous == file.OldPath {
				if previous != nil {
					previous = nil
					break
				}
				previous = &path
			}
		}
		if previous != nil {
			priorPatch, _ = s.localCodePatch(review, previous.current)
		}
	}
	var viewed []lineRange
	whole := false
	if previous != nil {
		whole = review.FileViews[previous.current] == previous.fingerprint
		part := review.FilePartViews[previous.current]
		if part.Fingerprint == previous.fingerprint {
			viewed = mergedLineRanges(part.Ranges)
		}
	}
	same := remote.Base == review.Commits.MergeBase && remote.Head == review.Commits.Head
	for _, side := range []string{"before", "after"} {
		old, latest := codePatchLines(priorPatch, side), codePatchLines(file.Patch, side)
		oldIndex := indexCodeLines(old)
		newIndex := indexCodeLines(latest)
		for number, line := range latest {
			if !line.changed {
				continue
			}
			changedLines++
			prior, ok := old[number]
			matched := same && ok && prior.changed && prior.text == line.text
			oldNumber := number
			if !matched {
				key := codeLineContext{line.text, latest[number-1], latest[number+1]}
				if location, unique := oldIndex[key]; unique && location > 0 && newIndex[key] == number {
					oldNumber, matched = location, true
				}
			}
			if !matched {
				view.New = append(view.New, lineRange{Side: side, Start: number, End: number})
			}
			if override || !marked && (viewContainsLine(carried, side, number) ||
				!hasCarried && matched && (whole || viewContainsLine(viewed, side, oldNumber))) {
				view.Viewed = append(view.Viewed, lineRange{Side: side, Start: number, End: number})
			}
		}
	}
	view.FileViewed = override || !marked && changedLines > 0 && len(view.Viewed) == changedLines
	view.Viewed = mergedLineRanges(view.Viewed)
	view.New = mergedLineRanges(view.New)
	return view
}

func (s *codeThreads) carryPRViews(snapshot *codeSnapshot, history *codeAnchorMap) {
	if len(s.PRViews) == 0 && len(s.PRViewedRanges) == 0 {
		return
	}
	previous := make(map[string]codeRemoteFile)
	for _, file := range s.Remote.Files {
		previous[file.Path] = file
	}
	views := make(map[string]bool)
	ranges := make(map[string][]lineRange)
	for _, file := range snapshot.Files {
		old, found := previous[file.Path]
		if !found && history != nil {
			for _, candidate := range previous {
				a := codeAnchor{Path: candidate.Path, Base: s.Remote.Base, Head: s.Remote.Head, lineRange: lineRange{Side: "after"}}
				if a.matchesFile(file.Path, "", snapshot.Base, snapshot.Head, history) {
					if found {
						found = false
						break
					}
					old, found = candidate, true
				}
			}
		}
		if !found {
			continue
		}
		whole, marked := s.PRViews[old.Path]
		part, partial := s.PRViewedRanges[old.Path]
		if !marked && !partial {
			continue
		}
		switch {
		case marked && (!whole || old.Patch == file.Patch && file.Patch != ""):
			views[file.Path] = whole
		case old.Patch == file.Patch:
			ranges[file.Path] = part
		case history == nil:
			ranges[file.Path] = nil
		default:
			ranges[file.Path] = carryPRViewedLines(s.Remote, snapshot, old, file, history, whole, part)
		}
	}
	s.PRViews, s.PRViewedRanges = views, ranges
}

func carryPRViewedLines(previous, snapshot *codeSnapshot, old, file codeRemoteFile, history *codeAnchorMap, whole bool, part []lineRange) []lineRange {
	var ranges []lineRange
	for _, side := range []string{"before", "after"} {
		from := codeAnchor{Path: old.Path, Base: previous.Base, Head: previous.Head, lineRange: lineRange{Side: side}}
		to := codeAnchor{Path: file.Path, Base: snapshot.Base, Head: snapshot.Head, lineRange: lineRange{Side: side}}
		mapping := history.lineMap(from, to)
		if mapping == nil {
			continue
		}
		latest := codePatchLines(file.Patch, side)
		for number, line := range codePatchLines(old.Patch, side) {
			if !line.changed || !whole && !viewContainsLine(part, side, number) {
				continue
			}
			if moved, unchanged := mapping.line(number, line.text); unchanged && latest[moved] == line {
				ranges = append(ranges, lineRange{Side: side, Start: moved, End: moved})
			}
		}
	}
	return mergedLineRanges(ranges)
}

func indexCodeLines(lines map[int]codePatchLine) map[codeLineContext]int {
	index := make(map[codeLineContext]int)
	for n, line := range lines {
		if !line.changed {
			continue
		}
		key := codeLineContext{line.text, lines[n-1], lines[n+1]}
		if _, found := index[key]; found {
			index[key] = 0
		} else {
			index[key] = n
		}
	}
	return index
}
