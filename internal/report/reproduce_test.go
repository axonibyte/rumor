package report

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
)

// The verdict words and the latency sentences are the cut's (rumor#142, d6),
// written out here rather than read off the package's constants, so a constant
// renamed or reworded is a red here and not a test agreeing with itself.
const (
	wantExactly   = "exactly"
	wantDifferent = "different"
	wantNone      = "none"
	wantLikely    = "capture latency is the likely variable"
	wantRuledOut  = "capture latency is ruled out"
)

func fk(rule, actor string, pos int) FindingKey {
	return FindingKey{Rule: rule, Actor: actor, Position: pos}
}

// THE SAME SET IN ANOTHER ORDER REPRODUCED EXACTLY, and says nothing about
// latency: there is no difference to attribute.
func TestASameSetReproducesExactly(t *testing.T) {
	r := Compare(
		ReproductionRun{Findings: []FindingKey{fk("cap", "alice", 4), fk("vis", "bob", 9)}, Captured: true},
		ReproductionRun{Findings: []FindingKey{fk("vis", "bob", 9), fk("cap", "alice", 4)}, Captured: true},
	)
	if r.Verdict != wantExactly || r.Latency != "" || len(r.Lost)+len(r.Gained)+len(r.Moved) != 0 {
		t.Errorf("a same set read %+v", r)
	}
}

// A DIFFERENT SET, WITH CAPTURE ON IN EITHER RUN, NAMES LATENCY; with capture
// off in both it RULES LATENCY OUT -- the same difference, the verdict on its
// cause moved only by whether capture ran. Both sides are driven so neither
// reading can be a constant.
func TestLatencyIsNamedOnlyWhereCaptureRan(t *testing.T) {
	orig := []FindingKey{fk("cap", "alice", 4)}
	repl := []FindingKey{fk("vis", "bob", 9)}
	for _, c := range []struct {
		name       string
		capO, capR bool
		want       string
	}{
		{"original captured", true, false, wantLikely},
		{"replay captured", false, true, wantLikely},
		{"neither captured", false, false, wantRuledOut},
	} {
		r := Compare(ReproductionRun{Findings: orig, Captured: c.capO}, ReproductionRun{Findings: repl, Captured: c.capR})
		if r.Verdict != wantDifferent || !strings.HasPrefix(r.Latency, c.want) {
			t.Errorf("%s: read %q / %q, want %q / %q", c.name, r.Verdict, r.Latency, wantDifferent, c.want)
		}
		if !reflect.DeepEqual(r.Lost, orig) || !reflect.DeepEqual(r.Gained, repl) || len(r.Moved) != 0 {
			t.Errorf("%s: lost %v gained %v moved %v", c.name, r.Lost, r.Gained, r.Moved)
		}
	}
}

// A REPLAY THAT FOUND NOTHING REPRODUCED WITH NONE, and everything the
// original found is lost.
func TestAnEmptyReplayReproducesNone(t *testing.T) {
	orig := []FindingKey{fk("cap", "alice", 4), fk("vis", "bob", 9)}
	r := Compare(ReproductionRun{Findings: orig, Captured: true}, ReproductionRun{Captured: true})
	if r.Verdict != wantNone || !strings.HasPrefix(r.Latency, wantLikely) || !reflect.DeepEqual(r.Lost, orig) {
		t.Errorf("an empty replay read %+v", r)
	}
	// And two empty runs agree: nothing found twice is an exact reproduction.
	if r := Compare(ReproductionRun{}, ReproductionRun{}); r.Verdict != wantExactly {
		t.Errorf("two empty runs read %+v", r)
	}
}

// A FINDING THAT LANDED A POSITION LATER IS MOVED, not lost and gained (quill,
// coop r12.6/4): same rule, same actor, both positions said. A same rule on
// ANOTHER actor is not the same finding, and stays lost and gained.
func TestAFindingThatShiftedIsMoved(t *testing.T) {
	r := Compare(
		ReproductionRun{Findings: []FindingKey{fk("cap", "alice", 4), fk("vis", "bob", 9)}, Captured: true},
		ReproductionRun{Findings: []FindingKey{fk("cap", "alice", 5), fk("vis", "carol", 9)}, Captured: true},
	)
	wantMoved := []MovedFinding{{Rule: "cap", Actor: "alice", Original: 4, Replay: 5}}
	if r.Verdict != wantDifferent || !reflect.DeepEqual(r.Moved, wantMoved) {
		t.Errorf("verdict %q moved %+v, want %q %+v", r.Verdict, r.Moved, wantDifferent, wantMoved)
	}
	if !reflect.DeepEqual(r.Lost, []FindingKey{fk("vis", "bob", 9)}) || !reflect.DeepEqual(r.Gained, []FindingKey{fk("vis", "carol", 9)}) {
		t.Errorf("another actor's same rule paired: lost %v gained %v", r.Lost, r.Gained)
	}
}

// PAIRING TAKES THE NEAREST POSITION, and a finding counted twice is two
// findings: one exact match leaves the other to move.
func TestMovedPairsTheNearestAndCountsDuplicates(t *testing.T) {
	r := Compare(
		ReproductionRun{Findings: []FindingKey{fk("cap", "alice", 4), fk("cap", "alice", 4)}},
		// 0 sorts first and is four away; 5 is one away. The nearest wins.
		ReproductionRun{Findings: []FindingKey{fk("cap", "alice", 4), fk("cap", "alice", 0), fk("cap", "alice", 5)}},
	)
	wantMoved := []MovedFinding{{Rule: "cap", Actor: "alice", Original: 4, Replay: 5}}
	if !reflect.DeepEqual(r.Moved, wantMoved) || !reflect.DeepEqual(r.Gained, []FindingKey{fk("cap", "alice", 0)}) || len(r.Lost) != 0 {
		t.Errorf("moved %+v gained %v lost %v", r.Moved, r.Gained, r.Lost)
	}
}

// NOTHING LOST IS SAID AS AN EMPTY LIST, never a missing one.
func TestTheListsAreNeverNull(t *testing.T) {
	raw, err := json.Marshal(Compare(ReproductionRun{}, ReproductionRun{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{`"lost":[]`, `"gained":[]`, `"moved":[]`} {
		if !strings.Contains(string(raw), f) {
			t.Errorf("%s missing from %s", f, raw)
		}
	}
}

func timed(action, capture time.Duration, captured bool) *browser.StepTiming {
	t := &browser.StepTiming{Action: action}
	if captured {
		t.Capture = &capture
	}
	return t
}

// A REPLAY'S STEPS STAND BESIDE THE ORIGINAL'S by actor and order: the two
// actors interleave differently in the two runs and still pair, a step only one
// run drove keeps the other side null, and a capture that was off stays null
// inside the timing rather than reading as zero.
func TestTimingsStandSideBySide(t *testing.T) {
	ms := time.Millisecond
	orig := []browser.StepCapture{
		{Actor: "alice", Action: "join", Kind: "navigate", Timing: timed(30*ms, 600*ms, true)},
		{Actor: "bob", Action: "join", Kind: "navigate", Timing: timed(31*ms, 610*ms, true)},
		{Actor: "alice", Action: "join", Kind: "click", Timing: timed(12*ms, 580*ms, true)},
	}
	repl := []browser.StepCapture{
		{Actor: "bob", Action: "join", Kind: "navigate", Timing: timed(29*ms, 0, false)},
		{Actor: "alice", Action: "join", Kind: "navigate", Timing: timed(28*ms, 0, false)},
		{Actor: "bob", Action: "leave", Kind: "click", Timing: timed(9*ms, 0, false)},
	}
	rows := SideBySide(orig, repl)
	want := []struct {
		actor string
		nth   int
		kind  string
		o, r  time.Duration // -1: that side is null
	}{
		{"alice", 1, "navigate", 30 * ms, 28 * ms},
		{"bob", 1, "navigate", 31 * ms, 29 * ms},
		{"alice", 2, "click", 12 * ms, -1},
		{"bob", 2, "click", -1, 9 * ms},
	}
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d: %+v", len(rows), len(want), rows)
	}
	for i, w := range want {
		g := rows[i]
		if g.Actor != w.actor || g.Nth != w.nth || g.Kind != w.kind {
			t.Errorf("row %d is %s #%d %s, want %s #%d %s", i, g.Actor, g.Nth, g.Kind, w.actor, w.nth, w.kind)
		}
		if (w.o < 0) != (g.Original == nil) || (g.Original != nil && g.Original.Action != w.o) {
			t.Errorf("row %d original side %+v, want %v", i, g.Original, w.o)
		}
		if (w.r < 0) != (g.Replay == nil) || (g.Replay != nil && (g.Replay.Action != w.r || g.Replay.Capture != nil)) {
			t.Errorf("row %d replay side %+v, want action %v with capture null", i, g.Replay, w.r)
		}
	}
}

// DRIVEN AND UNTIMED IS NOT NOT-DRIVEN (quill, coop r12.3/26-27). A nil side
// means two opposite things -- a step the run never drove, and a step it drove
// whose timing is unmeasured -- so each row carries which. The original's
// untimed step pairs with a replay that drove it untimed too; a step only the
// replay drove keeps OriginalDrove false.
func TestADrivenUntimedStepIsNotNotDriven(t *testing.T) {
	ms := time.Millisecond
	orig := []browser.StepCapture{{Actor: "dana", Action: "look", Kind: "navigate"}} // Timing nil: unmeasured
	repl := []browser.StepCapture{
		{Actor: "dana", Action: "look", Kind: "navigate"},
		{Actor: "dana", Action: "count", Kind: "read", Timing: timed(5*ms, 0, false)},
	}
	rows := SideBySide(orig, repl)
	if len(rows) != 2 {
		t.Fatalf("%d rows, want 2: %+v", len(rows), rows)
	}
	if r := rows[0]; !r.OriginalDrove || !r.ReplayDrove || r.Original != nil || r.Replay != nil {
		t.Errorf("a step both runs drove untimed reads drove=%v/%v, timing %v/%v; want driven both, timing null both",
			r.OriginalDrove, r.ReplayDrove, r.Original, r.Replay)
	}
	if r := rows[1]; r.OriginalDrove || !r.ReplayDrove {
		t.Errorf("a step only the replay drove reads drove=%v/%v, want false/true", r.OriginalDrove, r.ReplayDrove)
	}
}

// TWO EMPTY REPLAYS OF A RUN THAT FOUND SOMETHING ARE "none", NEVER "exactly"
// (quill, coop r12.6/28-29): the walk's findings are listed as lost and the
// cover says neither replay reproduced them. Beside it, the two cases that
// must NOT take that path: a walk that found nothing (two empties are then an
// exact reproduction, as Compare tests), and replays that did reproduce (the
// verdict is Compare's).
func TestTwoEmptyReplaysOfAFindingAreNone(t *testing.T) {
	walk := []FindingKey{fk("cap", "alice", 4)}
	off := ReproductionRun{Captured: false}
	on := ReproductionRun{Captured: true}
	r := CheckReplays(walk, off, on)
	if r.Verdict != wantNone || !reflect.DeepEqual(r.Lost, walk) ||
		r.Note != "neither replay reproduced the finding the walk reported" || !strings.HasPrefix(r.Latency, wantLikely) {
		t.Errorf("two empty replays of a finding read %+v", r)
	}
	if r := CheckReplays(nil, off, on); r.Verdict != wantExactly || r.Note != "" {
		t.Errorf("a walk with no finding and two empty replays read %+v", r)
	}
	// ONE replay found it and the other did not: that is a real difference
	// between the two -- Compare's "different", gained, latency named -- and
	// not "neither reproduced".
	r = CheckReplays(walk, off, ReproductionRun{Findings: walk, Captured: true})
	if r.Verdict != wantDifferent || r.Note != "" || len(r.Gained) != 1 {
		t.Errorf("one replay reproducing read %+v", r)
	}
	// And the other way: capture off found it, capture on did not -- lost,
	// which is the latency case the check exists to name.
	r = CheckReplays(walk, ReproductionRun{Findings: walk}, on)
	if r.Verdict != wantNone || r.Note != "" || len(r.Lost) != 1 || !strings.HasPrefix(r.Latency, wantLikely) {
		t.Errorf("only the capture-off replay reproducing read %+v", r)
	}
	both := []FindingKey{fk("cap", "alice", 4)}
	r = CheckReplays(walk, ReproductionRun{Findings: both}, ReproductionRun{Findings: both, Captured: true})
	if r.Verdict != wantExactly || r.Note != "" {
		t.Errorf("replays that reproduced read %+v", r)
	}
}

// THE COVER SAYS IT, as a whole line: a report whose reproduction is two empty
// replays of a finding reads "none -- neither replay reproduced the finding
// the walk reported" on its cover, and the lost finding beneath it.
func TestTheCoverSaysNeitherReplayReproduced(t *testing.T) {
	in := fixture()
	in.Steps = nil
	r := must(Build(in))
	rep := CheckReplays([]FindingKey{fk("cap", "alice", 4)}, ReproductionRun{}, ReproductionRun{Captured: true})
	r.Cover.Reproduction = &rep
	var page bytes.Buffer
	if err := Render(&page, r, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	want := "<tr><th>reproduction</th><td>none -- neither replay reproduced the finding the walk reported -- " +
		"capture latency is the likely variable: capture ran in at least one of the two runs, and a capture " +
		"delays every step it frames<br>lost: cap alice at 4</td></tr>"
	if !strings.Contains(page.String(), want) {
		t.Errorf("the cover does not read, whole:\n%s", want)
	}
}
