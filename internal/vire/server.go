package vire

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

//go:embed ui
var webAssets embed.FS

const reviewFontAsset = "atkinson-hyperlegible-next.woff2"
const reviewFontLicense = "atkinson-hyperlegible-next-OFL.txt"
const reviewSyntaxAsset = "syntax.js"
const reviewSyntaxLicense = "syntax-LICENSE.txt"

// Include the local server API version as well as the assets, so reopening a
// review replaces a previously running server with an incompatible API.
var pageAssets = []string{"index.html", "app.js", "style.css", "code-review.js", reviewFontAsset, reviewFontLicense, reviewSyntaxAsset, reviewSyntaxLicense}

var pageVersion = func() string {
	data := []byte("review-hub-2")
	for _, name := range pageAssets {
		asset, _ := webAssets.ReadFile("ui/" + name)
		data = append(data, asset...)
	}
	return digest(data)
}()

func token() string {
	var data [18]byte
	if _, err := rand.Read(data[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data[:])
}

func (h reviewHub) serveReview(w http.ResponseWriter, r *http.Request, s store, path, origin string) {
	if r.Method == http.MethodPost {
		if !acceptPagePost(w, r, origin) {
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
			_, err := s.update(func(v *Review) error {
				if v.Round == 0 {
					return errors.New("review is gone")
				}
				v.ReviewedRound = v.Round
				return nil
			})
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
	case "agent":
		presence, err := h.reviewAgentPresence(s)
		if err != nil {
			http.Error(w, "The review inbox is unavailable", 500)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(presence)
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
	case "changes":
		serveSourceDiff(w, r, s)
	case "", "app.js", "style.css", "code-review.js", reviewFontAsset, reviewFontLicense, reviewSyntaxAsset, reviewSyntaxLicense:
		servePageAsset(w, r, path)
	default:
		if !strings.HasPrefix(path, "images/") || !safeRelative(path) || strings.Count(path, "/") != 1 || !imageName(strings.TrimPrefix(path, "images/")) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		http.ServeFile(w, r, filepath.Join(s.dir, filepath.FromSlash(path)))
	}
}

func acceptPagePost(w http.ResponseWriter, r *http.Request, origin string) bool {
	if r.Header.Get("Origin") != origin || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "Origin or content type rejected", http.StatusForbidden)
		return false
	}
	return true
}

func servePageAsset(w http.ResponseWriter, r *http.Request, path string) {
	if path == "" {
		path = "index.html"
	}
	file, err := webAssets.ReadFile("ui/" + path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if path == reviewFontAsset {
		w.Header().Set("Content-Type", "font/woff2")
	}
	http.ServeContent(w, r, path, time.Time{}, bytes.NewReader(file))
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
		f.Commits, f.Answer = nil, nil
		if f.Action == "question" {
			commits := r.Commits
			f.Commits = &commits
		}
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
		if f.Answer != nil {
			b.WriteString("**Agent reply**\n\n")
			for _, line := range strings.Split(f.Answer.Text, "\n") {
				fmt.Fprintf(&b, "> %s\n", line)
			}
			b.WriteByte('\n')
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
	for _, name := range pageAssets {
		if name == reviewFontAsset || name == reviewSyntaxAsset || name == reviewSyntaxLicense {
			continue
		}
		data, err := fs.ReadFile(webAssets, "ui/"+name)
		if err != nil {
			return err
		}
		switch name {
		case "index.html":
			data = bytes.Replace(data, []byte("<script defer src=\"app.js\"></script>"), []byte("<script defer src=\"review-data.js\"></script>\n<script defer src=\"app.js\"></script>"), 1)
		case "style.css":
			// An export can be opened as a local file, where browsers may block font requests.
			font, err := webAssets.ReadFile("ui/" + reviewFontAsset)
			if err != nil {
				return err
			}
			url := `url("` + reviewFontAsset + `")`
			inline := `url("data:font/woff2;base64,` + base64.StdEncoding.EncodeToString(font) + `")`
			data = bytes.ReplaceAll(data, []byte(url), []byte(inline))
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
