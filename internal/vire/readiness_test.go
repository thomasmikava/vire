package vire

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPartialScreenShowsObservedResultWithoutCompletingComparison(t *testing.T) {
	st := store{dir: t.TempDir()}
	sc := Scenario{ID: "repeat", Title: "Import again", Kind: "web", Route: "/import", BeforeUnavailable: "The old preview needs an unavailable service."}
	if err := validateScenario(sc); err != nil {
		t.Fatal(err)
	}
	invalid := sc
	invalid.AfterOnly = true
	if validateScenario(invalid) == nil {
		t.Fatal("missing before must not be a new state")
	}
	plan := capturePlan{ConfigHash: "config", Image: "test"}
	r := importReview()
	r.Commits = Commits{MergeBase: "base", Head: "head"}
	r.CaptureConfigID = digest([]byte(plan.ConfigHash + "\x00" + plan.Image))
	r.Scenarios = []Scenario{sc}
	after := sideResult{results: []result{{ID: sc.ID, Shots: []artifact{{Title: "Result", PNG: []byte(testSourcePNG(t, 3, 3))}}}}}
	e, err := pairEvidence(st, r, sc, sideResult{err: os.ErrPermission}, after, Config{})
	if err != nil || e.Status != "verified" || len(e.Shots) != 1 || e.Shots[0].New || e.Shots[0].Before != "" {
		t.Fatalf("unexpected observation %+v, %v", e, err)
	}
	r.Evidence = []Evidence{e}
	r.Cards[0].Scenarios = []string{sc.ID}
	r.VisualStates = []VisualState{{ID: "result", Title: sc.Title, Cards: []string{"import"}, Shot: "repeat#1"}}
	readiness := (reviewHub{}).captureReadiness(st, r, Config{}, "config")
	if readiness.Status != "draft" || len(readiness.Missing) != 1 || readiness.Missing[0].Reason != missingOriginalScreen {
		t.Fatalf("unexpected readiness %+v", readiness)
	}
	if len(pendingCaptureScenarios(r, r.Scenarios, Config{}, plan, readiness.Missing)) != 0 {
		t.Fatal("replaying a successful observation cannot supply the unavailable original")
	}
	if err := recordQuality(&r, Input{}); err == nil || !strings.Contains(err.Error(), "gap") {
		t.Fatalf("comparison must keep its gap, got %v", err)
	}
	r.Checks[0].Gap = sc.BeforeUnavailable
	r.Checks[0].Attempt = "Tried both preview builds."
	if err := recordQuality(&r, Input{}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(st.dir, e.Shots[0].After)); err != nil {
		t.Fatal(err)
	}
	readiness = (reviewHub{}).captureReadiness(st, r, Config{}, "config")
	if len(pendingCaptureScenarios(r, r.Scenarios, Config{}, plan, readiness.Missing)) != 1 {
		t.Fatal("a lost screenshot must be captured again")
	}
}

func TestNewScreenCaptureNeedsOnlyHead(t *testing.T) {
	st := store{dir: t.TempDir()}
	scenario := Scenario{ID: "receipt", Title: "New receipt", Kind: "web", Route: "/checkout", AfterOnly: true}
	commits := Commits{MergeBase: "base", Head: "head"}
	review := Review{Commits: commits, CaptureConfigID: "current"}
	png := []byte(testSourcePNG(t, 3, 3))
	before := sideResult{results: []result{{ID: scenario.ID, Shots: []artifact{{Title: "Checkout", Route: "/checkout", PNG: png}}}}}
	after := sideResult{results: []result{{ID: scenario.ID, Shots: []artifact{{Title: "Receipt", Route: "/receipt", PNG: png}}}}}
	evidence, err := pairEvidence(st, review, scenario, before, after, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if evidence.Status != "verified" || len(evidence.Shots) != 1 {
		t.Fatalf("expected one verified head capture, got %+v", evidence)
	}
	shot := evidence.Shots[0]
	if !shot.New || shot.Before != "" || shot.Highlight != "" || shot.AfterRoute != "/receipt" || !hasScreenshotFile(st, shot.After) {
		t.Fatalf("incorrect new screen capture: %+v", shot)
	}
	review.Evidence = []Evidence{evidence}
	requirement := screenshotRequirement{Scenario: scenario.ID, Frame: 1}
	if problem := screenshotProblem(st, review, requirement, true, true, false); problem != "" {
		t.Fatalf("new state should be ready: %s", problem)
	}
	if problem := screenshotProblem(st, review, requirement, true, false, false); problem == "" {
		t.Fatal("an existing state still needs the base screenshot")
	}
}

func TestCheckKeepsCheckoutWithNoScreenshotsInDraft(t *testing.T) {
	r := testRepo(t)
	t.Chdir(r.root)
	writeTest(t, r.root, ".vire/config.json", `{"version":1,"visiblePaths":["views/**"],"visualPaths":["views/**"]}`)
	writeTest(t, r.root, "views/checkout.html", "<p>Checkout</p>\n")
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "checkout")
	writeTest(t, r.root, "views/checkout.html", "<p>Choose your currency</p>\n")
	commitTest(t, r, "Add currency choice")
	_, hunks := snapshot(t, r, "checkout", "main")
	summary := "Customers can choose a payment currency."
	record := Input{Summary: &summary, Cards: []Card{{
		ID: "currency", Kind: "behavior", Title: "Choose a currency", Status: "inferred",
		Role: "Customer", Surface: "checkout", Trigger: "Open checkout", Before: "One currency",
		After: "Choose a currency", Hunks: []string{hunks[0].ID},
	}}}
	data, _ := json.Marshal(record)
	var out, stderr bytes.Buffer
	if code := Run([]string{"record", "--base", "main"}, bytes.NewReader(data), &out, &stderr); code != 0 {
		t.Fatalf("record: %s %s", &out, &stderr)
	}
	out.Reset()
	if code := Run([]string{"check"}, strings.NewReader(""), &out, &stderr); code != 2 {
		t.Fatalf("expected a draft to fail check, got %d: %s %s", code, &out, &stderr)
	}
	var checked struct {
		Missing   []Hunk
		Readiness CaptureReadiness
	}
	if err := json.Unmarshal(out.Bytes(), &checked); err != nil {
		t.Fatal(err)
	}
	if len(checked.Missing) != 0 || checked.Readiness.Status != "draft" || checked.Readiness.NextAction != "set-up" ||
		len(checked.Readiness.Missing) != 1 || checked.Readiness.Missing[0].Title != "Choose a currency" {
		t.Fatalf("expected exactly one missing screenshot state, with card coverage complete: %+v", checked)
	}
	out.Reset()
	stderr.Reset()
	if code := Run([]string{"check", "--coverage-only"}, strings.NewReader(""), &out, &stderr); code != 0 {
		t.Fatalf("coding coverage-only should pass: %s %s", &out, &stderr)
	}
}

func TestCaptureReadinessRequiresExactRealPairsAndKeepsUnchangedEvidence(t *testing.T) {
	r := testRepo(t)
	st := newStore(r, "checkout")
	c := Config{Version: 1, Visible: []string{"views/**"}, Start: Command{Args: []string{"node", "app.mjs"}}}
	writeTest(t, r.root, ".vire/config.json", `{"version":1,"visiblePaths":["views/**"],"start":{"args":["node","app.mjs"]}}`)
	_, _, configHash, err := configs(r)
	if err != nil {
		t.Fatal(err)
	}
	commits := Commits{MergeBase: "base-commit", Head: "head-commit"}
	state := VisualState{ID: "currency", Title: "Choose currency", Cards: []string{"checkout"}, Shot: "checkout#2"}
	scenario := Scenario{ID: "checkout", Kind: "web", Title: "Checkout", Route: "/checkout"}
	plan := capturePlan{Image: "sha256:capture", ConfigHash: configHash}
	plan.ID, err = planID(configHash, plan.Image, []Scenario{scenario})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(st.dir, "capture-plan.json"), plan); err != nil {
		t.Fatal(err)
	}
	hunks := []Hunk{{ID: "visual-1", Path: "views/checkout.html", UserVisible: true}}
	review := Review{Summary: "Customers can choose currency.", Round: 1, Commits: commits, Scenarios: []Scenario{scenario},
		Cards:        []Card{{ID: "checkout", Kind: "behavior", Title: "Checkout", Hunks: []string{"visual-1"}, Round: 1, Change: "new"}},
		VisualStates: []VisualState{state}, CaptureConfigID: digest([]byte(configHash + "\x00" + plan.Image))}
	syncVisualChanges(&review, hunks, c)
	if result := captureReadiness(st, review, c, configHash); result.Status != "draft" || result.NextAction != "approve" ||
		len(result.Missing) != 1 || result.Missing[0].Scenario != "checkout" {
		t.Fatalf("uncaptured scenario should ask to approve the plan: %+v", result)
	}
	if err := (reviewHub{}).approvePlan(st, plan.ID, false); err != nil {
		t.Fatal(err)
	}
	if result := captureReadiness(st, review, c, configHash); result.NextAction != "capture" {
		t.Fatalf("approved first capture should offer to run: %+v", result)
	}
	before, err := storePNG(st, []byte(testSourcePNG(t, 2, 2)))
	if err != nil {
		t.Fatal(err)
	}
	after, err := storePNG(st, []byte(testSourcePNG(t, 3, 3)))
	if err != nil {
		t.Fatal(err)
	}
	review.Evidence = []Evidence{{ID: "capture:checkout", Scenario: scenario.ID, Kind: "web", Status: "verified",
		Base: commits.MergeBase, Head: commits.Head, Shots: []Shot{{Before: before, After: after}}}}
	if result := captureReadiness(st, review, c, configHash); result.Status != "draft" || result.NextAction != "retry" {
		t.Fatalf("frame one should not satisfy frame two: %+v", result)
	}
	review.Evidence[0].Shots = append(review.Evidence[0].Shots, Shot{Before: before, After: after})
	for _, status := range []struct {
		name string
		edit func(*Review)
		want string
	}{
		{"paired", func(*Review) {}, "ready"},
		{"fixture instead of runner", func(r *Review) { r.Evidence[0].ID = "fixture" }, "draft"},
		{"flaky", func(r *Review) { r.Evidence[0].Flaky = true }, "draft"},
		{"stale", func(r *Review) { r.CaptureDirty = []string{scenario.ID} }, "draft"},
		{"unrelated new head", func(r *Review) { r.Round++; r.Commits.Head = "second-head" }, "ready"},
		{"changed linked card", func(r *Review) { r.Round++; r.Cards[0].Round++; r.Commits.Head = "second-head" }, "draft"},
		{"rebased", func(r *Review) { r.Commits.MergeBase = "second-base" }, "draft"},
	} {
		t.Run(status.name, func(t *testing.T) {
			updated := review
			updated.Evidence = append([]Evidence{}, review.Evidence...)
			updated.Cards = append([]Card{}, review.Cards...)
			status.edit(&updated)
			if got := captureReadiness(st, updated, c, configHash); got.Status != status.want {
				t.Fatalf("want %s, got %+v", status.want, got)
			}
		})
	}
	if err := os.Remove(filepath.Join(st.dir, before)); err != nil {
		t.Fatal(err)
	}
	if result := captureReadiness(st, review, c, configHash); result.Status != "draft" {
		t.Fatalf("deleted screenshot should be discovered: %+v", result)
	}
}

func TestCaptureWaiverIsExplicitAndAppliesOnlyToTheSameSnapshot(t *testing.T) {
	repo := testRepo(t)
	st := newStore(repo, "feature")
	_, err := st.update(func(r *Review) error {
		r.Round = 1
		r.Commits = Commits{MergeBase: "base", Head: "snapshot-one"}
		r.Summary = "Changed screens."
		r.VisualStates = []VisualState{{ID: "checkout", Title: "Checkout"}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	post := func(body, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/capture-waiver", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		out := httptest.NewRecorder()
		reviewHub{}.serveReview(out, req, st, "capture-waiver", "http://review.test")
		return out
	}
	saved, err := st.read()
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"scope": st.reviewReadiness(saved).Scope, "reason": "The test checkout is offline."})
	if got := post(string(body), "http://third-party.test"); got.Code != 403 {
		t.Fatalf("wrong origin: %d %s", got.Code, got.Body.String())
	}
	if got := post(`{"scope":"old","reason":"Valid reason"}`, "http://review.test"); got.Code != 409 {
		t.Fatalf("wrong scope: %d %s", got.Code, got.Body.String())
	}
	if err := decode(strings.NewReader(`{"captureWaiver":{"reason":"Skip it"}}`), &Input{}); err == nil {
		t.Fatal("record silently accepted an author-provided waiver")
	}
	if got := post(string(body), "http://review.test"); got.Code != 204 {
		t.Fatalf("waiver was rejected: %d %s", got.Code, got.Body.String())
	}
	saved, err = st.read()
	if err != nil {
		t.Fatal(err)
	}
	if got := st.reviewReadiness(saved); got.Status != "waived" || got.Waiver.Reason != "The test checkout is offline." || len(got.Missing) != 1 {
		t.Fatalf("expected visible reason and missing evidence after waiver: %+v", got)
	}
	saved.Commits.Head = "snapshot-two"
	if got := st.reviewReadiness(saved); got.Status != "draft" || got.Waiver != nil {
		t.Fatalf("waiver leaked into another snapshot: %+v", got)
	}
}

func TestLegacyVisualInferenceLeavesAPIOnlyAndTestFilesReady(t *testing.T) {
	st := newStore(testRepo(t), "api")
	c := Config{Visible: []string{"**"}}
	hunks := []Hunk{
		{ID: "1", Path: "api/routes.ts", UserVisible: true},
		{ID: "2", Path: "ui/checkout.test.tsx", UserVisible: true},
		{ID: "3", Path: "api/fixtures/example.html", UserVisible: true},
		{ID: "email", Path: "templates/email/message.html", UserVisible: true},
	}
	review := Review{Summary: "Updated API response.", Scenarios: []Scenario{{ID: "response", Kind: "http", Route: "/api", Title: "API response"}}}
	syncVisualChanges(&review, hunks, c)
	if result := captureReadiness(st, review, c, "test-config"); result.Status != "ready" {
		t.Fatalf("API-only changes should not require screenshots: %+v", result)
	}
	hunks = append(hunks, Hunk{ID: "4", Path: "views/user-view.tsx", UserVisible: true})
	syncVisualChanges(&review, hunks, c)
	if result := captureReadiness(st, review, c, "test-config"); result.Status != "draft" ||
		len(result.Missing) != 1 || result.Missing[0].Path != "views/user-view.tsx" {
		t.Fatalf("legacy config should recognize the visible React component: %+v", result)
	}
	c.Visual = []string{}
	syncVisualChanges(&review, hunks, c)
	if result := captureReadiness(st, review, c, "test-config"); result.Status != "ready" {
		t.Fatalf("explicit empty visualPaths should disable inference: %+v", result)
	}
}
