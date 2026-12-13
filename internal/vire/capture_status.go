package vire

import (
	"os"
	"path/filepath"
	"time"
)

const (
	captureWaiting  = "waiting"
	captureRunning  = "running"
	captureComplete = "complete"
	captureFailed   = "failed"
)

type captureRun struct {
	StartedAt   time.Time         `json:"startedAt,omitzero"`
	DurationMS  int64             `json:"durationMs,omitempty"`
	Reasons     map[string]string `json:"reasons,omitempty"`
	Sides       []sideReport      `json:"sides,omitempty"`
	Plan        string            `json:"plan"`
	Base        string            `json:"base"`
	Head        string            `json:"head"`
	Phase       string            `json:"phase"`
	CompletedAt time.Time         `json:"completedAt,omitzero"`
}

func (r captureRun) active() bool {
	return r.Phase == captureWaiting || r.Phase == captureRunning
}

func (s store) saveCaptureRun(run captureRun) error {
	return writeJSON(filepath.Join(s.dir, "capture-run.json"), run)
}

func (s store) captureRunStatus(plan string, commits Commits) captureRun {
	read := func() captureRun {
		var run captureRun
		f, err := os.Open(filepath.Join(s.dir, "capture-run.json"))
		if err != nil {
			return run
		}
		defer f.Close()
		if decode(f, &run) != nil || run.Plan != plan || run.Base != commits.MergeBase || run.Head != commits.Head {
			return captureRun{}
		}
		return run
	}
	run := read()
	if !run.active() {
		return run
	}
	lock := s.lockFile("capture")
	defer lock.Close()
	free, err := lock.TryLock()
	if err != nil {
		return captureRun{}
	}
	if !free {
		return run
	}
	// Read again in case capture finished between the first read and the lock.
	switch run = read(); run.Phase {
	case captureWaiting:
		run.Phase = ""
	case captureRunning:
		run.Phase = captureFailed
	}
	return run
}

type capturePlanView struct {
	capturePermission
	Phase       string    `json:"phase,omitempty"`
	CompletedAt time.Time `json:"completedAt,omitzero"`
	NeedsRun    bool      `json:"needsRun"`
	Screenshots bool      `json:"screenshots,omitempty"`
}

func (h reviewHub) capturePlanView(s store, plan capturePlan) capturePlanView {
	public := plan
	public.Setup = nil
	public.Approved = false
	view := capturePlanView{capturePermission: capturePermission{capturePlan: public}}
	if plan.ID == "" {
		return view
	}
	review, err := s.read()
	if err != nil {
		return view
	}
	project, _, projectHash, err := configs(s.repo)
	if err != nil {
		return view
	}
	config, hash, err := applyCaptureSetup(project, projectHash, plan.Setup)
	if err != nil {
		return view
	}
	scenarios, err := scenarioSet(review, config)
	if err != nil || len(scenarios) == 0 {
		return view
	}
	expected, err := planID(hash, plan.Image, scenarios)
	if err != nil || expected != plan.ID || hash != plan.ConfigHash {
		return view
	}
	view.capturePermission = h.capturePermission(s, plan, true)
	view.Setup = nil
	run := s.captureRunStatus(plan.ID, review.Commits)
	view.Phase, view.CompletedAt = run.Phase, run.CompletedAt
	view.NeedsRun = len(pendingCaptureScenarios(review, scenarios, config, plan, h.captureReadiness(s, review, project, projectHash).Missing)) > 0
	for _, scenario := range scenarios {
		if scenario.Kind == "web" {
			view.Screenshots = true
			break
		}
	}
	return view
}

func pendingCaptureScenarios(review Review, scenarios []Scenario, config Config, plan capturePlan, missing []CaptureIssue) []Scenario {
	review.AllCapture = review.AllCapture || review.CaptureConfigID != digest([]byte(plan.ConfigHash+"\x00"+plan.Image))
	for _, issue := range missing {
		if issue.Scenario != "" && issue.Reason != missingOriginalScreen {
			review.CaptureDirty = addUnique(review.CaptureDirty, issue.Scenario)
		}
	}
	return selectScenarios(review, scenarios, config)
}
