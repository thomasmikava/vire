package vire

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

type codeQuestion struct {
	Anchor   codeAnchor    `json:"anchor"`
	Messages []codeMessage `json:"messages"`
	ID       string        `json:"id"`
}

func (s codeThreads) question(id string) *codeQuestion {
	for _, t := range s.Local {
		for _, m := range t.Messages {
			if m.Question && m.Answer == "" && (id == "" || m.ID == id) {
				return &codeQuestion{t.Anchor, t.Messages, m.ID}
			}
		}
	}
	return nil
}

func (s codeThreads) nextCodeEvent(now time.Time) (inboxEvent, string) {
	if s.Job != nil && !s.Job.Writing && now.Before(s.Job.Expires) {
		return inboxEvent{Status: "code-remote", CodeJob: s.Job}, s.Job.ID
	}
	if q := s.question(""); q != nil {
		return inboxEvent{Status: "code-question", CodeQuestion: q}, q.ID
	}
	return inboxEvent{}, ""
}

func (s codeThreads) codePending(id string, now time.Time) bool {
	return s.Job != nil && s.Job.ID == id && now.Before(s.Job.Expires) || s.question(id) != nil
}

// A wake process may fail before it replies. Its claim belongs to that
// invocation, so a reconnect cannot lose a different listener's claim.
func recoverCodeWake(s store, wake string) error {
	if !validFeedbackToken(wake) {
		return nil
	}
	lock, err := s.lock("write")
	if err != nil {
		return err
	}
	defer lock.Close()
	claim, err := readQuestionClaim(s)
	if err != nil || claim.Wake != wake {
		return err
	}
	state, err := s.readCodeThreads()
	if err != nil {
		return err
	}
	if state.Job != nil && state.Job.ID == claim.Question {
		if state.Job.Writing {
			state.setDelivery(state.Job, nil)
			state.Job, state.Notice = nil, "Delivery could not be confirmed. Check the PR before retrying."
			if err := writeJSON(s.codeThreadsPath(), state); err != nil {
				return err
			}
		}
	} else if state.question(claim.Question) == nil {
		return nil
	}
	err = os.Remove(questionClaimPath(s))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

type codeReply struct {
	Phase      string             `json:"phase"`
	Answer     string             `json:"answer,omitempty"`
	Reason     string             `json:"reason,omitempty"`
	Snapshot   *codeSnapshot      `json:"snapshot,omitempty"`
	Verified   *codeDeliveryCheck `json:"verified,omitempty"`
	Targets    []codeTarget       `json:"targets,omitempty"`
	Accounts   []codeAccount      `json:"accounts,omitempty"`
	Deliveries []codeDelivery     `json:"deliveries,omitempty"`
}

type codeDeliveryCheck struct {
	URL     string      `json:"url"`
	Account codeAccount `json:"account"`
}

func replyCode(s store, id, claimToken string, in io.Reader, out io.Writer) error {
	if !validFeedbackToken(id) || !validFeedbackToken(claimToken) {
		return errors.New("use the code event ID and claim from vire inbox")
	}
	var reply codeReply
	if err := decode(io.LimitReader(in, 12<<20), &reply); err != nil {
		return fmt.Errorf("code reply: %w", err)
	}
	if len(reply.Answer) > answerLimit || len(reply.Reason) > answerLimit {
		return errors.New("the code reply is too long")
	}
	for i, t := range reply.Targets {
		target, err := parseCodeTarget(t.URL)
		if err != nil {
			return err
		}
		reply.Targets[i] = target
	}
	if len(reply.Targets) > 30 || len(reply.Accounts) > 30 || slices.ContainsFunc(reply.Accounts, func(a codeAccount) bool { return !a.valid() }) {
		return errors.New("send valid destination and account choices")
	}
	if reply.Snapshot != nil {
		if err := reply.Snapshot.validate(); err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	result := map[string]any{"status": "saved"}
	err := s.updateCodeThreads(func(_ Review, state *codeThreads) error {
		claim, err := readQuestionClaim(s)
		if err != nil {
			return err
		}
		if claim.Question != id || claim.Token != claimToken || !now.Before(claim.Expires) {
			return errors.New("the code event claim is missing or expired")
		}
		if reply.Phase == "answer" {
			for i := range state.Local {
				for j := range state.Local[i].Messages {
					m := &state.Local[i].Messages[j]
					if m.ID == id && m.Question && m.Answer == "" && strings.TrimSpace(reply.Answer) != "" {
						m.Answer = strings.TrimSpace(reply.Answer)
						return nil
					}
				}
			}
			return errors.New("this question is gone or already answered")
		}
		job := state.Job
		if job == nil || job.ID != id || !now.Before(job.Expires) {
			return errors.New("the review host action expired")
		}
		return applyCodeReply(s, state, job, reply, result)
	})
	if err != nil {
		return err
	}
	return encode(out, result)
}

func verifyRead(job *codeJob, snapshot *codeSnapshot) bool {
	return snapshot != nil &&
		(job.Attempt.Target.URL == "" || snapshot.Target == job.Attempt.Target) &&
		(job.Attempt.Account.ID == "" || snapshot.Account.same(job.Attempt.Account))
}

func applyCodeReply(s store, state *codeThreads, job *codeJob, r codeReply, result map[string]any) error {
	switch r.Phase {
	case "blocked":
		if job.Writing || strings.TrimSpace(r.Reason) == "" {
			return errors.New("provide a blocked reason before authorization, or report delivery after authorization")
		}
		if job.Action == "refresh" {
			state.Targets, state.Accounts = r.Targets, r.Accounts
			state.AccountHost = job.Attempt.Target.host()
			if state.AccountHost == "" && len(r.Targets) == 1 {
				state.AccountHost = r.Targets[0].host()
			}
			state.RefreshNeeded = true
		}
		state.Notice, state.Job = r.Reason, nil
	case "snapshot":
		if job.Action != "refresh" || !verifyRead(job, r.Snapshot) {
			return errors.New("the snapshot must come from the selected destination and account")
		}
		expected := job.Preferences[r.Snapshot.Target.Repository]
		if job.Attempt.Account.ID == "" && expected.ID != "" && !r.Snapshot.Account.same(expected) {
			return errors.New("use the saved account or ask the reviewer to switch")
		}
		if job.Remember || !job.AccountChosen && expected.ID == "" && len(r.Accounts) <= 1 {
			if state.PendingAccounts == nil {
				state.PendingAccounts = make(map[string]codeAccountPreference)
			}
			state.PendingAccounts[r.Snapshot.Target.Repository] = codeAccountPreference{r.Snapshot.Account, job.Remember}
		}
		state.saveRemote(r.Snapshot, newCodeAnchorMap(s))
		state.Job, state.Notice, state.RefreshNeeded = nil, "", false
		state.Targets, state.Accounts, state.AccountHost = r.Targets, r.Accounts, r.Snapshot.Target.host()
	case "checked":
		if job.Action == "refresh" || job.Action == "reconcile" || job.Writing || r.Snapshot == nil {
			return errors.New("this action cannot be authorized for writing")
		}
		if !verifyRead(job, r.Snapshot) {
			state.Job, state.Notice, state.RefreshNeeded = nil, "The account or PR changed. Refresh the preview before sending.", true
			result["status"] = "review-again"
			return nil
		}
		sameComparison := r.Snapshot.sameComparison(state.Remote)
		history := newCodeAnchorMap(s)
		state.saveRemote(r.Snapshot, history)
		if !sameComparison || !codeWriteStillApplies(state, job, history) {
			state.Job, state.Notice = nil, "The PR or thread changed. Review the updated preview."
			result["status"] = "review-again"
			return nil
		}
		job.Writing = true
		job.Attempt.AuthorizedAt = time.Now().UTC()
		result["status"], result["job"] = "authorized", job
	case "complete":
		if (!job.Writing && job.Action != "reconcile") || job.Action == "refresh" {
			return errors.New("verify the destination before sending")
		}
		if r.Snapshot != nil && !verifyRead(job, r.Snapshot) {
			return errors.New("the delivery check identifies a different PR or account")
		}
		if r.Verified != nil {
			target, err := parseCodeTarget(r.Verified.URL)
			if err != nil || target != job.Attempt.Target || !r.Verified.Account.valid() || !r.Verified.Account.same(job.Attempt.Account) {
				return errors.New("the delivery check identifies a different PR or account")
			}
		}
		seen := map[string]bool{}
		for _, delivery := range r.Deliveries {
			if seen[delivery.ID] || !slices.ContainsFunc(job.Drafts, func(d codeWrite) bool { return d.ID == delivery.ID }) ||
				!slices.Contains([]string{"sent", "unsent", "uncertain"}, delivery.Status) {
				return errors.New("return delivery results for the approved drafts only")
			}
			if delivery.URL != "" {
				target, err := parseCodeTarget(delivery.URL)
				if err != nil || target != job.Attempt.Target {
					return errors.New("the comment permalink must point to the approved PR")
				}
			}
			if delivery.Status == "sent" && delivery.ProviderID == "" && delivery.URL == "" {
				return errors.New("include the provider comment ID or a confirmed permalink for each sent draft")
			}
			if job.Action == "reconcile" && delivery.Status != "uncertain" && r.Snapshot == nil && r.Verified == nil {
				return errors.New("include the verified PR and account when confirming delivery")
			}
			seen[delivery.ID] = true
		}
		if r.Snapshot != nil &&
			(job.Action != "reconcile" || (state.Remote != nil && state.Remote.Target == job.Attempt.Target &&
				state.Remote.Account.same(job.Attempt.Account))) {
			state.saveRemote(r.Snapshot, newCodeAnchorMap(s))
		}
		if len(job.Drafts) > 0 {
			state.setDelivery(job, r.Deliveries)
			state.Notice = state.deliveryNotice(job)
			if r.Reason != "" {
				state.Notice += " · " + r.Reason
			}
		} else {
			state.Notice = r.Reason
			if state.Notice == "" {
				t := state.remoteThread(job.Thread)
				if r.Snapshot != nil && t != nil && t.Resolved == (job.Action == "resolve") {
					state.Notice = "Thread updated."
				} else {
					state.Notice = "Refresh the PR to confirm the thread state."
				}
			}
		}
		state.Job = nil
	default:
		return errors.New("unknown code reply phase")
	}
	return nil
}

func codeWriteStillApplies(state *codeThreads, job *codeJob, history *codeAnchorMap) bool {
	if job.Action != "send" {
		t := state.remoteThread(job.Thread)
		return t != nil && t.Resolved != (job.Action == "resolve")
	}
	for _, approved := range job.Drafts {
		i := slices.IndexFunc(state.Drafts, func(d codeDraft) bool { return d.ID == approved.ID })
		if i < 0 {
			return false
		}
		write, problem := state.draftWrite(state.Drafts[i], history)
		if problem != "" || write.Thread != approved.Thread || write.Body != approved.Body ||
			write.Anchor.Path != approved.Anchor.Path || write.Anchor.lineRange != approved.Anchor.lineRange {
			return false
		}
	}
	return true
}
