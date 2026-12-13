package vire

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const questionClaimDuration = 10 * time.Minute
const inboxPollInterval = 250 * time.Millisecond
const answerLimit = 8000
const codeInboxWakeEnv = "VIRE_CODE_INBOX_WAKE"

type questionClaim struct {
	Question string    `json:"question"`
	Token    string    `json:"token"`
	Wake     string    `json:"wake,omitempty"`
	Expires  time.Time `json:"expires"`
}

type inboxEvent struct {
	WholeReview  bool          `json:"wholeReview,omitempty"`
	Status       string        `json:"status"`
	Branch       string        `json:"branch"`
	Question     *Feedback     `json:"question,omitempty"`
	Request      *Feedback     `json:"request,omitempty"`
	LineLookup   *lineLookup   `json:"lineLookup,omitempty"`
	CodeJob      *codeJob      `json:"codeJob,omitempty"`
	CodeQuestion *codeQuestion `json:"codeQuestion,omitempty"`
	Claim        string        `json:"claim,omitempty"`
	ClaimExpires *time.Time    `json:"claimExpires,omitempty"`
	Card         *Card         `json:"card,omitempty"`
	Conversation []Feedback    `json:"conversation,omitempty"`
	Evidence     []Evidence    `json:"evidence,omitempty"`
	ReviewDir    string        `json:"reviewDir,omitempty"`
}

type inboxPresence struct {
	Listening bool   `json:"listening"`
	Answering string `json:"answering,omitempty"`
	Wake      string `json:"wake,omitempty"`
	Reviewer  string `json:"reviewer,omitempty"`
}

type inboxOptions struct {
	wait, follow bool
	timeout      time.Duration
}

func (f Feedback) changeRequest() bool {
	return f.Action == "suggest" || f.Action == "request-fix"
}

func (f Feedback) awaitsAgent() bool {
	// Older change requests were saved for manual export.
	return f.Answer == nil && (f.Action == "question" || (f.changeRequest() && f.Commits != nil))
}

func inboxCommand(ctx context.Context, s store, options inboxOptions, out io.Writer) error {
	wait, follow, timeout := options.wait, options.follow, options.timeout
	if wait && follow {
		return errors.New("use either --wait or --follow")
	}
	if wait && timeout <= 0 {
		return errors.New("inbox timeout must be greater than zero")
	}
	r, err := s.read()
	if err != nil {
		return err
	}
	if r.Round == 0 {
		return errors.New("review does not exist")
	}
	// The OS releases this lock if the waiting process exits, so presence is never
	// left behind by a crashed agent.
	listener := s.lockFile("inbox")
	defer listener.Close()
	lockCtx, stopLock := context.WithTimeout(ctx, 80*time.Millisecond)
	acquired, err := listener.TryLockContext(lockCtx, 10*time.Millisecond)
	stopLock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if !acquired {
		return writeEvent(out, inboxEvent{Status: "busy", Branch: s.branch})
	}

	ticker := time.NewTicker(inboxPollInterval)
	defer ticker.Stop()
	if wait {
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, timeout)
		defer stop()
	}
	for {
		if ctx.Err() != nil {
			if wait && errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return writeEvent(out, inboxEvent{Status: "timeout", Branch: s.branch})
			}
			return ctx.Err()
		}
		event, err := claimNextFeedback(s, time.Now())
		if err != nil {
			return err
		}
		if event.Claim != "" {
			if err := writeEvent(out, event); err != nil {
				_ = releaseQuestionClaim(s, event.Claim)
				return err
			}
			if !follow {
				return nil
			}
		}
		if !wait && !follow {
			return writeEvent(out, event)
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

// One JSON line per event works with a blocking shell or an agent monitor.
func writeEvent(out io.Writer, event inboxEvent) error {
	return json.NewEncoder(out).Encode(event)
}

func claimNextFeedback(s store, now time.Time) (inboxEvent, error) {
	event := inboxEvent{Status: "empty", Branch: s.branch}
	lock, err := s.lock("write")
	if err != nil {
		return event, err
	}
	defer lock.Close()
	r, err := s.read()
	if err != nil {
		return event, err
	}
	if r.Round == 0 {
		return event, errors.New("review no longer exists")
	}
	claim, err := readQuestionClaim(s)
	if err != nil {
		return event, err
	}
	code, err := s.readCodeThreads()
	if err != nil {
		return event, err
	}
	if activeClaim(r, claim, now) || now.Before(claim.Expires) && code.codePending(claim.Question, now) {
		event.Status = "busy"
		return event, nil
	}
	wake := os.Getenv(codeInboxWakeEnv)
	if !validFeedbackToken(wake) {
		wake = ""
	}
	newClaim := func(id string, expires time.Time) questionClaim {
		return questionClaim{Question: id, Token: token(), Wake: wake, Expires: expires}
	}
	expires := now.UTC().Add(questionClaimDuration)
	index := slices.IndexFunc(r.Feedback, Feedback.awaitsAgent)
	if index < 0 {
		for _, lookup := range r.LineLookups {
			if !lookup.pending(r) {
				continue
			}
			claim = newClaim(lookup.ID, expires)
			if err := writeJSON(questionClaimPath(s), claim); err != nil {
				return event, err
			}
			return inboxEvent{Status: "find-lines", Branch: s.branch, LineLookup: &lookup, Card: lookup.card(r),
				Claim: claim.Token, ClaimExpires: &claim.Expires, ReviewDir: s.dir}, nil
		}
		if next, id := code.nextCodeEvent(now); id != "" {
			if next.CodeJob != nil && next.CodeJob.Expires.Before(expires) {
				expires = next.CodeJob.Expires
			}
			claim := newClaim(id, expires)
			if err := writeJSON(questionClaimPath(s), claim); err != nil {
				return event, err
			}
			next.Claim, next.ClaimExpires, next.Branch, next.ReviewDir = claim.Token, &claim.Expires, s.branch, s.dir
			return next, nil
		}
		return event, nil
	}
	q := r.Feedback[index]
	claim = newClaim(q.ID, expires)
	if err := writeJSON(questionClaimPath(s), claim); err != nil {
		return event, err
	}
	event = inboxEvent{
		Status: "question", Branch: s.branch, Question: &q, Claim: claim.Token, WholeReview: q.Card == reviewQuestion,
		ClaimExpires: &claim.Expires, ReviewDir: s.dir,
	}
	if q.changeRequest() {
		event.Status, event.Question, event.Request = "change-request", nil, &q
		if slices.ContainsFunc(r.Feedback[index+1:], func(f Feedback) bool {
			return f.Card == q.Card && f.Action != "question"
		}) {
			return event, nil
		}
	}
	for _, earlier := range r.Feedback[:index] {
		if earlier.Card == q.Card && (earlier.Action == "question" || earlier.changeRequest()) {
			event.Conversation = append(event.Conversation, earlier)
		}
	}
	for _, c := range r.Cards {
		if c.ID != q.Card || c.Revision != q.Revision || c.Change == "pending" || c.Change == "removed" {
			continue
		}
		event.Card = &c
		for _, e := range r.Evidence {
			if slices.Contains(c.Evidence, e.ID) || slices.Contains(c.Scenarios, e.Scenario) {
				event.Evidence = append(event.Evidence, e)
			}
		}
		break
	}
	return event, nil
}

func questionClaimPath(s store) string {
	return filepath.Join(s.dir, "inbox-claim.json")
}

func readQuestionClaim(s store) (questionClaim, error) {
	var claim questionClaim
	f, err := os.Open(questionClaimPath(s))
	if errors.Is(err, os.ErrNotExist) {
		return claim, nil
	}
	if err != nil {
		return claim, err
	}
	defer f.Close()
	return claim, decode(f, &claim)
}

func activeClaim(r Review, claim questionClaim, now time.Time) bool {
	return now.Before(claim.Expires) && pendingAgentItem(r, claim.Question)
}

func pendingAgentItem(r Review, id string) bool {
	return slices.ContainsFunc(r.Feedback, func(f Feedback) bool { return f.ID == id && f.awaitsAgent() }) ||
		slices.ContainsFunc(r.LineLookups, func(l lineLookup) bool { return l.ID == id && l.pending(r) })
}

func releaseQuestionClaim(s store, token string) error {
	lock, err := s.lock("write")
	if err != nil {
		return err
	}
	defer lock.Close()
	claim, err := readQuestionClaim(s)
	if err != nil || claim.Token != token {
		return err
	}
	err = os.Remove(questionClaimPath(s))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func agentPresence(s store) (inboxPresence, error) {
	presence := inboxPresence{}
	listener := s.lockFile("inbox")
	defer listener.Close()
	acquired, err := listener.TryLock()
	if err != nil {
		return presence, err
	}
	presence.Listening = !acquired
	if acquired {
		if err := listener.Unlock(); err != nil {
			return presence, err
		}
	}
	claim, err := readQuestionClaim(s)
	if err != nil || !time.Now().Before(claim.Expires) {
		return presence, err
	}
	r, err := s.read()
	if err != nil {
		return presence, err
	}
	code, err := s.readCodeThreads()
	if err != nil {
		return presence, err
	}
	if activeClaim(r, claim, time.Now()) || code.codePending(claim.Question, time.Now()) {
		presence.Answering = claim.Question
	}
	return presence, nil
}

func replyCommand(s store, id, claim string, request bool, in io.Reader, out io.Writer) error {
	if !validFeedbackToken(id) || !validFeedbackToken(claim) {
		return errors.New("use the feedback ID and --claim from vire inbox")
	}
	data, err := io.ReadAll(io.LimitReader(in, answerLimit+1))
	if err != nil {
		return err
	}
	answer := strings.TrimSpace(string(data))
	if len(data) > answerLimit || answer == "" || !utf8.Valid(data) {
		return fmt.Errorf("provide a UTF-8 reply of 1–%d bytes on stdin", answerLimit)
	}
	saved, err := replyToFeedback(s, id, claim, answer, time.Now(), request)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(saved)
}

func validFeedbackToken(value string) bool {
	if len(value) != 36 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func replyToFeedback(s store, id, claimToken, answer string, now time.Time, request bool) (Feedback, error) {
	var saved Feedback
	_, err := s.update(func(r *Review) error {
		index := slices.IndexFunc(r.Feedback, func(f Feedback) bool {
			return f.ID == id && (request && f.changeRequest() && f.Commits != nil || !request && f.Action == "question")
		})
		if index < 0 {
			return errors.New("that question or change request does not belong to this review")
		}
		q := &r.Feedback[index]
		if q.Answer != nil {
			if q.Answer.Text != answer {
				return errors.New("this feedback already has a reply")
			}
			saved = *q
			return nil
		}
		claim, err := readQuestionClaim(s)
		if err != nil {
			return err
		}
		if claim.Question != id || claim.Token != claimToken || !now.Before(claim.Expires) {
			return errors.New("feedback claim is missing or expired; run vire inbox again")
		}
		q.Answer = &QuestionAnswer{Text: answer, Created: now.UTC().Format(time.RFC3339)}
		saved = *q
		return nil
	})
	return saved, err
}
