package vire

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var effectKinds = []string{"api", "data", "message", "other"}

// Report screens unreachable from either a comparison card or a saved flow.
func unmappedVisualStates(r Review) []VisualState {
	cards, shots := map[string]bool{}, map[string]bool{}
	if len(r.Journeys) > 0 {
		for _, journey := range r.Journeys {
			for _, step := range journey.Steps {
				for _, id := range step.Cards {
					cards[id] = true
				}
				for _, shot := range step.Shots {
					shots[shot] = true
				}
			}
			for _, effect := range journey.Effects {
				cards[effect.Card] = true
			}
		}
	} else {
		surfaces := map[string]bool{}
		for _, flow := range r.Flows {
			for _, node := range flow.Nodes {
				surfaces[node.ID] = true
			}
		}
		for _, card := range r.Cards {
			if surfaces[card.Surface] && activeCaptureCard(card) {
				cards[card.ID] = true
			}
		}
	}
	var missing []VisualState
	for _, state := range r.VisualStates {
		// A walkthrough links to its own evidence without requiring a diagram.
		scenario, _ := screenshotReference(state.Shot)
		if slices.ContainsFunc(r.Cards, func(c Card) bool {
			return activeCaptureCard(c) && slices.Contains(state.Cards, c.ID) &&
				(scenario == "" || slices.Contains(c.Scenarios, scenario) || slices.Contains(c.Evidence, "capture:"+scenario))
		}) {
			continue
		}
		if !shots[state.Shot] && !slices.ContainsFunc(state.Cards, func(id string) bool { return cards[id] }) {
			missing = append(missing, state)
		}
	}
	return missing
}

// validateJourneys checks the flows an agent records for the Summary screen.
// The UI lays the main moves out in one row, so they must form a single chain.
func validateJourneys(journeys []Journey, r *Review) error {
	ids := map[string]bool{}
	for _, j := range journeys {
		if !identifier.MatchString(j.ID) || strings.TrimSpace(j.Title) == "" || ids[j.ID] {
			return fmt.Errorf("journey %q needs a unique ID and a title", j.ID)
		}
		ids[j.ID] = true
	}
	for _, j := range journeys {
		if err := validateJourney(j, ids, r); err != nil {
			return fmt.Errorf("journey %s: %w", j.ID, err)
		}
	}
	return nil
}

func validateJourney(j Journey, journeys map[string]bool, r *Review) error {
	if len(j.Steps) == 0 || len(j.Steps) > 40 {
		return fmt.Errorf("needs 1–40 steps")
	}
	steps := map[string]bool{}
	for _, s := range j.Steps {
		if !identifier.MatchString(s.ID) || strings.TrimSpace(s.Title) == "" || steps[s.ID] {
			return fmt.Errorf("step %q needs a unique ID and a title", s.ID)
		}
		steps[s.ID] = true
		for _, shot := range s.Shots {
			scenario, number, ok := strings.Cut(shot, "#")
			n, err := strconv.Atoi(number)
			if !ok || err != nil || n < 1 || !slices.ContainsFunc(r.Scenarios, func(sc Scenario) bool { return sc.ID == scenario }) {
				return fmt.Errorf("step %s: shot %q must be \"scenarioId#n\" for a recorded scenario", s.ID, shot)
			}
		}
		for _, card := range s.Cards {
			if !hasCard(r, card) {
				return fmt.Errorf("step %s: unknown card %q", s.ID, card)
			}
		}
		if s.Journey != "" && (s.Journey == j.ID || !journeys[s.Journey]) {
			return fmt.Errorf("step %s: unknown linked journey %q", s.ID, s.Journey)
		}
	}
	in, out := map[string]int{}, map[string]int{}
	next := map[string]string{}
	for _, m := range j.Moves {
		if !steps[m.From] || !steps[m.To] || m.From == m.To || strings.TrimSpace(m.Label) == "" {
			return fmt.Errorf("move %s → %s needs two different steps and a label", m.From, m.To)
		}
		if m.Main {
			in[m.To]++
			out[m.From]++
			next[m.From] = m.To
		}
	}
	if len(j.Steps) > 1 && len(next) == 0 {
		return fmt.Errorf("mark the happy path with main moves")
	}
	if len(next) > 0 {
		starts := 0
		var start string
		for id := range out {
			if in[id] > 1 || out[id] > 1 {
				return fmt.Errorf("main moves must form one chain; step %s has more than one", id)
			}
			if in[id] == 0 {
				starts++
				start = id
			}
		}
		for id := range in {
			if in[id] > 1 {
				return fmt.Errorf("main moves must form one chain; step %s has more than one", id)
			}
		}
		if starts != 1 {
			return fmt.Errorf("main moves must form one chain without loops")
		}
		length := 0
		for at := start; at != ""; at = next[at] {
			length++
			if length > len(j.Steps) {
				return fmt.Errorf("main moves must form one chain without loops")
			}
		}
		if length != len(next)+1 {
			return fmt.Errorf("main moves must form one chain")
		}
	}
	for _, e := range j.Effects {
		if !steps[e.Step] || !slices.Contains(effectKinds, e.Kind) || strings.TrimSpace(e.Label) == "" {
			return fmt.Errorf("effect %q needs a step, a kind (%s) and a label", e.Label, strings.Join(effectKinds, ", "))
		}
		if e.Card != "" && !hasCard(r, e.Card) {
			return fmt.Errorf("effect %q: unknown card %q", e.Label, e.Card)
		}
	}
	return nil
}

func hasCard(r *Review, id string) bool {
	return slices.ContainsFunc(r.Cards, func(c Card) bool { return c.ID == id })
}

// These are editing suggestions. They never waive or block coverage and capture checks.
func briefingWarnings(r Review) []string {
	var warnings []string
	if len(strings.Fields(r.Summary)) > 40 {
		warnings = append(warnings, "shorten the summary to the main change and any essential conditions")
	}
	paths := map[string]string{}
	for _, j := range r.Journeys {
		if len(j.Steps) == 1 {
			warnings = append(warnings, j.ID+": consider a single comparison instead of a one-step diagram")
		}
		var signature []string
		for _, s := range j.Steps {
			signature = append(signature, strings.ToLower(strings.TrimSpace(s.Title)))
			hasEffect := slices.ContainsFunc(j.Effects, func(e Effect) bool { return e.Step == s.ID })
			if (s.New || len(s.Cards) > 0 || len(s.Shots) > 0) && strings.TrimSpace(s.Note) == "" && !hasEffect {
				warnings = append(warnings, j.ID+"/"+s.ID+": explain what changed here in the step note")
			}
		}
		key := strings.Join(signature, "\n")
		if prior, exists := paths[key]; exists {
			warnings = append(warnings, j.ID+": same steps as "+prior+"; combine if the outcome is the same")
		}
		paths[key] = j.ID
	}
	positions := make(map[int]bool)
	active := 0
	for _, c := range r.Cards {
		if !activeCaptureCard(c) {
			continue
		}
		active++
		if c.Priority > 0 {
			positions[c.Priority] = true
		}
		if needsDecision(c) && strings.TrimSpace(c.Prompt) == "" {
			warnings = append(warnings, c.ID+": state the decision in prompt")
		}
		if needsExample(c) && !hasExample(c) {
			warnings = append(warnings, c.ID+": keep the explanation and add a short concrete example")
		}
		if r.Headline != "" && strings.EqualFold(strings.TrimSpace(c.Title), strings.TrimSpace(r.Headline)) {
			warnings = append(warnings, c.ID+": the title repeats the headline. Name the specific task or exception")
		}
		visible := c.Impact
		switch c.Kind {
		case "behavior":
			visible = strings.Join([]string{c.Before, c.After, c.Impact}, " ")
		case "data":
			visible = strings.Join([]string{c.Existing, c.Stored, c.Impact}, " ")
		case "finding":
			visible = strings.Join([]string{c.Scenario, c.Failure, c.Prompt}, " ")
		}
		// Count the concise reading, including each effect's short line.
		firstRead := c.Title + " " + visible
		for _, claim := range c.Claims {
			if claim.Effect != "" {
				firstRead += " " + claim.Effect
			}
			if claim.Example {
				firstRead += " " + claim.Text
			}
		}
		for _, q := range r.Checks {
			if q.Card == c.ID && q.Gap != "" {
				firstRead += " " + q.Gap
				break
			}
		}
		if n := len(strings.Fields(firstRead)); n > 65 || len(strings.Fields(c.Title)) > 18 || len(strings.Fields(c.Impact)) > 32 || len(strings.Fields(visible)) > 45 {
			warnings = append(warnings, fmt.Sprintf("%s: shorten the first read (%d words). Keep all material effects, the concrete example and uncertainty. Move background into explanation", c.ID, n))
		}
	}
	// Identical controls are often intentional. Only question a match offered
	// as the main result or the specific frame of a changed visual state.
	main := mainCheck(r)
	for _, e := range r.Evidence {
		if e.Status != "verified" || e.Flaky || captureStale(&r, e.Scenario) {
			continue
		}
		mainResult := main != "" && slices.ContainsFunc(r.Checks, func(q OutcomeCheck) bool {
			return q.ID == main && q.Scenario == e.Scenario && q.Gap == ""
		})
		for i, shot := range e.Shots {
			if shot.New || shot.Before == "" || shot.After == "" || shot.ChangedPixels != 0 {
				continue
			}
			ref := fmt.Sprintf("%s#%d", e.Scenario, i+1)
			if (mainResult && len(e.Shots) == 1) || slices.ContainsFunc(r.VisualStates, func(s VisualState) bool { return s.Shot == ref }) {
				warnings = append(warnings, ref+": both screenshots look the same. Check that this shows the affected person's result. Explain an expected match or capture the changed state")
			}
		}
		if e.Text == nil {
			continue
		}
		if mainResult && e.Text.Before == e.Text.After {
			warnings = append(warnings, e.Scenario+": main check returned identical output. Explain an expected match or test the changed condition")
		}
		var linked []*Card
		for i := range r.Cards {
			c := &r.Cards[i]
			if activeCaptureCard(*c) && (slices.Contains(c.Evidence, e.ID) || slices.Contains(c.Scenarios, e.Scenario)) {
				linked = append(linked, c)
			}
		}
		if len(linked) < 2 && e.Kind != "command" {
			continue
		}
		for _, c := range linked {
			if !slices.ContainsFunc(c.Claims, func(claim Claim) bool {
				return claim.Status == "verified" && len(claim.Evidence) == 1 && claim.Evidence[0] == e.ID
			}) {
				warnings = append(warnings, c.ID+": summarize only this item's test result in a verified claim linked to "+e.ID)
			}
		}
	}
	if active > 1 {
		for i := 1; i <= active; i++ {
			if !positions[i] {
				warnings = append(warnings, "give all active cards consecutive priorities from 1 in reading order, placing decisions beside their context")
				break
			}
		}
	}
	return warnings
}
