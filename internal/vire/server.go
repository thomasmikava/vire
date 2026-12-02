package vire

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

//go:embed ui
var webAssets embed.FS

func token() string {
	var data [18]byte
	if _, err := rand.Read(data[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data[:])
}

func openReview(ctx context.Context, s store, noOpen bool, out io.Writer) error {
	lock, err := s.lock("page")
	if err != nil {
		return err
	}
	defer lock.Close()
	address := readAddress(s)
	if !serverAlive(address) {
		program, err := os.Executable()
		if err != nil {
			return err
		}
		secret := token()
		cmd := exec.Command(program, "_serve", s.repo.root, s.branch, secret)
		configureProcess(cmd, true)
		log, err := os.OpenFile(filepath.Join(s.dir, "page.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		cmd.Stdout, cmd.Stderr = log, log
		err = cmd.Start()
		log.Close()
		if err != nil {
			return err
		}
		defer cmd.Process.Release()
		for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); {
			address = readAddress(s)
			if strings.HasSuffix(address, "/"+secret+"/") && serverAlive(address) {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(30 * time.Millisecond):
			}
		}
		if !strings.HasSuffix(address, "/"+secret+"/") || !serverAlive(address) {
			return errors.New("review page did not start; see page.log in the review folder")
		}
	}
	fmt.Fprintln(out, address)
	if noOpen {
		return nil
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

func readAddress(s store) string {
	data, _ := os.ReadFile(filepath.Join(s.dir, "page.address"))
	return strings.TrimSpace(string(data))
}

func serverAlive(address string) bool {
	if !strings.HasPrefix(address, "http://127.0.0.1:") {
		return false
	}
	c := http.Client{Timeout: 180 * time.Millisecond}
	resp, err := c.Get(address + "health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent
}

func stopReview(s store) error {
	address := readAddress(s)
	if !serverAlive(address) {
		return nil
	}
	req, err := http.NewRequest(http.MethodPost, address+"stop", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", strings.SplitN(address, "/", 4)[0]+"//"+strings.SplitN(address, "/", 4)[2])
	c := http.Client{Timeout: time.Second}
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

func serve(ctx context.Context, root, branch, secret string) error {
	s := newStore(repository{root: root}, branch)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	origin := "http://" + listener.Addr().String()
	prefix := "/" + secret + "/"
	addressFile := filepath.Join(s.dir, "page.address")
	if err := writeAtomic(addressFile, []byte(origin+prefix+"\n")); err != nil {
		listener.Close()
		return err
	}
	defer func() {
		if data, err := os.ReadFile(addressFile); err == nil && strings.TrimSpace(string(data)) == origin+prefix {
			os.Remove(addressFile)
		}
	}()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != listener.Addr().String() || !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		path := strings.TrimPrefix(r.URL.Path, prefix)
		if r.Method == http.MethodPost {
			if r.Header.Get("Origin") != origin || r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "Origin or content type rejected", http.StatusForbidden)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			switch path {
			case "feedback":
				var f Feedback
				if err := decode(r.Body, &f); err != nil {
					http.Error(w, err.Error(), 400)
					return
				}
				err := addFeedback(s, &f)
				if err != nil {
					http.Error(w, err.Error(), 400)
					return
				}
			case "round":
				_, err := s.update(func(v *Review) error { v.ReviewedRound = v.Round; return nil })
				if err != nil {
					http.Error(w, err.Error(), 500)
					return
				}
			case "approve":
				var p struct {
					ID string `json:"id"`
				}
				if err := decode(r.Body, &p); err != nil {
					http.Error(w, err.Error(), 400)
					return
				}
				if err := approvePlan(s, p.ID); err != nil {
					http.Error(w, err.Error(), 409)
					return
				}
			case "stop":
				defer cancel()
			default:
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method rejected", 405)
			return
		}
		switch path {
		case "health":
			w.WriteHeader(http.StatusNoContent)
		case "api":
			w.Header().Set("Cache-Control", "no-store")
			data, err := os.ReadFile(filepath.Join(s.dir, "review.json"))
			if err != nil {
				http.Error(w, "Review is gone", 404)
				return
			}
			etag := `"` + digest(data) + `"`
			w.Header().Set("ETag", etag)
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(304)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write(data)
		case "plan":
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/json")
			p, _ := readPlan(s)
			if p.ID != "" {
				p.Approved = approved(s, p.ID)
			}
			_ = encode(w, p)
		case "", "app.js", "style.css":
			if path == "" {
				path = "index.html"
			}
			file, err := webAssets.ReadFile("ui/" + path)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			http.ServeContent(w, r, path, time.Time{}, bytes.NewReader(file))
		default:
			if !strings.HasPrefix(path, "images/") || !safeRelative(path) || strings.Count(path, "/") != 1 || !imageName(strings.TrimPrefix(path, "images/")) {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
			http.ServeFile(w, r, filepath.Join(s.dir, filepath.FromSlash(path)))
		}
	})
	server := http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_ = server.Shutdown(shutdown)
	}()
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func imageName(name string) bool {
	hash, ok := strings.CutSuffix(name, ".png")
	_, err := hex.DecodeString(hash)
	return ok && len(hash) == 64 && err == nil
}

func addFeedback(s store, f *Feedback) error {
	if !slices.Contains([]string{"approve", "question", "suggest"}, f.Action) || len(f.Text) > 8000 || f.Action != "approve" && strings.TrimSpace(f.Text) == "" {
		return errors.New("choose an action and add a question or suggestion")
	}
	if f.Box != nil {
		b := f.Box
		if b.X < 0 || b.Y < 0 || b.Width <= 0 || b.Height <= 0 || b.X+b.Width > 1.000001 || b.Y+b.Height > 1.000001 || f.Image == "" {
			return errors.New("invalid image selection")
		}
	}
	_, err := s.update(func(r *Review) error {
		index := slices.IndexFunc(r.Cards, func(c Card) bool {
			return c.ID == f.Card && c.Revision == f.Revision && c.Change != "pending" && c.Change != "removed"
		})
		if index < 0 {
			return errors.New("the card changed; refresh the page")
		}
		card := r.Cards[index]
		if f.Image != "" {
			allowed := false
			for _, e := range r.Evidence {
				if !slices.Contains(card.Evidence, e.ID) && !slices.Contains(card.Scenarios, e.Scenario) {
					continue
				}
				for _, shot := range e.Shots {
					if f.Image == shot.Before || f.Image == shot.After {
						allowed = true
					}
				}
			}
			if !allowed {
				return errors.New("the selected screenshot is not attached to this card")
			}
		}
		f.ID, f.CardTitle, f.Created = token(), card.Title, time.Now().UTC().Format(time.RFC3339)
		r.Feedback = append(r.Feedback, *f)
		return nil
	})
	return err
}

func exportFeedback(s store, dest string, out io.Writer) error {
	r, err := s.read()
	if err != nil {
		return err
	}
	if r.Round == 0 {
		return errors.New("review does not exist")
	}
	if dest == "" {
		dest = filepath.Join(s.dir, "feedback")
		if err := os.MkdirAll(dest, 0700); err != nil {
			return err
		}
	} else if err := os.Mkdir(dest, 0700); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(dest, "feedback.md"), []byte(feedbackMarkdown(r))); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dest, "feedback.json"), map[string]any{"schemaVersion": 1, "branch": r.Branch, "commits": r.Commits, "feedback": r.Feedback}); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, dest)
	return err
}

func feedbackMarkdown(r Review) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Vire feedback — %s\n\nHead: %s\n\n", r.Branch, r.Commits.Head)
	if len(r.Feedback) == 0 {
		b.WriteString("No feedback yet.\n")
	}
	for _, f := range r.Feedback {
		label := map[string]string{"approve": "Approve", "question": "Question", "suggest": "Suggest change"}[f.Action]
		fmt.Fprintf(&b, "## %s — %s\n\nCard: `%s`, revision %d\n\n", label, f.CardTitle, f.Card, f.Revision)
		if f.Text != "" {
			for _, line := range strings.Split(f.Text, "\n") {
				fmt.Fprintf(&b, "> %s\n", line)
			}
			b.WriteByte('\n')
		}
		if f.Image != "" {
			fmt.Fprintf(&b, "Screenshot: `%s`\n\n", f.Image)
		}
		if f.Box != nil {
			fmt.Fprintf(&b, "Selected area (fraction of image): x %.3f, y %.3f, width %.3f, height %.3f\n\n", f.Box.X, f.Box.Y, f.Box.Width, f.Box.Height)
		}
	}
	return b.String()
}

func exportReview(s store, dest string, out io.Writer) error {
	if dest == "" {
		return errors.New("use --out with a new directory")
	}
	r, err := s.read()
	if err != nil {
		return err
	}
	if r.Round == 0 {
		return errors.New("review does not exist")
	}
	if err := os.Mkdir(dest, 0700); err != nil {
		return err
	}
	for _, name := range []string{"index.html", "app.js", "style.css"} {
		data, err := fs.ReadFile(webAssets, "ui/"+name)
		if err != nil {
			return err
		}
		if name == "index.html" {
			data = bytes.Replace(data, []byte("<script defer src=\"app.js\"></script>"), []byte("<script defer src=\"review-data.js\"></script>\n<script defer src=\"app.js\"></script>"), 1)
		}
		if err := writeAtomic(filepath.Join(dest, name), data); err != nil {
			return err
		}
	}
	r.Feedback = []Feedback{}
	r.Declared = nil
	r.AuthorBaseline = false
	r.Independent = []Finding{}
	r.IndependentMatches = nil
	r.IndependentHunks = []string{}
	r.Dismissals = []Dismissal{}
	r.Scenarios = []Scenario{}
	for _, e := range r.Evidence {
		for _, shot := range e.Shots {
			for _, image := range []string{shot.Before, shot.After, shot.Highlight} {
				if image == "" {
					continue
				}
				if !safeRelative(image) || !imageName(filepath.Base(image)) {
					return errors.New("invalid screenshot asset path")
				}
				data, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(image)))
				if err != nil {
					return err
				}
				if err := writeAtomic(filepath.Join(dest, filepath.FromSlash(image)), data); err != nil {
					return err
				}
			}
		}
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(dest, "review-data.js"), append(append([]byte("window.VIRE_REVIEW = "), data...), ';')); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, filepath.Join(dest, "index.html"))
	return err
}
