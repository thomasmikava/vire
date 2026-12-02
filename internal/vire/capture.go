package vire

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
)

const defaultCaptureImage = "vire-capture:dev"

type capturePlan struct {
	ID         string            `json:"id"`
	Details    map[string]string `json:"details"`
	Approved   bool              `json:"approved"`
	ConfigHash string            `json:"configHash"`
	Image      string            `json:"image"`
}

type captureJob struct {
	Config    Config      `json:"config"`
	Local     LocalConfig `json:"local"`
	Scenarios []Scenario  `json:"scenarios"`
	Commit    string      `json:"commit,omitempty"`
}

type artifact struct {
	Title string `json:"title"`
	PNG   []byte `json:"png"`
}

type result struct {
	ID    string     `json:"id"`
	Shots []artifact `json:"shots,omitempty"`
	Text  string     `json:"text,omitempty"`
	Label string     `json:"label,omitempty"`
	Flaky bool       `json:"flaky,omitempty"`
	Error string     `json:"error,omitempty"`
}

type message struct {
	Results []result      `json:"results,omitempty"`
	Relay   *relayRequest `json:"relay,omitempty"`
}

type relayRequest struct {
	Name   string      `json:"name"`
	Method string      `json:"method"`
	Path   string      `json:"path"`
	Body   []byte      `json:"body,omitempty"`
	Header http.Header `json:"header,omitempty"`
}

type relayResponse struct {
	Status int         `json:"status"`
	Body   []byte      `json:"body,omitempty"`
	Header http.Header `json:"header,omitempty"`
}

func captureCommand(ctx context.Context, s store, r Review, c Config, l LocalConfig, configHash, sub string, wait bool, in io.Reader, out io.Writer) error {
	scenarios, err := scenarioSet(r, c)
	if err != nil {
		return err
	}
	if len(scenarios) == 0 {
		_, err = fmt.Fprintln(out, "No capture scenarios were recorded.")
		return err
	}
	plan, err := buildPlan(ctx, c, l, configHash, scenarios)
	if err != nil {
		return err
	}
	plan.Approved = approved(s, plan.ID)
	if err := writeJSON(filepath.Join(s.dir, "capture-plan.json"), plan); err != nil {
		return err
	}
	switch sub {
	case "plan":
		return encode(out, plan)
	case "approve":
		terminal, ok := in.(*os.File)
		if !ok || !term.IsTerminal(int(terminal.Fd())) {
			return errors.New("approve the capture plan in the review page or in an interactive terminal")
		}
		if err := encode(out, plan); err != nil {
			return err
		}
		fmt.Fprint(out, "Type APPROVE to run this capture plan: ")
		var answer string
		if _, err := fmt.Fscanln(in, &answer); err != nil {
			return err
		}
		if answer != "APPROVE" {
			return errors.New("capture plan was not approved")
		}
		if err := approvePlan(s, plan.ID); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "Capture plan approved.")
		return err
	}
	if !plan.Approved && wait {
		fmt.Fprintln(out, "Waiting for approval in the live review page.")
		if err := waitForApproval(ctx, s, plan.ID); err != nil {
			return err
		}
		plan.Approved = true
	}
	if !plan.Approved {
		return errors.New("capture plan needs reviewer approval. Open vire review and choose Approve this plan, or use vire capture approve in a terminal")
	}
	lock, err := s.lock("capture")
	if err != nil {
		return err
	}
	defer lock.Close()
	locked, err := s.read()
	if err != nil {
		return err
	}
	_, _, currentConfig, err := configs(s.repo)
	if err != nil {
		return err
	}
	latest, err := scenarioSet(locked, c)
	if err != nil {
		return err
	}
	lockedPlan, err := planID(currentConfig, plan.Image, latest)
	if err != nil {
		return err
	}
	if locked.Commits != r.Commits || lockedPlan != plan.ID || !approved(s, plan.ID) {
		return errors.New("capture plan changed while waiting; publish a new plan")
	}
	r = locked
	seed := ""
	if l.Database == "copy" {
		source := l.CopyFrom
		if !filepath.IsAbs(source) {
			source = filepath.Join(s.repo.root, source)
		}
		seed, err = os.MkdirTemp(s.dir, "seed-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(seed)
		if err := copyData(source, seed); err != nil {
			return fmt.Errorf("copy test database: %w", err)
		}
	}
	captureConfigID := digest([]byte(configHash + "\x00" + plan.Image))
	r.AllCapture = r.AllCapture || r.CaptureConfigID != captureConfigID
	current := selectScenarios(r, scenarios, c)
	if len(current) == 0 {
		_, err = fmt.Fprintln(out, "Capture is up to date.")
		return err
	}
	results := make(chan sideResult, 2)
	captureCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	for _, side := range []struct{ name, commit string }{{"before", r.Commits.MergeBase}, {"after", r.Commits.Head}} {
		go func() {
			values, err := captureSide(captureCtx, s, side.commit, plan.Image, seed, captureJob{Config: c, Local: l, Scenarios: current, Commit: side.commit})
			results <- sideResult{side.name, values, err}
		}()
	}
	var before, after sideResult
	for range 2 {
		res := <-results
		if res.name == "before" {
			before = res
		} else {
			after = res
		}
	}
	var evidence []Evidence
	for _, scenario := range current {
		e, err := pairEvidence(s, r, scenario, before, after, c)
		if err != nil {
			return err
		}
		evidence = append(evidence, e)
	}
	_, err = s.update(func(saved *Review) error {
		if saved.Commits != r.Commits {
			return errors.New("review moved while capture was running; rerun capture")
		}
		latest, err := scenarioSet(*saved, c)
		if err != nil {
			return err
		}
		expect, err := planID(configHash, plan.Image, latest)
		if err != nil || expect != plan.ID {
			return errors.New("scenarios changed while capture was running; rerun capture")
		}
		for _, e := range evidence {
			saved.Evidence = slices.DeleteFunc(saved.Evidence, func(old Evidence) bool { return old.ID == e.ID })
			saved.Evidence = append(saved.Evidence, e)
			if e.Status == "verified" && !e.Flaky {
				saved.CaptureDirty = slices.DeleteFunc(saved.CaptureDirty, func(id string) bool { return id == e.Scenario })
			} else {
				saved.CaptureDirty = addUnique(saved.CaptureDirty, e.Scenario)
			}
		}
		for i := range saved.Cards {
			applyCaptured(saved, &saved.Cards[i])
		}
		saved.AllCapture = false
		saved.CaptureConfigID = captureConfigID
		return nil
	})
	if err != nil {
		return err
	}
	return encode(out, map[string]any{"captured": evidence, "review": s.dir})
}

func applyCaptured(r *Review, card *Card) {
	if card.Change == "removed" || card.Change == "pending" || len(card.Scenarios) == 0 {
		return
	}
	var ids []string
	for _, scenario := range card.Scenarios {
		id := "capture:" + scenario
		if !verified(r, []string{id}) {
			withhold(card)
			return
		}
		ids = append(ids, id)
	}
	card.Evidence = addUnique(card.Evidence, ids...)
	if card.Kind == "behavior" || card.Kind == "state" {
		card.Status = "verified"
	}
}

func scenarioSet(r Review, c Config) ([]Scenario, error) {
	byID := map[string]Scenario{}
	for _, s := range append(slices.Clone(c.Sweep), r.Scenarios...) {
		if err := validateScenario(s); err != nil {
			return nil, err
		}
		if _, ok := byID[s.ID]; ok {
			return nil, fmt.Errorf("duplicate scenario ID %q", s.ID)
		}
		byID[s.ID] = s
	}
	var result []Scenario
	for _, s := range byID {
		result = append(result, s)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func selectScenarios(r Review, scenarios []Scenario, c Config) []Scenario {
	var selected []Scenario
	for _, s := range scenarios {
		if r.AllCapture || slices.Contains(r.CaptureDirty, s.ID) {
			selected = append(selected, s)
			continue
		}
		old := slices.IndexFunc(r.Evidence, func(e Evidence) bool { return e.Scenario == s.ID })
		sweep := slices.ContainsFunc(c.Sweep, func(e Scenario) bool { return e.ID == s.ID })
		if old < 0 || (sweep && (r.Evidence[old].Head != r.Commits.Head || r.Evidence[old].Base != r.Commits.MergeBase)) {
			selected = append(selected, s)
		}
	}
	return selected
}

func planID(configHash, image string, scenarios []Scenario) (string, error) {
	data, err := json.Marshal(scenarios)
	if err != nil {
		return "", err
	}
	return digest(append([]byte(configHash+"\x00"+image+"\x00"), data...)), nil
}

func buildPlan(ctx context.Context, c Config, l LocalConfig, configHash string, scenarios []Scenario) (capturePlan, error) {
	p := capturePlan{ConfigHash: configHash, Details: map[string]string{}}
	if err := requireLocalDocker(ctx); err != nil {
		return p, err
	}
	image := c.Image
	if image == "" {
		image = defaultCaptureImage
	}
	if strings.HasPrefix(image, "-") {
		return p, errors.New("invalid capture image")
	}
	inspect := exec.CommandContext(ctx, "docker", "image", "inspect", "--format={{.Id}}", image)
	data, err := inspect.Output()
	if err != nil {
		return p, fmt.Errorf("capture image %q is unavailable locally. Build or install it before capture: %w", image, err)
	}
	p.Image = strings.TrimSpace(string(data))
	if !strings.HasPrefix(p.Image, "sha256:") {
		return p, errors.New("capture image has no local content ID")
	}
	if c.Port < 0 || c.Port > 65535 {
		return p, errors.New("invalid capture port")
	}
	for _, pattern := range c.Redact {
		if _, err := regexp.Compile(pattern); err != nil {
			return p, fmt.Errorf("invalid evidence redaction pattern: %w", err)
		}
	}
	if c.Clock != "" {
		if _, err := time.Parse(time.RFC3339, c.Clock); err != nil {
			return p, errors.New("clock must be RFC3339")
		}
	}
	if len(c.Locales) > 0 {
		for _, locale := range c.Locales {
			if locale == "" {
				return p, errors.New("locale must not be empty")
			}
		}
	}
	accounts := []string{}
	for name, role := range c.Roles {
		mode := l.Accounts[name]
		if mode == "" {
			mode = "existing"
		}
		if mode == "create" && len(role.Create.Args) == 0 && len(role.Create.OS) == 0 {
			return p, fmt.Errorf("role %q needs a configured account creation command", name)
		}
		if role.Requires2FA && role.TwoFactor != "test-switch" && role.TwoFactor != "totp" {
			return p, fmt.Errorf("role %q needs a reviewer-provided test-only 2FA switch or a test-account TOTP secret", name)
		}
		accounts = append(accounts, name+" ("+mode+")")
	}
	sort.Strings(accounts)
	if len(accounts) == 0 {
		accounts = []string{"No login required"}
	}
	ports := map[int]bool{}
	if c.Port != 0 {
		ports[c.Port] = true
	}
	services := []string{}
	for name, service := range l.Services {
		target, err := url.Parse(service.URL)
		if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil || target.RawQuery != "" || target.Fragment != "" || service.Port < 1024 || service.Port > 65535 || ports[service.Port] || !identifier.MatchString(name) {
			return p, fmt.Errorf("invalid external service %q: use a distinct local port and a fixed HTTPS test destination", name)
		}
		ports[service.Port] = true
		services = append(services, fmt.Sprintf("%s on local port %d → %s", name, service.Port, service.URL))
	}
	sort.Strings(services)
	if len(services) == 0 {
		services = []string{"None. Local catchers only."}
	}
	p.Details["Database"] = "Fresh, isolated test data per revision and scenario."
	if l.Database == "copy" {
		p.Details["Database"] = "Disposable snapshot from " + l.CopyFrom + ". Each scenario gets its own copy."
	}
	p.Details["Test accounts"] = strings.Join(accounts, ", ")
	p.Details["Outside services"] = strings.Join(services, ", ")
	if len(c.WebFonts) > 0 {
		p.Details["Required web fonts"] = strings.Join(c.WebFonts, ", ")
	}
	p.Details["Runner"] = image + " · " + p.Image
	p.Details["Checkout"] = "Two disposable Git worktrees. App commands run with project files and test data inside the sandbox."
	if hasCommand(c.Checkout) {
		p.Details["Checkout"] = "The project checkout command provisions each exact revision from its Git archive inside the sandbox."
	}
	if hasCommand(c.Start) {
		p.Details["Start app"] = commandDescription(c.Start)
	}
	if hasCommand(c.Stop) {
		p.Details["Stop app"] = commandDescription(c.Stop)
	}
	var writes []string
	var commands []string
	for _, scenario := range scenarios {
		if scenario.Kind == "web" || scenario.Kind == "http" {
			if len(c.Start.Args) == 0 && len(c.Start.OS) == 0 {
				return p, fmt.Errorf("scenario %q needs config start", scenario.ID)
			}
		}
		if scenario.Role != "" {
			if _, ok := c.Roles[scenario.Role]; !ok {
				return p, fmt.Errorf("scenario %q references unknown role %q", scenario.ID, scenario.Role)
			}
		}
		if scenario.Writes || scenario.Kind == "command" || (scenario.Method != "" && scenario.Method != http.MethodGet && scenario.Method != http.MethodHead) {
			writes = append(writes, scenario.Title)
		}
		if scenario.Kind == "command" {
			commands = append(commands, strings.Join(scenario.Command.Args, " "))
		}
	}
	if len(c.Prepare) > 0 {
		writes = append(writes, "Prepare and seed test data")
	}
	if len(writes) == 0 {
		writes = []string{"None declared"}
	}
	p.Details["Writes"] = strings.Join(writes, ", ")
	if len(commands) > 0 {
		p.Details["Scenario commands"] = strings.Join(commands, " · ")
	}
	if len(c.PassEnv) > 0 {
		p.Details["Environment variables"] = strings.Join(c.PassEnv, ", ")
	}
	p.ID, err = planID(configHash, p.Image, scenarios)
	return p, err
}

func requireLocalDocker(ctx context.Context) error {
	endpoint := os.Getenv("DOCKER_HOST")
	if endpoint == "" || os.Getenv("DOCKER_CONTEXT") != "" {
		out, err := exec.CommandContext(ctx, "docker", "context", "inspect", "--format={{.Endpoints.docker.Host}}").Output()
		if err != nil {
			return fmt.Errorf("read the local Docker context: %w", err)
		}
		endpoint = strings.TrimSpace(string(out))
	}
	if !strings.HasPrefix(endpoint, "unix://") && !strings.HasPrefix(endpoint, "npipe://") {
		return errors.New("capture requires a local Docker Engine socket")
	}
	return nil
}

func readPlan(s store) (capturePlan, error) {
	var plan capturePlan
	file, err := os.Open(filepath.Join(s.dir, "capture-plan.json"))
	if err != nil {
		return plan, err
	}
	defer file.Close()
	return plan, decode(file, &plan)
}

func approved(s store, id string) bool {
	data, _ := os.ReadFile(filepath.Join(s.dir, "capture.approved"))
	return strings.TrimSpace(string(data)) == id
}

func waitForApproval(ctx context.Context, s store, id string) error {
	ctx, stop := context.WithTimeout(ctx, 5*time.Minute)
	defer stop()
	ticks := time.NewTicker(400 * time.Millisecond)
	defer ticks.Stop()
	for !approved(s, id) {
		select {
		case <-ctx.Done():
			return fmt.Errorf("capture approval pending: %w", ctx.Err())
		case <-ticks.C:
		}
		plan, err := readPlan(s)
		if err != nil {
			return err
		}
		if plan.ID != id {
			return errors.New("capture plan changed while waiting")
		}
	}
	return nil
}

func approvePlan(s store, id string) error {
	plan, err := readPlan(s)
	if err != nil {
		return err
	}
	_, _, hash, err := configs(s.repo)
	if err != nil {
		return err
	}
	if id != plan.ID || hash != plan.ConfigHash {
		return errors.New("the capture plan changed; regenerate it")
	}
	return writeAtomic(filepath.Join(s.dir, "capture.approved"), []byte(id+"\n"))
}

type sideResult struct {
	name    string
	results []result
	err     error
}

func captureSide(ctx context.Context, s store, commit, imageID, seed string, job captureJob) ([]result, error) {
	root := filepath.Join(s.dir, "w")
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	name := token()[:12]
	checkout := filepath.Join(root, name)
	args := []string{"run", "--rm", "--pull", "never", "--name", "vire-" + name, "--init", "--network", "none", "--ipc", "private",
		"--security-opt", "no-new-privileges", "--cap-drop", "ALL", "--shm-size", "256m",
		"--workdir", "/project", "-i", "--entrypoint", "/usr/local/bin/vire"}
	if strings.Contains(checkout, ",") || strings.Contains(seed, ",") {
		return nil, errors.New("capture workspace paths cannot contain commas")
	}
	if hasCommand(job.Config.Checkout) {
		archive := checkout + ".tar"
		if err := archiveRevision(ctx, s.repo, commit, archive); err != nil {
			return nil, err
		}
		defer os.Remove(archive)
		args = append(args, "--mount", "type=bind,src="+archive+",dst=/revision.tar,readonly")
	} else {
		if _, err := s.repo.git("-c", "core.hooksPath="+os.DevNull, "worktree", "add", "--detach", "--", checkout, commit); err != nil {
			return nil, err
		}
		defer s.repo.git("worktree", "remove", "--force", "--", checkout)
		args = append(args, "--mount", "type=bind,src="+checkout+",dst=/project")
	}
	container := "vire-" + name
	if seed != "" {
		args = append(args, "--mount", "type=bind,src="+seed+",dst=/seed,readonly")
	}
	for _, name := range job.Config.PassEnv {
		if !envName.MatchString(name) || strings.HasPrefix(name, "VIRE_") || strings.HasPrefix(name, "PLAYWRIGHT_") || name == "PATH" || name == "HOME" {
			return nil, fmt.Errorf("invalid capture environment name %q", name)
		}
		if _, ok := os.LookupEnv(name); !ok {
			return nil, fmt.Errorf("required test environment variable %s is missing", name)
		}
		args = append(args, "--env", name)
	}
	args = append(args, imageID, "_worker")
	cmd := exec.CommandContext(ctx, "docker", args...)
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var diagnostics limitedLog
	cmd.Stderr = &diagnostics
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer removeContainer(container)
	dec := json.NewDecoder(output)
	enc := json.NewEncoder(input)
	if err := enc.Encode(job); err != nil {
		input.Close()
		cmd.Wait()
		return nil, err
	}
	var message message
	for {
		message.Results = nil
		message.Relay = nil
		if err = dec.Decode(&message); err != nil || message.Relay == nil {
			break
		}
		if err = enc.Encode(forwardService(ctx, job.Local.Services, *message.Relay)); err != nil {
			break
		}
	}
	input.Close()
	if err != nil {
		removeContainer(container)
	}
	waitErr := cmd.Wait()
	if err != nil || waitErr != nil {
		return nil, fmt.Errorf("capture runner failed: %v %v %s", err, waitErr, redactText(diagnostics.String(), job.Config))
	}
	return message.Results, nil
}

func archiveRevision(ctx context.Context, r repository, commit, path string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "git", "archive", "--format=tar", commit)
	cmd.Dir = r.root
	cmd.Stdout = file
	err = errors.Join(cmd.Run(), file.Close())
	if err != nil {
		os.Remove(path)
		return fmt.Errorf("archive capture revision: %w", err)
	}
	return nil
}

func hasCommand(c Command) bool { return len(c.Args) > 0 || len(c.OS) > 0 }
func commandDescription(c Command) string {
	if args, ok := c.OS["linux"]; ok {
		return strings.Join(args, " ")
	}
	return strings.Join(c.Args, " ")
}

func removeContainer(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "docker", "rm", "--force", name).Run()
}

var envName = regexp.MustCompile(`^[A-Z_][A-Z_0-9]*$`)

func forwardService(ctx context.Context, services map[string]Service, r relayRequest) relayResponse {
	service, ok := services[r.Name]
	base, err := url.Parse(service.URL)
	if !ok || err != nil || len(r.Body) > 1<<20 || !strings.HasPrefix(r.Path, "/") || strings.HasPrefix(r.Path, "//") {
		return relayResponse{Status: 403, Body: []byte("Service request rejected")}
	}
	part, err := url.ParseRequestURI(r.Path)
	if err != nil || part.Host != "" {
		return relayResponse{Status: 403, Body: []byte("Service path rejected")}
	}
	base.Path = strings.TrimSuffix(base.Path, "/") + part.Path
	base.RawQuery = part.RawQuery
	target := base.String()
	req, err := http.NewRequestWithContext(ctx, r.Method, target, bytes.NewReader(r.Body))
	if err != nil {
		return relayResponse{Status: 400, Body: []byte("Invalid service request")}
	}
	for _, key := range []string{"Content-Type", "Accept", "Authorization", "Idempotency-Key"} {
		if value := r.Header.Get(key); value != "" {
			req.Header.Set(key, value)
		}
	}
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return relayResponse{Status: 502, Body: []byte("Approved service unavailable")}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return relayResponse{Status: 502, Body: []byte("Failed to read approved service response")}
	}
	headers := http.Header{}
	if value := response.Header.Get("Content-Type"); value != "" {
		headers.Set("Content-Type", value)
	}
	return relayResponse{Status: response.StatusCode, Body: data, Header: headers}
}

func pairEvidence(s store, r Review, scenario Scenario, before, after sideResult, c Config) (Evidence, error) {
	e := Evidence{ID: "capture:" + scenario.ID, Scenario: scenario.ID, Title: scenario.Title, Kind: scenario.Kind,
		Status: "unverified", Base: r.Commits.MergeBase, Head: r.Commits.Head,
		Sweep: slices.ContainsFunc(c.Sweep, func(s Scenario) bool { return s.ID == scenario.ID })}
	b := findResult(before, scenario.ID)
	a := findResult(after, scenario.ID)
	e.Flaky = b.Flaky || a.Flaky
	if b.Error != "" {
		e.Problem = "Before: " + b.Error
	}
	if a.Error != "" {
		e.Problem = strings.TrimSpace(e.Problem + " After: " + a.Error)
	}
	if b.Error == "" && a.Error == "" && !e.Flaky {
		e.Status = "verified"
	}
	if e.Flaky && e.Problem == "" {
		e.Problem = "Results differed when the same revision was replayed."
	}
	for i := 0; i < max(len(b.Shots), len(a.Shots)); i++ {
		var bs, as artifact
		if i < len(b.Shots) {
			bs = b.Shots[i]
		}
		if i < len(a.Shots) {
			as = a.Shots[i]
		}
		title := as.Title
		if title == "" {
			title = bs.Title
		}
		shot := Shot{Title: title}
		var err error
		if shot.Before, err = storePNG(s, bs.PNG); err != nil {
			return e, err
		}
		if shot.After, err = storePNG(s, as.PNG); err != nil {
			return e, err
		}
		if len(bs.PNG) > 0 && len(as.PNG) > 0 {
			difference, n, err := pixelDiff(bs.PNG, as.PNG)
			if err != nil {
				return e, err
			}
			shot.ChangedPixels = n
			if shot.Highlight, err = storePNG(s, difference); err != nil {
				return e, err
			}
		}
		e.Shots = append(e.Shots, shot)
	}
	if b.Label != "" || a.Label != "" {
		label := a.Label
		if label == "" {
			label = b.Label
		}
		e.Text = &CapturedText{label, b.Text, a.Text}
	}
	return e, nil
}

func findResult(side sideResult, id string) result {
	if side.err != nil {
		return result{Error: side.err.Error()}
	}
	for _, r := range side.results {
		if r.ID == id {
			return r
		}
	}
	return result{Error: "The runner did not return this scenario."}
}

func storePNG(s store, data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	path := "images/" + digest(data) + ".png"
	full := filepath.Join(s.dir, filepath.FromSlash(path))
	if _, err := os.Stat(full); err == nil {
		return path, nil
	}
	return path, writeAtomic(full, data)
}

func pixelDiff(before, after []byte) ([]byte, int, error) {
	b, err := png.Decode(bytes.NewReader(before))
	if err != nil {
		return nil, 0, err
	}
	a, err := png.Decode(bytes.NewReader(after))
	if err != nil {
		return nil, 0, err
	}
	rect := a.Bounds().Union(b.Bounds())
	diff := image.NewNRGBA(rect)
	changed := 0
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			after := color.NRGBAModel.Convert(a.At(x, y)).(color.NRGBA)
			before := color.NRGBAModel.Convert(b.At(x, y)).(color.NRGBA)
			if after != before {
				changed++
				diff.SetNRGBA(x, y, color.NRGBA{255, 51, 111, 255})
			} else {
				diff.SetNRGBA(x, y, color.NRGBA{uint8(176 + int(after.R)*79/255), uint8(176 + int(after.G)*79/255), uint8(176 + int(after.B)*79/255), 255})
			}
		}
	}
	var output bytes.Buffer
	err = png.Encode(&output, diff)
	return output.Bytes(), changed, err
}

func redactText(input string, c Config) string {
	for _, name := range c.PassEnv {
		if value := os.Getenv(name); value != "" {
			input = strings.ReplaceAll(input, value, "[masked]")
		}
	}
	for _, pattern := range c.Redact {
		if regex, err := regexp.Compile(pattern); err == nil {
			input = regex.ReplaceAllString(input, "[masked]")
		}
	}
	const limit = 16000
	if len(input) > limit {
		input = input[:limit] + "\n[Preview truncated]"
	}
	return input
}

func portString(port int) string { return strconv.Itoa(port) }
