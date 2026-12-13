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
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	webassets "vire"
)

//go:embed ui
var webAssets embed.FS

const reviewFontAsset = "atkinson-hyperlegible-next.woff2"
const reviewFontLicense = "atkinson-hyperlegible-next-OFL.txt"
const reviewSyntaxAsset = "syntax.js"
const reviewSyntaxLicense = "syntax-LICENSE.txt"
const flowStyleAsset = "flow.css"
const flowScriptAsset = "flow.js"
const reviewDOMAsset = "review-dom.js"

var errFindingsUndecided = errors.New("review each open risk and product decision before finishing")
var errRoundDrafts = errors.New("There are unsent code drafts. Review them before finishing.")
var errRoundChanged = errors.New("The review changed. Check the latest round before finishing.")
var errFilesUnviewed = errors.New("There are files left to view. Check the latest file progress before finishing.")

// Include the local server API version as well as the assets, so reopening a
// review replaces a previously running server with an incompatible API.
var pageAssets = []string{"index.html", "app.js", "briefing.js", "style.css", "code-review.js", "code-threads.js",
	flowStyleAsset, flowScriptAsset, reviewDOMAsset, reviewFontAsset, reviewFontLicense, reviewSyntaxAsset, reviewSyntaxLicense}

var pageVersion = func() string {
	data := []byte("review-hub-9")
	for _, name := range pageAssets {
		asset, _ := readPageAsset(name)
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
		case "code-threads":
			h.serveCodeThreads(w, r, s, path)
			return
		case "snapshot":
			var request struct {
				Adopt bool `json:"adopt"`
			}
			if r.ContentLength != 0 {
				if err := decode(r.Body, &request); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
			}
			review, err := s.read()
			if err != nil || !review.Working && !request.Adopt {
				http.Error(w, "This review has no saved working snapshot.", http.StatusConflict)
				return
			}
			config, _, _, err := configs(s.repo)
			if err == nil {
				_, err = refreshWorkingReview(r.Context(), s, config, "", request.Adopt)
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
		case "file-view", "folder-view", "item-source-view":
			var err error
			switch path {
			case "file-view":
				var request fileViewRequest
				if err := decode(r.Body, &request); err != nil || request.Path == "" ||
					!hexID(request.Fingerprint, 64) || request.Viewed == nil {
					http.Error(w, "Send a file, its comparison fingerprint, and a viewed state.", http.StatusBadRequest)
					return
				}
				err = setFileViewed(s, request)
			case "folder-view":
				var request folderViewRequest
				if err := decode(r.Body, &request); err != nil || request.Folder == "" ||
					request.Base == "" || request.Head == "" || request.Viewed == nil {
					http.Error(w, "Send a folder, its comparison revisions, and a viewed state.", http.StatusBadRequest)
					return
				}
				err = setFolderViewed(s, request)
			case "item-source-view":
				var request itemSourceViewRequest
				if err := decode(r.Body, &request); err != nil || request.Card == "" || request.Base == "" || request.Head == "" ||
					(request.Path == "") == (request.Folder == "") || request.Viewed == nil {
					http.Error(w, "Send the item, its comparison, and one file or folder.", http.StatusBadRequest)
					return
				}
				err = setItemSourceViewed(s, request)
			}
			if err != nil {
				if errors.Is(err, errFileComparisonChanged) || errors.Is(err, errFolderComparisonChanged) ||
					errors.Is(err, errItemSourceChanged) || errors.Is(err, errFileViewsNeedSnapshot) {
					http.Error(w, err.Error(), http.StatusConflict)
				} else if errors.Is(err, errInvalidViewedRanges) {
					http.Error(w, err.Error(), http.StatusBadRequest)
				} else {
					http.Error(w, "Vire could not save which files you viewed.", http.StatusInternalServerError)
				}
				return
			}
		case "item-reviewed":
			var request struct {
				Card     string `json:"card"`
				Revision int    `json:"revision"`
				Reviewed *bool  `json:"reviewed"`
			}
			if err := decode(r.Body, &request); err != nil || request.Card == "" || request.Revision < 1 || request.Reviewed == nil {
				http.Error(w, "Send the item, its revision and the reviewed state.", http.StatusBadRequest)
				return
			}
			if err := setItemReviewed(s, request.Card, request.Revision, *request.Reviewed); err != nil {
				if errors.Is(err, errReviewItemChanged) {
					http.Error(w, err.Error(), http.StatusConflict)
				} else {
					http.Error(w, "Vire could not save your progress.", http.StatusInternalServerError)
				}
				return
			}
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
		case "notes":
			var note itemNote
			if err := decode(r.Body, &note); err != nil {
				http.Error(w, "Send the note and its item version.", http.StatusBadRequest)
				return
			}
			if err := s.saveNote(note); err != nil {
				switch {
				case errors.Is(err, errNoteItemMissing):
					http.Error(w, err.Error(), http.StatusNotFound)
				case errors.Is(err, errNoteChanged):
					http.Error(w, err.Error(), http.StatusConflict)
				case errors.Is(err, errInvalidNote):
					http.Error(w, err.Error(), http.StatusBadRequest)
				default:
					http.Error(w, "Vire could not save this note.", http.StatusInternalServerError)
				}
				return
			}
		case "find-lines":
			var request struct {
				Card        string `json:"card"`
				Path        string `json:"path"`
				Fingerprint string `json:"fingerprint"`
				Revision    int    `json:"revision"`
			}
			if err := decode(r.Body, &request); err != nil {
				http.Error(w, "Send the item and its file comparison.", http.StatusBadRequest)
				return
			}
			if err := queueLineLookup(s, request.Card, request.Path, request.Fingerprint, request.Revision); err != nil {
				code := http.StatusInternalServerError
				if errors.Is(err, errLineLookupChanged) {
					code = http.StatusConflict
				}
				http.Error(w, err.Error(), code)
				return
			}
		case "capture-waiver":
			var waiver struct {
				Scope  string `json:"scope"`
				Reason string `json:"reason"`
			}
			if err := decode(r.Body, &waiver); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := waiveCapture(s, waiver.Scope, waiver.Reason); err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
		case "round":
			var request struct {
				Round         int  `json:"round"`
				AllowUnviewed bool `json:"allowUnviewed"`
				AllowDrafts   bool `json:"allowDrafts"`
			}
			if r.ContentLength != 0 {
				if err := decode(r.Body, &request); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
			}
			_, err := s.update(func(v *Review) error {
				if v.Round == 0 {
					return errors.New("review is gone")
				}
				if hasUndecidedFindings(*v) {
					return errFindingsUndecided
				}
				if request.Round != 0 && request.Round != v.Round {
					return errRoundChanged
				}
				if !request.AllowDrafts {
					code, err := s.readCodeThreads()
					if err != nil {
						return err
					}
					if len(code.Drafts) > 0 {
						return errRoundDrafts
					}
				}
				if request.Round != 0 && !request.AllowUnviewed {
					count, err := unviewedFiles(s, *v)
					if err != nil {
						return err
					}
					if count > 0 {
						return errFilesUnviewed
					}
				}
				v.ReviewedRound = v.Round
				return nil
			})
			if err != nil {
				status := http.StatusInternalServerError
				if errors.Is(err, errFindingsUndecided) || errors.Is(err, errRoundChanged) || errors.Is(err, errFilesUnviewed) || errors.Is(err, errRoundDrafts) {
					status = http.StatusConflict
				}
				http.Error(w, err.Error(), status)
				return
			}
		case "approve":
			var p struct {
				ID       string `json:"id"`
				Remember bool   `json:"remember,omitempty"`
			}
			if err := decode(r.Body, &p); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			if err := h.approvePlan(s, p.ID, p.Remember); err != nil {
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
	case "code-threads", "code-pr-diff":
		h.serveCodeThreads(w, r, s, path)
	case "notes":
		w.Header().Set("Cache-Control", "no-store")
		item := r.URL.Query().Get("item")
		if item == "" {
			http.Error(w, "Choose a review item.", http.StatusBadRequest)
			return
		}
		notes, err := s.notesForItem(item)
		if errors.Is(err, errNoteItemMissing) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Vire could not load notes for this item.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = encode(w, notes)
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
		review, err := s.read()
		if err != nil || review.Round == 0 {
			http.Error(w, "Review is gone", 404)
			return
		}
		c, _, configHash, _ := configs(s.repo)
		readiness := h.captureReadiness(s, review, c, configHash)
		review.Readiness = &readiness
		data, err := json.Marshal(review)
		if err != nil {
			http.Error(w, "Review is unavailable", http.StatusInternalServerError)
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
		_ = encode(w, h.capturePlanView(s, p))
	case "changes":
		serveSourceDiff(w, r, s)
	case "", "app.js", "briefing.js", "style.css", "code-review.js", "code-threads.js", flowStyleAsset, flowScriptAsset, reviewDOMAsset,
		reviewFontAsset, reviewFontLicense, reviewSyntaxAsset, reviewSyntaxLicense:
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

func readPageAsset(name string) ([]byte, error) {
	switch name {
	case flowStyleAsset, flowScriptAsset, reviewDOMAsset:
		return webassets.ReadSharedReviewAsset(name)
	default:
		return webAssets.ReadFile("ui/" + name)
	}
}

func servePageAsset(w http.ResponseWriter, r *http.Request, path string) {
	if path == "" {
		path = "index.html"
	}
	file, err := readPageAsset(path)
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

var errReviewItemChanged = errors.New("This item changed or is no longer available. Refresh the review.")

// Reading an informational item is independent of feedback and round completion.
func setItemReviewed(s store, id string, revision int, reviewed bool) error {
	_, err := s.update(func(r *Review) error {
		if !slices.ContainsFunc(r.Cards, func(c Card) bool {
			return c.ID == id && c.Revision == revision && activeCaptureCard(c) && !needsDecision(c)
		}) {
			return errReviewItemChanged
		}
		if reviewed {
			if r.ReviewedItems == nil {
				r.ReviewedItems = make(map[string]int)
			}
			r.ReviewedItems[id] = revision
		} else {
			delete(r.ReviewedItems, id)
		}
		r.StartedRound = r.Round
		return nil
	})
	return err
}

// The leading @ cannot collide with a recorded item ID.
const reviewQuestion = "@review"

func addFeedback(s store, f *Feedback) error {
	if !slices.Contains([]string{"approve", "question", "suggest", "accept-risk", "request-fix"}, f.Action) ||
		len(f.Text) > 8000 || (f.Action != "approve" && f.Action != "accept-risk" && strings.TrimSpace(f.Text) == "") {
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
		var card Card
		switch {
		case f.Card == reviewQuestion && f.Action == "question" && r.Round > 0 && f.Revision == r.Round && f.Image == "":
			card.Title = "Whole review"
		case index >= 0:
			card = r.Cards[index]
		default:
			return errors.New("the card changed; refresh the page")
		}
		if f.Action != "question" && (card.Kind == "finding") != findingDecision(f.Action) {
			return errors.New("that decision is unavailable for this card")
		}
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
		if f.Action == "question" || f.changeRequest() {
			commits := r.Commits
			f.Commits = &commits
		}
		r.Feedback = append(r.Feedback, *f)
		r.StartedRound = r.Round
		return nil
	})
	return err
}

func findingDecision(action string) bool {
	return action == "request-fix" || action == "accept-risk"
}

func needsDecision(card Card) bool {
	return card.Kind == "finding" || card.Kind == "decision"
}

func hasUndecidedFindings(r Review) bool {
	return slices.ContainsFunc(r.Cards, func(card Card) bool {
		return needsDecision(card) && activeCaptureCard(card) &&
			!slices.ContainsFunc(r.Feedback, func(f Feedback) bool {
				return f.Card == card.ID && f.Revision == card.Revision && f.Action != "question" && (card.Kind == "finding") == findingDecision(f.Action)
			})
	})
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
		label := map[string]string{
			"approve": "Approve", "question": "Question", "suggest": "Suggest change",
			"request-fix": "Request fix", "accept-risk": "Accept risk",
		}[f.Action]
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
		data, err := readPageAsset(name)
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
	readiness := s.reviewReadiness(r)
	r.Readiness = &readiness
	r.Feedback = []Feedback{}
	r.LineLookups = nil
	r.ReviewedItems = nil
	r.FileViews = nil
	r.FilePartViews = nil
	r.FinalPass = nil
	r.Independent = []Finding{}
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
