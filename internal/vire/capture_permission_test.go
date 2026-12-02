package vire

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRepositoryCaptureModeAndApproval(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	hub := reviewHub{dir: t.TempDir()}
	repo, other := testRepo(t), testRepo(t)
	first, next := inboxReview(t, repo.root, "first"), inboxReview(t, repo.root, "next")
	disjoint := inboxReview(t, other.root, "first")
	firstID, err := hub.register(first)
	if err != nil {
		t.Fatal(err)
	}
	now := func(s store) capturePlan {
		t.Helper()
		_, _, hash, err := configs(s.repo)
		if err != nil {
			t.Fatal(err)
		}
		scenarios := []Scenario{{ID: s.branch, Title: "Home", Kind: "web", Route: "/"}}
		if _, err := s.update(func(r *Review) error { r.Scenarios = scenarios; return nil }); err != nil {
			t.Fatal(err)
		}
		plan := capturePlan{ConfigHash: hash, Image: "sha256:capture"}
		plan.ID, err = planID(hash, plan.Image, scenarios)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(filepath.Join(s.dir, "capture-plan.json"), plan); err != nil {
			t.Fatal(err)
		}
		return plan
	}
	initial, nextPlan, otherPlan := now(first), now(next), now(disjoint)
	const host = "127.0.0.1:12345"
	const origin = "http://" + host
	key := token()
	handler := hub.handler(host, key, func() {})
	repoPath := "repository/" + repositoryID(repo.root) + "/"
	planPath := reviewPath(firstID)
	request := func(method, path, source, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, origin+"/"+key+"/"+path, strings.NewReader(body))
		req.Header.Set("Origin", source)
		req.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d (%s)", method, path, w.Code, status, w.Body)
		}
		return w.Body.String()
	}
	mode := func(want string) {
		t.Helper()
		var data map[string]string
		if err := json.Unmarshal([]byte(request(http.MethodGet, repoPath+"capture-mode", "", "", 200)), &data); err != nil || data["mode"] != want {
			t.Fatalf("capture mode: got %v, want %s: %v", data, want, err)
		}
	}
	mode(captureAsk)
	if state := hub.capturePermission(first, initial, true); state.Approved || !state.CanRemember {
		t.Fatalf("new setup should require approval and allow remembering: %+v", state)
	}
	request(http.MethodPost, repoPath+"capture-mode", "http://example.test", `{"mode":"automatic"}`, 403)
	request(http.MethodPost, repoPath+"capture-mode", origin, `{"mode":"all"}`, 400)
	request(http.MethodPost, repoPath+"instructions", origin, `{"instructions":"Check labels."}`, 204)
	request(http.MethodPost, planPath+"approve", origin, `{"remember":true,"id":"`+initial.ID+`"}`, 204)
	mode(captureAutomatic)
	if got, err := hub.reviewInstructions(repo.root); err != nil || got != "Check labels." {
		t.Fatalf("remembering run mode changed the existing instructions: %q, %v", got, err)
	}
	var permission capturePermission
	planJSON := request(http.MethodGet, planPath+"plan", "", "", 200)
	if err := json.Unmarshal([]byte(planJSON), &permission); err != nil || !permission.Approved {
		t.Fatalf("the plan endpoint did not show permission: %s (%v)", planJSON, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := hub.waitForApproval(ctx, next, nextPlan.ID); err != nil {
		t.Fatal(err)
	}
	if hub.capturePermission(disjoint, otherPlan, false).Approved || approved(first, initial.ID) {
		t.Fatal("automatic mode should apply only to this repository and should not write plan approval")
	}
	request(http.MethodPost, repoPath+"instructions", origin, `{"instructions":""}`, 204)
	mode(captureAutomatic)

	// A plan that reads a database copy still requires an individual approval.
	writeTest(t, repo.root, ".vire/config.local.json", `{"database":"copy","copyFrom":"/test/fixtures.db"}`)
	restricted := now(first)
	if state := hub.capturePermission(first, restricted, true); state.Approved || state.CanRemember || len(state.AskReasons) != 1 {
		t.Fatalf("database copy should need its own approval: %+v", state)
	}
	request(http.MethodPost, planPath+"approve", origin, `{"remember":true,"id":"`+restricted.ID+`"}`, 409)
	request(http.MethodPost, planPath+"approve", origin, `{"id":"`+restricted.ID+`"}`, 204)
	if !hub.capturePermission(first, restricted, false).Approved {
		t.Fatal("manual approval should still allow the exact restricted plan")
	}
	request(http.MethodPost, repoPath+"capture-mode", origin, `{"mode":"ask"}`, 204)
	mode(captureAsk)
	if err := os.Remove(filepath.Join(repo.root, ".vire", "config.local.json")); err != nil {
		t.Fatal(err)
	}
	if state := hub.capturePermission(next, nextPlan, false); state.Approved {
		t.Fatal("Ask should take effect for automatically allowed plans")
	}
	if state := hub.capturePermission(first, restricted, false); state.Approved {
		t.Fatal("a manual approval should not survive a local setup change")
	}
}

func TestAutomaticCaptureRejectsBroaderAccess(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := testRepo(t)
	gitTest(t, repo, "config", "filter.example.smudge", "cat")
	local := LocalConfig{Database: "isolated"}
	if got := captureAskReasons(repo, Config{}, local); len(got) != 1 || !strings.Contains(got[0], "Git filters") {
		t.Fatalf("host Git filters need approval: %v", got)
	}
	config := Config{Checkout: Command{Args: []string{"node", "restore.mjs"}}}
	if got := captureAskReasons(repo, config, local); len(got) != 1 || !strings.Contains(got[0], "Git filters") {
		t.Fatalf("host Git filters need approval when preparing a Git archive too: %v", got)
	}
	gitTest(t, repo, "config", "--unset", "filter.example.smudge")
	config.PassEnv = []string{"FIXTURE_SECRET"}
	local.Accounts = map[string]string{"reviewer": "create"}
	local.Services = map[string]Service{"example": {}}
	if got := captureAskReasons(repo, config, local); len(got) != 3 {
		t.Fatalf("outside services, host environment, and account creation should each need approval: %v", got)
	}
}
