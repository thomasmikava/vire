package vire

import "testing"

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
		if got := s.capturePhase(run.Plan, commits); got != want {
			t.Fatalf("capture phase %q, want %q", got, want)
		}
	}
	save(captureWaiting)
	check(captureWaiting)
	save(captureRunning)
	check(captureRunning)
	if s.capturePhase("other-plan", commits) != "" ||
		s.capturePhase(run.Plan, Commits{MergeBase: commits.MergeBase, Head: "other-head"}) != "" {
		t.Fatal("a stale run should not be shown for a new plan or commit")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	check(captureFailed)
	save(captureWaiting)
	check("")
	save(captureComplete)
	check(captureComplete)
}
