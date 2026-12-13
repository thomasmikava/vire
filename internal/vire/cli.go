package vire

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"vire/schemas"
)

const usage = `Vire reviews what a code change does for users.

  init                       Install Vire skills for existing agent directories
  schema [review|record|config|capture-setup|flow]
  snapshot  [--branch NAME] [--base REF] [--adopt]  Save the current working tree
  diff      [--branch NAME] [--base REF] [--changed] [--working]
  record    [--branch NAME] [--working] < record.json
  check     [--branch NAME] [--working] [--coverage-only | --final]
  capture   [plan|approve|profiles|status] [--branch NAME] [--wait] [--working] [--rerun]
  capture plan [--branch NAME] [--working] --profile NAME
  capture plan [--branch NAME] [--working] --setup < setup.json
  review    [--branch NAME] [--no-open|--json] [--working] [--activity reviewing|saved]
  reviews   [--no-open]     Open the local list of reviews
  instructions              Print this repository's AI review instructions
  inbox     [--branch NAME] [--working] [--follow | --wait [--timeout 5m]]
  agent listen --host codex|claude [--branch NAME] [--no-open] [--working]
  agent start --host codex|claude [--branch NAME] [--base REF] [--no-open] [--working]
  agent     [status|connect|disconnect] [--branch NAME] [--working] [-- WAKE_COMMAND ...]
  reply     [--branch NAME] [--working] (--question ID | --request ID | --lines ID | --code ID) --claim TOKEN < reply
  code-note [--branch NAME] [--working] < note.json  Save a private inline comment
  code-protocol             Print the agent protocol for inline code review
  lines     [--branch NAME] [--working] --request ID [--all]
  notes     [--branch NAME] [--working] --item ID
  export    --out NEW_DIRECTORY [--branch NAME] [--working]
  feedback  [--out NEW_DIRECTORY] [--branch NAME] [--working]
  resource  prepare|ready|cancel|run|list|finish [--branch NAME] [--working]
  clean     [--branch NAME] [--working]
`

type cliOptions struct {
	branch, base, out, activity                                string
	working, changed, hook, noOpen, readOnly, jsonOutput, wait bool
	adopt, captureSetup                                        bool
	coverageOnly, final                                        bool
}

type coverageError struct{ count int }

var version = "dev"

func (e coverageError) Error() string {
	return fmt.Sprintf("%d user-visible diff entries need a card or a reason why they have no user impact", e.count)
}

func Run(args []string, in io.Reader, out, stderr io.Writer) int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, args, in, out); err != nil {
		fmt.Fprintln(stderr, err)
		if len(args) > 0 && args[0] == "check" {
			return 2
		}
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	return 0
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 || slices.Contains([]string{"help", "--help", "-h"}, args[0]) {
		_, err := io.WriteString(out, usage)
		return err
	}
	command, args := args[0], args[1:]
	switch command {
	case "--version", "version":
		if len(args) != 0 {
			return errors.New("version takes no arguments")
		}
		_, err := fmt.Fprintln(out, "Vire", version)
		return err
	case "_stop-page":
		if len(args) != 0 {
			return errors.New("invalid stop arguments")
		}
		hub, err := localReviewHub()
		if err != nil {
			return err
		}
		return hub.stopPage(ctx)
	case "_worker":
		return runWorker(ctx, in, out)
	case "_serve":
		if len(args) != 1 {
			return errors.New("invalid server arguments")
		}
		return (reviewHub{dir: args[0]}).serve(ctx)
	case "code-protocol":
		if len(args) != 0 {
			return errors.New("code-protocol takes no arguments")
		}
		data, err := skills.ReadFile("skills/vire-feedback/references/code-review.md")
		if err != nil {
			return err
		}
		_, err = out.Write(data)
		return err
	case "schema":
		name := "review"
		if len(args) == 1 {
			name = args[0]
		} else if len(args) > 1 {
			return errors.New("schema accepts one name")
		}
		data, err := schemas.Read(name)
		if err != nil {
			return err
		}
		_, err = out.Write(data)
		return err
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(out)
	var o cliOptions
	flags.StringVar(&o.branch, "branch", "", "branch to review, defaults to the current branch")
	flags.StringVar(&o.base, "base", "", "base branch or commit")
	if slices.Contains([]string{"diff", "record", "check", "capture", "review", "inbox", "agent", "reply", "code-note", "lines", "notes", "feedback", "export", "resource", "clean"}, command) {
		flags.BoolVar(&o.working, "working", false, "use the saved working-tree snapshot for this branch")
	}
	sub := ""
	var rerun bool
	var profile, question, request, claim, reviewerHost, noteItem, lookupID, codeID string
	var resourceKind, resourceLabel, resourceID string
	var allFileChanges bool
	var legacyAuthor, legacyReviewer bool
	var inbox inboxOptions
	switch command {
	case "init", "instructions", "code-note":
	case "snapshot":
		flags.BoolVar(&o.adopt, "adopt", false, "convert a matching legacy same-commit review in place")
	case "diff":
		flags.BoolVar(&o.changed, "changed", false, "only hunks awaiting an independent check")
		flags.BoolVar(&o.readOnly, "read-only", false, "read the diff without updating the review")
	case "record":
		// Older installed skills still use these options.
		flags.BoolVar(&legacyAuthor, "author", false, "deprecated compatibility option")
		flags.BoolVar(&legacyReviewer, "reviewer", false, "deprecated compatibility option")
	case "check":
		flags.BoolVar(&o.final, "final", false, "require answered checks, independent review and a current final pass")
		flags.BoolVar(&o.hook, "stop-hook", false, "accept Claude Code Stop hook JSON")
		flags.BoolVar(&o.coverageOnly, "coverage-only", false, "check that changes have cards without requiring capture")
	case "capture":
		flags.BoolVar(&o.wait, "wait", false, "wait up to five minutes for reviewer approval")
		if len(args) > 0 && slices.Contains([]string{"plan", "approve", "profiles", "status"}, args[0]) {
			sub, args = args[0], args[1:]
		}
		if sub == "" {
			flags.BoolVar(&rerun, "rerun", false, "repeat all checks with fresh data, including verified scenarios")
		}
		if sub == "plan" {
			flags.StringVar(&profile, "profile", "", "use a reusable capture setup from this repository")
			flags.BoolVar(&o.captureSetup, "setup", false, "read capture setup for this review as JSON on stdin")
		}
	case "review":
		flags.BoolVar(&o.noOpen, "no-open", false, "print the local page URL")
		flags.BoolVar(&o.jsonOutput, "json", false, "print current review JSON")
		flags.StringVar(&o.activity, "activity", "", "show this review as reviewing or saved on the reviews page")
	case "resource":
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			sub, args = args[0], args[1:]
		}
		flags.StringVar(&resourceKind, "kind", "", "scratch, docker-container, docker-volume, or manual")
		flags.StringVar(&resourceLabel, "label", "", "short resource name for the reviewer")
		flags.StringVar(&resourceID, "id", "", "resource ID from vire resource prepare")
	case "reviews":
		flags.BoolVar(&o.noOpen, "no-open", false, "print the local review list URL")
	case "inbox":
		flags.BoolVar(&inbox.wait, "wait", false, "wait for the next question")
		flags.BoolVar(&inbox.follow, "follow", false, "stream questions until disconnected")
		flags.DurationVar(&inbox.timeout, "timeout", 5*time.Minute, "maximum wait for a single question")
	case "agent":
		sub = "status"
		if len(args) > 0 && slices.Contains([]string{"listen", "start", "status", "connect", "disconnect"}, args[0]) {
			sub, args = args[0], args[1:]
		}
		if sub == "start" || sub == "listen" {
			flags.StringVar(&reviewerHost, "host", "", "local reviewer host (codex or claude)")
			flags.BoolVar(&o.noOpen, "no-open", false, "print the review URL without opening the browser")
		}
	case "reply":
		flags.StringVar(&question, "question", "", "question ID from vire inbox")
		flags.StringVar(&request, "request", "", "change request ID from vire inbox")
		flags.StringVar(&lookupID, "lines", "", "line lookup ID from vire inbox")
		flags.StringVar(&codeID, "code", "", "code review event ID from vire inbox")
		flags.StringVar(&claim, "claim", "", "claim token from vire inbox")
	case "lines":
		flags.StringVar(&lookupID, "request", "", "line lookup ID from vire inbox")
		flags.BoolVar(&allFileChanges, "all", false, "show the whole saved file diff with context")
	case "notes":
		flags.StringVar(&noteItem, "item", "", "review item ID whose private notes to read")
	case "feedback", "export":
		flags.StringVar(&o.out, "out", "", "new directory for exported files")
	case "clean":
	default:
		return fmt.Errorf("unknown command %q, run vire help", command)
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if profile != "" && o.captureSetup {
		return errors.New("choose --profile or --setup")
	}
	if legacyAuthor && legacyReviewer {
		return errors.New("choose --author or --reviewer")
	}
	if o.activity != "" && (o.jsonOutput || (o.activity != "reviewing" && o.activity != "saved")) {
		return errors.New("use --activity reviewing or --activity saved with the review URL")
	}
	if flags.NArg() > 0 && !(command == "agent" && sub == "connect") {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if o.final && (o.hook || o.coverageOnly) {
		return errors.New("--final requires a full check")
	}
	if command == "reviews" {
		hub, err := localReviewHub()
		if err != nil {
			return err
		}
		address, err := hub.ensureServing(ctx)
		if err != nil {
			return err
		}
		return openReviewURL(address, o.noOpen, out)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	var hook struct {
		Cwd    string `json:"cwd"`
		Active bool   `json:"stop_hook_active"`
	}
	if o.hook {
		if err := json.NewDecoder(in).Decode(&hook); err != nil {
			return err
		}
		if hook.Cwd != "" {
			cwd = hook.Cwd
		}
		o.working = true
	}
	r, err := openRepo(cwd)
	if err != nil {
		return err
	}
	if o.hook {
		// During a review of a different branch there may be no source edits here.
		if _, err := os.Stat(filepath.Join(r.root, ".vire", "config.json")); errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	if command == "init" {
		return initProject(r, out)
	}
	if command == "instructions" {
		hub, err := localReviewHub()
		if err != nil {
			return err
		}
		instructions, err := hub.reviewInstructions(r.root)
		if err != nil || instructions == "" {
			return err
		}
		_, err = fmt.Fprintln(out, strings.TrimSuffix(instructions, "\n"))
		return err
	}
	branch, err := r.branch(o.branch)
	if err != nil {
		return err
	}
	committedStore := newStore(r, branch)
	s := committedStore
	if o.working || command == "snapshot" && !o.adopt {
		s, err = committedStore.workingStore()
		if err != nil {
			return err
		}
	}
	if command == "capture" {
		switch sub {
		case "profiles":
			return captureProfiles(ctx, s, out)
		case "status":
			return captureStatus(s, out)
		}
	}
	switch command {
	case "resource":
		hub, err := localReviewHub()
		if err != nil {
			return err
		}
		return hub.resourceCommand(ctx, s, sub, resourceKind, resourceLabel, resourceID, in, out)
	case "code-note":
		return saveAgentCodeNote(s, in, out)
	case "lines":
		return showLineContext(s, lookupID, allFileChanges, out)
	case "notes":
		notes, err := s.notesForItem(noteItem)
		if err != nil {
			return err
		}
		return encode(out, notes)
	case "inbox":
		return inboxCommand(ctx, s, inbox, out)
	case "reply":
		if codeID != "" {
			if lookupID != "" || question != "" || request != "" {
				return errors.New("choose one reply ID")
			}
			return replyCode(s, codeID, claim, in, out)
		}
		if lookupID != "" {
			if question != "" || request != "" {
				return errors.New("choose --question, --request, or --lines")
			}
			return replyToLineLookup(s, lookupID, claim, in, out)
		}
		if request != "" {
			if question != "" {
				return errors.New("choose --question or --request")
			}
			return replyCommand(s, request, claim, true, in, out)
		}
		return replyCommand(s, question, claim, false, in, out)
	case "agent":
		hub, err := localReviewHub()
		if err != nil {
			return err
		}
		if sub != "start" && sub != "listen" {
			return hub.agentCommand(ctx, s, sub, flags.Args(), out)
		}
		if !supportedReviewerHost(reviewerHost) {
			return errors.New("choose --host codex or --host claude")
		}
		if os.Getenv("VIRE_BACKGROUND_REVIEWER") == "1" {
			return errors.New("this session is already the background agent for this review")
		}
		if sub == "listen" {
			if o.base != "" {
				return errors.New("agent listen uses the base of the saved review")
			}
			saved, err := s.read()
			if err != nil {
				return err
			}
			if saved.Round == 0 || strings.TrimSpace(saved.Summary) == "" {
				return errors.New("record the review in this chat before connecting a follow-up agent")
			}
			return hub.queueReviewer(ctx, s, reviewerHost, saved.Commits, o.noOpen, true, out)
		}
	}
	c, l, configHash, err := configs(r)
	if err != nil {
		return err
	}
	liveCoverage := o.hook || command == "check" && o.working && o.coverageOnly
	if command == "snapshot" || liveCoverage {
		actual, err := r.branch("")
		if err != nil {
			return err
		}
		if branch != actual {
			return errors.New("choose the branch in the current checkout to save its working tree")
		}
	}
	if command == "snapshot" {
		review, err := refreshWorkingReview(ctx, s, c, o.base, o.adopt)
		if err != nil {
			return err
		}
		return encode(out, map[string]any{"branch": branch, "commits": review.Commits, "round": review.Round, "working": true})
	}
	if command == "clean" {
		hub, err := localReviewHub()
		if err != nil {
			return err
		}
		if err := hub.cleanReview(ctx, s); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Cleaned review for %s\n", s.branch)
		return err
	}
	if command == "feedback" {
		return exportFeedback(s, o.out, out)
	}
	if command == "export" {
		return exportReview(s, o.out, out)
	}
	before, err := s.read()
	if err != nil {
		return err
	}
	if o.base == "" {
		o.base = before.Commits.BaseRef
	}
	if o.base == "" {
		o.base = c.Base
	}
	if liveCoverage {
		return checkLiveWorkingTree(r, committedStore, before, branch, o.base, c.Visible, o.hook, out)
	}
	if o.working && !before.Working && !o.readOnly {
		if branch != currentBranch(r) {
			return errors.New("check out the review branch and run vire snapshot first")
		}
		before, err = refreshWorkingReview(ctx, s, c, o.base, false)
		if err != nil {
			return err
		}
	}
	if before.Working && o.base != "" && o.base != before.Commits.BaseRef {
		return errors.New("run vire snapshot --base REF to change the working review base")
	}
	commits := before.Commits
	gitRepo := r
	liveWorking := o.working && !before.Working
	if liveWorking && branch != currentBranch(r) {
		return errors.New("check out the review branch and run vire snapshot first")
	}
	if before.Working {
		o.working = true
		gitRepo = s.snapshotRepository()
	} else {
		commits, err = r.commits(branch, o.base, liveWorking)
		if err != nil {
			return err
		}
	}
	hunks, err := gitRepo.hunks(commits, c.Visible, liveWorking)
	if err != nil {
		return err
	}
	var flows, oldFlows []Flow
	rewrite := false
	if before.Commits != commits && !o.working {
		flows, err = flowFiles(gitRepo, commits.Head)
		if err != nil {
			return err
		}
		oldFlows, err = flowFiles(gitRepo, commits.MergeBase)
		if err != nil {
			return err
		}
		if before.Commits.Head != "" && before.Commits.Head != commits.Head {
			_, ancestryErr := r.git("merge-base", "--is-ancestor", before.Commits.Head, commits.Head)
			rewrite = ancestryErr != nil
		}
	}
	if command == "diff" && o.readOnly {
		if o.changed && before.Commits != commits {
			return errors.New("refresh the review with vire diff before requesting the changed hunks")
		}
		return sendDiff(out, before, commits, hunks, o.changed)
	}
	var record Input
	if command == "record" {
		legacy := struct {
			*Input
			IndependentMatches json.RawMessage `json:"independentMatches"`
		}{Input: &record}
		if err := decode(io.LimitReader(in, 4<<20), &legacy); err != nil {
			return fmt.Errorf("record JSON: %w", err)
		}
	}
	var draft Review
	if !o.working && before.Commits != commits {
		ds := s.draftStore()
		draft, err = ds.read()
		if err != nil {
			return err
		}
	}
	res, err := s.update(func(review *Review) error {
		// A concurrent review refresh can safely be reused when the target is identical.
		if review.Commits != before.Commits && review.Commits != commits {
			return errors.New("review moved while reading Git; retry")
		}
		syncReview(review, commits, hunks, flows, oldFlows, rewrite)
		syncVisualChanges(review, hunks, c)
		if len(draft.Cards) > 0 && (before.Commits != commits || before.Round == 0) {
			if err := promoteDraft(review, draft, hunks); err != nil {
				return err
			}
		}
		if command == "record" {
			return applyRecord(review, record, hunks)
		}
		return nil
	})
	if err != nil {
		return err
	}
	switch command {
	case "diff":
		return sendDiff(out, res, commits, hunks, o.changed)
	case "record":
		return encode(out, map[string]any{"branch": branch, "cards": len(res.Cards), "path": s.dir})
	case "check":
		readiness := captureReadiness(s, res, c, configHash)
		coverage := res
		if o.working && s.dir != committedStore.dir {
			// Cards already recorded for committed changes cover the matching worktree hunks.
			committed, readErr := committedStore.read()
			if readErr != nil {
				return readErr
			}
			coverage.Cards = append(coverage.Cards, committed.Cards...)
			coverage.Dismissals = append(coverage.Dismissals, committed.Dismissals...)
		}
		missing := missingCoverage(coverage, hunks)
		output := map[string]any{"missing": nonNil(missing)}
		var quality qualityReport
		if !o.coverageOnly && !o.hook {
			output["readiness"] = readiness
			quality = assessQuality(res, readiness)
			if len(missing) > 0 {
				quality.Status = "pending"
				quality.Issues = append(quality.Issues, "cover the remaining visible changes")
			}
			output["quality"] = quality
			if warnings := briefingWarnings(res); len(warnings) > 0 {
				output["briefingWarnings"] = warnings
			}
			if gaps := unmappedVisualStates(res); len(gaps) > 0 {
				output["flowGaps"] = gaps
			}
		}
		if len(missing) > 0 {
			if o.hook {
				return fmt.Errorf("Vire: run vire diff --working, record the missing changes with vire record --working, then run vire check --working. %w", coverageError{len(missing)})
			}
			if err := encode(out, output); err != nil {
				return err
			}
			return coverageError{len(missing)}
		}
		if err := encode(out, output); err != nil {
			return err
		}
		if !o.coverageOnly && !o.hook && readiness.Status == "draft" {
			return errCaptureDraft
		}
		if o.final && quality.Status == "pending" {
			return errors.New("review incomplete. See quality in the check result")
		}
		return nil
	case "review":
		if o.jsonOutput {
			readiness := captureReadiness(s, res, c, configHash)
			res.Readiness = &readiness
			return encode(out, res)
		}
		return openReview(ctx, s, o.noOpen, o.activity, out)
	case "agent":
		hub, err := localReviewHub()
		if err != nil {
			return err
		}
		return hub.queueReviewer(ctx, s, reviewerHost, res.Commits, o.noOpen, false, out)
	case "capture":
		hub, _ := localReviewHub()
		return hub.captureCommand(ctx, s, res, c, l, configHash, captureOptions{sub: sub, wait: o.wait, setup: o.captureSetup, profile: profile, rerun: rerun}, in, out)
	}
	return nil
}

func currentBranch(r repository) string {
	branch, _ := r.branch("")
	return branch
}

func checkLiveWorkingTree(r repository, committedStore store, saved Review, branch, base string, visible []string, hook bool, out io.Writer) error {
	commits, err := r.commits(branch, base, true)
	if err != nil {
		return err
	}
	hunks, err := r.hunks(commits, visible, true)
	if err != nil {
		return err
	}
	committed, err := committedStore.read()
	if err != nil {
		return err
	}
	saved.Cards = append(saved.Cards, committed.Cards...)
	saved.Dismissals = append(saved.Dismissals, committed.Dismissals...)
	missing := missingCoverage(saved, hunks)
	if hook {
		if len(missing) > 0 {
			return fmt.Errorf("Vire: run vire snapshot, record the missing changes with vire record --working, then run vire check --working --coverage-only. %w", coverageError{len(missing)})
		}
		return nil
	}
	if err := encode(out, map[string]any{"missing": missing}); err != nil {
		return err
	}
	if len(missing) > 0 {
		return coverageError{len(missing)}
	}
	return nil
}

func promoteDraft(r *Review, draft Review, hunks []Hunk) error {
	lookup := lookupHunks(hunks)
	var promoted Input
	for _, card := range draft.Cards {
		if len(card.Hunks) == 0 || card.Change == "removed" || card.Change == "pending" {
			continue
		}
		if _, ok := cardFingerprint(card.Hunks, lookup); ok {
			// The matching source can be carried forward. Its draft test
			// results cannot verify a different saved comparison.
			if card.Status == "verified" {
				card.Status = "inferred"
			}
			card.Evidence = nil
			card.Claims = slices.Clone(card.Claims)
			for i := range card.Claims {
				claim := &card.Claims[i]
				if claim.Status == "verified" {
					claim.Status = "inferred"
				}
				claim.Answers = ""
			}
			promoted.Cards = append(promoted.Cards, card)
		}
	}
	for _, d := range draft.Dismissals {
		if _, ok := lookup[d.Hunk]; ok {
			promoted.Dismissals = append(promoted.Dismissals, d)
		}
	}
	if len(promoted.Cards) > 0 {
		promoted.Scenarios = draft.Scenarios
		// Merge only the questions for promoted cards. Results and final
		// independent readings belong to the original comparison.
		replacing := func(q OutcomeCheck) bool {
			return slices.ContainsFunc(promoted.Cards, func(c Card) bool { return c.ID == q.Card })
		}
		checks := slices.DeleteFunc(slices.Clone(r.Checks), replacing)
		for _, q := range draft.Checks {
			if replacing(q) {
				checks = append(checks, q)
			}
		}
		promoted.Checks = &checks
	}
	if len(promoted.Cards) == 0 && len(promoted.Dismissals) == 0 {
		return nil
	}
	return applyRecord(r, promoted, hunks)
}

func sendDiff(out io.Writer, r Review, c Commits, hunks []Hunk, changed bool) error {
	if changed && r.Round > 0 {
		hunks = slices.DeleteFunc(hunks, func(h Hunk) bool { return !slices.Contains(r.TodoHunks, h.ID) })
	}
	// The independent pass receives no summaries, cards, decisions or reviewer feedback.
	return encode(out, map[string]any{"branch": r.Branch, "commits": c, "round": r.Round, "hunks": nonNil(hunks)})
}

func safeRelative(path string) bool {
	return path != "" && !strings.ContainsAny(path, "\\:\x00") && filepath.IsLocal(filepath.FromSlash(path)) &&
		!slices.Contains(strings.Split(path, "/"), "..") && path != "."
}
