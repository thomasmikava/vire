package vire

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Keep timing and diagnostic metadata outside the result used for replay equality.
type attemptReport struct {
	Scenario     string `json:"scenario"`
	Attempt      int    `json:"attempt"`
	Milliseconds int64  `json:"ms"`
	Stage        string `json:"stage"`
	ExitCode     *int   `json:"exitCode,omitempty"`
	Problem      string `json:"problem,omitempty"`
}
type checkoutFailure struct {
	ExitCode     int   `json:"exitCode"`
	Milliseconds int64 `json:"ms"`
}

type sideReport struct {
	Diagnostic    string           `json:"diagnostic,omitempty"`
	Side          string           `json:"side"`
	Milliseconds  int64            `json:"ms"`
	CheckoutMS    int64            `json:"checkoutMs,omitempty"`
	CheckoutExit  *int             `json:"checkoutExit,omitempty"`
	FirstCheckout *checkoutFailure `json:"firstCheckout,omitempty"`
	Build         string           `json:"build,omitempty"`
	Attempts      []attemptReport  `json:"attempts,omitempty"`
	Problem       string           `json:"problem,omitempty"`
}

type stageFailure struct {
	name string
	err  error
}

func (e stageFailure) Error() string { return e.name + ": " + e.err.Error() }
func (e stageFailure) Unwrap() error { return e.err }
func stageError(stage string, err error) error {
	if err == nil {
		return nil
	}
	return stageFailure{stage, err}
}

// Error summaries deliberately omit command lines, log bodies, form values and URLs.
var commandCauses = []struct {
	match *regexp.Regexp
	hint  string
}{
	{regexp.MustCompile(`(?i)permission denied|EACCES|read.only file system`), "permission denied. Check writable directories for the runner user"},
	{regexp.MustCompile(`(?i)(?:address|port) already in use|EADDRINUSE|another server might be running`), "port already in use. Check the previous attempt's stop command"},
	{regexp.MustCompile(`(?i)no space left on device|out of disk space|ENOSPC`), "out of disk space"},
	{regexp.MustCompile(`(?i)missing file, command or dependency|cannot find module|module not found|command not found|no such file or directory`), "missing file, command or dependency"},
	{regexp.MustCompile(`(?i)out of memory|heap limit`), "out of memory"},
	{regexp.MustCompile(`(?i)timeout|timed out|deadline exceeded`), "timed out"},
}

func causeHint(s string) string {
	for _, c := range commandCauses {
		if c.match.MatchString(s) {
			return c.hint
		}
	}
	return ""
}
func commandFailure(stage string, output string, err error) error {
	if err == nil {
		return nil
	}
	if hint := causeHint(output); hint != "" {
		err = fmt.Errorf("%w (%s)", err, hint)
	}
	return stageError(stage, err)
}
func reportFailure(a *attemptReport, err error) {
	var failure stageFailure
	if errors.As(err, &failure) {
		a.Stage = failure.name
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code := exit.ExitCode()
		a.ExitCode = &code
	}
	a.Problem = causeHint(err.Error())
	if a.Problem == "" {
		a.Problem = "failed"
	}
}

func replayResult(first, second result) result {
	if reflect.DeepEqual(first, second) {
		return first
	}
	first.Flaky = true
	switch {
	case first.Error != "" && second.Error != "":
		first.Error = "First attempt: " + first.Error + " Second attempt: " + second.Error
	case first.Error != "":
		second.Flaky = true
		second.Error = "The first attempt failed: " + first.Error
		return second
	case second.Error != "":
		first.Error = "The second attempt failed: " + second.Error
	case !reflect.DeepEqual(first.Shots, second.Shots):
		first.Error = "Screenshots differed between two successful attempts."
		for i, shot := range first.Shots {
			if i >= len(second.Shots) || !reflect.DeepEqual(shot, second.Shots[i]) {
				first.Error = fmt.Sprintf("Screenshot %d differed between two successful attempts.", i+1)
				break
			}
		}
	default:
		first.Error = "Output differed between two successful attempts."
	}
	return first
}

func retryReasons(r Review, selected []Scenario, plan capturePlan, missing []CaptureIssue) map[string]string {
	reasons := map[string]string{}
	changed := r.CaptureConfigID != digest([]byte(plan.ConfigHash+"\x00"+plan.Image))
	for _, sc := range selected {
		i := slices.IndexFunc(r.Evidence, func(e Evidence) bool { return e.Scenario == sc.ID })
		reason := "revision changed"
		switch {
		case i < 0:
			reason = "first capture"
		case changed:
			reason = "setup or image changed"
		case r.AllCapture:
			reason = "full refresh"
		case r.Evidence[i].Flaky:
			reason = "replays disagreed"
		case r.Evidence[i].Status != "verified":
			reason = "previous capture failed"
		case slices.Contains(r.CaptureDirty, sc.ID):
			reason = "scenario or linked change updated"
		case slices.ContainsFunc(missing, func(issue CaptureIssue) bool { return issue.Scenario == sc.ID }):
			reason = "missing or stale screenshot"
		}
		reasons[sc.ID] = reason
	}
	return reasons
}

func (s store) captureHistory() []captureRun {
	f, err := os.Open(filepath.Join(s.dir, "capture-history.json"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var runs []captureRun
	if decode(io.LimitReader(f, 4<<20), &runs) != nil {
		return nil
	}
	return runs
}
func diagnosticPath(s store, side string) string {
	return filepath.Join(s.dir, "capture-failure-"+side+".png")
}

func (s store) keepCaptureRun(run captureRun) error {
	run.Sides = slices.Clone(run.Sides)
	for i := range run.Sides {
		run.Sides[i].Diagnostic = ""
	}
	history := append([]captureRun{run}, s.captureHistory()...)
	return writeJSON(filepath.Join(s.dir, "capture-history.json"), history[:min(5, len(history))])
}
func captureStatus(s store, out io.Writer) error {
	review, err := s.read()
	if err != nil {
		return err
	}
	plan, err := readPlan(s)
	if err != nil {
		return err
	}
	latest := s.captureRunStatus(plan.ID, review.Commits)
	return encode(out, map[string]any{"current": latest, "history": nonNil(s.captureHistory())})
}

func finishSide(stats sideReport, started time.Time, results []result, err error) sideResult {
	stats.Milliseconds = time.Since(started).Milliseconds()
	if err != nil && stats.Problem == "" {
		stats.Problem = causeHint(err.Error())
		if stats.Problem == "" {
			stats.Problem = "runner failed"
		}
		if strings.Contains(err.Error(), "project checkout") {
			stats.Problem = "checkout: " + stats.Problem
		}
	}
	return sideResult{results: results, err: err, report: stats}
}
