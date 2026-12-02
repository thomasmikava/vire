package vire

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type lineRange struct {
	Side  string `json:"side"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

type lineResult struct {
	Ranges []lineRange `json:"ranges,omitempty"`
	Reason string      `json:"reason,omitempty"`
}

type lineLookup struct {
	ID          string      `json:"id"`
	Card        string      `json:"card"`
	Revision    int         `json:"revision"`
	Path        string      `json:"path"`
	Fingerprint string      `json:"fingerprint"`
	Commits     Commits     `json:"commits"`
	Result      *lineResult `json:"result,omitempty"`
}

var errLineLookupChanged = errors.New("The item or file changed. Open the latest diff and try again.")

func (l lineLookup) card(r Review) *Card {
	for _, c := range r.Cards {
		if c.ID == l.Card && c.Revision == l.Revision && c.Change != "removed" && c.Change != "pending" && slices.Contains(c.Sources, l.Path) {
			return &c
		}
	}
	return nil
}

func (l lineLookup) pending(r Review) bool {
	return l.Result == nil && l.Commits.MergeBase == r.Commits.MergeBase && l.Commits.Head == r.Commits.Head && l.card(r) != nil
}

func (l lineLookup) patch(s store, r Review, context string) (gitPath, []byte, error) {
	repo, refs := sourceComparison(s, r)
	if len(refs) != 2 {
		return gitPath{}, nil, errLineLookupChanged
	}
	paths, err := repo.diffPaths(refs)
	if err != nil {
		return gitPath{}, nil, err
	}
	for _, path := range paths {
		if path.current != l.Path || path.fingerprint != l.Fingerprint {
			continue
		}
		names := []string{path.current}
		if path.previous != "" {
			names = append(names, path.previous)
		}
		patch, err := repo.diffPatch(refs, context, names...)
		return path, patch, err
	}
	return gitPath{}, nil, errLineLookupChanged
}

func queueLineLookup(s store, card, path, fingerprint string, revision int) error {
	if !identifier.MatchString(card) || path == "" || !hexID(fingerprint, 64) {
		return errLineLookupChanged
	}
	_, err := s.update(func(r *Review) error {
		candidate := lineLookup{Card: card, Path: path, Fingerprint: fingerprint, Revision: revision, Commits: r.Commits}
		if candidate.card(*r) == nil {
			return errLineLookupChanged
		}
		for _, saved := range r.LineLookups {
			if saved.Card == card && saved.Path == path && saved.Fingerprint == fingerprint && saved.Revision == revision &&
				(saved.Result != nil || saved.pending(*r)) {
				return nil
			}
		}
		_, patch, err := candidate.patch(s, *r, "0")
		if err != nil {
			return err
		}
		if !hunkHeader.Match(patch) {
			return errors.New("This file has no changed text lines to find.")
		}
		candidate.ID = token()
		r.LineLookups = append(r.LineLookups, candidate)
		return nil
	})
	return err
}

func currentLineLookup(r Review, id string) (int, error) {
	index := slices.IndexFunc(r.LineLookups, func(l lineLookup) bool { return l.ID == id })
	if index < 0 {
		return -1, errors.New("that line lookup does not belong to this review")
	}
	if !r.LineLookups[index].pending(r) {
		return -1, errLineLookupChanged
	}
	return index, nil
}

func showLineContext(s store, id string, all bool, out io.Writer) error {
	r, err := s.read()
	if err != nil {
		return err
	}
	index, err := currentLineLookup(r, id)
	if err != nil {
		return err
	}
	lookup := r.LineLookups[index]
	if all {
		_, patch, err := lookup.patch(s, r, "3")
		if err != nil {
			return err
		}
		return encode(out, map[string]any{"path": lookup.Path, "commits": lookup.Commits, "patch": string(patch)})
	}
	path, patch, err := lookup.patch(s, r, "0")
	if err != nil {
		return err
	}
	card := lookup.card(r)
	count := make(map[string]int)
	var linked []Hunk
	for _, block := range fileHeader.Split(string(patch), -1)[1:] {
		for _, h := range patchHunks(count, path, "diff --git "+block, nil) {
			if slices.Contains(card.Hunks, h.ID) {
				linked = append(linked, h)
			}
		}
	}
	return encode(out, map[string]any{"path": lookup.Path, "commits": lookup.Commits, "hunks": nonNil(linked)})
}

var lineLookupHeader = regexp.MustCompile(`(?m)^@@ -([0-9]+)(,([0-9]+))? \+([0-9]+)(,([0-9]+))? @@`)

func changedLineRanges(patch []byte) []lineRange {
	var ranges []lineRange
	for _, match := range lineLookupHeader.FindAllSubmatch(patch, -1) {
		for i, side := range []string{"before", "after"} {
			pos := 1 + 3*i
			start, err := strconv.Atoi(string(match[pos]))
			if err != nil {
				continue
			}
			count := 1
			if len(match[pos+2]) > 0 {
				count, err = strconv.Atoi(string(match[pos+2]))
			}
			if err == nil && start > 0 && count > 0 {
				ranges = append(ranges, lineRange{Side: side, Start: start, End: start - 1 + count})
			}
		}
	}
	return ranges
}

func replyToLineLookup(s store, id, claimToken string, in io.Reader, out io.Writer) error {
	if !validFeedbackToken(id) || !validFeedbackToken(claimToken) {
		return errors.New("use the line lookup ID and --claim from vire inbox")
	}
	var result lineResult
	if err := decode(io.LimitReader(in, 64<<10), &result); err != nil {
		return fmt.Errorf("line lookup result: %w", err)
	}
	result.Reason = strings.TrimSpace(result.Reason)
	if (len(result.Ranges) == 0) == (result.Reason == "") || len(result.Reason) > 8000 {
		return errors.New("send changed line ranges or a reason you could not find them")
	}
	_, err := s.update(func(r *Review) error {
		index, err := currentLineLookup(*r, id)
		if err != nil {
			return err
		}
		claim, err := readQuestionClaim(s)
		if err != nil {
			return err
		}
		if claim.Question != id || claim.Token != claimToken || !time.Now().Before(claim.Expires) {
			return errors.New("line lookup claim is missing or expired. Run vire inbox again")
		}
		lookup := &r.LineLookups[index]
		_, patch, err := lookup.patch(s, *r, "0")
		if err != nil {
			return err
		}
		changed := changedLineRanges(patch)
		for _, target := range result.Ranges {
			if target.End < target.Start || !slices.ContainsFunc(changed, func(line lineRange) bool {
				return line.Side == target.Side && target.Start >= line.Start && target.End <= line.End
			}) {
				return fmt.Errorf("%s lines %d–%d do not match one changed block in %s", target.Side, target.Start, target.End, lookup.Path)
			}
		}
		lookup.Result = &result
		return nil
	})
	if err != nil {
		return err
	}
	return encode(out, result)
}
