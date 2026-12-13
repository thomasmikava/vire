package vire

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadingDepthKeepsEffectsAndEvidenceOnOneCard(t *testing.T) {
	hunks := []Hunk{{ID: "h", Path: "import.go"}}
	r := verifiedImport()
	r.Cards[0].Revision = 1
	if err := validateCard(&r.Cards[0], &r, lookupHunks(hunks)); err != nil {
		t.Fatal(err)
	}
	card := r.Cards[0]
	card.Explanation = "The import compares each row's external ID with previously saved rows."
	effect := Claim{Effect: "The second run also skips the welcome message.", Text: "A repeated import of one contact sent one email in total.", Status: "verified", Evidence: []string{"capture:repeat"}}
	card.Claims = append(card.Claims, effect)
	if err := applyRecord(&r, Input{Cards: []Card{card}}, hunks); err != nil {
		t.Fatal(err)
	}
	if len(r.Cards) != 1 || r.Cards[0].Explanation != card.Explanation || r.Cards[0].Claims[1].Effect != effect.Effect {
		t.Fatalf("lost authored depth: %+v", r.Cards)
	}
	r.ReviewedItems = map[string]int{card.ID: r.Cards[0].Revision}
	r.FinalPass = &FinalPass{Revision: reportRevision(r)}
	card.Explanation += " Rows with no ID are skipped."
	if err := applyRecord(&r, Input{Cards: []Card{card}}, hunks); err != nil {
		t.Fatal(err)
	}
	if r.ReviewedItems[card.ID] != 0 || assessQuality(r, CaptureReadiness{}).FinalPass != "pending" || len(r.CaptureDirty) != 0 {
		t.Fatal("rewriting an explanation must reopen review without rerunning the test")
	}
	for _, bad := range []Claim{
		{Effect: "Two lines\nare here", Text: "More", Status: "inferred"},
		{Effect: "Another effect", Text: "More", Status: "inferred", Example: true},
		{Effect: "Also", Text: "Also", Status: "inferred"},
		{Effect: "Seen", Text: "More", Status: "verified"},
	} {
		card.Claims = []Claim{bad}
		if err := validateCard(&card, &r, lookupHunks(hunks)); err == nil {
			t.Fatalf("invalid secondary effect accepted: %+v", bad)
		}
	}
	r.CaptureDirty = []string{"repeat"}
	invalidateStaleCaptures(&r)
	if cl := r.Cards[0].Claims[1]; cl.Status == "verified" || cl.Effect != effect.Effect {
		t.Fatalf("stale effect retained a test claim or lost its summary: %+v", cl)
	}
}

func TestConciseLengthCountsSecondaryEffectsOnlyOnce(t *testing.T) {
	r := verifiedImport()
	long := strings.Repeat("word ", 65)
	r.Cards[0].Explanation = long
	r.Cards[0].Claims = append(r.Cards[0].Claims, Claim{Effect: "One message goes out.", Text: long, Status: "inferred"})
	if warnings := briefingWarnings(r); len(warnings) != 0 {
		t.Fatalf("counted the expanded explanation: %v", warnings)
	}
	r.Cards[0].Claims[1].Effect = long
	if warnings := briefingWarnings(r); len(warnings) != 1 || !strings.Contains(warnings[0], "shorten") {
		t.Fatalf("missed the long effect after an example: %v", warnings)
	}
}

func TestBriefingCardsAndScreenCoverageWithoutDiagram(t *testing.T) {
	r := Review{Round: 1}
	c := Card{ID: "access", Kind: "finding", Title: "A member loses access", Impact: "The link stops working",
		Scenario: "Cancel a booking", Expected: "Keep the link", Failure: "No link", Prompt: "Restore it?", Hunks: []string{"h"},
		Scenarios: []string{"booking"}, Example: &ReviewTable{Columns: []string{"Before", "Now"}, Rows: [][]string{{"Open", "Closed"}}}}
	in := Input{Cards: []Card{c}, Scenarios: []Scenario{{ID: "booking", Title: "Booking", Kind: "web", Route: "/"}},
		VisualStates: &[]VisualState{{ID: "link", Title: "Open link", Shot: "booking#1", Cards: []string{c.ID}}}}
	hunks := []Hunk{{ID: "h", Path: "booking.html", UserVisible: true}}
	if err := applyRecord(&r, in, hunks); err != nil {
		t.Fatal(err)
	}
	if len(unmappedVisualStates(r)) != 0 || len(briefingWarnings(r)) != 0 || len(missingCoverage(r, hunks)) != 0 {
		t.Fatal("the recorded card should be reachable directly")
	}
	r.Journeys = []Journey{{ID: "first", Steps: []JourneyStep{{ID: "change", Title: "Open", Cards: []string{"access"}}}}}
	r.Journeys = append(r.Journeys, Journey{ID: "second", Steps: r.Journeys[0].Steps})
	if len(briefingWarnings(r)) < 3 {
		t.Fatal("expected warnings about repeated single steps and missing explanation")
	}
	c.Watch = "bogus"
	if err := validateCard(&c, &r, lookupHunks(hunks)); err == nil {
		t.Fatal("unknown highlight accepted")
	}
	c.Watch = ""
	c.Example.Rows[0] = []string{"one"}
	if err := validateCard(&c, &r, lookupHunks(hunks)); err == nil {
		t.Fatal("example with missing column accepted")
	}
}

func TestBriefingWarningsCheckTheVisibleExplanation(t *testing.T) {
	context := strings.Repeat("background ", 22)
	r := Review{Headline: "Members can cancel", Summary: context + context, Cards: []Card{
		{ID: "cancel", Kind: "behavior", Title: "Members can cancel", Before: context, After: context, Impact: "Seats reopen immediately.", Priority: 1},
		{ID: "refund", Kind: "finding", Title: "Payment may be lost", Scenario: context, Failure: context, Prompt: "Refund the fee?", Priority: 2},
	}}
	warnings := strings.Join(briefingWarnings(r), "\n")
	for _, want := range []string{"shorten the summary", "cancel: the title repeats", "cancel: shorten", "refund: shorten", "refund: keep the explanation"} {
		if !strings.Contains(warnings, want) {
			t.Errorf("missing %q in %s", want, warnings)
		}
	}
	r.Summary = "Members cancel from booking history. Their seats immediately become available."
	r.Cards[0].Title, r.Cards[0].After = "Cancel from booking history", "Select Cancel."
	r.Cards[1].Claims = []Claim{{Text: "A member could lose the $20 fee.", Status: "inferred", Example: true}}
	r.Cards[1].Failure, r.Cards[1].Expected = "No refund arrives.", context+context
	if warnings := briefingWarnings(r); len(warnings) != 0 {
		t.Errorf("supporting detail should not count against the opening explanation: %v", warnings)
	}
}

func TestWholeReviewQuestionsAreSeparateAndBoundToRound(t *testing.T) {
	s := inboxReview(t, t.TempDir(), "topic")
	q := Feedback{Action: "question", Card: reviewQuestion, Revision: 1, Text: "Who is affected?"}
	for _, bad := range []Feedback{
		{Action: "suggest", Card: reviewQuestion, Revision: 1, Text: "Change it"},
		{Action: "question", Card: reviewQuestion, Revision: 2, Text: "Wrong round"},
		{Action: "question", Card: reviewQuestion, Revision: 1, Text: "Wrong image", Image: "images/after.png"},
	} {
		if addFeedback(s, &bad) == nil {
			t.Fatal("accepted an invalid review-wide action")
		}
	}
	if err := addFeedback(s, &q); err != nil {
		t.Fatal(err)
	}
	event := readInboxEvent(t, s)
	if !event.WholeReview || event.Card != nil || event.Question.Commits.Head != "head" {
		t.Fatalf("incorrect summary question: %+v", event)
	}
	if _, err := replyToFeedback(s, q.ID, event.Claim, "Members", time.Now(), false); err != nil {
		t.Fatal(err)
	}
	if err := addFeedback(s, &q); err != nil {
		t.Fatal(err)
	}
	if next := readInboxEvent(t, s); !next.WholeReview || len(next.Conversation) != 1 || next.Conversation[0].Answer.Text != "Members" {
		t.Fatal("follow-up lost the review thread")
	}
}

func TestOnlyCurrentRisksAndChoicesRequireDecisions(t *testing.T) {
	r := Review{Cards: []Card{{ID: "detail", Kind: "behavior"}, {ID: "choice", Kind: "decision", Revision: 2}}}
	r.Feedback = []Feedback{{Card: "choice", Revision: 1, Action: "approve"}, {Card: "choice", Revision: 2, Action: "question"}}
	if !hasUndecidedFindings(r) {
		t.Fatal("a question or old approval cannot decide a new choice")
	}
	r.Feedback = append(r.Feedback, Feedback{Card: "choice", Revision: 2, Action: "suggest"})
	if hasUndecidedFindings(r) {
		t.Fatal("informational item should require no decision")
	}
}

func TestRechecksRequireCurrentEvidence(t *testing.T) {
	r := Review{Round: 2, Cards: []Card{{ID: "fix", Round: 2, Change: "removed", Kind: "finding"}}}
	check := &ReviewOverview{Rechecks: []Recheck{{Card: "fix", Claim: Claim{Text: "Receipts match", Status: "verified", Evidence: []string{"result"}}}}}
	if applyReviewOverview(&r, check, nil) == nil {
		t.Fatal("accepted an unsupported verification")
	}
	r.Evidence = []Evidence{{ID: "result", Status: "verified", Scenario: "test"}}
	if err := applyReviewOverview(&r, check, nil); err != nil {
		t.Fatal(err)
	}
	r.CaptureDirty = []string{"test"}
	invalidateStaleCaptures(&r)
	if r.Overview.Rechecks[0].Status == "verified" {
		t.Fatal("recheck still counted as verified with stale evidence")
	}
}

func TestCatalogSurvivesIncompatibleSavedReview(t *testing.T) {
	h := reviewHub{dir: t.TempDir()}
	root := t.TempDir()
	for _, name := range []string{"current", "legacy"} {
		s := inboxReview(t, root, name)
		if _, err := h.register(s); err != nil {
			t.Fatal(err)
		}
		if name == "legacy" {
			if err := os.WriteFile(filepath.Join(s.dir, "review.json"), []byte(`{"schemaVersion":99,"oldFormat":true}`), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	groups, err := h.catalog("/")
	if err != nil || len(groups) != 1 || len(groups[0].Reviews) != 2 || groups[0].Reviews[1].RoundStatus != "unavailable" || groups[0].Reviews[0].Branch != "current" || groups[0].Reviews[0].Round != 1 {
		t.Fatalf("an incompatible file blocked the current review: %+v %v", groups, err)
	}
}

func TestInformationalReviewMarks(t *testing.T) {
	s := inboxReview(t, t.TempDir(), "topic")
	info := Card{ID: "information", Title: "Seats are counted at checkout", Kind: "architecture", Reason: "A pending order reserves a seat."}
	if _, err := s.update(func(r *Review) error {
		r.Cards = []Card{{ID: "choice", Revision: 1, Kind: "decision"}, {ID: "risk", Revision: 1, Kind: "finding"}, {ID: "past", Revision: 1, Change: "removed"}}
		return applyRecord(r, Input{Cards: []Card{info}}, nil)
	}); err != nil {
		t.Fatal(err)
	}
	h := reviewHub{dir: t.TempDir()}
	const origin = "http://127.0.0.1:41851"
	post := func(body string, status int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/item-reviewed", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.serveReview(w, req, s, "item-reviewed", origin)
		if w.Code != status {
			t.Fatalf("mark %s: got %d %s", body, w.Code, w.Body)
		}
	}
	const mark = `{"card":"information","revision":1,"reviewed":true}`
	post(`{"card":"information","revision":1}`, http.StatusBadRequest)
	for _, id := range []string{"choice", "risk", "past", "unknown"} {
		post(strings.Replace(mark, "information", id, 1), http.StatusConflict)
	}
	post(`{"card":"information","revision":2,"reviewed":true}`, http.StatusConflict)
	post(mark, http.StatusNoContent)
	check := func(want bool) {
		t.Helper()
		r, err := s.read()
		if err != nil || (r.ReviewedItems[info.ID] == 1) != want || len(r.Feedback) > 0 || !hasUndecidedFindings(r) || r.ReviewedRound != 0 || r.StartedRound != 1 {
			t.Fatalf("reading an item should only save progress, got %+v %v", r, err)
		}
	}
	check(true)
	post(`{"card":"information","revision":1,"reviewed":false}`, http.StatusNoContent)
	check(false)
	post(mark, http.StatusNoContent)
	rewrite := func() {
		t.Helper()
		if _, err := s.update(func(r *Review) error {
			return applyRecord(r, Input{Cards: []Card{info}}, nil)
		}); err != nil {
			t.Fatal(err)
		}
	}
	info.Priority = 2
	rewrite()
	check(true)
	info.Reason = "Only paid orders reserve seats."
	rewrite()
	check(false)
}

func TestReadingOrderSpansRisksAndChanges(t *testing.T) {
	s := inboxReview(t, t.TempDir(), "topic")
	r, err := s.update(func(r *Review) error {
		r.Cards = []Card{
			{ID: "access", Kind: "behavior", Priority: 3, Watch: "access", Claims: []Claim{{Text: "A former member can no longer open the shared link.", Example: true}}},
			{ID: "fee", Kind: "decision", Priority: 2, Prompt: "Keep the fee?", Claims: []Claim{{Text: "A late cancellation could still cost $5.", Example: true}}},
			{ID: "refund", Kind: "behavior", Priority: 1},
			{ID: "limit", Kind: "finding", Priority: 4, Prompt: "Change the limit?",
				Claims: []Claim{{Text: "A family of five may be turned away.", Status: "inferred", Example: true}}},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if warnings := briefingWarnings(r); len(warnings) != 0 {
		t.Fatal(warnings)
	}
	for i, id := range []string{"refund", "fee", "access", "limit"} {
		if r.Cards[i].ID != id {
			t.Fatalf("wrong reading order at %d: %s", i, r.Cards[i].ID)
		}
	}
	r.Cards[1].Priority = 1
	if warnings := briefingWarnings(r); len(warnings) != 1 || !strings.Contains(warnings[0], "reading order") {
		t.Fatalf("missing reading order warning: %v", warnings)
	}
}

func TestExampleCanProveOneStepWithoutProvingTheRisk(t *testing.T) {
	hunks := lookupHunks([]Hunk{{ID: "h", Path: "bookings.go"}})
	r := Review{Evidence: []Evidence{{ID: "capture:cancel", Scenario: "cancel", Kind: "command", Text: &CapturedText{}, Status: "verified"}}}
	c := Card{ID: "payment", Kind: "finding", Title: "A member could still be charged", Status: "inferred", Hunks: []string{"h"},
		Scenario: "Someone cancels a booking.", Expected: "Release the hold.", Failure: "The payment may go through.",
		Prompt: "Release the hold?", Evidence: []string{"capture:cancel"},
		Claims: []Claim{{Text: "The $20 hold remained after cancellation.", Status: "verified", Example: true}}}
	if err := validateCard(&c, &r, hunks); err == nil {
		t.Fatal("accepted a tested example without a citation")
	}
	c.Claims[0].Evidence = c.Evidence
	if err := validateCard(&c, &r, hunks); err != nil || c.Status != "inferred" {
		t.Fatalf("partial example changed risk status to %s or failed validation: %v", c.Status, err)
	}
	r.Cards = []Card{c}
	if warnings := briefingWarnings(r); len(warnings) != 0 {
		t.Fatalf("example should also summarize the command: %v", warnings)
	}
	c.Claims = append(c.Claims, Claim{Text: "Another example", Status: "inferred", Example: true})
	if err := validateCard(&c, &r, hunks); err == nil {
		t.Fatal("accepted multiple inline examples")
	}
	r.CaptureDirty = []string{"cancel"}
	invalidateStaleCaptures(&r)
	claim := r.Cards[0].Claims[0]
	if !claim.Example || claim.Status == "verified" || len(briefingWarnings(r)) != 0 {
		t.Fatalf("stale result should lose its tested label and need recapture: %+v", claim)
	}
}

func TestSharedOutputNeedsAnIsolatedResultPerActiveItem(t *testing.T) {
	r := Review{Evidence: []Evidence{{ID: "capture:book", Scenario: "book", Kind: "http", Status: "verified", Text: &CapturedText{}}},
		Cards: []Card{
			{ID: "seats", Priority: 1, Scenarios: []string{"book"}, Claims: []Claim{{Status: "verified", Evidence: []string{"capture:book"}}}},
			{ID: "fee", Priority: 2, Evidence: []string{"capture:book"}, Claims: []Claim{{Status: "verified", Evidence: []string{"capture:book", "another"}}}},
		}}
	if w := briefingWarnings(r); len(w) != 1 || !strings.HasPrefix(w[0], "fee:") {
		t.Fatalf("need a specific result for the second item only: %v", w)
	}
	r.Cards[0].Change = "removed"
	if w := briefingWarnings(r); len(w) != 0 {
		t.Fatalf("standalone HTTP diff should be shown directly: %v", w)
	}
	r.Evidence[0].Kind = "command"
	if w := briefingWarnings(r); len(w) != 1 {
		t.Fatalf("a command still needs a concise result: %v", w)
	}
}
