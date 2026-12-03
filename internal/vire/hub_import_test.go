package vire

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImportLegacyCatalogKeepsSavedReviewsAndCurrentSettings(t *testing.T) {
	hub := reviewHub{dir: t.TempDir()}
	legacy := reviewHub{dir: t.TempDir()}
	root := t.TempDir()
	branch := inboxReview(t, root, "feature")
	main := inboxReview(t, root, "main")
	feedback := postQuestion(t, branch, "Does this change existing accounts?")
	for _, review := range []store{branch, main} {
		if _, err := legacy.register(review); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := hub.register(main); err != nil {
		t.Fatal(err)
	}
	registration, err := os.ReadFile(hub.registration(reviewRouteID(main)))
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	connection := agentConnection{ID: token(), Command: []string{executable}}
	if err := writeJSON(legacy.connectionPath(branch), connection); err != nil {
		t.Fatal(err)
	}
	if err := legacy.updateRepositorySettings(root, func(s *repositorySettings) { s.Instructions = "old" }); err != nil {
		t.Fatal(err)
	}
	if err := hub.updateRepositorySettings(root, func(s *repositorySettings) { s.Instructions = "current" }); err != nil {
		t.Fatal(err)
	}
	if err := hub.importLegacyHub(legacy.dir); err != nil {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(hub.registration(reviewRouteID(main))); string(after) != string(registration) || err != nil {
		t.Fatalf("the current registration was replaced: %v", err)
	}
	if guides, err := hub.reviewInstructions(root); guides != "current" || err != nil {
		t.Fatalf("the current instructions were replaced: %q, %v", guides, err)
	}
	saved, ok := hub.lookup(reviewRouteID(branch))
	if !ok || saved.dir != branch.dir {
		t.Fatalf("did not register the existing review: %+v", saved)
	}
	if review, err := saved.read(); err != nil || len(review.Feedback) != 1 || review.Feedback[0].ID != feedback.ID {
		t.Fatalf("did not retain the feedback: %+v, %v", review.Feedback, err)
	}
	if current, err := hub.readConnection(saved); err != nil || current.ID != connection.ID || current.Environment == nil {
		t.Fatalf("did not import the agent connection: %+v, %v", current, err)
	}
	if err := hub.unregister(saved); err != nil {
		t.Fatal(err)
	}
	if err := hub.importLegacyHub(legacy.dir); err != nil {
		t.Fatal(err)
	}
	if _, ok := hub.lookup(reviewRouteID(branch)); ok {
		t.Fatal("an entry removed from the shared catalog was imported again")
	}
	if _, err := os.Stat(filepath.Join(branch.dir, "review.json")); err != nil {
		t.Fatalf("catalog migration modified the saved review: %v", err)
	}
}
