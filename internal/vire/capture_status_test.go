package vire

import (
	"testing"
	"time"
)

func TestCapturePhaseMatchesCurrentPlanAndLiveProcess(t *testing.T) {
	s := newStore(repository{root: t.TempDir()}, "feature")
	commits := Commits{MergeBase: "the-base", Head: "the-head"}
	run := captureRun{Plan: "current", Base: commits.MergeBase, Head: commits.Head, Phase: captureWaiting}
	lock, err := s.lock("capture")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	save := func(phase string) {
		t.Helper()
		run.Phase = phase
		if err := s.saveCaptureRun(run); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		if got := s.captureRunStatus(run.Plan, commits).Phase; got != want {
			t.Fatalf("capture phase %q, want %q", got, want)
		}
	}
	save(captureWaiting)
	check(captureWaiting)
	save(captureRunning)
	check(captureRunning)
	if s.captureRunStatus("other-plan", commits).Phase != "" ||
		s.captureRunStatus(run.Plan, Commits{MergeBase: commits.MergeBase, Head: "other-head"}).Phase != "" {
		t.Fatal("a stale run should not be shown for a new plan or commit")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	check(captureFailed)
	save(captureWaiting)
	check("")
	run.CompletedAt = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	save(captureComplete)
	check(captureComplete)
	if got := s.captureRunStatus(run.Plan, commits).CompletedAt; !got.Equal(run.CompletedAt) {
		t.Fatalf("capture completed at %v, want %v", got, run.CompletedAt)
	}
}
