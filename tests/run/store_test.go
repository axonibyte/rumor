package run_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// storeEnv is the variable these arms name in [store].dsn_env. It is this
// test's own, so no operator's environment can supply it by accident.
const storeEnv = "RUMOR_TEST_STORE_DSN"

// withStore appends a [store] table to the toy's platform.toml and proves the
// edit landed (toyCopy's rule: an edit that silently does not apply is this
// package's most expensive repeated mistake).
func withStore(driver string) func(*testing.T, string) string {
	return func(t *testing.T, s string) string {
		t.Helper()
		out := s + "\n[store]\ndriver = \"" + driver + "\"\ndsn_env = \"" + storeEnv + "\"\n"
		if !strings.Contains(out, "dsn_env = \""+storeEnv+"\"") {
			t.Fatal("the [store] edit did not land")
		}
		return out
	}
}

// `run` OPENS THE STORE BEFORE ANY STAGE, OR SAYS WHY IT CANNOT (R13 d2).
//
//   - The variable [store] names is UNSET: could-not-run (2), naming the
//     variable, before the first step.
//   - The store cannot be reached: could-not-run, and the DSN is not printed.
//   - The store opens and the project declares no query: the run is
//     BYTE-IDENTICAL to the same project without [store]. That row is the
//     presence partner -- a `run` that refused every [store] would pass the
//     first two -- and it is what says an opened, unused store changes
//     nothing a reader sees.
func TestRunOpensTheDeclaredStoreOrSaysWhyItCannot(t *testing.T) {
	args := func(dir string) []string { return []string{"run", dir, "--seed", "42", "--steps", "4"} }

	t.Setenv(storeEnv, "")
	dir := toyCopy(t, withStore("sqlite"))
	out, errb, code := run(t, args(dir)...)
	if code != 2 || !strings.Contains(errb, storeEnv+" is unset or empty") {
		t.Fatalf("an unset %s: exit %d, want 2 naming it\nstdout:\n%s\nstderr:\n%s", storeEnv, code, out, errb)
	}
	if strings.Contains(out, "step 1") {
		t.Fatalf("an unset store's run took a step before refusing:\n%s", out)
	}

	secret := "pw-that-must-not-print"
	t.Setenv(storeEnv, "postgres://u:"+secret+"@127.0.0.1:1/db?connect_timeout=2")
	dir = toyCopy(t, withStore("postgres"))
	out, errb, code = run(t, args(dir)...)
	if code != 2 || !strings.Contains(errb, "did not answer a ping") {
		t.Fatalf("an unreachable store: exit %d, want 2 saying so\nstdout:\n%s\nstderr:\n%s", code, out, errb)
	}
	if strings.Contains(out+errb, secret) {
		t.Fatalf("the run printed the DSN's password:\nstdout:\n%s\nstderr:\n%s", out, errb)
	}

	plainDir := toyCopy(t, func(_ *testing.T, s string) string { return s })
	plain, plainErr, plainCode := run(t, args(plainDir)...)
	t.Setenv(storeEnv, filepath.Join(t.TempDir(), "store.db"))
	dir = toyCopy(t, withStore("sqlite"))
	out, errb, code = run(t, args(dir)...)
	// THE PROJECT'S NAME IS ITS DIRECTORY'S, and the two copies sit in
	// different numbered temp dirs, so the summary line differs by that name
	// alone (measured: "run: 003 --" against "run: 005 --"). Both are
	// normalised at exactly that token, so nothing else can be excused by it.
	norm := func(s, d string) string {
		return strings.ReplaceAll(s, "run: "+filepath.Base(d)+" -- ", "run: <project> -- ")
	}
	plain, out = norm(plain, plainDir), norm(out, dir)
	if code != plainCode || out != plain {
		t.Fatalf("an opened, unused store changed the run: exit %d vs %d without [store]; %s\n"+
			"stderr with:\n%s\nstderr without:\n%s", code, plainCode, where(plain, out), errb, plainErr)
	}
}

// where names the first byte at which two stdouts part, with both lengths and
// a window of each -- quill's lesson from rumor/2367 that an equality oracle
// must say what moved. A local copy because this branch predates
// difference_test.go on main; it folds into diffReport when the branch is
// rebased there.
func where(without, with string) string {
	n := min(len(without), len(with))
	at := n
	for i := 0; i < n; i++ {
		if without[i] != with[i] {
			at = i
			break
		}
	}
	lo := max(0, at-60)
	return fmt.Sprintf("without is %d byte(s), with is %d; they part at byte %d\n  without: %q\n  with:    %q",
		len(without), len(with), at, without[lo:min(len(without), at+60)], with[lo:min(len(with), at+60)])
}
