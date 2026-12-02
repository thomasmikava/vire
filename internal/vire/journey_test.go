package vire

import (
	"slices"
	"testing"
)

func TestUnmappedVisualStatesFlagsTheMissingAdminFlow(t *testing.T) {
	r := Review{
		Cards: []Card{{ID: "country-settings", Surface: "countries"}},
		VisualStates: []VisualState{
			{ID: "checkout", Cards: []string{"checkout"}, Shot: "checkout#1"},
			{ID: "country-edit", Cards: []string{"country-settings"}, Shot: "country-edit#1"},
			{ID: "country-add", Cards: []string{"country-settings"}, Shot: "country-add#1"},
		},
		Journeys: []Journey{{Role: "Student", Steps: []JourneyStep{{Shots: []string{"checkout#1"}}}}},
	}
	var missing []string
	for _, state := range unmappedVisualStates(r) {
		missing = append(missing, state.ID)
	}
	if !slices.Equal(missing, []string{"country-edit", "country-add"}) {
		t.Fatalf("want both admin states in the gap list, got %v", missing)
	}
	r.Journeys = append(r.Journeys, Journey{Role: "Admin", Steps: []JourneyStep{{Cards: []string{"country-settings"}}}})
	if missing := unmappedVisualStates(r); len(missing) > 0 {
		t.Fatalf("one admin step should cover both states, got %+v", missing)
	}

	r.Journeys = nil
	r.Flows = []Flow{{Nodes: []Node{{ID: "countries"}}}}
	if missing := unmappedVisualStates(r); len(missing) != 1 || missing[0].ID != "checkout" {
		t.Fatalf("the persisted product map should cover the country settings, got %+v", missing)
	}
}
