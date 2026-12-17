package drive_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tests/drive holds the LIVE END-TO-END ARMS OF R13's DRIVERS: every arm that
// drives through `rumor drive http` -- and, as the phase grows, through each
// later driver (rook's ruling, coop r13/19). It sits beside tests/run, which
// stays the engine's own verbs; each package keeps the 30m bound. Moved from
// tests/run in R13 d1b, the arms unchanged.

var (
	rumorBin string
	suiteDir string
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "rumor-run-bin")
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: %v\n", err)
		os.Exit(1)
	}
	// EVERY EXIT PATH CLEANS UP, not just the last one. The `defer` that stood
	// here never ran: a deferred call does not execute when the goroutine
	// leaves through os.Exit, so this package left its built binary in /tmp on
	// every run (issue 88, measured at the R5 gate and again on two boxes).
	//
	// AND THE OBVIOUS FIX COVERS ONE EXIT OF THREE. Issue 88 proposes
	// `code := m.Run(); RemoveAll(dir); os.Exit(code)`, which leaves the two
	// failure paths below still leaking -- a build that does not compile and a
	// PATH that cannot be set both exit without cleaning. One closure covers
	// every exit, including whichever one is added next.
	die := func(code int) {
		_ = os.RemoveAll(dir)
		os.Exit(code)
	}
	// AND ANYTHING ELSE THE SUITE MAKES ONCE GOES IN HERE, so the closure above
	// removes it on every exit too (issue 88's lesson): the gate-only toy copy.
	suiteDir = dir

	rumorBin = filepath.Join(dir, "rumor")
	// THE TOY PAIR IS BUILT TOO, because `examples/toy` against
	// `cmd/toy-adapter` "is the pairing that exercises the toy"
	// (tests/wire/walk_test.go) and the promoted-seed arm below runs exactly
	// that pairing through this verb. toy-adapter spawns `toy` itself when
	// TOY_ADDR is unset, so both have to be on the PATH this TestMain sets --
	// one missing is a could-not-run that looks like a walk finding nothing.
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
	// THE SUITE DOES NOT CONFIGURE THE SYSTEM'S ZONE, and it did for one
	// commit. TestMain set TOY_ZONE here so a promoted `dst-*` row would
	// replay against a toy reading the zone its project declares; fable ruled
	// at coop rumor/1780 that the zone rides the PROFILE instead -- the engine
	// sets `[adapter].zone_env` from `[clock].zone` when it opens the adapter,
	// so a row naming only `profile=` and `steps=` replays the world its own
	// declarations describe. An operator's environment is no longer part of
	// whether a promotion reproduces, which is what makes seeds.lock readable
	// on its own.
	if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: %v\n", err)
		die(1)
	}
	die(m.Run())
}

func run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(rumorBin, args...)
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
