package query_test

import (
	"database/sql"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"

	_ "modernc.org/sqlite" // registers "sqlite", to read the toy's store mirror
)

// aLeaveStep is a walk's printed leave_event step.
var aLeaveStep = regexp.MustCompile(`(?m)^run: +\d+ .* leave_event `)

// R13 d2, ARM 3: THE PLANT IS CAUGHT BY THE STORE READ AND MISSED BY TODAY'S
// PATH, both halves in one arm (wren, coop r13.2/1; the plant at r13.2/36, built
// on fable's /38 and placed by /42). cmd/toy's store mirror never deletes a
// leaver's attendee row, so after a leave the store counts the leaver and the
// toy's own direct answer (handleStore, len of the attendee list) does not.
//
// 66/settling IS THE ROW because the plant found it unasked: it was arm 2's
// empty control until the plant made its store read find (r13.2/40). In order:
//  1. THE PREMISE: the walk holds a leave, or the plant was never reached;
//  2. THE MISS, asserted and not inferred (wren r13/66 (c)): examples/toy,
//     where the adapter answers store_event_count, finds nothing;
//  3. THE CATCH: examples/toy-store, where the engine reads the store, finds;
//  4. THE WITNESS IN THE STORE (quill r13.2/37): after the run some event has
//     MORE attendee rows than the API's own count. A join keeps the two equal
//     and a delete-event clears its rows, so only the skipped leave makes rows
//     exceed the count -- and a mirror healed by a rebuild between the leave and
//     the read would fail HERE by name instead of passing off a clean store.
func TestThePlantIsCaughtByTheStoreAndMissedByTheAdapter(t *testing.T) {
	const seed, profile, steps = "66", "settling", "24"
	args := func(project string) []string {
		return []string{"run", filepath.Join("..", "..", "examples", project), "--seed", seed, "--profile", profile, "--steps", steps}
	}
	found := func(out string) string {
		var lines []string
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "run: FOUND") {
				lines = append(lines, l)
			}
		}
		return strings.Join(lines, "\n")
	}

	store := filepath.Join(t.TempDir(), "mirror.db")
	outS, errS, codeS := run(t, store, args("toy-store")...)
	if !aLeaveStep.MatchString(outS) {
		t.Fatalf("PRECONDITION: %s/%s's walk through toy-store holds no leave_event, so the plant was never reached\nstderr tail:\n%s",
			seed, profile, tail(errS))
	}

	outA, errA, codeA := run(t, "", args("toy")...)
	// THE MISS NEEDS ITS OWN PREMISE (fable's spec read, coop r13.2/76). The
	// leave was asserted on the store run only, so an adapter walk that ended
	// before its leave -- a shorter walk, a changed weight -- would find nothing
	// for that reason and pass the miss vacuously. The miss means "the adapter
	// walked past the plant and did not see it" only if its walk holds the leave.
	if !aLeaveStep.MatchString(outA) {
		t.Fatalf("PRECONDITION: %s/%s's walk through the toy's adapter holds no leave_event, so its miss below "+
			"would hold for want of reaching the plant\nadapter stderr tail:\n%s", seed, profile, tail(errA))
	}
	if f := found(outA); f != "" || codeA != 0 {
		t.Errorf("THE MISS DID NOT HOLD: through the toy's adapter %s/%s found %q (exit %d); the plant is meant to be "+
			"invisible on today's path\nadapter stderr tail:\n%s", seed, profile, f, codeA, tail(errA))
	}
	if f := found(outS); f == "" || codeS != 3 {
		t.Errorf("THE CATCH DID NOT HOLD: through the store %s/%s found %q (exit %d), want a finding\nstore stderr tail:\n%s",
			seed, profile, f, codeS, tail(errS))
	}

	db, err := sql.Open("sqlite", store)
	if err != nil {
		t.Fatalf("opening the store %s: %v", store, err)
	}
	defer func() { _ = db.Close() }()
	var events int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&events); err != nil || events == 0 {
		t.Fatalf("PRECONDITION: the store holds %d event row(s) (%v), so no excess below would be an empty store", events, err)
	}
	var excess int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events e
		WHERE (SELECT COUNT(*) FROM attendees a WHERE a.event_id = e.id) > e.count`).Scan(&excess); err != nil {
		t.Fatalf("reading the store for the leaver's row: %v", err)
	}
	if excess == 0 {
		t.Errorf("THE WITNESS IS GONE: no event in the store holds more attendee rows than its API count, so the leaver's " +
			"row is not there at the read -- a mirror rebuilt since the leave passes off a clean store")
	}
	proof.Logf(t, "PROOF %s/%s holds a leave; the adapter finds nothing (exit %d), the store finds (exit %d), and %d event(s) in the store keep a leaver's row",
		seed, profile, codeA, codeS, excess)
}
