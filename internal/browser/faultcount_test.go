package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// THE DRIVER COUNTS EVERY RUNNER FAULT IT RETURNS, AND NOTHING ELSE (fable's
// ruling at coop rumor/2529). The count is the independent witness a shrink's
// printed fault line is checked against, so it must rise for exactly the calls
// whose error says RunnerFault() and stay put for every other answer -- the
// rows that must NOT count are half the claim, as in the teardown table this
// mirrors. Each row is a real call against a server, so the count is read off
// what call() returned and not set by hand.
func TestTheDriverCountsExactlyTheRunnerFaultsItReturns(t *testing.T) {
	for _, c := range []struct {
		name, method, path string
		code               int
		want               int
	}{
		{"a teardown answered 500 counts", http.MethodDelete, "/session/s1", 500, 1},
		{"a teardown answered 503 counts", http.MethodDelete, "/session/s1", 503, 1},
		{"a teardown answered 404 does not: the session was already gone", http.MethodDelete, "/session/s1", 404, 0},
		{"a click answered 500 does not: not a runner fault", http.MethodPost, "/session/s1/element", 500, 0},
		{"a call that succeeded does not", http.MethodGet, "/session/s1/url", 200, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.code)
				_, _ = fmt.Fprint(w, `{"value":{"error":"unknown error","message":"cannot kill Chrome"}}`)
			}))
			defer srv.Close()
			d := &Driver{base: srv.URL, http: &http.Client{Timeout: 5 * time.Second}}
			_ = d.call(context.Background(), c.method, c.path, nil, nil)
			if got := d.RunnerFaults(); got != c.want {
				t.Errorf("RunnerFaults() = %d after one %s %s answered %d, want %d", got, c.method, c.path, c.code, c.want)
			}
		})
	}

	// THE DRIVER'S OWN REQUEST BOUND, the fault that broke the diagnosis arm
	// on 12-26: a call the driver never answers inside the client's bound comes
	// back a DriverBoundError, which is a runner fault and must count.
	t.Run("a call that ran out of the driver's own bound counts", func(t *testing.T) {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-release
		}))
		defer srv.Close()
		defer close(release)
		d := &Driver{base: srv.URL, http: &http.Client{Timeout: 50 * time.Millisecond}}
		err := d.call(context.Background(), http.MethodPost, "/session/s1/url", nil, nil)
		if _, ok := err.(*DriverBoundError); !ok {
			t.Fatalf("an unanswered call did not come back as a DriverBoundError, so this row tests nothing: %T %v", err, err)
		}
		if got := d.RunnerFaults(); got != 1 {
			t.Errorf("RunnerFaults() = %d after the driver's bound ran out, want 1", got)
		}
	})

	// AND IT ACCUMULATES, because the shrink reads it as a difference across
	// its candidates: two faults are two.
	t.Run("two runner faults count two", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(500)
		}))
		defer srv.Close()
		d := &Driver{base: srv.URL, http: &http.Client{Timeout: 5 * time.Second}}
		_ = d.call(context.Background(), http.MethodDelete, "/session/s1", nil, nil)
		_ = d.call(context.Background(), http.MethodPost, "/session/s1/element", nil, nil)
		_ = d.call(context.Background(), http.MethodDelete, "/session/s2", nil, nil)
		if got := d.RunnerFaults(); got != 2 {
			t.Errorf("RunnerFaults() = %d after two teardown 500s and one click 500, want 2", got)
		}
	})
}
