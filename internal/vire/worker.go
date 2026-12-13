package vire

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	pw "github.com/mxschmitt/playwright-go"
)

const frozenClock = "2025-01-15T12:00:00Z"

type worker struct {
	diagnostic                []byte
	job                       captureJob
	browser                   pw.Browser
	root, origin, port, clock string
	states                    map[string]loginSnapshot
}

type loginSnapshot struct{ data, state string }

func runWorker(ctx context.Context, in io.Reader, out io.Writer) error {
	dec := json.NewDecoder(in)
	enc := json.NewEncoder(out)
	var job captureJob
	if err := dec.Decode(&job); err != nil {
		return err
	}
	root, err := os.MkdirTemp("", "vire-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	w := worker{job: job, root: root, states: map[string]loginSnapshot{}, clock: job.Config.Clock}
	if w.clock == "" {
		w.clock = frozenClock
	}
	var report sideReport
	if hasCommand(job.Config.Checkout) {
		started := time.Now()
		dir, err := os.MkdirTemp(w.root, "checkout-")
		if err != nil {
			return err
		}
		var env []string
		path := filepath.Join(dir, "build")
		if job.Config.CacheBuild {
			if err := checkCacheConfig(job.Config, job.Local); err != nil {
				return err
			}
			if job.CacheHit {
				env = append(env, "VIRE_BUILD_INPUT="+buildInput)
			} else {
				env = append(env, "VIRE_BUILD_OUTPUT="+path)
			}
		}
		output, err := w.command(ctx, dir, job.Config.Checkout, env...)
		report.CheckoutMS = time.Since(started).Milliseconds()
		if err != nil {
			var failure attemptReport
			reportFailure(&failure, commandFailure("project checkout", output, err))
			report.CheckoutExit = failure.ExitCode
			report.Problem = "checkout: " + failure.Problem
			return enc.Encode(message{Report: &report})
		}
		if job.Config.CacheBuild && !job.CacheHit {
			if err := sendBuild(enc, path); err != nil {
				return err
			}
			_ = os.Remove(path)
		}
	}
	port := job.Config.Port
	if port == 0 {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return err
		}
		port = listener.Addr().(*net.TCPAddr).Port
		listener.Close()
	}
	w.port = portString(port)
	w.origin = "http://127.0.0.1:" + w.port
	var protocol sync.Mutex
	closeRelays, err := startRelays(job.Local.Services, dec, enc, &protocol)
	if err != nil {
		return err
	}
	defer closeRelays()
	for _, scenario := range job.Scenarios {
		if scenario.Kind != "web" && (scenario.Kind != "http" || scenario.Role == "") {
			continue
		}
		driver, err := pw.Run(&pw.RunOptions{Stdout: os.Stderr, Stderr: os.Stderr})
		if err != nil {
			return err
		}
		defer driver.Stop()
		w.browser, err = driver.Chromium.Launch()
		if err != nil {
			return err
		}
		defer w.browser.Close()
		break
	}
	var results []result
	for _, scenario := range job.Scenarios {
		if err := ctx.Err(); err != nil {
			return err
		}
		first, a := w.attempt(ctx, scenario, 1)
		second, b := w.attempt(ctx, scenario, 2)
		outcome := replayResult(first, second)
		if outcome.Flaky && first.Error == "" && second.Error == "" {
			b.Problem = outcome.Error
		}
		report.Attempts = append(report.Attempts, a, b)
		results = append(results, outcome)
	}
	protocol.Lock()
	defer protocol.Unlock()
	return enc.Encode(message{Results: results, Report: &report, Diagnostic: w.diagnostic})
}

func startRelays(services map[string]Service, dec *json.Decoder, enc *json.Encoder, protocol *sync.Mutex) (func(), error) {
	var servers []*http.Server
	closeAll := func() {
		for _, server := range servers {
			_ = server.Close()
		}
	}
	for name, service := range services {
		listener, err := net.Listen("tcp4", "127.0.0.1:"+portString(service.Port))
		if err != nil {
			closeAll()
			return closeAll, err
		}
		server := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 16 * time.Second,
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
				if err != nil {
					http.Error(w, "Request is too large", 413)
					return
				}
				protocol.Lock()
				defer protocol.Unlock()
				var response relayResponse
				request := relayRequest{name, r.Method, r.URL.RequestURI(), body, r.Header}
				if err := enc.Encode(message{Relay: &request}); err != nil {
					http.Error(w, "Relay is unavailable", 502)
					return
				}
				if err := dec.Decode(&response); err != nil {
					http.Error(w, "Relay is unavailable", 502)
					return
				}
				for key, values := range response.Header {
					for _, value := range values {
						w.Header().Add(key, value)
					}
				}
				w.WriteHeader(response.Status)
				w.Write(response.Body)
			})}
		servers = append(servers, server)
		go server.Serve(listener)
	}
	return closeAll, nil
}

func (w *worker) attempt(ctx context.Context, s Scenario, n int) (result, attemptReport) {
	started := time.Now()
	a := attemptReport{Scenario: s.ID, Attempt: n, Stage: s.Kind}
	value := result{ID: s.ID}
	current, stop := context.WithTimeout(ctx, 80*time.Second)
	defer stop()
	err := w.runScenario(current, s, &value)
	if err != nil {
		reportFailure(&a, err)
		value.Error = redactText(err.Error(), w.job.Config)
	}
	value.Text = redactText(value.Text, w.job.Config)
	a.Milliseconds = time.Since(started).Milliseconds()
	return value, a
}

func (w *worker) runScenario(ctx context.Context, s Scenario, value *result) (outErr error) {
	root, err := os.MkdirTemp(w.root, "scenario-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	data := filepath.Join(root, "data")
	if err := os.Mkdir(data, 0700); err != nil {
		return err
	}
	var login loginSnapshot
	if role, ok := w.job.Config.Roles[s.Role]; ok && s.Role != "" {
		login, err = w.login(ctx, s.Role, role)
		if err != nil {
			return err
		}
		err = copyData(login.data, data)
	} else {
		err = w.prepare(ctx, data)
	}
	if err != nil {
		return err
	}
	if s.Kind == "command" {
		cmd, err := w.newCommand(ctx, data, s.Command)
		if err != nil {
			return stageError("command", err)
		}
		output, err := runScenarioCommand(cmd)
		value.Text, value.Label = output, "Command output"
		return commandFailure("command", output, err)
	}
	if s.Kind == "file" && len(w.job.Config.Start.Args) == 0 && len(w.job.Config.Start.OS) == 0 {
		value.Text, value.Label, err = w.previewFile(s.File)
		return err
	}
	app, err := w.start(ctx, data)
	if err != nil {
		return stageError("startup", err)
	}
	defer func() { outErr = errors.Join(outErr, app.stop()) }()
	switch s.Kind {
	case "web":
		return w.web(ctx, data, s, login.state, value)
	case "http":
		return w.http(ctx, s, login.state, value)
	case "file":
		value.Text, value.Label, err = w.previewFile(s.File)
		return err
	default:
		return fmt.Errorf("unknown scenario kind %q", s.Kind)
	}
}

func (w *worker) prepare(ctx context.Context, data string) error {
	if w.job.Local.Database == "copy" {
		if err := copyData("/seed", data); err != nil {
			return err
		}
	}
	for i, prepare := range w.job.Config.Prepare {
		if output, err := w.command(ctx, data, prepare); err != nil {
			return commandFailure(fmt.Sprintf("prepare test data %d", i+1), output, err)
		}
	}
	return nil
}

func (w *worker) login(ctx context.Context, name string, role Role) (saved loginSnapshot, outErr error) {
	if cached, ok := w.states[name]; ok {
		return cached, nil
	}
	var snapshot loginSnapshot
	root, err := os.MkdirTemp(w.root, "role-")
	if err != nil {
		return snapshot, err
	}
	snapshot.data = filepath.Join(root, "data")
	if err := os.Mkdir(snapshot.data, 0700); err != nil {
		return snapshot, err
	}
	if err := w.prepare(ctx, snapshot.data); err != nil {
		return snapshot, err
	}
	if w.job.Local.Accounts[name] == "create" {
		if output, err := w.command(ctx, snapshot.data, role.Create); err != nil {
			return snapshot, commandFailure("create test account", output, err)
		}
	}
	if len(role.Login) > 0 {
		if w.browser == nil {
			return snapshot, errors.New("role login requires browser context")
		}
		app, err := w.start(ctx, snapshot.data)
		if err != nil {
			return snapshot, stageError("login startup", err)
		}
		defer func() {
			if err := app.stop(); err != nil {
				delete(w.states, name)
				outErr = errors.Join(outErr, err)
			}
		}()
		browserCtx, err := w.browser.NewContext()
		if err != nil {
			return snapshot, err
		}
		defer browserCtx.Close()
		page, err := browserCtx.NewPage()
		if err != nil {
			return snapshot, err
		}
		page.SetDefaultTimeout(7500)
		didTOTP := false
		for i, step := range role.Login {
			if step.Action == "shot" {
				return snapshot, errors.New("login steps cannot take screenshots")
			}
			if step.Action == "totp" {
				didTOTP = true
			}
			if err := w.step(page, step); err != nil {
				return snapshot, stageError(fmt.Sprintf("login step %d (%s)", i+1, step.Action), fmt.Errorf("log in as %s: %w", name, err))
			}
		}
		if role.Requires2FA && role.TwoFactor == "totp" && !didTOTP {
			return snapshot, errors.New("role needs a configured test-account totp step")
		}
		snapshot.state = filepath.Join(root, "session.json")
		if _, err := browserCtx.StorageState(pw.BrowserContextStorageStateOptions{Path: pw.String(snapshot.state), IndexedDB: pw.Bool(true)}); err != nil {
			return snapshot, err
		}
		if err := os.Chmod(snapshot.state, 0600); err != nil {
			return snapshot, err
		}
	}
	w.states[name] = snapshot
	return snapshot, nil
}

func (w *worker) previewFile(name string) (string, string, error) {
	label := "File preview"
	if !safeRelative(name) {
		return "", label, errors.New("invalid preview file path")
	}
	root, err := os.OpenRoot("/project")
	if err != nil {
		return "", label, err
	}
	defer root.Close()
	file, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return "", label, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", label, err
	}
	if !info.Mode().IsRegular() {
		return "", label, errors.New("preview requires a regular text file")
	}
	data, err := io.ReadAll(io.LimitReader(file, 32000))
	return string(data), label, err
}

func (w *worker) http(ctx context.Context, s Scenario, state string, value *result) error {
	address, err := w.route(s.Route)
	if err != nil {
		return err
	}
	method := strings.ToUpper(s.Method)
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(s.Body))
	if err != nil {
		return err
	}
	if len(s.Body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if state != "" {
		data, err := os.ReadFile(state)
		if err != nil {
			return err
		}
		var storage struct {
			Cookies []struct {
				Name   string `json:"name"`
				Value  string `json:"value"`
				Domain string `json:"domain"`
				Path   string `json:"path"`
			} `json:"cookies"`
		}
		if err := json.Unmarshal(data, &storage); err != nil {
			return err
		}
		for _, cookie := range storage.Cookies {
			if cookie.Domain == "127.0.0.1" && strings.HasPrefix(s.Route, cookie.Path) {
				req.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
			}
		}
	}
	response, err := localClient.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 32000))
	if err != nil {
		return err
	}
	value.Label = "Request and response"
	value.Text = method + " " + s.Route
	if len(s.Body) > 0 {
		value.Text += "\n" + string(s.Body)
	}
	value.Text += "\n\n" + response.Status + "\n" + string(body)
	return nil
}

func (w *worker) web(run context.Context, data string, s Scenario, state string, value *result) error {
	viewport := w.job.Config.Viewports[s.Viewport]
	if s.Viewport != "" && (viewport.Width == 0 || viewport.Height == 0) {
		return fmt.Errorf("unknown viewport %q", s.Viewport)
	}
	if viewport.Width == 0 {
		viewport = Viewport{1280, 800}
	}
	if viewport.Width < 240 || viewport.Height < 200 || viewport.Width > 3000 || viewport.Height > 3000 {
		return errors.New("invalid screenshot dimensions")
	}
	locale := s.Locale
	if locale != "" && len(w.job.Config.Locales) > 0 && !slices.Contains(w.job.Config.Locales, locale) {
		return fmt.Errorf("unknown locale %q", locale)
	}
	if locale == "" && len(w.job.Config.Locales) > 0 {
		locale = w.job.Config.Locales[0]
	}
	if locale == "" {
		locale = "en-US"
	}
	opts := pw.BrowserNewContextOptions{Viewport: &pw.Size{Width: viewport.Width, Height: viewport.Height}, Locale: pw.String(locale), TimezoneId: pw.String("UTC"), ReducedMotion: pw.ReducedMotionReduce}
	if state != "" {
		opts.StorageStatePath = pw.String(state)
	}
	ctx, err := w.browser.NewContext(opts)
	if err != nil {
		return err
	}
	defer ctx.Close()
	page, err := ctx.NewPage()
	if err != nil {
		return err
	}
	page.SetDefaultTimeout(7500)
	if err := page.Clock().SetFixedTime(w.clock); err != nil {
		return err
	}
	if err := w.step(page, Step{Action: "goto", Target: s.Route, ExpectedStatuses: s.ExpectedStatuses}); err != nil {
		return stageError("navigation", err)
	}
	for i, step := range s.Steps {
		var err error
		switch step.Action {
		case "shot":
			err = w.shot(page, step.Title, step.Target, value)
		case "fixture":
			err = w.runFixture(run, data, s, step)
		default:
			err = w.step(page, step)
		}
		if err != nil {
			if step.Action == "wait" && causeHint(err.Error()) == "timed out" {
				w.captureFailure(page)
			}
			return stageError(fmt.Sprintf("step %d (%s)", i+1, step.Action), err)
		}
	}
	if len(value.Shots) == 0 {
		return w.shot(page, s.Title, "", value)
	}
	return nil
}

// A synthetic event can change the app while the original page stays open.
// The command has no browser handle. Its output is never screenshot evidence.
func (w *worker) runFixture(ctx context.Context, data string, s Scenario, step Step) error {
	if s.Kind != "web" || !s.Writes || !isolatedCapture(w.job.Config, w.job.Local) {
		return errors.New("fixture steps require an isolated, write-enabled web scenario")
	}
	cmd, err := w.newCommand(ctx, data, Command{Args: step.Args})
	if err != nil {
		return err
	}
	output, err := runScenarioCommand(cmd)
	return commandFailure("fixture", output, err)
}

// One temporary, masked preview per side. Never attach it to the scenario,
// compare it for determinism, or publish it as evidence.
func (w *worker) captureFailure(page pw.Page) {
	if w.diagnostic != nil || !isolatedCapture(w.job.Config, w.job.Local) || w.localPagePath(page.URL()) == "" {
		return
	}
	preview := *w
	preview.job.Config.WebFonts = nil
	preview.job.Config.Masks = append([]string{"input", "textarea", "[contenteditable]"}, w.job.Config.Masks...)
	var r result
	if preview.shot(page, "", "", &r) == nil && len(r.Shots[0].PNG) <= 8<<20 {
		w.diagnostic = r.Shots[0].PNG
	}
}

func (w *worker) shot(page pw.Page, title, target string, value *result) error {
	if fonts := w.job.Config.WebFonts; len(fonts) > 0 {
		if err := requireWebFonts(page, fonts); err != nil {
			return err
		}
	}
	var masks []pw.Locator
	for _, selector := range append([]string{`input[type="password"]`, `[data-vire-mask]`}, w.job.Config.Masks...) {
		masks = append(masks, page.Locator(selector))
	}
	if target != "" {
		if err := page.Locator(target).ScrollIntoViewIfNeeded(); err != nil {
			return err
		}
	}
	png, err := page.Screenshot(pw.PageScreenshotOptions{
		Animations: pw.ScreenshotAnimationsDisabled, Mask: masks,
		MaskColor: pw.String("#b3bbb7"), Caret: pw.ScreenshotCaretHide, Timeout: pw.Float(10000),
	})
	if err != nil {
		return err
	}
	value.Shots = append(value.Shots, artifact{Title: title, Route: w.localPagePath(page.URL()), PNG: png})
	return nil
}

func (w *worker) localPagePath(address string) string {
	current, err := url.Parse(address)
	if err != nil || current.Scheme+"://"+current.Host != w.origin {
		return ""
	}
	if current.EscapedPath() == "" {
		return "/"
	}
	return redactText(current.EscapedPath(), w.job.Config)
}

func requireWebFonts(page pw.Page, fonts []string) error {
	// A browser can report that it can render a string even when it uses a
	// fallback. FontFaceSet.load must return a loaded web face for each entry.
	_, err := page.Evaluate(`async (fonts) => {
		await Promise.all(fonts.map(async (font) => {
			let timer;
			try {
				const faces = await Promise.race([
					document.fonts.load(font),
					new Promise((_, reject) => {
						timer = setTimeout(() => reject(new Error("load timed out")), 5000);
					}),
				]);
				if (!faces.length || faces.some(face => face.status !== "loaded")) {
					throw new Error("no matching web font loaded");
				}
			} catch (error) {
				throw new Error(font + ": " + error.message);
			} finally {
				clearTimeout(timer);
			}
		}));
	}`, fonts)
	if err != nil {
		return fmt.Errorf("required web font failed: %w", err)
	}
	return nil
}

func (w *worker) route(path string) (string, error) {
	parsed, err := url.ParseRequestURI(path)
	if err != nil || parsed.IsAbs() || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, "\\") {
		return "", errors.New("capture requires a local app route")
	}
	return w.origin + path, nil
}

func (w *worker) step(page pw.Page, step Step) error {
	locator := page.Locator(step.Target)
	if step.Optional && step.Action != "goto" {
		count, err := locator.Count()
		if err != nil || count == 0 {
			return err
		}
	}
	switch step.Action {
	case "goto":
		address, err := w.route(step.Target)
		if err != nil {
			return err
		}
		response, err := page.Goto(address, pw.PageGotoOptions{WaitUntil: pw.WaitUntilStateDomcontentloaded})
		if err != nil {
			return err
		}
		if response == nil {
			if len(step.ExpectedStatuses) != 0 {
				return fmt.Errorf("navigation produced no HTTP response, expected %v", step.ExpectedStatuses)
			}
			return nil
		}
		status := response.Status()
		if (len(step.ExpectedStatuses) == 0 && status < http.StatusBadRequest) || slices.Contains(step.ExpectedStatuses, status) {
			return nil
		}
		return fmt.Errorf("navigation returned unexpected HTTP %d for %s", status, w.localPagePath(address))
	case "click":
		return locator.Click()
	case "fill", "totp":
		value := step.Value
		if step.Env != "" {
			if !slices.Contains(w.job.Config.PassEnv, step.Env) {
				return fmt.Errorf("login env %q was not approved", step.Env)
			}
			value = os.Getenv(step.Env)
		}
		if step.Action == "totp" {
			var err error
			value, err = testCode(value)
			if err != nil {
				return err
			}
		}
		return locator.Fill(value)
	case "press":
		return locator.Press(step.Value)
	case "check":
		return locator.Check()
	case "select":
		_, err := locator.SelectOption(pw.SelectOptionValues{Values: pw.StringSlice(step.Value)})
		return err
	case "wait":
		return locator.First().WaitFor(pw.LocatorWaitForOptions{State: pw.WaitForSelectorStateVisible})
	case "scroll":
		return locator.First().ScrollIntoViewIfNeeded()
	default:
		return fmt.Errorf("unknown step %q", step.Action)
	}
}

func testCode(text string) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.TrimRight(strings.ToUpper(strings.ReplaceAll(text, " ", "")), "="))
	if err != nil || len(key) == 0 {
		return "", errors.New("provide a valid test-account TOTP secret")
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(time.Now().Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[offset:])&0x7fffffff)%1000000), nil
}

type runningApp struct {
	w    *worker
	cmd  *exec.Cmd
	data string
	done chan error
}

func (w *worker) start(ctx context.Context, data string) (*runningApp, error) {
	cmd, err := w.newCommand(ctx, data, w.job.Config.Start)
	if err != nil {
		return nil, err
	}
	log, err := os.CreateTemp(w.root, "app-*.log")
	if err != nil {
		return nil, err
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	app := &runningApp{w, cmd, data, make(chan error, 1)}
	go func() {
		defer close(app.done)
		app.done <- cmd.Wait()
	}()
	ready := w.job.Config.Ready
	if ready == "" {
		ready = "/"
	}
	address, err := w.route(ready)
	if err != nil {
		return nil, errors.Join(err, app.stop())
	}
	probe, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	for {
		select {
		case err := <-app.done:
			diagnostic, _ := os.ReadFile(log.Name())
			if err == nil {
				err = errors.New("exited without serving the app")
			}
			return nil, errors.Join(fmt.Errorf("app exited before readiness: %w %s", err, redactText(string(diagnostic), w.job.Config)), app.stop())
		case <-probe.Done():
			return nil, errors.Join(fmt.Errorf("app did not respond at %s: %w", ready, probe.Err()), app.stop())
		case <-time.After(90 * time.Millisecond):
			req, err := http.NewRequestWithContext(probe, http.MethodGet, address, nil)
			if err != nil {
				app.stop()
				return nil, err
			}
			resp, err := localClient.Do(req)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode < 500 {
					return app, nil
				}
			}
		}
	}
}

func (a *runningApp) stop() error {
	var stopErr error
	if len(a.w.job.Config.Stop.Args) > 0 || len(a.w.job.Config.Stop.OS) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		output, err := a.w.command(ctx, a.data, a.w.job.Config.Stop)
		stopErr = commandFailure("cleanup", output, err)
		cancel()
	}
	_ = stopProcess(a.cmd)
	select {
	case <-a.done:
	case <-time.After(300 * time.Millisecond):
		if stopErr == nil {
			stopErr = stageError("cleanup", errors.New("app did not stop in time"))
		}
	}
	return stopErr
}

func (w *worker) newCommand(ctx context.Context, data string, spec Command) (*exec.Cmd, error) {
	args := spec.Args
	if osArgs, ok := spec.OS[runtime.GOOS]; ok {
		args = osArgs
	}
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		return nil, errors.New("an executable and arguments are required")
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = "/project"
	cmd.Env = append(os.Environ(), "VIRE_DATA_DIR="+data, "VIRE_PORT="+w.port, "VIRE_CLOCK="+w.clock, "VIRE_COMMIT="+w.job.Commit, "VIRE_SOURCE_ARCHIVE=/revision.tar")
	configureProcess(cmd, false)
	cmd.Cancel = func() error { return stopProcess(cmd) }
	cmd.WaitDelay = time.Second
	return cmd, nil
}

func (w *worker) command(ctx context.Context, data string, spec Command, env ...string) (string, error) {
	cmd, err := w.newCommand(ctx, data, spec)
	if err != nil {
		return "", err
	}
	cmd.Env = append(cmd.Env, env...)
	return runLogged(cmd)
}

// A scenario can start its own local server. The command can exit while that
// server still holds the port needed for the next attempt in this worker.
// Leave checkout, setup and managed start/stop lifetimes alone.
func runScenarioCommand(cmd *exec.Cmd) (string, error) {
	output, err := runLogged(cmd)
	if cleanup := stopProcess(cmd); cleanup != nil && !errors.Is(cleanup, os.ErrProcessDone) {
		return output, errors.Join(err, stageError("cleanup", cleanup))
	}
	return output, err
}

func runLogged(cmd *exec.Cmd) (string, error) {
	var output limitedLog
	cmd.Stdout, cmd.Stderr = &output, &output
	err := cmd.Run()
	return output.String(), err
}

type limitedLog struct{ bytes.Buffer }

func (b *limitedLog) Write(value []byte) (int, error) {
	n := len(value)
	space := 32000 - b.Len()
	if space > 0 {
		_, _ = b.Buffer.Write(value[:min(space, n)])
	}
	return n, nil
}

var localClient = http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func copyData(source, dest string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if info.Mode().IsRegular() {
		return copyDataFile(source, filepath.Join(dest, filepath.Base(source)))
	}
	if !info.IsDir() {
		return errors.New("test database source must be a regular file or directory")
	}
	absoluteSource, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	absoluteDest, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(absoluteSource, absoluteDest)
	if err == nil && (rel == "." || filepath.IsLocal(rel)) {
		return errors.New("test data source contains the destination; use a separate test snapshot")
	}
	return filepath.WalkDir(source, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		next := filepath.Join(dest, rel)
		if d.IsDir() {
			return os.MkdirAll(next, 0700)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("test data contains a symlink or special file: %s", rel)
		}
		return copyDataFile(path, next)
	})
}
func copyDataFile(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	closeErr := target.Close()
	return errors.Join(err, closeErr)
}
