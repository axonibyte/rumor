// Command rumor is the command line entry point.
//
// R0.1 created exactly one subcommand, `docs --check`, which is the CLI
// surface that tag's minor bump paid for. Everything else arrives with the
// phase that owns it; R2.3 adds `check`, which is issue 44's "under one
// command" -- the three example packages run through the engine FROM THEIR
// LEDGER FILES, each finding named with the statute definition that produced
// it, against the verdict the example authored.
//
// Ported from the Rust original at 20675b3 (crates/rumor-cli/src/main.rs) for
// the pivot to Go, G1/issue 32. The three exit codes are carried unchanged,
// because .forgejo/workflows and tools/ read them: 0 on a clean check, 1 on a
// failed check, 2 on a usage error.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	// THE ZONE DATABASE IS EMBEDDED AND NOT READ OFF THE BOX (R7.5; fable's
	// ruling at coop r7/95). `[clock].zone` is refused when no zone database
	// holds the name, and unembedded that refusal is a statement about the
	// FILESYSTEM as much as the name: a host with no /usr/share/zoneinfo
	// refuses a correct `America/Chicago`, a provisioning finding wearing a
	// declaration error's clothes.
	//
	// AND IT IS THE DETERMINISM THAT PAYS FOR THE BYTES, which is the half
	// ibis's measurement at r7/92 left standing: the CI jail does hold a
	// database, so nothing was breaking -- but the landings a walk draws are
	// derived from this data at walk time and a committed seed's trace moves
	// with it (ratchet r7/93, ibis r7/94). Embedded, one database answers on
	// every box and the version a seed's row names is the BINARY's, not
	// whatever the host happened to carry.
	_ "time/tzdata"

	"forge.axonibyte.com/axonibyte/rumor/internal/attaint"
	"forge.axonibyte.com/axonibyte/rumor/internal/coverage"
	"forge.axonibyte.com/axonibyte/rumor/internal/examples"
	"forge.axonibyte.com/axonibyte/rumor/internal/explain"
	"forge.axonibyte.com/axonibyte/rumor/internal/fake"
	"forge.axonibyte.com/axonibyte/rumor/internal/validate"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

const usage = "usage: rumor docs --check\n       rumor check [--examples DIR]\n       rumor explain [--json] [--against DOC] PROJECT CASE\n       rumor validate PROJECT\n       rumor attaint [--examples DIR]\n       rumor run PROJECT [--seed N] [--steps N] [--profile NAME]\n       rumor report PROJECT [--profile NAME]\n       rumor fake-adapter [--surface FILE] [--contract VERSION] [--fail KIND] [--omit KIND.FIELD] [--id-salt S] [--stop-flow ACTION:AT:REASON[:TIMES[:THENAT]]] [--lacks KIND]\n       rumor drive http [PROJECT]"

// coverageCheck is a seam, not indirection for its own sake: it lets a test
// drive the WRITE handling below -- including the failed-write path -- without
// needing a workspace on disk to be checked first.
var coverageCheck = func() (int, error) { return coverage.Check(".") }

// examplesCheck is the same kind of seam as coverageCheck: it lets a test drive
// the argument surface, the exit codes and the failed-write path without a
// tree of examples on disk.
var examplesCheck = func(dir string, out io.Writer) (examples.Result, error) {
	return examples.Run(context.Background(), dir, out)
}

// attaintCheck is the same seam again, for R3's self-test.
var attaintCheck = func(dir string, out io.Writer) (attaint.Report, error) {
	return attaint.Run(context.Background(), dir, out)
}

// fakeAdapter is the same seam once more, for R4.1's fake adapter: it lets a
// test drive the flag surface and the exit codes without a pipe, and lets one
// drive the failed-write path.
var fakeAdapter = func(cfg fake.Config, in io.Reader, out io.Writer) error {
	return fake.Run(cfg, in, out)
}

// validateProject is the same kind of seam as the four above, for R4.3: it lets
// a test drive the argument surface and the three exit statuses without a
// project on disk.
var validateProject = func(dir string) validate.Report { return validate.Run(dir) }

// explainCase is the same kind of seam again, for R11 d2's `rumor explain`.
//
// IT IS THE WHOLE PATH IN ONE PLACE, which is the point: a case is loaded and
// evaluated by internal/examples -- the one reader of an example package's
// layout -- the derivation is built by internal/explain, and the render is
// written to the caller's stream. Nothing here decides anything; a test
// swapping this seam drives the argument surface and the exit codes without a
// tree of examples on disk, and the arm below drives the real path against the
// committed toy.
//
// AGAINST IS THE REPRODUCTION'S OTHER HALF (rook, coop r11/49 and r11/51). A
// saved derivation's reproduction block names a run and pins what it read;
// `--against DOC` re-runs the case named here, compares the new derivation's
// reproduction with DOC's, and REFUSES by name -- explain.ErrNotReproduced,
// each moved input named -- before anything is written, so a reader holding
// only the JSON learns whether the run in front of them is the one it
// describes. A matching run prints as it would without the flag.
var explainCase = func(dir, caseName string, asJSON bool, against string, out io.Writer) error {
	c, err := examples.Load(context.Background(), dir, caseName)
	if err != nil {
		return err
	}
	d, err := explain.Build(c.Finding, c.Ledger, c.Check, explain.Run{
		Package:  c.Package,
		Case:     c.Name,
		Statute:  c.Statute,
		Rules:    c.Rules,
		Dir:      dir,
		Instants: c.Instants,
	})
	if err != nil {
		return err
	}
	if against != "" {
		raw, err := os.ReadFile(against)
		if err != nil {
			return fmt.Errorf("--against: %w", err)
		}
		var doc struct {
			Reproduction *explain.Reproduction `json:"reproduction"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("--against %s is not a derivation: %w", against, err)
		}
		if doc.Reproduction == nil {
			return fmt.Errorf("--against %s carries no reproduction block, so there is nothing to compare", against)
		}
		if err := doc.Reproduction.Verify(d.Reproduction); err != nil {
			return err
		}
	}
	if asJSON {
		return explain.RenderJSON(out, d)
	}
	return explain.Render(out, d)
}

// defaultExamplesDir is where the three packages live in this repository. A
// flag overrides it, because the command is useful against another tree and
// because a test must be able to point it somewhere that does not exist.
const defaultExamplesDir = "examples"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run is separated from main so a test can drive the argument surface and read
// both streams. main itself then holds nothing but os.Exit, which is the one
// line a test cannot cover. The streams are io.Writer rather than *os.File so a
// test can supply one that fails, which is what the write handling below is
// for.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 2 && args[0] == "docs" && args[1] == "--check" {
		n, err := coverageCheck()
		if err != nil {
			// Nowhere left to report a failed write to stderr, so the verdict
			// rides on the exit code alone -- which is why 1 is returned here
			// whatever the write did.
			_, _ = fmt.Fprintf(stderr, "docs --check: %v\n", err)
			return 1
		}
		// A FAILED WRITE HERE IS NOT COSMETIC, which is why it is checked
		// rather than discarded. This line IS the check's result: CI greps it
		// for the path count, and golangci-lint flagged it unchecked (run 143,
		// errcheck). Returning 0 after it failed to arrive would report success
		// for output nobody received -- the same defect as a gate whose
		// pipeline status came from its formatter.
		if _, werr := fmt.Fprintf(stdout,
			"docs --check: %d path(s), every one mapped in docs/coverage.toml\n", n); werr != nil {
			_, _ = fmt.Fprintf(stderr, "docs --check: the check passed over %d path(s) but its result could not be written: %v\n", n, werr)
			return 1
		}
		return 0
	}
	if len(args) >= 1 && args[0] == "run" {
		dir, seed, haveSeed, steps, profile, opts, bad := parseRunArgs(args[1:])
		if bad != "" {
			_, _ = fmt.Fprintf(stderr, "run: %s\n", bad)
			_, _ = fmt.Fprintln(stderr, usage)
			return 2
		}
		return runProject(dir, seed, haveSeed, steps, profile, opts, stdout, stderr)
	}

	if len(args) >= 1 && args[0] == "report" {
		dir, profile, bad := parseReportArgs(args[1:])
		if bad != "" {
			_, _ = fmt.Fprintf(stderr, "report: %s\n", bad)
			_, _ = fmt.Fprintln(stderr, usage)
			return 2
		}
		return reportProject(dir, profile, stdout, stderr)
	}

	if len(args) >= 1 && args[0] == "explain" {
		// TWO ARGUMENTS AND NOT A FLAG: a finding is named by the package it
		// was found in and the case that produced it, and both are required
		// because nothing else identifies a finding (coop r11/3). A missing
		// one is a usage error and not an empty explanation.
		//
		// `--json` IS THE ONLY FLAG AND IT MUST COME FIRST, which is the
		// surface the other subcommands here keep: flags before positionals,
		// refused by name rather than ignored. An unknown flag is a usage
		// error, because a caller who typed one meant something by it.
		rest := args[1:]
		asJSON, against := false, ""
		for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
			switch rest[0] {
			case "--json":
				if asJSON {
					_, _ = fmt.Fprintf(stderr, "explain: --json given twice\n")
					_, _ = fmt.Fprintln(stderr, usage)
					return 2
				}
				asJSON = true
				rest = rest[1:]
			case "--against":
				if against != "" {
					_, _ = fmt.Fprintf(stderr, "explain: --against given twice\n")
					_, _ = fmt.Fprintln(stderr, usage)
					return 2
				}
				if len(rest) < 2 || rest[1] == "" {
					_, _ = fmt.Fprintf(stderr, "explain: --against needs a derivation document\n")
					_, _ = fmt.Fprintln(stderr, usage)
					return 2
				}
				against = rest[1]
				rest = rest[2:]
			default:
				_, _ = fmt.Fprintf(stderr, "explain: unknown flag %q\n", rest[0])
				_, _ = fmt.Fprintln(stderr, usage)
				return 2
			}
		}
		if len(rest) != 2 {
			_, _ = fmt.Fprintln(stderr, usage)
			return 2
		}
		if err := explainCase(rest[0], rest[1], asJSON, against, stdout); err != nil {
			// EVERY REFUSAL REACHES THE READER BY NAME. internal/explain
			// refuses a finding with no trace, an unsealed ledger, an absent
			// statute input and sources that contradict each other, and each
			// of those is a different thing to go and look at -- so the
			// message is printed whole rather than flattened to "could not
			// explain".
			_, _ = fmt.Fprintf(stderr, "explain: %v\n", err)
			return 1
		}
		return 0
	}

	if len(args) >= 1 && args[0] == "validate" {
		if len(args) != 2 {
			_, _ = fmt.Fprintln(stderr, usage)
			return 2
		}
		rep := validateProject(args[1])

		// EVERY REFUSAL, NAMED BY ITS ARM, and the could-not-run reasons kept
		// separate: docs/contract.md:57 makes those exit 2 and never 1, since a
		// project that cannot be READ is not a project that is wrong.
		for _, c := range rep.CouldNotRun {
			if _, werr := fmt.Fprintf(stdout, "validate: could not run: %s\n", c); werr != nil {
				_, _ = fmt.Fprintf(stderr, "validate: writing the verdict: %v\n", werr)
				return 2
			}
		}
		for _, ref := range rep.Refusals {
			if _, werr := fmt.Fprintf(stdout, "validate: REFUSED %s\n", ref); werr != nil {
				_, _ = fmt.Fprintf(stderr, "validate: writing the verdict: %v\n", werr)
				return 2
			}
		}
		// THE TALLY IS THE VERDICT A READER GREPS FOR, so a failed write is a
		// failed run rather than a cosmetic loss -- the rule docs --check and
		// check already follow above.
		// SKIPPED ARMS ARE NAMED IN THE VERDICT, not left to the difference
		// between two numbers: "16 of 18" tells a reader a count and "4, 5
		// skipped: the browser stage is disabled" tells them what to do.
		if len(rep.Skipped) > 0 {
			names := make([]string, 0, len(rep.Skipped))
			for arm := range rep.Skipped {
				names = append(names, arm)
			}
			sort.Strings(names)
			for _, arm := range names {
				if _, werr := fmt.Fprintf(stdout, "validate: arm %s skipped: %s\n", arm, rep.Skipped[arm]); werr != nil {
					_, _ = fmt.Fprintf(stderr, "validate: writing the verdict: %v\n", werr)
					return 2
				}
			}
		}
		if _, werr := fmt.Fprintf(stdout,
			"validate: %s -- %d of %d arm(s) evaluated; %d action(s), %d observation(s), %d case(s), %d rule(s), %d mutant(s); %d refusal(s)\n",
			rep.Project, len(rep.Evaluated), validate.TotalArms,
			rep.Actions, rep.Observations, rep.Cases, rep.Rules, rep.Mutants, len(rep.Refusals)); werr != nil {
			_, _ = fmt.Fprintf(stderr, "validate: writing the verdict: %v\n", werr)
			return 2
		}
		return rep.Exit()
	}

	if len(args) >= 1 && args[0] == "check" {
		dir := defaultExamplesDir
		rest := args[1:]
		switch {
		case len(rest) == 0:
		case len(rest) == 2 && rest[0] == "--examples":
			dir = rest[1]
		default:
			_, _ = fmt.Fprintln(stderr, usage)
			return 2
		}
		res, err := examplesCheck(dir, stdout)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "check: %v\n", err)
			return 1
		}
		// THE SAME RULE AS docs --check ABOVE: this line IS the verdict a
		// reader and a workflow grep for, so a failed write is a failed check
		// rather than a cosmetic loss.
		if _, werr := fmt.Fprintf(stdout,
			"check: %d case(s) over %d package(s) from ledger files, %d agreed, %d disagreed\n",
			res.Cases, res.Packages, res.Agreed, res.Disagreed); werr != nil {
			_, _ = fmt.Fprintf(stderr, "check: %d of %d case(s) agreed but the result could not be written: %v\n",
				res.Agreed, res.Cases, werr)
			return 1
		}
		if res.Disagreed > 0 || res.Cases == 0 {
			return 1
		}
		return 0
	}
	if len(args) >= 1 && args[0] == "attaint" {
		dir, ok := examplesDir(args[1:])
		if !ok {
			_, _ = fmt.Fprintln(stderr, usage)
			return 2
		}
		rep, err := attaintCheck(dir, stdout)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "attaint: %v\n", err)
			return 1
		}
		// EVERY REFUSAL IS PRINTED, not just the first. A drill that trips two
		// arms is a different event from one that trips the arm it was cut for,
		// and the gate reads this text rather than the exit status.
		for _, r := range rep.Refusals {
			_, _ = fmt.Fprintln(stdout, r.String())
		}
		// THE TALLY RIDES ON EVERY PATH, pass or refusal, because the counts are
		// what distinguish a clean tree from an empty one.
		if _, werr := fmt.Fprintf(stdout,
			"attaint: %d package(s), %d case(s), %d rule(s), %d mutant(s); "+
				"%d planted lie(s) corroborated of %d, %d cleared by removal, %d planted-not-control; "+
				"%d rule(s) killed, %d unmutated; %d refusal(s)\n",
			rep.Packages, rep.Cases, rep.Rules, rep.Mutants,
			rep.Corroborated, rep.PlantedCases, rep.Cleared, rep.PlantedNotControl,
			rep.KilledRules, len(rep.Unmutated),
			len(rep.Refusals)); werr != nil {
			_, _ = fmt.Fprintf(stderr, "attaint: the verdict could not be written: %v\n", werr)
			return 1
		}
		if !rep.OK() {
			return 1
		}
		return 0
	}
	// `rumor drive http [PROJECT]` IS AN ADAPTER (R13 d1, architecture (B),
	// coop r13.1/0-3): it reads the project's bindings and executes their
	// http forms, speaking the wire protocol on stdio. Like fake-adapter, its
	// stdout IS the protocol, so every report goes to stderr.
	if len(args) >= 2 && args[0] == "drive" {
		if args[1] != "http" || len(args) > 3 {
			_, _ = fmt.Fprintf(stderr, "drive: the one driver is http: rumor drive http [PROJECT]\n")
			_, _ = fmt.Fprintln(stderr, usage)
			return 2
		}
		dir := "."
		if len(args) == 3 {
			dir = args[2]
		}
		if err := driveHTTP(dir, stdin, stdout); err != nil {
			_, _ = fmt.Fprintf(stderr, "drive http: %v\n", err)
			return 1
		}
		return 0
	}
	if len(args) >= 1 && args[0] == "fake-adapter" {
		cfg, bad := fakeConfig(args[1:])
		if bad != "" {
			_, _ = fmt.Fprintf(stderr, "fake-adapter: %s\n", bad)
			_, _ = fmt.Fprintln(stderr, usage)
			return 2
		}
		if err := fakeAdapter(cfg, stdin, stdout); err != nil {
			// NO TALLY LINE HERE, unlike every other subcommand: this one's
			// stdout IS the protocol, and a human-readable verdict written to
			// it would be a message the engine's decoder has to refuse. The
			// report goes to stderr, which the contract says is free text.
			_, _ = fmt.Fprintf(stderr, "fake-adapter: %v\n", err)
			return 1
		}
		return 0
	}
	_, _ = fmt.Fprintln(stderr, usage)
	return 2
}

// fakeConfig reads `fake-adapter`'s flags. Each one exists for a named drill
// (coop breakout-r4): --contract for D6, --omit for D7, --fail for the error
// envelope, --surface for R4.2's bindings and R4.3's twin, --lacks for the
// by-name refusal of a kind an adapter does not serve, and --stop-flow for
// R9.1's retry, which is the engine's and therefore needs a flow that fails
// where a SESSION can see it rather than only in internal/fake's own tests. The
// second return is the reason the arguments were refused, empty when they were
// not.
func fakeConfig(rest []string) (fake.Config, string) {
	cfg := fake.Config{Surface: fake.Default(), Omit: map[wire.Kind]string{}}
	for len(rest) > 0 {
		if len(rest) < 2 {
			return cfg, fmt.Sprintf("%s takes a value", rest[0])
		}
		flag, value := rest[0], rest[1]
		rest = rest[2:]
		switch flag {
		case "--surface":
			// READ AND HAND OVER THE BYTES, rather than opening a handle and
			// deferring its close. Two reasons and the second is the one that
			// made CI red: a deferred close inside this LOOP would not run
			// until the function returned, and `defer f.Close()` leaves the
			// close's error unchecked, which errcheck refuses -- the lint gate
			// is the one check this jail could not run until the pinned
			// golangci-lint was installed here, and this was the first thing it
			// found (task 280-282, ci.yml red on every push of this branch).
			data, err := os.ReadFile(value)
			if err != nil {
				return cfg, fmt.Sprintf("--surface %s: %v", value, err)
			}
			s, err := fake.LoadSurface(bytes.NewReader(data))
			if err != nil {
				return cfg, err.Error()
			}
			cfg.Surface = s
		case "--contract":
			cfg.Contract = value
		case "--id-salt":
			cfg.IDSalt = value
		case "--fail":
			cfg.Fail = wire.FaultKind(value)
		case "--omit":
			kind, field, ok := strings.Cut(value, ".")
			if !ok || kind == "" || field == "" {
				return cfg, fmt.Sprintf("--omit %s: wanted KIND.FIELD, as in execute.ids", value)
			}
			cfg.Omit[wire.Kind(kind)] = field
		case "--lacks":
			// A KIND THIS ADAPTER DOES NOT SERVE, which is the witness the
			// contract version's own note rests on now that cmd/toy-adapter
			// serves `flow` (fable, coop r9/40 part three). The kind is NOT
			// checked against wire's set here: an adapter that lacks a kind
			// nobody sends is harmless, and refusing an unknown spelling would
			// make this flag a second reader of that set.
			if cfg.Lacks == nil {
				cfg.Lacks = map[wire.Kind]bool{}
			}
			cfg.Lacks[wire.Kind(value)] = true
		case "--stop-flow":
			stop, action, bad := stopFlowSpec(value)
			if bad != "" {
				return cfg, bad
			}
			if cfg.StopFlow == nil {
				cfg.StopFlow = map[string]fake.StopFlow{}
			}
			cfg.StopFlow[action] = stop
		default:
			return cfg, fmt.Sprintf("unknown flag %s", flag)
		}
	}
	return cfg, ""
}

// stopFlowSpec reads `--stop-flow ACTION:AT:REASON[:TIMES]`, the knob that makes
// the engine's retry drivable through a Session. TIMES defaults to 0, which is
// every call -- the shape that produces the SECOND failure of one wait, where
// `:1` is the retry that works.
//
// THE REASON IS NOT VALIDATED HERE and that is deliberate: wire's decoder holds
// the closed set, so a third word travels, is refused by name on the response,
// and the refusal says which word it was. Checking it twice would make this
// command a second reader of that set, and the two would drift -- which is
// exactly what `--fail KIND` already does with the fault kinds.
func stopFlowSpec(value string) (fake.StopFlow, string, string) {
	const want = "wanted ACTION:AT:REASON[:TIMES[:THENAT]], as in publish_doc_ui:2:wait:1"
	parts := strings.Split(value, ":")
	// FIELDS ARE READ THROUGH A BOUND, not by index, and the reason is what a
	// MUTANT showed: with `parts[1]` and `parts[2]` read directly, weakening the
	// arity check below does not produce a wrong message, it PANICS -- and a
	// kill that arrives as a crash takes the rest of the package's results with
	// it. Read through here, a weakened bound accepts a malformed spec instead,
	// which is what the refusal cases assert against and what a reader can act
	// on.
	field := func(i int) string {
		if i < len(parts) {
			return parts[i]
		}
		return ""
	}
	if len(parts) < 3 || len(parts) > 5 {
		return fake.StopFlow{}, "", fmt.Sprintf("--stop-flow %s: %s", value, want)
	}
	action := field(0)
	if action == "" {
		return fake.StopFlow{}, "", fmt.Sprintf("--stop-flow %s: no action named; %s", value, want)
	}
	at, err := strconv.Atoi(field(1))
	if err != nil {
		return fake.StopFlow{}, "", fmt.Sprintf("--stop-flow %s: AT %q is not a number; %s", value, field(1), want)
	}
	reason := field(2)
	if reason == "" {
		return fake.StopFlow{}, "", fmt.Sprintf("--stop-flow %s: no reason named; %s", value, want)
	}
	stop := fake.StopFlow{At: at, Reason: wire.Stop(reason)}
	if len(parts) >= 4 {
		times, terr := strconv.Atoi(field(3))
		if terr != nil {
			return fake.StopFlow{}, "", fmt.Sprintf("--stop-flow %s: TIMES %q is not a number; %s", value, field(3), want)
		}
		stop.Times = times
	}
	// THENAT IS THE LATER WAIT, and it is a fifth field rather than a second
	// flag because it only means anything beside the first four: "stop at AT
	// this many times, then at THENAT once". It exists for the branch where a
	// re-check gets FURTHER and stops somewhere else, which is progress and not
	// the `ui_timeout` finding.
	if len(parts) == 5 {
		thenAt, aerr := strconv.Atoi(field(4))
		if aerr != nil {
			return fake.StopFlow{}, "", fmt.Sprintf("--stop-flow %s: THENAT %q is not a number; %s", value, field(4), want)
		}
		stop.ThenAt = thenAt
	}
	return stop, action, ""
}

// examplesDir reads the one flag `check` and `attaint` share.
func examplesDir(rest []string) (string, bool) {
	switch {
	case len(rest) == 0:
		return defaultExamplesDir, true
	case len(rest) == 2 && rest[0] == "--examples":
		return rest[1], true
	}
	return "", false
}
