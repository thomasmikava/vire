package vire

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFixtureStepRequiresAnIsolatedWebWrite(t *testing.T) {
	step := Step{Action: "fixture", Args: []string{"node", "publish.mjs"}}
	sc := Scenario{ID: "post", Title: "Publish", Kind: "web", Writes: true, Route: "/", Steps: []Step{step}}
	if err := validateScenario(sc); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Scenario){
		func(s *Scenario) { s.Kind = "http" },
		func(s *Scenario) { s.Writes = false },
		func(s *Scenario) { s.Steps[0].Optional = true },
		func(s *Scenario) { s.Steps[0].Action = "shot" },
		func(s *Scenario) { s.Steps[0].Args = nil },
	} {
		bad := sc
		bad.Steps = []Step{step}
		change(&bad)
		if err := validateScenario(bad); err == nil {
			t.Fatalf("accepted invalid fixture %+v", bad)
		}
	}
	c := Config{Start: Command{Args: []string{"node", "app.mjs"}}}
	local := LocalConfig{Database: "copy"}
	if _, err := buildPlan(context.Background(), c, local, "config", []Scenario{sc}); err == nil || !strings.Contains(err.Error(), "isolated") {
		t.Fatalf("expected plan to reject database copy, got %v", err)
	}
	w := worker{job: captureJob{Config: c, Local: local}}
	if err := w.runFixture(context.Background(), t.TempDir(), sc, step); err == nil || !strings.Contains(err.Error(), "isolated") {
		t.Fatalf("expected worker to reject database copy, got %v", err)
	}
	first, err := planID("config", "image", []Scenario{sc})
	if err != nil {
		t.Fatal(err)
	}
	sc.Steps[0].Args[1] = "archive.mjs"
	second, err := planID("config", "image", []Scenario{sc})
	if err != nil || first == second {
		t.Fatal("plan must bind the exact fixture arguments", err)
	}
}

func TestCapturePairRetriesOnlyKilledIsolatedCheckouts(t *testing.T) {
	for _, test := range []struct {
		name                                                 string
		exit                                                 int
		shared, canceled, tested, both, repeatFailure, retry bool
	}{
		{name: "head interrupted", exit: 137, retry: true},
		{name: "both interrupted", exit: 137, both: true, retry: true},
		{name: "retry fails", exit: 137, retry: true, repeatFailure: true},
		{name: "external services", exit: 137, shared: true},
		{name: "deadline", exit: 137, canceled: true},
		{name: "scenario started", exit: 137, tested: true},
		{name: "ordinary error", exit: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var mu sync.Mutex
			calls := map[string]int{}
			var active, finished int
			before, after := capturePair(ctx, !test.shared, func(side string) sideResult {
				mu.Lock()
				calls[side]++
				first := calls[side] == 1
				if !first && (finished < 2 || active > 0) {
					t.Error("retry overlapped another build")
				}
				active++
				mu.Unlock()
				defer func() {
					mu.Lock()
					active--
					finished++
					mu.Unlock()
				}()
				s := sideResult{report: sideReport{Side: side, Milliseconds: 50, CheckoutMS: 40}}
				if (side == "after" || test.both) && (first || test.repeatFailure) {
					s.err = errors.New("checkout failed")
					s.report.CheckoutExit = &test.exit
					if test.tested {
						s.report.Attempts = []attemptReport{{Scenario: "already started"}}
					}
					if test.canceled {
						cancel()
					}
				}
				return s
			})
			if before.err != nil || (after.err != nil) != (!test.retry || test.repeatFailure) {
				t.Fatalf("unexpected errors %v, %v", before.err, after.err)
			}
			for _, res := range []sideResult{before, after} {
				r := res.report
				if test.retry && (test.both || r.Side == "after") {
					if calls[r.Side] != 2 || r.Milliseconds != 100 || r.FirstCheckout == nil ||
						r.FirstCheckout.ExitCode != 137 || r.FirstCheckout.Milliseconds != 40 {
						t.Fatalf("wrong retry %+v, calls %v", r, calls)
					}
				} else if calls[r.Side] != 1 || r.FirstCheckout != nil {
					t.Fatalf("unexpected retry %+v, calls %v", r, calls)
				}
			}
		})
	}
}

func TestScenarioEndsBackgroundChildrenBeforeReplay(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Linux capture worker uses Unix process groups")
	}
	for _, code := range []string{"0", "1"} {
		t.Run("exit"+code, func(t *testing.T) {
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			defer writer.Close()
			// A detached output stream lets the wrapper return before the
			// child. The child holds the pipe until its process group exits.
			w := worker{}
			cmd, err := w.newCommand(context.Background(), t.TempDir(), Command{Args: []string{"sh", "-c", "sleep 4 >&3 2>&3 & printf ready; exit " + code}})
			if err != nil {
				t.Fatal(err)
			}
			cmd.Dir = t.TempDir()
			cmd.ExtraFiles = []*os.File{writer}
			output, err := runScenarioCommand(cmd)
			if (err == nil) != (code == "0") || output != "ready" {
				t.Fatalf("wrapper result: %q %v", output, err)
			}
			writer.Close()
			if err := reader.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := reader.Read(make([]byte, 1)); err != io.EOF {
				t.Fatalf("background process survived scenario: %v", err)
			}
		})
	}
}

func TestReplaySeparatesFailureFromVisualDifference(t *testing.T) {
	good := result{ID: "one", Shots: []artifact{{Title: "List", PNG: []byte("abc")}}}
	timeout := result{ID: "one", Error: "step 2 (wait): timeout"}
	bad := result{ID: "one", Error: "cleanup: exit status 1"}
	changed := result{ID: "one", Shots: []artifact{{Title: "List", PNG: []byte("xyz")}}}
	for _, tc := range []struct {
		first, second result
		want          string
	}{
		{good, timeout, "second attempt failed: step 2"},
		{bad, good, "first attempt failed: cleanup"},
		{bad, timeout, "Second attempt: step 2"},
		{good, changed, "Screenshot 1 differed"},
		{result{Text: "x"}, result{Text: "y"}, "Output differed"},
	} {
		got := replayResult(tc.first, tc.second)
		if !got.Flaky || !strings.Contains(got.Error, tc.want) {
			t.Fatalf("replay failure: %+v", got)
		}
		if len(tc.first.Shots)+len(tc.second.Shots) > 0 && len(got.Shots) == 0 {
			t.Fatal("lost the available screenshot")
		}
	}
	if r := replayResult(good, good); r.Flaky || r.Error != "" {
		t.Fatalf("identical results marked flaky: %+v", r)
	}
	if r := replayResult(bad, bad); r.Flaky || r.Error == "" {
		t.Fatal("consistent failure must remain a failure")
	}
}

func TestCaptureReportsNeverLogCommandBodies(t *testing.T) {
	for _, tc := range []struct{ log, hint string }{
		{"EACCES: /private/secret", "permission denied"},
		{"read-only file system /private/secret", "permission denied"},
		{"EADDRINUSE /private/secret", "port already in use"},
		{"unknown /private/secret", "failed"},
	} {
		err := commandFailure("cleanup", tc.log, errors.New("exit status 1"))
		a := attemptReport{}
		reportFailure(&a, err)
		if a.Stage != "cleanup" || !strings.Contains(a.Problem, tc.hint) || strings.Contains(err.Error()+a.Problem, "secret") {
			t.Fatalf("unsafe or unhelpful report: %v %+v", err, a)
		}
	}
}

func TestCaptureBuildCacheBoundToExactInputs(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "revision.tar")
	writeTest(t, dir, "revision.tar", "tree one")
	config := Config{CacheBuild: true, Checkout: Command{Args: []string{"build"}}}
	if err := checkCacheConfig(config, LocalConfig{Database: "isolated"}); err != nil {
		t.Fatal(err)
	}
	for _, l := range []LocalConfig{{Database: "copy"}, {Database: "isolated", Accounts: map[string]string{"admin": "existing"}}, {Database: "isolated", Services: map[string]Service{"test": {}}}} {
		if checkCacheConfig(config, l) == nil {
			t.Fatal("unsafe build cache allowed")
		}
	}
	for _, c := range []Config{{CacheBuild: true}, {CacheBuild: true, Checkout: config.Checkout, PassEnv: []string{"VALUE"}}} {
		if checkCacheConfig(c, LocalConfig{Database: "isolated"}) == nil {
			t.Fatal("unsafe build cache allowed")
		}
	}
	entry := func(side, commit, image string, c Config) *buildCache {
		b, err := newBuildCache(dir, side, source, commit, image, c)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(b.close)
		return b
	}
	b := entry("after", "A", "img", config)
	if b.hit() {
		t.Fatal("unexpected hit")
	}
	payload := bytes.Repeat([]byte("bundle"), 90000)
	path := filepath.Join(dir, "bundle")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := sendBuild(json.NewEncoder(&data), path); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(&data)
	for dec.More() {
		var m message
		if err := dec.Decode(&m); err != nil {
			t.Fatal(err)
		}
		if err := b.store(m.BuildChunk, m.BuildSHA); err != nil {
			t.Fatal(err)
		}
		if m.BuildSHA == "" && b.hit() {
			t.Fatal("partial artifact available")
		}
	}
	if !b.hit() {
		t.Fatal("lost completed artifact")
	}
	other := config
	other.Port = 1234
	for _, x := range []*buildCache{entry("before", "A", "img", config), entry("after", "B", "img", config), entry("after", "A", "new", config), entry("after", "A", "img", other)} {
		if x.hit() {
			t.Fatal("wrong cache input matched")
		}
	}
	writeTest(t, dir, "revision.tar", "tree two")
	if entry("after", "A", "img", config).hit() {
		t.Fatal("new archive matched")
	}
	writeTest(t, dir, "build-after", "broken")
	if b.hit() {
		t.Fatal("corrupt cached file matched")
	}
}

func TestProfileRejectsChangedInputsOnEitherRevision(t *testing.T) {
	repo := testRepo(t)
	writeTest(t, repo.root, "package.json", "one")
	writeTest(t, repo.root, "db/schema", "one")
	commitTest(t, repo, "inputs")
	ref := gitTest(t, repo, "rev-parse", "HEAD")
	s := newStore(repo, "main")
	p := captureProfile{Description: "test", profileInputs: profileInputs{Reference: ref, Inputs: []string{"**/package.json", "db/schema"}}, Setup: captureSetup{"ready": json.RawMessage(`"/ready"`)}}
	file := filepath.Join(profileDirs(repo)[1], "demo.json")
	if err := writeJSON(file, p); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadProfile(repo, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = loadProfile(repo, "../demo"); err == nil {
		t.Fatal("unsafe profile path")
	}
	writeTest(t, repo.root, "app.go", "one")
	commitTest(t, repo, "application change")
	unchanged := gitTest(t, repo, "rev-parse", "HEAD")
	r := Review{Commits: Commits{MergeBase: ref, Head: unchanged}}
	if err = loaded.check(s, r); err != nil {
		t.Fatal(err)
	}
	writeTest(t, repo.root, "db/schema", "two")
	commitTest(t, repo, "schema")
	r.Commits.Head = gitTest(t, repo, "rev-parse", "HEAD")
	if err = loaded.check(s, r); err == nil || !strings.Contains(err.Error(), "head") {
		t.Fatalf("schema change on head: %v", err)
	}
	writeTest(t, repo.root, "db/schema", "one")
	writeTest(t, repo.root, "packages/a/package.json", "two")
	commitTest(t, repo, "new workspace")
	r.Commits = Commits{MergeBase: gitTest(t, repo, "rev-parse", "HEAD"), Head: ref}
	if err = loaded.check(s, r); err == nil || !strings.Contains(err.Error(), "base") {
		t.Fatalf("workspace change on base: %v", err)
	}
	if err := writeJSON(filepath.Join(profileDirs(repo)[0], "demo.json"), p); err != nil {
		t.Fatal(err)
	}
	if _, err = loadProfile(repo, "demo"); err == nil {
		t.Fatal("silent duplicate profile override")
	}
}

func TestAttemptTimingDoesNotChangeEvidence(t *testing.T) {
	w := &worker{root: t.TempDir(), states: map[string]loginSnapshot{}}
	sc := Scenario{ID: "bad", Kind: "command", Command: Command{Args: []string{"missing-executable-test-vire"}}}
	a, r := w.attempt(context.Background(), sc, 1)
	b, q := w.attempt(context.Background(), sc, 2)
	if r.Attempt == q.Attempt || r.Problem == "" || q.Problem == "" || replayResult(a, b).Flaky {
		t.Fatalf("attempt metadata changed result: %+v %+v", r, q)
	}
}

func TestCaptureHistoryKeepsRecentRunsWithoutPreviews(t *testing.T) {
	s := store{dir: t.TempDir()}
	for i := int64(1); i <= 7; i++ {
		run := captureRun{DurationMS: i, Sides: []sideReport{{Side: "before", Diagnostic: "private.png", Attempts: []attemptReport{{Scenario: "account", Attempt: 2, Stage: "cleanup", Problem: "failed"}}}}}
		if err := s.keepCaptureRun(run); err != nil {
			t.Fatal(err)
		}
		if run.Sides[0].Diagnostic == "" {
			t.Fatal("lost current preview")
		}
	}
	got := s.captureHistory()
	if len(got) != 5 || got[0].DurationMS != 7 || got[4].DurationMS != 3 {
		t.Fatalf("history: %+v", got)
	}
	for _, run := range got {
		if run.Sides[0].Diagnostic != "" || run.Sides[0].Attempts[0].Stage != "cleanup" {
			t.Fatalf("history detail: %+v", run)
		}
	}
	info, err := os.Stat(filepath.Join(s.dir, "capture-history.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 && runtime.GOOS != "windows" {
		t.Fatal("capture history must be private")
	}
}

func TestFailedReplayStaysPendingAndExplainsWhy(t *testing.T) {
	s := store{dir: t.TempDir()}
	sc := Scenario{ID: "account", Title: "Account", Kind: "web", AfterOnly: true}
	plan := capturePlan{ConfigHash: "config", Image: "runner"}
	r := Review{Commits: Commits{MergeBase: "base", Head: "head"}, CaptureConfigID: digest([]byte("config\x00runner"))}
	good := result{ID: sc.ID, Shots: []artifact{{PNG: []byte(testSourcePNG(t, 3, 3))}}}
	failed := result{ID: sc.ID, Error: "cleanup: exit status 1"}
	e, err := pairEvidence(s, r, sc, sideResult{}, sideResult{results: []result{replayResult(good, failed)}}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	r.Evidence = []Evidence{e}
	r.CaptureDirty = []string{sc.ID}
	if e.Status == "verified" || !e.Flaky {
		t.Fatal("failed replay counted as evidence")
	}
	if p := screenshotProblem(s, r, screenshotRequirement{Scenario: sc.ID}, true, true, false); !strings.Contains(p, "second attempt failed: cleanup") {
		t.Fatalf("hidden failure: %s", p)
	}
	pending := pendingCaptureScenarios(r, []Scenario{sc}, Config{}, plan, nil)
	if len(pending) != 1 || retryReasons(r, pending, plan, nil)[sc.ID] != "replays disagreed" {
		t.Fatalf("expected failed replay to be retried: %+v", pending)
	}
}

func TestCheckoutFailureProducesNoResults(t *testing.T) {
	var in, out bytes.Buffer
	job := captureJob{Config: Config{Checkout: Command{Args: []string{"nonexistent-vire-fixture-command"}}}, Scenarios: []Scenario{{ID: "first", Kind: "command"}}}
	if err := json.NewEncoder(&in).Encode(job); err != nil {
		t.Fatal(err)
	}
	if err := runWorker(context.Background(), &in, &out); err != nil {
		t.Fatal(err)
	}
	var reply message
	if err := decode(bytes.NewReader(out.Bytes()), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.Report == nil || !strings.Contains(reply.Report.Problem, "checkout") || len(reply.Results) != 0 || strings.Contains(out.String(), "nonexistent-vire-fixture-command") {
		t.Fatalf("checkout failure: %+v", reply)
	}
}
