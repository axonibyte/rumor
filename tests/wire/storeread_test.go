package wire_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// fakeStore answers every read with one scripted reading and records what it
// was asked. It stands in for internal/store at the walk's seam, which is an
// interface so the walk carries no driver; internal/store's own cells hold
// the driver.
type fakeStore struct {
	value   any
	missing bool
	err     error
	names   []string
}

func (f *fakeStore) Read(_ context.Context, name string, _ bindings.QuerySpec, _ map[string]any) (any, bool, error) {
	f.names = append(f.names, name)
	return f.value, f.missing, f.err
}

// storeWalk walks the judged fixture with one direct observation that DECLARES
// its statement, through br, and returns the record and the walk's error.
func storeWalk(t *testing.T, br schedule.Browser, query bool) (schedule.Record, error) {
	t.Helper()
	ctx := context.Background()
	p := walkProject(t)
	p.Statute = countingStatute
	o := bindings.Observation{Name: "event", Source: wire.SourceDirect}
	if query {
		o.Query = &bindings.QuerySpec{SQL: "SELECT count(*) FROM attendance", Returns: "number"}
	}
	p.Observations = []bindings.Observation{o}
	sess, err := wire.Open(ctx, fakeSpawn("--id-salt", "store"), 20*time.Second)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = sess.Close() }()
	return schedule.Walk(ctx, p, sess, br, 20261023, 6, 1)
}

// A DIRECT OBSERVATION THAT DECLARES ITS STATEMENT IS READ FROM THE STORE, AND
// THE STORE'S READING IS WHAT THE STATUTE JUDGES (R13 d2). Two oracles: the
// store was asked, by the observation's name; and every judgement's check
// carries the store's value. The CONTRAST row walks the same fixture with no
// query, through the adapter, and requires its values to differ from the
// store's -- without it, a store answer that happened to equal the adapter's
// would prove nothing about which oracle the check read.
func TestADeclaredQueryIsReadFromTheStoreAndJudged(t *testing.T) {
	const sentinel = 4242
	fs := &fakeStore{value: sentinel}
	rec, err := storeWalk(t, schedule.Browser{Store: fs}, true)
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if len(fs.names) == 0 || len(rec.Judgements) == 0 {
		t.Fatalf("the store was asked %d time(s) and %d judgement(s) were kept: the walk never reached the read",
			len(fs.names), len(rec.Judgements))
	}
	for _, n := range fs.names {
		if n != "event" {
			t.Fatalf("the store was asked for %q, want the observation's name %q", n, "event")
		}
	}
	for i, j := range rec.Judgements {
		if j.Check.Value != sentinel {
			t.Fatalf("judgement %d judged %#v (%T); the store answered %d", i, j.Check.Value, j.Check.Value, sentinel)
		}
	}
	plain, err := storeWalk(t, schedule.Browser{}, false)
	if err != nil {
		t.Fatalf("the contrast walk: %v", err)
	}
	for i, j := range plain.Judgements {
		if j.Check.Value == sentinel {
			t.Fatalf("the adapter's judgement %d also read %d, so the store's value is not distinguishable from it", i, sentinel)
		}
	}
}

// NO ROW READS `missing`, the value a statute compares -- the store's "missing"
// flag goes through the walk's one place that spells the word.
func TestAStoreAnswerOfNoRowIsJudgedAsMissing(t *testing.T) {
	rec, err := storeWalk(t, schedule.Browser{Store: &fakeStore{missing: true}}, true)
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if len(rec.Judgements) == 0 {
		t.Fatal("no judgement was kept")
	}
	for i, j := range rec.Judgements {
		if j.Check.Value != wire.ValueMissing {
			t.Fatalf("judgement %d judged %#v; no row is %q", i, j.Check.Value, wire.ValueMissing)
		}
	}
}

// A DECLARED STATEMENT WITH NO STORE STOPS THE WALK BY NAME, and a store
// error stops it naming the store -- never a reading, and never the adapter
// asked instead.
func TestAQueryWithNoStoreAndAStoreErrorEachStopTheWalkByName(t *testing.T) {
	_, err := storeWalk(t, schedule.Browser{}, true)
	if err == nil || !strings.Contains(err.Error(), "declares no [store]") {
		t.Fatalf("a declared query with no store gave %v; want the walk refused naming the missing [store]", err)
	}
	_, err = storeWalk(t, schedule.Browser{Store: &fakeStore{err: errors.New("answered 3 rows")}}, true)
	if err == nil || !strings.Contains(err.Error(), "the store") || !strings.Contains(err.Error(), "answered 3 rows") {
		t.Fatalf("a store error gave %v; want the walk stopped naming the store and its reason", err)
	}
}
