package query_test

import (
	"database/sql"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers "pgx"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// ARM 4: SQLITE AND POSTGRES FIND THE SAME THROUGH THE STORE (R13 d2; wren's
// brief at coop r13/66, fable's ruling at r13.2/50, plumb's guest at r13.2/54).
//
// Arm 2 shows a store-backed observation finds what the adapter finds; it does
// so on sqlite only. A project's real store is as likely postgres, and the two
// differ in the ways that move a reading: placeholder syntax, type answers, and
// a server that can refuse. This arm runs arm 2's rows through toy-store twice
// -- once with its sqlite mirror, once with a copy of the project declaring
// `driver = "postgres"` against a real server -- and requires the same FOUND
// lines, the same exit codes and the same store-read count, each run having
// read the store at all.
//
// THE DATABASE IS AN OUTSIDE SERVICE, the first this suite depends on, so the
// arm's fate is decided by its two variables and never by its environment
// silently (fable, r13.2/50): RUMOR_TEST_PG_DSN runs it; RUMOR_TEST_PG set to
// "absent: <reason>" declares it NOT RUN with that reason, which CI lists on
// every green run; anything else FAILS BY NAME. An unset DSN with nothing
// declared is a failure, not a pass -- "a declared absence is a narrowing the
// record can see; an unset variable is not." The reason is required after
// "absent:" because a declared skip that says nothing is a silent one.
//
// THE DSN IS NEVER PRINTED (fable /50 (3); arm 5). Every error this file
// formats from the database passes pgScrub first, and the runs' own output is
// rumor's and the toy's, which arm 5 and cmd/toy's credential cells hold.
//
// EACH RUN GETS ITS OWN SCHEMA, created here and dropped here, so two runs on
// one guest cannot read each other's rows (plumb measured CREATE SCHEMA is
// granted, r13.2/54). The drop is a subtest of its own that asserts the schema
// is gone, not a cleanup nobody checks (fable /50 (3)).
//
// WHAT THIS DOES NOT PROVE: arm 3's plant on postgres, and any reading the
// listed rows never take. The LIMIT at the top of this package holds here too.
const (
	pgDSNEnv      = "RUMOR_TEST_PG_DSN"
	pgDeclaredEnv = "RUMOR_TEST_PG"
)

// pgGate decides arm 4's fate from its two variables: run (both empty
// returns), a NOT RUN reason, or a failure. It is a function so its wrong-
// firing cell can drive every combination (TestArm4IsDeclaredAbsentOnlyWhenSaid).
func pgGate(dsn, declared string) (notRun, fail string) {
	reason := strings.TrimSpace(strings.TrimPrefix(declared, "absent:"))
	switch {
	case dsn != "" && declared != "":
		return "", pgDSNEnv + " and " + pgDeclaredEnv + " are both set: a run cannot hold the database and " +
			"declare it absent, so which one is meant is unknown"
	case dsn != "":
		return "", ""
	case strings.HasPrefix(declared, "absent:") && reason != "":
		return pgDeclaredEnv + "=absent: " + reason, ""
	case declared != "":
		return "", pgDeclaredEnv + " must read \"absent: <reason>\" to declare the database absent; got " +
			strconv.Quote(declared) + " -- a declaration with no reason is a silent skip"
	}
	return "", pgDSNEnv + " is unset and " + pgDeclaredEnv + " does not declare the database absent: " +
		"an unset variable is not a declared absence, so this arm fails rather than pass by not running"
}

func TestSqliteAndPostgresFindTheSameThroughTheStore(t *testing.T) {
	base := os.Getenv(pgDSNEnv)
	notRun, fail := pgGate(base, os.Getenv(pgDeclaredEnv))
	if fail != "" {
		t.Fatal(fail)
	}
	if notRun != "" {
		proof.NotRun(t, notRun)
		return
	}
	pgWatch(t, base)

	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatalf("opening the guest: %v", pgScrub(err, base))
	}
	// THE CONNECTION IS CLOSED IN THE CLEANUP, NOT BY A DEFER: a defer runs when
	// this function returns, before any t.Cleanup, so a cleanup's DROP on a
	// deferred-closed connection fails -- and arm 5b's did, silently, leaving its
	// schemas on the guest (found by a guest check on 12-27, not by any test).
	t.Cleanup(func() { _ = admin.Close() })
	// AUTHENTICATION IS MEASURED HERE, apart from reachability (quill r13.2/55
	// measured the port; nothing before this connects).
	if err := admin.Ping(); err != nil {
		t.Fatalf("the guest did not accept a connection: %v", pgScrub(err, base))
	}
	schema := fmt.Sprintf("rumor_arm4_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatalf("creating this run's schema %s: %v", schema, pgScrub(err, base))
	}
	dropped := false
	t.Cleanup(func() {
		if !dropped {
			dropSchema(t, admin, schema, base)
		}
	})
	dsn, err := withSearchPath(base, schema)
	if err != nil {
		t.Fatalf("pointing the DSN at schema %s: %v", schema, pgScrub(err, base))
	}
	project := postgresProject(t)

	// ARM 2'S ROWS, the four that find and its leave-free empty control. The
	// reasons each is there are arm 2's (samefindings_test.go); this arm asks
	// only whether the two stores agree on them.
	rows := []struct{ seed, profile, steps string }{
		{"2", "walking", ""},
		{"40", "walking", ""},
		{"12", "settling", "24"},
		{"35", "settling", "30"},
		{"4", "settling", "24"},
	}
	runRow := func(dir, store, seed, profile, steps string) (found string, reads int, errOut string, code int) {
		args := []string{"run", dir, "--seed", seed, "--profile", profile}
		if steps != "" {
			args = append(args, "--steps", steps)
		}
		out, errOut, code := run(t, store, args...)
		var lines []string
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "run: FOUND") {
				lines = append(lines, l)
			}
		}
		reads = -1
		if m := theStoreReads.FindStringSubmatch(out); m != nil {
			reads, _ = strconv.Atoi(m[1])
		}
		return strings.Join(lines, "\n"), reads, errOut, code
	}
	same := 0
	for _, r := range rows {
		name := r.seed + "/" + r.profile
		viaSqlite, rs, es, cs := runRow(filepath.Join("..", "..", "examples", "toy-store"),
			filepath.Join(t.TempDir(), "mirror.db"), r.seed, r.profile, r.steps)
		viaPostgres, rp, ep, cp := runRow(project, dsn, r.seed, r.profile, r.steps)
		if rs <= 0 || rp <= 0 {
			t.Errorf("%s: store reads sqlite %d, postgres %d -- a run that never asked its store agrees for that "+
				"reason alone (-1: no count printed)\nsqlite stderr tail:\n%s\npostgres stderr tail:\n%s",
				name, rs, rp, tail(es), pgScrubText(tail(ep), base))
			continue
		}
		if viaSqlite != viaPostgres || cs != cp || rs != rp {
			t.Errorf("%s: sqlite found %q (exit %d, %d store reads), postgres %q (exit %d, %d store reads)\n"+
				"sqlite stderr tail:\n%s\npostgres stderr tail:\n%s",
				name, viaSqlite, cs, rs, viaPostgres, cp, rp, tail(es), pgScrubText(tail(ep), base))
			continue
		}
		same++
	}

	// THE TEARDOWN IS A CELL, not a cleanup nobody reads: the schema this run
	// made is dropped, and then looked for, and must be gone.
	t.Run("this run's schema is dropped and gone", func(t *testing.T) {
		var before int
		if err := admin.QueryRow(`SELECT COUNT(*) FROM information_schema.schemata WHERE schema_name = $1`, schema).Scan(&before); err != nil {
			t.Fatalf("looking for schema %s: %v", schema, pgScrub(err, base))
		}
		if before != 1 {
			t.Fatalf("schema %s was not there to drop (%d found), so its absence after would prove nothing", schema, before)
		}
		// AND THE RUNS WROTE INTO IT. Agreement between the two stores holds
		// just as well if search_path were ignored and both wrote to public,
		// so "each in its own schema" is checked here, not assumed: the
		// toy's two mirror tables must be in this run's schema.
		var tables int
		if err := admin.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = $1 AND table_name IN ('events', 'attendees')`, schema).Scan(&tables); err != nil {
			t.Fatalf("listing schema %s's tables: %v", schema, pgScrub(err, base))
		}
		if tables != 2 {
			t.Errorf("schema %s holds %d of the toy's two mirror tables: the runs did not write where this arm pointed them", schema, tables)
		}
		if _, err := admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); err != nil {
			t.Fatalf("dropping schema %s: %v", schema, pgScrub(err, base))
		}
		dropped = true
		var after int
		if err := admin.QueryRow(`SELECT COUNT(*) FROM information_schema.schemata WHERE schema_name = $1`, schema).Scan(&after); err != nil {
			t.Fatalf("looking for schema %s after the drop: %v", schema, pgScrub(err, base))
		}
		if after != 0 {
			t.Errorf("schema %s is still there after its drop: the next run on this guest inherits its rows", schema)
		}
	})

	proof.Logf(t, "PROOF %d of %d of arm 2's rows find the same, exit the same and read the store the same number of times on sqlite and on postgres, each in its own schema, dropped after",
		same, len(rows))
}

// TestArm4IsDeclaredAbsentOnlyWhenSaid is arm 4's wrong-firing cell (fable,
// coop rumor/2520): NotRun must be reachable only by the declaration, so every
// combination of the two variables is driven through the gate.
// THE WATCHED ADDRESS IS host:port AND NEVER CARRIES THE CREDENTIAL (rumor#213).
// proof.Watch prints the address it watches on every run, so what pgAddr hands
// it is printed: a password surviving into it would be in every record. The
// rows cover a port given and omitted (postgres's default, 5432), an IPv6
// literal, and a DSN with no host, which must be refused rather than watch
// ":5432" on whatever answers locally.
func TestTheWatchedPostgresAddressIsHostAndPortOnly(t *testing.T) {
	for _, c := range []struct{ dsn, want string }{
		{"postgres://rumor:s3cr%40t@192.0.2.1:5433/rumor?sslmode=disable", "192.0.2.1:5433"},
		{"postgres://rumor:s3cr%40t@192.0.2.1/rumor", "192.0.2.1:5432"},
		{"postgresql://rumor:s3cr%40t@[2001:db8::1]:5432/rumor", "[2001:db8::1]:5432"},
	} {
		got, err := pgAddr(c.dsn)
		if err != nil {
			t.Errorf("pgAddr(%s): %v", pgScrubText(c.dsn, c.dsn), err)
			continue
		}
		if got != c.want {
			t.Errorf("pgAddr gave %q, want %q", got, c.want)
		}
		for _, secret := range []string{"s3cr", "rumor:"} {
			if strings.Contains(got, secret) {
				t.Errorf("the watched address %q carries %q from the DSN", got, secret)
			}
		}
	}
	if got, err := pgAddr("postgres:///rumor"); err == nil {
		t.Errorf("a DSN with no host must be refused, not watched as %q", got)
	}
}

// A DECLARED ABSENCE IS STILL A DECLARED ABSENCE, AND NOTHING IS WATCHED
// (rumor#213, fable's cell at coop rumor/2684). pgWatch sits after the gate's
// NOT RUN return in both postgres arms, so a run that declares the database
// absent must read exactly as it did before #213: NOT RUN with its reason, and
// no SERVICE or DEPARTURE line -- a watch reached on that path would dial a
// guest nobody configured. The arms are driven in a child of this test binary
// with the DSN REMOVED and the absence declared, which is the only way to see
// what a skipped test printed. The NOT RUN line is the presence partner: a
// child that ran nothing would also print no SERVICE line.
func TestADeclaredAbsenceIsNotWatched(t *testing.T) {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, pgDSNEnv+"=") || strings.HasPrefix(kv, pgDeclaredEnv+"=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, pgDeclaredEnv+"=absent: declared by TestADeclaredAbsenceIsNotWatched")
	cmd := exec.Command(os.Args[0], "-test.v", "-test.count=1",
		"-test.run=^(TestSqliteAndPostgresFindTheSameThroughTheStore|TestADiagnoseReportOfAStoreBackedRunCarriesNoCredential)$")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the child run with the database declared absent failed: %v\n%s", err, out)
	}
	got := string(out)
	for _, arm := range []string{"TestSqliteAndPostgresFindTheSameThroughTheStore",
		"TestADiagnoseReportOfAStoreBackedRunCarriesNoCredential"} {
		if !strings.Contains(got, "--- SKIP: "+arm) {
			t.Errorf("%s did not skip with the database declared absent:\n%s", arm, got)
		}
	}
	if n := strings.Count(got, proof.NotRunHead+pgDeclaredEnv+"=absent: declared by TestADeclaredAbsenceIsNotWatched"); n != 2 {
		t.Errorf("want both arms declared NOT RUN with the reason given; found %d:\n%s", n, got)
	}
	for _, head := range []string{proof.ServiceHead, proof.DepartureHead} {
		if strings.Contains(got, head) {
			t.Errorf("a run with the database declared absent printed %q, so a watch was reached on "+
				"the absence path:\n%s", head, got)
		}
	}
}

// THE RUN PATH WATCHES, TOO (ratchet, coop main/36). TestADeclaredAbsenceIsNotWatched
// holds the absence path only, so a mutant DELETING pgWatch from an arm survived
// every cell -- measured on the report arm. This is the presence partner: a child
// runs both postgres arms with a DSN whose guest cannot be reached, 127.0.0.1
// port 1, and each must fail with proof.Watch's own start words and never reach
// the connection that follows it ("did not accept a connection" in arm 4, the
// DSN parse and the open in 5b). No guest is needed, so it runs on every box.
func TestBothPostgresArmsWatchTheirGuestOnTheRunPath(t *testing.T) {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, pgDSNEnv+"=") || strings.HasPrefix(kv, pgDeclaredEnv+"=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, pgDSNEnv+"=postgres://rumor:unreachable@127.0.0.1:1/rumor?sslmode=disable")
	for _, arm := range []string{"TestSqliteAndPostgresFindTheSameThroughTheStore",
		"TestADiagnoseReportOfAStoreBackedRunCarriesNoCredential"} {
		cmd := exec.Command(os.Args[0], "-test.v", "-test.count=1", "-test.run=^"+arm+"$")
		cmd.Env = env
		out, _ := cmd.CombinedOutput()
		got := string(out)
		if !strings.Contains(got, "--- FAIL: "+arm) {
			t.Errorf("%s did not fail against an unreachable guest:\n%s", arm, got)
		}
		if !strings.Contains(got, "postgres at 127.0.0.1:1 is not reachable at the start") {
			t.Errorf("%s did not fail at its watch, so the run path does not reach proof.Watch:\n%s", arm, got)
		}
		if strings.Contains(got, "did not accept a connection") {
			t.Errorf("%s reached the connection before its watch:\n%s", arm, got)
		}
		if strings.Contains(got, "unreachable@") {
			t.Errorf("%s printed the DSN's credential:\n%s", arm, got)
		}
	}
}

func TestArm4IsDeclaredAbsentOnlyWhenSaid(t *testing.T) {
	const dsn = "postgres://u:Cnry-gate-9@127.0.0.1:1/db"
	for _, c := range []struct {
		name, dsn, declared string
		notRun, fails       bool
	}{
		{"a DSN alone runs", dsn, "", false, false},
		{"a declared absence with a reason is NOT RUN", "", "absent: the forge runner cannot reach the guest", true, false},
		{"nothing set FAILS: an unset variable is not a declaration", "", "", false, true},
		{"a bare absent with no reason FAILS", "", "absent:", false, true},
		{"the literal word absent with no colon FAILS", "", "absent", false, true},
		{"any other value FAILS", "", "skip", false, true},
		{"a DSN and a declaration together FAIL", dsn, "absent: both", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			notRun, fail := pgGate(c.dsn, c.declared)
			if (notRun != "") != c.notRun || (fail != "") != c.fails {
				t.Errorf("pgGate(dsn set %t, %q) = notRun %q, fail %q; want notRun %t, fail %t",
					c.dsn != "", c.declared, notRun, fail, c.notRun, c.fails)
			}
			if strings.Contains(notRun+fail, "Cnry-gate-9") {
				t.Errorf("the gate's words carry the DSN's password")
			}
		})
	}
}

// postgresProject is a copy of examples/toy-store whose platform declares
// driver = "postgres", the one line that differs. The copy is checked to have
// changed exactly that line, so a toy-store that renamed it fails here by name
// rather than running sqlite twice.
func postgresProject(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "examples", "toy-store")
	dst := filepath.Join(t.TempDir(), "toy-store-postgres")
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatalf("copying %s: %v", src, err)
	}
	plat := filepath.Join(dst, "platform.toml")
	b, err := os.ReadFile(plat)
	if err != nil {
		t.Fatal(err)
	}
	const from, to = `driver = "sqlite"`, `driver = "postgres"`
	if n := strings.Count(string(b), from); n != 1 {
		t.Fatalf("toy-store's platform.toml holds %q %d time(s), want 1: this copy cannot declare postgres by changing one line", from, n)
	}
	if err := os.WriteFile(plat, []byte(strings.Replace(string(b), from, to, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

// withSearchPath points a postgres URL at one schema through pgx's runtime
// parameter, which both rumor's store and the toy's mirror honour (both open
// through pgx).
func withSearchPath(dsn, schema string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// pgAddr is the host:port a postgres DSN dials, for proof.Watch, which takes an
// address and never a DSN so nothing it prints can carry the password.
func pgAddr(dsn string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	host := u.Hostname()
	if host == "" {
		return "", fmt.Errorf("the DSN names no host, so there is no address to watch")
	}
	port := u.Port()
	if port == "" {
		port = "5432"
	}
	return net.JoinHostPort(host, port), nil
}

// pgWatch records the guest's reachability at this arm's start and end
// (rumor#213): if rumor-pg leaves mid-run, the red names the departure instead
// of reading as the code's failure.
func pgWatch(t *testing.T, dsn string) {
	t.Helper()
	addr, err := pgAddr(dsn)
	if err != nil {
		t.Fatalf("finding the guest's address to watch: %v", pgScrub(err, dsn))
	}
	proof.Watch(t, "postgres", addr)
}

// pgScrub returns err's text with the DSN and its password removed.
func pgScrub(err error, dsn string) string { return pgScrubText(err.Error(), dsn) }

// pgScrubText removes a postgres URL and its password, as written and decoded,
// from s. The password is read between the scheme and the LAST @, as rumor's
// store and the toy's scrub read it, so a raw ':' or '@' in it is covered.
func pgScrubText(s, dsn string) string {
	if dsn == "" {
		return s
	}
	s = strings.ReplaceAll(s, dsn, "<dsn>")
	i := strings.Index(dsn, "://")
	at := strings.LastIndex(dsn, "@")
	if i < 0 || at < i {
		return s
	}
	userinfo := dsn[i+3 : at]
	if c := strings.Index(userinfo, ":"); c >= 0 {
		if pw := userinfo[c+1:]; pw != "" {
			s = strings.ReplaceAll(s, pw, "<redacted>")
			if dec, err := url.PathUnescape(pw); err == nil && dec != "" {
				s = strings.ReplaceAll(s, dec, "<redacted>")
			}
		}
	}
	return s
}

// dropSchema drops a run's schema and checks it is gone, LOUDLY: a drop that
// fails, or a check that cannot run, is an error and never discarded. The first
// cut of these cleanups swallowed both, so a drop on a closed connection left
// schemas on the guest while every test passed.
func dropSchema(t *testing.T, admin *sql.DB, schema, dsn string) {
	t.Helper()
	if _, err := admin.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`); err != nil {
		t.Errorf("dropping schema %s: %v", schema, pgScrub(err, dsn))
		return
	}
	var left int
	if err := admin.QueryRow(`SELECT COUNT(*) FROM information_schema.schemata WHERE schema_name = $1`, schema).Scan(&left); err != nil {
		t.Errorf("checking schema %s is gone: %v", schema, pgScrub(err, dsn))
		return
	}
	if left != 0 {
		t.Errorf("schema %s is still on the guest after its drop", schema)
	}
}

// dropSchemaAndClose is dropSchema and then the connection's close, in that order.
func dropSchemaAndClose(t *testing.T, admin *sql.DB, schema, dsn string) {
	t.Helper()
	dropSchema(t, admin, schema, dsn)
	if err := admin.Close(); err != nil {
		t.Errorf("closing the guest connection: %v", pgScrub(err, dsn))
	}
}
