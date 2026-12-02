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

type questionClaim struct {
	Question string    `json:"question"`
	Token    string    `json:"token"`
	Expires  time.Time `json:"expires"`
}

type inboxEvent struct {
	Status       string     `json:"status"`
	Branch       string     `json:"branch"`
	Question     *Feedback  `json:"question,omitempty"`
	Claim        string     `json:"claim,omitempty"`
	ClaimExpires *time.Time `json:"claimExpires,omitempty"`
	Card         *Card      `json:"card,omitempty"`
	Conversation []Feedback `json:"conversation,omitempty"`
	Evidence     []Evidence `json:"evidence,omitempty"`
	ReviewDir    string     `json:"reviewDir,omitempty"`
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
		event, err := claimNextQuestion(s, time.Now())
		if err != nil {
			return err
		}
		if event.Question != nil {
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

func claimNextQuestion(s store, now time.Time) (inboxEvent, error) {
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
	if activeClaim(r, claim, now) {
		event.Status = "busy"
		return event, nil
	}
	index := slices.IndexFunc(r.Feedback, func(f Feedback) bool { return f.Action == "question" && f.Answer == nil })
	if index < 0 {
		return event, nil
	}
	q := r.Feedback[index]
	claim = questionClaim{Question: q.ID, Token: token(), Expires: now.UTC().Add(questionClaimDuration)}
	if err := writeJSON(questionClaimPath(s), claim); err != nil {
		return event, err
	}
	event = inboxEvent{
		Status: "question", Branch: s.branch, Question: &q, Claim: claim.Token,
		ClaimExpires: &claim.Expires, ReviewDir: s.dir,
	}
	for _, earlier := range r.Feedback[:index] {
		if earlier.Card == q.Card && earlier.Action == "question" {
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
	return now.Before(claim.Expires) && slices.ContainsFunc(r.Feedback, func(f Feedback) bool {
		return f.ID == claim.Question && f.Action == "question" && f.Answer == nil
	})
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
	if activeClaim(r, claim, time.Now()) {
		presence.Answering = claim.Question
	}
	return presence, nil
}

func replyCommand(s store, id, claim string, in io.Reader, out io.Writer) error {
	if !validFeedbackToken(id) || !validFeedbackToken(claim) {
		return errors.New("use --question and --claim from vire inbox")
	}
	data, err := io.ReadAll(io.LimitReader(in, answerLimit+1))
	if err != nil {
		return err
	}
	answer := strings.TrimSpace(string(data))
	if len(data) > answerLimit || answer == "" || !utf8.Valid(data) {
		return fmt.Errorf("provide a UTF-8 reply of 1–%d bytes on stdin", answerLimit)
	}
	saved, err := replyToQuestion(s, id, claim, answer, time.Now())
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

func replyToQuestion(s store, id, claimToken, answer string, now time.Time) (Feedback, error) {
	var saved Feedback
	_, err := s.update(func(r *Review) error {
		index := slices.IndexFunc(r.Feedback, func(f Feedback) bool { return f.ID == id && f.Action == "question" })
		if index < 0 {
			return errors.New("question does not belong to this review")
		}
		q := &r.Feedback[index]
		if q.Answer != nil {
			if q.Answer.Text != answer {
				return errors.New("this question already has an answer")
			}
			saved = *q
			return nil
		}
		claim, err := readQuestionClaim(s)
		if err != nil {
			return err
		}
		if claim.Question != id || claim.Token != claimToken || !now.Before(claim.Expires) {
			return errors.New("question claim is missing or expired; run vire inbox again")
		}
		q.Answer = &QuestionAnswer{Text: answer, Created: now.UTC().Format(time.RFC3339)}
		saved = *q
		return nil
	})
	return saved, err
}
