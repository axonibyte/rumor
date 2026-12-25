package shrink

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
)

// stallErr stands in for internal/browser.DriverBoundError: a runner fault that
// says so through the RunnerFault method, and is wrapped the way the walk wraps
// a driver error, so the test sees errors.As do the work and not the wording.
type stallErr struct{ call int }

func (e *stallErr) Error() string {
	return fmt.Sprintf("POST /session/x/element ran out of THE DRIVER'S OWN REQUEST BOUND of 30s (stall %d)", e.call)
}
func (e *stallErr) RunnerFault() bool { return true }

// stallingRequest is budgetRequest's world with one candidate -- the one
// replayed at the given length with nothing removed -- stalling `stalls`
// times before it answers.
func stallingRequest(at, stalls int) (Request, *fake, *int) {
	w := &world{needSteps: 4, needKinds: []string{"create_event"}, all: steps(12)}
	f := &fake{}
	left, calls := stalls, new(int)
	run := func(c context.Context, n int, without []string) (engine.Finding, []schedule.Step, error) {
		*calls++
		f.order = append(f.order, "replay")
		if n == at && len(without) == 0 && left > 0 {
			left--
			return engine.Finding{}, nil, fmt.Errorf("schedule: step 9: observing page_count (browser): %w",
				&stallErr{call: stalls - left})
		}
		return w.replay(c, n, without)
	}
	return Request{
		Seed: 42, Steps: steps(12), Kinds: []string{"create_event", "join_event", "leave_event"},
		Want: wantBug(), Provider: f, Checkpoint: cp, Replay: settledReplay(run),
	}, f, calls
}

// A CANDIDATE THAT STALLS ONCE IS NAMED, RETRIED ON A CLEAN WORLD, AND THE
// RETRY IS RECORDED -- and the shrink then reduces as it would have (rumor#188;
// fable, coop rumor/2391). The mutant this exists for is a SILENT retry: a
// green shrink that leaned on one and says nothing.
func TestARunnerFaultIsNamedThenRetriedOnceAndTheRetryIsRecorded(t *testing.T) {
	req, f, _ := stallingRequest(12, 1)
	res, err := Shrink(context.Background(), req)
	if err != nil {
		t.Fatalf("one stall on one candidate failed the whole shrink, the #188 defect: %v", err)
	}
	// THE STOP IS NAMED FIRST, with the runner's own words and the candidate.
	if len(res.Faults) != 2 {
		t.Fatalf("faults recorded %q, want the stop and then the retry", res.Faults)
	}
	if want := "shrink: runner fault on the 12-step candidate: POST /session/x/element ran out of THE DRIVER'S OWN REQUEST BOUND"; !strings.HasPrefix(res.Faults[0], want) {
		t.Errorf("first fault line %q, want it to begin %q", res.Faults[0], want)
	}
	if want := "shrink: retried the 12-step candidate after a driver-bound fault -- the retry completed"; res.Faults[1] != want {
		t.Errorf("second fault line %q, want %q", res.Faults[1], want)
	}
	// THE VERDICT IS RIGHT: the retry let the shrink finish its reduction.
	if res.RunnerStop != nil || !res.Stable || res.Reduction.Steps != 4 {
		t.Errorf("verdict: stop %v, stable %v, reduced to %d; want no stop, stable, 4 steps",
			res.RunnerStop, res.Stable, res.Reduction.Steps)
	}
	// AND STDOUT CARRIES BOTH LINES, ahead of the reduction they qualify.
	out := res.Render()
	i, j, k := strings.Index(out, "runner fault on"), strings.Index(out, "retried the 12-step"), strings.Index(out, "REDUCED")
	if i < 0 || j < i || k < j {
		t.Errorf("render did not name the stop, then the retry, then the reduction:\n%s", out)
	}
	// THE RETRY RAN ON A FRESHLY RESTORED WORLD: the stalled replay, then a
	// restore and a verify, then the retry -- never a replay straight onto the
	// world the stall left. The replays are in the order so the NEXT
	// candidate's restore cannot stand in for the retry's.
	const want = "restore,verify,replay,restore,verify,replay"
	if got := strings.Join(f.order, ","); !strings.HasPrefix(got, want) {
		t.Errorf("order began %.60s, want %s", got, want)
	}
}

// A SECOND STALL IS COULD NOT RUN, the shrink's own verdict on stdout and not
// an error, and never "NOT REDUCED": the candidate was never judged.
func TestARunnerFaultThatRecursOnItsRetryIsCouldNotRun(t *testing.T) {
	req, _, calls := stallingRequest(12, 2)
	res, err := Shrink(context.Background(), req)
	if err != nil {
		t.Fatalf("a twice-stalled candidate came back as an error, so stdout says nothing: %v", err)
	}
	if res.RunnerStop == nil {
		t.Fatalf("no runner stop; result %+v", res)
	}
	out := res.Render()
	if want := "shrink: COULD NOT RUN -- runner fault on the 12-step candidate: POST /session/x/element"; !strings.Contains(out, want) {
		t.Errorf("render lacks %q:\n%s", want, out)
	}
	if !strings.Contains(out, "-- the retry stalled too") {
		t.Errorf("render does not record the failed retry:\n%s", out)
	}
	if strings.Contains(out, "NOT REDUCED") || strings.Contains(out, "shrink: REDUCED") {
		t.Errorf("a candidate never judged was reported as a reduction verdict:\n%s", out)
	}
	if *calls != 2 {
		t.Errorf("replayed %d time(s), want exactly 2: the stall and ONE retry", *calls)
	}
}

// A RETRY IS NOT A CANDIDATE: a budget of one must not turn the runner's stall
// into a budget stop.
func TestARunnerRetryDoesNotSpendTheCandidateBudget(t *testing.T) {
	req, _, _ := stallingRequest(12, 1)
	req.MaxCandidates = 1
	res, err := Shrink(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Stable {
		t.Fatalf("the gate did not clear on its retry under a budget of one: %+v", res)
	}
	if res.Probes != 1 {
		t.Errorf("probes %d, want 1: the gate's retry spent the budget", res.Probes)
	}
}
