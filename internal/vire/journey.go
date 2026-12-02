package vire

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var effectKinds = []string{"api", "data", "message", "other"}

// Report known changed screens that a reviewer cannot reach from a saved flow.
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
