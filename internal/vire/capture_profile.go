package vire

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A profile is a recipe, never a grant of permission or a set of results.
// Only the normalized setup is executed. Keep its input guards on the plan
// so later rounds cannot accidentally use dependencies for a different tree.
type profileInputs struct {
	Reference string   `json:"reference,omitempty"`
	Inputs    []string `json:"inputs,omitempty"`
}

type captureProfile struct {
	Description string `json:"description"`
	profileInputs
	Setup captureSetup `json:"setup"`
}

func profileDirs(repo repository) []string {
	return []string{filepath.Join(repo.root, ".vire", "capture-profiles"), filepath.Join(repo.root, ".vire", "reviews", ".profiles")}
}

func loadProfile(repo repository, name string) (captureProfile, error) {
	var p captureProfile
	if !identifier.MatchString(name) || strings.Contains(name, ":") {
		return p, errors.New("invalid capture profile name")
	}
	var found string
	for _, dir := range profileDirs(repo) {
		file := filepath.Join(dir, name+".json")
		info, err := os.Lstat(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return p, err
		}
		if found != "" {
			return p, fmt.Errorf("two capture profiles named %q", name)
		}
		if info.Size() > 1<<20 {
			return p, errors.New("capture profile exceeds 1 MiB")
		}
		if !info.Mode().IsRegular() {
			return p, errors.New("capture profile must be a regular file")
		}
		found = file
	}
	if found == "" {
		return p, fmt.Errorf("unknown capture profile %q", name)
	}
	f, err := os.Open(found)
	if err != nil {
		return p, err
	}
	defer f.Close()
	if err := decode(io.LimitReader(f, 1<<20), &p); err != nil {
		return p, err
	}
	if len(p.Setup) == 0 || strings.TrimSpace(p.Description) == "" {
		return p, errors.New("profile needs a description and setup")
	}
	return p, nil
}

func (g profileInputs) check(s store, r Review) error {
	if g.Reference == "" && len(g.Inputs) == 0 {
		return nil
	}
	if len(g.Inputs) == 0 || !(hexID(g.Reference, 40) || hexID(g.Reference, 64)) {
		return errors.New("provide a full reference commit and the input paths used by this setup")
	}
	repo := s.repo
	if r.Working {
		repo = s.snapshotRepository()
	}
	for _, pattern := range g.Inputs {
		if !filepath.IsLocal(pattern) {
			return fmt.Errorf("invalid profile input %q", pattern)
		}
		if _, err := filepath.Match(pattern, ""); err != nil {
			return err
		}
	}
	for _, side := range []struct{ name, commit string }{{"base", r.Commits.MergeBase}, {"head", r.Commits.Head}} {
		if side.commit == "" {
			return errors.New("run vire diff to select the comparison")
		}
		if side.commit == g.Reference {
			continue
		}
		changed, err := repo.git("diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", g.Reference, side.commit, "--")
		if err != nil {
			return fmt.Errorf("cannot compare %s with profile reference: %w", side.name, err)
		}
		for path := range strings.SplitSeq(string(changed), "\x00") {
			if path != "" && slices.ContainsFunc(g.Inputs, func(pattern string) bool { return globMatch(pattern, path) }) {
				return fmt.Errorf("%s changed on %s. Refresh the profile inputs or use a review-specific setup", path, side.name)
			}
		}
	}
	return nil
}

func captureProfiles(ctx context.Context, s store, out io.Writer) error {
	r, err := s.read()
	if err != nil {
		return err
	}
	c, local, hash, err := configs(s.repo)
	if err != nil {
		return err
	}
	var names []string
	for _, dir := range profileDirs(s.repo) {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".json") {
				names = append(names, strings.TrimSuffix(entry.Name(), ".json"))
			}
		}
	}
	type choice struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Problem     string `json:"problem,omitempty"`
	}
	choices := []choice{}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		p, err := loadProfile(s.repo, name)
		if err == nil {
			err = p.check(s, r)
		}
		if err == nil {
			// Validate project constraints and the local runner through the same
			// checks as planning. Review-specific scenarios may not exist yet.
			var effective Config
			var configHash string
			effective, configHash, err = applyCaptureSetup(c, hash, p.Setup)
			if err == nil {
				_, err = buildPlan(ctx, effective, local, configHash, nil)
			}
		}
		candidate := choice{Name: name, Description: p.Description}
		if err != nil {
			candidate.Problem = err.Error()
		}
		choices = append(choices, candidate)
	}
	return encode(out, choices)
}
