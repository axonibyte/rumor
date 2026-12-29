package query_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// A SHRINK WHOSE ADAPTER DIES SAYS WHY, REDACTED (rumor#218). #214 gave the
// walk a dead adapter's stderr through the store's redaction and left the
// shrink the exit and the time only. The adapter here works on its FIRST launch
// -- the walk, which finds seed 2's bug -- and on every later launch prints its
// store DSN and exits 3, so the shrink's re-open is the launch that dies.
// Required: the finding still stands, the shrink's could-not line is printed,
// the adapter's words follow with <dsn>, and the DSN itself appears nowhere.
// EVERY ASSERTION HERE HOLDS ON BOTH PATHS a dying adapter can take -- EOF or a
// broken-pipe write (CI run 1204) -- so the dying launch need not be forced.
func TestAShrinkWhoseAdapterDiesSaysWhyRedacted(t *testing.T) {
	dir := t.TempDir()
	count := filepath.Join(dir, "launches")
	script := filepath.Join(dir, "flaky-adapter")
	body := fmt.Sprintf("#!/bin/sh\n"+
		"n=$(cat %[1]s 2>/dev/null || echo 0); n=$((n+1)); echo $n > %[1]s\n"+
		"if [ \"$n\" -eq 1 ]; then exec toy-adapter \"$@\"; fi\n"+
		"echo \"toy-adapter: cannot open the store at $TOY_STORE\" >&2; exit 3\n", count)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	project := toyStoreWithAdapter(t, fmt.Sprintf("[%q]", script))
	store := filepath.Join(dir, "mirror.db")

	out, errOut, code := run(t, store, "run", project, "--seed", "2", "--profile", "walking")
	if code != 3 || !strings.Contains(out, "run: FOUND") {
		t.Fatalf("the walk must still find seed 2's bug and exit 3; got %d:\n%s\n%s", code, out, errOut)
	}
	launches, _ := os.ReadFile(count)
	if strings.TrimSpace(string(launches)) == "1" {
		t.Fatalf("the adapter was launched once, so no shrink re-opened it and this cell drove nothing")
	}
	for _, want := range []string{"run: could not shrink:", "the store's DSN redacted:",
		"toy-adapter: cannot open the store at <dsn>"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("the shrink's output lacks %q:\n%s", want, errOut)
		}
	}
	if strings.Contains(out+errOut, store) {
		t.Errorf("the store's DSN %q reached rumor's output unredacted:\n%s", store, errOut)
	}
	if !t.Failed() {
		proof.Logf(t, "PROOF a shrink whose adapter dies on re-open prints its stderr with the DSN redacted, "+
			"and the walk's finding stands (%s launch(es))", strings.TrimSpace(string(launches)))
	}
}

// VALIDATE SAYS WHY A DEAD ADAPTER DIED, REDACTED (rumor#218). validate had the
// exit and the time from #214 and no tail, because it had no store in reach to
// redact with; internal/redact gives it the store's redaction without a driver.
// Path-independent like the cell above: the exit and the tail appear whether
// the describe write or the read meets the dead adapter first.
func TestValidateSaysWhyADeadAdapterDiedRedacted(t *testing.T) {
	project := toyStoreWithAdapter(t,
		`["/bin/sh", "-c", "echo \"toy-adapter: cannot open the store at $TOY_STORE\" >&2; exit 3"]`)
	store := filepath.Join(t.TempDir(), "mirror.db")

	out, errOut, _ := run(t, store, "validate", project)
	all := out + errOut
	for _, want := range []string{"asking the adapter to describe itself", "exit status 3",
		"the store's DSN redacted:", "toy-adapter: cannot open the store at <dsn>"} {
		if !strings.Contains(all, want) {
			t.Errorf("validate's output lacks %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, store) {
		t.Errorf("the store's DSN %q reached validate's output unredacted:\n%s", store, all)
	}
	if !t.Failed() {
		proof.Logf(t, "PROOF validate prints a dead adapter's exit and its stderr with the DSN redacted")
	}
}
