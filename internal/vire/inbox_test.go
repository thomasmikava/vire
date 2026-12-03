package vire

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func inboxReview(t *testing.T, repoRoot, branch string) store {
	t.Helper()
	s := newStore(repository{root: repoRoot}, branch)
	_, err := s.update(func(r *Review) error {
		r.Round = 1
		r.Commits = Commits{MergeBase: "base", Head: "head"}
		r.Cards = []Card{{ID: "change", Title: "A change", Revision: 1, Evidence: []string{"screenshot"}}}
		r.Evidence = []Evidence{{ID: "screenshot", Shots: []Shot{{After: "images/after.png"}}}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func postQuestion(t *testing.T, s store, text string) Feedback {
	t.Helper()
	f := Feedback{Action: "question", Card: "change", Revision: 1, Text: text,
		Image: "images/after.png", Box: &Rect{X: .1, Y: .2, Width: .3, Height: .4}}
	if err := addFeedback(s, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func readInboxEvent(t *testing.T, s store) inboxEvent {
	t.Helper()
	var response bytes.Buffer
	if err := inboxCommand(context.Background(), s, inboxOptions{}, &response); err != nil {
		t.Fatal(err)
	}
	if bytes.Count(response.Bytes(), []byte{'\n'}) != 1 {
		t.Fatalf("inbox needs one machine-readable line: %s", &response)
	}
	var event inboxEvent
	if err := json.Unmarshal(response.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	return event
}

func TestFailedWakeReleasesBehaviorQuestion(t *testing.T) {
	s := inboxReview(t, t.TempDir(), "feature")
	question := postQuestion(t, s, "Does this apply to old records?")
	wake := token()
	t.Setenv(codeInboxWakeEnv, wake)
	first := readInboxEvent(t, s)
	if first.Question == nil || first.Question.ID != question.ID || first.Claim == "" {
		t.Fatalf("wake did not claim the question: %+v", first)
	}
	if err := recoverAgentWake(s, token()); err != nil {
		t.Fatal(err)
	}
	if busy := readInboxEvent(t, s); busy.Status != "busy" {
		t.Fatalf("an unrelated wake released the question: %+v", busy)
	}
	if err := recoverAgentWake(s, wake); err != nil {
		t.Fatal(err)
	}
	t.Setenv(codeInboxWakeEnv, "")
	retry := readInboxEvent(t, s)
	if retry.Question == nil || retry.Question.ID != question.ID || retry.Claim == "" || retry.Claim == first.Claim {
		t.Fatalf("question was not available immediately with a new claim: %+v", retry)
	}
}

func TestInboxDeliveryAndFollowUp(t *testing.T) {
	s := inboxReview(t, t.TempDir(), "feature")
	first := postQuestion(t, s, "Does this apply to old records?")
	item := readInboxEvent(t, s)
	if item.Status != "question" || item.Question.ID != first.ID || item.Card == nil ||
		item.Question.Commits.Head != "head" || item.Question.Box == nil || len(item.Evidence) != 1 {
		t.Fatalf("incomplete question: %+v", item)
	}
	coordination, err := agentPresence(s)
	if err != nil || coordination.Answering != first.ID {
		t.Fatalf("wrong claim presence: %+v, %v", coordination, err)
	}
	if again := readInboxEvent(t, s); again.Status != "busy" {
		t.Fatalf("duplicate delivery: %+v", again)
	}
	if _, err := replyToFeedback(s, first.ID, token(), "Wrong claim", time.Now(), false); err == nil {
		t.Fatal("wrong claim was accepted")
	}
	answer := "Yes. Old records use the same path."
	var reply bytes.Buffer
	if err := replyCommand(s, first.ID, item.Claim, false, strings.NewReader(answer), &reply); err != nil {
		t.Fatal(err)
	}
	if got, err := replyToFeedback(s, first.ID, item.Claim, answer, time.Now(), false); err != nil || got.Answer.Text != answer {
		t.Fatalf("an identical retry should keep the saved answer: %+v, %v", got, err)
	}
	second := postQuestion(t, s, "What happens when the value is missing?")
	item = readInboxEvent(t, s)
	if item.Question.ID != second.ID || len(item.Conversation) != 1 || item.Conversation[0].Answer.Text != answer {
		t.Fatalf("follow-up lost the earlier dialogue: %+v", item)
	}
	r, err := s.read()
	if err != nil || !strings.Contains(feedbackMarkdown(r), answer) {
		t.Fatalf("feedback export lost the answer: %v", err)
	}
}

func TestInboxWaitIsScopedAndExpires(t *testing.T) {
	root := t.TempDir()
	first := inboxReview(t, root, "feature")
	otherBranch := inboxReview(t, root, "different")
	otherRepo := inboxReview(t, t.TempDir(), "feature")

	type result struct {
		err   error
		event inboxEvent
	}
	startWait := func(s store) <-chan result {
		resultCh := make(chan result, 1)
		go func() {
			var out bytes.Buffer
			err := inboxCommand(t.Context(), s, inboxOptions{wait: true, timeout: 5 * time.Second}, &out)
			var event inboxEvent
			if err == nil {
				err = json.Unmarshal(out.Bytes(), &event)
			}
			resultCh <- result{err, event}
		}()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			current, err := agentPresence(s)
			if err != nil {
				t.Fatal(err)
			}
			if current.Listening {
				return resultCh
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("waiter did not become visible")
		return nil
	}

	stores := []store{first, otherBranch, otherRepo}
	waiters := []<-chan result{startWait(first), startWait(otherBranch), startWait(otherRepo)}
	for i, s := range stores {
		want := postQuestion(t, s, s.dir)
		got := <-waiters[i]
		if got.err != nil || got.event.Question == nil || got.event.Question.ID != want.ID {
			t.Fatalf("question reached the wrong waiter: %+v", got)
		}
	}
	var out bytes.Buffer
	if err := inboxCommand(t.Context(), first, inboxOptions{wait: true, timeout: 15 * time.Millisecond}, &out); err != nil ||
		!strings.Contains(out.String(), `"status":"timeout"`) {
		t.Fatalf("wait did not return a timeout: %s, %v", &out, err)
	}
	presence, err := agentPresence(first)
	if err != nil || presence.Listening {
		t.Fatalf("ended wait still reports listening: %+v, %v", presence, err)
	}
}

func TestExpiredQuestionReturnsAndKeepsOriginalContext(t *testing.T) {
	s := inboxReview(t, t.TempDir(), "feature")
	old := postQuestion(t, s, "What did the first revision do?")
	now := time.Now()
	first, err := claimNextFeedback(s, now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.update(func(r *Review) error {
		r.Cards[0].Revision = 2
		r.Commits.Head = "new-head"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	recoveredAt := now.Add(questionClaimDuration + time.Second)
	if _, err := replyToFeedback(s, old.ID, first.Claim, "Old claim", recoveredAt, false); err == nil {
		t.Fatal("expired claim was accepted")
	}
	recovered, err := claimNextFeedback(s, recoveredAt)
	if err != nil || recovered.Question == nil || recovered.Question.ID != old.ID ||
		recovered.Question.Commits.Head != "head" || recovered.Claim == first.Claim || recovered.Card != nil {
		t.Fatalf("expired question or original context was lost: %+v, %v", recovered, err)
	}
}

func TestInboxChangeRequestsKeepContextAndSkipSupersededDecisions(t *testing.T) {
	s := inboxReview(t, t.TempDir(), "feature")
	request := Feedback{Action: "suggest", Card: "change", Revision: 1, Text: "Clarify the label."}
	if err := addFeedback(s, &request); err != nil {
		t.Fatal(err)
	}
	current := readInboxEvent(t, s)
	if current.Status != "change-request" || current.Request == nil || current.Request.ID != request.ID ||
		current.Card == nil || current.Request.Commits.Head != "head" || len(current.Evidence) != 1 {
		t.Fatalf("request lost review context: %+v", current)
	}
	if err := replyCommand(s, request.ID, current.Claim, false, strings.NewReader("Wrong reply kind"), &bytes.Buffer{}); err == nil {
		t.Fatal("request accepted a question reply")
	}
	if err := replyCommand(s, request.ID, current.Claim, true, strings.NewReader("The label now describes the action."), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	second := Feedback{Action: "suggest", Card: "change", Revision: 1, Text: "Replace the label."}
	approve := Feedback{Action: "approve", Card: "change", Revision: 1}
	for _, feedback := range []*Feedback{&second, &approve} {
		if err := addFeedback(s, feedback); err != nil {
			t.Fatal(err)
		}
	}
	superseded := readInboxEvent(t, s)
	if superseded.Request == nil || superseded.Request.ID != second.ID || superseded.Card != nil {
		t.Fatalf("a superseded change request should allow a reply without a card to edit: %+v", superseded)
	}
}
