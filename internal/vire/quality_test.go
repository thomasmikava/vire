package vire

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func importReview() Review {
	return Review{
		Headline: "Import a file twice without duplicating rows", Summary: "A repeat import skips rows already saved.", Ticket: Ticket{Found: true, Reference: "spec.md"},
		Cards:       []Card{{ID: "import", Kind: "behavior", Priority: 1, Role: "Operator", Surface: "CLI", Title: "Skip rows already saved", Trigger: "Run the import again", Before: "Rows were added twice.", After: "Existing rows are skipped.", Hunks: []string{"h"}, Status: "inferred", Scenarios: []string{"once", "repeat"}}},
		Checks:      []OutcomeCheck{{ID: "unique", Card: "import", Question: "What remains after the second import?", Scenario: "repeat"}},
		Scenarios:   []Scenario{{ID: "once", Kind: "command", Title: "Import once"}, {ID: "repeat", Kind: "command", Title: "Repeat import"}},
		Evidence:    []Evidence{{ID: "capture:once", Scenario: "once", Status: "verified"}, {ID: "capture:repeat", Scenario: "repeat", Status: "verified"}},
		Independent: []Finding{{Key: "rows", Card: "import", Title: "Skip duplicates", Hunks: []string{"h"}, Check: "unique"}},
	}
}

func verifiedImport() Review {
	r := importReview()
	c := &r.Cards[0]
	applyCaptured(&r, c)
	c.Status = "verified"
	c.Claims = []Claim{{Text: "Two imports left just one copy.", Answers: "unique", Example: true, Status: "verified", Evidence: []string{"capture:repeat"}}}
	return r
}

func TestControlCannotVerifyASeparateOutcome(t *testing.T) {
	r := importReview()
	c := &r.Cards[0]
	applyCaptured(&r, c)
	if c.Status != "inferred" || len(c.Evidence) != 2 {
		t.Fatalf("unexpected status after capture: %+v", c)
	}
	c.Claims = []Claim{{Text: "The first import saved the row.", Status: "verified", Evidence: []string{"capture:once"}}}
	if err := recordQuality(&r, Input{}); err != nil {
		t.Fatal(err)
	}
	if q := assessQuality(r, CaptureReadiness{}); !strings.Contains(strings.Join(q.Issues, " "), "second import") {
		t.Fatalf("control satisfied the question: %+v", q)
	}
	c.Claims[0].Answers = "unique"
	if recordQuality(&r, Input{}) == nil {
		t.Fatal("accepted a control as a direct answer")
	}
	c.Claims[0].Answers = ""
	c.Status = "verified"
	if recordQuality(&r, Input{}) == nil {
		t.Fatal("card was credited from its supporting fact")
	}
	c.Status = "inferred"
	r.Checks[0].Gap = "Only the first import was tested."
	r.Checks[0].Attempt = "The fixture cannot retain data between imports."
	r.FinalPass = &FinalPass{Revision: reportRevision(r)}
	if q := assessQuality(r, CaptureReadiness{}); q.Status != "limited" || len(q.Limits) != 1 {
		t.Fatalf("gap went missing: %+v", q)
	}
}

func TestQualityBindsToContentNotProgress(t *testing.T) {
	r := verifiedImport()
	if err := recordQuality(&r, Input{}); err != nil {
		t.Fatal(err)
	}
	q := assessQuality(r, CaptureReadiness{})
	if len(q.Issues) != 0 || q.Status != "pending" || q.FinalPass != "pending" {
		t.Fatalf("unread report: %+v", q)
	}
	in := Input{FinalPass: &FinalPass{Revision: q.Revision}}
	if err := recordQuality(&r, in); err != nil {
		t.Fatal(err)
	}
	r.Feedback = []Feedback{{Card: "import", Text: "A private question"}}
	r.ReviewedItems = map[string]int{"import": 1}
	r.ReviewedRound = 1
	r.FileViews = map[string]string{"a": "abc"}
	if q := assessQuality(r, CaptureReadiness{}); q.Status != "complete" {
		t.Fatalf("progress invalidated reading: %+v", q)
	}
	r.Cards[0].After = "A different claim"
	if recordQuality(&r, in) == nil || assessQuality(r, CaptureReadiness{}).FinalPass != "pending" {
		t.Fatal("accepted superseded reading")
	}
	r = verifiedImport()
	r.Evidence[1].Flaky = true
	if answered(&r, r.Cards[0], r.Checks[0]) {
		t.Fatal("accepted flaky answer")
	}
	r.Evidence[1].Flaky = false
	r.CaptureDirty = []string{"repeat"}
	invalidateStaleCaptures(&r)
	applyCaptured(&r, &r.Cards[0])
	if r.Cards[0].Status == "verified" || r.Cards[0].Claims[0].Status == "verified" || answered(&r, r.Cards[0], r.Checks[0]) {
		t.Fatal("stale answer survived")
	}
}

func TestChecksSurviveIncrementalEditsAndReconcileFindings(t *testing.T) {
	r := verifiedImport()
	hunks := []Hunk{{ID: "h", Path: "import.go"}}
	c := r.Cards[0]
	if err := validateCard(&c, &r, lookupHunks(hunks)); err != nil {
		t.Fatal(err)
	}
	r.Cards[0] = c
	c.Status = "inferred"
	if err := applyRecord(&r, Input{Cards: []Card{c}}, hunks); err != nil {
		t.Fatal(err)
	}
	if len(r.Checks) != 1 || len(r.CaptureDirty) > 0 || !answered(&r, r.Cards[0], r.Checks[0]) {
		t.Fatal("correcting the scope of a claim invalidated the run")
	}
	for _, change := range []func(*Review){
		func(r *Review) { r.Independent[0].Card = "absent" },
		func(r *Review) { r.Independent[0].Check = "absent" },
		func(r *Review) { r.Independent[0].Hunks = []string{"other"} },
		func(r *Review) { r.TodoHunks = []string{"h"} },
		func(r *Review) { r.Checks = nil },
		func(r *Review) { r.Cards[0].Watch = "existing"; r.Cards[0].Claims[0].Example = false },
		func(r *Review) { r.Ticket = Ticket{} },
		func(r *Review) { r.Scenarios[1].AfterOnly = true; r.Scenarios[1].Kind = "web" },
	} {
		r := verifiedImport()
		change(&r)
		r.FinalPass = &FinalPass{Revision: reportRevision(r)}
		if got := assessQuality(r, CaptureReadiness{}); got.Status != "pending" || len(got.Issues) == 0 {
			t.Fatalf("check did not catch an omission: %+v", got)
		}
	}
	r.Scenarios[1].Kind = "web"
	r.Scenarios[1].AfterOnly = true
	r.Checks[0].NewState = "The import screen was introduced in this change."
	if err := recordQuality(&r, Input{}); err != nil {
		t.Fatal(err)
	}
	if q := assessQuality(r, CaptureReadiness{}); len(q.Issues) != 0 {
		t.Fatalf("new screen: %+v", q)
	}
	r.TodoHunks = []string{"h"}
	r.FinalPass = &FinalPass{Revision: reportRevision(r), Unavailable: "No independent agent is available."}
	if q := assessQuality(r, CaptureReadiness{}); q.Status != "limited" || q.FinalPass != "unavailable" {
		t.Fatalf("unavailable pass: %+v", q)
	}
}

func TestFinalCheckCLIAndCoverageHookAreSeparate(t *testing.T) {
	repo := testRepo(t)
	writeTest(t, repo.root, "tool.txt", "one\n")
	commitTest(t, repo, "base")
	gitTest(t, repo, "switch", "-c", "import")
	writeTest(t, repo.root, "tool.txt", "two\n")
	commitTest(t, repo, "change")
	t.Chdir(repo.root)
	call := func(want int, input any, args ...string) []byte {
		t.Helper()
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		var out, errs bytes.Buffer
		if code := Run(args, bytes.NewReader(data), &out, &errs); code != want {
			t.Fatalf("%v returned %d: %s %s", args, code, errs.String(), out.String())
		}
		return out.Bytes()
	}
	var diff struct {
		Hunks []Hunk `json:"hunks"`
	}
	if err := json.Unmarshal(call(0, nil, "diff", "--branch", "import"), &diff); err != nil || len(diff.Hunks) != 1 {
		t.Fatalf("diff: %v", err)
	}
	h := diff.Hunks[0].ID
	record := importReview()
	c := record.Cards[0]
	c.Hunks = []string{h}
	c.Scenarios = nil
	record.Checks[0].Scenario = ""
	record.Checks[0].Gap = "This machine lacks the import tool."
	record.Checks[0].Attempt = "Neither revision could start the importer."
	record.Independent[0].Hunks = []string{h}
	call(0, Input{Headline: &record.Headline, Summary: &record.Summary, Ticket: &record.Ticket, Checks: &record.Checks, Cards: []Card{c}, Independent: record.Independent, IndependentHunks: []string{h}}, "record")
	if bytes.Contains(call(0, nil, "check", "--coverage-only"), []byte("quality")) {
		t.Fatal("coverage check acquired review requirements")
	}
	var output struct {
		Quality qualityReport `json:"quality"`
	}
	if err := json.Unmarshal(call(2, nil, "check", "--final"), &output); err != nil || output.Quality.Revision == "" {
		t.Fatalf("missing revision: %v", err)
	}
	pass := Input{FinalPass: &FinalPass{Revision: output.Quality.Revision}}
	call(0, pass, "record")
	if err := json.Unmarshal(call(0, nil, "check", "--final"), &output); err != nil || output.Quality.Status != "limited" {
		t.Fatalf("final: %+v %v", output, err)
	}
	call(0, map[string]any{"summary": "A revised explanation."}, "record")
	call(2, nil, "check", "--final")
	call(1, pass, "record")
}

func TestChangedReplayRetiresItsInterpretation(t *testing.T) {
	r := verifiedImport()
	same := r.Evidence[1]
	invalidateChangedResults(&r, []Evidence{same})
	if !answered(&r, r.Cards[0], r.Checks[0]) {
		t.Fatal("identical result lost its interpretation")
	}
	different := same
	different.Text = &CapturedText{After: "Unexpected result"}
	invalidateChangedResults(&r, []Evidence{different})
	r.Evidence[1] = different
	r.CaptureDirty = nil
	applyCaptured(&r, &r.Cards[0])
	if r.Cards[0].Status == "verified" || r.Cards[0].Claims[0].Status == "verified" || answered(&r, r.Cards[0], r.Checks[0]) {
		t.Fatal("new result inherited an old answer")
	}
}

func TestProofPlanValidationAndDraftPromotion(t *testing.T) {
	for _, modify := range []func(*Review){
		func(r *Review) { r.Checks[0].Question = " " },
		func(r *Review) { r.Checks[0].Card = "other" },
		func(r *Review) { r.Checks[0].Scenario = "unknown" },
		func(r *Review) { r.Checks[0].Scenario = "" },
		func(r *Review) { r.Checks[0].NewState = "no previous state" },
		func(r *Review) { r.Checks = append(r.Checks, r.Checks[0]) },
		func(r *Review) {
			r.Checks[0].Gap = "the second import was never attempted"
			r.Cards[0].Status = "inferred"
		},
	} {
		r := verifiedImport()
		modify(&r)
		if err := recordQuality(&r, Input{}); err == nil {
			t.Fatal("invalid record accepted")
		}
	}
	draft := verifiedImport()
	for i := range draft.Scenarios {
		draft.Scenarios[i].Command.Args = []string{"import"}
	}
	var saved Review
	if err := promoteDraft(&saved, draft, []Hunk{{ID: "h", Path: "import.go"}}); err != nil {
		t.Fatal(err)
	}
	if len(saved.Checks) != 1 || saved.Cards[0].Status == "verified" || saved.Cards[0].Claims[0].Answers != "" || draft.Cards[0].Claims[0].Status != "verified" {
		t.Fatal("draft should carry the plan without transferring answers or mutating the source")
	}
}

func TestMainQuestionFollowsReadingOrderAndRequiresAttempt(t *testing.T) {
	r := verifiedImport()
	r.Cards[0].Priority = 2
	r.Cards = append(r.Cards, Card{ID: "preview", Kind: "behavior", Priority: 1, Status: "inferred"})
	r.Checks = append(r.Checks, OutcomeCheck{ID: "rows", Card: "preview", Question: "Are rows visible before committing?", Gap: "Preview was not tested."})
	q := assessQuality(r, CaptureReadiness{})
	if q.Main == nil || q.Main.Check != "rows" || q.Main.Status != "pending" || len(q.Issues) != 1 || !strings.Contains(q.Issues[0], "attempt") {
		t.Fatalf("credited another item's success: %+v", q)
	}
	r.Checks[1].Attempt = "Preview requires a display and the runner is headless."
	r.FinalPass = &FinalPass{Revision: reportRevision(r)}
	q = assessQuality(r, CaptureReadiness{})
	if q.Status != "limited" || q.Main.Status != "limited" || len(q.Issues) != 0 {
		t.Fatalf("explained gap not retained: %+v", q)
	}
	r.Cards[0].Priority = 1
	r.Cards[1].Priority = 2
	q = assessQuality(r, CaptureReadiness{})
	if q.Main.Check != "unique" || q.Main.Status != "verified" || q.FinalPass != "pending" {
		t.Fatalf("order did not update the primary result: %+v", q)
	}
}

func TestIndirectScreenNeedsVisualState(t *testing.T) {
	r := verifiedImport()
	r.Independent[0].Screen = true
	q := assessQuality(r, CaptureReadiness{Status: "ready"})
	if len(q.Issues) != 1 || !strings.Contains(q.Issues[0], "visualStates") {
		t.Fatalf("command incorrectly covered a screen: %+v", q)
	}
	r.VisualStates = []VisualState{{ID: "list", Title: "Rows after import", Cards: []string{"import"}}}
	req := screenshotRequirements(r, nil, nil)
	if len(req) != 1 || req[0].Card != "import" {
		t.Fatalf("indirect screen did not require capture: %+v", req)
	}
	if q := assessQuality(r, CaptureReadiness{Status: "draft"}); len(q.Issues) != 1 || !strings.Contains(q.Issues[0], "missing") {
		t.Fatalf("missing image was overlooked: %+v", q)
	}
}

func TestFirstReadIncludesExampleAndFirstGap(t *testing.T) {
	r := importReview()
	r.Cards[0].Claims = []Claim{{Text: strings.Repeat("detail ", 30), Example: true, Status: "inferred"}}
	r.Checks[0].Gap = strings.Repeat("uncertainty ", 30)
	if w := briefingWarnings(r); len(w) != 1 || !strings.Contains(w[0], "shorten") {
		t.Fatalf("missed an overly long example and gap: %v", w)
	}
	r.Checks = append([]OutcomeCheck{{ID: "other", Card: "import", Gap: "Check the second file."}}, r.Checks...)
	if w := briefingWarnings(r); len(w) != 0 {
		t.Fatalf("counted text in Details: %v", w)
	}
}

func TestBriefingWarnsOnlyForIdenticalOutcomeNotSetup(t *testing.T) {
	r := verifiedImport()
	r.Evidence[0].Text = &CapturedText{Before: "1", After: "1"}
	e := &r.Evidence[1]
	e.Text = &CapturedText{Before: "2", After: "2"}
	r.Cards[0].Claims = append(r.Cards[0].Claims, Claim{Status: "verified", Text: "First import left one row.", Evidence: []string{"capture:once"}})
	if w := briefingWarnings(r); len(w) != 1 || !strings.Contains(w[0], "identical output") {
		t.Fatalf("only the main comparison warrants a warning: %v", w)
	}
	e.Kind, e.Text = "web", nil
	e.Shots = []Shot{{Before: "p", After: "p"}, {Before: "q", After: "r", ChangedPixels: 45}}
	r.VisualStates = []VisualState{{ID: "result", Shot: "repeat#2", Cards: []string{"import"}}}
	if w := briefingWarnings(r); len(w) != 0 {
		t.Fatalf("unrelated setup frame flagged: %v", w)
	}
	r.VisualStates[0].Shot = "repeat#1"
	if w := briefingWarnings(r); len(w) != 1 || !strings.Contains(w[0], "repeat#1") {
		t.Fatalf("missing comparison hint: %v", w)
	}
	e.Flaky = true
	if w := briefingWarnings(r); len(w) != 0 {
		t.Fatalf("a failed capture is not proof of an identical result: %v", w)
	}
}

func TestLinkingMoreCoveragePreservesOnlyCurrentCaptures(t *testing.T) {
	hunks := []Hunk{{ID: "h", Path: "import.go"}, {ID: "caller", Path: "app.go"}}
	makeReview := func() Review {
		r := verifiedImport()
		r.Commits = Commits{Head: "current", MergeBase: "base"}
		r.CaptureConfigID = "config"
		for i := range r.Evidence {
			r.Evidence[i].Base = "base"
			r.Evidence[i].Head = "current"
		}
		if err := validateCard(&r.Cards[0], &r, lookupHunks(hunks)); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := makeReview()
	expanded := r.Cards[0]
	expanded.Hunks = []string{"h", "caller"}
	extra := expanded
	extra.ID = "reader"
	extra.Scenarios = []string{"repeat"}
	extra.Claims, extra.Evidence, extra.Status = nil, nil, "inferred"
	if err := applyRecord(&r, Input{Cards: []Card{expanded, extra}}, hunks); err != nil {
		t.Fatal(err)
	}
	if len(r.CaptureDirty) > 0 || !answered(&r, r.Cards[0], r.Checks[0]) || r.Cards[1].Status != "inferred" || len(r.Cards[1].Claims) > 0 {
		t.Fatalf("unexpected reuse after relinking: %+v", r)
	}
	for _, change := range []func(*Review){
		func(r *Review) { r.Evidence[1].Head = "earlier" },
		func(r *Review) { r.Evidence[1].Base = "other" },
		func(r *Review) { r.Evidence[1].Flaky = true },
		func(r *Review) { r.Evidence[1].Status = "unverified" },
		func(r *Review) { r.CaptureConfigID = "" },
		func(r *Review) { r.Evidence = nil },
	} {
		r := makeReview()
		change(&r)
		if err := applyRecord(&r, Input{Cards: []Card{extra}}, hunks); err != nil {
			t.Fatal(err)
		}
		if !captureStale(&r, "repeat") || r.Cards[0].Status == "verified" {
			t.Fatal("reused a noncurrent capture")
		}
	}
	r = makeReview()
	edited := r.Scenarios[1]
	edited.Command.Args = []string{"import", "other.csv"}
	if err := applyRecord(&r, Input{Scenarios: []Scenario{edited}, Cards: []Card{extra}}, hunks); err != nil {
		t.Fatal(err)
	}
	if !captureStale(&r, "repeat") || r.Cards[0].Status == "verified" {
		t.Fatal("reused capture after scenario edit")
	}
}
