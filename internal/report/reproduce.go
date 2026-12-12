package report

import (
	"sort"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
)

// The reproduction check's verdicts (R12 d6, rumor#142): whether a replay of
// the run reproduced the original findings exactly, with a different set, or
// with none.
const (
	ReproducedExactly   = "exactly"
	ReproducedDifferent = "different"
	ReproducedNone      = "none"
)

// The cover's two sentences on latency. A difference is attributed to capture
// latency ONLY where capture ran: when neither run captured, latency cannot be
// the variable, and the cover says it was ruled out rather than guessing it.
const (
	LatencyLikely    = "capture latency is the likely variable: capture ran in at least one of the two runs, and a capture delays every step it frames"
	LatencyRuledOut  = "capture latency is ruled out: neither run captured, so the difference has another cause"
	latencyUnchecked = ""
)

// FindingKey is what identifies a finding across two runs of one seed: its
// rule, the actor it landed on, and the position it landed at.
type FindingKey struct {
	Rule     string `json:"rule"`
	Actor    string `json:"actor"`
	Position int    `json:"position"`
}

// MovedFinding is one finding both runs produced -- same rule, same actor --
// at a different position. The seed fixes the positions a run drives, so a
// finding that moved is the same finding observed at another moment: the clock
// is what changed (quill, coop r12.6/4).
type MovedFinding struct {
	Rule     string `json:"rule"`
	Actor    string `json:"actor"`
	Original int    `json:"original_position"`
	Replay   int    `json:"replay_position"`
}

// Reproduction is the cover's statement of a replay against the original run.
// Lost, Gained and Moved are always lists, empty when there is nothing in them,
// so "nothing lost" is said and never read off an absent field.
type Reproduction struct {
	Verdict string         `json:"verdict"`
	Lost    []FindingKey   `json:"lost"`
	Gained  []FindingKey   `json:"gained"`
	Moved   []MovedFinding `json:"moved"`
	// Latency is empty when the replay reproduced exactly, and otherwise one
	// of LatencyLikely or LatencyRuledOut.
	Latency string `json:"latency,omitempty"`
	// Note is a sentence the verdict alone cannot carry: NeitherReproduced
	// when the walk reported findings and neither replay found any. Empty
	// otherwise.
	Note string `json:"note,omitempty"`
}

// NeitherReproduced is the cover's sentence when the walk reported findings
// and BOTH replays found none: the reported trace reproduced nothing, which a
// verdict of "exactly" over two empty sets would hide (quill, coop
// r12.6/28-29).
const NeitherReproduced = "neither replay reproduced the finding the walk reported"

// CheckReplays is a diagnosis's reproduction check (R12 d6 part 3): the
// reported trace replayed twice, capture OFF and capture ON, and the two
// compared (coop r12.6/24-27). The walk's own findings are handed in beside
// them for ONE case Compare cannot see: two empty replays of a run that found
// something. Compare reads two empty sets as an exact reproduction -- right
// for operands that truly held nothing -- so here that case is "none", the
// walk's findings LOST, and the cover says neither replay reproduced them. It
// is the flaky finding a shrink preserved, where "exactly" would be worst.
func CheckReplays(walk []FindingKey, off, on ReproductionRun) Reproduction {
	if len(walk) > 0 && len(off.Findings) == 0 && len(on.Findings) == 0 {
		r := Reproduction{Verdict: ReproducedNone, Lost: expand(countKeys(walk)), Gained: []FindingKey{},
			Moved: []MovedFinding{}, Note: NeitherReproduced, Latency: LatencyRuledOut}
		if off.Captured || on.Captured {
			r.Latency = LatencyLikely
		}
		return r
	}
	return Compare(off, on)
}

// ReproductionRun is one side of the comparison: the findings a run produced
// and whether it captured. Captured is the run's own setting, not inferred
// from its frames.
type ReproductionRun struct {
	Findings []FindingKey
	Captured bool
}

// Compare states how replay reproduced original. A finding is matched first on
// its full key; what is left is paired as MOVED where a lost and a gained
// finding share rule and actor, nearest positions first in position order, so
// one finding observed a step later reads as moved rather than as one lost and
// one gained. What still matches nothing is lost or gained.
func Compare(original, replay ReproductionRun) Reproduction {
	r := Reproduction{Lost: []FindingKey{}, Gained: []FindingKey{}, Moved: []MovedFinding{}}
	left := countKeys(original.Findings)
	right := countKeys(replay.Findings)
	for k, n := range left {
		m := min(n, right[k])
		left[k] -= m
		right[k] -= m
	}
	lost := expand(left)
	gained := expand(right)

	type ra struct{ rule, actor string }
	byRA := map[ra][]int{}
	for i, g := range gained {
		byRA[ra{g.Rule, g.Actor}] = append(byRA[ra{g.Rule, g.Actor}], i)
	}
	takenG := make([]bool, len(gained))
	keptLost := []FindingKey{}
	for _, l := range lost {
		best := -1
		for _, gi := range byRA[ra{l.Rule, l.Actor}] {
			if takenG[gi] {
				continue
			}
			if best < 0 || absInt(gained[gi].Position-l.Position) < absInt(gained[best].Position-l.Position) {
				best = gi
			}
		}
		if best < 0 {
			keptLost = append(keptLost, l)
			continue
		}
		takenG[best] = true
		r.Moved = append(r.Moved, MovedFinding{Rule: l.Rule, Actor: l.Actor, Original: l.Position, Replay: gained[best].Position})
	}
	r.Lost = keptLost
	for i, g := range gained {
		if !takenG[i] {
			r.Gained = append(r.Gained, g)
		}
	}

	switch {
	case len(r.Lost) == 0 && len(r.Gained) == 0 && len(r.Moved) == 0:
		r.Verdict = ReproducedExactly
		r.Latency = latencyUnchecked
		return r
	case len(replay.Findings) == 0:
		r.Verdict = ReproducedNone
	default:
		r.Verdict = ReproducedDifferent
	}
	if original.Captured || replay.Captured {
		r.Latency = LatencyLikely
	} else {
		r.Latency = LatencyRuledOut
	}
	return r
}

func countKeys(ks []FindingKey) map[FindingKey]int {
	m := map[FindingKey]int{}
	for _, k := range ks {
		m[k]++
	}
	return m
}

// expand answers the keys left with a positive count, each as many times as
// counted, in a declared order so two runs of Compare never disagree.
func expand(m map[FindingKey]int) []FindingKey {
	out := []FindingKey{}
	for k, n := range m {
		for range n {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Position != b.Position {
			return a.Position < b.Position
		}
		if a.Actor != b.Actor {
			return a.Actor < b.Actor
		}
		return a.Rule < b.Rule
	})
	return out
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// TimingRow is one step's timing in the original run beside the replay's. A
// step is matched by actor and by its place among that actor's steps, which a
// replay of one seed drives in the same order; a step one run drove and the
// other did not has a null side, said and never zero.
type TimingRow struct {
	Actor    string              `json:"actor"`
	Nth      int                 `json:"nth"` // 1-based, among this actor's steps
	Action   string              `json:"action"`
	Kind     string              `json:"kind"`
	Original *browser.StepTiming `json:"original"`
	Replay   *browser.StepTiming `json:"replay"`

	// OriginalDrove and ReplayDrove say whether that run drove this step at
	// all. A nil side means two OPPOSITE things without them: a step the run
	// never drove, and a step it drove whose timing is unmeasured
	// (StepCapture.Timing: nil means unmeasured, never zero time). quill,
	// coop r12.3/26-27.
	OriginalDrove bool `json:"original_drove"`
	ReplayDrove   bool `json:"replay_drove"`
}

// SideBySide pairs the original run's captured steps with the replay's.
// Rows run in the original's order, then any step only the replay drove.
func SideBySide(original, replay []browser.StepCapture) []TimingRow {
	type key struct {
		actor string
		nth   int
	}
	keyed := func(steps []browser.StepCapture) ([]key, map[key]browser.StepCapture) {
		seen := map[string]int{}
		order := make([]key, 0, len(steps))
		at := make(map[key]browser.StepCapture, len(steps))
		for _, s := range steps {
			seen[s.Actor]++
			k := key{s.Actor, seen[s.Actor]}
			order = append(order, k)
			at[k] = s
		}
		return order, at
	}
	oOrder, oAt := keyed(original)
	rOrder, rAt := keyed(replay)
	rows := []TimingRow{}
	for _, k := range oOrder {
		o := oAt[k]
		row := TimingRow{Actor: k.actor, Nth: k.nth, Action: o.Action, Kind: o.Kind,
			Original: o.Timing, OriginalDrove: true}
		if r, ok := rAt[k]; ok {
			row.Replay, row.ReplayDrove = r.Timing, true
		}
		rows = append(rows, row)
	}
	for _, k := range rOrder {
		if _, ok := oAt[k]; ok {
			continue
		}
		r := rAt[k]
		rows = append(rows, TimingRow{Actor: k.actor, Nth: k.nth, Action: r.Action, Kind: r.Kind,
			Replay: r.Timing, ReplayDrove: true})
	}
	return rows
}

// Keys is a report's findings as the reproduction check keys them.
func Keys(fs []Finding) []FindingKey {
	out := make([]FindingKey, 0, len(fs))
	for _, f := range fs {
		out = append(out, FindingKey{Rule: f.Rule, Actor: f.Actor, Position: f.Position})
	}
	return out
}
