package vire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/gofrs/flock"
)

type Command struct {
	Args []string            `json:"args,omitempty"`
	OS   map[string][]string `json:"os,omitempty"`
}

type Viewport struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type Role struct {
	Login       []Step  `json:"login,omitempty"`
	Create      Command `json:"create,omitempty,omitzero"`
	Requires2FA bool    `json:"requires2fa,omitempty"`
	TwoFactor   string  `json:"twoFactor,omitempty"`
}

type Config struct {
	Version    int                 `json:"version"`
	Base       string              `json:"base,omitempty"`
	Visible    []string            `json:"visiblePaths"`
	Visual     []string            `json:"visualPaths,omitzero"`
	Image      string              `json:"captureImage,omitempty"`
	CacheBuild bool                `json:"cacheBuild,omitempty"`
	Checkout   Command             `json:"checkout,omitempty,omitzero"`
	Start      Command             `json:"start,omitempty,omitzero"`
	Stop       Command             `json:"stop,omitempty,omitzero"`
	Prepare    []Command           `json:"prepare,omitempty"`
	Ready      string              `json:"ready,omitempty"`
	Port       int                 `json:"port,omitempty"`
	Roles      map[string]Role     `json:"roles,omitempty"`
	Viewports  map[string]Viewport `json:"viewports,omitempty"`
	Locales    []string            `json:"locales,omitempty"`
	WebFonts   []string            `json:"webFonts,omitempty"`
	Masks      []string            `json:"masks,omitempty"`
	Redact     []string            `json:"redact,omitempty"`
	PassEnv    []string            `json:"passEnv,omitempty"`
	Sweep      []Scenario          `json:"sweep,omitempty"`
	Clock      string              `json:"clock,omitempty"`
}

type Service struct {
	URL  string `json:"url"`
	Port int    `json:"port"`
}

type LocalConfig struct {
	Database string             `json:"database,omitempty"`
	CopyFrom string             `json:"copyFrom,omitempty"`
	Accounts map[string]string  `json:"accounts,omitempty"`
	Services map[string]Service `json:"services,omitempty"`
}

func configs(r repository) (Config, LocalConfig, string, error) {
	var c Config
	l := LocalConfig{Database: "isolated"}
	project, err := os.ReadFile(filepath.Join(r.root, ".vire", "config.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return c, l, "", err
	}
	if len(project) > 0 {
		if err := decode(bytes.NewReader(project), &c); err != nil {
			return c, l, "", fmt.Errorf(".vire/config.json: %w", err)
		}
		if c.Version != 1 {
			return c, l, "", errors.New(".vire/config.json: version must be 1")
		}
	}
	local, err := os.ReadFile(filepath.Join(r.root, ".vire", "config.local.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return c, l, "", err
	}
	if len(local) > 0 {
		if err := decode(bytes.NewReader(local), &l); err != nil {
			return c, l, "", fmt.Errorf(".vire/config.local.json: %w", err)
		}
	}
	if !slices.Contains([]string{"isolated", "copy"}, l.Database) {
		return c, l, "", errors.New("database must be isolated or copy")
	}
	if l.Database == "copy" && l.CopyFrom == "" {
		return c, l, "", errors.New("copy mode requires copyFrom")
	}
	for role, mode := range l.Accounts {
		if _, ok := c.Roles[role]; !ok || (mode != "existing" && mode != "create") {
			return c, l, "", fmt.Errorf("invalid account mode for %q", role)
		}
	}
	return c, l, digest(append(append(project, 0), local...)), nil
}

type store struct {
	repo        repository
	branch, dir string
}

func newStore(r repository, branch string) store {
	label := strings.Trim(invalidLabel.ReplaceAllString(branch, "-"), "-.")
	if label == "" {
		label = "branch"
	}
	if len(label) > 22 {
		label = label[:22]
	}
	key := label + "-" + digest([]byte(branch))[:12]
	return store{r, branch, filepath.Join(r.root, ".vire", "reviews", key)}
}

var invalidLabel = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
var identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,95}$`)

func (s store) lock(name string) (*flock.Flock, error) {
	root := filepath.Dir(s.dir)
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	f := s.lockFile(name)
	if err := f.Lock(); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (s store) lockFile(name string) *flock.Flock {
	return flock.New(filepath.Join(filepath.Dir(s.dir), filepath.Base(s.dir)+"."+name+".lock"))
}

func (s store) read() (Review, error) {
	r := Review{SchemaVersion: 1, Branch: s.branch, SummaryStatus: "unverified"}
	data, err := os.Open(filepath.Join(s.dir, "review.json"))
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	defer data.Close()
	// Consume retired fields from older reviews. Writes use Review and drop them.
	saved := struct {
		*Review
		Declared           json.RawMessage `json:"declared"`
		AuthorBaseline     json.RawMessage `json:"authorBaseline"`
		Undeclared         json.RawMessage `json:"undeclared"`
		IndependentMatches json.RawMessage `json:"independentMatches"`
	}{Review: &r}
	err = decode(data, &saved)
	if err == nil && (r.SchemaVersion != 1 || r.Branch != s.branch) {
		err = errors.New("review version or branch does not match")
	}
	if err == nil {
		invalidateStaleCaptures(&r)
	}
	return r, err
}

func (s store) update(edit func(*Review) error) (Review, error) {
	lock, err := s.lock("write")
	if err != nil {
		return Review{}, err
	}
	defer lock.Close()
	r, err := s.read()
	if err != nil {
		return r, err
	}
	previous := r
	if err := edit(&r); err != nil {
		return r, err
	}
	invalidateStaleCaptures(&r)
	if previous.Commits.MergeBase != r.Commits.MergeBase || previous.Commits.Head != r.Commits.Head {
		carryFileViews(s, previous, &r)
	}
	sort.SliceStable(r.Cards, func(i, j int) bool { return r.Cards[i].Priority < r.Cards[j].Priority })
	r.Cards = nonNil(r.Cards)
	r.Flows = nonNil(r.Flows)
	r.Scenarios = nonNil(r.Scenarios)
	r.Evidence = nonNil(r.Evidence)
	r.Feedback = nonNil(r.Feedback)
	r.Independent = nonNil(r.Independent)
	r.IndependentHunks = nonNil(r.IndependentHunks)
	r.Dismissals = nonNil(r.Dismissals)
	r.TodoHunks = nonNil(r.TodoHunks)
	r.CaptureDirty = nonNil(r.CaptureDirty)
	if r.FinalPass != nil && r.FinalPass.Revision != reportRevision(r) {
		r.FinalPass = nil
	}
	data, err := jsonDocument(r)
	if err != nil {
		return Review{}, err
	}
	path := filepath.Join(s.dir, "review.json")
	if previous, err := os.ReadFile(path); err == nil && bytes.Equal(previous, data) {
		return r, nil
	}
	return r, writeAtomic(path, data)
}

func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

func decode(input io.Reader, out any) error {
	d := json.NewDecoder(input)
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("expected exactly one JSON document")
	}
	return nil
}

func writeJSON(path string, value any) error {
	data, err := jsonDocument(value)
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

func jsonDocument(value any) ([]byte, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func writeAtomic(path string, data []byte) error {
	return publishFile(path, data, replaceFile)
}

func publishFile(path string, data []byte, publish func(string, string) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".write-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return publish(f.Name(), path)
}

func lookupHunks(hunks []Hunk) map[string]Hunk {
	m := make(map[string]Hunk, len(hunks))
	for _, h := range hunks {
		m[h.ID] = h
	}
	return m
}

func cardFingerprint(ids []string, hunks map[string]Hunk) (string, bool) {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		h, ok := hunks[id]
		if !ok {
			return "", false
		}
		parts = append(parts, h.Fingerprint)
	}
	slices.Sort(parts)
	return digest([]byte(strings.Join(parts, "\n"))), true
}

func addUnique(values []string, extra ...string) []string {
	for _, id := range extra {
		if !slices.Contains(values, id) {
			values = append(values, id)
		}
	}
	return values
}

func flowFiles(r repository, commit string) ([]Flow, error) {
	paths, err := r.git("ls-tree", "-r", "--name-only", "-z", commit, "--", ".vire/flows")
	if err != nil {
		return nil, err
	}
	var flows []Flow
	for _, path := range strings.Split(string(paths), "\x00") {
		if !strings.HasSuffix(path, ".json") {
			continue
		}
		data, err := r.git("show", commit+":"+path)
		if err != nil {
			return nil, err
		}
		var flow Flow
		if err := decode(bytes.NewReader(data), &flow); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !identifier.MatchString(flow.ID) || flow.Title == "" || len(flow.Nodes) == 0 || len(flow.Nodes) > 12 {
			return nil, fmt.Errorf("%s: map needs an ID, title and 1–12 nodes", path)
		}
		nodes := map[string]bool{}
		for _, node := range flow.Nodes {
			if !identifier.MatchString(node.ID) || node.Title == "" || nodes[node.ID] {
				return nil, fmt.Errorf("%s: invalid or duplicate node %q", path, node.ID)
			}
			nodes[node.ID] = true
		}
		for _, edge := range flow.Edges {
			if !nodes[edge.From] || !nodes[edge.To] || edge.Trigger == "" {
				return nil, fmt.Errorf("%s: invalid map edge", path)
			}
		}
		flows = append(flows, flow)
	}
	return flows, nil
}

func syncReview(r *Review, c Commits, hunks []Hunk, flows, before []Flow, rewrite bool) {
	if r.Commits == c {
		return
	}
	first := r.Round == 0
	previous := r.Commits
	r.Commits = c
	r.FinalPass = nil
	r.Overview = nil
	r.Round++
	lookup := lookupHunks(hunks)
	r.TodoHunks = nil
	for _, h := range hunks {
		if !slices.Contains(r.IndependentHunks, h.ID) {
			r.TodoHunks = append(r.TodoHunks, h.ID)
		}
	}
	r.Dismissals = slices.DeleteFunc(r.Dismissals, func(d Dismissal) bool { _, exists := lookup[d.Hunk]; return !exists })
	for i := range r.Cards {
		card := &r.Cards[i]
		if len(card.Hunks) == 0 {
			continue
		}
		if _, ok := cardFingerprint(card.Hunks, lookup); ok {
			if card.Change == "removed" || card.Change == "pending" {
				card.Change = "changed"
				card.Round = r.Round
				r.CaptureDirty = addUnique(r.CaptureDirty, card.Scenarios...)
			}
			continue
		}
		if card.Change == "removed" {
			continue
		}
		r.CaptureDirty = addUnique(r.CaptureDirty, card.Scenarios...)
		card.Round = r.Round
		delete(r.ReviewedItems, card.ID)
		card.Change = "removed"
		for _, h := range hunks {
			if slices.Contains(card.Sources, h.Path) || slices.Contains(card.Sources, h.OldPath) {
				card.Change = "pending"
				break
			}
		}
	}
	r.Checks = slices.DeleteFunc(r.Checks, func(check OutcomeCheck) bool {
		return !slices.ContainsFunc(r.Cards, func(c Card) bool { return c.ID == check.Card && activeCaptureCard(c) })
	})
	r.Independent = slices.DeleteFunc(r.Independent, func(f Finding) bool { _, ok := cardFingerprint(f.Hunks, lookup); return !ok })
	r.IndependentHunks = slices.DeleteFunc(r.IndependentHunks, func(id string) bool { _, ok := lookup[id]; return !ok })
	r.AllCapture = r.AllCapture || first || rewrite || previous.MergeBase != c.MergeBase
	r.Flows = flows
	for fi := range r.Flows {
		for ni := range r.Flows[fi].Nodes {
			node := &r.Flows[fi].Nodes[ni]
			node.New = true
			for _, flow := range before {
				if flow.ID != r.Flows[fi].ID {
					continue
				}
				for _, old := range flow.Nodes {
					if old.ID == node.ID {
						node.New = false
					}
				}
			}
		}
	}
}

func captureStale(r *Review, scenario string) bool {
	return scenario != "" && (r.AllCapture || slices.Contains(r.CaptureDirty, scenario))
}

func invalidateStaleCaptures(r *Review) {
	if !r.AllCapture && len(r.CaptureDirty) == 0 {
		return
	}
	stale := make(map[string]bool)
	for i := range r.Evidence {
		e := &r.Evidence[i]
		if !captureStale(r, e.Scenario) {
			continue
		}
		stale[e.ID] = true
		if e.Status == "verified" {
			e.Status = "unverified"
			if e.Problem == "" {
				e.Problem = "This scenario needs a new capture."
			}
		}
	}
	usesStaleEvidence := func(ids []string) bool {
		return slices.ContainsFunc(ids, func(id string) bool { return stale[id] })
	}
	if r.Overview != nil {
		for i := range r.Overview.Rechecks {
			check := &r.Overview.Rechecks[i]
			if check.Status == "verified" && usesStaleEvidence(check.Evidence) {
				check.Status = "unverified"
			}
		}
	}
	for i := range r.Cards {
		card := &r.Cards[i]
		fallback := "unverified"
		if len(card.Hunks) > 0 {
			fallback = "inferred"
		}
		if card.Status == "verified" && (usesStaleEvidence(card.Evidence) ||
			slices.ContainsFunc(card.Scenarios, func(id string) bool { return captureStale(r, id) })) {
			card.Status = fallback
		}
		for j := range card.Claims {
			claim := &card.Claims[j]
			if claim.Status == "verified" && usesStaleEvidence(claim.Evidence) {
				claim.Status = fallback
			}
		}
	}
}
