package vire

import "encoding/json"

type Claim struct {
	Effect   string   `json:"effect,omitempty"`
	Answers  string   `json:"answers,omitempty"`
	Text     string   `json:"text"`
	Status   string   `json:"status"`
	Evidence []string `json:"evidence,omitempty"`
	Example  bool     `json:"example,omitempty"`
}

type Card struct {
	Explanation  string       `json:"explanation,omitempty"`
	Impact       string       `json:"impact,omitempty"`
	Watch        string       `json:"watch,omitempty"`
	Example      *ReviewTable `json:"example,omitempty"`
	Prompt       string       `json:"prompt,omitempty"`
	ID           string       `json:"id"`
	Kind         string       `json:"kind"`
	Key          string       `json:"key,omitempty"`
	Title        string       `json:"title"`
	Role         string       `json:"role,omitempty"`
	Surface      string       `json:"surface,omitempty"`
	Trigger      string       `json:"trigger,omitempty"`
	Before       string       `json:"before,omitempty"`
	After        string       `json:"after,omitempty"`
	Scenario     string       `json:"scenario,omitempty"`
	Expected     string       `json:"expected,omitempty"`
	Failure      string       `json:"failure,omitempty"`
	Status       string       `json:"status"`
	Claims       []Claim      `json:"claims,omitempty"`
	Label        string       `json:"label,omitempty"`
	Case         string       `json:"case,omitempty"`
	Choice       string       `json:"choice,omitempty"`
	Alternatives []string     `json:"alternatives,omitempty"`
	Reason       string       `json:"reason,omitempty"`
	State        string       `json:"state,omitempty"`
	Checked      bool         `json:"checked,omitempty"`
	Stored       string       `json:"stored,omitempty"`
	Migration    string       `json:"migration,omitempty"`
	Existing     string       `json:"existing,omitempty"`
	Deletion     string       `json:"deletion,omitempty"`
	Schema       string       `json:"schema,omitempty"`
	Sources      []string     `json:"sources,omitempty"`
	Hunks        []string     `json:"hunks,omitempty"`
	Scenarios    []string     `json:"scenarios,omitempty"`
	Evidence     []string     `json:"evidence,omitempty"`
	Priority     int          `json:"priority,omitempty"`
	Fingerprint  string       `json:"fingerprint,omitempty"`
	Revision     int          `json:"revision,omitempty"`
	Round        int          `json:"round,omitempty"`
	Change       string       `json:"change,omitempty"`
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

type JourneyStep struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Note    string   `json:"note,omitempty"`
	Shots   []string `json:"shots,omitempty"`
	Cards   []string `json:"cards,omitempty"`
	New     bool     `json:"new,omitempty"`
	Journey string   `json:"journey,omitempty"`
}

type Move struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
	Main  bool   `json:"main,omitempty"`
}

type Effect struct {
	Step  string `json:"step"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Card  string `json:"card,omitempty"`
}

// Journey is the behavior flow an agent records for the Summary screen:
// states a user moves through, with the happy path marked as main moves.
type Journey struct {
	ID      string        `json:"id"`
	Title   string        `json:"title"`
	Role    string        `json:"role,omitempty"`
	Steps   []JourneyStep `json:"steps"`
	Moves   []Move        `json:"moves"`
	Effects []Effect      `json:"effects,omitempty"`
}

type Finding struct {
	Card      string   `json:"card,omitempty"`
	Check     string   `json:"check,omitempty"`
	Screen    bool     `json:"screen,omitempty"`
	Concern   string   `json:"concern,omitempty"`
	Dismissed string   `json:"dismissed,omitempty"`
	Key       string   `json:"key"`
	Surface   string   `json:"surface,omitempty"`
	Title     string   `json:"title"`
	Hunks     []string `json:"hunks"`
}

type Dismissal struct {
	Hunk   string `json:"hunk"`
	Reason string `json:"reason"`
}

type Step struct {
	Action           string   `json:"action"`
	Args             []string `json:"args,omitempty"`
	Target           string   `json:"target,omitempty"`
	Value            string   `json:"value,omitempty"`
	Title            string   `json:"title,omitempty"`
	Env              string   `json:"env,omitempty"`
	Optional         bool     `json:"optional,omitempty"`
	ExpectedStatuses []int    `json:"expectedStatuses,omitempty"`
}

type Scenario struct {
	ID                string          `json:"id"`
	Title             string          `json:"title"`
	Kind              string          `json:"kind"`
	Route             string          `json:"route,omitempty"`
	ExpectedStatuses  []int           `json:"expectedStatuses,omitempty"`
	Role              string          `json:"role,omitempty"`
	Viewport          string          `json:"viewport,omitempty"`
	Locale            string          `json:"locale,omitempty"`
	Writes            bool            `json:"writes,omitempty"`
	AfterOnly         bool            `json:"afterOnly,omitempty"`
	BeforeUnavailable string          `json:"beforeUnavailable,omitempty"`
	Steps             []Step          `json:"steps,omitempty"`
	Method            string          `json:"method,omitempty"`
	Body              json.RawMessage `json:"body,omitempty"`
	Command           Command         `json:"command,omitempty,omitzero"`
	File              string          `json:"file,omitempty"`
}

type Shot struct {
	Title         string `json:"title"`
	Before        string `json:"before,omitempty"`
	After         string `json:"after,omitempty"`
	BeforeRoute   string `json:"beforeRoute,omitempty"`
	AfterRoute    string `json:"afterRoute,omitempty"`
	New           bool   `json:"new,omitempty"`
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
	ID        string          `json:"id"`
	Card      string          `json:"card"`
	CardTitle string          `json:"cardTitle"`
	Revision  int             `json:"revision"`
	Action    string          `json:"action"`
	Text      string          `json:"text,omitempty"`
	Image     string          `json:"image,omitempty"`
	Box       *Rect           `json:"box,omitempty"`
	Created   string          `json:"created"`
	Commits   *Commits        `json:"commits,omitempty"`
	Answer    *QuestionAnswer `json:"answer,omitempty"`
}

type QuestionAnswer struct {
	Text    string `json:"text"`
	Created string `json:"created"`
}

type Commits struct {
	Base      string `json:"base"`
	MergeBase string `json:"mergeBase"`
	Head      string `json:"head"`
	BaseRef   string `json:"baseRef"`
}

type Recheck struct {
	Card string `json:"card"`
	Claim
}

type ReviewOverview struct {
	Rechecks []Recheck `json:"rechecks,omitempty"`
	Verified []string  `json:"verified,omitempty"`
	Gaps     []string  `json:"gaps,omitempty"`
}

type ReviewTable struct {
	Title   string     `json:"title,omitempty"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

type ReviewGroup struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	Cards       []string     `json:"cards"`
	Table       *ReviewTable `json:"table,omitempty"`
}

type Review struct {
	Checks           []OutcomeCheck          `json:"checks,omitempty"`
	FinalPass        *FinalPass              `json:"finalPass,omitempty"`
	SchemaVersion    int                     `json:"schemaVersion"`
	Branch           string                  `json:"branch"`
	Working          bool                    `json:"working,omitempty"`
	Commits          Commits                 `json:"commits"`
	Round            int                     `json:"round"`
	ReviewedRound    int                     `json:"reviewedRound"`
	StartedRound     int                     `json:"startedRound,omitempty"`
	ReviewedItems    map[string]int          `json:"reviewedItems,omitempty"`
	FileViews        map[string]string       `json:"fileViews,omitempty"`
	FilePartViews    map[string]filePartView `json:"filePartViews,omitempty"`
	Ticket           Ticket                  `json:"ticket"`
	Headline         string                  `json:"headline,omitempty"`
	Summary          string                  `json:"summary"`
	SummaryStatus    string                  `json:"summaryStatus"`
	Overview         *ReviewOverview         `json:"overview,omitempty"`
	Groups           []ReviewGroup           `json:"groups,omitempty"`
	Cards            []Card                  `json:"cards"`
	Journeys         []Journey               `json:"journeys,omitempty"`
	Flows            []Flow                  `json:"flows"`
	Scenarios        []Scenario              `json:"scenarios"`
	Evidence         []Evidence              `json:"evidence"`
	Feedback         []Feedback              `json:"feedback"`
	LineLookups      []lineLookup            `json:"lineLookups,omitempty"`
	Independent      []Finding               `json:"independent"`
	IndependentHunks []string                `json:"independentHunks"`
	Dismissals       []Dismissal             `json:"dismissals"`
	TodoHunks        []string                `json:"todoHunks"`
	CaptureDirty     []string                `json:"captureDirty"`
	CaptureConfigID  string                  `json:"captureConfigId,omitempty"`
	AllCapture       bool                    `json:"allCapture"`
	VisualStates     []VisualState           `json:"visualStates,omitempty"`
	VisualChanges    []visualChange          `json:"visualChanges,omitzero"`
	CaptureWaiver    *CaptureWaiver          `json:"captureWaiver,omitempty"`
	Readiness        *CaptureReadiness       `json:"readiness,omitempty"`
}

type Input struct {
	Checks           *[]OutcomeCheck `json:"checks,omitempty"`
	FinalPass        *FinalPass      `json:"finalPass,omitempty"`
	Removed          []string        `json:"removed,omitempty"`
	Headline         *string         `json:"headline,omitempty"`
	Summary          *string         `json:"summary,omitempty"`
	SummaryStatus    string          `json:"summaryStatus,omitempty"`
	Overview         *ReviewOverview `json:"overview,omitempty"`
	Groups           *[]ReviewGroup  `json:"groups,omitempty"`
	Journeys         *[]Journey      `json:"journeys,omitempty"`
	Ticket           *Ticket         `json:"ticket,omitempty"`
	Cards            []Card          `json:"cards,omitempty"`
	Scenarios        []Scenario      `json:"scenarios,omitempty"`
	Independent      []Finding       `json:"independent,omitempty"`
	IndependentHunks []string        `json:"independentHunks,omitempty"`
	Dismissals       []Dismissal     `json:"dismissals,omitempty"`
	VisualStates     *[]VisualState  `json:"visualStates,omitempty"`
}

var stateNames = []string{"empty", "loading", "error", "no permission", "very long text", "many items", "narrow width", "other languages", "right-to-left"}
