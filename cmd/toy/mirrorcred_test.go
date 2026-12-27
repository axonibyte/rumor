package main

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// NO POSTGRES URL REACHES WHAT THE TOY PRINTS (d2 arm 4's toy side; rumor's own
// side is tests/query's arm 5 and store.Redact's cells).
//
// The toy's --store may now be a postgres URL, and a URL may carry a password.
// The toy prints in three places a credential could ride out on: the refusal at
// start (stderr), a failed save (the request's error), and -h (which prints a
// flag's default). Each row below asserts the canary is ABSENT and, beside it,
// that the thing it would have leaked through is PRESENT -- an error that was
// never produced, or a help text that was never printed, is clean for the wrong
// reason.
//
// WHAT THIS DOES NOT PROVE: nothing here reaches a postgres server. The URLs
// name 127.0.0.1:1, where nothing listens, so every postgres row is a refusal.
// That the postgres path WRITES correctly is arm 4's, against plumb's guest.

// unlistened is a postgres address where nothing answers, so a write fails fast
// at connect and the error is the driver's own.
const unlistened = "127.0.0.1:1/toy"

func TestNoPostgresURLReachesWhatTheToyPrints(t *testing.T) {
	rows := []struct {
		name string
		url  string
		// secrets are the forms a password could appear in; every one must be absent.
		secrets []string
	}{
		{"a plain password",
			"postgres://rumor:Cnry-plain-41@" + unlistened,
			[]string{"Cnry-plain-41"}},
		{"a raw colon and at-sign in the password, which url.Parse refuses",
			"postgres://rumor:Cnry:r@w-42@" + unlistened,
			[]string{"Cnry:r@w-42"}},
		{"a percent-encoded password, which a driver may print decoded",
			"postgresql://rumor:Cnry%40enc-43@" + unlistened,
			[]string{"Cnry%40enc-43", "Cnry@enc-43"}},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			err := writeMirror(r.url, newState())
			// PRESENCE FIRST: the write must have failed, and said which store.
			if err == nil {
				t.Fatalf("a write to %s succeeded, so this row proved nothing about its error", unlistened)
			}
			msg := err.Error()
			if !strings.Contains(msg, "the postgres store") {
				t.Errorf("the error does not name the store it failed on: %s", scrub(msg, r.secrets))
			}
			if strings.Contains(msg, "postgres://") || strings.Contains(msg, "postgresql://") {
				t.Errorf("the error carries the store's URL: %s", scrub(msg, r.secrets))
			}
			for _, s := range r.secrets {
				if strings.Contains(msg, s) {
					t.Errorf("the error carries the password (form %d of %d): %s",
						indexOf(r.secrets, s)+1, len(r.secrets), scrub(msg, r.secrets))
				}
			}
		})
	}
}

// TestScrubbedRemovesTheURLAndThePasswordInEveryForm drives scrubbed directly.
// The rows above cannot: pgx's connect error names the user and database but
// not the password, and mirrorName keeps the URL out of the toy's own text, so
// with scrubbed disabled every row above still passed (measured: that mutant
// lived). A driver that DID echo the URL, or printed the password decoded, is
// the case scrubbed exists for, so this cell hands it exactly that.
func TestScrubbedRemovesTheURLAndThePasswordInEveryForm(t *testing.T) {
	// THE WHOLE SCRUBBED MESSAGE IS ASSERTED, not the absence of the secret:
	// a scrub that took the wrong span (reading the password up to the FIRST @)
	// removed "Cnry:s" and left "@3" -- part of the password, in a message that no
	// longer contained the whole secret, so an absence check passed it
	// (measured: that mutant lived until this was exact).
	rows := []struct {
		name, url string
		echoed    []string // what a driver might print
		want      string   // the message once scrubbed, whichever form was echoed
	}{
		{"the whole URL", "postgres://rumor:Cnry-s1@" + unlistened,
			[]string{"postgres://rumor:Cnry-s1@" + unlistened}, "auth failed [<url>] at connect"},
		{"a plain password alone", "postgres://rumor:Cnry-s2@" + unlistened,
			[]string{"Cnry-s2"}, "auth failed [<redacted>] at connect"},
		{"a raw colon and at-sign password", "postgres://rumor:Cnry:s@3@" + unlistened,
			[]string{"Cnry:s@3"}, "auth failed [<redacted>] at connect"},
		{"a percent-encoded password, as written and decoded", "postgresql://rumor:Cnry%40s4@" + unlistened,
			[]string{"Cnry%40s4", "Cnry@s4"}, "auth failed [<redacted>] at connect"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			for _, e := range r.echoed {
				got := scrubbed(errorf("auth failed [%s] at connect", e), r.url).Error()
				if got != r.want {
					t.Errorf("echoed form %d of %d scrubbed to\n got %s\nwant %s",
						indexOf(r.echoed, e)+1, len(r.echoed), scrub(got, r.echoed), r.want)
				}
			}
		})
	}
	// MUST-PASS: a sqlite path is no credential and its message is left whole,
	// so a failing sqlite write still says which file.
	if got := scrubbed(errorf("cannot open /tmp/x/mirror.db"), "/tmp/x/mirror.db").Error(); got != "cannot open /tmp/x/mirror.db" {
		t.Errorf("scrubbed changed a sqlite path's message: %q", got)
	}
}

func errorf(format string, a ...any) error { return fmt.Errorf(format, a...) }

// TestASqliteMirrorStillWritesWithTheSharedStatements is the must-pass row
// beside the refusals: the statements now use $N for pgx's sake, and the sqlite
// path must still write and read back what it wrote.
func TestASqliteMirrorStillWritesWithTheSharedStatements(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mirror.db")
	st := newState()
	st.Events["e1"] = &event{ID: "e1", Title: "t", AdminID: "u1", Capacity: 3,
		Attendees: []string{"u2"}, Count: 1}
	if err := writeMirror(path, st); err != nil {
		t.Fatalf("writing a sqlite mirror: %v", err)
	}
	if err := applyOps(path, st, []mirrorOp{{kind: "join", event: "e1", by: "u3"}}); err != nil {
		t.Fatalf("applying a join to a sqlite mirror: %v", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM attendees WHERE event_id = 'e1'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("the sqlite mirror holds %d attendee rows for e1, want 2 (u2 from the start write, u3 from the join)", n)
	}
	var cnt int
	if err := db.QueryRow(`SELECT count FROM events WHERE id = 'e1'`).Scan(&cnt); err != nil {
		t.Fatal(err)
	}
	if cnt != 1 {
		t.Fatalf("the sqlite mirror's events.count for e1 is %d, want the API's 1", cnt)
	}
}

// TestTheToyBinaryPrintsNoPostgresURL drives the two places only the binary
// prints: -h, which shows a flag's default, and the refusal at start.
func TestTheToyBinaryPrintsNoPostgresURL(t *testing.T) {
	const secret = "Cnry-bin-44"
	store := "postgres://rumor:" + secret + "@" + unlistened
	bin := filepath.Join(t.TempDir(), "toy")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("building the toy: %v\n%s", err, out)
	}
	env := append(os.Environ(), "TOY_STORE="+store)

	t.Run("-h", func(t *testing.T) {
		cmd := exec.Command(bin, "-h")
		cmd.Env = env
		out, _ := cmd.CombinedOutput() // -h exits 2 by flag's design; the text is the subject
		help := string(out)
		if !strings.Contains(help, "-store") {
			t.Fatalf("-h did not print the --store flag, so its absence of a URL proves nothing:\n%s", scrub(help, []string{secret}))
		}
		if strings.Contains(help, secret) || strings.Contains(help, "postgres://rumor") {
			t.Errorf("-h printed $TOY_STORE's URL as the flag's default:\n%s", scrub(help, []string{secret}))
		}
	})

	t.Run("refusing to start", func(t *testing.T) {
		cmd := exec.Command(bin, "--addr", "127.0.0.1:0", "--state", filepath.Join(t.TempDir(), "state.json"))
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		said := string(out)
		if err == nil {
			t.Fatalf("the toy started with a store it could not write")
		}
		if !strings.Contains(said, "refusing to start") || !strings.Contains(said, "the postgres store") {
			t.Fatalf("the refusal does not say what it refused, so its absence of a URL proves nothing:\n%s",
				scrub(said, []string{secret}))
		}
		if strings.Contains(said, secret) || strings.Contains(said, "postgres://rumor") {
			t.Errorf("the refusal printed the store's URL:\n%s", scrub(said, []string{secret}))
		}
	})
}

// scrub keeps a failing row's own message from printing the canary it caught.
func scrub(s string, secrets []string) string {
	for _, x := range secrets {
		s = strings.ReplaceAll(s, x, "<CANARY>")
	}
	return s
}

func indexOf(xs []string, x string) int {
	for i, v := range xs {
		if v == x {
			return i
		}
	}
	return -1
}
