package vire

import (
	"fmt"
	"slices"
	"strings"
)

func applyReviewOverview(r *Review, overview *ReviewOverview, groups *[]ReviewGroup) error {
	if overview != nil {
		for _, lines := range [][]string{overview.Verified, overview.Gaps} {
			for i, line := range lines {
				lines[i] = strings.TrimSpace(line)
				if lines[i] == "" {
					return fmt.Errorf("overview notes must contain text")
				}
			}
		}
		seen := make(map[string]bool)
		for _, check := range overview.Rechecks {
			if seen[check.Card] || !slices.ContainsFunc(r.Cards, func(c Card) bool {
				return c.ID == check.Card && c.Change == "removed" && c.Round == r.Round
			}) {
				return fmt.Errorf("recheck %q needs a unique item removed this round", check.Card)
			}
			seen[check.Card] = true
			if check.Answers != "" || check.Example || strings.TrimSpace(check.Text) == "" || !validStatus(check.Status) || check.Status == "verified" && !verified(r, check.Evidence) {
				return fmt.Errorf("invalid recheck or missing current evidence for %q", check.Card)
			}
		}
		r.Overview = overview
		if len(overview.Verified) == 0 && len(overview.Gaps) == 0 && len(overview.Rechecks) == 0 {
			r.Overview = nil
		}
	}
	if groups == nil {
		return nil
	}
	ids, assigned := map[string]bool{}, map[string]string{}
	for i := range *groups {
		group := &(*groups)[i]
		group.Title = strings.TrimSpace(group.Title)
		group.Description = strings.TrimSpace(group.Description)
		if !identifier.MatchString(group.ID) || ids[group.ID] || group.Title == "" {
			return fmt.Errorf("review group %q needs a unique ID and a title", group.ID)
		}
		ids[group.ID] = true
		for _, card := range group.Cards {
			if !hasCard(r, card) {
				return fmt.Errorf("review group %q references unknown card %q", group.ID, card)
			}
			if earlier, ok := assigned[card]; ok {
				return fmt.Errorf("review card %q is already in group %q", card, earlier)
			}
			assigned[card] = group.ID
		}
		group.Cards = nonNil(group.Cards)
		if err := validateTable("review group "+group.ID, group.Table); err != nil {
			return err
		}
	}
	r.Groups = *groups
	return nil
}

func validateTable(id string, table *ReviewTable) error {
	if table != nil {
		if len(table.Columns) == 0 || len(table.Rows) == 0 {
			return fmt.Errorf("%s table needs columns and rows", id)
		}
		for _, name := range table.Columns {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("%s table needs a heading for each column", id)
			}
		}
		for i, row := range table.Rows {
			if len(row) != len(table.Columns) {
				return fmt.Errorf("%s table row %d has %d cells, want %d", id, i+1, len(row), len(table.Columns))
			}
		}
	}
	return nil
}
