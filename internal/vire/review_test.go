package vire

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testRepo(t *testing.T) repository {
	t.Helper()
	// Git reports physical worktree paths, including on macOS where the
	// runner's temporary directory can be reached through a symlink.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := repository{root: root, checkout: root}
	for _, args := range [][]string{{"init", "-b", "main"}, {"config", "user.name", "Vire Test"}, {"config", "user.email", "test@example.invalid"}, {"config", "commit.gpgsign", "false"}, {"config", "core.hooksPath", os.DevNull}} {
		gitTest(t, r, args...)
	}
	writeTest(t, root, ".git/info/exclude", "/.vire/reviews/\n")
	return r
}
func gitTest(t *testing.T, r repository, args ...string) string {
	t.Helper()
	out, err := r.git(args...)
	if err != nil {
		t.Fatal(err)
	}
	return trimLine(out)
}
func writeTest(t *testing.T, root, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, path), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func snapshot(t *testing.T, r repository, branch, base string) (Commits, []Hunk) {
	t.Helper()
	c, err := r.commits(branch, base, false)
	if err != nil {
		t.Fatal(err)
	}
	h, err := r.hunks(c, []string{"views/**"}, false)
	if err != nil {
		t.Fatal(err)
	}
	return c, h
}
func commitTest(t *testing.T, r repository, message string) {
	t.Helper()
	gitTest(t, r, "add", ".")
	gitTest(t, r, "commit", "-m", message)
}

func TestFingerprintAndFeedbackSurviveCommitAndRebase(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	r := testRepo(t)
	content := "one\ntwo\nthree\nfour\nfive\nsix\nseven\n"
	writeTest(t, r.root, "views/a.txt", content)
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "feature")
	writeTest(t, r.root, "views/a.txt", strings.Replace(content, "seven", "final label", 1))
	commitTest(t, r, "visible change")
	c, h := snapshot(t, r, "feature", "main")
	if len(h) != 1 || !h[0].UserVisible {
		t.Fatalf("expected one visible hunk, got %#v", h)
	}
	st := newStore(r, "feature")
	card := Card{ID: "label", Kind: "behavior", Title: "Final label is clearer", Role: "reader", Surface: "form",
		Trigger: "the form opens", Before: "Seven", After: "Final label", Hunks: []string{h[0].ID}, Status: "inferred"}
	saved, err := st.update(func(review *Review) error {
		syncReview(review, c, h, nil, nil, false)
		return applyRecord(review, Input{Cards: []Card{card}}, h)
	})
	if err != nil {
		t.Fatal(err)
	}
	feedback := Feedback{Card: card.ID, Revision: saved.Cards[0].Revision, Action: "approve"}
	if err := addFeedback(st, &feedback); err != nil {
		t.Fatal(err)
	}
	writeTest(t, r.root, "readme.txt", "extra change\n")
	commitTest(t, r, "unrelated new commit")
	next, updated := snapshot(t, r, "feature", "main")
	saved, err = st.update(func(review *Review) error { syncReview(review, next, updated, nil, nil, false); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if saved.Cards[0].Revision != 1 || saved.Cards[0].Round != 1 || len(saved.Feedback) != 1 {
		t.Fatalf("card was changed: %#v", saved)
	}
	gitTest(t, r, "switch", "main")
	writeTest(t, r.root, "views/a.txt", "intro\n"+content)
	commitTest(t, r, "advance the base")
	gitTest(t, r, "switch", "feature")
	gitTest(t, r, "rebase", "main")
	latest, rebased := snapshot(t, r, "feature", "main")
	saved, err = st.update(func(review *Review) error {
		review.AllCapture = false
		syncReview(review, latest, rebased, nil, nil, true)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.AllCapture || saved.Cards[0].Revision != 1 || saved.Cards[0].Fingerprint == "" || saved.Feedback[0].ID != feedback.ID {
		t.Fatalf("rebase did not preserve the card and feedback: %#v", saved)
	}
	writeTest(t, r.root, "views/a.txt", "intro\n"+content)
	commitTest(t, r, "remove the change")
	last, remaining := snapshot(t, r, "feature", "main")
	saved, err = st.update(func(review *Review) error { syncReview(review, last, remaining, nil, nil, false); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if saved.Cards[0].Change != "removed" || len(saved.Feedback) != 1 {
		t.Fatalf("removed card lost history: %#v", saved)
	}
}

func TestHunkFingerprintIgnoresLineNumbersWhitespaceAndCRLF(t *testing.T) {
	old := makeHunk(map[string]int{}, gitPath{change: "M", current: "views/a"}, "@@ -3 +3 @@\n-old label\n+new label\n", nil, false)
	moved := makeHunk(map[string]int{}, gitPath{change: "M", current: "views/a"}, "@@ -12 +22 @@\r\n-  old label \r\n+new\tlabel\r\n", nil, false)
	if old.ID != moved.ID || old.Fingerprint != moved.Fingerprint {
		t.Fatalf("fingerprint changed: %s vs %s", old.ID, moved.ID)
	}
}

func TestIndependentPassCanFillReviewCoverage(t *testing.T) {
	h := []Hunk{{ID: "one", Fingerprint: "first", Path: "views/page", UserVisible: true}, {ID: "two", Fingerprint: "second", Path: "views/help", UserVisible: true}}
	r := Review{Round: 1, TodoHunks: []string{"one", "two"}}
	first := Card{ID: "one", Key: "first", Kind: "behavior", Title: "First change", Role: "member", Surface: "page", Trigger: "opens", Before: "A", After: "B", Hunks: []string{"one"}}
	if err := applyRecord(&r, Input{Cards: []Card{first}}, h); err != nil {
		t.Fatal(err)
	}
	findings := []Finding{{Key: "first", Surface: "page", Title: "First change", Hunks: []string{"one"}},
		{Key: "second", Surface: "help", Title: "Help changed", Hunks: []string{"two"}}}
	if err := applyRecord(&r, Input{Independent: findings, IndependentHunks: []string{"one", "two"}}, h); err != nil {
		t.Fatal(err)
	}
	missing := missingCoverage(r, h)
	if len(missing) != 1 || missing[0].ID != "two" || len(r.TodoHunks) != 0 {
		t.Fatalf("the independent pass should finish checking the diff, while the second change needs a card: %+v", missing)
	}
	second := first
	second.ID, second.Key, second.Surface, second.Title, second.Hunks = "two", "second", "help", "Help changed", []string{"two"}
	if err := applyRecord(&r, Input{Cards: []Card{second}}, h); err != nil {
		t.Fatal(err)
	}
	if len(missingCoverage(r, h)) != 0 || len(r.Cards) != 2 || len(r.Independent) != 2 {
		t.Fatal("both changes should be covered by the current review cards")
	}
}

func TestSavedReviewDropsRetiredAuthorFieldsOnWrite(t *testing.T) {
	st := store{dir: t.TempDir(), branch: "feature"}
	writeTest(t, st.dir, "review.json", `{
		"schemaVersion": 1, "branch": "feature", "round": 1,
		"cards": [{"id": "current", "title": "Saved card"}],
		"feedback": [{"id": "question", "card": "current", "text": "Saved question"}],
		"declared": [{"id": "old"}], "authorBaseline": true,
		"undeclared": [{"key": "missed"}], "independentMatches": {"missed": "old"}
	}`)
	saved, err := st.update(func(r *Review) error { r.Summary = "Updated summary"; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Cards) != 1 || saved.Cards[0].ID != "current" || len(saved.Feedback) != 1 || saved.Feedback[0].ID != "question" {
		t.Fatalf("legacy review lost its card or feedback: %+v", saved)
	}
	data, err := os.ReadFile(filepath.Join(st.dir, "review.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"declared"`, `"authorBaseline"`, `"undeclared"`, `"independentMatches"`} {
		if strings.Contains(string(data), field) {
			t.Errorf("the saved review still contains %s", field)
		}
	}
}

func TestScenarioSelectionKeepsUnchangedCardEvidence(t *testing.T) {
	r := Review{Commits: Commits{Head: "current", MergeBase: "base"}, CaptureDirty: []string{"edited"},
		Evidence: []Evidence{{Scenario: "kept", Head: "prior", Base: "base"}, {Scenario: "edited", Head: "prior", Base: "base"}, {Scenario: "sweep", Head: "prior", Base: "base"}}}
	s := []Scenario{{ID: "kept"}, {ID: "edited"}, {ID: "sweep"}}
	got := selectScenarios(r, s, Config{Sweep: []Scenario{{ID: "sweep"}}})
	if !slices.EqualFunc(got, []Scenario{{ID: "edited"}, {ID: "sweep"}}, func(a, b Scenario) bool { return a.ID == b.ID }) {
		t.Fatalf("wrong capture selection: %#v", got)
	}
}

func TestNewCommitInvalidatesSharedCaptureAndKeepsFeedback(t *testing.T) {
	st := store{dir: t.TempDir(), branch: "feature"}
	start := Review{
		Round: 1, Commits: Commits{MergeBase: "base", Head: "prior"},
		Cards: []Card{
			{ID: "changed", Status: "verified", Hunks: []string{"old"}, Scenarios: []string{"shared"}},
			{ID: "unchanged", Status: "verified", Revision: 1, Hunks: []string{"same"}, Evidence: []string{"capture:shared"},
				Claims: []Claim{{Status: "verified", Evidence: []string{"capture:shared"}}, {Status: "verified", Evidence: []string{"capture:separate"}}}},
		},
		Evidence: []Evidence{
			{ID: "capture:shared", Scenario: "shared", Status: "verified", Shots: []Shot{{After: "images/old.png"}}},
			{ID: "capture:separate", Scenario: "separate", Status: "verified"},
		},
		Feedback: []Feedback{{Card: "unchanged", Revision: 1, Action: "approve"}},
	}
	if _, err := st.update(func(r *Review) error {
		start.SchemaVersion, start.Branch = r.SchemaVersion, r.Branch
		*r = start
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r, err := st.update(func(r *Review) error {
		syncReview(r, Commits{MergeBase: "base", Head: "current"}, []Hunk{{ID: "same"}}, nil, nil, false)
		if verified(r, []string{"capture:shared"}) {
			t.Error("record validation accepted a stale capture during the update")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	card := r.Cards[1]
	if r.AllCapture || card.Status != "inferred" || card.Claims[0].Status != "inferred" || card.Claims[1].Status != "verified" ||
		r.Evidence[0].Status != "unverified" || r.Evidence[0].Problem == "" || len(r.Evidence[0].Shots) != 1 {
		t.Fatalf("shared evidence and dependent claims were not selectively invalidated: %+v %+v", card, r.Evidence)
	}
	if card.Revision != 1 || len(r.Feedback) != 1 || r.Feedback[0].Revision != card.Revision {
		t.Fatalf("evidence invalidation discarded existing feedback: %+v", r.Feedback)
	}

	// Older reviews may already have the dirty scenario on disk alongside a
	// verified badge. The first read should present the corrected status.
	start.CaptureDirty = []string{"shared"}
	if err := writeJSON(filepath.Join(st.dir, "review.json"), start); err != nil {
		t.Fatal(err)
	}
	r, err = st.read()
	if err != nil {
		t.Fatal(err)
	}
	if r.Cards[1].Status != "inferred" || r.Evidence[0].Status != "unverified" || !verified(&r, []string{"capture:separate"}) {
		t.Fatalf("old review still displayed stale evidence as verified: %+v", r)
	}
}

func TestWorkingDraftFingerprintsMatchAfterCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	r := testRepo(t)
	writeTest(t, r.root, "README", "initial\n")
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "feature")
	writeTest(t, r.root, "views/new.txt", "new label\n")
	c, err := r.commits("feature", "main", true)
	if err != nil {
		t.Fatal(err)
	}
	working, err := r.hunks(c, []string{"views/**"}, true)
	if err != nil {
		t.Fatal(err)
	}
	commitTest(t, r, "add screen")
	_, committed := snapshot(t, r, "feature", "main")
	if len(working) != 2 || !slices.EqualFunc(working, committed, func(a, b Hunk) bool { return a.ID == b.ID }) {
		t.Fatalf("working cards would not carry to a commit: %#v vs %#v", working, committed)
	}
}
