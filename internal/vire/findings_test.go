package vire

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFindingNeedsAnExplicitCurrentDecision(t *testing.T) {
	s := newStore(repository{root: t.TempDir()}, "feature")
	hunks := []Hunk{{ID: "h1", Path: "checkout.html", Fingerprint: "checkout", UserVisible: true}}
	card := Card{ID: "checkout-risk", Kind: "finding", Title: "Retry loses the cart",
		Scenario: "The customer retries checkout after an error.", Expected: "Keep the original cart.",
		Failure: "The checkout page opens with an empty cart.", Hunks: []string{"h1"}}
	missing := card
	missing.Failure = " "
	if err := validateCard(&missing, &Review{}, lookupHunks(hunks), "reviewer"); err == nil {
		t.Fatal("accepted a finding without a failure")
	}
	r, err := s.update(func(r *Review) error {
		r.Round = 1
		return applyRecord(r, Input{Cards: []Card{card}}, hunks, "reviewer")
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(missingCoverage(r, hunks)) != 0 || !hasUndecidedFindings(r) {
		t.Fatal("finding did not cover its hunk or need a decision")
	}
	post := func(action, text string, revision, want int) {
		t.Helper()
		body := []byte("{}")
		endpoint := "round"
		if action != "" {
			endpoint = "feedback"
			var err error
			body, err = json.Marshal(Feedback{Card: card.ID, Revision: revision, Action: action, Text: text})
			if err != nil {
				t.Fatal(err)
			}
		}
		const origin = "http://127.0.0.1:12345"
		request := httptest.NewRequest(http.MethodPost, origin+"/"+endpoint, bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", origin)
		response := httptest.NewRecorder()
		reviewHub{}.serveReview(response, request, s, endpoint, origin)
		if response.Code != want {
			t.Fatalf("%s returned %d, want %d: %s", action, response.Code, want, response.Body)
		}
	}
	post("approve", "", 1, http.StatusBadRequest)
	post("question", "Is retry safe?", 1, http.StatusNoContent)
	post("", "", 0, http.StatusConflict)
	post("request-fix", card.Expected, 1, http.StatusNoContent)
	post("", "", 0, http.StatusNoContent)

	_, err = s.update(func(r *Review) error {
		r.Round++
		hunks[0].Fingerprint = "updated checkout"
		return applyRecord(r, Input{Cards: []Card{card}}, hunks, "reviewer")
	})
	if err != nil {
		t.Fatal(err)
	}
	post("", "", 0, http.StatusConflict)
	post("accept-risk", "", 1, http.StatusBadRequest)
	post("accept-risk", "", 2, http.StatusNoContent)
	post("", "", 0, http.StatusNoContent)

	r, err = s.read()
	if err != nil {
		t.Fatal(err)
	}
	output := feedbackMarkdown(r)
	for _, line := range []string{"Request fix — Retry loses the cart", card.Expected, "Accept risk — Retry loses the cart"} {
		if !strings.Contains(output, line) {
			t.Fatalf("feedback export is missing %q", line)
		}
	}
}
