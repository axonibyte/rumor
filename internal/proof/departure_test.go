package proof

import (
	"fmt"
	"net"
	"strings"
	"testing"
)

// recTB records what a watched test would have reported, and holds its
// cleanups so a cell can run them at the moment it chooses -- after it has
// stopped the service, which is the case rumor#213 is about. It embeds
// testing.TB for the methods no cell reaches; a cell that called one of them
// would panic on the nil interface, which is louder than a silent default.
type recTB struct {
	testing.TB
	logs, errs, fatals []string
	cleanups           []func()
}

func (r *recTB) Helper()                   {}
func (r *recTB) Logf(f string, a ...any)   { r.logs = append(r.logs, fmt.Sprintf(f, a...)) }
func (r *recTB) Errorf(f string, a ...any) { r.errs = append(r.errs, fmt.Sprintf(f, a...)) }
func (r *recTB) Fatalf(f string, a ...any) { r.fatals = append(r.fatals, fmt.Sprintf(f, a...)) }
func (r *recTB) Cleanup(f func())          { r.cleanups = append(r.cleanups, f) }
func (r *recTB) runCleanups() {
	for i := len(r.cleanups) - 1; i >= 0; i-- {
		r.cleanups[i]()
	}
}

// liveService is a loopback listener standing in for a declared service.
func liveService(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	return l
}

// A SERVICE THAT STAYS IS RECORDED AT BOTH ENDS AND RAISES NOTHING. This is the
// control for the departure cell below: without it, a Watch that reported a
// departure on every run would pass that cell.
func TestAServiceThatStaysIsRecordedAtStartAndEndAndRaisesNothing(t *testing.T) {
	l := liveService(t)
	addr := l.Addr().String()
	r := &recTB{}
	Watch(r, "postgres", addr)
	r.runCleanups()
	if len(r.errs)+len(r.fatals) != 0 {
		t.Fatalf("a service reachable at both ends raised errors %q and fatals %q", r.errs, r.fatals)
	}
	var start, end int
	for _, l := range r.logs {
		if strings.HasPrefix(l, ServiceHead) && strings.Contains(l, addr) {
			if strings.Contains(l, "reachable at the start") {
				start++
			}
			if strings.Contains(l, "still reachable at the end") {
				end++
			}
		}
	}
	if start != 1 || end != 1 {
		t.Fatalf("want one %q line at the start and one at the end for %s; got %d and %d in %q",
			ServiceHead, addr, start, end, r.logs)
	}
}

// A SERVICE THAT LEAVES MID-RUN IS A DEPARTURE, NAMED AS ITSELF (rumor#213).
// On main's run at 553fea3 rumor-pg went down in the bass reboot while a
// postgres test ran, and the red read "the diagnosed walk exited 2, want 3":
// nothing said the database had gone. This cell stops the service between
// Watch and the end of the test, and requires an ERROR -- never a skip, never a
// pass -- whose text carries everything a reader of the raw record needs
// without any renderer: the head, the service, its address, and both times.
//
// THE PORT COULD BE RETAKEN between the close and the re-dial by another
// process, in which case the re-dial succeeds and this cell fails loudly; it
// cannot pass wrongly that way.
func TestAServiceThatLeavesMidRunIsADepartureNamedAsItself(t *testing.T) {
	l := liveService(t)
	addr := l.Addr().String()
	r := &recTB{}
	Watch(r, "postgres", addr)
	if err := l.Close(); err != nil {
		t.Fatalf("stopping the service: %v", err)
	}
	r.runCleanups()
	if len(r.fatals) != 0 {
		t.Fatalf("a departure must not be fatal at the end, it is reported as an error; got fatals %q", r.fatals)
	}
	if len(r.errs) != 1 {
		t.Fatalf("want exactly one error naming the departure; got %d: %q", len(r.errs), r.errs)
	}
	got := r.errs[0]
	for _, want := range []string{DepartureHead, "postgres", addr, "reachable at", "unreachable at"} {
		if !strings.Contains(got, want) {
			t.Errorf("the departure line lacks %q: %q", want, got)
		}
	}
	if !strings.HasPrefix(got, DepartureHead) {
		t.Errorf("the departure line must BEGIN with %q so a grep of the record finds it: %q", DepartureHead, got)
	}
}

// A SERVICE THAT WAS NEVER THERE IS NOT A DEPARTURE. A DSN pointing at nothing
// fails at the start, as it did before #213, and must not borrow the departure
// head: "it left" and "it was never reachable" are different faults, and a
// reader told the first would look for an outage that did not happen.
func TestAServiceUnreachableAtTheStartFailsAndIsNotADeparture(t *testing.T) {
	l := liveService(t)
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatalf("stopping the service: %v", err)
	}
	r := &recTB{}
	Watch(r, "postgres", addr)
	if len(r.fatals) != 1 {
		t.Fatalf("an unreachable service at the start must fail the test once; got fatals %q", r.fatals)
	}
	if strings.Contains(r.fatals[0], DepartureHead) {
		t.Fatalf("a service never reached must not be called a departure: %q", r.fatals[0])
	}
	if !strings.Contains(r.fatals[0], addr) || !strings.Contains(r.fatals[0], "at the start") {
		t.Fatalf("the start failure must name the address and say it was the start: %q", r.fatals[0])
	}
	if len(r.cleanups) != 0 {
		t.Fatalf("a watch that failed at the start registered %d end check(s); there is nothing to compare", len(r.cleanups))
	}
}
