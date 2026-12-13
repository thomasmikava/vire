package vire

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

const reviewHost = "127.0.0.1:41851"

type reviewHub struct{ dir string }

type reviewRegistration struct {
	Root     string `json:"root"`
	Checkout string `json:"checkout,omitempty"`
	Branch   string `json:"branch"`
	Draft    bool   `json:"draft,omitempty"`
}

type reviewLink struct {
	Branch      string    `json:"branch"`
	Path        string    `json:"path"`
	SavedAt     time.Time `json:"savedAt"`
	Round       int       `json:"round,omitempty"`
	RoundStatus string    `json:"roundStatus,omitempty"`
	Reviewing   bool      `json:"reviewing,omitempty"`
	CodeDrafts  int       `json:"codeDrafts,omitempty"`
	DraftStamp  string    `json:"draftStamp"`
}

type reviewDeletion struct {
	Drafts  map[string]string `json:"drafts"`
	Cleanup *cleanupRequest   `json:"cleanup,omitempty"`
}

var errReviewDeletionChanged = errors.New("The reviews, unsent drafts, or cleanup plan changed. Close this dialog and open Delete again.")
var errReviewDeliveryActive = errors.New("Wait for the PR action to finish before deleting this review.")

func codeDraftStamp(state codeThreads) string {
	data, _ := json.Marshal(state.Drafts)
	return digest(data)
}

type repositoryReviews struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Reviews   []reviewLink      `json:"reviews"`
	Worktrees []worktreeReviews `json:"worktrees"`
}

type worktreeReviews struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Primary bool         `json:"primary"`
	Reviews []reviewLink `json:"reviews"`
}

func localReviewHub() (reviewHub, error) {
	dir, err := accountConfigDir()
	if err != nil {
		return reviewHub{}, fmt.Errorf("locate Vire settings for the OS account: %w", err)
	}
	hub := reviewHub{dir: filepath.Join(dir, "vire")}
	if old, err := os.UserConfigDir(); err == nil && filepath.IsAbs(old) {
		legacy := filepath.Join(old, "vire")
		if !sameHubDirectory(hub.dir, legacy) {
			if err := hub.importLegacyHub(legacy); err != nil {
				return hub, fmt.Errorf("import saved Vire catalog: %w", err)
			}
		}
	}
	return hub, nil
}

func sameHubDirectory(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	first, errA := os.Stat(a)
	second, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(first, second)
}

func reviewRouteID(s store) string {
	route := filepath.Clean(s.repo.root) + "\x00" + s.branch
	if s.draftPath() {
		route += "\x00working"
	}
	return digest([]byte(route))
}

func (h reviewHub) registration(id string) string {
	return filepath.Join(h.dir, "reviews", id+".json")
}

func (h reviewHub) register(s store) (string, error) {
	if _, err := os.Stat(filepath.Join(s.dir, "review.json")); err != nil {
		return "", fmt.Errorf("open review: %w", err)
	}
	id := reviewRouteID(s)
	existing, _ := h.registeredReview(id)
	checkout := s.repo.checkout
	if existing.repo.checkout != "" {
		checkout = existing.repo.checkout
	} else if bound, ok := s.repo.reviewCheckout(s.branch, ""); ok {
		checkout = bound.checkout
	}
	s.repo.checkout = checkout
	location := make(reviewLocations).forStore(s)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	lock, err := h.lockWorktreeCleanup(ctx, location.id())
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if _, err := os.Stat(filepath.Join(s.dir, "review.json")); err != nil {
		return "", fmt.Errorf("open review: %w", err)
	}
	current := make(reviewLocations).forStore(s)
	if current != location {
		return "", errReviewDeletionChanged
	}
	if state, err := h.readCleanupState(location.id()); err == nil && state.RemovalStamp != "" {
		if _, err := os.Stat(location.checkout); errors.Is(err, os.ErrNotExist) {
			return "", errors.New("the review worktree was removed")
		}
	}
	err = writeJSON(h.registration(id), reviewRegistration{
		Root: s.repo.root, Checkout: checkout, Branch: s.branch, Draft: s.draftPath(),
	})
	return id, err
}

func (h reviewHub) unregister(s store) error {
	if err := h.disconnectAgent(s); err != nil {
		return err
	}
	err := os.Remove(h.registration(reviewRouteID(s)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (h reviewHub) cleanReview(ctx context.Context, s store) error {
	return h.cleanReviews(ctx, []store{s})
}

func (h reviewHub) cleanReviews(ctx context.Context, reviews []store) error {
	return h.cleanConfirmedReviews(ctx, reviews, nil)
}

func (h reviewHub) cleanConfirmedReviews(ctx context.Context, reviews []store, confirmed *reviewDeletion) error {
	targets := make(map[string]store)
	for _, s := range reviews {
		targets[s.dir] = s
	}
	dirs := make([]string, 0, len(targets))
	for dir := range targets {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	for _, dir := range dirs {
		s := targets[dir]
		if err := os.MkdirAll(filepath.Dir(s.dir), 0700); err != nil {
			return err
		}
		for _, lock := range []*flock.Flock{s.lockFile("capture"), s.lockFile("page"), s.lockFile("write"), s.lockFile("capture-plan")} {
			defer lock.Close()
			locked, err := lock.TryLockContext(ctx, 30*time.Millisecond)
			if err != nil {
				return err
			}
			if !locked {
				return context.DeadlineExceeded
			}
		}
	}
	if confirmed != nil && confirmed.Cleanup != nil {
		lock, err := h.lockWorktreeCleanup(ctx, confirmed.Cleanup.Worktree)
		if err != nil {
			return err
		}
		defer lock.Close()
	}
	saved := dirs[:0]
	for _, dir := range dirs {
		if confirmed != nil {
			info, err := os.Stat(filepath.Join(dir, "review.json"))
			if errors.Is(err, os.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
				continue
			}
			if err != nil {
				return err
			}
		}
		code, err := targets[dir].readCodeThreads()
		if err != nil {
			return err
		}
		if code.Job != nil && code.Job.Writing && time.Now().Before(code.Job.Expires) {
			return errReviewDeliveryActive
		}
		if confirmed != nil && confirmed.Drafts[reviewRouteID(targets[dir])] != codeDraftStamp(code) {
			return errReviewDeletionChanged
		}
		saved = append(saved, dir)
	}
	if confirmed != nil && len(saved) != 0 && len(confirmed.Drafts) != len(saved) {
		return errReviewDeletionChanged
	}
	dirs = saved
	var cleanup worktreeCleanupPlan
	if confirmed != nil && confirmed.Cleanup != nil {
		var err error
		cleanup, err = h.confirmWorktreeCleanup(ctx, *confirmed.Cleanup, dirs, confirmed.Drafts)
		if err != nil {
			return err
		}
	}
	for _, dir := range dirs {
		if err := targets[dir].recoverCaptureWorktrees(ctx, true); err != nil {
			return err
		}
	}
	for _, dir := range dirs {
		s := targets[dir]
		if err := stopLegacyReview(s); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if cleanup.location.checkout != "" {
		if err := h.runWorktreeCleanup(ctx, cleanup); err != nil {
			return err
		}
	}
	for _, dir := range dirs {
		s := targets[dir]
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
		if err := h.unregister(s); err != nil {
			return err
		}
	}
	if cleanup.location.checkout != "" {
		h.finishWorktreeCleanup(cleanup.location.id())
	}
	return nil
}

func (h reviewHub) registeredReview(id string) (store, error) {
	if !hexID(id, 64) {
		return store{}, errors.New("invalid review ID")
	}
	file, err := os.Open(h.registration(id))
	if err != nil {
		return store{}, err
	}
	defer file.Close()
	var entry reviewRegistration
	if err := decode(file, &entry); err != nil || !filepath.IsAbs(entry.Root) || entry.Branch == "" ||
		(entry.Checkout != "" && !filepath.IsAbs(entry.Checkout)) {
		return store{}, errors.New("invalid review registration")
	}
	s := newStore(repository{root: entry.Root, checkout: entry.Checkout}, entry.Branch)
	if entry.Draft {
		s = s.draftStore()
	}
	if id != reviewRouteID(s) {
		return store{}, errors.New("review registration does not match the ID")
	}
	return s, nil
}

func (h reviewHub) lookup(id string) (store, bool) {
	s, err := h.registeredReview(id)
	if err != nil {
		return store{}, false
	}
	stat, err := os.Stat(filepath.Join(s.dir, "review.json"))
	return s, err == nil && stat.Mode().IsRegular()
}

func (h reviewHub) registeredReviews() ([]store, error) {
	dir, err := os.ReadDir(filepath.Join(h.dir, "reviews"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var reviews []store
	for _, entry := range dir {
		id, jsonFile := strings.CutSuffix(entry.Name(), ".json")
		if !jsonFile || entry.IsDir() {
			continue
		}
		if s, err := h.registeredReview(id); err == nil {
			reviews = append(reviews, s)
		}
	}
	return reviews, nil
}

func (h reviewHub) catalog(prefix string) ([]repositoryReviews, error) {
	reviews, err := h.registeredReviews()
	if err != nil {
		return nil, err
	}
	settings, err := h.savedRepositorySettings()
	if err != nil {
		return nil, err
	}
	byRoot := make(map[string]map[string][]reviewLink)
	add := func(location reviewLocation, link *reviewLink) {
		if byRoot[location.root] == nil {
			byRoot[location.root] = make(map[string][]reviewLink)
		}
		worktrees := byRoot[location.root]
		if link != nil {
			worktrees[location.checkout] = append(worktrees[location.checkout], *link)
		} else if _, ok := worktrees[location.checkout]; !ok {
			worktrees[location.checkout] = nil
		}
	}
	locations := make(reviewLocations)
	for _, repo := range settings {
		s := store{repo: repository{root: repo.Root, checkout: repo.Root}}
		add(locations.forStore(s), nil)
	}
	now := time.Now()
	for _, s := range reviews {
		if stat, err := os.Stat(filepath.Join(s.dir, "review.json")); err == nil && stat.Mode().IsRegular() {
			id := reviewRouteID(s)
			label := s.branch
			if s.draftPath() {
				label += " · Working tree"
			}
			code, _ := s.readCodeThreads()
			entry := reviewLink{
				Branch: label, Path: prefix + reviewPath(id), SavedAt: stat.ModTime().UTC(),
				Reviewing: h.isReviewing(s, now), CodeDrafts: len(code.Drafts),
				DraftStamp: codeDraftStamp(code),
			}
			if review, err := s.read(); err == nil {
				entry.Round, entry.RoundStatus = review.Round, review.roundStatus()
			} else {
				entry.RoundStatus = "unavailable"
			}
			add(locations.forStore(s), &entry)
		}
	}
	roots := make([]string, 0, len(byRoot))
	nameCount := make(map[string]int)
	for root := range byRoot {
		roots = append(roots, root)
		nameCount[filepath.Base(root)]++
	}
	slices.SortFunc(roots, func(a, b string) int {
		if order := strings.Compare(filepath.Base(a), filepath.Base(b)); order != 0 {
			return order
		}
		return strings.Compare(a, b)
	})
	groups := make([]repositoryReviews, 0, len(roots))
	for _, root := range roots {
		name := filepath.Base(root)
		if nameCount[name] > 1 {
			name = filepath.ToSlash(filepath.Join(filepath.Base(filepath.Dir(root)), name))
		}
		group := repositoryReviews{ID: repositoryID(root), Name: name, Reviews: []reviewLink{}}
		paths := make([]string, 0, len(byRoot[root]))
		checkoutNames := make(map[string]int)
		for checkout := range byRoot[root] {
			paths = append(paths, checkout)
			checkoutNames[filepath.Base(checkout)]++
		}
		slices.Sort(paths)
		if index := slices.Index(paths, root); index > 0 {
			copy(paths[1:index+1], paths[:index])
			paths[0] = root
		}
		for _, checkout := range paths {
			reviews := byRoot[root][checkout]
			slices.SortFunc(reviews, func(a, b reviewLink) int { return strings.Compare(a.Branch, b.Branch) })
			label := filepath.Base(checkout)
			if checkoutNames[label] > 1 {
				label = filepath.ToSlash(filepath.Join(filepath.Base(filepath.Dir(checkout)), label))
			}
			location := reviewLocation{root: root, checkout: checkout}
			group.Worktrees = append(group.Worktrees, worktreeReviews{
				ID: location.id(), Name: label, Primary: checkout == root, Reviews: nonNil(reviews),
			})
			group.Reviews = append(group.Reviews, reviews...)
		}
		groups = append(groups, group)
	}
	return groups, nil
}

func (r Review) roundStatus() string {
	if r.Round == 0 {
		return ""
	}
	if r.ReviewedRound == r.Round {
		return "finished"
	}
	if r.StartedRound == r.Round {
		return "in-progress"
	}
	if r.StartedRound == 0 {
		// Earlier versions did not track rounds for file-view actions.
		if r.Round == 1 && (len(r.FileViews) > 0 || len(r.FilePartViews) > 0) {
			return "in-progress"
		}
		for _, card := range r.Cards {
			if card.Round == r.Round && card.Change != "pending" && card.Change != "removed" &&
				slices.ContainsFunc(r.Feedback, func(f Feedback) bool { return f.Card == card.ID && f.Revision == card.Revision }) {
				return "in-progress"
			}
		}
	}
	return "not-started"
}

func (s store) reviewActivityPath() string { return filepath.Join(s.dir, "review.in-progress") }

func (h reviewHub) isReviewing(s store, now time.Time) bool {
	if marker, err := os.Stat(s.reviewActivityPath()); err == nil && marker.Mode().IsRegular() &&
		now.Before(marker.ModTime().Add(reviewerPreparationTimeout)) {
		return true
	}
	connection, err := h.readConnection(s)
	if err != nil || connection.Reviewer == nil {
		return false
	}
	phase := connection.Reviewer.Phase
	return phase == "queued" || phase == "preparing"
}

func reviewPath(id string) string { return "review/" + id + "/" }

func hexID(value string, length int) bool {
	if len(value) != length {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func openReview(ctx context.Context, s store, noOpen bool, activity string, out io.Writer) error {
	lock, err := s.lock("page")
	if err != nil {
		return err
	}
	defer lock.Close()
	hub, err := localReviewHub()
	if err != nil {
		return err
	}
	id, err := hub.register(s)
	if err != nil {
		return err
	}
	if err := s.recoverIdleCaptureWorktrees(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "Vire screenshot cleanup:", err)
	}
	base, err := hub.ensureServing(ctx)
	if err != nil {
		return err
	}
	if err := stopLegacyReview(s); err != nil {
		return err
	}
	switch activity {
	case "reviewing":
		if err := writeAtomic(s.reviewActivityPath(), []byte("reviewing\n")); err != nil {
			return err
		}
	case "saved":
		if err := os.Remove(s.reviewActivityPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return openReviewURL(base+reviewPath(id), noOpen, out)
}

func openReviewURL(address string, noOpen bool, out io.Writer) error {
	if _, err := fmt.Fprintln(out, address); err != nil || noOpen {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", address)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	default:
		cmd = exec.Command("xdg-open", address)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open the URL above in your browser: %w", err)
	}
	go cmd.Wait()
	return nil
}

func (h reviewHub) readKey() (string, error) {
	data, err := os.ReadFile(filepath.Join(h.dir, "page.key"))
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(data))
	if !hexID(key, 36) {
		return "", errors.New("invalid local review server key")
	}
	return key, nil
}

func (h reviewHub) ensureServing(ctx context.Context) (string, error) {
	address := func(key string) string { return "http://" + reviewHost + "/" + key + "/" }
	if key, err := h.readKey(); err == nil && pageVersionAt(ctx, address(key)) == pageVersion {
		return address(key), nil
	}
	if err := os.MkdirAll(h.dir, 0700); err != nil {
		return "", err
	}

	// Only starting or replacing the shared process requires this lock.
	lock := flock.New(filepath.Join(h.dir, "page.lock"))
	locked, err := lock.TryLockContext(ctx, 30*time.Millisecond)
	if err != nil {
		return "", err
	}
	if !locked {
		return "", ctx.Err()
	}
	defer lock.Close()
	key, err := h.readKey()
	if errors.Is(err, os.ErrNotExist) {
		key = token()
		err = writeAtomic(filepath.Join(h.dir, "page.key"), []byte(key+"\n"))
	}
	if err != nil {
		return "", err
	}
	base := address(key)
	version := pageVersionAt(ctx, base)
	if version == pageVersion {
		return base, nil
	}
	if version != "" {
		if err := postPageStop(ctx, base); err != nil {
			return "", err
		}
	} else {
		// A legacy Vire instance may still own the port. Authenticate against
		// its saved key before asking it to hand the port over to this catalog.
		hubs, err := h.importedHubs()
		if err != nil {
			return "", err
		}
		for _, old := range hubs {
			key, err := old.readKey()
			if err != nil || pageVersionAt(ctx, address(key)) == "" {
				continue
			}
			if err := postPageStop(ctx, address(key)); err != nil {
				return "", err
			}
			break
		}
	}
	logPath := filepath.Join(h.dir, "page.log")
	if err := h.start(ctx, base, logPath); err != nil {
		return "", fmt.Errorf("start the local review server at %s (log: %s): %w", reviewHost, logPath, err)
	}
	return base, nil
}

func (h reviewHub) start(ctx context.Context, address, logPath string) error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(program, "_serve", h.dir)
	configureProcess(cmd, true)
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = log, log
	err = cmd.Start()
	log.Close()
	if err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tick := time.NewTicker(30 * time.Millisecond)
	defer tick.Stop()
	for {
		if pageVersionAt(startup, address) == pageVersion {
			return nil
		}
		select {
		case err := <-exited:
			return fmt.Errorf("server exited during startup: %v", err)
		case <-startup.Done():
			_ = cmd.Process.Kill()
			return startup.Err()
		case <-tick.C:
		}
	}
}

func pageVersionAt(ctx context.Context, address string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"health", nil)
	if err != nil {
		return ""
	}
	c := http.Client{Timeout: 250 * time.Millisecond, CheckRedirect: rejectPageRedirect}
	resp, err := c.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return ""
	}
	return resp.Header.Get("X-Vire-Page-Version")
}

func rejectPageRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func postPageStop(ctx context.Context, address string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address+"stop", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+req.URL.Host)
	c := http.Client{Timeout: time.Second, CheckRedirect: rejectPageRedirect}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return errors.New("review page could not be stopped")
	}
	return nil
}

func (h reviewHub) stopPage(ctx context.Context) error {
	key, err := h.readKey()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	address := "http://" + reviewHost + "/" + key + "/"
	if pageVersionAt(ctx, address) == "" {
		return nil
	}
	return postPageStop(ctx, address)
}

func stopLegacyReview(s store) error {
	path := filepath.Join(s.dir, "page.address")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	u, err := url.Parse(strings.TrimSpace(string(data)))
	if err == nil && u.Scheme == "http" && u.Hostname() == "127.0.0.1" && u.Port() != "" &&
		hexID(strings.Trim(u.Path, "/"), 36) && u.User == nil && u.RawQuery == "" && u.Fragment == "" && strings.HasSuffix(u.Path, "/") {
		if pageVersionAt(context.Background(), u.String()) != "" {
			if err := postPageStop(context.Background(), u.String()); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (h reviewHub) serve(ctx context.Context) error {
	key, err := h.readKey()
	if err != nil {
		return err
	}
	// A replaced server may still be releasing the socket after acknowledging stop.
	listenCtx, stopListening := context.WithTimeout(ctx, 2*time.Second)
	defer stopListening()
	var listener net.Listener
	for {
		listener, err = net.Listen("tcp4", reviewHost)
		if err == nil {
			break
		}
		select {
		case <-listenCtx.Done():
			return err
		case <-time.After(30 * time.Millisecond):
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	server := http.Server{Handler: h.handler(reviewHost, key, cancel), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second}
	wakesStopped := make(chan struct{})
	go func() {
		defer close(wakesStopped)
		h.watchAgentConnections(ctx)
	}()
	recoveryStopped := make(chan struct{})
	go func() {
		defer close(recoveryStopped)
		reviews, err := h.registeredReviews()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Vire screenshot cleanup:", err)
			return
		}
		for _, s := range reviews {
			if ctx.Err() != nil {
				return
			}
			if err := s.recoverIdleCaptureWorktrees(ctx); err != nil {
				fmt.Fprintln(os.Stderr, "Vire screenshot cleanup:", err)
			}
		}
	}()
	stopped := make(chan struct{})
	go func() {
		<-ctx.Done()
		shutdown, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_ = server.Shutdown(shutdown)
		close(stopped)
	}()
	err = server.Serve(listener)
	cancel()
	<-stopped
	<-wakesStopped
	<-recoveryStopped
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func publicPageAsset(path string) (string, bool) {
	if review, ok := strings.CutPrefix(path, "/review/"); ok {
		id, resource, slash := strings.Cut(review, "/")
		if !slash || !hexID(id, 64) {
			return "", false
		}
		path = "/" + resource
	}
	switch path {
	case "/", "/app.js", "/briefing.js", "/style.css", "/code-review.js", "/code-threads.js", "/" + flowStyleAsset, "/" + flowScriptAsset,
		"/" + reviewDOMAsset, "/" + reviewFontAsset, "/" + reviewSyntaxAsset:
		return path[1:], true
	default:
		return "", false
	}
}

func (h reviewHub) handler(host, key string, stop func()) http.Handler {
	origin := "http://" + host
	prefix := "/" + key + "/"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, allowed := strings.CutPrefix(r.URL.Path, prefix)
		// The page can recover the review key from browser storage.
		if !allowed && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			path, allowed = publicPageAsset(path)
		}
		if r.Host != host || !allowed {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		if resource, ok := strings.CutPrefix(path, "repository/"); ok {
			h.serveRepository(w, r, resource, origin)
			return
		}
		if resource, ok := strings.CutPrefix(path, "worktree/"); ok {
			h.serveWorktree(w, r, resource, origin)
			return
		}
		if review, ok := strings.CutPrefix(path, "review/"); ok {
			id, resource, slash := strings.Cut(review, "/")
			if slash && resource == "delete" && r.Method == http.MethodPost {
				h.serveReviewDeletion(w, r, id, origin)
				return
			}
			s, found := h.lookup(id)
			if !found || !slash {
				http.NotFound(w, r)
				return
			}
			h.serveReview(w, r, s, resource, origin)
			return
		}
		if r.Method == http.MethodPost && path == "stop" {
			if acceptPagePost(w, r, origin) {
				w.WriteHeader(http.StatusNoContent)
				stop()
			}
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method rejected", http.StatusMethodNotAllowed)
			return
		}
		switch path {
		case "health":
			w.Header().Set("X-Vire-Page-Version", pageVersion)
			w.WriteHeader(http.StatusNoContent)
		case "reviews":
			groups, err := h.catalog(prefix)
			if err != nil {
				http.Error(w, "The review list is unavailable", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(groups)
		case "", "app.js", "briefing.js", "style.css", "code-review.js", "code-threads.js", flowStyleAsset, flowScriptAsset, reviewDOMAsset,
			reviewFontAsset, reviewFontLicense, reviewSyntaxAsset, reviewSyntaxLicense:
			servePageAsset(w, r, path)
		default:
			http.NotFound(w, r)
		}
	})
}

func (h reviewHub) serveReviewDeletion(w http.ResponseWriter, r *http.Request, id, origin string) {
	if !acceptPagePost(w, r, origin) {
		return
	}
	s, err := h.registeredReview(id)
	if errors.Is(err, os.ErrNotExist) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		http.Error(w, "Vire could not find the saved review.", http.StatusBadRequest)
		return
	}
	h.serveReviewSetDeletion(w, r, []store{s})
}
