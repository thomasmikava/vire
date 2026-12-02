package vire

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const itemNoteLimit = 4000

var errNoteItemMissing = errors.New("This review item is unavailable.")
var errNoteChanged = errors.New("This note or item changed. Reopen notes to see the latest version.")
var errInvalidNote = errors.New("Choose an item and enter up to 4,000 characters.")

type itemNote struct {
	Item    string `json:"item"`
	Version string `json:"version"`
	Text    string `json:"text"`
	Updated string `json:"updated,omitempty"`
}

type itemNotes struct {
	Item    string     `json:"item"`
	Version string     `json:"version"`
	Notes   []itemNote `json:"notes"`
}

func noteVersion(r Review, item string) string {
	for _, card := range r.Cards {
		if card.ID == item {
			return strconv.Itoa(card.Revision)
		}
	}
	for _, evidence := range r.Evidence {
		if evidence.Sweep && "sweep:"+evidence.ID == item {
			return "capture:" + evidence.Base + ":" + evidence.Head
		}
	}
	return ""
}

func (s store) notesPath() string { return filepath.Join(s.dir, "item-notes.json") }

func (s store) readNotes() ([]itemNote, error) {
	var notes []itemNote
	file, err := os.Open(s.notesPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if err := decode(file, &notes); err != nil {
		return nil, err
	}
	return notes, nil
}

func (s store) notesForItem(item string) (itemNotes, error) {
	if item == "" {
		return itemNotes{}, errors.New("choose a review item with --item")
	}
	review, err := s.read()
	if err != nil {
		return itemNotes{}, err
	}
	notes, err := s.readNotes()
	if err != nil {
		return itemNotes{}, err
	}
	result := itemNotes{Item: item, Version: noteVersion(review, item), Notes: []itemNote{}}
	for i := len(notes) - 1; i >= 0; i-- {
		if notes[i].Item == item {
			result.Notes = append(result.Notes, notes[i])
		}
	}
	if result.Version == "" && len(result.Notes) == 0 {
		return itemNotes{}, errNoteItemMissing
	}
	return result, nil
}

func (s store) saveNote(note itemNote) error {
	note.Text = strings.TrimSpace(note.Text)
	if note.Item == "" || note.Version == "" || !utf8.ValidString(note.Text) || utf8.RuneCountInString(note.Text) > itemNoteLimit {
		return errInvalidNote
	}
	lock, err := s.lock("write")
	if err != nil {
		return err
	}
	defer lock.Close()
	review, err := s.read()
	if err != nil {
		return err
	}
	if review.Round == 0 {
		return errNoteItemMissing
	}
	notes, err := s.readNotes()
	if err != nil {
		return err
	}
	index := slices.IndexFunc(notes, func(old itemNote) bool { return old.Item == note.Item && old.Version == note.Version })
	if index < 0 {
		if note.Version != noteVersion(review, note.Item) || note.Updated != "" {
			return errNoteChanged
		}
		if note.Text == "" {
			return nil
		}
	} else {
		if notes[index].Updated != note.Updated {
			return errNoteChanged
		}
		if notes[index].Text == note.Text {
			return nil
		}
		notes = slices.Delete(notes, index, index+1)
	}
	if note.Text != "" {
		note.Updated = time.Now().UTC().Format(time.RFC3339Nano)
		notes = append(notes, note)
	}
	return writeJSON(s.notesPath(), nonNil(notes))
}
