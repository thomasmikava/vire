package vire

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type codeTarget struct {
	Provider   string `json:"provider"`
	URL        string `json:"url"`
	Repository string `json:"repository"`
}

type codeAccount struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Profile string `json:"profile,omitempty"`
}

func (a codeAccount) valid() bool {
	return a.ID != "" && a.Label != "" && len(a.ID) <= 160 && len(a.Label) <= 160 && len(a.Profile) <= 300 &&
		!strings.ContainsAny(a.ID+a.Label+a.Profile, "\x00\r\n")
}

func (a codeAccount) same(b codeAccount) bool { return a.ID == b.ID && a.Profile == b.Profile }

func webURL(value string) (*url.URL, bool) {
	u, err := url.Parse(value)
	return u, err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Opaque == "" && len(value) <= 1200
}

func parseCodeTarget(value string) (codeTarget, error) {
	u, ok := webURL(strings.TrimSpace(value))
	if !ok {
		return codeTarget{}, errors.New("Use an HTTPS pull request or merge request link.")
	}
	u.RawQuery, u.Fragment, u.ForceQuery = "", "", false
	u.Host = strings.ToLower(u.Host)
	parts := strings.Split(strings.Trim(strings.TrimPrefix(u.Path, "/"), "/"), "/")
	if len(parts) < 4 || u.RawPath != "" && strings.Contains(strings.ToLower(u.RawPath), "%2f") ||
		slices.ContainsFunc(parts, func(p string) bool { return p == "" || p == ".." || p == "." || strings.ContainsAny(p, "\x00\r\n") }) {
		return codeTarget{}, errors.New("Use a link to a single pull request or merge request.")
	}
	for i := len(parts) - 1; i >= 4; i-- {
		if slices.Contains([]string{"files", "commits", "checks", "changes", "diff", "diffs", "overview", "activity", "pipelines"}, parts[i]) {
			parts = parts[:i]
		} else {
			break
		}
	}
	number, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil || number <= 0 {
		return codeTarget{}, errors.New("Use a link to a single pull request or merge request.")
	}
	var provider string
	repoEnd := len(parts) - 2
	switch parts[repoEnd] {
	case "pull":
		provider = "github"
		for i := range parts[:repoEnd] {
			parts[i] = strings.ToLower(parts[i])
		}
	case "merge_requests":
		provider = "gitlab"
		if parts[repoEnd-1] == "-" {
			repoEnd--
		} else {
			parts = slices.Insert(parts, repoEnd, "-")
		}
	case "pull-requests":
		provider = "bitbucket"
	}
	if provider == "" || repoEnd < 2 {
		return codeTarget{}, errors.New("Use a GitHub, GitLab, or Bitbucket review link.")
	}
	parts[len(parts)-1] = strconv.Itoa(number)
	u.Path, u.RawPath = "/"+strings.Join(parts, "/"), ""
	repository := u.Host + "/" + strings.Join(parts[:repoEnd], "/")
	return codeTarget{provider, u.String(), repository}, nil
}

type codeRemoteFile struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath,omitempty"`
	Patch   string `json:"patch,omitempty"`
}

type codeSnapshot struct {
	Target  codeTarget       `json:"target"`
	Account codeAccount      `json:"account"`
	Base    string           `json:"base"`
	Head    string           `json:"head"`
	State   string           `json:"state"`
	Method  string           `json:"method"`
	Files   []codeRemoteFile `json:"files,omitempty"`
	Threads []codeThread     `json:"threads,omitempty"`
}

func (t codeTarget) host() string {
	host, _, _ := strings.Cut(t.Repository, "/")
	return host
}

func codeCommit(hash string) bool { return hexID(hash, 40) || hexID(hash, 64) }

func (snapshot *codeSnapshot) validate() error {
	t, err := parseCodeTarget(snapshot.Target.URL)
	if err != nil {
		return err
	}
	snapshot.Target = t
	if !snapshot.Account.valid() || !codeCommit(snapshot.Base) || !codeCommit(snapshot.Head) ||
		!slices.Contains([]string{"open", "closed", "merged"}, snapshot.State) ||
		!slices.Contains([]string{"review", "individual"}, snapshot.Method) {
		return errors.New("Send the verified account, comparison revisions, review state, and delivery method.")
	}
	files := make(map[string]bool)
	for _, f := range snapshot.Files {
		if !safeRelative(f.Path) || f.OldPath != "" && !safeRelative(f.OldPath) || files[f.Path] ||
			len(f.Patch) > 512<<10 || len(fileHeader.FindAllStringIndex(f.Patch, 2)) > 1 {
			return errors.New("Send one complete patch per changed PR file.")
		}
		files[f.Path] = true
	}
	threads := make(map[string]bool)
	for i, t := range snapshot.Threads {
		if t.ID == "" || len(t.ID) > 256 || threads[t.ID] || !safeRelative(t.Anchor.Path) {
			return errors.New("Send unique review thread IDs and repository paths.")
		}
		threads[t.ID] = true
		a := &snapshot.Threads[i].Anchor
		a.Leading, a.Trailing = nil, nil
		if len(a.Lines) > maxCodeSelection || len(strings.Join(a.Lines, "\n")) > 16<<10 {
			a.Lines = nil
		}
		if !t.Outdated && a.Start > 0 && a.End >= a.Start && a.End-a.Start < maxCodeSelection &&
			(a.Side == "before" || a.Side == "after") {
			index := slices.IndexFunc(snapshot.Files, func(f codeRemoteFile) bool { return f.Path == a.Path })
			if index >= 0 {
				selection := codeSelection{Path: a.Path, lineRange: a.lineRange, Base: snapshot.Base, Head: snapshot.Head}
				if anchor, err := readCodeAnchor(selection, snapshot.Files[index].Patch); err == nil {
					*a = anchor
					continue
				}
			}
		}
		snapshot.Threads[i].Outdated = true
	}
	return nil
}

func (s codeSnapshot) sameComparison(other *codeSnapshot) bool {
	return other != nil && s.Target == other.Target && s.Base == other.Base && s.Head == other.Head &&
		s.Account.same(other.Account) && s.Method == other.Method && s.State == other.State
}

type codeWrite struct {
	ID     string     `json:"id"`
	Body   string     `json:"body"`
	Anchor codeAnchor `json:"anchor"`
	Thread string     `json:"thread,omitempty"`
}

type codeAttempt struct {
	Target       codeTarget  `json:"target"`
	Account      codeAccount `json:"account"`
	Base         string      `json:"base"`
	Head         string      `json:"head"`
	Method       string      `json:"method"`
	AuthorizedAt time.Time   `json:"authorizedAt,omitzero"`
}

type codeJob struct {
	ID            string                 `json:"id"`
	Action        string                 `json:"action"`
	Attempt       codeAttempt            `json:"attempt"`
	Preferences   map[string]codeAccount `json:"preferences,omitempty"`
	Local         Commits                `json:"local"`
	Thread        string                 `json:"thread,omitempty"`
	Drafts        []codeWrite            `json:"drafts,omitempty"`
	Writing       bool                   `json:"writing,omitempty"`
	Remember      bool                   `json:"remember,omitempty"`
	AccountChosen bool                   `json:"accountChosen,omitempty"`
	Expires       time.Time              `json:"expires"`
}

func (s *codeThreads) remoteThread(id string) *codeThread {
	if s.Remote != nil && id != "" {
		i := slices.IndexFunc(s.Remote.Threads, func(t codeThread) bool { return t.ID == id })
		if i >= 0 {
			return &s.Remote.Threads[i]
		}
	}
	return nil
}

func (s *codeThreads) sending(id string) bool {
	return s.Job != nil && (s.Job.Action == "send" || s.Job.Action == "reconcile") &&
		slices.ContainsFunc(s.Job.Drafts, func(d codeWrite) bool { return d.ID == id })
}

func (s *codeThreads) expireWrite(now time.Time) bool {
	if s.Job == nil || now.Before(s.Job.Expires) {
		return false
	}
	if s.Job.Writing {
		s.setDelivery(s.Job, nil)
		s.Notice = "Delivery could not be confirmed. Check the PR before retrying."
	} else {
		s.Notice = "The check expired. Try again when the agent is connected."
	}
	s.Job = nil
	return true
}

func (s *codeThreads) draftWrite(d codeDraft, history *codeAnchorMap) (codeWrite, string) {
	if d.Uncertain != nil {
		return codeWrite{}, "Check delivery"
	}
	if s.Remote == nil {
		return codeWrite{}, "Link a PR"
	}
	if s.RefreshNeeded {
		return codeWrite{}, "Check the PR connection"
	}
	if d.Target != "" && s.Remote.Target.URL != d.Target {
		return codeWrite{}, "Draft is for another PR"
	}
	if s.Remote.State != "open" {
		return codeWrite{}, "The PR is " + s.Remote.State
	}
	if d.Thread != "" {
		t := s.remoteThread(d.Thread)
		if t == nil {
			return codeWrite{}, "Thread is unavailable"
		}
		if t.Resolved {
			return codeWrite{}, "Thread was resolved"
		}
		return codeWrite{d.ID, d.Body, t.Anchor, d.Thread}, ""
	}
	a, ok := d.Anchor.move(s.Remote.Files, s.Remote.Base, s.Remote.Head, history)
	if !ok {
		return codeWrite{}, "Needs a new line"
	}
	return codeWrite{d.ID, d.Body, a, ""}, ""
}

func (s *codeThreads) previewID() string {
	if s.Remote == nil {
		return ""
	}
	data, _ := json.Marshal([]any{s.Remote.Target, s.Remote.Account, s.Remote.Base, s.Remote.Head,
		s.Remote.State, s.Remote.Method, s.Drafts, s.Remote.Threads})
	return digest(data)
}

func remoteAttempt(remote *codeSnapshot) codeAttempt {
	return codeAttempt{Target: remote.Target, Account: remote.Account, Base: remote.Base, Head: remote.Head, Method: remote.Method}
}

func (h reviewHub) startCodeJob(s store, r Review, state *codeThreads, a codeAction, now time.Time) error {
	if state.Job != nil {
		return errors.New("The agent is already working on a PR action for this review.")
	}
	job := codeJob{ID: token(), Action: a.Action, Expires: now.Add(questionClaimDuration), Local: r.Commits}
	switch a.Action {
	case "refresh":
		if a.URL != "" {
			target, err := parseCodeTarget(a.URL)
			if err != nil {
				return err
			}
			job.Attempt.Target = target
		} else if state.Remote != nil {
			job.Attempt.Target = state.Remote.Target
		}
		settings, err := h.readRepositorySettings(repositoryID(s.repo.root))
		if err != nil {
			return err
		}
		job.Preferences = settings.ReviewAccounts
		job.Attempt.Account = job.Preferences[job.Attempt.Target.Repository]
		if state.Remote != nil && job.Attempt.Target == state.Remote.Target {
			job.Attempt.Account = state.Remote.Account
		}
		if a.Account != nil {
			selected := *a.Account
			if !selected.valid() || !slices.Contains(state.Accounts, selected) || job.Attempt.Target.host() != state.AccountHost {
				return errors.New("Choose an account reported by the connected agent.")
			}
			job.Attempt.Account, job.Remember, job.AccountChosen = selected, a.Remember, true
		}
	case "send", "resolve", "reopen":
		if state.Remote == nil || state.RefreshNeeded || a.Preview == "" || a.Preview != state.previewID() {
			return errors.New("The preview changed. Check the PR and drafts again.")
		}
		job.Attempt = remoteAttempt(state.Remote)
		if state.Remote.State != "open" {
			return errors.New("The PR is " + state.Remote.State + ".")
		}
		if a.Action == "send" {
			if len(a.Drafts) == 0 || len(a.Drafts) > 100 {
				return errors.New("Select up to 100 ready drafts.")
			}
			history := newCodeAnchorMap(s)
			for _, id := range a.Drafts {
				i := slices.IndexFunc(state.Drafts, func(d codeDraft) bool { return d.ID == id })
				if i < 0 || slices.ContainsFunc(job.Drafts, func(d codeWrite) bool { return d.ID == id }) {
					return errors.New("The draft list changed.")
				}
				if state.Drafts[i].Excluded {
					return errors.New("A draft was held back. Review your selection again.")
				}
				d, problem := state.draftWrite(state.Drafts[i], history)
				if problem != "" {
					return errors.New(problem)
				}
				job.Drafts = append(job.Drafts, d)
				if d.Thread != "" {
					job.Attempt.Method = "individual"
				}
				state.Drafts[i].Problem = ""
			}
		} else {
			t := state.remoteThread(a.Thread)
			if t == nil || t.Resolved == (a.Action == "resolve") {
				return errors.New("The thread state changed. Refresh review comments.")
			}
			job.Thread = a.Thread
		}
	case "reconcile":
		i := slices.IndexFunc(state.Drafts, func(d codeDraft) bool { return d.ID == a.ID && d.Uncertain != nil })
		if i < 0 {
			return errors.New("This draft has no pending delivery check.")
		}
		d := state.Drafts[i]
		job.Attempt, job.Drafts = *d.Uncertain, []codeWrite{{d.ID, d.Body, d.Anchor, d.Thread}}
	default:
		return errors.New("Unknown code review action.")
	}
	state.Job, state.Notice = &job, ""
	return nil
}

type codeDelivery struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	ProviderID string `json:"providerId,omitempty"`
	URL        string `json:"url,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

func (s *codeThreads) setDelivery(job *codeJob, results []codeDelivery) {
	for _, write := range job.Drafts {
		i := slices.IndexFunc(s.Drafts, func(d codeDraft) bool { return d.ID == write.ID })
		if i < 0 {
			continue
		}
		d := &s.Drafts[i]
		result := codeDelivery{Status: "uncertain"}
		if index := slices.IndexFunc(results, func(r codeDelivery) bool { return r.ID == write.ID }); index >= 0 {
			result = results[index]
		}
		switch result.Status {
		case "sent":
			s.Receipts = append(s.Receipts, codeReceipt{write.ID, result.ProviderID, result.URL})
			s.Drafts = slices.Delete(s.Drafts, i, i+1)
		case "unsent":
			d.Uncertain, d.Problem = nil, result.Reason
		default:
			d.Uncertain, d.Problem = &job.Attempt, "Delivery unknown"
			d.Anchor = write.Anchor
		}
	}
}

func (s codeThreads) deliveryNotice(job *codeJob) string {
	sent, unsent, uncertain := 0, 0, 0
	for _, write := range job.Drafts {
		i := slices.IndexFunc(s.Drafts, func(d codeDraft) bool { return d.ID == write.ID })
		switch {
		case i < 0:
			sent++
		case s.Drafts[i].Uncertain != nil:
			uncertain++
		default:
			unsent++
		}
	}
	var parts []string
	if sent > 0 {
		parts = append(parts, fmt.Sprintf("%d sent", sent))
	}
	if unsent > 0 {
		parts = append(parts, fmt.Sprintf("%d unsent", unsent))
	}
	if uncertain > 0 {
		parts = append(parts, fmt.Sprintf("%d need a delivery check", uncertain))
	}
	return strings.Join(parts, " · ")
}
