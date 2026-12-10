package report

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/examples"
	"forge.axonibyte.com/axonibyte/rumor/internal/explain"
	"forge.axonibyte.com/axonibyte/rumor/internal/ledger"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

func str(s string) *string { return &s }

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fixture is a model input with every source present, built by hand. It is the
// SYNTHETIC half of these arms: the live half is live_test.go (quill r12.2/11 C1).
func fixture() Input {
	return Input{
		Meta: Meta{Seed: 13, Version: str("0.1.64"), Commit: str("abc1234"),
			Stages: []string{"api", "browser"}, Profile: "planted", Mode: "shrunk"},
		Facts: []ledger.Fact{
			{Kind: ledger.KindClaim, Position: 1, Actor: "alice", Type: "doc.published", Ref: "alice.doc#1"},
			{Kind: ledger.KindClaim, Position: 2, Actor: "mallory", Type: "doc.published", Ref: "mallory.doc#1", Planted: true},
			{Kind: ledger.KindTold, Position: 3, Actor: "alice", To: "dana", ClaimRef: "alice.doc#1"},
			{Kind: ledger.KindTold, Position: 4, Actor: "mallory", To: "dana", ClaimRef: "mallory.doc#1"},
		},
		Steps: []browser.StepCapture{
			{Action: "look", Actor: "dana", Position: 4, Step: 1, Kind: "navigate",
				Before: browser.Frame{HTML: "0001-before.html", Unmatched: []string{}, Invalid: []string{}},
				After:  browser.Frame{HTML: "0001-after.html", PNG: "0001-after.png", Unmatched: []string{}, Invalid: []string{}}},
		},
		API:      []Positioned[wire.Exchange]{{Position: 2, Actor: "mallory", Value: wire.Exchange{Step: 2, Actor: "mallory", Action: "publish_doc", IDs: map[string]any{"doc": "mallory.doc#1"}, Response: map[string]any{"status": 201}}}},
		Direct:   []Positioned[Direct]{{Position: 4, Actor: "dana", Value: Direct{Query: "doc.count", Of: "doc.published", Value: 1}}},
		Advances: []Positioned[Advance]{{Position: 1, Actor: "run", Value: Advance{To: 60}}},
	}
}

// THE MODEL IS BUILT BYTE-STABLY, TWICE IN ONE PROCESS AND ONCE IN ANOTHER
// (quill r12.2/4 O1). Marshalling one value twice proves nothing, since
// encoding/json sorts map keys; the hazard is a slice assembled by ranging over
// a map, which can differ between two BUILDS. So the arm builds twice here, then
// re-executes this test binary to build in a fresh process, and compares bytes.
// ambiguous is the fixture with the case where order is NOT settled by
// position: same-kind entries tied at one position, from steps and from api.
// A stability arm over an input with no ties cannot fail, whatever assembles
// the timeline (quill, coop r12.2/18).
func ambiguous() Input {
	in := fixture()
	for i := 0; i < 12; i++ {
		k := "navigate"
		if i%2 == 1 {
			k = "observe"
		}
		in.Steps = append(in.Steps, browser.StepCapture{Actor: fmt.Sprintf("a%d", i%3), Position: 6, Step: 10 + i, Kind: k})
		in.API = append(in.API, Positioned[wire.Exchange]{Position: 6, Actor: fmt.Sprintf("a%d", i%3), Value: wire.Exchange{Action: fmt.Sprintf("x%02d", i)}})
	}
	return in
}

func TestTheModelBuildsByteStablyAcrossProcesses(t *testing.T) {
	if os.Getenv("REPORT_PRINT_FIXTURE") == "1" {
		r, err := Build(ambiguous())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stdout.Write(mustJSON(t, r)); err != nil {
			t.Fatal(err)
		}
		return
	}
	a, err := Build(ambiguous())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Build(ambiguous())
	if err != nil {
		t.Fatal(err)
	}
	ab, bb := mustJSON(t, a), mustJSON(t, b)
	if !bytes.Equal(ab, bb) {
		t.Fatalf("two builds of one input differ:\n%s\n%s", ab, bb)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestTheModelBuildsByteStablyAcrossProcesses$")
	cmd.Env = append(os.Environ(), "REPORT_PRINT_FIXTURE=1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("the fresh process: %v", err)
	}
	if !bytes.Contains(out, ab) {
		t.Fatalf("a build in a fresh process differs from this one:\nhere:  %s\nthere: %s", ab, out)
	}
}

// A PLANTED TELL IS FLAGGED BY THE CLAIM IT PASSES ON, and an honest one is
// not: a canard carries no planted flag of its own, so Build must follow
// ClaimRef. Both halves are asserted, so "every tell planted" fails too.
func TestAPlantedTellIsFlaggedByItsClaim(t *testing.T) {
	r, err := Build(fixture())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range r.Timeline {
		if e.Tell != nil {
			got[e.Tell.ClaimRef] = e.Tell.Planted
		}
	}
	if planted, ok := got["mallory.doc#1"]; !ok || !planted {
		t.Errorf("the tell of mallory's planted claim is not flagged planted: %v", got)
	}
	if planted, ok := got["alice.doc#1"]; !ok || planted {
		t.Errorf("the tell of alice's honest claim is flagged planted: %v", got)
	}
}

// A FINDING'S DERIVATION IS EXPLAIN'S, FIELD FOR FIELD: the expected value is
// computed HERE, by calling explain.Build on the same case, and not read back
// through the report. A finding handed no ledger reads null, not derived.
func TestTheDerivationIsExplainsOwn(t *testing.T) {
	dir := "../../examples/planted-lie"
	c, err := examples.Load(context.Background(), dir, "with-planted")
	if err != nil {
		t.Fatal(err)
	}
	run := explain.Run{Package: c.Package, Case: c.Name, Statute: c.Statute, Rules: c.Rules, Dir: dir}
	want, err := explain.Build(c.Finding, c.Ledger, c.Check, run)
	if err != nil {
		t.Fatal(err)
	}
	in := fixture()
	in.Findings = []FindingInput{
		{Finding: c.Finding, Check: c.Check, Actor: c.Check.Actor, Position: 4, Ledger: c.Ledger, Run: run},
		{Finding: c.Finding, Check: c.Check, Actor: c.Check.Actor, Position: 4},
	}
	r, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if g, w := mustJSON(t, r.Findings[0].Derivation), mustJSON(t, want); !bytes.Equal(g, w) {
		t.Fatalf("the report's derivation is not explain's:\nreport:  %s\nexplain: %s", g, w)
	}
	if r.Findings[1].Derivation != nil {
		t.Errorf("a finding handed no ledger carries a derivation: %+v", r.Findings[1].Derivation)
	}
	if !bytes.Contains(mustJSON(t, r.Findings[1]), []byte(`"derivation":null`)) {
		t.Errorf("an underived finding does not read null: %s", mustJSON(t, r.Findings[1]))
	}
}

// UNHEARD AND QUIET SURVIVE INTO THE MODEL'S BYTES: d1b's null and [] on
// NetworkFaults are kept apart through the report, asserted on the marshalled
// bytes, since a tag change is what would merge them.
func TestUnheardAndQuietSurviveIntoTheModel(t *testing.T) {
	in := fixture()
	in.Steps = []browser.StepCapture{
		{Actor: "dana", Position: 4, Step: 1, Kind: "navigate", NetworkFaults: nil},
		{Actor: "dana", Position: 5, Step: 2, Kind: "navigate", NetworkFaults: []browser.NetworkFault{}},
	}
	b := mustJSON(t, must(Build(in)))
	for _, want := range []string{`"network_faults":null`, `"network_faults":[]`} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("the model lost %s: %s", want, b)
		}
	}
}

func must(r *Report, err error) *Report {
	if err != nil {
		panic(err)
	}
	return r
}

// TIES ORDER BY KIND, THEN BY RECORDED ORDER.
//
// THE SAME-KIND PAIR IS SYNTHETIC: nothing produces `api` until d4b, so this
// case covers the model's rule and not live behaviour (quill r12.2/11 L1). The
// live observe/step pair is in live_test.go. Forty entries at one position are
// used because a sort that ignores recorded order is only caught reliably on a
// slice long enough for an unstable sort to reorder it.
func TestTiesOrderByKindThenRecordedOrderSynthetic(t *testing.T) {
	in := fixture()
	in.Facts, in.Direct, in.Advances = nil, nil, nil
	in.Steps = nil
	in.API = nil
	for i := 0; i < 40; i++ {
		in.API = append(in.API, Positioned[wire.Exchange]{Position: 7, Actor: "dana", Value: wire.Exchange{Action: fmt.Sprintf("a%02d", i)}})
	}
	r := must(Build(in))
	for i, e := range r.Timeline {
		if e.Recorded != i || e.API.Action != fmt.Sprintf("a%02d", i) {
			t.Fatalf("entry %d at one position is %s (recorded %d): same-kind ties left their recorded order", i, e.API.Action, e.Recorded)
		}
	}
	// AND WHEN THE SORT MUST MOVE THEM: steps and observes from ONE source,
	// interleaved at one position, so grouping by kind displaces entries and
	// only the recorded order can put each kind's run back in sequence.
	in = fixture()
	in.Facts, in.API, in.Direct, in.Advances = nil, nil, nil, nil
	in.Steps = nil
	for i := 0; i < 40; i++ {
		k := "navigate"
		if i%2 == 1 {
			k = "observe"
		}
		in.Steps = append(in.Steps, browser.StepCapture{Actor: "dana", Position: 7, Step: i, Kind: k})
	}
	last := map[Kind]int{KindObserve: -1, KindStep: -1}
	for _, e := range must(Build(in)).Timeline {
		if e.Step.Step <= last[e.Kind] {
			t.Fatalf("%s step %d follows step %d of its kind: same-kind ties left their recorded order once the sort moved them", e.Kind, e.Step.Step, last[e.Kind])
		}
		last[e.Kind] = e.Step.Step
	}
	// AND ACROSS KINDS, given in the opposite order to the declared one.
	in = fixture()
	in.Facts = []ledger.Fact{
		{Kind: ledger.KindClaim, Position: 1, Actor: "a", Ref: "a#1"},
		{Kind: ledger.KindTold, Position: 9, Actor: "a", To: "b", ClaimRef: "a#1"},
	}
	in.Steps = []browser.StepCapture{{Actor: "a", Position: 9, Kind: "navigate"}, {Actor: "a", Position: 9, Kind: "observe"}}
	in.API = []Positioned[wire.Exchange]{{Position: 9, Actor: "a"}}
	in.Direct = []Positioned[Direct]{{Position: 9, Actor: "a"}}
	in.Advances = []Positioned[Advance]{{Position: 9, Actor: "run"}}
	var kinds []string
	for _, e := range must(Build(in)).Timeline {
		kinds = append(kinds, string(e.Kind))
	}
	if got, want := strings.Join(kinds, ","), "world,tell,api,direct,observe,step"; got != want {
		t.Fatalf("kinds at one position order as %s, want %s", got, want)
	}
}

// AN ACTOR'S INDEXES NAME ITS OWN EVENTS AFTER THE ORDERING (quill r12.2/5).
// The fixture's sources are deliberately out of position order, so indexing
// before the sort would point at other actors' entries.
func TestActorIndexesResolveAfterOrdering(t *testing.T) {
	r := must(Build(fixture()))
	seen := 0
	for _, a := range r.Actors {
		for _, i := range a.Entries {
			if i < 0 || i >= len(r.Timeline) || r.Timeline[i].Actor != a.Name {
				t.Fatalf("actor %s indexes entry %d, which is %+v", a.Name, i, r.Timeline[i])
			}
			seen++
		}
	}
	if seen != len(r.Timeline) {
		t.Fatalf("the actors index %d entries of %d", seen, len(r.Timeline))
	}
}

// AN INVALID SELECTOR IS A REDACTION FAILURE ON THE COVER, and one that matched
// nothing goes to the appendix and NOT the cover -- they want different fixes
// and one of them exposes a secret (rook, coop r12.1/29).
func TestAnInvalidSelectorIsARedactionFailure(t *testing.T) {
	in := fixture()
	in.Steps = []browser.StepCapture{{Actor: "dana", Position: 4, Step: 1,
		Before: browser.Frame{Invalid: []string{"#ssn("}, Unmatched: []string{"#gone"}},
		After:  browser.Frame{Invalid: []string{"#ssn("}, Unmatched: []string{"#gone"}}}}
	r := must(Build(in))
	if len(r.Cover.RedactionFailures) != 1 || r.Cover.RedactionFailures[0] != (SelectorFailure{"#ssn(", 2}) {
		t.Errorf("the cover's redaction failures are %+v, want #ssn( on 2 frames", r.Cover.RedactionFailures)
	}
	if strings.Join(r.Appendix.Unmatched, ",") != "#gone" {
		t.Errorf("the appendix's unmatched selectors are %v, want #gone alone", r.Appendix.Unmatched)
	}
	for _, f := range r.Cover.RedactionFailures {
		if f.Selector == "#gone" {
			t.Errorf("a selector that matched nothing is on the cover as a redaction failure")
		}
	}
}

// HUNG FRAMES AND HELD CONSOLE ERRORS REACH THE COVER (ratchet r12.2/2), from
// both the before- and the after-frame.
func TestHungFramesAndHeldConsoleReachTheCover(t *testing.T) {
	in := fixture()
	in.Steps = []browser.StepCapture{
		{Actor: "dana", Position: 4, Step: 1, Before: browser.Frame{Hang: "screenshot ran past 30s"}},
		{Actor: "erin", Position: 5, Step: 2, After: browser.Frame{Hang: "dom ran past 30s",
			CaptureConsole: []browser.NetworkFault{{Kind: "console"}, {Kind: "console"}}}},
	}
	r := must(Build(in))
	want := []HungFrame{{"dana", 1, "before", "screenshot ran past 30s"}, {"erin", 2, "after", "dom ran past 30s"}}
	if fmt.Sprint(r.Cover.Hung) != fmt.Sprint(want) {
		t.Errorf("the cover's hung frames are %+v, want %+v", r.Cover.Hung, want)
	}
	if r.Cover.HeldConsole != 2 {
		t.Errorf("the cover holds %d console errors, want 2", r.Cover.HeldConsole)
	}
}

// UNRECORDED IS NOT EMPTY: a nil source is named on the cover as not recorded
// by this run, and an empty one, recorded and quiet, is not.
func TestUnrecordedIsNotEmpty(t *testing.T) {
	in := fixture()
	in.API, in.Direct = nil, []Positioned[Direct]{}
	in.Meta.Version = nil
	r := must(Build(in))
	got := strings.Join(r.Cover.NotRecorded, ",")
	if got != "version,api" {
		t.Fatalf("not recorded reads %q, want version,api: direct was recorded empty and is not missing", got)
	}
	if !bytes.Contains(mustJSON(t, r.Cover), []byte(`"version":null`)) {
		t.Errorf("an unrecorded version does not read null: %s", mustJSON(t, r.Cover))
	}
}

// A MODE THE CUT DOES NOT NAME IS REFUSED BY NAME.
func TestAModeTheCutDoesNotNameIsRefused(t *testing.T) {
	in := fixture()
	in.Meta.Mode = "partial"
	if _, err := Build(in); !errors.Is(err, ErrMode) {
		t.Fatalf("mode %q built: %v", in.Meta.Mode, err)
	}
}

// THE COVER SAYS WHAT AN API BODY IS SCRUBBED OF whenever the report carries an
// api exchange (quill r12.4b/2 R2, a cut condition), and says nothing of api
// bodies when there are none to attach -- both halves, so a cover that always
// or never carries it fails.
func TestTheCoverSaysAPIBodiesAreScrubbedOfTheTokenOnly(t *testing.T) {
	r := must(Build(fixture()))
	if r.Cover.APIRedaction != APIRedactionNote {
		t.Errorf("a report carrying an api exchange says %q on its cover, want %q", r.Cover.APIRedaction, APIRedactionNote)
	}
	in := fixture()
	in.API = nil
	if r := must(Build(in)); r.Cover.APIRedaction != "" {
		t.Errorf("a report with no api exchange says %q of api bodies", r.Cover.APIRedaction)
	}
}
