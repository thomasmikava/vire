package vire

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"
)

const (
	wakePollInterval = time.Second
	wakeRetryDelay   = 45 * time.Second
	wakeMaxAttempts  = 3
	wakeTimeout      = 10 * time.Minute
)

type agentConnection struct {
	ID          string              `json:"id"`
	Command     []string            `json:"command,omitempty"`
	Reviewer    *backgroundReviewer `json:"reviewer,omitempty"`
	Environment map[string]string   `json:"environment,omitempty"`
	Question    string              `json:"question,omitempty"`
	WakeID      string              `json:"wakeId,omitempty"`
	Attempted   time.Time           `json:"attempted,omitempty"`
	Attempts    int                 `json:"attempts,omitempty"`
	Outcome     string              `json:"outcome,omitempty"`
}

var agentPathVariables = []string{
	"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "PATH", "XDG_CONFIG_HOME", "XDG_DATA_HOME",
	"XDG_STATE_HOME", "XDG_CACHE_HOME", "CODEX_HOME", "CLAUDE_CONFIG_DIR", "GH_CONFIG_DIR", "GLAB_CONFIG_DIR",
}

// Store paths needed to find each harness's settings and local credentials.
// The connection file never needs the credentials themselves.
func agentEnvironment() map[string]string {
	paths := make(map[string]string)
	for _, key := range agentPathVariables {
		if value, ok := os.LookupEnv(key); ok {
			paths[key] = value
		}
	}
	return paths
}

func (connection agentConnection) commandEnvironment(env []string) []string {
	if connection.Environment == nil {
		return env
	}
	clean := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if !slices.Contains(agentPathVariables, strings.ToUpper(key)) {
			clean = append(clean, entry)
		}
	}
	for _, key := range agentPathVariables {
		if value, ok := connection.Environment[key]; ok {
			clean = append(clean, key+"="+value)
		}
	}
	return clean
}

func (h reviewHub) connectionPath(s store) string {
	return filepath.Join(h.dir, "agents", reviewRouteID(s)+".json")
}

func (h reviewHub) connectionLock(s store) (*flock.Flock, error) {
	file := h.connectionPath(s)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return nil, err
	}
	lock := flock.New(file + ".lock")
	if err := lock.Lock(); err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

func (h reviewHub) readConnection(s store) (agentConnection, error) {
	var connection agentConnection
	f, err := os.Open(h.connectionPath(s))
	if errors.Is(err, os.ErrNotExist) {
		return connection, nil
	}
	if err != nil {
		return connection, err
	}
	defer f.Close()
	if err := decode(f, &connection); err != nil {
		return connection, err
	}
	validCommand := len(connection.Command) > 0 && filepath.IsAbs(connection.Command[0])
	if connection.Reviewer != nil {
		validCommand = connection.Reviewer.valid()
	}
	if !validFeedbackToken(connection.ID) || !validCommand {
		return agentConnection{}, errors.New("invalid agent connection")
	}
	return connection, nil
}

func (h reviewHub) agentCommand(ctx context.Context, s store, action string, command []string, out io.Writer) error {
	switch action {
	case "status":
		presence, err := h.reviewAgentPresence(s)
		if err != nil {
			return err
		}
		return encode(out, presence)
	case "disconnect":
		return h.disconnectAgent(s)
	case "connect":
		if len(command) == 0 {
			return errors.New("provide a trusted agent wake command after --")
		}
		executable, err := exec.LookPath(command[0])
		if err != nil {
			return err
		}
		executable, err = filepath.Abs(executable)
		if err != nil {
			return err
		}
		page, err := s.lock("page")
		if err != nil {
			return err
		}
		defer page.Close()
		if _, err := h.register(s); err != nil {
			return err
		}
		if _, err := h.ensureServing(ctx); err != nil {
			return err
		}
		lock, err := h.connectionLock(s)
		if err != nil {
			return err
		}
		defer lock.Close()
		connection := agentConnection{ID: token(), Command: append([]string{executable}, command[1:]...), Environment: agentEnvironment()}
		if err := writeJSON(h.connectionPath(s), connection); err != nil {
			return err
		}
		return encode(out, inboxPresence{Wake: "ready"})
	default:
		return errors.New("use vire agent status, connect, or disconnect")
	}
}

func (h reviewHub) disconnectAgent(s store) error {
	if _, err := os.Stat(h.connectionPath(s)); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	lock, err := h.connectionLock(s)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := os.Remove(h.connectionPath(s)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (h reviewHub) reviewAgentPresence(s store) (inboxPresence, error) {
	presence, err := agentPresence(s)
	if err != nil {
		return presence, err
	}
	connection, err := h.readConnection(s)
	if err != nil {
		presence.Wake = "failed"
		return presence, nil
	}
	if connection.ID != "" {
		presence.Wake = connection.Outcome
		if presence.Wake == "" {
			presence.Wake = "ready"
		}
	}
	if connection.Reviewer != nil {
		presence.Reviewer = connection.Reviewer.Phase
		if presence.Reviewer == "failed" {
			presence.Wake = "failed"
		} else if connection.Reviewer.prepared() {
			review, err := s.read()
			if err == nil {
				if s.reviewReadiness(review).Status == "draft" {
					presence.Reviewer = "draft"
				} else {
					presence.Reviewer = "ready"
				}
			}
		}
	}
	return presence, nil
}

func (h reviewHub) watchAgentConnections(ctx context.Context) {
	var workers sync.WaitGroup
	defer workers.Wait()
	ticker := time.NewTicker(wakePollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			entries, _ := os.ReadDir(filepath.Join(h.dir, "agents"))
			for _, entry := range entries {
				id, jsonFile := strings.CutSuffix(entry.Name(), ".json")
				if jsonFile && !entry.IsDir() {
					if s, ok := h.lookup(id); ok {
						h.wakeAgent(ctx, s, now, &workers)
					}
				}
			}
		}
	}
}

func (h reviewHub) wakeAgent(ctx context.Context, s store, now time.Time, workers *sync.WaitGroup) {
	running := flock.New(h.connectionPath(s) + ".running")
	acquired, err := running.TryLock()
	if err != nil || !acquired {
		running.Close()
		return
	}
	if !h.startWake(ctx, s, now, running, workers) {
		running.Close()
	}
}

func (h reviewHub) startWake(ctx context.Context, s store, now time.Time, running *flock.Flock, workers *sync.WaitGroup) bool {
	lock, err := h.connectionLock(s)
	if err != nil {
		return false
	}
	defer lock.Close()
	connection, err := h.readConnection(s)
	if err != nil || connection.ID == "" || ctx.Err() != nil {
		return false
	}
	if connection.Reviewer != nil && !connection.Reviewer.prepared() {
		return h.prepareReviewer(ctx, s, connection, running, workers)
	}
	r, err := s.read()
	if err != nil || r.Round == 0 {
		return false
	}
	var pending string
	for i := len(r.Feedback) - 1; i >= 0; i-- {
		if f := r.Feedback[i]; f.awaitsAgent() {
			pending = f.ID
			break
		}
	}
	if pending == "" {
		for _, l := range r.LineLookups {
			if l.pending(r) {
				pending = l.ID
				break
			}
		}
	}
	if pending == "" {
		code, err := s.readCodeThreads()
		if err != nil {
			return false
		}
		_, pending = code.nextCodeEvent(now)
		if pending == "" {
			return false
		}
	}
	if pending == connection.Question {
		if connection.Outcome == "waking" {
			// A previous review server exited without recording the result.
			connection.Outcome = "failed"
			if writeJSON(h.connectionPath(s), connection) != nil {
				return false
			}
		}
		if connection.Outcome == "notified" || connection.Attempts >= wakeMaxAttempts || now.Sub(connection.Attempted) < wakeRetryDelay {
			return false
		}
	} else {
		connection.Question = pending
		connection.Attempts = 0
	}
	presence, err := agentPresence(s)
	if err != nil || presence.Listening || presence.Answering != "" {
		return false
	}
	connection.Attempts++
	connection.WakeID = token()
	connection.Attempted = now
	connection.Outcome = "waking"
	if writeJSON(h.connectionPath(s), connection) != nil {
		return false
	}

	wake, cancel := context.WithTimeout(ctx, wakeTimeout)
	var wait func() error
	if connection.Reviewer != nil {
		wait = func() error {
			return h.runReviewer(wake, s, connection, reviewerFollowUpPrompt(s.branch), pending)
		}
	} else {
		cmd := exec.CommandContext(wake, connection.Command[0], connection.Command[1:]...)
		cmd.Dir = s.repo.root
		cmd.Env = append(connection.commandEnvironment(cmd.Environ()), "VIRE_REVIEW_BRANCH="+s.branch, "VIRE_REVIEW_ROOT="+s.repo.root, "VIRE_WAKE_EVENT="+pending, codeInboxWakeEnv+"="+connection.WakeID)
		configureProcess(cmd, false)
		cmd.Cancel = func() error { return stopProcess(cmd) }
		cmd.WaitDelay = time.Second
		if err := cmd.Start(); err != nil {
			cancel()
			connection.Outcome = "failed"
			_ = writeJSON(h.connectionPath(s), connection)
			return false
		}
		wait = cmd.Wait
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		defer running.Close()
		defer cancel()
		err := wait()
		if err := h.finishWake(s, connection, err); err != nil {
			fmt.Fprintln(os.Stderr, "Vire agent wake:", err)
		}
	}()
	return true
}

func (h reviewHub) finishWake(s store, started agentConnection, result error) error {
	err := h.recordWakeOutcome(s, started, result)
	if started.Reviewer != nil || result != nil {
		err = errors.Join(err, recoverAgentWake(s, started.WakeID))
	}
	// The linked review is usable even if remembering its account fails.
	_ = h.savePendingCodeAccounts(s)
	return err
}

func (h reviewHub) recordWakeOutcome(s store, started agentConnection, result error) error {
	lock, err := h.connectionLock(s)
	if err != nil {
		return err
	}
	defer lock.Close()
	connection, err := h.readConnection(s)
	if err != nil || connection.ID != started.ID || connection.Question != started.Question || connection.WakeID != started.WakeID {
		return err
	}
	connection.Outcome = "notified"
	if result == nil && connection.Reviewer != nil {
		review, err := s.read()
		if err != nil {
			result = err
		} else {
			code, codeErr := s.readCodeThreads()
			if codeErr != nil {
				result = codeErr
			} else if pendingAgentItem(review, started.Question) || code.codePending(started.Question, time.Now()) {
				result = errors.New("background agent finished without replying to the queued feedback")
			}
		}
	}
	if result != nil {
		connection.Outcome = "failed"
	}
	return writeJSON(h.connectionPath(s), connection)
}
