package vire

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// VisualState describes a materially changed screen or state and the exact
// paired screenshot intended to show it. Several states may share a capture.
type VisualState struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Cards []string `json:"cards,omitempty"`
	Hunks []string `json:"hunks,omitempty"`
	Shot  string   `json:"shot,omitempty"`
}

type visualChange struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

type CaptureIssue struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Path     string `json:"path,omitempty"`
	Card     string `json:"card,omitempty"`
	Scenario string `json:"scenario,omitempty"`
	Reason   string `json:"reason"`
}

type CaptureWaiver struct {
	Scope   string `json:"scope"`
	Reason  string `json:"reason"`
	Created string `json:"created"`
}

type CaptureReadiness struct {
	Status     string         `json:"status"`
	Missing    []CaptureIssue `json:"missing"`
	NextAction string         `json:"nextAction,omitempty"`
	Scope      string         `json:"scope,omitempty"`
	Waiver     *CaptureWaiver `json:"waiver,omitempty"`
}

var errCaptureDraft = errors.New("review is a draft with missing screenshots. Capture them or record a reviewer waiver on the review page")

type screenshotRequirement struct {
	ID, Title, Path, Card, Scenario string
	Frame                           int // 0 accepts any complete frame in the scenario.
	RequireCurrentHead              bool
}

func screenshotReference(ref string) (string, int) {
	scenario, number, ok := strings.Cut(ref, "#")
	frame, err := strconv.Atoi(number)
	if !ok || err != nil || frame < 1 || !identifier.MatchString(scenario) {
		return "", 0
	}
	return scenario, frame
}

func recordVisualStates(r *Review, states []VisualState, hunks map[string]Hunk) error {
	ids := make(map[string]bool, len(states))
	for i := range states {
		state := &states[i]
		state.Title = strings.TrimSpace(state.Title)
		if !identifier.MatchString(state.ID) || state.Title == "" || ids[state.ID] {
			return fmt.Errorf("visual state %q needs a unique ID and a title", state.ID)
		}
		ids[state.ID] = true
		for _, id := range state.Cards {
			if !slices.ContainsFunc(r.Cards, func(card Card) bool { return card.ID == id && activeCaptureCard(card) }) {
				return fmt.Errorf("visual state %s references an unavailable card %q", state.ID, id)
			}
		}
		for _, id := range state.Hunks {
			if _, ok := hunks[id]; !ok {
				return fmt.Errorf("visual state %s references unknown hunk %q", state.ID, id)
			}
		}
		if state.Shot != "" {
			scenario, _ := screenshotReference(state.Shot)
			if !slices.ContainsFunc(r.Scenarios, func(s Scenario) bool { return s.ID == scenario && s.Kind == "web" }) {
				return fmt.Errorf("visual state %s shot must refer to a recorded web scenario and frame, such as checkout#1", state.ID)
			}
			old := slices.ContainsFunc(r.VisualStates, func(previous VisualState) bool {
				return previous.ID == state.ID && previous.Shot == state.Shot && slices.Equal(previous.Cards, state.Cards) &&
					slices.Equal(previous.Hunks, state.Hunks)
			})
			if !old && slices.ContainsFunc(r.Evidence, func(e Evidence) bool { return e.Scenario == scenario && e.Head != r.Commits.Head }) {
				r.CaptureDirty = addUnique(r.CaptureDirty, scenario)
			}
		}
	}
	r.VisualStates = states
	return nil
}

func activeCaptureCard(card Card) bool {
	return card.Change != "removed" && card.Change != "pending"
}

// Legacy configurations identify visual assets conservatively within the
// user-visible paths. An explicit visualPaths setting takes precedence.
func visualPath(name string, c Config) bool {
	if c.Visual != nil {
		return visiblePath(name, c.Visual)
	}
	if !visiblePath(name, c.Visible) {
		return false
	}
	name = strings.ToLower(name)
	for _, part := range strings.Split(name, "/") {
		if slices.Contains([]string{"test", "tests", "__tests__", "fixtures", "mocks", "__mocks__", "docs", "stories",
			"email", "emails", "mail", "mailer", "notifications", ".github", ".vire"}, part) {
			return false
		}
	}
	extension := filepath.Ext(name)
	stem := strings.TrimSuffix(name, extension)
	for _, suffix := range []string{".test", ".spec", ".stories", ".mock"} {
		if strings.HasSuffix(stem, suffix) {
			return false
		}
	}
	return slices.Contains([]string{".html", ".htm", ".css", ".scss", ".sass", ".less", ".tsx", ".jsx", ".vue", ".svelte",
		".astro", ".hbs", ".ejs", ".twig", ".erb", ".jinja", ".jinja2", ".liquid", ".pug", ".cshtml", ".razor", ".svg"}, extension)
}

func syncVisualChanges(r *Review, hunks []Hunk, c Config) {
	r.VisualChanges = []visualChange{}
	lookup := lookupHunks(hunks)
	for _, hunk := range hunks {
		if visualPath(hunk.Path, c) || visualPath(hunk.OldPath, c) {
			r.VisualChanges = append(r.VisualChanges, visualChange{hunk.ID, hunk.Path})
		}
	}
	r.VisualStates = slices.DeleteFunc(r.VisualStates, func(state VisualState) bool {
		hunksRemain := slices.ContainsFunc(state.Hunks, func(id string) bool { _, exists := lookup[id]; return exists })
		cardRemains := slices.ContainsFunc(r.Cards, func(card Card) bool {
			return activeCaptureCard(card) && slices.Contains(state.Cards, card.ID)
		})
		staleCard := slices.ContainsFunc(r.Cards, func(card Card) bool {
			return !activeCaptureCard(card) && slices.Contains(state.Cards, card.ID)
		})
		if staleCard || slices.ContainsFunc(state.Hunks, func(id string) bool { _, exists := lookup[id]; return !exists }) {
			if scenario, _ := screenshotReference(state.Shot); scenario != "" {
				r.CaptureDirty = addUnique(r.CaptureDirty, scenario)
			}
		}
		return len(state.Hunks)+len(state.Cards) > 0 && !hunksRemain && !cardRemains
	})
}

// Reviews saved before visual paths were tracked can still recognize likely
// screens from their linked source files until the next CLI refresh.
func legacyVisualChanges(r Review, c Config) []visualChange {
	var changes []visualChange
	for _, card := range r.Cards {
		if !activeCaptureCard(card) {
			continue
		}
		for _, name := range card.Sources {
			if visualPath(name, c) {
				for _, id := range card.Hunks {
					changes = append(changes, visualChange{id, name})
				}
			}
		}
	}
	return changes
}

func screenshotRequirements(r Review, changes []visualChange, web map[string]bool) []screenshotRequirement {
	visual := make(map[string]bool, len(changes))
	covered, dismissed := map[string]bool{}, map[string]bool{}
	for _, change := range changes {
		visual[change.ID] = true
	}
	for _, dismissal := range r.Dismissals {
		covered[dismissal.Hunk] = true
		dismissed[dismissal.Hunk] = true
	}
	affected := map[string]Card{}
	for _, card := range r.Cards {
		if activeCaptureCard(card) {
			affected[card.ID] = card
		}
	}
	var result []screenshotRequirement
	described, journeyDescribed := map[string]bool{}, map[string]bool{}
	addLinks := func(cards, hunks []string) {
		for _, id := range cards {
			for _, hunk := range affected[id].Hunks {
				covered[hunk] = true
			}
		}
		for _, id := range hunks {
			covered[id] = true
		}
	}
	for _, state := range r.VisualStates {
		scenario, frame := screenshotReference(state.Shot)
		entry := screenshotRequirement{ID: "state/" + state.ID, Title: state.Title, Scenario: scenario, Frame: frame,
			RequireCurrentHead: len(state.Cards) == 0 && len(state.Hunks) == 0}
		if len(state.Cards) > 0 {
			entry.Card = state.Cards[0]
		}
		result = append(result, entry)
		for _, id := range state.Cards {
			described[id] = true
		}
		addLinks(state.Cards, state.Hunks)
	}
	for _, journey := range r.Journeys {
		for _, step := range journey.Steps {
			var linked []string
			for _, id := range step.Cards {
				if card, ok := affected[id]; ok && !described[id] &&
					(slices.ContainsFunc(card.Hunks, func(id string) bool { return visual[id] && !dismissed[id] }) ||
						slices.ContainsFunc(card.Scenarios, func(id string) bool { return web[id] })) {
					linked = append(linked, id)
				}
			}
			if len(linked) == 0 {
				continue
			}
			known := false
			for _, ref := range step.Shots {
				scenario, frame := screenshotReference(ref)
				if web[scenario] {
					result = append(result, screenshotRequirement{ID: "step/" + journey.ID + "/" + step.ID + "/" + ref, Title: step.Title,
						Card: linked[0], Scenario: scenario, Frame: frame})
					known = true
				}
			}
			if known {
				for _, id := range linked {
					journeyDescribed[id] = true
				}
				addLinks(linked, nil)
			}
		}
	}
	for _, card := range r.Cards {
		if _, ok := affected[card.ID]; !ok || described[card.ID] || journeyDescribed[card.ID] {
			continue
		}
		legacyScreen := slices.Contains([]string{"behavior", "finding", "state"}, card.Kind) &&
			slices.ContainsFunc(card.Hunks, func(id string) bool { return visual[id] && !dismissed[id] })
		linked := false
		for _, scenario := range card.Scenarios {
			if web[scenario] {
				result = append(result, screenshotRequirement{ID: "card/" + card.ID + "/" + scenario, Title: card.Title, Card: card.ID, Scenario: scenario})
				linked = true
			}
		}
		if legacyScreen && !linked {
			result = append(result, screenshotRequirement{ID: "card/" + card.ID, Title: card.Title, Card: card.ID})
		}
		if legacyScreen || linked {
			addLinks([]string{card.ID}, nil)
		}
	}
	paths := map[string]bool{}
	for _, change := range changes {
		if !covered[change.ID] && !paths[change.Path] {
			result = append(result, screenshotRequirement{ID: "path/" + change.Path, Title: change.Path, Path: change.Path})
			paths[change.Path] = true
		}
	}
	return result
}

func hasScreenshotFile(s store, name string) bool {
	file, found := strings.CutPrefix(name, "images/")
	if !found || !imageName(file) {
		return false
	}
	info, err := os.Lstat(filepath.Join(s.dir, "images", file))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

const missingOriginalScreen = "Only the updated version was captured. A comparison still needs the original screen."

func screenshotProblem(s store, r Review, requirement screenshotRequirement, web, afterOnly, configChanged bool) string {
	if !web {
		if requirement.Path != "" {
			return "This changed visual file needs a screen and screenshots."
		}
		return "Record a web capture scenario for this state."
	}
	index := slices.IndexFunc(r.Evidence, func(e Evidence) bool {
		return e.Scenario == requirement.Scenario && e.ID == "capture:"+requirement.Scenario && e.Kind == "web"
	})
	if index < 0 {
		if afterOnly {
			return "The new screen has not been captured."
		}
		return "The before and after screenshots have not been captured."
	}
	e := r.Evidence[index]
	cardsChanged := e.Head != r.Commits.Head && slices.ContainsFunc(r.Cards, func(card Card) bool {
		return card.ID == requirement.Card && card.Round == r.Round && (card.Change == "new" || card.Change == "changed")
	})
	if e.Base != r.Commits.MergeBase || e.Head == "" || r.AllCapture || configChanged || r.CaptureConfigID == "" ||
		cardsChanged || requirement.RequireCurrentHead && e.Head != r.Commits.Head {
		return "The review or capture setup changed. Capture this state again."
	}
	if e.Flaky {
		if e.Problem != "" {
			return e.Problem
		}
		return "The two capture attempts disagreed. Check both attempts and retry."
	}
	if e.Status != "verified" {
		if e.Problem != "" {
			return e.Problem
		}
		return "Capture failed. Retry the screenshots."
	}
	if slices.Contains(r.CaptureDirty, requirement.Scenario) {
		return "The scenario or its changes have been updated. Capture this state again."
	}
	if partialScreen(r, requirement.Scenario) {
		index := max(requirement.Frame, 1) - 1
		if index < len(e.Shots) && hasScreenshotFile(s, e.Shots[index].After) {
			return missingOriginalScreen
		}
		return "The screenshot of the updated version is missing."
	}
	complete := func(shot Shot) bool {
		return hasScreenshotFile(s, shot.After) && (afterOnly && shot.New || !afterOnly && hasScreenshotFile(s, shot.Before))
	}
	if requirement.Frame == 0 && slices.ContainsFunc(e.Shots, complete) ||
		requirement.Frame > 0 && requirement.Frame <= len(e.Shots) && complete(e.Shots[requirement.Frame-1]) {
		return ""
	}
	if afterOnly {
		return "The new screen screenshot is missing from this capture."
	}
	return "A before or after screenshot is missing from this capture."
}

func captureReadiness(s store, r Review, c Config, configHash string) CaptureReadiness {
	hub, _ := localReviewHub()
	return hub.captureReadiness(s, r, c, configHash)
}

func (h reviewHub) captureReadiness(s store, r Review, c Config, configHash string) CaptureReadiness {
	result := CaptureReadiness{Status: "ready", Missing: []CaptureIssue{}}
	plan, planErr := readPlan(s)
	if planErr == nil && configHash != "" {
		effective, hash, err := applyCaptureSetup(c, configHash, plan.Setup)
		if err == nil {
			c, configHash = effective, hash
		} else {
			configHash = ""
		}
	}
	changes := r.VisualChanges
	if changes == nil {
		changes = legacyVisualChanges(r, c)
	}
	scenarios, scenarioErr := scenarioSet(r, c)
	web, afterOnly := map[string]bool{}, map[string]bool{}
	for _, scenario := range scenarios {
		if scenario.Kind == "web" {
			web[scenario.ID] = true
			afterOnly[scenario.ID] = scenario.AfterOnly
		}
	}
	requirements := screenshotRequirements(r, changes, web)
	if len(requirements) == 0 {
		return result
	}
	configChanged := configHash == "" || (planErr == nil && r.CaptureConfigID != digest([]byte(configHash+"\x00"+plan.Image)))
	missingScenario := false
	var missing []screenshotRequirement
	for _, entry := range requirements {
		if reason := screenshotProblem(s, r, entry, web[entry.Scenario], afterOnly[entry.Scenario], configChanged); reason != "" {
			missingScenario = missingScenario || !web[entry.Scenario] || reason == missingOriginalScreen
			missing = append(missing, entry)
			result.Missing = append(result.Missing, CaptureIssue{entry.ID, entry.Title, entry.Path, entry.Card, entry.Scenario, reason})
		}
	}
	if len(missing) == 0 {
		return result
	}
	result.Status = "draft"
	slices.SortFunc(missing, func(a, b screenshotRequirement) int { return strings.Compare(a.ID, b.ID) })
	data, _ := json.Marshal([]any{s.dir, r.Branch, r.Working, r.Commits, configHash, missing})
	result.Scope = digest(data)
	if r.CaptureWaiver != nil && r.CaptureWaiver.Scope == result.Scope {
		result.Status, result.Waiver = "waived", r.CaptureWaiver
		return result
	}
	result.NextAction = "prepare"
	if missingScenario || configHash == "" || scenarioErr != nil || !hasCommand(c.Start) {
		result.NextAction = "set-up"
	} else if planErr == nil {
		if expected, err := planID(configHash, plan.Image, scenarios); err == nil && expected == plan.ID {
			result.NextAction = "approve"
			if h.capturePermission(s, plan, false).Approved {
				result.NextAction = "capture"
				if slices.ContainsFunc(r.Evidence, func(e Evidence) bool {
					return e.Kind == "web" && e.ID == "capture:"+e.Scenario &&
						slices.ContainsFunc(missing, func(req screenshotRequirement) bool { return req.Scenario == e.Scenario })
				}) {
					result.NextAction = "retry"
				}
			}
		}
	}
	return result
}

func (s store) reviewReadiness(r Review) CaptureReadiness {
	c, _, configHash, _ := configs(s.repo)
	return captureReadiness(s, r, c, configHash)
}

func waiveCapture(s store, scope, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 1000 {
		return errors.New("add a reason of up to 1,000 characters for continuing without screenshots")
	}
	_, err := s.update(func(r *Review) error {
		readiness := s.reviewReadiness(*r)
		if readiness.Status != "draft" || readiness.Scope != scope {
			return errors.New("the missing screenshots changed; refresh the page")
		}
		r.CaptureWaiver = &CaptureWaiver{Scope: scope, Reason: reason, Created: time.Now().UTC().Format(time.RFC3339)}
		return nil
	})
	return err
}
