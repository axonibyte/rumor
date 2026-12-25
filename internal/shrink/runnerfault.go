package shrink

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// A RUNNER FAULT IS THE RUNNER'S, NOT THE CANDIDATE'S (rumor#188; fable's
// ruling at coop rumor/2391, in quill's order at /2390).
//
// One chromedriver call that ran out of its own request bound, in ONE
// candidate's replay, aborted a whole shrink: the run printed no shrink stanza,
// kept exit 3 because a finding outranks a shrink that errored, and left only
// stderr to say why. Two runs of one seed on one box then disagreed on stdout,
// decided by load and not by the trace (caught at hunt run 4 under
// internal/browser + tests/drive, 2026-12-25).
//
// THE RULING, in order: FIRST the fault is NAMED on stdout, unconditionally --
// "runner fault on <candidate>: <the driver's words>" -- whether or not a retry
// then works. THEN the candidate is retried ONCE on a freshly restored world,
// and the retry is RECORDED either way, so a green shrink that leaned on a
// retry says it did. A second stall stops the shrink as COULD NOT RUN, the
// shrink's own verdict, never "NOT REDUCED".

// runnerFault is what an error from the runner says about itself.
// internal/browser.DriverBoundError implements it; this package names no
// browser type, so the test is the method and never the wording.
type runnerFault interface {
	RunnerFault() bool
}

// faultWords is the runner's own sentence for the deepest runner fault in err,
// and whether there is one.
func faultWords(err error) (string, bool) {
	var rf runnerFault
	if !errors.As(err, &rf) || !rf.RunnerFault() {
		return "", false
	}
	if e, ok := rf.(error); ok {
		return e.Error(), true
	}
	return err.Error(), true
}

// RunnerStop is the shrink stopped by a runner fault that recurred on the one
// retry. It is a VERDICT the result carries, not an error the run reports as a
// failure: the candidate was never judged, so neither "reduced" nor "not
// reduced" is true of it.
type RunnerStop struct {
	Candidate string
	Words     string
}

func (s *RunnerStop) Error() string {
	return fmt.Sprintf("shrink: COULD NOT RUN -- runner fault on %s: %s", s.Candidate, s.Words)
}

// faultLog collects the lines a shrink owes stdout about runner faults, in the
// order they happened. It rides the context because Once is reached through
// Bisect and RemoveKinds as well as directly, and each must add to one record.
type faultLog struct {
	mu    sync.Mutex
	lines []string
}

type faultLogKey struct{}

// retryKey marks the one retry's context, so the candidate budget is not spent
// on a replay the runner forced: a budget of one stopping on a retry would
// turn a runner fault into a false budget stop.
type retryKey struct{}

// candidateKey carries a candidate's name from Shrink's replay wrapper to the
// Once that runs it, so a fault line can say WHICH candidate stalled.
type candidateKey struct{}

func withFaultLog(ctx context.Context) (context.Context, *faultLog) {
	l := &faultLog{}
	return context.WithValue(ctx, faultLogKey{}, l), l
}

func (l *faultLog) add(line string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, line)
}

func (l *faultLog) all() []string {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

func faultLogFrom(ctx context.Context) *faultLog {
	l, _ := ctx.Value(faultLogKey{}).(*faultLog)
	return l
}

func isRetry(ctx context.Context) bool {
	r, _ := ctx.Value(retryKey{}).(bool)
	return r
}

// candidateName is the name a fault line uses: the candidate's length, and the
// kinds it was run without, when any.
func candidateName(steps int, without []string) string {
	if len(without) == 0 {
		return fmt.Sprintf("the %d-step candidate", steps)
	}
	return fmt.Sprintf("the %d-step candidate without %s", steps, strings.Join(without, ", "))
}

// namedCandidate is the name candidateName recorded on ctx, or a placeholder
// for a replay Shrink did not route (a direct Once caller).
func namedCandidate(ctx context.Context) string {
	if n, ok := ctx.Value(candidateKey{}).(*string); ok && *n != "" {
		return *n
	}
	return "a candidate"
}
