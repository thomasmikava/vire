package vire

import (
	"errors"
	"slices"
	"strings"
)

type itemSourceViewRequest struct {
	Card     string `json:"card"`
	Revision int    `json:"revision"`
	Base     string `json:"base"`
	Head     string `json:"head"`
	Path     string `json:"path,omitempty"`
	Folder   string `json:"folder,omitempty"`
	Viewed   *bool  `json:"viewed"`
}

var errItemSourceChanged = errors.New("The item or its linked changes moved. Open the latest diff and try again.")

func sourceReviewCard(review Review, id string, revision int) *Card {
	for _, card := range review.Cards {
		if card.ID == id && card.Revision == revision && card.Change != "removed" {
			return &card
		}
	}
	return nil
}

// Use the same zero-context hunks and IDs that link review items to the diff.
func itemSourceRanges(repo repository, refs []string, card Card) (map[string][]lineRange, error) {
	ranges := make(map[string][]lineRange)
	if len(refs) != 2 || len(card.Hunks) == 0 {
		return ranges, nil
	}
	hunks, err := repo.hunks(Commits{MergeBase: refs[0], Head: refs[1]}, nil, false)
	if err != nil {
		return nil, err
	}
	linked := make(map[string]bool, len(card.Hunks))
	for _, id := range card.Hunks {
		linked[id] = true
	}
	for _, hunk := range hunks {
		if selected := linked[hunk.ID] && slices.Contains(card.Sources, hunk.Path); selected {
			lines := changedLineRanges([]byte(hunk.Patch))
			if len(lines) > 0 {
				ranges[hunk.Path] = append(ranges[hunk.Path], lines...)
			}
		}
	}
	for path, lines := range ranges {
		ranges[path] = mergedLineRanges(lines)
	}
	return ranges, nil
}

func setItemSourceViewed(s store, request itemSourceViewRequest) error {
	_, err := s.update(func(review *Review) error {
		if review.Round == 0 || review.Commits.MergeBase != request.Base || review.Commits.Head != request.Head {
			return errItemSourceChanged
		}
		card := sourceReviewCard(*review, request.Card, request.Revision)
		if card == nil {
			return errItemSourceChanged
		}
		repo, refs := sourceComparison(s, *review)
		if len(refs) == 1 {
			return errFileViewsNeedSnapshot
		}
		ranges, err := itemSourceRanges(repo, refs, *card)
		if err != nil {
			return err
		}
		if len(ranges) == 0 {
			return errItemSourceChanged
		}
		paths, err := repo.diffPaths(refs)
		if err != nil {
			return err
		}
		updated := false
		for _, path := range paths {
			lines := ranges[path.current]
			matches := request.Path == path.current || request.Folder != "" && strings.HasPrefix(path.current, request.Folder+"/")
			if len(lines) == 0 || !matches {
				continue
			}
			if err := updateFilePartView(review, repo, refs, path, lines, *request.Viewed); err != nil {
				return err
			}
			updated = true
		}
		if !updated {
			return errItemSourceChanged
		}
		return nil
	})
	return err
}
