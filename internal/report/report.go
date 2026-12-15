// Package report is a run's diagnosis as DATA: the model that R12's HTML (d3)
// and PDF (d5) render, built by Build from the producers a run hands it.
//
// THE MODEL CONSUMES, IT DOES NOT RECORD. Every field comes from an explicit
// input (rook, coop r12.2/9-/10, fable's amendment at r12/7). Where no run yet
// produces an input -- the API transcript (d4b), the direct observations, the
// rumor version and the project's commit, all wired by d4 -- the field reads
// "not recorded by this run" and is NEVER invented. A nil input slice means
// UNRECORDED and an empty one means RECORDED AND EMPTY; Build keeps the two
// apart, as d1b keeps NetworkFaults' null apart from its [].
//
// ledger.json IS ledger.(*Ledger).Dump's output and nothing else, so this
// package carries no wrapper for it: a function that only called Dump would be
// a second name for the same bytes, and an arm comparing the two would assert a
// re-export.
package report

import (
	"errors"
	"fmt"
	"sort"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/explain"
	"forge.axonibyte.com/axonibyte/rumor/internal/ledger"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// Kind is a timeline entry's kind.
type Kind string

// The timeline's kinds. `restart` is deliberately absent: it is a rollback
// provider and not a walk event, so a report that showed a restart row would be
// inventing one (fable, coop r12.2/13).
const (
	KindWorld   Kind = "world"   // a world event; `advance` alone, today
	KindTell    Kind = "tell"    // a tell from the ledger, planted flagged
	KindAPI     Kind = "api"     // one wire exchange, d4b's wire.Exchange
	KindDirect  Kind = "direct"  // a `direct` observation
	KindObserve Kind = "observe" // a browser observation, a StepCapture of kind "observe"
	KindStep    Kind = "step"    // a driven browser step
)

// kindOrder breaks a tie at one position: world, tell, api, direct, observe,
// step (rook r12.2/3). It is declared, not derived, so a re-run never reorders.
var kindOrder = map[Kind]int{
	KindWorld: 0, KindTell: 1, KindAPI: 2, KindDirect: 3, KindObserve: 4, KindStep: 5,
}

// Report is one run's diagnosis.
//
// ITS BYTES MOVE WHEN explain.Derivation MOVES: a finding embeds explain's own
// type rather than a copy, which is what keeps the two from drifting -- so a red
// on this model's byte pin after a change to internal/explain is NOT a report
// change. Look there first (quill, coop r12.2/5).
type Report struct {
	Cover    Cover     `json:"cover"`
	Findings []Finding `json:"findings"`
	Timeline []Entry   `json:"timeline"`
	Actors   []Actor   `json:"actors"`
	Appendix Appendix  `json:"appendix"`

	// Timings is d6's per-action timing of the original run beside the replay
	// (SideBySide), set by the caller that ran both (d4). Nil: no replay was
	// compared, and the report says so rather than showing an empty table.
	Timings []TimingRow `json:"timings"`
}

// Cover is what a reader sees first.
type Cover struct {
	Seed    uint64   `json:"seed"`
	Version *string  `json:"version"` // null: not recorded by this run
	Commit  *string  `json:"commit"`  // null: not recorded by this run
	Stages  []string `json:"stages"`
	Profile string   `json:"profile"`
	Mode    string   `json:"mode"` // "shrunk" or "full"

	// Reproduction is d6's (Compare), and null until a replay fills it: null
	// reads "not checked", never "reproduced".
	Reproduction *Reproduction `json:"reproduction"`

	// NotRecorded names each input this run did not produce, so its absence
	// is said on the cover rather than read off an empty section.
	NotRecorded []string `json:"not_recorded"`

	// RedactionFailures are selectors a capture could not apply at all -- an
	// INVALID selector masked nothing on any frame, so the declared secret is
	// exposed (rook, coop r12.1/29). A selector that merely matched nothing
	// goes to the appendix.
	RedactionFailures []SelectorFailure `json:"redaction_failures"`

	// Hung names every frame whose capture call hung: the report is
	// incomplete there and says so (ratchet, coop r12.2/2).
	Hung []HungFrame `json:"hung"`

	// HeldConsole counts console errors held out of steps because they arrived
	// mid-capture; they may be the page's own (ratchet, coop r12.2/2).
	HeldConsole int `json:"held_console"`

	// APIRedaction is said whenever the report carries an api exchange, because
	// a reader deciding whether to attach a report needs it first: an api body
	// is scrubbed of the TOKEN alone, and nothing else a project calls
	// sensitive is masked there (quill, coop r12.4b/2 R2, a cut condition on
	// this cover, fable r12.4b/6).
	APIRedaction string `json:"api_redaction,omitempty"`
}

// APIRedactionNote is the cover's sentence on api bodies.
const APIRedactionNote = "api bodies are scrubbed of the token only; [redaction].sensitive names page elements and cannot reach JSON"

// SelectorFailure is one invalid selector and the frames it failed on.
type SelectorFailure struct {
	Selector string `json:"selector"`
	Frames   int    `json:"frames"`
}

// HungFrame is one frame whose capture call hung.
type HungFrame struct {
	Actor string `json:"actor"`
	Step  int    `json:"step"`
	Frame string `json:"frame"` // "before" or "after"
	Hang  string `json:"hang"`
}

// Finding is one finding, first in the report.
type Finding struct {
	Rule     string `json:"rule"`
	Actor    string `json:"actor"`
	Position int    `json:"position"`
	Verdict  any    `json:"verdict"`
	Observed any    `json:"observed"`

	// Derivation is explain's own value for this finding, built by
	// explain.Build from the inputs the run handed in. Null when the run
	// handed in none: not derived, never guessed.
	Derivation *explain.Derivation `json:"derivation"`

	// AfterFrames is every actor's after-frame at the finding's position:
	// the latest captured step of each actor at or before it.
	AfterFrames []ActorFrame `json:"after_frames"`
}

// ActorFrame is one actor's after-frame.
type ActorFrame struct {
	Actor string        `json:"actor"`
	Step  int           `json:"step"`
	Frame browser.Frame `json:"frame"`
}

// Entry is one timeline row. Exactly one of the typed fields is set, per Kind.
type Entry struct {
	Position int    `json:"position"`
	Kind     Kind   `json:"kind"`
	Actor    string `json:"actor"`

	// Recorded is the entry's order WITHIN ITS OWN SOURCE: the index it was
	// appended at. Two entries of one kind at one position always come from
	// one source, so this is the order that settles them (quill r12.2/4 O2).
	Recorded int `json:"recorded"`

	Tell    *Tell                `json:"tell,omitempty"`
	API     *wire.Exchange       `json:"api,omitempty"`
	Direct  *Direct              `json:"direct,omitempty"`
	Advance *Advance             `json:"advance,omitempty"`
	Step    *browser.StepCapture `json:"step,omitempty"`
}

// Tell is a tell from the ledger. Planted is true when the claim it passes on
// was planted: a canard carries no flag of its own, so Build follows ClaimRef.
type Tell struct {
	To       string `json:"to"`
	ClaimRef string `json:"claim_ref"`
	Planted  bool   `json:"planted"`
}

// Direct is one `direct` observation.
type Direct struct {
	Query string `json:"query"`
	Of    string `json:"of"`
	Value any    `json:"value"`
}

// Advance is the world's clock moved to a new instant.
type Advance struct {
	To int64 `json:"to"`
}

// Actor is one actor's section: indexes into the ORDERED timeline.
type Actor struct {
	Name    string `json:"name"`
	Entries []int  `json:"entries"`
}

// Appendix holds what a reader looks up rather than reads.
type Appendix struct {
	// Unmatched are selectors that matched nothing on some frame -- often
	// honest, since the field may not be on that page.
	Unmatched []string `json:"unmatched"`
	// Frames is every frame file a capture wrote, in timeline order.
	Frames []string `json:"frames"`

	// Venire, Platform and Bindings are the epic's appendix (rumor#1, R11
	// layout 5): the actors the run drew, the project's platform.toml AS ITS
	// VALUES -- never its text, whose comments are source (coop main/1556) --
	// and the bindings' versions. Nil: not recorded by this run -- d4 supplies them
	// (rook, coop r12.3/1).
	Venire   *[]string `json:"venire"`
	Platform *string   `json:"platform_toml"`
	Bindings *string   `json:"binding_versions"`
}

// Meta is what the run knows about itself.
type Meta struct {
	Seed    uint64
	Version *string // nil: not recorded by this run
	Commit  *string // nil: not recorded by this run
	Stages  []string
	Profile string
	Mode    string

	Venire   *[]string // nil: not recorded by this run
	Platform *string   // the project's platform.toml; nil: not recorded
	Bindings *string   // the bindings' versions; nil: not recorded
}

// FindingInput is one finding with what explaining it needs. Ledger is the
// SEALED ledger the finding was checked against; with Run, Build calls
// explain.Build itself, so the derivation is explain's and not a copy.
type FindingInput struct {
	Finding  engine.Finding
	Check    engine.Check
	Actor    string
	Position int
	Ledger   *ledger.Ledger // nil: not derived
	Run      explain.Run
}

// Positioned carries a value at a position, for the inputs no run records yet.
type Positioned[T any] struct {
	Position int
	Actor    string
	Value    T
}

// Input is everything a run hands Build. A NIL slice is "not recorded by this
// run"; an empty one is recorded and empty.
type Input struct {
	Meta     Meta
	Findings []FindingInput
	Facts    []ledger.Fact               // the run's ledger, for its tells
	Steps    []browser.StepCapture       // a Recorder's Steps, in the order driven
	API      []Positioned[wire.Exchange] // d4b's transcript; nil until d4 attaches it
	Direct   []Positioned[Direct]        // d4; nil until it exists
	Advances []Positioned[Advance]       // d4; nil until it exists
}

// ErrMode refuses a mode the cut does not name.
var ErrMode = errors.New("report: mode must be \"shrunk\" or \"full\"")

// Build assembles the report. It calls explain.Build for each finding that
// carries a ledger, and refuses by name when that fails rather than reporting
// a finding with its explanation missing.
func Build(in Input) (*Report, error) {
	if in.Meta.Mode != "shrunk" && in.Meta.Mode != "full" {
		return nil, fmt.Errorf("%w, got %q", ErrMode, in.Meta.Mode)
	}
	r := &Report{
		Cover: Cover{
			Seed: in.Meta.Seed, Version: in.Meta.Version, Commit: in.Meta.Commit,
			Stages: nonNil(in.Meta.Stages), Profile: in.Meta.Profile, Mode: in.Meta.Mode,
			NotRecorded:       notRecorded(in),
			RedactionFailures: []SelectorFailure{},
			Hung:              []HungFrame{},
		},
		Findings: []Finding{},
		Appendix: Appendix{Unmatched: []string{}, Frames: []string{},
			Venire: in.Meta.Venire, Platform: in.Meta.Platform, Bindings: in.Meta.Bindings},
	}

	if len(in.API) > 0 {
		r.Cover.APIRedaction = APIRedactionNote
	}
	r.Timeline = timeline(in)
	r.Actors = actors(r.Timeline)
	captures(r)

	for _, fi := range in.Findings {
		f := Finding{
			Rule: fi.Finding.Rule, Actor: fi.Actor, Position: fi.Position,
			Verdict: fi.Finding.Value, Observed: fi.Check.Value,
			AfterFrames: afterFrames(in.Steps, fi.Position),
		}
		if fi.Ledger != nil {
			d, err := explain.Build(fi.Finding, fi.Ledger, fi.Check, fi.Run)
			if err != nil {
				return nil, fmt.Errorf("report: explaining the finding at position %d: %w", fi.Position, err)
			}
			f.Derivation = d
		}
		r.Findings = append(r.Findings, f)
	}
	return r, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func notRecorded(in Input) []string {
	var out []string
	if in.Meta.Version == nil {
		out = append(out, "version")
	}
	if in.Meta.Commit == nil {
		out = append(out, "commit")
	}
	if in.API == nil {
		out = append(out, "api")
	}
	if in.Direct == nil {
		out = append(out, "direct")
	}
	if in.Advances == nil {
		out = append(out, "advance")
	}
	if out == nil {
		return []string{}
	}
	return out
}

// timeline assembles every source in a FIXED source order and then sorts by
// the full key -- position, declared kind, recorded order -- so the order never
// rests on a sort's stability: two entries of one kind at one position are
// settled by Recorded, named, and not by where they happened to land.
func timeline(in Input) []Entry {
	planted := map[string]bool{}
	for _, f := range in.Facts {
		if f.Kind == ledger.KindClaim && f.Planted {
			planted[f.Ref] = true
		}
	}
	var t []Entry
	for i, a := range in.Advances {
		v := a.Value
		t = append(t, Entry{Position: a.Position, Kind: KindWorld, Actor: a.Actor, Recorded: i, Advance: &v})
	}
	told := 0
	for _, f := range in.Facts {
		if f.Kind != ledger.KindTold {
			continue
		}
		t = append(t, Entry{Position: f.Position, Kind: KindTell, Actor: f.Actor, Recorded: told,
			Tell: &Tell{To: f.To, ClaimRef: f.ClaimRef, Planted: planted[f.ClaimRef]}})
		told++
	}
	for i, a := range in.API {
		v := a.Value
		t = append(t, Entry{Position: a.Position, Kind: KindAPI, Actor: a.Actor, Recorded: i, API: &v})
	}
	for i, d := range in.Direct {
		v := d.Value
		t = append(t, Entry{Position: d.Position, Kind: KindDirect, Actor: d.Actor, Recorded: i, Direct: &v})
	}
	for i := range in.Steps {
		s := in.Steps[i]
		k := KindStep
		if s.Kind == "observe" {
			k = KindObserve
		}
		t = append(t, Entry{Position: s.Position, Kind: k, Actor: s.Actor, Recorded: i, Step: &s})
	}
	sort.Slice(t, func(a, b int) bool {
		if t[a].Position != t[b].Position {
			return t[a].Position < t[b].Position
		}
		if t[a].Kind != t[b].Kind {
			return kindOrder[t[a].Kind] < kindOrder[t[b].Kind]
		}
		return t[a].Recorded < t[b].Recorded
	})
	if t == nil {
		return []Entry{}
	}
	return t
}

// actors indexes the ORDERED timeline, so an index names the entry it does
// after the sort and not before it (quill r12.2/5).
func actors(t []Entry) []Actor {
	byName := map[string][]int{}
	for i, e := range t {
		byName[e.Actor] = append(byName[e.Actor], i)
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]Actor, 0, len(names))
	for _, n := range names {
		out = append(out, Actor{Name: n, Entries: byName[n]})
	}
	return out
}

// captures fills the cover's redaction failures, hung frames and held console,
// and the appendix's unmatched selectors and frame files, from the timeline's
// captured steps in order.
func captures(r *Report) {
	invalid := map[string]int{}
	var invalidOrder []string
	unmatched := map[string]bool{}
	for _, e := range r.Timeline {
		if e.Step == nil {
			continue
		}
		for _, side := range []struct {
			name string
			f    browser.Frame
		}{{"before", e.Step.Before}, {"after", e.Step.After}} {
			for _, s := range side.f.Invalid {
				if _, seen := invalid[s]; !seen {
					invalidOrder = append(invalidOrder, s)
				}
				invalid[s]++
			}
			for _, s := range side.f.Unmatched {
				if !unmatched[s] {
					unmatched[s] = true
					r.Appendix.Unmatched = append(r.Appendix.Unmatched, s)
				}
			}
			if side.f.Hang != "" {
				r.Cover.Hung = append(r.Cover.Hung, HungFrame{Actor: e.Step.Actor, Step: e.Step.Step,
					Frame: side.name, Hang: side.f.Hang})
			}
			r.Cover.HeldConsole += len(side.f.CaptureConsole)
			for _, file := range []string{side.f.HTML, side.f.PNG} {
				if file != "" {
					r.Appendix.Frames = append(r.Appendix.Frames, file)
				}
			}
		}
	}
	for _, s := range invalidOrder {
		r.Cover.RedactionFailures = append(r.Cover.RedactionFailures, SelectorFailure{Selector: s, Frames: invalid[s]})
	}
}

// afterFrames is each actor's latest captured after-frame at or before pos.
func afterFrames(steps []browser.StepCapture, pos int) []ActorFrame {
	latest := map[string]int{}
	for i, s := range steps {
		if s.Position <= pos {
			latest[s.Actor] = i
		}
	}
	names := make([]string, 0, len(latest))
	for n := range latest {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]ActorFrame, 0, len(names))
	for _, n := range names {
		s := steps[latest[n]]
		out = append(out, ActorFrame{Actor: n, Step: s.Step, Frame: s.After})
	}
	return out
}
