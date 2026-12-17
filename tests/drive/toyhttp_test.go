package drive_test

import (
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// THE NAMED SET, THROUGH BOTH DRIVERS (quill, coop breakout-r13/5-8): each row,
// named by seed AND profile, finds a NON-EMPTY set through examples/toy's own
// adapter and the SAME set through `rumor drive http` (examples/toy-http);
// 66/settling finds nothing through both, the empty control. A row that stops
// finding fails BY NAME, before any comparison, so two empty sets can never
// agree for the arm. A promoted api-only row adds a line here.
//
// WHAT THIS DOES NOT PROVE (quill, coop r13.1/1): anything about the wire
// layer -- the wire protocol is in the path on both sides -- or the browser
// stage, which toy-http does not run.
func TestTheNamedSeedsFindTheSameThroughTheHTTPDriver(t *testing.T) {
	rows := []struct {
		seed, profile, steps string
		finds                bool
	}{
		{"2", "walking", "", true},
		{"40", "walking", "", true},
		{"12", "settling", "24", true},
		{"3", "expiring", "24", true},
		{"1", "dst-spring", "24", true},
		{"2", "dst-fall", "24", true},
		{"66", "settling", "24", false},
	}
	found := func(project string, r struct {
		seed, profile, steps string
		finds                bool
	}) (string, string, int) {
		args := []string{"run", filepath.Join("..", "..", "examples", project), "--seed", r.seed, "--profile", r.profile}
		if r.steps != "" {
			args = append(args, "--steps", r.steps)
		}
		out, errOut, code := run(t, args...)
		var lines []string
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "run: FOUND") {
				lines = append(lines, l)
			}
		}
		return strings.Join(lines, "\n"), errOut, code
	}
	same := 0
	for _, r := range rows {
		name := r.seed + "/" + r.profile
		viaAdapter, ea, ca := found("toy", r)
		viaHTTP, eh, ch := found("toy-http", r)
		if r.finds && viaAdapter == "" {
			t.Errorf("%s finds nothing through the toy's own adapter: this arm needs it to find, choose another row", name)
			continue
		}
		if !r.finds && (viaAdapter != "" || viaHTTP != "") {
			t.Errorf("%s, the empty control, found something: adapter %q, http %q", name, viaAdapter, viaHTTP)
			continue
		}
		if viaAdapter != viaHTTP || ca != ch {
			// THE STDERR OF EACH, so a run that ended in an error says which
			// error rather than reading as an empty finding (exit 2 with no
			// finding line was the first sight of this arm failing on d1b's
			// pre-flight, and said nothing about why).
			t.Errorf("%s: the toy's adapter found %q (exit %d), the http driver %q (exit %d)\nadapter stderr tail:\n%s\nhttp stderr tail:\n%s",
				name, viaAdapter, ca, viaHTTP, ch, tail(ea), tail(eh))
			continue
		}
		same++
	}
	proof.Logf(t, "PROOF %d of %d named rows find the same set through the http driver as through the toy's own adapter, 66/settling empty on both",
		same, len(rows))
}

// R13's PLANT IS CAUGHT BY THE NEW FEATURE AND BY NOTHING OLDER (the phase's
// rule; quill's gate condition at coop breakout-r13/5 item 3: no d1 clear
// until the adapter path is SHOWN to miss it). cmd/toy drops an EMPTY attendee
// list from list_attendees' 200 answer. One seed, one profile (`shaping`,
// identical in both projects), both drivers:
//
//   - THE PREMISE FIRST: seed 3 draws list_attendees through the toy's own
//     adapter, so the planted answer is reached on that path;
//   - the toy's adapter path finds NO shape -- it judges the status, and the
//     status is right;
//   - `rumor drive http` over toy-http finds exactly that plus ONE `shape` of
//     kind absent naming list_attendees and body.attendees, and every other
//     FOUND line equal.
//
// AND IT IS JUDGED PER ANSWER, NOT PER ACTION: seed 9 draws list_attendees
// twice and finds ONE shape, because one of its lists was not empty.
func TestR13sPlantIsCaughtByShapeAndMissedByTheAdapterPath(t *testing.T) {
	both := func(seed string) (string, string) {
		toy, _, _ := run(t, "run", filepath.Join("..", "..", "examples", "toy"), "--seed", seed, "--profile", "shaping", "--steps", "24")
		http, _, _ := run(t, "run", filepath.Join("..", "..", "examples", "toy-http"), "--seed", seed, "--profile", "shaping", "--steps", "24")
		return toy, http
	}
	lists := func(out string) int {
		n := 0
		for _, l := range strings.Split(out, "\n") {
			f := strings.Fields(l)
			if len(f) >= 4 && f[0] == "run:" && f[3] == "list_attendees" {
				n++
			}
		}
		return n
	}
	foundLines := func(out string, shape bool) []string {
		var l []string
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, "run: FOUND") && strings.HasPrefix(line, "run: FOUND shape") == shape {
				l = append(l, line)
			}
		}
		return l
	}

	toy, http := both("3")
	if lists(toy) == 0 {
		t.Fatalf("seed 3/shaping draws no list_attendees through the toy's adapter, so the plant is never reached:\n%s", toy)
	}
	if s := foundLines(toy, true); len(s) != 0 {
		t.Errorf("the toy's own adapter path reported a shape (%v): the plant must be invisible to it", s)
	}
	got := foundLines(http, true)
	if len(got) != 1 || !strings.Contains(got[0], "FOUND shape of kind absent") ||
		!strings.Contains(got[0], `list_attendees's answer carries no "body.attendees", which its shape declares as array`) {
		t.Errorf("the http driver found shapes %q, want exactly one, kind absent, naming list_attendees and body.attendees", got)
	}
	if a, b := strings.Join(foundLines(toy, false), "\n"), strings.Join(foundLines(http, false), "\n"); a != b {
		t.Errorf("beside the shape, the two paths found different things:\n toy  %q\n http %q", a, b)
	}

	toy9, http9 := both("9")
	if lists(http9) != 2 || len(foundLines(http9, true)) != 1 {
		t.Errorf("seed 9/shaping: %d list_attendees and %d shape(s) through the http driver, want 2 and 1 -- one list was not empty",
			lists(http9), len(foundLines(http9, true)))
	}
	if len(foundLines(toy9, true)) != 0 {
		t.Errorf("seed 9/shaping: the toy's adapter path reported a shape")
	}
	proof.Logf(t, "PROOF seed 3/shaping: the toy's adapter path drew list_attendees %d time(s) and found no shape; the http driver found %d shape(s), kind absent, everything else equal; seed 9 drew it twice and found one",
		lists(toy), len(got))
}

// tail is the last lines of a run's stderr, enough to name an error.
func tail(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > 12 {
		lines = lines[len(lines)-12:]
	}
	return strings.Join(lines, "\n")
}
