package proof

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// runnerFault stands in for internal/browser's DriverBoundError, which this
// package cannot import: anything that reports itself a runner fault.
type runnerFault struct{ yes bool }

func (e runnerFault) Error() string     { return "POST /session ran out of the driver's bound" }
func (e runnerFault) RunnerFault() bool { return e.yes }

// THE BOX IS NAMED ONLY BESIDE A RUNNER FAULT (rumor#222, fable at coop
// rumor/2758). Two binaries sharing no code failed on the driver's own bound
// in the same second; the subject is what the box did then, so a cell that
// fails on such a fault prints the box's state at that second. Rows: a runner
// fault, also when wrapped, gets the box; one that declines (RunnerFault
// false), a plain error and nil get nothing -- the decline row kills a matcher
// that keyed on the type alone.
func TestTheBoxIsNamedOnlyBesideARunnerFault(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want bool
	}{
		{"a runner fault", runnerFault{yes: true}, true},
		{"a wrapped runner fault", fmt.Errorf("opening the report: %w", runnerFault{yes: true}), true},
		{"a fault that declines", runnerFault{yes: false}, false},
		{"a plain error", errors.New("the page refused"), false},
		{"no error", nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := AtRunnerFault(c.err)
			if (got != "") != c.want {
				t.Errorf("AtRunnerFault gave %q, want the box: %t", got, c.want)
			}
		})
	}
}

// THE BOX'S STATE CARRIES ALL THREE FIGURES fable named: the second, the load
// and the process count this jail sees.
func TestTheBoxNamesTheSecondTheLoadAndTheProcessCount(t *testing.T) {
	got := Box()
	if !regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ`).MatchString(got) {
		t.Errorf("the box state carries no UTC second: %q", got)
	}
	for _, want := range []string{"load", "processes"} {
		if !strings.Contains(got, want) {
			t.Errorf("the box state lacks %q: %q", want, got)
		}
	}
}
