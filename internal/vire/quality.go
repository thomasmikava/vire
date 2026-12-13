package vire

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Checks describe the outcome to prove, separately from the steps that
// reproduce it. One scenario may answer several distinct questions.
type OutcomeCheck struct {
	ID       string `json:"id"`
	Card     string `json:"card"`
	Question string `json:"question"`
	Scenario string `json:"scenario,omitempty"`
	NewState string `json:"newState,omitempty"`
	Gap      string `json:"gap,omitempty"`
	Attempt  string `json:"attempt,omitempty"`
}

// The user's agent supplies the independent reading. Bind it to the report
// the reader saw, without invalidating it on feedback or navigation changes.
type FinalPass struct {
	Revision    string `json:"revision"`
	Unavailable string `json:"unavailable,omitempty"`
}

type qualityReport struct {
	Status    string       `json:"status"`
	Main      *mainOutcome `json:"main,omitempty"`
	Revision  string       `json:"revision"`
	FinalPass string       `json:"finalPass"`
	Issues    []string     `json:"issues,omitempty"`
	Limits    []string     `json:"limits,omitempty"`
}

type mainOutcome struct {
	Check    string `json:"check"`
	Question string `json:"question"`
	Status   string `json:"status"`
}

// The first question on the opening item tests the headline. A successful
// control elsewhere in the checklist must never stand in for that result.
func mainCheck(r Review) string {
	var id string
	var priority int
	for _, c := range r.Cards {
		if !activeCaptureCard(c) || (id != "" && (c.Priority <= 0 || priority > 0 && c.Priority >= priority)) {
			continue
		}
		if i := slices.IndexFunc(r.Checks, func(q OutcomeCheck) bool { return q.Card == c.ID }); i >= 0 {
			id, priority = r.Checks[i].ID, c.Priority
		}
	}
	return id
}

func reportRevision(r Review) string {
	r.FinalPass, r.Readiness = nil, nil
	r.ReviewedRound, r.StartedRound = 0, 0
	r.ReviewedItems, r.FileViews, r.FilePartViews = nil, nil, nil
	r.LineLookups, r.Feedback = nil, nil
	data, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	return digest(data)
}

func recordQuality(r *Review, in Input) error {
	if in.Checks != nil {
		r.Checks = *in.Checks
	}
	checks := map[string]OutcomeCheck{}
	for _, q := range r.Checks {
		if !identifier.MatchString(q.ID) || checks[q.ID].ID != "" || strings.TrimSpace(q.Question) == "" {
			return fmt.Errorf("each check needs a unique ID and question, got %q", q.ID)
		}
		i := slices.IndexFunc(r.Cards, func(c Card) bool { return c.ID == q.Card && activeCaptureCard(c) })
		if i < 0 {
			return fmt.Errorf("check %q needs an active card", q.ID)
		}
		if q.Scenario == "" && strings.TrimSpace(q.Gap) == "" {
			return fmt.Errorf("check %q needs a scenario or a specific gap", q.ID)
		}
		if q.Scenario != "" && !slices.Contains(r.Cards[i].Scenarios, q.Scenario) {
			return fmt.Errorf("link scenario %q to card %q for check %q", q.Scenario, q.Card, q.ID)
		}
		if q.NewState != "" && !slices.ContainsFunc(r.Scenarios, func(s Scenario) bool { return s.ID == q.Scenario && s.AfterOnly }) {
			return fmt.Errorf("check %q: newState is only for a head-only capture", q.ID)
		}
		if strings.TrimSpace(q.Gap) == "" && partialScreen(*r, q.Scenario) {
			return fmt.Errorf("check %q: the original screen is unavailable. Keep the comparison as a gap and cite this observation in a supporting claim", q.ID)
		}
		c := r.Cards[i]
		if c.Status == "verified" && (strings.TrimSpace(q.Gap) != "" || !answered(r, c, q)) {
			return fmt.Errorf("%s: cite a verified result for check %q or keep the card inferred or unverified", c.ID, q.ID)
		}
		checks[q.ID] = q
	}
	for _, c := range r.Cards {
		if !activeCaptureCard(c) {
			continue
		}
		for _, claim := range c.Claims {
			if claim.Answers == "" {
				continue
			}
			q, ok := checks[claim.Answers]
			if !ok || q.Card != c.ID || q.Scenario == "" || !slices.Equal(claim.Evidence, []string{"capture:" + q.Scenario}) {
				return fmt.Errorf("%s: answer %q must cite only its planned capture on this card", c.ID, claim.Answers)
			}
			if claim.Status == "verified" && strings.TrimSpace(q.Gap) != "" {
				return fmt.Errorf("%s: clear the gap before verifying %q", c.ID, q.ID)
			}
		}
	}
	if in.FinalPass != nil {
		if in.FinalPass.Unavailable != "" && strings.TrimSpace(in.FinalPass.Unavailable) == "" {
			return errors.New("explain why independent review was unavailable")
		}
		if in.FinalPass.Revision == "" || in.FinalPass.Revision != reportRevision(*r) {
			return errors.New("the final pass must refer to the current report. Run vire check and review the latest version")
		}
		r.FinalPass = in.FinalPass
	}
	return nil
}

func partialScreen(r Review, scenario string) bool {
	return slices.ContainsFunc(r.Scenarios, func(s Scenario) bool { return s.ID == scenario && s.BeforeUnavailable != "" })
}

func answered(r *Review, c Card, q OutcomeCheck) bool {
	id := "capture:" + q.Scenario
	return q.Scenario != "" && !partialScreen(*r, q.Scenario) && slices.Contains(c.Scenarios, q.Scenario) && slices.Contains(c.Evidence, id) && slices.ContainsFunc(c.Claims, func(cl Claim) bool {
		return cl.Answers == q.ID && cl.Status == "verified" && slices.Equal(cl.Evidence, []string{id}) && verified(r, cl.Evidence)
	})
}

func hasExample(c Card) bool {
	return c.Example != nil || slices.ContainsFunc(c.Claims, func(cl Claim) bool { return cl.Example })
}

func needsExample(c Card) bool {
	return needsDecision(c) || c.Kind == "data" || c.Watch != ""
}

func assessQuality(r Review, readiness CaptureReadiness) qualityReport {
	out := qualityReport{Revision: reportRevision(r), FinalPass: "pending"}
	issue := func(s string) { out.Issues = append(out.Issues, s) }
	if r.FinalPass != nil && r.FinalPass.Revision == out.Revision {
		out.FinalPass = "checked"
		if strings.TrimSpace(r.FinalPass.Unavailable) != "" {
			out.FinalPass = "unavailable"
			out.Limits = append(out.Limits, "Independent review unavailable. "+r.FinalPass.Unavailable)
		}
	}
	if len(r.TodoHunks) > 0 && out.FinalPass != "unavailable" {
		issue(fmt.Sprintf("changes awaiting independent inspection: %d", len(r.TodoHunks)))
	}
	if readiness.Status == "draft" {
		issue("required screen evidence is missing")
	}
	if readiness.Status == "waived" {
		out.Limits = append(out.Limits, "Screenshot evidence waived by reviewer")
	}
	if r.Overview != nil {
		for _, g := range r.Overview.Gaps {
			out.Limits = addUnique(out.Limits, g)
		}
	}
	if strings.TrimSpace(r.Summary) == "" || strings.TrimSpace(r.Headline) == "" {
		issue("write a headline and summary")
	}
	if !r.Ticket.Found && !slices.ContainsFunc(r.Ticket.Searched, func(s string) bool { return strings.TrimSpace(s) != "" }) {
		issue("record the requirement reference or where you looked for it")
	}
	cards := map[string]Card{}
	for _, c := range r.Cards {
		if c.Change == "pending" {
			issue(c.ID + ": revisit the changed item")
		}
		if !activeCaptureCard(c) {
			continue
		}
		cards[c.ID] = c
		if needsExample(c) && !hasExample(c) {
			issue(c.ID + ": add a concrete example beside the explanation")
		}
		if needsDecision(c) && strings.TrimSpace(c.Prompt) == "" {
			issue(c.ID + ": give the reviewer a clear decision")
		}
		if (c.Kind == "finding" || c.Kind == "behavior" || c.Kind == "data" || c.Kind == "state" || c.Status == "verified") &&
			!slices.ContainsFunc(r.Checks, func(q OutcomeCheck) bool { return q.Card == c.ID }) {
			issue(c.ID + ": specify what to prove and the scenario or gap")
		}
	}
	checks := map[string]OutcomeCheck{}
	main := mainCheck(r)
	for _, q := range r.Checks {
		checks[q.ID] = q
		c, ok := cards[q.Card]
		if !ok {
			issue(q.ID + ": update the check for its current item")
			continue
		}
		if q.ID == main {
			out.Main = &mainOutcome{Check: q.ID, Question: q.Question, Status: "pending"}
			if strings.TrimSpace(q.Gap) != "" {
				if strings.TrimSpace(q.Attempt) == "" {
					issue(q.ID + ": test the main change on both revisions. If blocked, record what you tried and why it stopped in attempt, and what remains untested in gap")
				} else {
					out.Main.Status = "limited"
				}
			} else if answered(&r, c, q) {
				out.Main.Status = "verified"
			}
		}
		if strings.TrimSpace(q.Gap) != "" {
			out.Limits = append(out.Limits, q.Card+": "+q.Gap)
			if c.Status == "verified" {
				issue(q.ID + ": the main outcome is untested. Keep it inferred or unverified")
			}
			continue
		}
		if slices.ContainsFunc(r.Scenarios, func(s Scenario) bool { return s.ID == q.Scenario && s.AfterOnly }) && strings.TrimSpace(q.NewState) == "" {
			issue(q.ID + ": compare the same action on both revisions or explain why the action is new in newState")
		}
		if !answered(&r, c, q) {
			issue(q.ID + ": " + q.Question + " Cite a current direct result from " + q.Scenario + " or explain the gap.")
		}
	}
	for _, f := range r.Independent {
		if strings.TrimSpace(f.Dismissed) != "" {
			if f.Card != "" || f.Check != "" {
				issue(f.Key + ": choose a matching item or a reason for dismissal")
			}
			continue
		}
		id := f.Card
		if id == "" {
			id = f.Key
		}
		c, ok := cards[id]
		if !ok {
			issue(f.Key + ": link this independent outcome to a card or explain its dismissal")
		} else if f.Check != "" && checks[f.Check].Card != id {
			issue(f.Key + ": link the proposed test to a check on " + id)
		} else if f.Screen && !slices.ContainsFunc(r.VisualStates, func(s VisualState) bool {
			return slices.Contains(s.Cards, id)
		}) {
			issue(f.Key + ": link the changed screen to " + id + " in visualStates, even when only the underlying behavior changed")
		} else if len(c.Hunks) > 0 && !slices.ContainsFunc(f.Hunks, func(h string) bool { return slices.Contains(c.Hunks, h) }) {
			issue(f.Key + ": the linked item covers none of the cited changes")
		}
	}
	switch {
	case len(out.Issues) > 0 || out.FinalPass == "pending":
		out.Status = "pending"
	case len(out.Limits) > 0:
		out.Status = "limited"
	default:
		out.Status = "complete"
	}
	return out
}
