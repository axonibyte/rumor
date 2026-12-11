package wire_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// stamps is a Stamper that keeps every stamp, standing in for a
// browser.Recorder: the walk owes the recorder only its stamps.
type stamps struct {
	positions []int
	clocks    []*int64
}

func (s *stamps) Stamp(position int, clock *int64) {
	s.positions = append(s.positions, position)
	s.clocks = append(s.clocks, clock)
}

// stampedWalk walks the project once, attaching a transcript and a stamper
// when record is set and nothing when it is not.
func stampedWalk(t *testing.T, salt string, record bool) (schedule.Record, *wire.Transcript, *stamps) {
	t.Helper()
	ctx := context.Background()
	p := walkProject(t)
	p.Statute = countingStatute
	p.Observations = []bindings.Observation{{Name: "event", Source: wire.SourceDirect}}
	sess, err := wire.Open(ctx, fakeSpawn("--id-salt", salt), 20*time.Second)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = sess.Close() }()
	var br schedule.Browser
	var tr *wire.Transcript
	var st *stamps
	if record {
		tr, st = &wire.Transcript{}, &stamps{}
		sess.Transcribe(tr)
		br.Transcript, br.Recorder = tr, st
	}
	rec, err := schedule.Walk(ctx, p, sess, br, 20261023, 6, 1)
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	return rec, tr, st
}

// RECORDING CHANGES NOTHING THE WALK DOES (R12 d4c; rook, coop r12.4/1): one seed
// walked with a transcript and a stamper attached and once with neither takes
// the same steps and writes the same facts, ids and judgements. Stamping is
// the walk telling a recorder where it is, never a change to where it goes.
func TestStampingTheRecordersChangesNothingTheWalkDoes(t *testing.T) {
	bare, _, _ := stampedWalk(t, "stamp", false)
	recorded, tr, st := stampedWalk(t, "stamp", true)
	if len(st.positions) == 0 || len(tr.Snapshot()) == 0 {
		t.Fatalf("the recorded walk stamped %d time(s) and transcribed %d exchange(s): nothing was recorded, so the equality below would be vacuous",
			len(st.positions), len(tr.Snapshot()))
	}
	for name, pair := range map[string][2]any{
		"steps":      {bare.Steps, recorded.Steps},
		"facts":      {bare.Facts, recorded.Facts},
		"ids":        {bare.IDs, recorded.IDs},
		"judgements": {bare.Judgements, recorded.Judgements},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("the walk's %s differ with the recorders attached", name)
		}
	}
}

// EVERY EXCHANGE NAMES THE STEP IT WAS SENT IN, and that step's actor: the
// session knows neither, so the walk stamps the transcript before each step
// acts (R12 d4b's Exchange; d4c wires it).
func TestEveryExchangeNamesItsStep(t *testing.T) {
	rec, tr, _ := stampedWalk(t, "stamp", true)
	ex := tr.Snapshot()
	for i, e := range ex {
		if e.Step < 1 || e.Step > len(rec.Steps) {
			t.Errorf("exchange %d (%s) names step %d of a %d-step walk", i, e.Action, e.Step, len(rec.Steps))
			continue
		}
		if want := rec.Steps[e.Step-1].Actor; e.Actor != want {
			t.Errorf("exchange %d (%s) at step %d names %q; that step was %q's", i, e.Action, e.Step, e.Actor, want)
		}
	}
	proof.Logf(t, "PROOF %d exchange(s) over %d step(s), each naming its own step and actor", len(ex), len(rec.Steps))
}

// THE RECORDER IS STAMPED ONCE PER STEP THAT ACTS, with the ledger's last
// position BEFORE that step -- so a capture sorts after the previous step's
// facts and before its own -- and, in a run with no clock control, no clock.
// The positions never go back, and none reaches the end of the ledger, since
// every stamp precedes a step that then writes.
func TestTheRecorderIsStampedBeforeEachStepActs(t *testing.T) {
	rec, _, st := stampedWalk(t, "stamp", true)
	acted := 0
	for _, s := range rec.Steps {
		if s.Kind != "" {
			acted++
		}
	}
	if len(st.positions) != acted {
		t.Fatalf("the recorder was stamped %d time(s) for %d step(s) that acted", len(st.positions), acted)
	}
	last := rec.Facts[len(rec.Facts)-1].Position
	// THE EXACT POSITION, read from a second source: the walk seals at the
	// ledger's length just before observing, and observing appends nothing,
	// so the stamp before step k+1 is the seal step k's judgement recorded
	// (d4c's Judgements), and the first stamp is the empty ledger's 0. The
	// bound below alone saw a NEXT-position stamp only because each step here
	// writes one fact.
	if len(rec.Judgements) != acted {
		t.Fatalf("%d judgement(s) for %d step(s) that acted: the exact check below needs one per step", len(rec.Judgements), acted)
	}
	for i, pos := range st.positions {
		want := 0
		if i > 0 {
			want = rec.Judgements[i-1].Seal
		}
		if pos != want {
			t.Errorf("stamp %d is position %d; the ledger ended at %d before that step acted", i, pos, want)
		}
	}
	for i, pos := range st.positions {
		if i > 0 && pos < st.positions[i-1] {
			t.Errorf("stamp %d is position %d, before stamp %d's %d: a stamp never goes back", i, pos, i-1, st.positions[i-1])
		}
		if pos >= last {
			t.Errorf("stamp %d is position %d, at or past the ledger's end %d: it must precede the step's own facts", i, pos, last)
		}
		if st.clocks[i] != nil {
			t.Errorf("stamp %d carries clock %d in a run with no clock control", i, *st.clocks[i])
		}
	}
}
