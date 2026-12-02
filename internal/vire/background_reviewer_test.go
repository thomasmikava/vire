package vire

import (
	"os"
	"strings"
	"testing"
)

const savedReviewerSession = "c57d3883-4403-4ee7-82cc-f6a2ee6b9396"

func TestReviewerCapturesTheExactSavedSession(t *testing.T) {
	for _, test := range []struct {
		host, event string
	}{
		{"codex", `{"type":"thread.started","thread_id":"` + savedReviewerSession + `"}`},
		{"claude", `{"type":"system","subtype":"init","session_id":"` + savedReviewerSession + `"}`},
	} {
		t.Run(test.host, func(t *testing.T) {
			reviewer := backgroundReviewer{Host: test.host}
			saveCount := 0
			err := readReviewerEvents(strings.NewReader(strings.Repeat("x", 2<<20)+"\n"+test.event+"\n"), reviewer, func(id string) error {
				if id != savedReviewerSession {
					t.Fatalf("unexpected session: %s", id)
				}
				saveCount++
				return nil
			})
			if err != nil || saveCount != 1 {
				t.Fatalf("could not save the created session: saves=%d, error=%v", saveCount, err)
			}
			reviewer.Session = "6a4ed012-041a-4a05-a108-4d7b1fd02f22"
			err = readReviewerEvents(strings.NewReader(test.event+"\n"), reviewer, func(id string) error {
				t.Fatalf("replaced saved session with %s", id)
				return nil
			})
			if err == nil {
				t.Fatal("a different session was accepted during resume")
			}
		})
	}
}

func TestReviewerUpdateRetainsSessionAndQueuesTheNewRevision(t *testing.T) {
	hub := reviewHub{dir: t.TempDir()}
	s := inboxReview(t, t.TempDir(), "feature")
	r, err := s.read()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	first := agentConnection{ID: token(), Reviewer: &backgroundReviewer{
		Host: "codex", Executable: program, Session: savedReviewerSession, Target: r.Commits, Phase: "ready",
	}}
	if err := writeJSON(hub.connectionPath(s), first); err != nil {
		t.Fatal(err)
	}
	if err := hub.scheduleReviewer(s, "codex", r.Commits); err != nil {
		t.Fatal(err)
	}
	existing, err := hub.readConnection(s)
	if err != nil || existing.Reviewer.Phase != "ready" {
		t.Fatalf("identical request restarted the reviewer: %+v, %v", existing, err)
	}

	r, err = s.update(func(r *Review) error {
		r.Commits.Head = "new-head"
		r.Summary = "This review covers the updated branch."
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := hub.scheduleReviewer(s, "codex", r.Commits); err != nil {
		t.Fatal(err)
	}
	if err := hub.finishPreparation(s, first, false, nil); err != nil {
		t.Fatal(err)
	}
	next, err := hub.readConnection(s)
	if err != nil || next.Reviewer.Phase != "queued" || next.Reviewer.Target != r.Commits || next.Reviewer.Session != savedReviewerSession {
		t.Fatalf("the updated review did not keep its session: %+v, %v", next, err)
	}
	if err := hub.finishPreparation(s, next, true, nil); err != nil {
		t.Fatal(err)
	}
	if state, err := hub.reviewAgentPresence(s); err != nil || state.Reviewer != "queued" {
		t.Fatalf("interrupted preparation was not queued again: %+v, %v", state, err)
	}
	if err := hub.finishPreparation(s, next, false, nil); err != nil {
		t.Fatal(err)
	}
	if state, err := hub.reviewAgentPresence(s); err != nil || state.Reviewer != "ready" || state.Wake != "ready" {
		t.Fatalf("reviewer was not ready for follow-ups: %+v, %v", state, err)
	}
}
