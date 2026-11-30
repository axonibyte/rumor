package wire_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// waitingBrowser is a browser whose page never meets a wait: every flow stops
// at the same wait position. The walk retries a failed wait once, at the next
// step, and a second failure of the SAME wait is a `ui_timeout` -- so this is
// the shortest honest way to the ui_timeout path, and it needs no real page.
// It records each snapshot asked of it and writes the DOM file a real driver
// would, so the arm can check what the walk handed it.
type waitingBrowser struct {
	snaps  []string // the names asked for
	opened int      // watches handed out
	closed int      // watches the walk closed

	// plant has the watch hear one console error under EVERY flow, numbered by
	// the flow it was heard under, so an arm can tell which step a recorded
	// fault came from. refuse has the browser offer no watch at all.
	plant, refuse bool
	flows         int // flows driven
	faulted       int // the last flow a planted fault was heard under
}

func (b *waitingBrowser) Flow(_ context.Context, _, _, _ string, req wire.FlowRequest) (
	wire.FlowResponse, string, error) {
	b.flows++
	return wire.FlowResponse{Reached: 1, Stopped: wire.StopWait}, "#done read absent", nil
}

func (b *waitingBrowser) Read(context.Context, string, string, string, string, string) (string, int, bool, error) {
	return "", 0, false, nil
}

func (b *waitingBrowser) Snapshot(_ context.Context, _, _, dir, name string, _ bool) (string, error) {
	b.snaps = append(b.snaps, name)
	if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte("<html></html>"), 0o600); err != nil {
		return "", err
	}
	return name + ".html; screenshot not asked for", nil
}

// WatchFor is the stub half of issue 125's deliverable 1: the interface cannot
// compile without it on every implementation. This fixture is about the
// ui_timeout path and raises nothing on its page, so the watch it answers is
// QUIET AND NOT REFUSING -- the two are different facts and the walk reports
// them differently.
//
// THE CELLS ON THIS FIXTURE ARE plumb'S (coop r9/301): they built it at
// b4531f6, and this head takes only the lines that make it compile.
func (b *waitingBrowser) WatchFor(context.Context, string, string) (schedule.ActorWatch, error) {
	if b.refuse {
		return nil, errors.New("this fixture offers no BiDi")
	}
	b.opened++
	return quietWatch{b: b}, nil
}

// quietWatch hears nothing and closes clean, and tells its browser it was
// closed, so an arm can hold the walk to giving back what it opened.
type quietWatch struct{ b *waitingBrowser }

// Since hears nothing unless the browser plants. With plant, the first
// barrier after a flow hears that flow's numbered fault. The walk's opening
// barrier precedes the flow and so hears nothing new, which keeps the arm
// about the CLOSING answer, the one the walk records.
func (w quietWatch) Since(context.Context) ([]schedule.PageFault, error) {
	if w.b.plant && w.b.flows > w.b.faulted {
		w.b.faulted = w.b.flows
		return []schedule.PageFault{{Kind: "console",
			Text: fmt.Sprintf("planted under flow %d", w.b.flows)}}, nil
	}
	return nil, nil
}

func (w quietWatch) Close(context.Context) error {
	w.b.closed++
	return nil
}

// waitingWalk walks the fixture project with join_event as a browser-context
// flow whose wait never comes true, until a seed reaches the ui_timeout.
func waitingWalk(t *testing.T, br *waitingBrowser, dir string) (schedule.Record, uint64) {
	t.Helper()
	ctx := context.Background()
	sess, err := wire.Open(ctx, fakeSpawn(), 20*time.Second)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = sess.Close() }()
	p := walkProject(t)
	p.Actions[1].Context = "browser"
	p.Actions[1].Flow = []bindings.Step{{Step: "click", Target: "join"}, {Step: "wait", Until: "done"}}
	p.Roles = []bindings.Role{{Name: "member", Contexts: []string{"api", "browser"}}}
	for seed := uint64(1); seed <= 10; seed++ {
		// THE FLOW COUNT IS PER WALK, so an arm can compare it with the one
		// record it is handed; the watch tallies stay whole-test for S1's arm.
		br.flows, br.faulted = 0, 0
		rec, werr := schedule.Walk(ctx, p, sess, schedule.Browser{Driver: br, SnapshotDir: dir}, seed, 12, 1)
		if werr != nil {
			t.Fatalf("seed %d: %v", seed, werr)
		}
		if rec.Finding != nil && rec.Finding.Value == engine.FindingUITimedOut {
			return rec, seed
		}
	}
	t.Fatal("no seed in 1..10 reached a ui_timeout, so this arm never reached the call it is about")
	return schedule.Record{}, 0
}

// THE ui_timeout KEEPS ITS PAGE (issue 124's deliverable 2; the cell ibis owed
// me at coop rumor/2044). Deleting the call block in the walk's ui_timeout path
// survived all 43 packages while its sibling, the disagreement path, is killed
// by three arms; this is the arm that reaches it. The walk must ask the browser
// for exactly one snapshot, named seed-step-actor for the step the finding is
// recorded at, and that step must carry the sentence the browser answered.
func TestAUITimeoutKeepsThePageItTimedOutOn(t *testing.T) {
	br := &waitingBrowser{}
	dir := t.TempDir()
	rec, seed := waitingWalk(t, br, dir)

	var found *schedule.Step
	for i := range rec.Steps {
		if rec.Steps[i].Snapshot != "" {
			if found != nil {
				t.Fatalf("two steps carry a snapshot, %d and %d", found.N, rec.Steps[i].N)
			}
			found = &rec.Steps[i]
		}
	}
	if found == nil {
		t.Fatalf("a ui_timeout at step %d left no snapshot on any step", rec.FoundAt)
	}
	if found.N != rec.FoundAt {
		t.Fatalf("the snapshot is on step %d, the finding at step %d", found.N, rec.FoundAt)
	}
	want := fmt.Sprintf("%d-%d-%s", seed, rec.FoundAt, found.Actor)
	if len(br.snaps) != 1 || br.snaps[0] != want {
		t.Fatalf("the browser was asked for %v, want exactly [%s]", br.snaps, want)
	}
	if found.Snapshot != want+".html; screenshot not asked for" {
		t.Fatalf("the step carries %q, not the browser's sentence", found.Snapshot)
	}
	if _, err := os.Stat(filepath.Join(dir, want+".html")); err != nil {
		t.Fatalf("the page the step names is not in the directory: %v", err)
	}
}

// AND WITHOUT --snapshots THE SAME ui_timeout SAYS SO, asking the browser for
// nothing: the presence partner, so an arm that passed on a walk which never
// reached the call could not pass here too.
func TestAUITimeoutWithoutSnapshotsSaysThePageWasNotKept(t *testing.T) {
	br := &waitingBrowser{}
	rec, _ := waitingWalk(t, br, "")
	for _, st := range rec.Steps {
		if st.N == rec.FoundAt {
			if st.Snapshot != "snapshot not kept: no --snapshots" {
				t.Fatalf("the ui_timeout step carries %q, want it to say the page was not kept", st.Snapshot)
			}
			if len(br.snaps) != 0 {
				t.Fatalf("the browser was asked for %v with nowhere to write", br.snaps)
			}
			return
		}
	}
	t.Fatalf("no step is numbered %d, the finding's", rec.FoundAt)
}

// THE WALK GIVES BACK EVERY WATCH IT OPENED (issue 125's deliverable 1;
// quill's survivor S1 at coop r9/306). a47c88a's arms call
// Sessions.CloseWatches directly, so deleting the walk's own deferred call --
// its only production call site -- left every package green, and a real
// driver would have held one BiDi socket per actor per attempt open until the
// run exited. This arm goes through schedule.Walk itself. The PRECONDITION is
// asserted first, so a walk that opened no watch cannot pass by having
// nothing to close.
func TestTheWalkClosesEveryWatchItOpened(t *testing.T) {
	br := &waitingBrowser{}
	waitingWalk(t, br, "")
	if br.opened == 0 {
		t.Fatal("the walk opened no watch, so this arm has no subject: a browser actor walked and was never watched")
	}
	if br.closed != br.opened {
		t.Fatalf("the walk opened %d watch(es) and closed %d", br.opened, br.closed)
	}
}

// flowSteps is the record's browser-flow steps, in order: the steps whose
// action began a flow through the browser (walk.go's browser branch of drive).
func flowSteps(rec schedule.Record) []schedule.Step {
	var out []schedule.Step
	for _, st := range rec.Steps {
		if st.FlowBrowser {
			out = append(out, st)
		}
	}
	return out
}

// EVERY FLOW THE WALK DRIVES THROUGH THE BROWSER IS HEARD (issue 125's
// deliverables 1 and 2; the remainder ibis named at coop rumor/2106).
// 07ee2f6's arms build schedule.Walked directly, so `TakeHeard -> rec.Walked`
// was asserted by nothing. This walks schedule.Walk through a browser that
// hears one fault NUMBERED BY ITS FLOW under every flow, and the ui_timeout
// path drives TWO: the flow that stops at its wait, and its RESUME on the next
// draw, which is the one that times out. So the record must walk past one
// fault per flow driven, in flow order, the first at the flow's own step.
//
// WHAT IT FOUND WHEN FIRST RUN (coop r9/320): resumeFlow drives the browser
// with no barriers, so the resume's page was neither heard nor unheard --
// one entry for two flows, and the fault under the wait that timed out was
// the one lost. The resume's At is not pinned here: ibis ruled it at coop
// r9/328, and TestAResumesFaultIsStampedAtTheStepThatStopped holds it.
func TestEveryFlowTheWalkDrivesIsHeardInFlowOrder(t *testing.T) {
	br := &waitingBrowser{plant: true}
	rec, _ := waitingWalk(t, br, "")
	fs := flowSteps(rec)
	if len(fs) == 0 || br.flows < 2 {
		t.Fatalf("the precondition failed: %d flow step(s) and %d flow(s) driven; the ui_timeout "+
			"path drives a flow and its resume", len(fs), br.flows)
	}
	if rec.Finding == nil || rec.Finding.Value != engine.FindingUITimedOut {
		t.Fatalf("the stopper is %v, want the ui_timeout: a page_fault must not displace it", rec.Finding)
	}
	if len(rec.Walked) != br.flows {
		t.Fatalf("%d flow(s) were driven through the browser, each hearing one fault, and the record "+
			"walked past %d: a flow's page went unheard and unrecorded", br.flows, len(rec.Walked))
	}
	for i, w := range rec.Walked {
		want := fmt.Sprintf("planted under flow %d", i+1)
		if w.Finding.Value != engine.FindingPageFault || w.Finding.Overlay == nil ||
			!strings.Contains(w.Finding.Overlay.Reason, want) {
			t.Fatalf("entry %d is %+v, want a page_fault naming %q", i, w.Finding, want)
		}
		if i > 0 && w.At < rec.Walked[i-1].At {
			t.Fatalf("entry %d is at step %d, before entry %d at %d", i, w.At, i-1, rec.Walked[i-1].At)
		}
	}
	if first := rec.Walked[0]; first.At != fs[0].N || first.Actor != fs[0].Actor {
		t.Fatalf("the first flow's fault is at step %d as %q, want step %d as %q",
			first.At, first.Actor, fs[0].N, fs[0].Actor)
	}
	if len(rec.Unheard) != 0 {
		t.Fatalf("a watch that heard every flow left %v unheard", rec.Unheard)
	}
}

// A RESUME'S FAULT IS STAMPED AT THE STEP THAT STOPPED (N3, plumb's mutant at
// coop r9/327; ibis's ruling at r9/328, the cell owed since). resumeFlow draws
// nothing and takes no step slot: it updates the STOPPED step's record, so a
// fault heard under it belongs to the step a reader looks up -- rec.FoundAt,
// the step carrying the ui_timeout -- and not to the draw `n` that ran it.
//
// WHY THE FLOW-ORDER ARM CANNOT SEE IT: it pins the FIRST entry's step and
// that each entry is no earlier than the last, and `n` is LATER than the
// stopped step, so stamping the resume at `n` keeps the order and passes.
// This arm pins the resume's own entry, and says from the record itself which
// step stopped -- the one whose verdicts carry the finding -- rather than
// trusting FoundAt alone, so a walk that moved FoundAt with the stamp would
// fail here too.
func TestAResumesFaultIsStampedAtTheStepThatStopped(t *testing.T) {
	br := &waitingBrowser{plant: true}
	rec, _ := waitingWalk(t, br, "")
	if rec.Finding == nil || rec.Finding.Value != engine.FindingUITimedOut || br.flows < 2 {
		t.Fatalf("the precondition failed: stopper %v after %d flow(s); this arm needs the ui_timeout "+
			"path, which drives a flow and its resume", rec.Finding, br.flows)
	}
	var stopped *schedule.Step
	for i := range rec.Steps {
		for _, v := range rec.Steps[i].Verdicts {
			if v == rec.Finding.Says() {
				stopped = &rec.Steps[i]
			}
		}
	}
	if stopped == nil {
		t.Fatalf("no step carries the verdict %q, so the record does not say which step stopped",
			rec.Finding.Says())
	}
	if rec.FoundAt != stopped.N {
		t.Fatalf("FoundAt is %d and the step carrying the ui_timeout is %d", rec.FoundAt, stopped.N)
	}
	// THE RESUME IS THE LAST FLOW DRIVEN, and the fixture numbers each fault by
	// the flow it was heard under, so its entry is found by its words and not
	// by its position.
	want := fmt.Sprintf("planted under flow %d", br.flows)
	var resumed *schedule.Walked
	for i := range rec.Walked {
		if o := rec.Walked[i].Finding.Overlay; o != nil && strings.Contains(o.Reason, want) {
			resumed = &rec.Walked[i]
		}
	}
	if resumed == nil {
		t.Fatalf("no walked-past entry names %q, the fault heard under the resume: %+v", want, rec.Walked)
	}
	if resumed.At != stopped.N || resumed.Actor != stopped.Actor {
		t.Fatalf("the resume's fault is at step %d as %q, want the step that stopped, %d as %q: a "+
			"resume is not a draw and belongs to the step whose record it updates",
			resumed.At, resumed.Actor, stopped.N, stopped.Actor)
	}
}

// AND A BROWSER THAT CANNOT LISTEN LEAVES EVERY FLOW UNHEARD, the drain's
// other half (`TakeUnheard`, `u.At = n`): one entry per flow driven, with a
// reason, the first at the flow's own step, and nothing walked past.
func TestAWatchThatCannotListenLeavesEveryFlowUnheard(t *testing.T) {
	br := &waitingBrowser{refuse: true}
	rec, _ := waitingWalk(t, br, "")
	fs := flowSteps(rec)
	if len(fs) == 0 || br.flows < 2 {
		t.Fatalf("the precondition failed: %d flow step(s) and %d flow(s) driven", len(fs), br.flows)
	}
	if len(rec.Unheard) != br.flows {
		t.Fatalf("%d flow(s) could not be heard and the record says %d", br.flows, len(rec.Unheard))
	}
	for i, u := range rec.Unheard {
		if u.Why == "" {
			t.Fatalf("unheard entry %d gives no reason: %+v", i, u)
		}
	}
	if u := rec.Unheard[0]; u.At != fs[0].N || u.Actor != fs[0].Actor {
		t.Fatalf("the first unheard entry is %+v, want step %d as %q", u, fs[0].N, fs[0].Actor)
	}
	if len(rec.Walked) != 0 {
		t.Fatalf("a browser that heard nothing walked past %v", rec.Walked)
	}
}

// AND A QUIET PAGE LEAVES BOTH LISTS EMPTY: the presence partner, so neither
// arm above passes on a walk that fills them regardless.
func TestAQuietPageLeavesNothingWalkedPastAndNothingUnheard(t *testing.T) {
	br := &waitingBrowser{}
	rec, _ := waitingWalk(t, br, "")
	if len(flowSteps(rec)) == 0 {
		t.Fatal("the precondition failed: no browser-flow step, so the arm has no subject")
	}
	if len(rec.Walked) != 0 || len(rec.Unheard) != 0 {
		t.Fatalf("a quiet page recorded walked %v and unheard %v", rec.Walked, rec.Unheard)
	}
}

// scriptedBrowser answers each successive Flow call from a script, repeating
// its last answer once the script runs out. progressing() is the shape the
// first arm below needs: the drive stops at position 1, the first resume at
// position 2 (a later wait, which is progress and stays pending), and every
// resume after that at position 2 again -- the same wait failed twice, the
// ui_timeout. That is the only shape in which a step is drawn while a flow is
// still pending, which is what pendAt has to survive.
type scriptedBrowser struct {
	*waitingBrowser
	script []wire.FlowResponse
}

func (b *scriptedBrowser) Flow(_ context.Context, _, _, _ string, req wire.FlowRequest) (
	wire.FlowResponse, string, error) {
	b.flows++
	r := b.script[len(b.script)-1]
	if b.flows <= len(b.script) {
		r = b.script[b.flows-1]
	}
	return r, "#b read absent", nil
}

func waitAt(n int) wire.FlowResponse { return wire.FlowResponse{Reached: n, Stopped: wire.StopWait} }

// threeStepFlowWalk walks the fixture project with join_event as a
// browser-context flow of a click and two waits, through a fresh scripted
// browser per seed, and hands each finished record to keep, which says whether
// it is the record the arm is about. It returns the first kept record.
func threeStepFlowWalk(t *testing.T, script []wire.FlowResponse,
	keep func(schedule.Record, *scriptedBrowser) bool) (schedule.Record, *scriptedBrowser, uint64) {
	t.Helper()
	ctx := context.Background()
	sess, err := wire.Open(ctx, fakeSpawn(), 20*time.Second)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = sess.Close() }()
	p := walkProject(t)
	p.Actions[1].Context = "browser"
	p.Actions[1].Flow = []bindings.Step{{Step: "click", Target: "join"},
		{Step: "wait", Until: "a"}, {Step: "wait", Until: "b"}}
	p.Roles = []bindings.Role{{Name: "member", Contexts: []string{"api", "browser"}}}
	dir := t.TempDir()
	for seed := uint64(1); seed <= 60; seed++ {
		br := &scriptedBrowser{waitingBrowser: &waitingBrowser{}, script: script}
		rec, werr := schedule.Walk(ctx, p, sess, schedule.Browser{Driver: br, SnapshotDir: dir}, seed, 12, 1)
		if werr != nil {
			t.Fatalf("seed %d: %v", seed, werr)
		}
		if keep(rec, br) {
			return rec, br, seed
		}
	}
	t.Fatal("no seed in 1..60 reached the path this arm is about, so it never reached the code it tests")
	return schedule.Record{}, nil, 0
}

// assertTheTimeoutIsOnTheStoppedStep holds a ui_timeout record to the stopped
// step: the finding at its N, the verdict on it and on no other step, the
// resume's reached position on it and on no other step, and exactly one page
// asked of the browser, named for its actor.
func assertTheTimeoutIsOnTheStoppedStep(t *testing.T, rec schedule.Record, br *scriptedBrowser,
	seed uint64, stopped schedule.Step) {
	t.Helper()
	if rec.FoundAt != stopped.N {
		t.Fatalf("seed %d: the ui_timeout is at step %d; the flow stopped at step %d, and step %d "+
			"was only drawn while it was pending", seed, rec.FoundAt, stopped.N, rec.FoundAt)
	}
	for _, st := range rec.Steps {
		has := len(st.Verdicts) > 0 && st.Verdicts[len(st.Verdicts)-1] == rec.Finding.Says()
		if st.N == stopped.N {
			if !has {
				t.Fatalf("seed %d: the step whose flow stopped (%d) does not carry the ui_timeout verdict: %v",
					seed, st.N, st.Verdicts)
			}
			if st.FlowReached != 2 {
				t.Fatalf("seed %d: the stopped step reads reached %d, want 2, the wait that failed twice",
					seed, st.FlowReached)
			}
			continue
		}
		if has || st.Snapshot != "" || st.FlowReached == 2 {
			t.Fatalf("seed %d: step %d, drawn while the flow was pending, carries the resume's record "+
				"(verdict %v, snapshot %q, reached %d)", seed, st.N, has, st.Snapshot, st.FlowReached)
		}
	}
	want := fmt.Sprintf("%d-%d-%s", seed, stopped.N, stopped.Actor)
	if len(br.snaps) != 1 || br.snaps[0] != want {
		t.Fatalf("seed %d: the browser was asked for %v, want exactly [%s]: the page of the actor whose flow stopped",
			seed, br.snaps, want)
	}
}

func drewAfter(rec schedule.Record, n int) bool {
	for _, st := range rec.Steps {
		if st.N > n {
			return true
		}
	}
	return false
}

// A UI TIMEOUT AFTER A RESUME THAT GOT FURTHER LANDS ON THE STEP WHOSE FLOW
// STOPPED, not on the step drawn while it was pending (fable, coop r11/163;
// the finding at r11/162). pendAt's own doc says it is "where in rec.Steps
// the stopped step sits"; the walk set it to the NEWEST step whenever a flow
// was still pending, so after a resume that reached a later wait the next
// draw took pendAt, and the second failure put the verdict, FoundAt and the
// snapshot's actor on a step that never drove the flow.
//
// The PRECONDITION is asserted first: exactly three flows (the drive, the
// resume that progressed, the resume that failed the same wait), exactly one
// step that began a flow, and a step drawn after it -- without that draw the
// newest step IS the stopped step and the arm would pass on the defect.
func TestAUITimeoutAfterAResumeThatProgressedLandsOnTheStepWhoseFlowStopped(t *testing.T) {
	rec, br, seed := threeStepFlowWalk(t, []wire.FlowResponse{waitAt(1), waitAt(2), waitAt(2)},
		func(rec schedule.Record, br *scriptedBrowser) bool {
			fs := flowSteps(rec)
			return rec.Finding != nil && rec.Finding.Value == engine.FindingUITimedOut &&
				br.flows == 3 && len(fs) == 1 && drewAfter(rec, fs[0].N)
		})
	assertTheTimeoutIsOnTheStoppedStep(t, rec, br, seed, flowSteps(rec)[0])
}

// AND A FLOW THE PAGE REFUSED WHILE ANOTHER WAS PENDING DOES NOT TAKE pendAt:
// the qualifier in "a step whose own flow stopped AT A WAIT". A refused flow
// (StopStep) is a refusal, not a retry, and leaves the pending flow alone, so
// the step that drove it is not the stopped step. With the qualifier dropped
// -- pendAt moving for ANY stop -- the previous arm stays green, because its
// browser only ever answers a wait; this one drives a second flow that the
// page declines between the two resumes.
//
// THE PRECONDITION: four flows (the drive, the resume that progressed, a second
// drive the page refused, the resume that failed the same wait) and exactly two
// steps that began a flow, the second refused. "Refused" is read from the
// step's Refused reason and NOT from its FlowStopped: the defect this arm is
// about is a resume writing over the wrong step's record, FlowStopped
// included, so a precondition on FlowStopped turned the defect into "no seed
// reached the path" rather than a failure naming the step.
func TestAFlowRefusedWhileAnotherIsPendingDoesNotTakeTheTimeout(t *testing.T) {
	rec, br, seed := threeStepFlowWalk(t, []wire.FlowResponse{
		waitAt(1), waitAt(2), {Reached: 0, Stopped: wire.StopStep}, waitAt(2)},
		func(rec schedule.Record, br *scriptedBrowser) bool {
			fs := flowSteps(rec)
			return rec.Finding != nil && rec.Finding.Value == engine.FindingUITimedOut &&
				br.flows == 4 && len(fs) == 2 && fs[1].Refused != ""
		})
	assertTheTimeoutIsOnTheStoppedStep(t, rec, br, seed, flowSteps(rec)[0])
}

// THE WALK RESUMES THE STEP WHOSE OWN FLOW STOPPED AT A WAIT (rumor#191).
//
// WHY THIS ARM EXISTS AND WHY IT IS HERE. internal/schedule's own cell hands
// resumeTarget the disagreeing state directly, and says why: "the state it
// refuses cannot be produced by a walk" (flow_test.go). True today, and the
// coupling that makes it true is held by nothing but statement placement --
// `*pend = pendingFlow{...}` sits inside `case wire.StopWait:` with
// `step.FlowStopped = stopped` on the line above it, so the resume's guard ("a
// flow is pending") and the guard that sets pendAt ("this step's own flow
// stopped at a wait") agree only because both live in that case. Move either
// out and a walk produces pendAt -1.
//
// MEASURED, on v0.2.6 and again on main: dropping the FlowStopped write from
// that case leaves internal/schedule AND tests/schedule green, and fails three
// arms in this package incidentally, by whatever each happens to assert. This
// arm makes that failure NAMED: it pins the pairing itself, so the day the
// coupling breaks, one arm says which invariant went rather than three saying
// something else went.
//
// AND IT IS HERE RATHER THAN IN internal/schedule DELIBERATELY (rook, coop
// rumor/2482; fable /2483): a walk needs a session, five packages stand one up
// and internal/schedule is not among them, so putting the check beside the code
// would mean a second walk harness. The cost of that is real and the check is
// worth less than the duplication. #191's done-when was amended to say so.
//
// IT REUSES waitingWalk, which is the point: no new harness, and the arm rides
// the one path in the repo that already drives a flow to a wait and resumes it.
func TestTheWalkResumesTheStepWhoseOwnFlowStoppedAtAWait(t *testing.T) {
	br := &waitingBrowser{}
	rec, _ := waitingWalk(t, br, "")

	// THE STEP THAT STOPPED, found by the predicate that SETS pendAt. One, and
	// exactly one: two would mean the walk had a choice and this arm could not
	// say which it took.
	var stopped []int
	for i := range rec.Steps {
		if wire.Stop(rec.Steps[i].FlowStopped) == wire.StopWait {
			stopped = append(stopped, i)
		}
	}
	if len(stopped) != 1 {
		t.Fatalf("%d step(s) recorded a flow stopped at a wait, want exactly 1: "+
			"this arm pins which step the resume updates, and cannot with none or several", len(stopped))
	}
	at := stopped[0]

	// AND THE STEP THE RESUME UPDATED, found by its effect rather than by the
	// index -- reading pendAt back would be reading the walk's own variable and
	// would pass whatever it held. resumeFlow writes the resume's verdict onto
	// rec.Steps[pendAt] and sets rec.FoundAt from that step's N, so the finding's
	// position is where the resume landed.
	if rec.FoundAt != rec.Steps[at].N {
		t.Fatalf("the flow stopped at step %d and the resume landed on step %d: "+
			"the walk's two predicates disagree -- \"a flow is pending\" (the resume's guard) "+
			"and \"this step's own flow stopped at a wait\" (what sets pendAt)",
			rec.Steps[at].N, rec.FoundAt)
	}
	if len(rec.Steps[at].Verdicts) == 0 {
		t.Fatalf("step %d stopped at a wait and carries no verdict from the resume, "+
			"so nothing shows the resume reached it", rec.Steps[at].N)
	}

	// THE PRESENCE PARTNER, without which every assertion above passes on a walk
	// that never waited at all: the browser must actually have been driven to a
	// wait, and the walk must have found the ui_timeout it was driven into.
	if rec.Finding == nil {
		t.Fatal("the waiting walk produced no finding, so it never reached the resume this arm is about")
	}
	proof.Logf(t, "PROOF the walk stopped at a wait on step %d and resumed that same step, "+
		"the finding landing at %d with %d verdict(s)",
		rec.Steps[at].N, rec.FoundAt, len(rec.Steps[at].Verdicts))
}
