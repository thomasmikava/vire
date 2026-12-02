package vire

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestItemNotesKeepEarlierVersionsAndProtectEdits(t *testing.T) {
	s := inboxReview(t, t.TempDir(), "feature")
	first := itemNote{Item: "change", Version: "1", Text: "Compare this with the mobile flow."}
	if err := s.saveNote(first); err != nil {
		t.Fatal(err)
	}
	if _, err := s.update(func(r *Review) error {
		r.Cards[0].Revision = 2
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	current, err := s.notesForItem("change")
	if err != nil || current.Version != "2" || len(current.Notes) != 1 || current.Notes[0].Version != first.Version {
		t.Fatalf("the earlier note did not survive the new revision: %+v, %v", current, err)
	}
	if err := s.saveNote(itemNote{Item: "change", Version: "2", Text: "The updated message is clearer."}); err != nil {
		t.Fatal(err)
	}
	previous := current.Notes[0]
	previous.Text = "Compare this with the tablet flow."
	if err := s.saveNote(previous); err != nil {
		t.Fatal(err)
	}
	if err := s.saveNote(previous); !errors.Is(err, errNoteChanged) {
		t.Fatalf("editing an old copy should report a conflict, got %v", err)
	}
	current, err = s.notesForItem("change")
	if err != nil || len(current.Notes) != 2 || current.Notes[0].Text != previous.Text {
		t.Fatalf("editing should preserve the other version: %+v, %v", current, err)
	}
	removed := current.Notes[0]
	removed.Text = ""
	if err := s.saveNote(removed); err != nil {
		t.Fatal(err)
	}
	current, err = s.notesForItem("change")
	if err != nil || len(current.Notes) != 1 || current.Notes[0].Version != "2" {
		t.Fatalf("removing one version should preserve the other: %+v, %v", current, err)
	}
}

func TestItemNotesStayLocalAndCanBeReadOnDemand(t *testing.T) {
	repo := testRepo(t)
	t.Chdir(repo.root)
	s := inboxReview(t, repo.root, "main")
	if _, err := s.update(func(r *Review) error {
		r.Evidence = []Evidence{{ID: "capture:other-page", Sweep: true, Base: "base", Head: "head"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	const secret = "Remember the private test fixture"
	h := reviewHub{dir: t.TempDir()}
	const origin = "http://127.0.0.1:41851"
	post := func(from string, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/notes", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", from)
		w := httptest.NewRecorder()
		h.serveReview(w, r, s, "notes", origin)
		return w
	}
	body := `{"item":"sweep:capture:other-page","version":"capture:base:head","text":"` + secret + `"}`
	if got := post("https://example.test", body); got.Code != http.StatusForbidden {
		t.Fatalf("wrong origin could write a note: %d", got.Code)
	}
	if got := post(origin, body); got.Code != http.StatusNoContent {
		t.Fatalf("could not save the sweep note: %d %s", got.Code, got.Body)
	}
	get := httptest.NewRequest(http.MethodGet, "/notes?item=sweep%3Acapture%3Aother-page", nil)
	w := httptest.NewRecorder()
	h.serveReview(w, get, s, "notes", origin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), secret) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("could not load the saved note: %d %s", w.Code, w.Body)
	}
	var result, stderr bytes.Buffer
	if code := Run([]string{"notes", "--branch", "main", "--item", "sweep:capture:other-page"}, strings.NewReader(""), &result, &stderr); code != 0 ||
		!strings.Contains(result.String(), secret) {
		t.Fatalf("the agent could not read the selected note: %d %s %s", code, &result, &stderr)
	}
	if event := readInboxEvent(t, s); event.Status != "empty" {
		t.Fatalf("a private note entered the feedback inbox: %+v", event)
	}

	feedback := filepath.Join(t.TempDir(), "feedback")
	share := filepath.Join(t.TempDir(), "share")
	if err := exportFeedback(s, feedback, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := exportReview(s, share, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(share, "review-data.js"), filepath.Join(feedback, "feedback.json"), filepath.Join(feedback, "feedback.md"),
	} {
		data, err := os.ReadFile(path)
		if err != nil || bytes.Contains(data, []byte(secret)) {
			t.Fatalf("private note leaked into %s: %v", path, err)
		}
	}
}
