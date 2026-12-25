package browser

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A SESSION THAT WOULD NOT CLOSE BECAUSE THE DRIVER STALLED IS STILL A RUNNER
// FAULT (rumor#188's sibling). A shrink resets the browser's sessions before
// every candidate, and the full suite caught a DELETE /session running out of
// the driver's bound there (tests/run, TestAShrinkUnderTheBrowserReplaysThroughIt,
// 2026-12-25): Reset formatted each failure with %v, so the DriverBoundError
// became text and internal/shrink could neither name it nor retry. Reset and
// Close must keep every failure in the chain, with the sentence unchanged.
func TestASessionThatWouldNotCloseOnADriverStallIsARunnerFault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			<-r.Context().Done() // the driver stops answering this one call
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	for _, c := range []struct {
		name string
		do   func(*Driver) error
	}{
		{"Reset", func(d *Driver) error { return d.Reset(context.Background()) }},
		{"Close", func(d *Driver) error { return d.Close(context.Background()) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := &Driver{base: srv.URL, http: &http.Client{Timeout: 150 * time.Millisecond},
				sessions: map[string]string{"admin_1": "s1"}, worlds: map[string]error{}, bidi: map[string]string{},
				exited: make(chan struct{})}
			err := c.do(d)
			if err == nil {
				t.Fatal("a DELETE the driver never answered closed cleanly")
			}
			const want = "1 session(s) would not close: admin_1 (s1): DELETE /session/s1 ran out of " +
				"THE DRIVER'S OWN REQUEST BOUND of 30s"
			if !strings.HasPrefix(err.Error(), want) {
				t.Errorf("the sentence moved:\n got %s\nwant it to begin %s", err.Error(), want)
			}
			var rf interface{ RunnerFault() bool }
			if !errors.As(err, &rf) || !rf.RunnerFault() {
				t.Errorf("%s's error hides the driver-bound fault from errors.As, so a shrink "+
					"cannot name or retry it: %s", c.name, err)
			}
			var be *DriverBoundError
			if errors.As(err, &be) && be.Path != "/session/s1" {
				t.Errorf("the fault reached is for %s, want /session/s1", be.Path)
			}
		})
	}
}
