package main

import "testing"

// counts is a driverCounts whose figures the cell chooses.
type counts struct{ opened, faults int }

func (c counts) Opened() int       { return c.opened }
func (c counts) RunnerFaults() int { return c.faults }

// THE SHRINK'S COUNT LINE PRINTS THE DRIVER'S OWN DELTAS (fable's ruling at coop
// rumor/2556; the seam above the subtraction is quill's, /2558). v0.2.17 shipped
// this line with no cell: a count pinned to 0 survived the live arms (quill's M1,
// /2535). Each row hands in a driver's lifetime figures and the figures from
// before the shrink, and the line must carry exactly the difference -- so a
// pinned count, a reversed subtraction and swapped figures each fail here.
//
// WHAT THIS DOES NOT PROVE: that a real runner fault reaches the driver's
// counter during a shrink. That half is internal/browser's
// TestTheDriverCountsExactlyTheRunnerFaultsItReturns, against a real call; no
// cell drives a faulted shrink end to end, since nothing in the tree can force
// a chromedriver stall through cmd/rumor.
func TestTheShrinkLinePrintsTheDriversOwnDeltas(t *testing.T) {
	for _, c := range []struct {
		name                       string
		now                        counts
		openedBefore, faultsBefore int
		want                       string
	}{
		{"faults above zero, against a non-zero before", counts{opened: 20, faults: 3}, 1, 1,
			"shrink: replayed through the browser, 19 session(s) opened, fresh for every candidate, and 2 runner fault(s) returned by the driver\n"},
		{"a clean shrink: no fault since before", counts{opened: 27, faults: 4}, 0, 4,
			"shrink: replayed through the browser, 27 session(s) opened, fresh for every candidate, and 0 runner fault(s) returned by the driver\n"},
		{"sessions and faults that differ, so a swap shows", counts{opened: 9, faults: 5}, 2, 0,
			"shrink: replayed through the browser, 7 session(s) opened, fresh for every candidate, and 5 runner fault(s) returned by the driver\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := sessionsLine(c.now, c.openedBefore, c.faultsBefore); got != c.want {
				t.Errorf("sessionsLine printed\n %q\nwant\n %q", got, c.want)
			}
		})
	}
}
