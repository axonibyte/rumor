package query_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// AN ADAPTER THAT DIES SAYS WHY, AND ITS WORDS ARE SCRUBBED (rumor#214, fable's
// ruling at coop rumor/2696). Arm 4's first adapter launch died once in eight
// live runs as "the adapter answered nothing to the describe request and
// closed: EOF", with nothing else: internal/wire never captured the adapter's
// stderr (a nil Stderr is the null device) and never named its exit, though
// docs/contract.md:46-47 asks for the exit status in the detail.
//
// THE ADAPTER HERE PRINTS ITS OWN STORE DSN TO STDERR AND EXITS 3, which is the
// case that makes capturing stderr dangerous: toy-store's platform passes
// TOY_STORE through to the adapter, so an adapter that echoes its environment
// on the way down would put the DSN in rumor's output. The tail must enter the
// record only through the store's redaction, and a report must cite the record
// rather than carry the tail. So this cell requires, from one run:
//
//	the exit status in the could-not-run line;
//	the adapter's words present, with the DSN replaced by <dsn>;
//	the DSN itself absent from everything rumor printed;
//	neither the DSN nor the adapter's words in any file of the --diagnose
//	directory.
//
// THE STORE IS SQLITE, so no server is needed: its DSN is a file path, and the
// store's redaction replaces the whole DSN with <dsn> whatever its form.
func TestAnAdapterThatDiesSaysWhyThroughTheStoresRedaction(t *testing.T) {
	// THE ADAPTER READS A LINE BEFORE IT DIES, which forces the EOF path this
	// cell asserts on. It first died at once, racing rumor's describe write: CI
	// run 1204 (8 cpu) took the WRITE path -- "writing describe to the adapter
	// failed ... broken pipe" -- and failed this cell's "answered nothing"
	// check, while 30 of 30 local runs here took the EOF path. The exit, the
	// tail and the redaction were right on both paths; the cell was reporting
	// on timing. This is the race docs/testing-methodology.md's "A cell two
	// paths can satisfy" names, and the sibling #214 left unforced.
	project := toyStoreWithAdapter(t,
		`["/bin/sh", "-c", "read x; echo \"toy-adapter: cannot open the store at $TOY_STORE\" >&2; exit 3"]`)
	store := filepath.Join(t.TempDir(), "mirror.db")
	report := t.TempDir()

	_, errOut, code := run(t, store, "run", project, "--seed", "2", "--profile", "walking", "--diagnose", report)
	if code != 2 {
		t.Fatalf("a dead adapter is could-not-run, exit 2; got %d:\n%s", code, errOut)
	}
	for _, want := range []string{"answered nothing to the describe request", "exit status 3",
		"toy-adapter: cannot open the store at <dsn>"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("rumor's output lacks %q:\n%s", want, errOut)
		}
	}
	if strings.Contains(errOut, store) {
		t.Errorf("rumor printed the store's DSN %q, so the adapter's stderr reached the record "+
			"unredacted:\n%s", store, errOut)
	}
	files := 0
	_ = filepath.WalkDir(report, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		files++
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			t.Errorf("reading %s: %v", path, rerr)
			return nil
		}
		for _, banned := range []string{store, "cannot open the store"} {
			if strings.Contains(string(b), banned) {
				t.Errorf("the report file %s carries %q: a report cites the record and never "+
					"carries the adapter's stderr", path, banned)
			}
		}
		return nil
	})
	if !t.Failed() {
		proof.Logf(t, "PROOF a dying adapter's exit and its stderr reach rumor's output with the DSN "+
			"redacted, and the %d report file(s) carry neither", files)
	}
}

// toyStoreWithAdapter copies examples/toy-store and replaces its adapter
// command with the TOML array given.
func toyStoreWithAdapter(t *testing.T, command string) string {
	t.Helper()
	src := filepath.Join("..", "..", "examples", "toy-store")
	dst := filepath.Join(t.TempDir(), "toy-store")
	if err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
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
	}); err != nil {
		t.Fatalf("copying %s: %v", src, err)
	}
	plat := filepath.Join(dst, "platform.toml")
	b, err := os.ReadFile(plat)
	if err != nil {
		t.Fatal(err)
	}
	const old = `command = ["toy-adapter"]`
	if !strings.Contains(string(b), old) {
		t.Fatalf("%s no longer declares %s, so this cell would not replace the adapter", plat, old)
	}
	if err := os.WriteFile(plat, []byte(strings.Replace(string(b), old, "command = "+command, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}
