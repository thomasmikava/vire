package vire

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReviewCaptureSetupKeepsProjectProtections(t *testing.T) {
	project := Config{
		Visible: []string{"views/**"},
		Masks:   []string{".personal-data"},
		Redact:  []string{"Private [0-9]+"},
		PassEnv: []string{"TEST_LOGIN_SECRET"},
	}
	var setup captureSetup
	if err := decode(strings.NewReader(`{
		"start": {"args":["node","app.mjs"]},
		"prepare": [{"args":["node","seed.mjs"]}],
		"masks": [".date"],
		"redact": ["synthetic [0-9]+"]
	}`), &setup); err != nil {
		t.Fatal(err)
	}
	effective, hash, err := applyCaptureSetup(project, "project", setup)
	if err != nil {
		t.Fatal(err)
	}
	if hash == "project" || !slices.Equal(effective.Start.Args, []string{"node", "app.mjs"}) ||
		len(effective.Prepare) != 1 || !slices.Equal(effective.Masks, []string{".personal-data", ".date"}) ||
		!slices.Equal(effective.Redact, []string{"Private [0-9]+", "synthetic [0-9]+"}) ||
		!slices.Equal(effective.PassEnv, project.PassEnv) || !slices.Equal(effective.Visible, project.Visible) {
		t.Fatalf("setup did not preserve project protections: %+v", effective)
	}
	for _, field := range []string{"database", "services", "passEnv", "visiblePaths"} {
		if _, _, err := applyCaptureSetup(project, "project", captureSetup{field: json.RawMessage("null")}); err == nil {
			t.Fatalf("review setup was allowed to override %s", field)
		}
	}
}

func TestApprovedReviewCaptureSetupCannotBeReplacedInPlace(t *testing.T) {
	s := newStore(repository{root: t.TempDir()}, "main")
	project, _, projectHash, err := configs(s.repo)
	if err != nil {
		t.Fatal(err)
	}
	scenario := Scenario{ID: "reservation", Kind: "web", Title: "Reservation", Route: "/"}
	r := Review{Scenarios: []Scenario{scenario}, VisualStates: []VisualState{{ID: "reservation", Title: "Reservation", Shot: "reservation#1"}}}
	plan := capturePlan{Image: "sha256:capture", Setup: captureSetup{"start": json.RawMessage(`{"args":["node","app.mjs"]}`)}}
	_, plan.ConfigHash, err = applyCaptureSetup(project, projectHash, plan.Setup)
	if err != nil {
		t.Fatal(err)
	}
	plan.ID, err = planID(plan.ConfigHash, plan.Image, r.Scenarios)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(s.dir, "capture-plan.json")
	if err := writeJSON(file, plan); err != nil {
		t.Fatal(err)
	}
	if state := captureReadiness(s, r, project, projectHash); state.NextAction != "approve" {
		t.Fatalf("setup is ready for approval even without project config: %+v", state)
	}
	if err := (reviewHub{}).approvePlan(s, plan.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := checkCapturePlan(s, r, plan); err != nil {
		t.Fatal(err)
	}
	changed := plan
	changed.Setup = captureSetup{"start": json.RawMessage(`{"args":["node","different.mjs"]}`)}
	if err := writeJSON(file, changed); err != nil {
		t.Fatal(err)
	}
	if err := checkCapturePlan(s, r, plan); err == nil {
		t.Fatal("the previous approval permitted a different startup command")
	}
}
