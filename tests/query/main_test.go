package query_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tests/query holds R13 d2's ACCEPTANCE: the arms that drive a project whose
// direct observation is read from its own store (wren's brief, coop r13.2/1).
//
// THE LIMIT EVERY ARM HERE LEANS ON (fable's ruling at coop r13.2/42, stated at
// the top so arms 4 and 5 read it too): cmd/toy carries arm 3's plant
// permanently -- its store mirror never deletes a leaver's attendee row -- so
// examples/toy-store is faithful to examples/toy ONLY ON WALKS WITH NO LEAVE
// BEFORE A STORE READ. Arm 2's "same findings" is a claim about those walks and
// no others; its empty control asserts it holds no leave and fails by name if
// one appears. A walk with a leave before a store read is arm 3's subject: the
// store finds what the adapter misses.
//
// It is its own package, beside tests/drive, because d2's arms drive a store
// and not `rumor drive http` (rook's ruling at coop r13/19: one package per
// driver), and CI runs packages in parallel, so the split costs no wall clock.

var rumorBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "rumor-query-bin")
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: %v\n", err)
		os.Exit(1)
	}
	// EVERY EXIT PATH CLEANS UP (issue 88, tests/drive's TestMain): a deferred
	// call never runs through os.Exit, so one closure covers every exit.
	die := func(code int) {
		_ = os.RemoveAll(dir)
		os.Exit(code)
	}
	rumorBin = filepath.Join(dir, "rumor")
	// THE TOY PAIR IS BUILT TOO: toy-adapter spawns `toy` itself when TOY_ADDR
	// is unset, so both must be on PATH, and a missing one is a could-not-run
	// that reads like a walk finding nothing.
	for _, pkg := range []struct{ out, path string }{
		{"rumor", "./cmd/rumor"},
		{"toy", "./cmd/toy"},
		{"toy-adapter", "./cmd/toy-adapter"},
	} {
		build := exec.Command("go", "build", "-o", filepath.Join(dir, pkg.out), pkg.path)
		build.Dir = filepath.Join("..", "..")
		build.Env = append(os.Environ(), "GOTOOLCHAIN=local")
		if out, berr := build.CombinedOutput(); berr != nil {
			fmt.Fprintf(os.Stderr, "TestMain: building %s: %v\n%s\n", pkg.path, berr, out)
			die(1)
		}
	}
	if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: %v\n", err)
		die(1)
	}
	// TOY_STORE IS NEVER INHERITED FROM THE OPERATOR: every run names its own
	// store, or none, so no arm reads a file another run wrote.
	_ = os.Unsetenv("TOY_STORE")
	die(m.Run())
}

// run runs rumor with args, with TOY_STORE set to store when store is not "",
// and answers stdout, stderr and the exit code.
func run(t *testing.T, store string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(rumorBin, args...)
	cmd.Env = os.Environ()
	if store != "" {
		cmd.Env = append(cmd.Env, "TOY_STORE="+store)
	}
	var out, errb strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("running %v: %v", args, err)
	}
	return out.String(), errb.String(), code
}

// tail is the last lines of a stderr, so a failure says which error ended a
// run rather than reading as an empty finding.
func tail(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > 8 {
		lines = lines[len(lines)-8:]
	}
	return strings.Join(lines, "\n")
}
