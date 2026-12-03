package vire

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxCodeSelection = 100

type codeAnchor struct {
	Path string `json:"path"`
	lineRange
	Base     string   `json:"base"`
	Head     string   `json:"head"`
	Lines    []string `json:"lines"`
	Leading  *string  `json:"leading,omitempty"`
	Trailing *string  `json:"trailing,omitempty"`
}

type codeMessage struct {
	ID       string `json:"id"`
	Body     string `json:"body"`
	Author   string `json:"author,omitempty"`
	URL      string `json:"url,omitempty"`
	Question bool   `json:"question,omitempty"`
	Answer   string `json:"answer,omitempty"`
}

type codeThread struct {
	ID       string        `json:"id"`
	Anchor   codeAnchor    `json:"anchor"`
	Messages []codeMessage `json:"messages"`
	Resolved bool          `json:"resolved,omitempty"`
	Outdated bool          `json:"outdated,omitempty"`
	URL      string        `json:"url,omitempty"`
}

type codeDraft struct {
	Excluded  bool         `json:"excluded,omitempty"`
	ID        string       `json:"id"`
	Body      string       `json:"body"`
	Anchor    codeAnchor   `json:"anchor"`
	Thread    string       `json:"thread,omitempty"`
	Target    string       `json:"target,omitempty"`
	Problem   string       `json:"problem,omitempty"`
	Uncertain *codeAttempt `json:"uncertain,omitempty"`
}

type codeReceipt struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId,omitempty"`
	URL        string `json:"url,omitempty"`
}

type codeAccountPreference struct {
	Account  codeAccount `json:"account"`
	Explicit bool        `json:"explicit,omitempty"`
}

type codeThreads struct {
	Local           []codeThread                     `json:"local,omitempty"`
	Drafts          []codeDraft                      `json:"drafts,omitempty"`
	Creations       map[string]string                `json:"creations,omitempty"`
	Remote          *codeSnapshot                    `json:"remote,omitempty"`
	CheckedAt       time.Time                        `json:"checkedAt,omitzero"`
	PRViews         map[string]bool                  `json:"prViews,omitempty"`
	PRViewedRanges  map[string][]lineRange           `json:"prViewedRanges,omitempty"`
	Targets         []codeTarget                     `json:"targets,omitempty"`
	Accounts        []codeAccount                    `json:"accounts,omitempty"`
	PendingAccounts map[string]codeAccountPreference `json:"pendingAccounts,omitempty"`
	AccountHost     string                           `json:"accountHost,omitempty"`
	Job             *codeJob                         `json:"job,omitempty"`
	Receipts        []codeReceipt                    `json:"receipts,omitempty"`
	Notice          string                           `json:"notice,omitempty"`
	PRUpdated       bool                             `json:"prUpdated,omitempty"`
	RefreshNeeded   bool                             `json:"refreshNeeded,omitempty"`
}

func (s *codeThreads) saveRemote(snapshot *codeSnapshot, history *codeAnchorMap) {
	target := snapshot.Target
	if s.Remote != nil {
		target = s.Remote.Target
	}
	for i := range s.Drafts {
		if s.Drafts[i].Target == "" {
			s.Drafts[i].Target = target.URL
		}
	}
	if s.Remote == nil || s.Remote.Target != snapshot.Target {
		s.PRUpdated, s.PRViews, s.PRViewedRanges = false, nil, nil
	} else {
		for i := range snapshot.Threads {
			thread := &snapshot.Threads[i]
			if thread.Outdated {
				if previous := s.remoteThread(thread.ID); previous != nil {
					thread.Anchor.keepOriginal(previous.Anchor)
				}
			}
		}
		if s.Remote.Base != snapshot.Base || s.Remote.Head != snapshot.Head {
			s.PRUpdated = true
			s.carryPRViews(snapshot, history)
		}
	}
	s.Remote, s.CheckedAt = snapshot, time.Now().UTC()
}

func (s store) codeThreadsPath() string { return filepath.Join(s.dir, "code-threads.json") }

func (s store) readCodeThreads() (codeThreads, error) {
	state, _, err := s.codeThreadsVersion()
	return state, err
}

func (s store) codeThreadsVersion() (codeThreads, string, error) {
	var state codeThreads
	f, err := os.Open(s.codeThreadsPath())
	if errors.Is(err, os.ErrNotExist) {
		return state, "", nil
	}
	if err != nil {
		return state, "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return state, "", err
	}
	err = decode(f, &state)
	return state, fmt.Sprint(info.ModTime().UnixNano(), ":", info.Size()), err
}

func (s store) updateCodeThreads(edit func(Review, *codeThreads) error) error {
	lock, err := s.lock("write")
	if err != nil {
		return err
	}
	defer lock.Close()
	review, err := s.read()
	if err != nil {
		return err
	}
	if review.Round == 0 {
		return errors.New("This review is gone.")
	}
	state, err := s.readCodeThreads()
	if err != nil {
		return err
	}
	if err := edit(review, &state); err != nil {
		return err
	}
	return writeJSON(s.codeThreadsPath(), state)
}

type codeSelection struct {
	Path string `json:"path"`
	lineRange
	Base   string `json:"base"`
	Head   string `json:"head"`
	Remote bool   `json:"remote,omitempty"`
	Target string `json:"target,omitempty"`
}

type codePatchLine struct {
	text    string
	changed bool
}

func codePatchLines(patch, side string) map[int]codePatchLine {
	lines := map[int]codePatchLine{}
	var before, after, beforeLeft, afterLeft int
	for line := range strings.SplitSeq(patch, "\n") {
		if m := lineLookupHeader.FindStringSubmatch(line); m != nil {
			before, _ = strconv.Atoi(m[1])
			after, _ = strconv.Atoi(m[4])
			beforeLeft, afterLeft = 1, 1
			if m[2] != "" {
				beforeLeft, _ = strconv.Atoi(m[3])
			}
			if m[5] != "" {
				afterLeft, _ = strconv.Atoi(m[6])
			}
			continue
		}
		if line == "" || beforeLeft+afterLeft == 0 {
			continue
		}
		mark := line[0]
		text := strings.TrimSuffix(line[1:], "\r")
		if beforeLeft > 0 && (mark == ' ' || mark == '-') {
			if side == "before" {
				lines[before] = codePatchLine{text, mark == '-'}
			}
			before++
			beforeLeft--
		}
		if afterLeft > 0 && (mark == ' ' || mark == '+') {
			if side == "after" {
				lines[after] = codePatchLine{text, mark == '+'}
			}
			after++
			afterLeft--
		}
	}
	return lines
}

func readCodeAnchor(selection codeSelection, patch string) (codeAnchor, error) {
	anchor := codeAnchor{Path: selection.Path, lineRange: selection.lineRange, Base: selection.Base, Head: selection.Head}
	lines := codePatchLines(patch, selection.Side)
	for number := selection.Start; number <= selection.End; number++ {
		line, ok := lines[number]
		if !ok {
			return codeAnchor{}, errors.New("Select a continuous range inside the diff.")
		}
		anchor.Lines = append(anchor.Lines, line.text)
	}
	if line, ok := lines[selection.Start-1]; ok {
		anchor.Leading = &line.text
	}
	if line, ok := lines[selection.End+1]; ok {
		anchor.Trailing = &line.text
	}
	if len(strings.Join(anchor.Lines, "\n")) > 16<<10 {
		return codeAnchor{}, errors.New("Select less code for this thread.")
	}
	return anchor, nil
}

func (a codeAnchor) matches(lines map[int]codePatchLine, start int) bool {
	for i, text := range a.Lines {
		if line, ok := lines[start+i]; !ok || line.text != text {
			return false
		}
	}
	return len(a.Lines) != 0
}

func (a *codeAnchor) keepOriginal(previous codeAnchor) {
	if codeCommit(a.Base) && a.Base != previous.Base || codeCommit(a.Head) && a.Head != previous.Head {
		return
	}
	// Sparse refreshes may return only the current path or part of the range.
	if len(a.Lines) == 0 && (a.Path == previous.Path || a.Start == 0 && a.End == 0) &&
		(a.Side == "" || a.Side == previous.Side) && (a.Start == 0 || a.Start == previous.Start) &&
		(a.End == 0 || a.End == previous.End) {
		*a = previous
		return
	}
	if a.Path != previous.Path || a.lineRange != previous.lineRange ||
		len(a.Lines) != 0 && !slices.Equal(a.Lines, previous.Lines) {
		return
	}
	if !codeCommit(a.Base) {
		a.Base = previous.Base
	}
	if !codeCommit(a.Head) {
		a.Head = previous.Head
	}
	if len(a.Lines) == 0 {
		a.Lines = previous.Lines
	}
}

func (a codeAnchor) matchesFile(path, oldPath, base, head string, history *codeAnchorMap) bool {
	if a.Path == path || a.Path == oldPath {
		return true
	}
	if history == nil {
		return false
	}
	candidate := a
	candidate.Path, candidate.Base, candidate.Head = path, base, head
	_, matches := history.fileVersions(a, candidate)
	return matches
}

func (a codeAnchor) move(files []codeRemoteFile, base, head string, history *codeAnchorMap) (codeAnchor, bool) {
	var moved codeAnchor
	found := false
	for _, file := range files {
		if !a.matchesFile(file.Path, file.OldPath, base, head, history) {
			continue
		}
		if a.Base == base && a.Head == head && file.Path == a.Path &&
			a.matches(codePatchLines(file.Patch, a.Side), a.Start) {
			return a, true
		}
		if history == nil {
			continue
		}
		candidate := a
		candidate.Path, candidate.Base, candidate.Head = file.Path, base, head
		start, ok := history.position(a, candidate)
		if !ok || !a.matches(codePatchLines(file.Patch, a.Side), start) {
			continue
		}
		if found {
			return codeAnchor{}, false
		}
		candidate.Start, candidate.End = start, start+len(a.Lines)-1
		moved, found = candidate, true
	}
	return moved, found
}

func (s store) localCodePatch(r Review, path string) (string, error) {
	repo, refs := sourceComparison(s, r)
	if len(refs) != 2 {
		return "", errors.New("Save a snapshot before commenting on this diff.")
	}
	files, err := repo.diffPaths(refs)
	if err != nil {
		return "", err
	}
	index := slices.IndexFunc(files, func(f gitPath) bool { return f.current == path })
	if index < 0 {
		return "", errors.New("This file is outside the saved diff.")
	}
	paths := []string{path}
	if previous := files[index].previous; previous != "" {
		paths = append(paths, previous)
	}
	patch, err := repo.diffPatch(refs, "3", paths...)
	if err != nil {
		return "", err
	}
	if len(fileHeader.FindAllIndex(patch, 3)) > 1 && files[index].change != "T" {
		return "", errors.New("Select a line in a diff with one file path.")
	}
	return string(patch), nil
}

func (s *codeThreads) matchesPR(selection codeSelection) bool {
	return s.Remote != nil && selection.Base == s.Remote.Base && selection.Head == s.Remote.Head && selection.Target == s.Remote.Target.URL
}

func (s store) selectCode(r Review, state *codeThreads, selection codeSelection) (codeAnchor, error) {
	if !safeRelative(selection.Path) || selection.Start < 1 || selection.End < selection.Start ||
		selection.End > 1<<30 || selection.End-selection.Start >= maxCodeSelection || !slices.Contains([]string{"before", "after"}, selection.Side) {
		return codeAnchor{}, errors.New("Choose up to 100 lines on one side of the diff.")
	}
	var patch string
	if selection.Remote {
		remote := state.Remote
		if !state.matchesPR(selection) {
			return codeAnchor{}, errors.New("The PR changed. Open the latest comparison.")
		}
		index := slices.IndexFunc(remote.Files, func(f codeRemoteFile) bool { return f.Path == selection.Path })
		if index >= 0 {
			patch = remote.Files[index].Patch
		}
	} else {
		if selection.Base != r.Commits.MergeBase || selection.Head != r.Commits.Head {
			return codeAnchor{}, errors.New("The saved diff changed. Select the lines again.")
		}
		var err error
		patch, err = s.localCodePatch(r, selection.Path)
		if err != nil {
			return codeAnchor{}, err
		}
	}
	return readCodeAnchor(selection, patch)
}

type codeAction struct {
	Action       string        `json:"action"`
	CreationID   string        `json:"creationId,omitempty"`
	ID           string        `json:"id,omitempty"`
	Body         string        `json:"body,omitempty"`
	ExpectedBody *string       `json:"expectedBody,omitempty"`
	Thread       string        `json:"thread,omitempty"`
	Selection    codeSelection `json:"selection,omitempty"`
	URL          string        `json:"url,omitempty"`
	Account      *codeAccount  `json:"account,omitempty"`
	Remember     bool          `json:"remember,omitempty"`
	Preview      string        `json:"preview,omitempty"`
	Drafts       []string      `json:"drafts,omitempty"`
	Included     *bool         `json:"included,omitempty"`
	Viewed       *bool         `json:"viewed,omitempty"`
	author       string
}

func saveAgentCodeNote(s store, in io.Reader, out io.Writer) error {
	var note struct {
		Body      string        `json:"body"`
		Selection codeSelection `json:"selection"`
	}
	if err := decode(io.LimitReader(in, 64<<10), &note); err != nil {
		return fmt.Errorf("code note JSON: %w", err)
	}
	if note.Selection.Remote || note.Selection.Target != "" || !codeCommit(note.Selection.Base) || !codeCommit(note.Selection.Head) {
		return errors.New("Choose a line in the saved Vire comparison and include its base and head commits.")
	}
	note.Body = strings.TrimSpace(note.Body)
	// Reuse the same creation ID when an agent retries an identical note.
	data, _ := json.Marshal(note)
	action := codeAction{Action: "local", Body: note.Body, Selection: note.Selection,
		CreationID: digest(data)[:36], author: "AI reviewer"}
	if err := (reviewHub{}).applyCodeAction(s, action, time.Now()); err != nil {
		return err
	}
	return encode(out, map[string]string{"status": "saved"})
}

func (h reviewHub) applyCodeAction(s store, a codeAction, now time.Time) error {
	return s.updateCodeThreads(func(r Review, state *codeThreads) error {
		state.expireWrite(now)
		i := slices.IndexFunc(state.Drafts, func(d codeDraft) bool { return d.ID == a.ID && a.ID != "" })
		threadIndex := slices.IndexFunc(state.Local, func(t codeThread) bool { return t.ID == a.Thread && a.Thread != "" })
		body := strings.TrimSpace(a.Body)
		if len(body) > answerLimit || !utf8.ValidString(body) {
			return fmt.Errorf("Use up to %d bytes for a comment.", answerLimit)
		}
		if i >= 0 && a.Action != "reconcile" && (state.Drafts[i].Uncertain != nil || state.sending(a.ID)) {
			return errors.New("Check delivery before changing this draft.")
		}
		switch a.Action {
		case "draft", "local", "question":
			if a.CreationID != "" {
				if !validFeedbackToken(a.CreationID) {
					return errors.New("Use a valid comment creation ID.")
				}
				data, _ := json.Marshal([]any{a.Action, body, a.Thread, a.Selection})
				fingerprint := digest(data)
				if previous, found := state.Creations[a.CreationID]; found {
					if previous != fingerprint {
						return errors.New("This creation ID belongs to a different comment.")
					}
					return nil
				}
				if state.Creations == nil {
					state.Creations = make(map[string]string)
				}
				state.Creations[a.CreationID] = fingerprint
			}
			if body == "" {
				return errors.New("Write a comment first.")
			}
			var anchor codeAnchor
			if a.Thread != "" {
				if threadIndex >= 0 && a.Action != "draft" {
					anchor = state.Local[threadIndex].Anchor
				} else if t := state.remoteThread(a.Thread); t != nil && a.Action == "draft" {
					if a.Selection.Target != state.Remote.Target.URL {
						return errors.New("The PR changed. Open the thread again to save a reply.")
					}
					anchor = t.Anchor
				} else {
					return errors.New("This thread is no longer available.")
				}
			} else {
				var err error
				anchor, err = s.selectCode(r, state, a.Selection)
				if err != nil {
					return err
				}
			}
			id := token()
			if a.Action == "draft" {
				draft := codeDraft{ID: id, Body: body, Anchor: anchor, Thread: a.Thread}
				if state.Remote != nil {
					draft.Target = state.Remote.Target.URL
				}
				state.Drafts = append(state.Drafts, draft)
			} else {
				msg := codeMessage{ID: id, Body: body, Author: a.author, Question: a.Action == "question"}
				if threadIndex >= 0 {
					t := &state.Local[threadIndex]
					t.Messages = append(t.Messages, msg)
				} else {
					state.Local = append(state.Local, codeThread{ID: id, Anchor: anchor, Messages: []codeMessage{msg}})
				}
			}
		case "edit", "discard", "reattach", "retarget", "keep-local", "include":
			if i < 0 {
				return errors.New("This draft is gone.")
			}
			d := &state.Drafts[i]
			switch a.Action {
			case "include":
				if a.Included == nil {
					return errors.New("Choose whether to include this draft.")
				}
				d.Excluded = !*a.Included
			case "edit":
				if a.ExpectedBody == nil || *a.ExpectedBody != d.Body {
					return errors.New("This draft changed while you were editing. Copy your text or cancel the edit.")
				}
				if body == "" {
					return errors.New("Write a comment first.")
				}
				d.Body, d.Problem = body, ""
			case "discard":
				state.Drafts = slices.Delete(state.Drafts, i, i+1)
			case "reattach":
				anchor, err := s.selectCode(r, state, a.Selection)
				if err != nil {
					return err
				}
				d.Anchor, d.Thread, d.Problem = anchor, "", ""
			case "retarget":
				if state.Remote == nil || d.Thread != "" {
					return errors.New("Choose a PR and a new line for this draft first.")
				}
				d.Target, d.Problem = state.Remote.Target.URL, ""
			case "keep-local":
				state.Local = append(state.Local, codeThread{ID: d.ID, Anchor: d.Anchor, Messages: []codeMessage{{ID: d.ID, Body: d.Body}}})
				state.Drafts = slices.Delete(state.Drafts, i, i+1)
			}
		case "view-pr-file":
			if a.Viewed == nil || !state.matchesPR(a.Selection) ||
				!slices.ContainsFunc(state.Remote.Files, func(f codeRemoteFile) bool { return f.Path == a.Selection.Path }) {
				return errors.New("The PR changed. Open the latest comparison.")
			}
			if state.PRViews == nil {
				state.PRViews = make(map[string]bool)
			}
			state.PRViews[a.Selection.Path] = *a.Viewed
			delete(state.PRViewedRanges, a.Selection.Path)
		case "resolve-local", "reopen-local":
			if threadIndex < 0 {
				return errors.New("This thread is gone.")
			}
			state.Local[threadIndex].Resolved = a.Action == "resolve-local"
		default:
			return h.startCodeJob(s, r, state, a, now)
		}
		return nil
	})
}
