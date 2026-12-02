package vire

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type inboxEvents chan inboxEvent

func (events inboxEvents) Write(data []byte) (int, error) {
	var event inboxEvent
	if err := json.Unmarshal(data, &event); err != nil {
		return 0, err
	}
	events <- event
	return len(data), nil
}

func TestInboxFollowKeepsTheSameListenerForReplies(t *testing.T) {
	s := inboxReview(t, t.TempDir(), "feature")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(inboxEvents, 4)
	done := make(chan error, 1)
	go func() { done <- inboxCommand(ctx, s, inboxOptions{follow: true, timeout: time.Millisecond}, events) }()

	for _, text := range []string{"First synthetic question", "Synthetic follow-up"} {
		q := postQuestion(t, s, text)
		select {
		case event := <-events:
			if event.Question == nil || event.Question.ID != q.ID {
				t.Fatalf("unexpected question on the continuous stream: %#v", event)
			}
			presence, err := agentPresence(s)
			if err != nil || !presence.Listening || presence.Answering != q.ID {
				t.Fatalf("missing stream presence while answering: %+v, %v", presence, err)
			}
			if _, err := replyToFeedback(s, q.ID, event.Claim, "Synthetic answer", time.Now(), false); err != nil {
				t.Fatal(err)
			}
		case err := <-done:
			t.Fatalf("continuous inbox stopped early: %v", err)
		case <-time.After(4 * time.Second):
			t.Fatal("continuous inbox did not deliver the question")
		}
	}

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("continuous inbox did not disconnect")
	}
	if presence, err := agentPresence(s); err != nil || presence.Listening || presence.Answering != "" {
		t.Fatalf("stale agent presence after disconnect: %+v, %v", presence, err)
	}
}

func TestWakeConnectionSurvivesRestartWithoutClaiming(t *testing.T) {
	hub := reviewHub{dir: t.TempDir()}
	s := inboxReview(t, filepath.Join(t.TempDir(), "first"), "common")
	other := inboxReview(t, filepath.Join(t.TempDir(), "second"), "common")
	for _, review := range []store{s, other} {
		if _, err := hub.register(review); err != nil {
			t.Fatal(err)
		}
	}
	postQuestion(t, other, "Only the other repository can see this")
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	events := filepath.Join(t.TempDir(), "wake-events")
	connection := agentConnection{ID: token(), Command: []string{program, "-test.run=^TestAgentWakeProcess$", "--", events}}
	if err := writeJSON(hub.connectionPath(s), connection); err != nil {
		t.Fatal(err)
	}

	q := postQuestion(t, s, "A synthetic first question")
	now := time.Now()
	var wakes sync.WaitGroup
	hub.wakeAgent(t.Context(), s, now, &wakes)
	waitForWakeOutcome(t, hub, s, "notified")
	wakes.Wait()
	// The host configuration and deduplication survive a fresh server instance.
	restarted := reviewHub{dir: hub.dir}
	restarted.wakeAgent(t.Context(), s, now.Add(wakeRetryDelay), &wakes)
	presence, err := restarted.reviewAgentPresence(s)
	if err != nil || presence.Wake != "notified" || presence.Answering != "" {
		t.Fatalf("wake should signal the agent and leave the question unclaimed: %+v, %v", presence, err)
	}
	event := readInboxEvent(t, s)
	if _, err := replyToFeedback(s, q.ID, event.Claim, "Synthetic reply", time.Now(), false); err != nil {
		t.Fatal(err)
	}
	followUp := postQuestion(t, s, "A synthetic follow-up")
	restarted.wakeAgent(t.Context(), s, now.Add(2*wakeRetryDelay), &wakes)
	waitForWakeOutcome(t, restarted, s, "notified")
	wakes.Wait()

	expected := s.repo.root + "\n" + s.branch + "\n"
	data, err := os.ReadFile(events)
	if err != nil || string(data) != expected+q.ID+"\n"+expected+followUp.ID+"\n" {
		t.Fatalf("wrong wake events: %q, %v", data, err)
	}
	if err := restarted.unregister(s); err != nil {
		t.Fatal(err)
	}
	if presence, err := restarted.reviewAgentPresence(s); err != nil || presence.Wake != "" {
		t.Fatalf("removed review retained its wake connection: %+v, %v", presence, err)
	}
}

func TestFailedWakeRetriesWithoutLosingQuestion(t *testing.T) {
	hub := reviewHub{dir: t.TempDir()}
	s := inboxReview(t, t.TempDir(), "feature")
	program := filepath.Join(t.TempDir(), "unavailable-executable")
	if err := writeJSON(hub.connectionPath(s), agentConnection{ID: token(), Command: []string{program}}); err != nil {
		t.Fatal(err)
	}
	q := postQuestion(t, s, "Synthetic queued question")
	now := time.Now()
	var wakes sync.WaitGroup
	hub.wakeAgent(t.Context(), s, now, &wakes)
	hub.wakeAgent(t.Context(), s, now, &wakes)
	connection, err := hub.readConnection(s)
	if err != nil || connection.Outcome != "failed" || connection.Attempts != 1 {
		t.Fatalf("invalid immediate retry or state: %+v, %v", connection, err)
	}
	hub.wakeAgent(t.Context(), s, now.Add(wakeRetryDelay), &wakes)
	connection, err = hub.readConnection(s)
	if err != nil || connection.Attempts != 2 || connection.Question != q.ID {
		t.Fatalf("invalid scheduled retry: %+v, %v", connection, err)
	}
	if event := readInboxEvent(t, s); event.Question == nil || event.Question.ID != q.ID {
		t.Fatal("callback failure lost the question")
	}
}

func waitForWakeOutcome(t *testing.T, hub reviewHub, s store, want string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		connection, err := hub.readConnection(s)
		if err != nil {
			t.Fatal(err)
		}
		if connection.Outcome == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("agent did not reach %q", want)
}

// Runs as the configured external wake program, without contacting any agent host.
func TestAgentWakeProcess(t *testing.T) {
	event := os.Getenv("VIRE_WAKE_EVENT")
	if event == "" {
		return
	}
	log, err := os.OpenFile(os.Args[len(os.Args)-1], os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if _, err := log.WriteString(os.Getenv("VIRE_REVIEW_ROOT") + "\n" + os.Getenv("VIRE_REVIEW_BRANCH") + "\n" + event + "\n"); err != nil {
		t.Fatal(err)
	}
}
