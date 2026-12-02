package vire

import (
	"strings"
	"testing"
)

func TestReviewOverviewRoundAndGroupValidation(t *testing.T) {
	r := Review{
		Commits: Commits{Head: "first"},
		Cards:   []Card{{ID: "tax"}, {ID: "address"}},
	}
	overview := &ReviewOverview{Verified: []string{" Amounts were checked. "}, Gaps: []string{"No mobile capture yet."}}
	groups := []ReviewGroup{
		{ID: "ordering", Title: "Ordering", Cards: []string{"tax", "address"}},
		{ID: "setup", Title: "Setup", Table: &ReviewTable{Columns: []string{"Country", "Tax"}, Rows: [][]string{{"US", "At checkout"}}}},
	}
	if err := applyReviewOverview(&r, overview, &groups); err != nil {
		t.Fatal(err)
	}
	if r.Overview.Verified[0] != "Amounts were checked." || len(r.Groups) != 2 || r.Groups[1].Cards == nil {
		t.Fatalf("unexpected saved overview or groups: %#v %#v", r.Overview, r.Groups)
	}

	for _, invalid := range []struct {
		groups []ReviewGroup
		error  string
	}{
		{[]ReviewGroup{{ID: "one", Title: "One", Cards: []string{"missing"}}}, "unknown card"},
		{[]ReviewGroup{{ID: "one", Title: "One", Cards: []string{"tax"}}, {ID: "two", Title: "Two", Cards: []string{"tax"}}}, "already in group"},
		{[]ReviewGroup{{ID: "one", Title: "One", Table: &ReviewTable{
			Columns: []string{"Country", "Tax"}, Rows: [][]string{{"US"}},
		}}}, "row 1 has 1 cells"},
	} {
		if err := applyReviewOverview(&r, nil, &invalid.groups); err == nil || !strings.Contains(err.Error(), invalid.error) {
			t.Fatalf("expected %q, got %v", invalid.error, err)
		}
	}

	syncReview(&r, Commits{Head: "second"}, nil, nil, nil, false)
	if r.Overview != nil || len(r.Groups) != 2 {
		t.Fatalf("new revision needs refreshed evidence notes and should keep the groups: %#v %#v", r.Overview, r.Groups)
	}
}
