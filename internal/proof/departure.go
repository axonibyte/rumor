package proof

import (
	"net"
	"testing"
	"time"
)

// DepartureHead begins the line a test writes when a declared outside service
// was reachable at its start and is not at its end. It is a fixed head, as
// NotRunHead is, so the record carries a token a reader can grep for without
// any renderer: a local run, a log tail, or a gate that reads the -json.
const DepartureHead = "DEPARTURE: "

// ServiceHead begins the two lines that record a watched service's
// reachability at a test's start and end. They are logged on every run, so a
// passing record says the service was there at both ends rather than leaving
// that to be assumed.
const ServiceHead = "SERVICE: "

// dialBound is how long one reachability check may take. A refused port
// answers at once; this bounds only a host that does not answer at all.
const dialBound = 3 * time.Second

// Watch records that a declared outside service is reachable when a test
// starts, and checks again when it ends (rumor#213).
//
// WHY IT EXISTS: on main's run at 553fea3, rumor-pg went down in the bass
// reboot while a postgres test ran, and the red said "the diagnosed walk
// exited 2, want 3". Nothing in it said the database had left, so showing the
// change innocent took two more runs. A service that was reachable at the
// start and is not at the end is a DEPARTURE, reported as itself: it stays a
// failure -- the test's verdict is not one -- but it can never be read as the
// code's, and it is never a skip.
//
// IT TAKES host:port AND NEVER A DSN, so nothing it prints can carry a
// credential. Each caller extracts the address from its own DSN form.
//
// IT IS REACHABILITY, NOT AUTHENTICATION: a TCP connect, nothing more. A
// service that answers the port and refuses the login is the caller's own
// failure to report, as it was before this helper.
//
// A SERVICE UNREACHABLE AT THE START IS NOT A DEPARTURE. It fails the test
// there, under its own words, and registers no end check: there is nothing to
// compare, and "it left" told of a service that was never there would send a
// reader looking for an outage that did not happen.
func Watch(t testing.TB, name, addr string) {
	t.Helper()
	t0 := time.Now().UTC()
	if err := reach(addr); err != nil {
		t.Fatalf("%s at %s is not reachable at the start of this test (%s): %v",
			name, addr, stamp(t0), err)
		return
	}
	t.Logf("%s%s at %s reachable at the start, %s", ServiceHead, name, addr, stamp(t0))
	t.Cleanup(func() {
		t1 := time.Now().UTC()
		err := reach(addr)
		if err == nil {
			t.Logf("%s%s at %s still reachable at the end, %s", ServiceHead, name, addr, stamp(t1))
			return
		}
		t.Errorf("%s%s at %s left mid-run: reachable at %s, unreachable at %s (%v). "+
			"Any failure above may be this departure and not the code.",
			DepartureHead, name, addr, stamp(t0), stamp(t1), err)
	})
}

func reach(addr string) error {
	c, err := net.DialTimeout("tcp", addr, dialBound)
	if err != nil {
		return err
	}
	return c.Close()
}

func stamp(t time.Time) string { return t.Format("2006-01-02T15:04:05.000Z") }
