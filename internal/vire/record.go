package vire

import (
	"errors"
	"fmt"
	"net/http"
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
	if s.AfterOnly && s.Kind != "web" {
		return fmt.Errorf("scenario %s: afterOnly is for new web states", s.ID)
	}
	if s.BeforeUnavailable != "" && (s.Kind != "web" || s.AfterOnly || strings.TrimSpace(s.BeforeUnavailable) == "") {
		return fmt.Errorf("scenario %s: beforeUnavailable needs a reason on an existing web state without afterOnly", s.ID)
	}
	if err := validateNavigationStatuses(s.ExpectedStatuses, s.Kind == "web"); err != nil {
		return fmt.Errorf("scenario %s: %w", s.ID, err)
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
		if step.Action == "fixture" {
			if s.Kind != "web" || !s.Writes || len(step.Args) == 0 || strings.TrimSpace(step.Args[0]) == "" {
				return errors.New("a fixture step needs a web scenario with writes:true and args starting with the fixture executable")
			}
			if step.Optional || step.Env != "" || step.Value != "" || step.Target != "" || len(step.ExpectedStatuses) != 0 {
				return errors.New("a fixture step takes only args and an optional title")
			}
			continue
		}
		if len(step.Args) > 0 {
			return errors.New("step args are only for fixture steps")
		}
		if !slices.Contains([]string{"click", "fill", "press", "select", "wait", "scroll", "goto", "shot", "totp", "check"}, step.Action) {
			return fmt.Errorf("unknown step action %q", step.Action)
		}
		if err := validateNavigationStatuses(step.ExpectedStatuses, s.Kind == "web" && step.Action == "goto"); err != nil {
			return fmt.Errorf("scenario %s, %q step: %w", s.ID, step.Action, err)
		}
	}
	return nil
}

func validateNavigationStatuses(statuses []int, navigation bool) error {
	if len(statuses) > 0 && !navigation {
		return fmt.Errorf("expectedStatuses applies to web routes and goto steps")
	}
	for _, status := range statuses {
		if status < http.StatusOK || status >= 600 {
			return fmt.Errorf("expected HTTP status %d must be between 200 and 599", status)
		}
	}
	return nil
}

// Adding coverage to a card or sharing an observation with a second item
// doesn't change the scenario that ran. Reuse only current results in this
// review. A changed scenario is marked dirty before processing any cards.
func linkScenarios(r *Review, ids ...string) {
	for _, id := range ids {
		if r.CaptureConfigID != "" && r.Commits.Head != "" && r.Commits.MergeBase != "" &&
			!captureStale(r, id) && slices.ContainsFunc(r.Evidence, func(e Evidence) bool {
			return e.ID == "capture:"+id && e.Scenario == id && e.Status == "verified" && !e.Flaky &&
				e.Base == r.Commits.MergeBase && e.Head == r.Commits.Head
		}) {
			continue
		}
		r.CaptureDirty = addUnique(r.CaptureDirty, id)
	}
}

func applyRecord(r *Review, in Input, hunks []Hunk) error {
	lookup := lookupHunks(hunks)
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
	}
	for _, reason := range in.Dismissals {
		if _, ok := lookup[reason.Hunk]; !ok || strings.TrimSpace(reason.Reason) == "" {
			return fmt.Errorf("invalid no-user-impact disposition for %q", reason.Hunk)
		}
		r.Dismissals = slices.DeleteFunc(r.Dismissals, func(old Dismissal) bool { return old.Hunk == reason.Hunk })
		r.Dismissals = append(r.Dismissals, reason)
	}
	for _, card := range in.Cards {
		if err := validateCard(&card, r, lookup); err != nil {
			return err
		}
		index := slices.IndexFunc(r.Cards, func(old Card) bool { return old.ID == card.ID })
		if index >= 0 {
			old := r.Cards[index]
			kindChanged := old.Kind != card.Kind && (needsDecision(old) || needsDecision(card))
			if old.Fingerprint == card.Fingerprint && old.Change != "removed" && old.Change != "pending" && !kindChanged {
				card.Change, card.Round, card.Revision = old.Change, old.Round, old.Revision
				if reflect.DeepEqual(old, card) {
					continue
				}
				// A change in reading order or confidence does not change the
				// captured result. Only newly linked scenarios need a check.
				for _, id := range card.Scenarios {
					if !slices.Contains(old.Scenarios, id) {
						linkScenarios(r, id)
					}
				}
			} else {
				card.Change, card.Round, card.Revision = "changed", r.Round, old.Revision+1
				linkScenarios(r, card.Scenarios...)
			}
			// A rewrite can change the explanation without changing the source hunks.
			// Evidence arriving later or a reorder alone should keep the reviewer's mark.
			old.Status, old.Evidence, old.Priority = card.Status, card.Evidence, card.Priority
			if !reflect.DeepEqual(old, card) {
				delete(r.ReviewedItems, card.ID)
			}
			r.Cards[index] = card
		} else {
			card.Change, card.Round, card.Revision = "new", r.Round, 1
			r.Cards = append(r.Cards, card)
			linkScenarios(r, card.Scenarios...)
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
	invalidateStaleCaptures(r)
	return recordQuality(r, in)
}

func validateCard(card *Card, r *Review, hunks map[string]Hunk) error {
	if !identifier.MatchString(card.ID) || strings.TrimSpace(card.Title) == "" {
		return fmt.Errorf("card requires an ID and title")
	}
	if card.Key != "" && !identifier.MatchString(card.Key) {
		return fmt.Errorf("invalid behavior key %q", card.Key)
	}
	if card.Watch != "" && !slices.Contains([]string{"access", "existing", "removed", "side-effect", "choice", "uncertain"}, card.Watch) {
		return fmt.Errorf("invalid watch category on %q", card.ID)
	}
	if card.Prompt != "" && card.Kind != "finding" && card.Kind != "decision" {
		return fmt.Errorf("only a finding or decision can ask for a call on %q", card.ID)
	}
	if err := validateTable("card "+card.ID, card.Example); err != nil {
		return err
	}
	card.Explanation = strings.TrimSpace(card.Explanation)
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
	for _, id := range card.Scenarios {
		if !slices.ContainsFunc(r.Scenarios, func(s Scenario) bool { return s.ID == id }) {
			return fmt.Errorf("card %q references unknown scenario %q", card.ID, id)
		}
	}
	if card.Status == "verified" && !verified(r, card.Evidence) {
		return fmt.Errorf("card %q needs current captured evidence", card.ID)
	}
	hasExample := false
	effects := map[string]bool{}
	for i, claim := range card.Claims {
		if strings.TrimSpace(claim.Text) == "" || !validStatus(claim.Status) || (claim.Status == "verified" && !verified(r, claim.Evidence)) {
			return fmt.Errorf("invalid claim on card %q", card.ID)
		}
		if claim.Effect != "" {
			line := strings.TrimSpace(claim.Effect)
			if line == "" || strings.ContainsAny(line, "\r\n") || claim.Example {
				return fmt.Errorf("card %q: give each secondary effect one short line, separate from the example claim", card.ID)
			}
			if effects[strings.ToLower(line)] || strings.EqualFold(line, strings.TrimSpace(claim.Text)) {
				return fmt.Errorf("card %q: give each effect a distinct summary and explain its conditions or an example in text", card.ID)
			}
			effects[strings.ToLower(line)] = true
			card.Claims[i].Effect = line
		}
		if claim.Example {
			if hasExample {
				return fmt.Errorf("card %q needs a single example claim", card.ID)
			}
			hasExample = true
		}
	}
	return nil
}

func verified(r *Review, ids []string) bool {
	return len(ids) > 0 && !slices.ContainsFunc(ids, func(id string) bool {
		return !slices.ContainsFunc(r.Evidence, func(e Evidence) bool {
			return e.ID == id && e.Status == "verified" && !e.Flaky && !captureStale(r, e.Scenario)
		})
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
