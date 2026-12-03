package vire

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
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

func TestFollowUpAgentStartsOnFeedbackAndResumes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the two fake agent CLIs use a POSIX shell")
	}
	for _, host := range []string{"codex", "claude"} {
		t.Run(host, func(t *testing.T) {
			hub := reviewHub{dir: t.TempDir()}
			s := inboxReview(t, t.TempDir(), "feature")
			r, err := s.read()
			if err != nil {
				t.Fatal(err)
			}
			bin := t.TempDir()
			executable := filepath.Join(bin, host)
			script := `#!/bin/sh
case "$*" in
  *"$VIRE_TEST_SESSION"*) mode=resume ;;
  *) mode=new ;;
esac
printf '%s\n' "$mode" > "$VIRE_TEST_DIR/$VIRE_WAKE_EVENT.mode"
case "$1" in
  exec) profile="$CODEX_HOME"
        printf '{"type":"thread.started","thread_id":"%s"}\n' "$VIRE_TEST_SESSION" ;;
  -p) profile="$CLAUDE_CONFIG_DIR"
      printf '{"type":"system","subtype":"init","session_id":"%s"}\n' "$VIRE_TEST_SESSION" ;;
esac
printf '%s\n' "$profile" > "$VIRE_TEST_DIR/$VIRE_WAKE_EVENT.profile"
while [ ! -f "$VIRE_TEST_DIR/$VIRE_WAKE_EVENT.reply" ]; do /bin/sleep 0.02; done
`
			if err := os.WriteFile(executable, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("VIRE_TEST_DIR", bin)
			t.Setenv("VIRE_TEST_SESSION", savedReviewerSession)
			profile := "CODEX_HOME"
			if host == "claude" {
				profile = "CLAUDE_CONFIG_DIR"
			}
			registeredProfile := t.TempDir()
			t.Setenv(profile, registeredProfile)
			if err := hub.scheduleReviewer(s, host, r.Commits, true); err != nil {
				t.Fatal(err)
			}
			t.Setenv(profile, t.TempDir())
			var wakes sync.WaitGroup
			hub.wakeAgent(t.Context(), s, time.Now(), &wakes)
			if connection, err := hub.readConnection(s); err != nil || connection.Reviewer == nil ||
				connection.Reviewer.Session != "" || !connection.Reviewer.prepared() || connection.Question != "" {
				t.Fatalf("connecting should leave an idle agent for the saved review: %+v, %v", connection, err)
			}

			question := postQuestion(t, s, "Does this apply to old records?")
			for _, action := range []string{"question", "request-fix"} {
				feedback := question
				mode := "new"
				if action == "request-fix" {
					_, err := s.update(func(r *Review) error {
						r.Cards = append(r.Cards, Card{ID: "finding", Kind: "finding", Title: "A finding", Revision: 1})
						return nil
					})
					if err != nil {
						t.Fatal(err)
					}
					feedback = Feedback{Action: action, Card: "finding", Revision: 1, Text: "Keep the current value."}
					if err := addFeedback(s, &feedback); err != nil {
						t.Fatal(err)
					}
					mode = "resume"
				}
				hub.wakeAgent(t.Context(), s, time.Now(), &wakes)
				item := readInboxEvent(t, s)
				incoming := item.Question
				if mode == "resume" {
					incoming = item.Request
				}
				if incoming == nil || incoming.ID != feedback.ID || item.Card == nil {
					t.Fatalf("incorrect inbox feedback: %+v", item)
				}
				if _, err := replyToFeedback(s, feedback.ID, item.Claim, "Saved reply.", time.Now(), mode == "resume"); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(bin, feedback.ID+".reply"), nil, 0600); err != nil {
					t.Fatal(err)
				}
				waitForWakeOutcome(t, hub, s, "notified")
				wakes.Wait()
				actual, err := os.ReadFile(filepath.Join(bin, feedback.ID+".mode"))
				if err != nil || strings.TrimSpace(string(actual)) != mode {
					t.Fatalf("wanted %s session, got %q: %v", mode, actual, err)
				}
				profileUsed, err := os.ReadFile(filepath.Join(bin, feedback.ID+".profile"))
				if err != nil || strings.TrimSpace(string(profileUsed)) != registeredProfile {
					t.Fatalf("follow-up agent used the server's environment instead of its registered profile: %q, %v", profileUsed, err)
				}
			}
			if event := readInboxEvent(t, s); event.Status != "empty" {
				t.Fatalf("handled feedback was queued again: %+v", event)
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
	if err := hub.scheduleReviewer(s, "codex", r.Commits, false); err != nil {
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
	if err := hub.scheduleReviewer(s, "codex", r.Commits, false); err != nil {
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
