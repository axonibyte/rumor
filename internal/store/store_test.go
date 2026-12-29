package store

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/platform"
)

// openSeeded opens a sqlite store in a fresh file with one table the cells
// read: attendance(event, member, n, note), where note is NULL on one row.
func openSeeded(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	s, err := Open(ctx, DriverSQLite, filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for _, q := range []string{
		`CREATE TABLE attendance (event TEXT, member TEXT, n INTEGER, ratio REAL, note TEXT)`,
		`INSERT INTO attendance VALUES ('e1', 'alice', 3, 0.5, 'first')`,
		`INSERT INTO attendance VALUES ('e2', 'bob',   7, 2.0, NULL)`,
		`INSERT INTO attendance VALUES ('e3', 'carol', 1, 1.0, 'x')`,
		`INSERT INTO attendance VALUES ('e3', 'dave',  2, 1.0, 'y')`,
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("seeding %q: %v", q, err)
		}
	}
	return s
}

func spec(sql, returns string) bindings.QuerySpec {
	return bindings.QuerySpec{SQL: sql, Returns: returns}
}

// THE THREE ANSWERS, each its own reading so no two can read alike (quill,
// coop r13.2/15): no row is MISSING, a NULL column is nil and NOT missing, a
// value is typed as declared. The presence partner is in the table: a value
// row must come back as the value, so a Read that answers "missing" for
// everything cannot pass.
func TestTheThreeAnswersAreThreeReadings(t *testing.T) {
	s := openSeeded(t)
	ctx := context.Background()
	for _, c := range []struct {
		name        string
		q           bindings.QuerySpec
		args        map[string]any
		want        any
		wantMissing bool
	}{
		{"no row reads missing",
			spec(`SELECT n FROM attendance WHERE event = {event}`, "number"),
			map[string]any{"event": "nope"}, nil, true},
		{"a NULL column reads nil and is NOT missing",
			spec(`SELECT note FROM attendance WHERE event = {event}`, "text"),
			map[string]any{"event": "e2"}, nil, false},
		{"an integral number reads as an int",
			spec(`SELECT n FROM attendance WHERE event = {event}`, "number"),
			map[string]any{"event": "e1"}, 3, false},
		{"a fractional number reads as a float",
			spec(`SELECT ratio FROM attendance WHERE event = {event}`, "number"),
			map[string]any{"event": "e1"}, 0.5, false},
		{"an integral REAL reads as an int, the browser path's shape",
			spec(`SELECT ratio FROM attendance WHERE event = {event}`, "number"),
			map[string]any{"event": "e2"}, 2, false},
		{"text reads as text",
			spec(`SELECT note FROM attendance WHERE event = {event}`, "text"),
			map[string]any{"event": "e1"}, "first", false},
	} {
		got, missing, err := s.Read(ctx, "obs", c.q, c.args)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if missing != c.wantMissing {
			t.Fatalf("%s: missing = %v, want %v", c.name, missing, c.wantMissing)
		}
		if got != c.want {
			t.Fatalf("%s: read %#v (%T), want %#v (%T)", c.name, got, got, c.want, c.want)
		}
	}
}

// THE TWO REFUSALS: more than one row, and a value that is not the declared
// kind. Each must be an ERROR naming the observation -- never a reading -- so
// a narrowing cannot read correct forever and a wrong kind cannot read as an
// empty one.
func TestManyRowsAndAWrongKindAreRefusedByName(t *testing.T) {
	s := openSeeded(t)
	ctx := context.Background()
	for _, c := range []struct {
		name string
		q    bindings.QuerySpec
		args map[string]any
		want string
	}{
		{"two rows",
			spec(`SELECT n FROM attendance WHERE event = {event}`, "number"),
			map[string]any{"event": "e3"}, "answered 2 rows"},
		{"text where a number was declared",
			spec(`SELECT note FROM attendance WHERE event = {event}`, "number"),
			map[string]any{"event": "e1"}, "not wholly numeric"},
	} {
		got, missing, err := s.Read(ctx, "attended", c.q, c.args)
		if err == nil {
			t.Fatalf("%s: read %#v (missing %v) with no error; a refusal must not become a reading", c.name, got, missing)
		}
		if !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), `"attended"`) {
			t.Fatalf("%s: error %q does not name the observation and say %q", c.name, err, c.want)
		}
	}
}

// AN ARGUMENT IS BOUND, NEVER SPLICED: a value carrying SQL is compared as a
// value. If it were substituted it would close the literal and drop the table;
// bound, it matches no row (missing) and the table is still there afterwards.
// Asserting the table survives is the half a "missing" alone cannot prove --
// a spliced injection that happened to return no row would read the same.
func TestAnArgumentCarryingSQLIsBoundAsAValue(t *testing.T) {
	s := openSeeded(t)
	ctx := context.Background()
	evil := "x'; DROP TABLE attendance; --"
	_, missing, err := s.Read(ctx, "obs", spec(`SELECT n FROM attendance WHERE event = {event}`, "number"),
		map[string]any{"event": evil})
	if err != nil || !missing {
		t.Fatalf("a hostile argument read missing=%v err=%v; bound as a value it matches no row", missing, err)
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM attendance`).Scan(&count); err != nil || count != 4 {
		t.Fatalf("after the hostile read the table holds %d row(s) (%v), want 4: the argument reached the statement as SQL", count, err)
	}
}

// A NAME USED TWICE IS BOUND TWICE, in place. The postgres numbering is
// checked on the rewrite directly, since this cell has no postgres to run on.
func TestAPlaceholderUsedTwiceIsBoundAtEachUse(t *testing.T) {
	s := openSeeded(t)
	got, _, err := s.Read(context.Background(), "obs",
		spec(`SELECT n FROM attendance WHERE event = {event} AND event = {event}`, "number"),
		map[string]any{"event": "e1"})
	if err != nil || got != 3 {
		t.Fatalf("read %#v, %v; want 3", got, err)
	}
	pg := &Store{driver: DriverPostgres}
	stmt, params, err := pg.bind("obs", spec(`SELECT n FROM t WHERE a = {x} AND b = {y} OR a = {x}`, "number"),
		map[string]any{"x": 1, "y": 2})
	if err != nil {
		t.Fatal(err)
	}
	if stmt != `SELECT n FROM t WHERE a = $1 AND b = $2 OR a = $3` || len(params) != 3 ||
		params[0] != 1 || params[1] != 2 || params[2] != 1 {
		t.Fatalf("postgres rewrite %q with %v, want $1..$3 bound 1, 2, 1", stmt, params)
	}
}

// AN UNSUPPLIED ARGUMENT IS REFUSED BY NAME, rather than bound as NULL and
// read as a NULL answer -- which would make a walk bug look like a broken join.
func TestAnUnsuppliedArgumentIsRefusedByName(t *testing.T) {
	s := openSeeded(t)
	_, _, err := s.Read(context.Background(), "obs",
		spec(`SELECT n FROM attendance WHERE event = {event}`, "number"), map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "{event}") {
		t.Fatalf("an unsupplied {event} gave %v; want a refusal naming it", err)
	}
}

// OPEN REFUSES WHAT IT CANNOT CARRY, AND NEVER QUOTES A PASSWORD: an unknown
// driver and an empty DSN by name, and a postgres DSN that cannot be reached
// errors without its password in the message (d2's arm 5 applies to the
// engine's own errors, which are what reach a transcript).
func TestOpenRefusesByNameAndRedactsTheDSN(t *testing.T) {
	ctx := context.Background()
	if _, err := Open(ctx, "mysql", "x"); err == nil || !strings.Contains(err.Error(), `"mysql"`) {
		t.Fatalf("an unknown driver gave %v", err)
	}
	if _, err := Open(ctx, DriverSQLite, "  "); err == nil || !strings.Contains(err.Error(), "empty DSN") {
		t.Fatalf("an empty DSN gave %v", err)
	}
	secret := "s3cr3t-pw-do-not-print"
	dsn := "postgres://u:" + secret + "@127.0.0.1:1/db?connect_timeout=2"
	_, err := Open(ctx, DriverPostgres, dsn)
	if err == nil {
		t.Fatal("a postgres DSN on port 1 answered a ping")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("the error quotes the password: %q", err)
	}
	if !strings.Contains(err.Error(), "did not answer a ping") {
		t.Fatalf("the error %q does not say what failed", err)
	}
}

// REDACT, FED WHAT A QUOTING DRIVER WOULD SAY. pgx's ping error does not quote
// its DSN, so TestOpenRefusesByNameAndRedactsTheDSN passes with redaction
// deleted (measured: a mutant removing the redact call survived it). A driver
// that DOES echo its input is the case the redaction exists for, so this cell
// hands redact that error directly: the whole DSN and the bare password must
// both be gone, and the rest of the sentence must survive.
func TestRedactRemovesAQuotedDSNAndItsPassword(t *testing.T) {
	dsn := "postgres://rumor:hunter2-secret@10.0.0.9:5432/db"
	quoted := errors.New(`failed to connect to "` + dsn + `": password authentication failed for hunter2-secret`)
	got := redact(quoted, dsn).Error()
	if strings.Contains(got, "hunter2-secret") || strings.Contains(got, dsn) {
		t.Fatalf("redact left the secret in %q", got)
	}
	if !strings.Contains(got, "password authentication failed") {
		t.Fatalf("redact took the sentence with the secret: %q", got)
	}
	// The no-password check moved with password() to internal/redact
	// (TestADSNWithNoPasswordYieldsNone), where that function now lives.
}

// A PERCENT-ENCODED PASSWORD IS REDACTED IN EITHER FORM (quill's positional
// worry at coop r13.2/45, sharpened). password() reads the userinfo as written,
// so a password whose specials are percent-encoded comes back ENCODED; an error
// that carries it DECODED -- as a driver that parsed the URL would print it --
// is not matched by a literal replace of the encoded form. Both forms must go.
// The raw ':' and '@' case is the partner: password() takes the userinfo up to
// the LAST '@' and the password after the FIRST ':', so those survive whole.
func TestRedactRemovesAPercentEncodedPasswordInEitherForm(t *testing.T) {
	encoded := "postgres://rumor:s%3Acr%40t-77@10.0.0.9:5432/db"
	for _, shown := range []string{"s%3Acr%40t-77", "s:cr@t-77"} {
		got := redact(errors.New("auth failed for password "+shown+" at host"), encoded).Error()
		if want := "auth failed for password <redacted> at host"; got != want {
			t.Errorf("redact of the password shown as %q:\n got %q\nwant %q", shown, got, want)
		}
	}
	// EXACT, NOT ABSENT. A password() that took the userinfo up to the FIRST
	// '@' read "s:cr" as the password and left "<redacted>@t-88" -- the
	// password's tail, in a message that no longer held "cr@t-88" whole, so the
	// absence check this row used to make passed it (measured: that mutant
	// lived through this cell AND tests/query's arm 5; found by the same
	// mutant on the toy's own scrub, cmd/toy/mirrorcred_test.go).
	raw := "postgres://rumor:s:cr@t-88@10.0.0.9:5432/db"
	if got, want := redact(errors.New("auth failed for s:cr@t-88"), raw).Error(), "auth failed for <redacted>"; got != want {
		t.Errorf("a password with raw ':' and '@':\n got %q\nwant %q", got, want)
	}
}

// THE TWO DRIVER LISTS AGREE. internal/platform names the drivers a [store]
// may declare without importing them; this package carries them. The list is
// duplicated on purpose and this cell is the duplication's check: a driver
// added here and not there is refused at parse, and one added there and not
// here parses and then fails Open.
func TestThePlatformsDriverListIsTheOneThisBuildCarries(t *testing.T) {
	if !slices.Equal(platform.StoreDrivers, Drivers()) {
		t.Fatalf("platform.StoreDrivers %v and store.Drivers() %v disagree", platform.StoreDrivers, Drivers())
	}
}
