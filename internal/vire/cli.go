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
  schema [review|record|config|flow]
  diff      [--branch NAME] [--base REF] [--changed] [--working]
  record    [--branch NAME] [--author|--working] < record.json
  check     [--branch NAME] [--working]
  capture   [plan|approve] [--branch NAME] [--wait]
  review    [--branch NAME] [--no-open|--json]
  reviews   [--no-open]     Open the local list of reviews
  instructions              Print this repository's AI review instructions
  inbox     [--branch NAME] [--follow | --wait [--timeout 5m]]
  agent start --host codex|claude [--branch NAME] [--base REF] [--no-open]
  agent     [status|connect|disconnect] [--branch NAME] [-- WAKE_COMMAND ...]
  reply     [--branch NAME] --question ID --claim TOKEN < answer.txt
  export    --out NEW_DIRECTORY [--branch NAME]
  feedback  [--out NEW_DIRECTORY] [--branch NAME]
  clean     [--branch NAME]
`

type cliOptions struct {
	branch, base, out                                                  string
	working, changed, author, hook, noOpen, readOnly, jsonOutput, wait bool
}

type coverageError struct{ count int }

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
	case "_worker":
		return runWorker(ctx, in, out)
	case "_serve":
		if len(args) != 1 {
			return errors.New("invalid server arguments")
		}
		return (reviewHub{dir: args[0]}).serve(ctx)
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
	sub := ""
	var question, claim, reviewerHost string
	var inbox inboxOptions
	switch command {
	case "init", "instructions":
	case "diff":
		flags.BoolVar(&o.changed, "changed", false, "only hunks awaiting an independent check")
		flags.BoolVar(&o.readOnly, "read-only", false, "read the diff without updating the review")
		flags.BoolVar(&o.working, "working", false, "include staged and unstaged work in the current checkout")
	case "record":
		flags.BoolVar(&o.working, "working", false, "record a draft for the current checkout")
		flags.BoolVar(&o.author, "author", false, "record original author declarations")
	case "check":
		flags.BoolVar(&o.working, "working", false, "check staged and unstaged work in the current checkout")
		flags.BoolVar(&o.hook, "stop-hook", false, "accept Claude Code Stop hook JSON")
	case "capture":
		flags.BoolVar(&o.wait, "wait", false, "wait up to five minutes for reviewer approval")
		if len(args) > 0 && (args[0] == "plan" || args[0] == "approve") {
			sub, args = args[0], args[1:]
		}
	case "review":
		flags.BoolVar(&o.noOpen, "no-open", false, "print the local page URL")
		flags.BoolVar(&o.jsonOutput, "json", false, "print current review JSON")
	case "reviews":
		flags.BoolVar(&o.noOpen, "no-open", false, "print the local review list URL")
	case "inbox":
		flags.BoolVar(&inbox.wait, "wait", false, "wait for the next question")
		flags.BoolVar(&inbox.follow, "follow", false, "stream questions until disconnected")
		flags.DurationVar(&inbox.timeout, "timeout", 5*time.Minute, "maximum wait for a single question")
	case "agent":
		sub = "status"
		if len(args) > 0 && slices.Contains([]string{"start", "status", "connect", "disconnect"}, args[0]) {
			sub, args = args[0], args[1:]
		}
		if sub == "start" {
			flags.StringVar(&reviewerHost, "host", "", "local reviewer host (codex or claude)")
			flags.BoolVar(&o.noOpen, "no-open", false, "print the review URL without opening the browser")
		}
	case "reply":
		flags.StringVar(&question, "question", "", "question ID from vire inbox")
		flags.StringVar(&claim, "claim", "", "claim token from vire inbox")
	case "feedback", "export":
		flags.StringVar(&o.out, "out", "", "new directory for exported files")
	case "clean":
	default:
		return fmt.Errorf("unknown command %q, run vire help", command)
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 && !(command == "agent" && sub == "connect") {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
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
	s := newStore(r, branch)
	switch command {
	case "inbox":
		return inboxCommand(ctx, s, inbox, out)
	case "reply":
		return replyCommand(s, question, claim, in, out)
	case "agent":
		if sub != "start" {
			hub, err := localReviewHub()
			if err != nil {
				return err
			}
			return hub.agentCommand(ctx, s, sub, flags.Args(), out)
		}
		if !supportedReviewerHost(reviewerHost) {
			return errors.New("choose --host codex or --host claude")
		}
		if os.Getenv("VIRE_BACKGROUND_REVIEWER") == "1" {
			return errors.New("this session is already a background reviewer; follow the review skill’s preparation steps")
		}
	}
	c, l, configHash, err := configs(r)
	if err != nil {
		return err
	}
	if o.working {
		actual, err := r.branch("")
		if err != nil {
			return err
		}
		if branch != actual {
			return errors.New("--working requires the branch in the current checkout")
		}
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
	if o.working {
		s.dir += ".draft"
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
	commits, err := r.commits(branch, o.base, o.working)
	if err != nil {
		return err
	}
	hunks, err := r.hunks(commits, c.Visible, o.working)
	if err != nil {
		return err
	}
	var flows, oldFlows []Flow
	rewrite := false
	if before.Commits != commits && !o.working {
		flows, err = flowFiles(r, commits.Head)
		if err != nil {
			return err
		}
		oldFlows, err = flowFiles(r, commits.MergeBase)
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
		if err := decode(io.LimitReader(in, 4<<20), &record); err != nil {
			return fmt.Errorf("record JSON: %w", err)
		}
	}
	var draft Review
	if !o.working && before.Commits != commits {
		ds := s
		ds.dir += ".draft"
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
		if len(draft.Cards) > 0 && (before.Commits != commits || before.Round == 0) {
			if err := promoteDraft(review, draft, hunks); err != nil {
				return err
			}
		}
		if command == "record" {
			mode := "review"
			if o.author {
				mode = "author"
			}
			if o.working {
				mode = "draft"
			}
			return applyRecord(review, record, hunks, mode)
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
		return encode(out, map[string]any{"branch": branch, "cards": len(res.Cards), "undeclared": nonNil(res.Undeclared), "path": s.dir})
	case "check":
		if o.working {
			// Cards already recorded for committed changes cover the matching worktree hunks.
			committed, readErr := newStore(r, branch).read()
			if readErr != nil {
				return readErr
			}
			res.Cards = append(res.Cards, committed.Cards...)
			res.Dismissals = append(res.Dismissals, committed.Dismissals...)
		}
		missing := missingCoverage(res, hunks)
		if len(missing) > 0 {
			if o.hook {
				return fmt.Errorf("Vire: run vire diff --working, record the missing changes with vire record --working, then run vire check --working. %w", coverageError{len(missing)})
			}
			if err := encode(out, map[string]any{"missing": missing}); err != nil {
				return err
			}
			return coverageError{len(missing)}
		}
		return encode(out, map[string]any{"missing": []Hunk{}, "undeclared": nonNil(res.Undeclared)})
	case "review":
		if o.jsonOutput {
			return encode(out, res)
		}
		return openReview(ctx, s, o.noOpen, out)
	case "agent":
		hub, err := localReviewHub()
		if err != nil {
			return err
		}
		return hub.queueReviewer(ctx, s, reviewerHost, res.Commits, o.noOpen, out)
	case "capture":
		return captureCommand(ctx, s, res, c, l, configHash, sub, o.wait, in, out)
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
	}
	if len(promoted.Cards) == 0 && len(promoted.Dismissals) == 0 {
		return nil
	}
	return applyRecord(r, promoted, hunks, "author")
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
