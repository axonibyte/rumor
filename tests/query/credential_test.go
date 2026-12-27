package query_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// R13 d2, ARM 5: NO CREDENTIAL REACHES WHAT A RUN PRINTS (wren, coop r13.2/1, on
// the model of tests/drive's TestACredentialTheSystemEchoesReachesNoTranscript).
// NEW WORK AND NOT A COPY, as wren said: the http driver never held a password,
// and a postgres DSN does. The engine reads the store itself, so the surface is
// not an adapter transcript but the run's own stdout and stderr -- above all the
// error built when the store will not open.
//
// THREE ROWS, each carrying a planted marker in its DSN, and EVERY ROW HAS A
// PRESENCE PARTNER so "the marker is absent" cannot pass by the DSN never being
// used (wren r13/66 (d): a must-PASS row beside every refusal row):
//   - a postgres DSN at a closed port: refused, and stderr NAMES the postgres
//     store, so the DSN was dialled;
//   - a malformed postgres DSN: refused, and stderr shows the REDACTION in the
//     password's place, so the DSN reached the error and was scrubbed there;
//   - a working sqlite DSN with the marker in a query parameter: the MUST-PASS
//     row -- the run reads the store and finds the toy's bug, marker absent.
//
// THE POSTGRES PROJECT IS BUILT AT TEST TIME from examples/toy-store with only
// its driver changed, so there is no third committed copy of the toy.
//
// WHAT IT PINS, EXACTLY (quill r13.2/45): THE PASSWORD IS REDACTED; THE USER IS
// KEPT DELIBERATELY. A postgres failure names `user=rumor`, because "which
// identity was refused" is the most useful fact a connection failure carries
// and an identity is not a secret. So this arm does NOT claim "the DSN is
// redacted": a field added to the DSN later is not covered by it.
//
// WHAT THIS DOES NOT PROVE: a live postgres login's own messages (arm 4 reaches
// plumb's guest), or a report built with --diagnose.
func TestNoStoreCredentialReachesWhatARunPrints(t *testing.T) {
	pg := filepath.Join(t.TempDir(), "toy-store-pg")
	if err := os.CopyFS(pg, os.DirFS(filepath.Join("..", "..", "examples", "toy-store"))); err != nil {
		t.Fatal(err)
	}
	plat := filepath.Join(pg, "platform.toml")
	raw, err := os.ReadFile(plat)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), `driver = "sqlite"`) != 1 {
		t.Fatalf("toy-store's platform.toml does not declare driver = \"sqlite\" exactly once, so the postgres copy cannot be made by changing it")
	}
	if err := os.WriteFile(plat, []byte(strings.Replace(string(raw), `driver = "sqlite"`, `driver = "postgres"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	sqliteFile := filepath.Join(t.TempDir(), "mirror.db")

	rows := []struct {
		name, project, dsn, marker string
		code                       int
		partner                    *regexp.Regexp // must match stdout+stderr: the DSN was used
	}{
		{"postgres at a closed port", pg,
			"postgres://rumor:PLANTED-PW-5e1d@127.0.0.1:1/x?sslmode=disable", "PLANTED-PW-5e1d",
			2, regexp.MustCompile(`store: postgres`)},
		// THE REDACTOR IS POSITIONAL (internal/store's password(): userinfo up to
		// the LAST '@', password after the FIRST ':'), so these two rows probe its
		// edges (quill r13.2/45): a password carrying raw ':' and '@', and one
		// whose specials are PERCENT-ENCODED -- an error that printed it decoded
		// would miss a literal replace. The "PLANTED" check below matches either
		// form, so a decoded leak is caught too.
		// WHAT THESE TWO PIN, AND WHAT THEY DO NOT: pgx's connect error never
		// prints a password, so they prove the run's OUTPUT stays clean, not that
		// the redactor is right. The redactor's own edges -- the decoded form a
		// literal replace missed until it was fixed -- are pinned where it lives:
		// internal/store's TestRedactRemovesAPercentEncodedPasswordInEitherForm.
		{"postgres, a password with raw ':' and '@'", pg,
			"postgres://rumor:PLANTED:raw@pw-41@127.0.0.1:1/x?sslmode=disable", "PLANTED:raw@pw-41",
			2, regexp.MustCompile(`store: postgres`)},
		{"postgres, a percent-encoded password", pg,
			"postgres://rumor:PLANTED%3Aenc%40pw-52@127.0.0.1:1/x?sslmode=disable", "PLANTED%3Aenc%40pw-52",
			2, regexp.MustCompile(`store: postgres`)},
		{"a malformed postgres DSN", pg,
			"postgres://rumor:PLANTED-PW-77aa@[bad-host/x", "PLANTED-PW-77aa",
			2, regexp.MustCompile(`rumor:x{3,}@`)},
		{"a working sqlite DSN (the must-pass row)", filepath.Join("..", "..", "examples", "toy-store"),
			"file:" + sqliteFile + "?_pragma=busy_timeout(5000)&x=PLANTED-SQ-31c0", "PLANTED-SQ-31c0",
			3, regexp.MustCompile(`[1-9]\d* read from the store`)},
	}
	clean := 0
	for _, r := range rows {
		out, errb, code := run(t, r.dsn, "run", r.project, "--seed", "40", "--profile", "walking")
		both := out + "\n" + errb
		// THE PRESENCE PARTNER FIRST, so an absent marker cannot be an unused DSN.
		if code != r.code || !r.partner.MatchString(both) {
			t.Errorf("%s: exit %d (want %d) and %s does not appear, so the DSN was not used as this row needs\nstderr tail:\n%s",
				r.name, code, r.code, r.partner, tail(errb))
			continue
		}
		if strings.Contains(both, r.marker) || strings.Contains(both, "PLANTED") {
			t.Errorf("%s: the run printed the planted credential:\nstdout tail:\n%s\nstderr tail:\n%s", r.name, tail(out), tail(errb))
			continue
		}
		clean++
	}
	proof.Logf(t, "PROOF %d of %d DSNs carrying a planted credential were used (each row's partner matched) and none reached stdout or stderr", clean, len(rows))
}
