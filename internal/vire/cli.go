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

	"vire/schemas"
)

const usage = `Vire reviews what a code change does for users.

  init                       Install project skills and the Claude Code stop hook
  schema [review|record|config|flow]
  diff      [--branch NAME] [--base REF] [--changed] [--working]
  record    [--branch NAME] [--author|--working] < record.json
  check     [--branch NAME] [--working]
  capture   [plan|approve] [--branch NAME] [--wait]
  review    [--branch NAME] [--no-open|--json]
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
		if len(args) != 3 {
			return errors.New("invalid server arguments")
		}
		return serve(ctx, args[0], args[1], args[2])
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
	switch command {
	case "init":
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
	case "feedback", "export":
		flags.StringVar(&o.out, "out", "", "new directory for exported files")
	case "clean":
	default:
		return fmt.Errorf("unknown command %q, run vire help", command)
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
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
	c, l, configHash, err := configs(r)
	if err != nil {
		return err
	}
	branch, err := r.branch(o.branch)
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
	s := newStore(r, branch)
	if command == "clean" {
		return cleanReview(s, out)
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

func cleanReview(s store, out io.Writer) error {
	capture, err := s.lock("capture")
	if err != nil {
		return err
	}
	defer capture.Close()
	page, err := s.lock("page")
	if err != nil {
		return err
	}
	defer page.Close()
	lock, err := s.lock("write")
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := stopReview(s); err != nil {
		return err
	}
	for _, dir := range []string{s.dir, s.dir + ".draft"} {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(out, "Cleaned review for %s\n", s.branch)
	return err
}

func safeRelative(path string) bool {
	return path != "" && !strings.ContainsAny(path, "\\:\x00") && filepath.IsLocal(filepath.FromSlash(path)) &&
		!slices.Contains(strings.Split(path, "/"), "..") && path != "."
}
