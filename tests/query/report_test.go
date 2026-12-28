package query_test

import (
	"database/sql"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// ARM 5b: A --diagnose REPORT OF A STORE-BACKED RUN CARRIES NO CREDENTIAL
// (wren's d2 review at coop r13.2/81 named the gap; fable ruled it at /83 and
// restated it on rook's measurement at /89).
//
// Arm 5 reads a run's own stdout and stderr. The report is the artifact a reader
// KEEPS AND SENDS ON, and nothing held it. This arm builds a real report of a
// walk against a postgres store and requires: it NAMES the store-read observation
// (store_event_count) -- the presence partner, so an empty or store-less report
// cannot pass -- and it carries no password (as written or decoded), no DSN, no
// user and no host.
//
// MEASURED BEFORE PINNED, on sll-driver-01 on 2026-12-27: a report of seed
// 35/settling against plumb's guest is one file, report.html, naming
// store_event_count seven times and none of user, host, password or a postgres
// URL. fable's first wording had the report carrying user and host; the
// measurement showed it names the store nowhere, so that half was withdrawn.
//
// GATED LIKE ARM 4, by the same two variables (pgGate in postgres_test.go): the
// arm needs a real server, so it runs with RUMOR_TEST_PG_DSN and is declared
// NOT RUN with "absent: <reason>", never skipped silently.
//
// WHAT THIS DOES NOT PROVE: a --diagnose-full report, or one built after a run
// whose store refused, is not driven here. The scan covers every file the report
// directory holds after this one walk.
func TestADiagnoseReportOfAStoreBackedRunCarriesNoCredential(t *testing.T) {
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
	secrets, err := credentialForms(base)
	if err != nil {
		t.Fatalf("reading the DSN's parts: %v", pgScrub(err, base))
	}

	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatalf("opening the guest: %v", pgScrub(err, base))
	}
	schema := fmt.Sprintf("rumor_arm5b_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		_ = admin.Close()
		t.Fatalf("creating this run's schema %s: %v", schema, pgScrub(err, base))
	}
	t.Cleanup(func() { dropSchemaAndClose(t, admin, schema, base) })
	dsn, err := withSearchPath(base, schema)
	if err != nil {
		t.Fatalf("pointing the DSN at schema %s: %v", schema, pgScrub(err, base))
	}

	dir := t.TempDir()
	out, errb, code := run(t, dsn, "run", postgresProject(t), "--seed", "35", "--profile", "settling", "--steps", "30", "--diagnose", dir)
	if code != 3 {
		t.Fatalf("the diagnosed walk exited %d, want 3 (the finding this report is of)\nstderr tail:\n%s", code, pgScrubText(tail(errb), base))
	}
	if m := theStoreReads.FindStringSubmatch(out); m == nil || m[1] == "0" {
		t.Fatalf("the diagnosed walk read the store 0 times (or printed no count), so its report is of no store-backed run")
	}

	names, carried := scanReport(t, dir, secrets)
	if names == 0 {
		t.Errorf("the report names store_event_count nowhere: it may not be a report of the store-backed reading at all, so its clean scan proves nothing")
	}
	for _, c := range carried {
		t.Errorf("the report carries a credential form: %s", c)
	}

	// THE SCANNER IS SHOWN TO FIRE: the password planted in a copy of the report
	// must be found, by name, or the clean scan above is a scan of nothing.
	planted := filepath.Join(t.TempDir(), "report")
	if err := os.CopyFS(planted, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(planted, "report.html")
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatalf("the report holds no report.html to plant into: %v", err)
	}
	if err := os.WriteFile(f, append(b, []byte(secrets[0].value)...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, c := scanReport(t, planted, secrets); len(c) == 0 || !strings.Contains(c[0], secrets[0].name) {
		t.Errorf("a password planted in report.html was not found by the scan (%v): the scanner does not fire", c)
	}

	if !t.Failed() {
		proof.Logf(t, "PROOF a --diagnose report of a postgres-backed walk names store_event_count %d time(s) and carries no password, DSN, user or host; the scan finds a planted password by name", names)
	}
}

// credentialForm is one form a credential could take in a report: a name for
// the failure message (never the value) and the value to look for.
type credentialForm struct{ name, value string }

// credentialForms reads the forms a DSN's secret and identity could appear in:
// the password as written and decoded, the whole DSN, the user and the host. The
// password is read between the scheme and the LAST @, as the store's redactor
// reads it, so a raw ':' or '@' in it is covered.
func credentialForms(dsn string) ([]credentialForm, error) {
	i := strings.Index(dsn, "://")
	at := strings.LastIndex(dsn, "@")
	if i < 0 || at < i {
		return nil, fmt.Errorf("the DSN is not a URL with userinfo")
	}
	userinfo := dsn[i+3 : at]
	c := strings.Index(userinfo, ":")
	if c < 0 || userinfo[c+1:] == "" {
		return nil, fmt.Errorf("the DSN carries no password")
	}
	pw := userinfo[c+1:]
	forms := []credentialForm{{"the password as written", pw}}
	if dec, err := url.PathUnescape(pw); err == nil && dec != pw {
		forms = append(forms, credentialForm{"the password decoded", dec})
	}
	u, err := url.Parse(dsn)
	if err != nil {
		return nil, fmt.Errorf("the DSN does not parse as a URL")
	}
	return append(forms,
		credentialForm{"the DSN", dsn},
		credentialForm{"the user", u.User.Username()},
		credentialForm{"the host", u.Hostname()},
	), nil
}

// scanReport answers how many times the report names store_event_count and which
// credential forms any of its files carries, each named and never quoted.
func scanReport(t *testing.T, dir string, forms []credentialForm) (names int, carried []string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		s := string(b)
		names += strings.Count(s, "store_event_count")
		rel, _ := filepath.Rel(dir, p)
		for _, f := range forms {
			if f.value != "" && strings.Contains(s, f.value) {
				carried = append(carried, f.name+" in "+rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scanning the report %s: %v", dir, err)
	}
	return names, carried
}
