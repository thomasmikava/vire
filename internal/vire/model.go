package vire

import "encoding/json"

type Claim struct {
	Text     string   `json:"text"`
	Status   string   `json:"status"`
	Evidence []string `json:"evidence,omitempty"`
}

type Card struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	Key          string   `json:"key,omitempty"`
	Title        string   `json:"title"`
	Role         string   `json:"role,omitempty"`
	Surface      string   `json:"surface,omitempty"`
	Trigger      string   `json:"trigger,omitempty"`
	Before       string   `json:"before,omitempty"`
	After        string   `json:"after,omitempty"`
	Status       string   `json:"status"`
	Claims       []Claim  `json:"claims,omitempty"`
	Label        string   `json:"label,omitempty"`
	Case         string   `json:"case,omitempty"`
	Choice       string   `json:"choice,omitempty"`
	Alternatives []string `json:"alternatives,omitempty"`
	Reason       string   `json:"reason,omitempty"`
	State        string   `json:"state,omitempty"`
	Checked      bool     `json:"checked,omitempty"`
	Stored       string   `json:"stored,omitempty"`
	Migration    string   `json:"migration,omitempty"`
	Existing     string   `json:"existing,omitempty"`
	Deletion     string   `json:"deletion,omitempty"`
	Schema       string   `json:"schema,omitempty"`
	Sources      []string `json:"sources,omitempty"`
	Hunks        []string `json:"hunks,omitempty"`
	Scenarios    []string `json:"scenarios,omitempty"`
	Evidence     []string `json:"evidence,omitempty"`
	Priority     int      `json:"priority,omitempty"`
	Fingerprint  string   `json:"fingerprint,omitempty"`
	Revision     int      `json:"revision,omitempty"`
	Round        int      `json:"round,omitempty"`
	Change       string   `json:"change,omitempty"`
}

type Ticket struct {
	Title     string   `json:"title,omitempty"`
	Reference string   `json:"reference,omitempty"`
	Searched  []string `json:"searched,omitempty"`
	Found     bool     `json:"found"`
}

type Node struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Kind  string   `json:"kind"`
	Roles []string `json:"roles,omitempty"`
	Map   string   `json:"map,omitempty"`
	New   bool     `json:"new,omitempty"`
}

type Edge struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Trigger string `json:"trigger"`
}

type Flow struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

type Finding struct {
	Key     string   `json:"key"`
	Surface string   `json:"surface,omitempty"`
	Title   string   `json:"title"`
	Hunks   []string `json:"hunks"`
}

type Dismissal struct {
	Hunk   string `json:"hunk"`
	Reason string `json:"reason"`
}

type Step struct {
	Action   string `json:"action"`
	Target   string `json:"target,omitempty"`
	Value    string `json:"value,omitempty"`
	Title    string `json:"title,omitempty"`
	Env      string `json:"env,omitempty"`
	Optional bool   `json:"optional,omitempty"`
}

type Scenario struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Kind     string          `json:"kind"`
	Route    string          `json:"route,omitempty"`
	Role     string          `json:"role,omitempty"`
	Viewport string          `json:"viewport,omitempty"`
	Locale   string          `json:"locale,omitempty"`
	Writes   bool            `json:"writes,omitempty"`
	Steps    []Step          `json:"steps,omitempty"`
	Method   string          `json:"method,omitempty"`
	Body     json.RawMessage `json:"body,omitempty"`
	Command  Command         `json:"command,omitempty,omitzero"`
	File     string          `json:"file,omitempty"`
}

type Shot struct {
	Title         string `json:"title"`
	Before        string `json:"before,omitempty"`
	After         string `json:"after,omitempty"`
	Highlight     string `json:"highlight,omitempty"`
	ChangedPixels int    `json:"changedPixels"`
}

type CapturedText struct {
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type Evidence struct {
	ID       string        `json:"id"`
	Scenario string        `json:"scenario,omitempty"`
	Title    string        `json:"title"`
	Kind     string        `json:"kind"`
	Status   string        `json:"status"`
	Base     string        `json:"base,omitempty"`
	Head     string        `json:"head,omitempty"`
	Shots    []Shot        `json:"shots,omitempty"`
	Text     *CapturedText `json:"text,omitempty"`
	Flaky    bool          `json:"flaky,omitempty"`
	Sweep    bool          `json:"sweep,omitempty"`
	Problem  string        `json:"problem,omitempty"`
}

type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type Feedback struct {
	ID        string `json:"id"`
	Card      string `json:"card"`
	CardTitle string `json:"cardTitle"`
	Revision  int    `json:"revision"`
	Action    string `json:"action"`
	Text      string `json:"text,omitempty"`
	Image     string `json:"image,omitempty"`
	Box       *Rect  `json:"box,omitempty"`
	Created   string `json:"created"`
}

type Commits struct {
	Base      string `json:"base"`
	MergeBase string `json:"mergeBase"`
	Head      string `json:"head"`
	BaseRef   string `json:"baseRef"`
}

type Review struct {
	SchemaVersion      int               `json:"schemaVersion"`
	Branch             string            `json:"branch"`
	Commits            Commits           `json:"commits"`
	Round              int               `json:"round"`
	ReviewedRound      int               `json:"reviewedRound"`
	Ticket             Ticket            `json:"ticket"`
	Summary            string            `json:"summary"`
	SummaryStatus      string            `json:"summaryStatus"`
	Cards              []Card            `json:"cards"`
	Flows              []Flow            `json:"flows"`
	Scenarios          []Scenario        `json:"scenarios"`
	Evidence           []Evidence        `json:"evidence"`
	Feedback           []Feedback        `json:"feedback"`
	Independent        []Finding         `json:"independent"`
	Undeclared         []Finding         `json:"undeclared"`
	IndependentHunks   []string          `json:"independentHunks"`
	IndependentMatches map[string]string `json:"independentMatches,omitempty"`
	Declared           []Card            `json:"declared,omitempty"`
	AuthorBaseline     bool              `json:"authorBaseline,omitempty"`
	Dismissals         []Dismissal       `json:"dismissals"`
	TodoHunks          []string          `json:"todoHunks"`
	CaptureDirty       []string          `json:"captureDirty"`
	CaptureConfigID    string            `json:"captureConfigId,omitempty"`
	AllCapture         bool              `json:"allCapture"`
}

type Input struct {
	Removed            []string          `json:"removed,omitempty"`
	Summary            *string           `json:"summary,omitempty"`
	SummaryStatus      string            `json:"summaryStatus,omitempty"`
	Ticket             *Ticket           `json:"ticket,omitempty"`
	Cards              []Card            `json:"cards,omitempty"`
	Scenarios          []Scenario        `json:"scenarios,omitempty"`
	Independent        []Finding         `json:"independent,omitempty"`
	IndependentHunks   []string          `json:"independentHunks,omitempty"`
	IndependentMatches map[string]string `json:"independentMatches,omitempty"`
	Dismissals         []Dismissal       `json:"dismissals,omitempty"`
}

var stateNames = []string{"empty", "loading", "error", "no permission", "very long text", "many items", "narrow width", "other languages", "right-to-left"}
