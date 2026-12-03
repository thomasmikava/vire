package vire

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func codeReviewFixture(t *testing.T, working bool) (store, Commits) {
	t.Helper()
	r := testRepo(t)
	old := "heading\nabove\nkeep\nold first\nold second\ntail\nend\n"
	writeTest(t, r.root, "example.txt", old)
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "change")
	writeTest(t, r.root, "example.txt", strings.ReplaceAll(old, "old ", "new "))
	s := newStore(r, "change")
	if working {
		s = s.draftStore()
		review, err := refreshWorkingReview(t.Context(), s, Config{}, "main", false)
		if err != nil {
			t.Fatal(err)
		}
		return s, review.Commits
	}
	commitTest(t, r, "change")
	commits, _ := snapshot(t, r, "change", "main")
	if _, err := s.update(func(r *Review) error {
		r.Round, r.Commits = 1, commits
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return s, commits
}

func codeActionTest(t *testing.T, h reviewHub, s store, a codeAction) {
	t.Helper()
	if err := h.applyCodeAction(s, a, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func codeStateTest(t *testing.T, s store) codeThreads {
	t.Helper()
	state, err := s.readCodeThreads()
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func codeResultTest(t *testing.T, s store, e inboxEvent, id string, reply codeReply) string {
	t.Helper()
	var in, out bytes.Buffer
	if err := json.NewEncoder(&in).Encode(reply); err != nil {
		t.Fatal(err)
	}
	if err := replyCode(s, id, e.Claim, &in, &out); err != nil {
		t.Fatal(err)
	}
	var result struct{ Status string }
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Status
}

func TestCodeNoteSavesOnlyAPrivateThread(t *testing.T) {
	for _, mode := range []string{"commit", "working"} {
		t.Run(mode, func(t *testing.T) {
			working := mode == "working"
			s, commits := codeReviewFixture(t, working)
			t.Chdir(s.repo.root)
			target, err := parseCodeTarget("https://github.com/example/demo/pull/42")
			if err != nil {
				t.Fatal(err)
			}
			if err := s.updateCodeThreads(func(_ Review, state *codeThreads) error {
				state.saveRemote(&codeSnapshot{Target: target}, nil)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			args := []string{"code-note", "--branch", s.branch}
			if working {
				args = append(args, "--working")
			}
			selection := codeSelection{Path: "example.txt", Base: commits.MergeBase, Head: commits.Head,
				lineRange: lineRange{Side: "after", Start: 4, End: 5}}
			const body = "The two updated values could use the same label."
			add := func(selection codeSelection) error {
				t.Helper()
				data, err := json.Marshal(map[string]any{"body": body, "selection": selection})
				if err != nil {
					t.Fatal(err)
				}
				return run(t.Context(), args, bytes.NewReader(data), io.Discard)
			}
			for range 2 {
				if err := add(selection); err != nil {
					t.Fatal(err)
				}
			}
			stale := selection
			stale.Head = strings.Repeat("a", len(stale.Head))
			if err := add(stale); err == nil {
				t.Fatal("accepted a note for the wrong saved comparison")
			}
			state := codeStateTest(t, s)
			if len(state.Local) != 1 || len(state.Drafts) != 0 || state.Job != nil || state.Remote.Target != target {
				t.Fatalf("the note was duplicated or entered the PR workflow: %+v", state)
			}
			review, err := s.read()
			if err != nil {
				t.Fatal(err)
			}
			thread := s.codeThreadsView(review, state).Local[0]
			if thread.Position == nil || thread.Position.Start != 4 || thread.Position.End != 5 ||
				len(thread.Messages) != 1 || thread.Messages[0].Author != "AI reviewer" || thread.Messages[0].Body != body {
				t.Fatalf("the private note lost its location or text: %+v", thread)
			}
		})
	}
}

func TestCodeThreadsDraftAndQuestionOnWorkingSnapshot(t *testing.T) {
	s, commits := codeReviewFixture(t, true)
	h := reviewHub{dir: t.TempDir()}
	selection := codeSelection{Path: "example.txt", lineRange: lineRange{Side: "after", Start: 4, End: 5}, Base: commits.MergeBase, Head: commits.Head}
	codeActionTest(t, h, s, codeAction{Action: "draft", Selection: selection, Body: "Can we group these?"})
	codeActionTest(t, h, s, codeAction{Action: "question", Selection: selection, Body: "What do these lines change?"})
	codeActionTest(t, h, s, codeAction{Action: "local", Selection: selection, Body: "Personal notes."})
	state := codeStateTest(t, s)
	if len(state.Drafts) != 1 || len(state.Local) != 2 || !slices.Equal(state.Drafts[0].Anchor.Lines, []string{"new first", "new second"}) {
		t.Fatalf("the saved snapshot lost a draft or local thread: %+v", state)
	}
	event := readInboxEvent(t, s)
	if event.Status != "code-question" || event.CodeQuestion == nil || !slices.Equal(event.CodeQuestion.Anchor.Lines, state.Drafts[0].Anchor.Lines) {
		t.Fatalf("the question did not include the saved range: %+v", event)
	}
	id := event.CodeQuestion.ID
	if err := replyCode(s, id, token(), strings.NewReader(`{"phase":"answer","answer":"Wrong claim"}`), io.Discard); err == nil {
		t.Fatal("accepted the wrong agent claim")
	}
	codeResultTest(t, s, event, id, codeReply{Phase: "answer", Answer: "Both values are new."})
	state = codeStateTest(t, s)
	if state.Local[0].Messages[0].Answer != "Both values are new." || state.Drafts[0].Body != "Can we group these?" {
		t.Fatalf("the local answer changed what will be posted: %+v", state)
	}
	codeActionTest(t, h, s, codeAction{Action: "resolve-local", Thread: state.Local[0].ID})
	if !codeStateTest(t, s).Local[0].Resolved || readInboxEvent(t, s).Status != "empty" {
		t.Fatal("the local thread should be resolved and its question should leave the inbox")
	}
}

func TestCodeSendBindsComparisonAccountAndDrafts(t *testing.T) {
	s, commits := codeReviewFixture(t, false)
	h := reviewHub{dir: t.TempDir()}
	target, _ := parseCodeTarget("https://github.com/example/code/pull/42")
	account := codeAccount{ID: "123", Label: "@work", Profile: "work"}
	file := "example.txt"
	r, _ := s.read()
	patch, err := s.localCodePatch(r, file)
	if err != nil {
		t.Fatal(err)
	}
	remote := codeSnapshot{Target: target, Account: account, Base: commits.MergeBase, Head: commits.Head,
		State: "open", Method: "review", Files: []codeRemoteFile{{Path: file, Patch: patch}}}
	if err := s.updateCodeThreads(func(_ Review, state *codeThreads) error { state.saveRemote(&remote, nil); return nil }); err != nil {
		t.Fatal(err)
	}
	selection := codeSelection{Path: file, lineRange: lineRange{Side: "after", Start: 4, End: 5}, Base: remote.Base, Head: remote.Head}
	for _, body := range []string{"First", "Second", "Third"} {
		codeActionTest(t, h, s, codeAction{Action: "draft", Selection: selection, Body: body})
	}
	state := codeStateTest(t, s)
	ids := []string{state.Drafts[0].ID, state.Drafts[1].ID, state.Drafts[2].ID}
	send := codeAction{Action: "send", Preview: state.previewID(), Drafts: ids}
	codeActionTest(t, h, s, send)
	event := readInboxEvent(t, s)
	if event.CodeJob == nil || event.CodeJob.Attempt.Account != account || len(event.CodeJob.Drafts) != 3 {
		t.Fatalf("wrong prepared job: %+v", event)
	}
	if err := h.applyCodeAction(s, send, time.Now()); err == nil {
		t.Fatal("accepted a duplicate submit")
	}
	if err := replyCode(s, event.CodeJob.ID, event.Claim, strings.NewReader(`{"phase":"complete"}`), io.Discard); err == nil {
		t.Fatal("accepted delivery without verification")
	}
	wrongAccount := remote
	wrongAccount.Account = codeAccount{ID: "456", Label: "@personal", Profile: "personal"}
	if got := codeResultTest(t, s, event, event.CodeJob.ID, codeReply{Phase: "checked", Snapshot: &wrongAccount}); got != "review-again" {
		t.Fatalf("wrong account was authorized: %s", got)
	}
	state = codeStateTest(t, s)
	if len(state.Drafts) != 3 || !state.RefreshNeeded || state.Remote.Account != account {
		t.Fatalf("wrong account should preserve the drafts and destination: %+v", state)
	}
	if err := s.updateCodeThreads(func(_ Review, state *codeThreads) error { state.RefreshNeeded = false; return nil }); err != nil {
		t.Fatal(err)
	}
	codeActionTest(t, h, s, send)
	event = readInboxEvent(t, s)
	moved := remote
	writeTest(t, s.repo.root, "follow-up.txt", "An unrelated commit.\n")
	commitTest(t, s.repo, "advance")
	moved.Head = gitTest(t, s.repo, "rev-parse", "HEAD")
	if got := codeResultTest(t, s, event, event.CodeJob.ID, codeReply{Phase: "checked", Snapshot: &moved}); got != "review-again" {
		t.Fatalf("new commits after preview were authorized: %s", got)
	}
	state = codeStateTest(t, s)
	if !state.PRUpdated || len(state.Drafts) != 3 {
		t.Fatalf("the new revision was not shown with preserved drafts: %+v", state)
	}
	send.Preview = state.previewID()
	codeActionTest(t, h, s, send)
	event = readInboxEvent(t, s)
	if got := codeResultTest(t, s, event, event.CodeJob.ID, codeReply{Phase: "checked", Snapshot: &moved}); got != "authorized" {
		t.Fatalf("valid submit was blocked: %s", got)
	}
	otherPR := moved
	otherPR.Target, _ = parseCodeTarget("https://github.com/example/code/pull/43")
	wrongAccount = moved
	wrongAccount.Account = codeAccount{ID: "456", Label: "@personal", Profile: "personal"}
	for _, response := range []codeReply{
		{Phase: "complete", Snapshot: &otherPR, Deliveries: []codeDelivery{{ID: ids[0], Status: "sent", ProviderID: "1"}}},
		{Phase: "complete", Snapshot: &wrongAccount, Deliveries: []codeDelivery{{ID: ids[0], Status: "sent", ProviderID: "1"}}},
		{Phase: "complete", Snapshot: &moved, Deliveries: []codeDelivery{{ID: ids[0], Status: "sent", URL: otherPR.Target.URL + "#confirmed"}}},
	} {
		data, err := json.Marshal(response)
		if err != nil {
			t.Fatal(err)
		}
		if err := replyCode(s, event.CodeJob.ID, event.Claim, bytes.NewReader(data), io.Discard); err == nil {
			t.Fatal("accepted delivery proof from a different PR or account")
		}
		state = codeStateTest(t, s)
		if len(state.Receipts) != 0 || len(state.Drafts) != 3 || state.Job == nil || !state.Job.Writing || state.Remote.Target != target {
			t.Fatalf("rejected delivery changed the approved job or drafts: %+v", state)
		}
	}
	codeResultTest(t, s, event, event.CodeJob.ID, codeReply{Phase: "complete", Deliveries: []codeDelivery{
		{ID: ids[0], Status: "sent", URL: remote.Target.URL + "#confirmed"},
		{ID: ids[1], Status: "unsent", Reason: "Host rejected the comment"},
	}})
	state = codeStateTest(t, s)
	if len(state.Receipts) != 1 || len(state.Drafts) != 2 || state.Drafts[1].Uncertain == nil ||
		state.Drafts[1].Uncertain.AuthorizedAt.IsZero() || !strings.Contains(state.Notice, "1 sent · 1 unsent") {
		t.Fatalf("partial send lost or hid an outcome: %+v", state)
	}
	if err := h.applyCodeAction(s, codeAction{Action: "send", Preview: state.previewID(), Drafts: []string{ids[2]}}, time.Now()); err == nil {
		t.Fatal("uncertain delivery was eligible for duplicate submit")
	}
	codeActionTest(t, h, s, codeAction{Action: "reconcile", ID: ids[2]})
	event = readInboxEvent(t, s)
	unverified := `{"phase":"complete","deliveries":[{"id":"` + ids[2] + `","status":"sent","providerId":"unverified"}]}`
	if err := replyCode(s, event.CodeJob.ID, event.Claim, strings.NewReader(unverified), io.Discard); err == nil {
		t.Fatal("accepted a delivery check without the verified destination")
	}
	codeResultTest(t, s, event, event.CodeJob.ID, codeReply{Phase: "complete", Verified: &codeDeliveryCheck{target.URL, account}, Deliveries: []codeDelivery{{ID: ids[2], Status: "sent", ProviderID: "confirmed-comment"}}})
	state = codeStateTest(t, s)
	if len(state.Drafts) != 1 || state.Drafts[0].ID != ids[1] || len(state.Receipts) != 2 {
		t.Fatalf("checking delivery should keep just the rejected draft: %+v", state)
	}
}

func TestCodeAnchorMapsAnUnchangedRangeThroughRename(t *testing.T) {
	r := testRepo(t)
	old := "intro\nsecond\nthird\nfourth\nfifth\nlead\nold selection\ntail\nend\nfooter\n"
	writeTest(t, r.root, "before.go", old)
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "change")
	first := strings.Replace(old, "old selection", "first selected\nsecond selected", 1)
	writeTest(t, r.root, "before.go", first)
	commitTest(t, r, "change")
	commits, _ := snapshot(t, r, "change", "main")
	before, err := r.diffPatch([]string{commits.MergeBase, commits.Head}, "3")
	if err != nil {
		t.Fatal(err)
	}
	sel := codeSelection{Path: "before.go", Base: commits.MergeBase, Head: commits.Head,
		lineRange: lineRange{Side: "after", Start: 7, End: 8}}
	anchor, err := readCodeAnchor(sel, string(before))
	if err != nil {
		t.Fatal(err)
	}

	gitTest(t, r, "mv", "before.go", "after.go")
	writeTest(t, r.root, "after.go", strings.Replace(first, "lead\n", "lead\ninserted one\ninserted two\n", 1))
	commitTest(t, r, "rename and insert immediately above the anchor")
	next, _ := snapshot(t, r, "change", "main")
	after, err := r.diffPatch([]string{next.MergeBase, next.Head}, "3")
	if err != nil {
		t.Fatal(err)
	}
	files := []codeRemoteFile{{Path: "after.go", OldPath: "before.go", Patch: string(after)}}
	history := newCodeAnchorMap(newStore(r, "change"))
	if moved, ok := anchor.move(files, next.MergeBase, next.Head, history); !ok ||
		moved.Start != 9 || moved.End != 10 || moved.Path != "after.go" {
		t.Fatalf("the unchanged range did not survive the rename: %+v %v", moved, ok)
	}
	if moved, ok := anchor.move(files, next.MergeBase, strings.Repeat("a", 40), history); ok {
		t.Fatalf("a candidate was accepted without the exact Git history: %+v", moved)
	}
}

func TestCodeAnchorRejectsAnotherCopyWhenOriginalWasEdited(t *testing.T) {
	r := testRepo(t)
	old := "first\nlead\nold first\ntrail\nsection one\n\n\n\n\nsecond\nlead\nold second\ntrail\nsection two\n"
	writeTest(t, r.root, "example.txt", old)
	commitTest(t, r, "base")
	gitTest(t, r, "switch", "-c", "change")
	first := strings.ReplaceAll(strings.ReplaceAll(old, "old first", "same call"), "old second", "same call")
	writeTest(t, r.root, "example.txt", first)
	commitTest(t, r, "repeat a line")
	commits, _ := snapshot(t, r, "change", "main")
	patch, err := r.diffPatch([]string{commits.MergeBase, commits.Head}, "3")
	if err != nil {
		t.Fatal(err)
	}
	sel := codeSelection{Path: "example.txt", Base: commits.MergeBase, Head: commits.Head,
		lineRange: lineRange{Side: "after", Start: 3, End: 3}}
	anchor, err := readCodeAnchor(sel, string(patch))
	if err != nil {
		t.Fatal(err)
	}

	writeTest(t, r.root, "example.txt", strings.Replace(first, "same call", "replacement", 1))
	commitTest(t, r, "edit the first copy")
	next, _ := snapshot(t, r, "change", "main")
	nextPatch, err := r.diffPatch([]string{next.MergeBase, next.Head}, "3")
	if err != nil {
		t.Fatal(err)
	}
	history := newCodeAnchorMap(newStore(r, "change"))
	if moved, ok := anchor.move([]codeRemoteFile{{Path: sel.Path, Patch: string(nextPatch)}}, next.MergeBase, next.Head, history); ok {
		t.Fatalf("the edited range was incorrectly moved to the other copy: %+v", moved)
	}
}

func TestCodeReplyStopsIfThreadResolvedElsewhere(t *testing.T) {
	r := codeThreads{Remote: &codeSnapshot{
		State: "open", Threads: []codeThread{{ID: "thread", Resolved: true}},
	}, Drafts: []codeDraft{{ID: "reply", Thread: "thread", Body: "My reply."}}}
	job := codeJob{Action: "send", Drafts: []codeWrite{{ID: "reply", Thread: "thread", Body: "My reply."}}}
	if codeWriteStillApplies(&r, &job, nil) || r.Drafts[0].Body != "My reply." {
		t.Fatal("the resolved thread should block sending and keep the reply")
	}
}

func TestCodeTargetsCanonicalizeProviderAndHost(t *testing.T) {
	for _, tc := range []struct{ link, want, repo, provider string }{
		{"https://GitHub.com/Example/Repo/pull/42/files?q=1", "https://github.com/example/repo/pull/42", "github.com/example/repo", "github"},
		{"https://git.example/group/subgroup/repo/-/merge_requests/8/diffs", "https://git.example/group/subgroup/repo/-/merge_requests/8", "git.example/group/subgroup/repo", "gitlab"},
		{"http://git.example/group/repo/merge_requests/8", "", "", ""},
		{"https://git.example/group/subgroup/repo/merge_requests/8", "https://git.example/group/subgroup/repo/-/merge_requests/8", "git.example/group/subgroup/repo", "gitlab"},
		{"https://bitbucket.org/workspace/repo/pull-requests/5/diff", "https://bitbucket.org/workspace/repo/pull-requests/5", "bitbucket.org/workspace/repo", "bitbucket"},
	} {
		target, err := parseCodeTarget(tc.link)
		if tc.provider == "" {
			if err == nil {
				t.Fatalf("accepted invalid link %s", tc.link)
			}
			continue
		}
		if err != nil || target.URL != tc.want || target.Repository != tc.repo || target.Provider != tc.provider {
			t.Fatalf("normalize %s: %+v %v", tc.link, target, err)
		}
	}
}

func TestCodeAccountsSharedAcrossWorktreesWithReviewOverride(t *testing.T) {
	s, commits := codeReviewFixture(t, false)
	h := reviewHub{dir: t.TempDir()}
	gitTest(t, s.repo, "worktree", "add", "-b", "second", t.TempDir(), "HEAD")
	trees, err := s.repo.worktrees()
	if err != nil || len(trees) != 2 {
		t.Fatalf("cannot find the fixture worktrees: %v %v", trees, err)
	}
	secondRepo, err := openRepo(trees[1].path)
	if err != nil {
		t.Fatal(err)
	}
	second := newStore(secondRepo, "second")
	if _, err := second.update(func(r *Review) error {
		r.Round, r.Commits = 1, commits
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	target, _ := parseCodeTarget("https://github.com/example/code/pull/42")
	work := codeAccount{ID: "123", Label: "@work", Profile: "work"}
	personal := codeAccount{ID: "456", Label: "@personal", Profile: "personal"}
	if err := h.updateRepositorySettings(s.repo.root, func(settings *repositorySettings) {
		settings.ReviewAccounts = map[string]codeAccount{target.Repository: work}
	}); err != nil {
		t.Fatal(err)
	}
	if err := second.updateCodeThreads(func(_ Review, state *codeThreads) error {
		state.Accounts, state.AccountHost = []codeAccount{work, personal}, target.host()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	codeActionTest(t, h, s, codeAction{Action: "refresh", URL: target.URL})
	codeActionTest(t, h, second, codeAction{Action: "refresh", URL: target.URL, Account: &personal})
	firstEvent, secondEvent := readInboxEvent(t, s), readInboxEvent(t, second)
	if firstEvent.CodeJob == nil || secondEvent.CodeJob == nil || firstEvent.CodeJob.Attempt.Account != work ||
		secondEvent.CodeJob.Attempt.Account != personal || firstEvent.Claim == secondEvent.Claim {
		t.Fatalf("parallel reviews shared an account or claim: %+v %+v", firstEvent, secondEvent)
	}
	if err := second.updateCodeThreads(func(_ Review, state *codeThreads) error {
		remote := &codeSnapshot{Target: target, Account: personal, Base: commits.MergeBase, Head: commits.Head, State: "open", Method: "review"}
		return applyCodeReply(second, state, state.Job, codeReply{Phase: "snapshot", Snapshot: remote}, map[string]any{})
	}); err != nil {
		t.Fatal(err)
	}
	settings, err := h.readRepositorySettings(repositoryID(secondRepo.root))
	if err != nil || settings.ReviewAccounts[target.Repository] != work || codeStateTest(t, second).Remote.Account != personal {
		t.Fatalf("a review override should leave the shared preference in place: %+v %v", settings, err)
	}
}

func TestCodeDraftExclusionPersistsAndBlocksSending(t *testing.T) {
	s, commits := codeReviewFixture(t, false)
	h := reviewHub{dir: t.TempDir()}
	file := "example.txt"
	r, _ := s.read()
	patch, err := s.localCodePatch(r, file)
	if err != nil {
		t.Fatal(err)
	}
	target, _ := parseCodeTarget("https://github.com/example/code/pull/42")
	if err := s.updateCodeThreads(func(_ Review, state *codeThreads) error {
		state.saveRemote(&codeSnapshot{Target: target, Account: codeAccount{ID: "123", Label: "@work"}, State: "open",
			Method: "review", Base: commits.MergeBase, Head: commits.Head, Files: []codeRemoteFile{{Path: file, Patch: patch}}}, nil)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	selection := codeSelection{Path: file, lineRange: lineRange{Side: "after", Start: 4, End: 5}, Base: commits.MergeBase, Head: commits.Head}
	codeActionTest(t, h, s, codeAction{Action: "draft", Selection: selection, Body: "Keep this for later."})
	id := codeStateTest(t, s).Drafts[0].ID
	include := false
	codeActionTest(t, h, s, codeAction{Action: "include", ID: id, Included: &include})
	state := codeStateTest(t, s)
	if !state.Drafts[0].Excluded || state.CheckedAt.IsZero() {
		t.Fatalf("the draft choice or PR check time was lost: %+v", state)
	}
	if err := h.applyCodeAction(s, codeAction{Action: "send", Preview: state.previewID(), Drafts: []string{id}}, time.Now()); err == nil {
		t.Fatal("an excluded draft was queued for posting")
	}
	include = true
	codeActionTest(t, h, s, codeAction{Action: "include", ID: id, Included: &include})
	state = codeStateTest(t, s)
	codeActionTest(t, h, s, codeAction{Action: "send", Preview: state.previewID(), Drafts: []string{id}})
	if job := codeStateTest(t, s).Job; job == nil || len(job.Drafts) != 1 || job.Drafts[0].ID != id {
		t.Fatalf("the included draft was not queued: %+v", job)
	}
}

func TestCodePRFileViewedProgressIsScopedToCurrentPatch(t *testing.T) {
	s, commits := codeReviewFixture(t, false)
	h := reviewHub{dir: t.TempDir()}
	file := "example.txt"
	r, _ := s.read()
	patch, err := s.localCodePatch(r, file)
	if err != nil {
		t.Fatal(err)
	}
	target, _ := parseCodeTarget("https://github.com/example/code/pull/42")
	remote := &codeSnapshot{Target: target, Base: commits.MergeBase, Head: commits.Head, Files: []codeRemoteFile{{Path: file, Patch: patch}}}
	if err := s.updateCodeThreads(func(_ Review, state *codeThreads) error { state.saveRemote(remote, nil); return nil }); err != nil {
		t.Fatal(err)
	}
	viewed := true
	selection := codeSelection{Path: file, Base: remote.Base, Head: remote.Head, Target: target.URL}
	codeActionTest(t, h, s, codeAction{Action: "view-pr-file", Selection: selection, Viewed: &viewed})
	state := codeStateTest(t, s)
	if view := s.codePRFileView(r, state, remote.Files[0]); !view.FileViewed || len(view.Viewed) != 2 {
		t.Fatalf("file progress was not saved: %+v", view)
	}
	next := *remote
	refresh := func(content string) codePRFileView {
		t.Helper()
		writeTest(t, s.repo.root, file, content)
		commitTest(t, s.repo, "update PR")
		commits, _ := snapshot(t, s.repo, "change", "main")
		next.Head = commits.Head
		patch, err := s.repo.diffPatch([]string{commits.MergeBase, commits.Head}, "3", file)
		if err != nil {
			t.Fatal(err)
		}
		next.Files = []codeRemoteFile{{Path: file, Patch: string(patch)}}
		snapshot := next
		state.saveRemote(&snapshot, newCodeAnchorMap(s))
		return s.codePRFileView(r, state, next.Files[0])
	}
	view := refresh("heading\nabove\nkeep\nnewer first\nnew second\ntail\nend\n")
	if view.FileViewed || len(view.New) == 0 || viewContainsLine(view.Viewed, "after", 4) ||
		!viewContainsLine(view.Viewed, "after", 5) || !viewContainsLine(view.Viewed, "before", 4) {
		t.Fatalf("updated code should require review: %+v", view)
	}
	view = refresh("heading\nabove\nkeep\nlatest first\nnew second\ntail\nend\n")
	if view.FileViewed || viewContainsLine(view.Viewed, "after", 4) || !viewContainsLine(view.Viewed, "after", 5) {
		t.Fatalf("partially reviewed code lost its progress on a later update: %+v", view)
	}
	next.Target, _ = parseCodeTarget("https://github.com/example/code/pull/43")
	state.saveRemote(&next, newCodeAnchorMap(s))
	if view := s.codePRFileView(r, state, next.Files[0]); view.FileViewed || len(view.Viewed) != 0 {
		t.Fatalf("progress from another PR leaked into this one: %+v", view)
	}
}

func TestFinishRoundWithCodeDraftsNeedsAcknowledgment(t *testing.T) {
	s, commits := codeReviewFixture(t, false)
	h := reviewHub{dir: t.TempDir()}
	selection := codeSelection{Path: "example.txt", lineRange: lineRange{Side: "after", Start: 4, End: 4},
		Base: commits.MergeBase, Head: commits.Head}
	codeActionTest(t, h, s, codeAction{Action: "draft", Selection: selection, Body: "Keep it for the next round."})
	finish := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/round", strings.NewReader(body))
		req.Header.Set("Origin", "http://localhost")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.serveReview(w, req, s, "round", "http://localhost")
		return w
	}
	if response := finish(`{"round":1,"allowUnviewed":true}`); response.Code != http.StatusConflict ||
		!strings.Contains(response.Body.String(), "unsent code drafts") {
		t.Fatalf("finishing silently skipped the drafts: %d %q", response.Code, response.Body)
	}
	if response := finish(`{"round":1,"allowUnviewed":true,"allowDrafts":true}`); response.Code != http.StatusNoContent {
		t.Fatalf("the reviewer could not finish with drafts: %d %q", response.Code, response.Body)
	}
	if review, err := s.read(); err != nil || review.ReviewedRound != 1 || len(codeStateTest(t, s).Drafts) != 1 {
		t.Fatalf("finishing with drafts did not preserve them: %+v %v", review, err)
	}
}

func TestCodeReconcilePreservesCurrentDestinationAndAccount(t *testing.T) {
	oldPR, _ := parseCodeTarget("https://github.com/example/demo/pull/42")
	currentPR, _ := parseCodeTarget("https://github.com/example/demo/pull/43")
	work := codeAccount{ID: "123", Label: "@work"}
	personal := codeAccount{ID: "456", Label: "@personal"}
	for _, current := range []codeSnapshot{
		{Target: currentPR, Account: work},
		{Target: oldPR, Account: personal},
	} {
		stamp := time.Now().Add(-time.Hour)
		state := codeThreads{Remote: &current, CheckedAt: stamp}
		attempt := codeAttempt{Target: oldPR, Account: work}
		state.Drafts = []codeDraft{{ID: "old-draft", Uncertain: &attempt, Body: "A previous comment."}}
		job := &codeJob{Action: "reconcile", Attempt: attempt, Drafts: []codeWrite{{ID: "old-draft"}}}
		reply := codeReply{Phase: "complete", Snapshot: &codeSnapshot{Target: oldPR, Account: work},
			Deliveries: []codeDelivery{{ID: "old-draft", Status: "sent", ProviderID: "provider-comment-1"}}}
		if err := applyCodeReply(store{}, &state, job, reply, map[string]any{}); err != nil {
			t.Fatal(err)
		}
		if state.Remote != &current || state.CheckedAt != stamp || len(state.Drafts) != 0 || len(state.Receipts) != 1 {
			t.Fatalf("reconciling changed the active preview or lost the receipt: %+v", state)
		}
	}
}

func TestCodeWakeReleasesOnlyItsClaimAndPreservesUncertainDelivery(t *testing.T) {
	s, commits := codeReviewFixture(t, false)
	h := reviewHub{dir: t.TempDir()}
	now := time.Now().UTC()
	codeActionTest(t, h, s, codeAction{Action: "refresh", URL: "https://github.com/example/demo/pull/42"})
	wake := token()
	t.Setenv(codeInboxWakeEnv, wake)
	event, err := claimNextFeedback(s, now)
	if err != nil || event.CodeJob == nil {
		t.Fatalf("could not claim the refresh: %+v %v", event, err)
	}
	if err := recoverAgentWake(s, token()); err != nil {
		t.Fatal(err)
	}
	blocked, err := claimNextFeedback(s, now.Add(time.Second))
	if err != nil || blocked.Status != "busy" {
		t.Fatalf("a different wake released the live claim: %+v %v", blocked, err)
	}
	connection := agentConnection{ID: token(), Command: []string{"/usr/bin/git", "version"},
		Question: event.CodeJob.ID, Outcome: "waking", WakeID: wake}
	if err := writeJSON(h.connectionPath(s), connection); err != nil {
		t.Fatal(err)
	}
	workerErr := errors.New("simulated worker stopped before publishing")
	if err := h.finishWake(s, connection, workerErr); err != nil {
		t.Fatal(err)
	}
	newWake := token()
	t.Setenv(codeInboxWakeEnv, newWake)
	next, err := claimNextFeedback(s, now.Add(2*time.Second))
	if err != nil || next.CodeJob == nil || next.CodeJob.ID != event.CodeJob.ID || next.Claim == event.Claim {
		t.Fatalf("the expired worker's job did not become available: %+v %v", next, err)
	}
	if err := s.updateCodeThreads(func(_ Review, state *codeThreads) error {
		state.Job.Action, state.Job.Writing = "send", true
		state.Job.Attempt.Head, state.Job.Attempt.AuthorizedAt = commits.Head, now
		state.Job.Drafts = []codeWrite{{ID: "in-flight", Body: "A comment that may have reached Git."}}
		state.Drafts = []codeDraft{{ID: "in-flight", Body: "A comment that may have reached Git."}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	connection.WakeID = newWake
	if err := writeJSON(h.connectionPath(s), connection); err != nil {
		t.Fatal(err)
	}
	if err := h.finishWake(s, connection, workerErr); err != nil {
		t.Fatal(err)
	}
	done := codeStateTest(t, s)
	if done.Job != nil || len(done.Drafts) != 1 || done.Drafts[0].Uncertain == nil ||
		done.Drafts[0].Uncertain.Head != commits.Head {
		t.Fatalf("an authorized write should be uncertain on failure: %+v", done)
	}
}

func TestCodeDraftCreationIsIdempotentAfterDisconnect(t *testing.T) {
	s, commits := codeReviewFixture(t, false)
	h := reviewHub{dir: t.TempDir()}
	selection := codeSelection{Path: "example.txt", lineRange: lineRange{Side: "after", Start: 4, End: 4},
		Base: commits.MergeBase, Head: commits.Head}
	request := codeAction{Action: "draft", Selection: selection, Body: "Keep one draft.", CreationID: token()}
	codeActionTest(t, h, s, request)
	codeActionTest(t, h, s, request)
	state := codeStateTest(t, s)
	if len(state.Drafts) != 1 {
		t.Fatalf("retry created another draft: %+v", state.Drafts)
	}
	codeActionTest(t, h, s, codeAction{Action: "discard", ID: state.Drafts[0].ID})
	codeActionTest(t, h, s, request)
	if len(codeStateTest(t, s).Drafts) != 0 {
		t.Fatal("retry resurrected a discarded draft")
	}
	request.CreationID = token()
	codeActionTest(t, h, s, request)
	if len(codeStateTest(t, s).Drafts) != 1 {
		t.Fatal("a new request did not create its own draft")
	}
}

func TestCodeLinkSavesSnapshotBeforeRememberingAccount(t *testing.T) {
	s, commits := codeReviewFixture(t, false)
	h := reviewHub{dir: t.TempDir()}
	target, _ := parseCodeTarget("https://github.com/example/demo/pull/42")
	account := codeAccount{ID: "123", Label: "@work"}
	codeActionTest(t, h, s, codeAction{Action: "refresh", URL: target.URL})
	event := readInboxEvent(t, s)
	if event.CodeJob == nil {
		t.Fatalf("no link job: %+v", event)
	}
	snapshot := codeSnapshot{Target: target, Account: account, Base: commits.MergeBase, Head: commits.Head, State: "open", Method: "review"}
	codeResultTest(t, s, event, event.CodeJob.ID, codeReply{Phase: "snapshot", Snapshot: &snapshot})
	settings, err := h.readRepositorySettings(repositoryID(s.repo.root))
	if err != nil || len(settings.ReviewAccounts) != 0 {
		t.Fatalf("the agent touched hub settings: %+v %v", settings, err)
	}

	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := (reviewHub{dir: blocked}).savePendingCodeAccounts(s); err == nil {
		t.Fatal("expected the settings write to fail")
	}
	state := codeStateTest(t, s)
	if state.Remote == nil || state.Remote.Target != target || state.Remote.Account != account ||
		state.PendingAccounts[target.Repository].Account != account {
		t.Fatalf("a settings failure lost the link or preference: %+v", state)
	}

	request := httptest.NewRequest(http.MethodGet, "/code-threads", nil)
	response := httptest.NewRecorder()
	h.serveCodeThreads(response, request, s, "code-threads")
	settings, err = h.readRepositorySettings(repositoryID(s.repo.root))
	if response.Code != http.StatusOK || err != nil || settings.ReviewAccounts[target.Repository] != account ||
		len(codeStateTest(t, s).PendingAccounts) != 0 {
		t.Fatalf("the hub did not persist the account: %d %+v %v", response.Code, settings, err)
	}
}

func TestCodeDraftConflictAndFirstDestination(t *testing.T) {
	s, commits := codeReviewFixture(t, false)
	h := reviewHub{dir: t.TempDir()}
	selection := codeSelection{Path: "example.txt", lineRange: lineRange{Side: "after", Start: 4, End: 4}, Base: commits.MergeBase, Head: commits.Head}
	original := "Read by both tabs."
	codeActionTest(t, h, s, codeAction{Action: "draft", Selection: selection, Body: original})
	id := codeStateTest(t, s).Drafts[0].ID
	codeActionTest(t, h, s, codeAction{Action: "edit", ID: id, ExpectedBody: &original, Body: "Saved in the first tab."})
	if err := h.applyCodeAction(s, codeAction{Action: "edit", ID: id, ExpectedBody: &original, Body: "Stale edit."}, time.Now()); err == nil ||
		codeStateTest(t, s).Drafts[0].Body != "Saved in the first tab." {
		t.Fatal("the second tab overwrote the latest draft")
	}

	first, _ := parseCodeTarget("https://github.com/example/demo/pull/42")
	next, _ := parseCodeTarget("https://github.com/example/demo/pull/43")
	if err := s.updateCodeThreads(func(_ Review, state *codeThreads) error {
		state.saveRemote(&codeSnapshot{Target: first}, nil)
		if state.Drafts[0].Target != first.URL {
			t.Fatal("the first confirmed destination did not bind the draft")
		}
		// Older versions left the destination empty after connecting.
		state.Drafts = append(state.Drafts, codeDraft{ID: "legacy", Body: "Old draft.", Anchor: state.Drafts[0].Anchor})
		state.saveRemote(&codeSnapshot{Target: next, Threads: []codeThread{{ID: "same-thread"}}}, nil)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, draft := range codeStateTest(t, s).Drafts {
		if draft.Target != first.URL {
			t.Fatalf("draft %s followed the new destination: %q", draft.ID, draft.Target)
		}
	}
	reply := codeAction{Action: "draft", Thread: "same-thread", Body: "A reply for the first PR.", Selection: codeSelection{Target: first.URL}}
	if err := h.applyCodeAction(s, reply, time.Now()); err == nil {
		t.Fatal("a stale reply was saved to a different PR")
	}
	reply.Selection.Target = next.URL
	codeActionTest(t, h, s, reply)
	if draft := codeStateTest(t, s).Drafts[2]; draft.Target != next.URL || draft.Thread != "same-thread" {
		t.Fatalf("the current reply was not attached: %+v", draft)
	}
}

func TestCodeAnchorFollowsRenameOfAnAddedFile(t *testing.T) {
	s, first := codeReviewFixture(t, false)
	writeTest(t, s.repo.root, "added.txt", "first\nsecond\nthird\n")
	commitTest(t, s.repo, "add a file")
	first, _ = snapshot(t, s.repo, "change", "main")
	patch, err := s.repo.diffPatch([]string{first.MergeBase, first.Head}, "3", "added.txt")
	if err != nil {
		t.Fatal(err)
	}
	selection := codeSelection{Path: "added.txt", Base: first.MergeBase, Head: first.Head,
		lineRange: lineRange{Side: "after", Start: 2, End: 2}}
	anchor, err := readCodeAnchor(selection, string(patch))
	if err != nil {
		t.Fatal(err)
	}

	gitTest(t, s.repo, "mv", "added.txt", "renamed.txt")
	commitTest(t, s.repo, "rename the added file")
	next, _ := snapshot(t, s.repo, "change", "main")
	patch, err = s.repo.diffPatch([]string{next.MergeBase, next.Head}, "3", "renamed.txt")
	if err != nil {
		t.Fatal(err)
	}
	files := []codeRemoteFile{{Path: "renamed.txt", Patch: string(patch)}}
	moved, ok := anchor.move(files, next.MergeBase, next.Head, newCodeAnchorMap(s))
	if !ok || moved.Path != "renamed.txt" || moved.Start != 2 {
		t.Fatalf("the added file lost its PR anchor after a rename: %+v", moved)
	}
	view := s.codeThreadsView(Review{Commits: next}, codeThreads{Local: []codeThread{{ID: "local", Anchor: anchor}}})
	if view.Local[0].Position == nil || view.Local[0].Position.Path != moved.Path {
		t.Fatalf("the local comparison lost the renamed anchor: %+v", view.Local[0])
	}
}

func TestCodeRefreshPreservesOriginalOutdatedLines(t *testing.T) {
	_, commits := codeReviewFixture(t, false)
	target, _ := parseCodeTarget("https://github.com/example/demo/pull/42")
	a := codeAnchor{Path: "example.txt", Base: commits.MergeBase, Head: commits.Head,
		lineRange: lineRange{Side: "after", Start: 4, End: 4}, Lines: []string{"old code"}}
	link := codeSnapshot{Target: target, Base: commits.MergeBase, Head: strings.Repeat("a", 40), State: "open", Method: "review",
		Account: codeAccount{ID: "123", Label: "@work"}, Threads: []codeThread{{ID: "thread", Outdated: true, Anchor: a}}}
	if err := link.validate(); err != nil {
		t.Fatal(err)
	}
	var state codeThreads
	state.saveRemote(&link, nil)
	next := link
	next.Head = strings.Repeat("b", 40)
	next.Threads = []codeThread{{ID: "thread", Outdated: true, Anchor: codeAnchor{Path: a.Path},
		Messages: []codeMessage{{ID: "reply", Body: "Latest thread history"}}}}
	if err := next.validate(); err != nil {
		t.Fatal(err)
	}
	if next.Threads[0].Anchor.Head != "" {
		t.Fatal("validation mislabeled an outdated anchor with the current commit")
	}
	state.saveRemote(&next, nil)
	got := state.Remote.Threads[0]
	if got.Anchor.Head != a.Head || got.Anchor.lineRange != a.lineRange || !slices.Equal(got.Anchor.Lines, a.Lines) ||
		len(got.Messages) != 1 || got.Messages[0].ID != "reply" {
		t.Fatalf("refresh lost the original lines or the latest conversation: %+v", got)
	}
}
