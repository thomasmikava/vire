package vire

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

func validStatus(status string) bool {
	return slices.Contains([]string{"verified", "inferred", "unverified"}, status)
}

func validateScenario(s Scenario) error {
	if !identifier.MatchString(s.ID) || strings.TrimSpace(s.Title) == "" {
		return fmt.Errorf("scenario needs a valid ID and title")
	}
	switch s.Kind {
	case "web", "http":
		if !strings.HasPrefix(s.Route, "/") || strings.HasPrefix(s.Route, "//") {
			return fmt.Errorf("scenario %s requires a local route", s.ID)
		}
	case "command":
		if len(s.Command.Args) == 0 && len(s.Command.OS) == 0 {
			return fmt.Errorf("scenario %s requires a command", s.ID)
		}
	case "file":
		if !safeRelative(s.File) {
			return fmt.Errorf("scenario %s requires a project-relative file", s.ID)
		}
	default:
		return fmt.Errorf("unknown scenario kind %q", s.Kind)
	}
	for _, step := range s.Steps {
		if !slices.Contains([]string{"click", "fill", "press", "select", "wait", "scroll", "goto", "shot", "totp", "check"}, step.Action) {
			return fmt.Errorf("unknown step action %q", step.Action)
		}
	}
	return nil
}

func applyRecord(r *Review, in Input, hunks []Hunk, mode string) error {
	lookup := lookupHunks(hunks)
	if (mode == "author" || mode == "draft") && !r.AuthorBaseline {
		r.Declared = nil
		r.AuthorBaseline = true
	}
	if in.Summary != nil {
		r.Summary = *in.Summary
		r.SummaryStatus = in.SummaryStatus
		if r.SummaryStatus == "" {
			r.SummaryStatus = "inferred"
		}
		if !validStatus(r.SummaryStatus) || r.SummaryStatus == "verified" {
			return fmt.Errorf("summary status must be inferred or unverified")
		}
	}
	if in.Headline != nil {
		r.Headline = strings.TrimSpace(*in.Headline)
	}
	if in.Ticket != nil {
		if in.Ticket.Found && in.Ticket.Reference == "" {
			return fmt.Errorf("a found ticket requires a reference")
		}
		r.Ticket = *in.Ticket
	}
	for _, scenario := range in.Scenarios {
		if err := validateScenario(scenario); err != nil {
			return err
		}
		index := slices.IndexFunc(r.Scenarios, func(old Scenario) bool { return old.ID == scenario.ID })
		if index < 0 {
			r.Scenarios = append(r.Scenarios, scenario)
		} else if reflect.DeepEqual(r.Scenarios[index], scenario) {
			continue
		} else {
			r.Scenarios[index] = scenario
		}
		r.CaptureDirty = addUnique(r.CaptureDirty, scenario.ID)
		for i := range r.Cards {
			if slices.Contains(r.Cards[i].Scenarios, scenario.ID) {
				withhold(&r.Cards[i])
			}
		}
		for i := range r.Evidence {
			if r.Evidence[i].Scenario == scenario.ID {
				r.Evidence[i].Status = "unverified"
				r.Evidence[i].Problem = "The scenario changed and needs a new capture."
			}
		}
	}
	for _, reason := range in.Dismissals {
		if _, ok := lookup[reason.Hunk]; !ok || strings.TrimSpace(reason.Reason) == "" {
			return fmt.Errorf("invalid no-user-impact disposition for %q", reason.Hunk)
		}
		r.Dismissals = slices.DeleteFunc(r.Dismissals, func(old Dismissal) bool { return old.Hunk == reason.Hunk })
		r.Dismissals = append(r.Dismissals, reason)
	}
	for _, card := range in.Cards {
		if err := validateCard(&card, r, lookup, mode); err != nil {
			return err
		}
		index := slices.IndexFunc(r.Cards, func(old Card) bool { return old.ID == card.ID })
		if mode == "author" || mode == "draft" || (mode != "reviewer" && !r.AuthorBaseline && len(card.Hunks) > 0 && !slices.ContainsFunc(card.Hunks, func(id string) bool { return slices.Contains(r.IndependentHunks, id) })) {
			r.Declared = slices.DeleteFunc(r.Declared, func(old Card) bool { return old.ID == card.ID })
			if card.Kind == "behavior" {
				r.Declared = append(r.Declared, card)
			}
		}
		if index >= 0 {
			old := r.Cards[index]
			kindChanged := old.Kind != card.Kind && (old.Kind == "finding" || card.Kind == "finding")
			if old.Fingerprint == card.Fingerprint && old.Change != "removed" && old.Change != "pending" && !kindChanged {
				card.Change, card.Round, card.Revision = old.Change, old.Round, old.Revision
				if reflect.DeepEqual(old, card) {
					continue
				}
				if !slices.Equal(old.Scenarios, card.Scenarios) || old.Status == "verified" && card.Status != "verified" {
					r.CaptureDirty = addUnique(r.CaptureDirty, card.Scenarios...)
				}
			} else {
				card.Change, card.Round, card.Revision = "changed", r.Round, old.Revision+1
				r.CaptureDirty = addUnique(r.CaptureDirty, card.Scenarios...)
			}
			r.Cards[index] = card
		} else {
			card.Change, card.Round, card.Revision = "new", r.Round, 1
			r.Cards = append(r.Cards, card)
			r.CaptureDirty = addUnique(r.CaptureDirty, card.Scenarios...)
		}
	}
	for _, id := range in.Removed {
		index := slices.IndexFunc(r.Cards, func(old Card) bool { return old.ID == id && (old.Change == "pending" || old.Change == "removed") })
		if index < 0 {
			return fmt.Errorf("%q is not a stale card", id)
		}
		r.Cards[index].Change = "removed"
	}
	if in.Journeys != nil {
		if err := validateJourneys(*in.Journeys, r); err != nil {
			return err
		}
		r.Journeys = *in.Journeys
	}
	if in.VisualStates != nil {
		if err := recordVisualStates(r, *in.VisualStates, lookup); err != nil {
			return err
		}
	}
	if err := applyReviewOverview(r, in.Overview, in.Groups); err != nil {
		return err
	}
	if len(in.Independent) > 0 || len(in.IndependentHunks) > 0 {
		if len(in.IndependentHunks) == 0 {
			return fmt.Errorf("independent findings require the inspected hunk IDs")
		}
		if _, ok := cardFingerprint(in.IndependentHunks, lookup); !ok {
			return fmt.Errorf("unknown independent hunk")
		}
		for _, finding := range in.Independent {
			isInspected := func(id string) bool { return slices.Contains(in.IndependentHunks, id) }
			if !identifier.MatchString(finding.Key) || finding.Title == "" || len(finding.Hunks) == 0 || slices.ContainsFunc(finding.Hunks, func(id string) bool { return !isInspected(id) }) {
				return fmt.Errorf("finding %q needs a title and inspected hunks", finding.Key)
			}
		}
		r.Independent = slices.DeleteFunc(r.Independent, func(old Finding) bool {
			return slices.ContainsFunc(old.Hunks, func(id string) bool { return slices.Contains(in.IndependentHunks, id) })
		})
		r.Independent = append(r.Independent, in.Independent...)
		r.IndependentHunks = addUnique(r.IndependentHunks, in.IndependentHunks...)
		r.TodoHunks = slices.DeleteFunc(r.TodoHunks, func(id string) bool { return slices.Contains(r.IndependentHunks, id) })
	}
	for finding, card := range in.IndependentMatches {
		validFinding := slices.ContainsFunc(r.Independent, func(f Finding) bool { return f.Key == finding })
		validCard := slices.ContainsFunc(r.Declared, func(c Card) bool { return c.ID == card })
		if !validFinding || !validCard {
			return fmt.Errorf("match %q must reference a finding and an original declared card", finding)
		}
		if r.IndependentMatches == nil {
			r.IndependentMatches = map[string]string{}
		}
		r.IndependentMatches[finding] = card
	}
	compare(r)
	return nil
}

func validateCard(card *Card, r *Review, hunks map[string]Hunk, mode string) error {
	if !identifier.MatchString(card.ID) || strings.TrimSpace(card.Title) == "" {
		return fmt.Errorf("card requires an ID and title")
	}
	if card.Key != "" && !identifier.MatchString(card.Key) {
		return fmt.Errorf("invalid behavior key %q", card.Key)
	}
	switch card.Kind {
	case "finding":
		if strings.TrimSpace(card.Scenario) == "" || strings.TrimSpace(card.Expected) == "" || strings.TrimSpace(card.Failure) == "" || len(card.Hunks) == 0 {
			return fmt.Errorf("finding %q needs a scenario, expected result, failure and hunks", card.ID)
		}
	case "behavior":
		if card.Role == "" || card.Surface == "" || card.Trigger == "" || card.Before == "" || card.After == "" || len(card.Hunks) == 0 {
			return fmt.Errorf("behavior card %q needs a role, surface, trigger, before, after and hunks", card.ID)
		}
	case "decision":
		if !slices.Contains([]string{"from ticket", "developer's decision", "contradicts ticket"}, card.Label) || card.Case == "" || card.Choice == "" || len(card.Alternatives) == 0 || card.Reason == "" {
			return fmt.Errorf("decision %q needs a label, case, choice, alternatives and reason", card.ID)
		}
	case "state":
		if !slices.Contains(stateNames, card.State) || (!card.Checked && card.Reason == "") || (card.Checked && len(card.Scenarios) == 0) {
			return fmt.Errorf("state card %q needs a known state and a scenario or reason", card.ID)
		}
	case "data":
		if card.Stored == "" || card.Migration == "" || card.Existing == "" || card.Deletion == "" {
			return fmt.Errorf("data card %q needs stored data, migration, existing records and deletion", card.ID)
		}
	case "architecture", "not-verified":
		if len(card.Claims) == 0 && card.Reason == "" {
			return fmt.Errorf("%q needs a claim or reason", card.ID)
		}
	default:
		return fmt.Errorf("unknown card kind %q", card.Kind)
	}
	if card.Status == "" {
		card.Status = "inferred"
	}
	if !validStatus(card.Status) {
		return fmt.Errorf("invalid card status %q", card.Status)
	}
	ids := addUnique(nil, card.Hunks...)
	fp, ok := cardFingerprint(ids, hunks)
	if !ok {
		return fmt.Errorf("card %q references a hunk outside the diff", card.ID)
	}
	slices.Sort(ids)
	card.Hunks = ids
	card.Fingerprint = fp
	card.Sources = nil
	for _, id := range ids {
		card.Sources = addUnique(card.Sources, hunks[id].Path)
	}
	if mode == "draft" && !r.Working && card.Status == "verified" {
		return fmt.Errorf("working drafts cannot claim captured evidence")
	}
	for _, id := range card.Scenarios {
		if !slices.ContainsFunc(r.Scenarios, func(s Scenario) bool { return s.ID == id }) {
			return fmt.Errorf("card %q references unknown scenario %q", card.ID, id)
		}
	}
	if card.Status == "verified" && !verified(r, card.Evidence) {
		return fmt.Errorf("card %q needs current captured evidence", card.ID)
	}
	for _, claim := range card.Claims {
		if strings.TrimSpace(claim.Text) == "" || !validStatus(claim.Status) || (claim.Status == "verified" && !verified(r, claim.Evidence)) {
			return fmt.Errorf("invalid claim on card %q", card.ID)
		}
	}
	return nil
}

func verified(r *Review, ids []string) bool {
	return len(ids) > 0 && !slices.ContainsFunc(ids, func(id string) bool {
		return !slices.ContainsFunc(r.Evidence, func(e Evidence) bool { return e.ID == id && e.Status == "verified" && !e.Flaky })
	})
}

func missingCoverage(r Review, hunks []Hunk) []Hunk {
	result := []Hunk{}
	for _, h := range hunks {
		if !h.UserVisible {
			continue
		}
		if slices.ContainsFunc(r.Dismissals, func(d Dismissal) bool { return d.Hunk == h.ID }) {
			continue
		}
		if slices.ContainsFunc(r.Cards, func(c Card) bool {
			return slices.Contains([]string{"finding", "behavior", "data", "decision", "architecture"}, c.Kind) && c.Change != "removed" && c.Change != "pending" && slices.Contains(c.Hunks, h.ID)
		}) {
			continue
		}
		result = append(result, h)
	}
	return result
}
