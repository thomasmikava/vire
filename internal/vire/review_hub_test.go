package vire

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSharedReviewServerRoutesAndIsolatesReviews(t *testing.T) {
	hub := reviewHub{dir: t.TempDir()}
	first := filepath.Join(t.TempDir(), "first")
	second := filepath.Join(t.TempDir(), "second")
	reviews := []store{
		inboxReview(t, first, "common"),
		inboxReview(t, first, "other"),
		inboxReview(t, second, "common"),
	}
	var ids []string
	for _, s := range reviews {
		id, err := hub.register(s)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if ids[0] == ids[1] || ids[0] == ids[2] {
		t.Fatalf("overlapping routes: %v", ids)
	}
	const host = "127.0.0.1:12345"
	const origin = "http://" + host
	prefix := "/" + token() + "/"
	stopped := false
	handler := hub.handler(host, strings.Trim(prefix, "/"), func() { stopped = true })
	request := func(method, path, source string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, origin+path, nil)
		if source != "" {
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", source)
		}
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, status)
		}
		return w
	}
	list := func() []repositoryReviews {
		t.Helper()
		w := request("GET", prefix+"reviews", "", 200)
		if strings.Contains(w.Body.String(), first) || strings.Contains(w.Body.String(), second) {
			t.Fatal("catalog exposed the local checkout paths")
		}
		var groups []repositoryReviews
		if err := json.Unmarshal(w.Body.Bytes(), &groups); err != nil {
			t.Fatal(err)
		}
		return groups
	}
	groups := list()
	if len(groups) != 2 || groups[0].Name != "first" || groups[1].Name != "second" ||
		len(groups[0].Reviews) != 2 || len(groups[1].Reviews) != 1 ||
		groups[0].Reviews[0].Path != prefix+reviewPath(ids[0]) || groups[1].Reviews[0].Path != prefix+reviewPath(ids[2]) {
		t.Fatalf("incorrect catalog: %+v", groups)
	}
	request("GET", "/", "", 200)
	request("GET", "/app.js", "", 200)
	request("GET", "/style.css", "", 200)
	request("GET", "/code-review.js", "", 200)
	request("GET", "/"+reviewFontAsset, "", 200)
	request("GET", "/reviews", "", 404)
	cleanPath := "/" + reviewPath(ids[0])
	for _, asset := range []string{"", "app.js", "style.css", "code-review.js", reviewFontAsset, reviewSyntaxAsset} {
		request("GET", cleanPath+asset, "", 200)
	}
	for _, resource := range []string{"api", "agent", "plan", "changes", "images/" + strings.Repeat("a", 64) + ".png"} {
		request("GET", cleanPath+resource, "", 404)
	}
	request("GET", "/review/invalid/", "", 404)
	request("POST", cleanPath+"round", origin, 404)
	request("POST", "/stop", origin, 404)
	request("GET", prefix, "", 200)
	request("GET", prefix+reviewPath(ids[0])+"app.js", "", 200)
	request("POST", prefix+reviewPath(ids[0])+"round", "http://example.test", 403)
	request("POST", prefix+reviewPath(ids[0])+"round", origin, 204)
	for i, id := range ids {
		w := request("GET", prefix+reviewPath(id)+"api", "", 200)
		var r Review
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		if r.Branch != reviews[i].branch || (r.ReviewedRound == 1) != (i == 0) {
			t.Fatalf("request changed the wrong review for %q", id)
		}
	}
	request("POST", prefix+"stop", "", 403)
	request("POST", prefix+reviewPath(ids[0])+"stop", origin, 404)
	if stopped {
		t.Fatal("a branch route stopped the shared process")
	}

	if err := os.Remove(filepath.Join(reviews[0].dir, "review.json")); err != nil {
		t.Fatal(err)
	}
	request("GET", prefix+reviewPath(ids[0])+"api", "", 404)
	if groups := list(); len(groups) != 2 || len(groups[0].Reviews) != 1 {
		t.Fatalf("catalog included a removed review: %+v", groups)
	}
	if err := hub.unregister(reviews[0]); err != nil {
		t.Fatal(err)
	}
	recreated := inboxReview(t, first, "common")
	if reloaded, err := hub.register(recreated); err != nil || reloaded != ids[0] {
		t.Fatalf("the same review got a different route: %s (%v)", reloaded, err)
	}
	request("GET", prefix+reviewPath(ids[0])+"api", "", 200)

	target := reviews[1]
	draft := target
	draft.dir += ".draft"
	if _, err := draft.update(func(*Review) error { return nil }); err != nil {
		t.Fatal(err)
	}
	deletePath := reviewPath(ids[1]) + "delete"
	request("GET", prefix+deletePath, "", 404)
	request("POST", "/"+deletePath, origin, 404)
	request("POST", prefix+deletePath, "http://example.test", 403)
	request("GET", prefix+reviewPath(ids[1])+"api", "", 200)
	request("POST", prefix+deletePath, origin, 204)
	request("POST", prefix+deletePath, origin, 204)
	for _, path := range []string{target.dir, draft.dir, hub.registration(ids[1])} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("review cleanup left %s: %v", path, err)
		}
	}
	request("GET", prefix+reviewPath(ids[1])+"api", "", 404)
	request("GET", prefix+reviewPath(ids[0])+"api", "", 200)
	request("GET", prefix+reviewPath(ids[2])+"api", "", 200)
	if groups := list(); len(groups) != 2 || len(groups[0].Reviews) != 1 || len(groups[1].Reviews) != 1 {
		t.Fatalf("catalog changed the wrong reviews: %+v", groups)
	}

	request("POST", prefix+"stop", origin, 204)
	if !stopped {
		t.Fatal("an authorized stop did not reach the shared process")
	}
}

func TestRepositoryReviewSettingsSurviveBulkDeletion(t *testing.T) {
	hub := reviewHub{dir: t.TempDir()}
	root := filepath.Join(t.TempDir(), "example")
	otherRoot := filepath.Join(t.TempDir(), "example")
	first := inboxReview(t, root, "main")
	second := inboxReview(t, root, "feature")
	other := inboxReview(t, otherRoot, "main")
	for _, s := range []store{first, second, other} {
		if _, err := hub.register(s); err != nil {
			t.Fatal(err)
		}
	}
	source := filepath.Join(root, "source.txt")
	if err := os.WriteFile(source, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:12345"
	const origin = "http://" + host
	key := token()
	prefix := "/" + key + "/"
	path := "repository/" + repositoryID(root) + "/"
	otherPath := "repository/" + repositoryID(otherRoot) + "/"
	handler := hub.handler(host, key, func() {})
	request := func(ctx context.Context, method, path, source, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(ctx, method, origin+path, strings.NewReader(body))
		r.Header.Set("Origin", source)
		r.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d (%s)", method, path, w.Code, status, w.Body)
		}
		return w.Body.String()
	}
	const instructions = "Review imports and refund handling.\nCheck duplicate events."
	update, err := json.Marshal(map[string]string{"instructions": instructions})
	if err != nil {
		t.Fatal(err)
	}
	request(t.Context(), "GET", "/"+path+"instructions", "", "", 404)
	request(t.Context(), "POST", prefix+path+"instructions", "http://example.test", string(update), 403)
	request(t.Context(), "POST", prefix+path+"instructions", origin, string(update), 204)
	read := func(path string) string {
		t.Helper()
		var value map[string]string
		data := request(t.Context(), "GET", prefix+path+"instructions", "", "", 200)
		if err := json.Unmarshal([]byte(data), &value); err != nil {
			t.Fatal(err)
		}
		return value["instructions"]
	}
	if read(path) != instructions || read(otherPath) != "" {
		t.Fatal("saved instructions were applied to the wrong repository")
	}
	request(t.Context(), "POST", "/"+path+"delete-reviews", origin, "{}", 404)
	request(t.Context(), "POST", prefix+path+"delete-reviews", "http://example.test", "{}", 403)
	request(t.Context(), "GET", prefix+path+"delete-reviews", "", "", 405)

	capture, err := second.lock("capture")
	if err != nil {
		t.Fatal(err)
	}
	defer capture.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	request(ctx, "POST", prefix+path+"delete-reviews", origin, "{}", 409)
	if err := capture.Close(); err != nil {
		t.Fatal(err)
	}
	for _, s := range []store{first, second} {
		if _, found := hub.lookup(reviewRouteID(s)); !found {
			t.Fatal("a busy review caused partial deletion")
		}
	}
	request(t.Context(), "POST", prefix+path+"delete-reviews", origin, "{}", 204)
	request(t.Context(), "POST", prefix+path+"delete-reviews", origin, "{}", 204)
	for _, s := range []store{first, second} {
		if _, err := os.Stat(s.dir); !os.IsNotExist(err) {
			t.Fatalf("bulk deletion left review state: %v", err)
		}
	}
	if _, found := hub.lookup(reviewRouteID(other)); !found {
		t.Fatal("bulk deletion affected another repository with the same name")
	}
	if got, err := os.ReadFile(source); string(got) != "source" || err != nil {
		t.Fatalf("bulk deletion changed repository source: %q, %v", got, err)
	}
	if read(path) != instructions {
		t.Fatal("bulk deletion removed the repository instructions")
	}
	groups, err := hub.catalog(prefix)
	if err != nil || len(groups) != 2 {
		t.Fatalf("catalog lost the repository with saved settings: %v", err)
	}
	for _, repo := range groups {
		if repo.ID == repositoryID(root) && len(repo.Reviews) != 0 {
			t.Fatal("catalog still shows deleted reviews")
		}
	}
	future := inboxReview(t, root, "future")
	for _, task := range []string{reviewerPreparationPrompt(future.branch), reviewerFollowUpPrompt(future.branch)} {
		quoted, _ := json.Marshal(instructions)
		if prompt, err := hub.reviewPrompt(future, task); err != nil || !strings.Contains(prompt, string(quoted)) {
			t.Fatalf("future reviewer did not receive repository instructions: %v", err)
		}
	}
	request(t.Context(), "POST", prefix+path+"instructions", origin, `{"instructions":""}`, 204)
	if got, err := hub.reviewInstructions(root); err != nil || got != "" {
		t.Fatalf("clearing the instructions left saved guidance: %q, %v", got, err)
	}
}
