package vire

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLineLookupWakesAgentAndChecksSelectedLines(t *testing.T) {
	r := testRepo(t)
	t.Chdir(r.root)
	const file = "checkout.txt"
	old := "one\nold first\nold second\nfour\nfive\nsix\nseven\nold other\nnine\n"
	writeTest(t, r.root, file, old)
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "precise")
	writeTest(t, r.root, file, strings.ReplaceAll(old, "old ", "new "))
	commitTest(t, r, "checkout")
	commits, hunks := snapshot(t, r, "precise", "main")
	paths, err := r.diffPaths([]string{commits.MergeBase, commits.Head})
	if err != nil || len(paths) != 1 || len(hunks) != 2 {
		t.Fatalf("unexpected fixture diff: %+v %+v %v", paths, hunks, err)
	}
	s := newStore(r, "precise")
	if _, err := s.update(func(r *Review) error {
		r.Round, r.Commits = 1, commits
		r.Cards = []Card{{ID: "checkout", Revision: 1, Title: "Review checkout", Sources: []string{file}, Hunks: []string{hunks[0].ID}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := queueLineLookup(s, "checkout", file, paths[0].fingerprint, 1); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := s.read()
	if err != nil || len(saved.LineLookups) != 1 || len(saved.Feedback) != 0 {
		t.Fatalf("the request should be queued once outside the conversation: %+v %v", saved.LineLookups, err)
	}
	lookupID := saved.LineLookups[0].ID

	hub := reviewHub{dir: t.TempDir()}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(t.TempDir(), "wake")
	connection := agentConnection{ID: token(), Command: []string{executable, "-test.run=^TestAgentWakeProcess$", "--", logFile}}
	if err := writeJSON(hub.connectionPath(s), connection); err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	hub.wakeAgent(t.Context(), s, time.Now(), &workers)
	waitForWakeOutcome(t, hub, s, "notified")
	workers.Wait()
	if actual, err := os.ReadFile(logFile); err != nil || !strings.HasSuffix(string(actual), lookupID+"\n") {
		t.Fatalf("the agent did not receive the line lookup signal: %s %v", actual, err)
	}
	wake := token()
	t.Setenv(codeInboxWakeEnv, wake)
	claimed := readInboxEvent(t, s)
	if claimed.Status != "find-lines" || claimed.Claim == "" {
		t.Fatalf("the agent could not claim the line lookup: %+v", claimed)
	}
	if err := recoverAgentWake(s, wake); err != nil {
		t.Fatal(err)
	}
	t.Setenv(codeInboxWakeEnv, "")
	event := readInboxEvent(t, s)
	if event.Status != "find-lines" || event.LineLookup == nil || event.LineLookup.ID != lookupID || event.Card == nil {
		t.Fatalf("incorrect line lookup event: %+v", event)
	}
	if event.Claim == claimed.Claim {
		t.Fatal("retry reused the previous agent's claim")
	}
	var linked, full, stderr bytes.Buffer
	if code := Run([]string{"lines", "--branch", "precise", "--request", lookupID}, strings.NewReader(""), &linked, &stderr); code != 0 ||
		!strings.Contains(linked.String(), "+new first") || strings.Contains(linked.String(), "+new other") {
		t.Fatalf("the default prompt should see only linked changes: %s %s", &linked, &stderr)
	}
	if err := showLineContext(s, lookupID, true, &full); err != nil || !strings.Contains(full.String(), "+new other") {
		t.Fatalf("full file context is missing: %s %v", &full, err)
	}
	if err := replyToLineLookup(s, lookupID, event.Claim, strings.NewReader(`{"ranges":[{"side":"after","start":4,"end":4}]}`), io.Discard); err == nil {
		t.Fatal("an unchanged line was accepted")
	}
	if err := replyToLineLookup(s, lookupID, token(), strings.NewReader(`{"ranges":[{"side":"after","start":3,"end":3}]}`), io.Discard); err == nil {
		t.Fatal("a wrong claim was accepted")
	}
	if code := Run([]string{"reply", "--branch", "precise", "--lines", lookupID, "--claim", event.Claim},
		strings.NewReader(`{"ranges":[{"side":"after","start":3,"end":3}]}`), io.Discard, &stderr); code != 0 {
		t.Fatalf("could not save the selected line: %s", &stderr)
	}
	if event := readInboxEvent(t, s); event.Status != "empty" {
		t.Fatalf("completed lookup reentered the inbox: %+v", event)
	}

	writeTest(t, r.root, "unrelated.txt", "a later change\n")
	commitTest(t, r, "advance")
	next, _ := snapshot(t, r, "precise", "main")
	if _, err := s.update(func(r *Review) error { r.Commits = next; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := queueLineLookup(s, "checkout", file, paths[0].fingerprint, 1); err != nil {
		t.Fatal(err)
	}
	saved, err = s.read()
	if err != nil || len(saved.LineLookups) != 1 || saved.LineLookups[0].Result == nil ||
		!slices.Equal(saved.LineLookups[0].Result.Ranges, []lineRange{{Side: "after", Start: 3, End: 3}}) {
		t.Fatalf("an unchanged file should reuse the selected line: %+v %v", saved.LineLookups, err)
	}
	if err := queueLineLookup(s, "checkout", file, strings.Repeat("a", 64), 1); !errors.Is(err, errLineLookupChanged) {
		t.Fatalf("accepted a stale file: %v", err)
	}
}
