package query_test

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// theStoreReads is the summary line's count of observations the engine read
// from the project's own store (cmd/rumor/run.go, R13 d2).
var theStoreReads = regexp.MustCompile(`(\d+) read from the store`)

// R13 d2, ARM 2: THE SAME FINDINGS THROUGH BOTH PATHS (wren, coop r13.2/1, on
// the model of tests/drive's TestTheNamedSeedsFindTheSameThroughTheHTTPDriver).
// Each row, named by seed AND profile, finds a NON-EMPTY set through
// examples/toy, where the adapter answers store_event_count, and the SAME set
// through examples/toy-store, where the engine reads it from the toy's sqlite
// store. 4/settling finds nothing through both, the empty control.
//
// WHAT IT PROVES, NARROWED BY THE PLANT (fable, coop r13.2/42; the limit is
// stated at the top of this package): faithfulness on walks with NO LEAVE BEFORE
// A STORE READ. cmd/toy's mirror keeps a leaver's row, so a walk that reads the
// store after a leave is arm 3's subject, not this arm's.
//
// IN THIS ORDER, so no comparison can pass vacuously:
//  1. a row meant to find that finds nothing through the adapter fails BY
//     NAME, before any comparison -- two empty sets never agree for the arm;
//  2. the toy-store run must have READ THE STORE (its summary's "N read from
//     the store" above zero) -- otherwise the two sides agree because the
//     store was never asked, which is the one way this arm could pass while
//     d2 did nothing;
//  3. only then are the FOUND lines and the exit codes compared.
//
// WHAT THIS DOES NOT PROVE: that the store and the adapter agree on an
// observation this toy has no row for, or anything about postgres (arm 4).
func TestTheNamedSeedsFindTheSameThroughTheStore(t *testing.T) {
	rows := []struct {
		seed, profile, steps string
		finds                bool
	}{
		{"2", "walking", "", true},
		{"40", "walking", "", true},
		{"12", "settling", "24", true},
		{"3", "expiring", "24", true},
		// THE ROW THAT SEES THE STORE'S VALUE, not only that it was read. The
		// rows above agree whatever number the store answers: a mutant whose
		// query counted EVERY event's attendees left all of them green, because
		// their walks hold joins on one event. MEASURED 2026-12-25 over seeds
		// 1-40 under walking and settling at 30 steps: 35/settling was the only
		// one of 80 runs where that wrong count moved a finding (step 14 -> 12).
		// It is here so a store answering the wrong number cannot pass this arm.
		// IT IS THE ONLY ROW THAT KILLS THAT MUTANT: delete it to shorten this
		// table and the wrong-count store passes again, in silence (quill, coop
		// r13.2/33, after teardown5xx_test.go's GET row).
		{"35", "settling", "30", true},
		// NOT 1/dst-spring OR 2/dst-fall, which tests/drive's http arm carries:
		// MEASURED 2026-12-25, their toy-store walks read the store 0 times --
		// neither observes store_event_count -- and this arm's own presence check
		// refused both by name. A row that never asks the store cannot test the
		// store path, so it would agree with the adapter for that reason alone.
		// The reason covers exactly those two; any other row reading the store 0
		// times is refused the same way.
		//
		// THE EMPTY CONTROL IS 4/settling, NOT 66/settling. 66 was this arm's
		// control until arm 3's plant made its store read FIND (coop r13.2/40):
		// its walk leaves an event and then reads the store, so it moved to arm 3
		// as that arm's catching row. 4/settling was MEASURED 2026-12-25 to hold
		// no leave, find nothing through both, and read the store 9 times -- and
		// the control ASSERTS its walk holds no leave below, so a later seed or
		// weight change that puts one back fails by name instead of silently
		// turning this into a control of nothing (quill r13.2/41).
		{"4", "settling", "24", false},
	}
	runRow := func(project, store, seed, profile, steps string) (found string, out, errOut string, code int) {
		args := []string{"run", filepath.Join("..", "..", "examples", project), "--seed", seed, "--profile", profile}
		if steps != "" {
			args = append(args, "--steps", steps)
		}
		out, errOut, code = run(t, store, args...)
		var lines []string
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "run: FOUND") {
				lines = append(lines, l)
			}
		}
		return strings.Join(lines, "\n"), out, errOut, code
	}
	same := 0
	for _, r := range rows {
		name := r.seed + "/" + r.profile
		viaAdapter, outA, ea, ca := runRow("toy", "", r.seed, r.profile, r.steps)
		store := filepath.Join(t.TempDir(), "mirror.db")
		viaStore, outS, es, cs := runRow("toy-store", store, r.seed, r.profile, r.steps)
		if r.finds && viaAdapter == "" {
			t.Errorf("%s finds nothing through the toy's adapter: this arm needs it to find, choose another row\nadapter stderr tail:\n%s",
				name, tail(ea))
			continue
		}
		m := theStoreReads.FindStringSubmatch(outS)
		if m == nil {
			t.Errorf("%s: the toy-store run printed no store-read count, so whether it read the store is unknown\nstore stderr tail:\n%s",
				name, tail(es))
			continue
		}
		if n, _ := strconv.Atoi(m[1]); n == 0 {
			t.Errorf("%s: the toy-store run read the store 0 times, so its agreement with the adapter would be "+
				"the store never being asked: choose a row that observes store_event_count\nstore stderr tail:\n%s",
				name, tail(es))
			continue
		}
		if !r.finds && (aLeaveStep.MatchString(outA) || aLeaveStep.MatchString(outS)) {
			t.Errorf("%s, the empty control, now holds a leave_event step: with arm 3's plant permanent, a leave "+
				"before a store read makes the store find, so this row no longer controls the claim -- choose a "+
				"control whose walk holds no leave", name)
			continue
		}
		if !r.finds && (viaAdapter != "" || viaStore != "") {
			t.Errorf("%s, the empty control, found something: adapter %q, store %q", name, viaAdapter, viaStore)
			continue
		}
		if viaAdapter != viaStore || ca != cs {
			t.Errorf("%s: the toy's adapter found %q (exit %d), the store %q (exit %d)\nadapter stderr tail:\n%s\nstore stderr tail:\n%s",
				name, viaAdapter, ca, viaStore, cs, tail(ea), tail(es))
			continue
		}
		same++
	}
	proof.Logf(t, "PROOF %d of %d named rows find the same set through the store as through the toy's adapter, each having read the store, 4/settling empty and leave-free on both",
		same, len(rows))
}
