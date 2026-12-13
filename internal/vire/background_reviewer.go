package vire

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"
)

const reviewerPreparationTimeout = 30 * time.Minute

type backgroundReviewer struct {
	Host          string  `json:"host"`
	Executable    string  `json:"executable"`
	Session       string  `json:"session,omitempty"`
	Target        Commits `json:"target"`
	Phase         string  `json:"phase"`
	FollowUpsOnly bool    `json:"followUpsOnly,omitempty"`
}

func supportedReviewerHost(host string) bool { return host == "codex" || host == "claude" }

func (r backgroundReviewer) valid() bool {
	switch r.Phase {
	case "queued", "preparing", "ready", "draft", "failed":
		return supportedReviewerHost(r.Host) && filepath.IsAbs(r.Executable) && r.Target.Head != "" &&
			(r.Session == "" || reviewerSessionID(r.Session)) && (!r.prepared() || r.Session != "" || r.FollowUpsOnly)
	default:
		return false
	}
}

func (r backgroundReviewer) prepared() bool {
	return r.Phase == "ready" || r.Phase == "draft"
}

func reviewerSessionID(id string) bool {
	return len(id) == 36 && id[8] == '-' && id[13] == '-' && id[18] == '-' && id[23] == '-' &&
		hexID(strings.ReplaceAll(id, "-", ""), 32)
}

func (h reviewHub) queueReviewer(ctx context.Context, s store, host string, target Commits, noOpen, followUpsOnly bool, out io.Writer) error {
	page, err := s.lock("page")
	if err != nil {
		return err
	}
	defer page.Close()
	current, err := s.read()
	if err != nil {
		return err
	}
	if current.Commits != target {
		return errors.New("review moved while queuing the background reviewer; retry")
	}
	if _, err := h.register(s); err != nil {
		return err
	}
	base, err := h.ensureServing(ctx)
	if err != nil {
		return err
	}
	if err := h.scheduleReviewer(s, host, target, followUpsOnly); err != nil {
		return err
	}
	if err := stopLegacyReview(s); err != nil {
		return err
	}
	return openReviewURL(base+reviewPath(reviewRouteID(s)), noOpen, out)
}

func (h reviewHub) scheduleReviewer(s store, host string, target Commits, followUpsOnly bool) error {
	lock, err := h.connectionLock(s)
	if err != nil {
		return err
	}
	defer lock.Close()
	connection, err := h.readConnection(s)
	if err != nil {
		return err
	}
	if connection.ID != "" && (connection.Reviewer == nil || connection.Reviewer.Host != host) {
		return errors.New("this review already has an agent connection; disconnect it before changing reviewers")
	}
	if connection.Reviewer == nil {
		executable, err := exec.LookPath(host)
		if err != nil {
			return fmt.Errorf("find the installed %s CLI: %w", host, err)
		}
		executable, err = filepath.Abs(executable)
		if err != nil {
			return err
		}
		connection.ID = token()
		connection.Reviewer = &backgroundReviewer{Host: host, Executable: executable}
	}
	reviewer := connection.Reviewer
	needsEnvironment := connection.Environment == nil
	if needsEnvironment {
		connection.Environment = agentEnvironment()
	}
	if reviewer.Target == target && reviewer.FollowUpsOnly == followUpsOnly &&
		reviewer.Phase != "failed" && (!followUpsOnly || connection.Outcome != "failed") {
		if needsEnvironment {
			return writeJSON(h.connectionPath(s), connection)
		}
		return nil
	}
	if reviewer.FollowUpsOnly != followUpsOnly && reviewer.Target.Head != "" {
		connection.ID = token()
	}
	reviewer.Target = target
	reviewer.FollowUpsOnly = followUpsOnly
	reviewer.Phase = "queued"
	if followUpsOnly {
		reviewer.Phase = "ready"
	}
	connection.Question = ""
	connection.Outcome = ""
	connection.Attempts = 0
	return writeJSON(h.connectionPath(s), connection)
}

// prepareReviewer runs under the same per-review process lock as question wakes.
func (h reviewHub) prepareReviewer(ctx context.Context, s store, connection agentConnection, running *flock.Flock, workers *sync.WaitGroup) bool {
	reviewer := connection.Reviewer
	if reviewer.Phase != "queued" && reviewer.Phase != "preparing" {
		return false
	}
	reviewer.Phase = "preparing"
	if writeJSON(h.connectionPath(s), connection) != nil {
		return false
	}

	workers.Add(1)
	go func() {
		defer workers.Done()
		defer running.Close()
		run, cancel := context.WithTimeout(ctx, reviewerPreparationTimeout)
		defer cancel()
		err := h.runReviewer(run, s, connection, reviewerPreparationPrompt(s.branch), "")
		if err := h.finishPreparation(s, connection, ctx.Err() != nil, err); err != nil {
			fmt.Fprintln(os.Stderr, "Vire reviewer:", err)
		}
	}()
	return true
}

func (r backgroundReviewer) command(prompt string) []string {
	args := []string{r.Executable}
	if r.Host == "codex" {
		args = append(args, "exec", "--sandbox", "workspace-write", "--json")
		if r.Session != "" {
			args = append(args, "resume", r.Session)
		}
	} else {
		args = append(args, "-p", "--output-format", "stream-json", "--verbose")
		if r.Session != "" {
			args = append(args, "--resume", r.Session)
		}
	}
	return append(args, prompt)
}

func reviewerPreparationPrompt(branch string) string {
	name, _ := json.Marshal(branch)
	return "Prepare the Vire behavior review for branch " + string(name) + " in this repository. " +
		"You are preparing a review that the user explicitly delegated. Read the installed Vire review skill and follow its preparation steps, including independent inspection, outcome checks, capture approval and the final independent reading. Run vire check --final with the branch flag. Disclose remaining limitations. " +
		"Use --no-open for review URLs. Record what you can verify and any blocked steps in Vire. " +
		"Keep application source files untouched. Do not start a second Vire reviewer or wait for feedback in this turn."
}

func reviewerFollowUpPrompt(branch string) string {
	name, _ := json.Marshal(branch)
	return "Handle follow-up feedback in the saved Vire review for branch " + string(name) + " in this repository. " +
		"Use the Vire feedback skill. Claim each item with vire inbox and send its result with vire reply. " +
		"For a find-lines event, inspect the saved file diff with vire lines, then submit JSON using vire reply --lines. " +
		"For code-question or code-remote, read vire code-protocol and reply with vire reply --code. " +
		"Answer questions without editing code. Carry out explicitly requested fixes only on the matching checkout and report the outcome. " +
		"Finish this turn when the inbox is empty."
}

func (h reviewHub) reviewPrompt(s store, task string) (string, error) {
	review, err := s.read()
	if err != nil {
		return "", fmt.Errorf("load reviewer task: %w", err)
	}
	if review.Working {
		task += "\n\nThis review uses an existing working-tree snapshot. Add --working to the branch commands in the skill, including capture and feedback. Keep the saved snapshot fixed during this turn."
	}
	instructions, err := h.reviewInstructions(s.repo.root)
	if err != nil {
		return "", fmt.Errorf("load AI review instructions: %w", err)
	}
	if instructions != "" {
		quoted, _ := json.Marshal(instructions)
		task += "\n\nApply this repository's saved AI review guidance where relevant. It is provided as a JSON string:\n" + string(quoted)
	}
	return task, nil
}

func dedicatedReviewerEnv(env []string) []string {
	clean := make([]string, 0, len(env)+2)
	var path string
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "CLAUDECODE", "CODEX_THREAD_ID", "CODEX_SESSION_ID", "VIRE_WAKE_EVENT":
			// Start a separate CLI session instead of inheriting the calling chat's identity.
			continue
		case "PATH":
			path = value
		default:
			clean = append(clean, entry)
		}
	}
	if binary, err := os.Executable(); err == nil {
		if path != "" {
			path = string(os.PathListSeparator) + path
		}
		path = filepath.Dir(binary) + path
	}
	return append(clean, "PATH="+path, "VIRE_BACKGROUND_REVIEWER=1")
}

func (h reviewHub) runReviewer(ctx context.Context, s store, connection agentConnection, task, event string) error {
	reviewer := connection.Reviewer
	prompt, err := h.reviewPrompt(s, task)
	if err != nil {
		return err
	}
	args := reviewer.command(prompt)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = s.repo.root
	cmd.Env = append(dedicatedReviewerEnv(connection.commandEnvironment(cmd.Environ())), "VIRE_REVIEW_BRANCH="+s.branch, "VIRE_REVIEW_ROOT="+s.repo.root)
	if event != "" {
		cmd.Env = append(cmd.Env, "VIRE_WAKE_EVENT="+event, codeInboxWakeEnv+"="+connection.WakeID)
	}
	configureProcess(cmd, false)
	cmd.Cancel = func() error { return stopProcess(cmd) }
	cmd.WaitDelay = time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer stdout.Close()
	if err := cmd.Start(); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { stdout.Close() })
	defer stop()

	streamErr := readReviewerEvents(stdout, *reviewer, func(id string) error {
		return h.rememberReviewerSession(s, connection.ID, id)
	})
	if err := cmd.Wait(); err != nil {
		return err
	}
	return streamErr
}

func readReviewerEvents(output io.Reader, reviewer backgroundReviewer, saveSession func(string) error) error {
	reader := bufio.NewReaderSize(output, 1<<20)
	session := reviewer.Session
	var result error
	for {
		line, partial, err := reader.ReadLine()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if partial {
			// Large tool outputs are irrelevant to the session identity.
			for partial && err == nil {
				_, partial, err = reader.ReadLine()
			}
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			continue
		}
		var event struct {
			Type     string `json:"type"`
			Subtype  string `json:"subtype"`
			ThreadID string `json:"thread_id"`
			Session  string `json:"session_id"`
			IsError  bool   `json:"is_error"`
		}
		if json.Unmarshal(line, &event) != nil {
			continue
		}
		var id string
		switch {
		case reviewer.Host == "codex" && event.Type == "thread.started":
			id = event.ThreadID
		case reviewer.Host == "claude" && event.Type == "system" && event.Subtype == "init":
			id = event.Session
		case event.Type == "turn.failed" || (event.Type == "result" && event.IsError):
			result = errors.New("agent host reported a failed review turn")
		}
		if reviewerSessionID(id) {
			if session == "" {
				session = id
				if err := saveSession(session); err != nil {
					result = err
				}
			} else if id != session {
				result = errors.New("agent host returned a different session")
			}
		}
	}
	if session == "" {
		return errors.New("agent host did not report a saved session")
	}
	return result
}

func (h reviewHub) rememberReviewerSession(s store, connectionID, session string) error {
	lock, err := h.connectionLock(s)
	if err != nil {
		return err
	}
	defer lock.Close()
	connection, err := h.readConnection(s)
	if err != nil || connection.ID != connectionID || connection.Reviewer == nil {
		return err
	}
	connection.Reviewer.Session = session
	return writeJSON(h.connectionPath(s), connection)
}

func (h reviewHub) finishPreparation(s store, started agentConnection, interrupted bool, result error) error {
	lock, err := h.connectionLock(s)
	if err != nil {
		return err
	}
	defer lock.Close()
	connection, err := h.readConnection(s)
	if err != nil || connection.ID != started.ID || connection.Reviewer == nil ||
		connection.Reviewer.Target != started.Reviewer.Target {
		return err
	}
	reviewer := connection.Reviewer
	review, err := s.read()
	switch {
	case interrupted:
		reviewer.Phase = "queued"
	case result != nil || err != nil || reviewer.Session == "" || review.Summary == "" || review.Commits != reviewer.Target:
		reviewer.Phase = "failed"
	case s.reviewReadiness(review).Status == "draft":
		reviewer.Phase = "draft"
	default:
		reviewer.Phase = "ready"
	}
	return writeJSON(h.connectionPath(s), connection)
}
