package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	webdriver "forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/explain"
	"forge.axonibyte.com/axonibyte/rumor/internal/ledger"
	"forge.axonibyte.com/axonibyte/rumor/internal/report"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// diagnosis is one --diagnose run's recorders and what the report says about
// the run itself (R12 d4d, rumor#142). It is built before the walk, so the walk
// can stamp what it carries, and turned into report.html after it.
type diagnosis struct {
	// out is the directory the report goes in, which the flag required to
	// exist; frames is out/frames, made here.
	out, frames string
	// recorder is the browser capture, nil when no browser started -- the
	// report then says the steps were not recorded rather than showing none.
	recorder *webdriver.Recorder
	// stamps is what the walk stamps; it forwards to the recorder and keeps
	// each position, so the transcript's steps can be placed (see placeSteps).
	stamps *stepStamps
	// transcript is the API exchanges, attached to the walk's session.
	transcript *wire.Transcript
	meta       report.Meta
	// driver is the started browser the recorder rides, nil when none.
	driver *webdriver.Driver
	// reproduction and timings are d6's reproduction check, set by
	// checkReproduction before write and nil until it runs: the cover then
	// reads "not checked" and no timing section is drawn.
	reproduction *report.Reproduction
	timings      []report.TimingRow
	// full reports the walk as run (--diagnose-full); otherwise the report is
	// of the shrink's verified final replay, and the walk is not captured.
	full bool
	// wrote says the report was written; notWritten says why not, for the
	// line stderr gives a run that asked for one and did not get it.
	wrote      bool
	notWritten string
	// pdf prints report.html to report.pdf beside it (--diagnose-format pdf,
	// R12 d5), through the same started browser.
	pdf bool
}

// stepStamps is the walk's Stamper under --diagnose: it keeps the position the
// walk stamped before each step that acted, in order, and forwards the stamp
// to the browser recorder when there is one.
type stepStamps struct {
	inner     *webdriver.Recorder
	positions []int
}

// Judge pairs the walk's verdict with the observation the handle names, on the
// recorder (schedule.Judger). With no recorder there is nothing captured to
// pair, and nothing is said: the handle was 0 and the walk never calls.
func (s *stepStamps) Judge(handle int, verdict string) error {
	if s.inner == nil {
		return nil
	}
	return s.inner.Judge(webdriver.ObsHandle(handle), verdict)
}

func (s *stepStamps) Stamp(position int, clock *int64) {
	s.positions = append(s.positions, position)
	if s.inner != nil {
		s.inner.Stamp(position, clock)
	}
}

// newDiagnosis makes frames under out and the run's recorders, and reads what
// the run knows about itself. d is the started browser, nil when none started.
func newDiagnosis(out, dir string, stages []string, profile string, seed uint64,
	sensitive []string, d *webdriver.Driver, full bool) (*diagnosis, error) {
	frames := filepath.Join(out, "frames")
	if err := os.MkdirAll(frames, 0o755); err != nil {
		return nil, fmt.Errorf("making %s: %w", frames, err)
	}
	g := &diagnosis{out: out, frames: frames, transcript: &wire.Transcript{}, stamps: &stepStamps{}, full: full}
	if d != nil {
		g.recorder = &webdriver.Recorder{Dir: frames, Sensitive: sensitive, Screenshots: true}
		g.stamps.inner, g.driver = g.recorder, d
	}
	// THE MODE SAYS WHAT WAS RECORDED, never what was asked for: "shrunk" is
	// set only once a shrunk run exists (fable, coop r12.4/63).
	g.meta = report.Meta{Seed: seed, Version: buildVersion(), Commit: projectCommit(dir),
		Stages: stages, Profile: profile, Mode: "full"}
	if full {
		g.pickUp()
	}
	// THE APPENDIX CARRIES platform.toml's VALUES, NEVER ITS TEXT (wren, coop
	// main/1556; rook's ruling, main/1558): a comment in the file is the
	// author's prose about the configuration, and one named the plant a gate
	// was reading for. Values are what the run was configured with, which is
	// the appendix's purpose. A file that does not parse is not recorded
	// rather than shown raw -- the run would not have started from it.
	if raw, err := os.ReadFile(filepath.Join(dir, "platform.toml")); err == nil {
		if doc, derr := decl.TOML(raw); derr == nil {
			if s, eerr := decl.TOMLValues(doc); eerr == nil {
				g.meta.Platform = &s
			}
		}
	}
	return g, nil
}

// buildVersion is the binary's own module version, nil when the build did not
// record one: "(devel)" is what a `go build` from a checkout reports, and it
// names no version a reader could ask for.
func buildVersion() *string {
	bi, ok := debug.ReadBuildInfo()
	if !ok || bi.Main.Version == "" || bi.Main.Version == "(devel)" {
		return nil
	}
	v := bi.Main.Version
	return &v
}

// projectCommit is the PROJECT's commit -- the directory the run walked, not
// the report's -- or nil when that directory is not a git tree (rook, coop
// r12.4/3 corrected at /4).
func projectCommit(dir string) *string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return nil
	}
	c := strings.TrimSpace(string(out))
	if c == "" {
		return nil
	}
	return &c
}

// placeSteps maps each walk step that ACTED to the position the walk stamped
// before it: the walk stamps once per acting step, in order (schedule.Walk),
// so the k-th stamp is the k-th step whose Kind is set. A step that drew
// nothing has no stamp and no position.
func placeSteps(rec schedule.Record, positions []int) map[int]int {
	at := map[int]int{}
	k := 0
	for _, s := range rec.Steps {
		if s.Kind == "" {
			continue
		}
		if k >= len(positions) {
			break
		}
		at[s.N] = positions[k]
		k++
	}
	return at
}

// input turns a walk's record and the run's recorders into the report's input.
func (g *diagnosis) input(dir string, p schedule.Project, rec schedule.Record) (report.Input, error) {
	in := report.Input{Meta: g.meta, Facts: rec.Facts}
	if g.recorder != nil {
		in.Steps = g.recorder.Steps
		if in.Steps == nil {
			in.Steps = []webdriver.StepCapture{}
		}
	}
	at := placeSteps(rec, g.stamps.positions)

	actors, err := schedule.Actors(p.Venire)
	if err == nil {
		in.Meta.Venire = &actors
	}

	in.API = []report.Positioned[wire.Exchange]{}
	for _, e := range g.transcript.Snapshot() {
		in.API = append(in.API, report.Positioned[wire.Exchange]{Position: at[e.Step], Actor: e.Actor, Value: e})
	}
	in.Direct = []report.Positioned[report.Direct]{}
	for _, j := range rec.Judgements {
		if j.Check.Source == ledger.Source(wire.SourceDirect) {
			in.Direct = append(in.Direct, report.Positioned[report.Direct]{Position: j.Seal, Actor: j.Actor,
				Value: report.Direct{Query: j.Check.Query, Of: j.Check.Of, Value: j.Check.Value}})
		}
	}
	if p.ClockControl {
		in.Advances = []report.Positioned[report.Advance]{}
		for _, f := range rec.Facts {
			if f.Kind == ledger.KindClock && f.T != nil {
				in.Advances = append(in.Advances, report.Positioned[report.Advance]{Position: f.Position,
					Actor: f.Actor, Value: report.Advance{To: *f.T}})
			}
		}
	}

	// THE STOPPING FINDING, derived when a statute decided it: its own Check,
	// on the ledger it read, rebuilt from the seal (schedule.JudgedLedger). A
	// run is not a declared case, so explain.Run names no Package or Case;
	// its Dir is the project (quill, coop r12.4/6-7).
	run := explain.Run{Statute: p.Statute, Rules: []string{engine.FindingRule, engine.AttributionRule}, Dir: dir}
	if rec.Finding != nil {
		fi := report.FindingInput{Finding: *rec.Finding, Position: at[rec.FoundAt]}
		if k := rec.FindingJudgement; k > 0 && k <= len(rec.Judgements) {
			j := rec.Judgements[k-1]
			zone, _ := bindings.ZoneNamed(p.ClockZone)
			l, lerr := schedule.JudgedLedger(rec.Facts, j.Seal, p.ClockControl, ledger.InZone(zone))
			if lerr != nil {
				return report.Input{}, lerr
			}
			fi.Check, fi.Actor, fi.Position, fi.Ledger, fi.Run = j.Check, j.Actor, j.Seal, l, run
		} else if rec.FoundAt >= 1 && rec.FoundAt <= len(rec.Steps) {
			fi.Actor = rec.Steps[rec.FoundAt-1].Actor
		}
		in.Findings = append(in.Findings, fi)
	}
	// THE WALKED FINDINGS -- page faults that did not stop the walk -- came
	// from no statute, so none has a derivation; each reads "not derived".
	for _, w := range rec.Walked {
		in.Findings = append(in.Findings, report.FindingInput{Finding: w.Finding, Actor: w.Actor, Position: at[w.At]})
	}
	return in, nil
}

// pickUp attaches the recorder to the driver: before the walk under
// --diagnose-full, and before the shrink's final replay otherwise -- never
// both, so the frames are only ever of the run the report is of.
// attach puts r on the driver, or takes the recorder off with nil.
func (g *diagnosis) attach(r *webdriver.Recorder) {
	if g.driver != nil {
		g.driver.Record(r)
	}
}

// keysOf is a replay's findings as the report keys them -- built through the
// same input and report.Build as the report itself, with that replay's own
// recorder and stamps, so both sides of the comparison are keyed by one rule.
func (g *diagnosis) keysOf(dir string, p schedule.Project, rec schedule.Record,
	recorder *webdriver.Recorder, stamps *stepStamps) ([]report.FindingKey, error) {
	shadow := *g
	shadow.recorder, shadow.stamps, shadow.transcript = recorder, stamps, &wire.Transcript{}
	in, err := shadow.input(dir, p, rec)
	if err != nil {
		return nil, err
	}
	r, err := report.Build(in)
	if err != nil {
		return nil, err
	}
	return report.Keys(r.Findings), nil
}

// checkReproduction compares the report's capture-on replay (on, recorded by
// g's own recorder) with the capture-off replay (off) and sets the cover's
// reproduction and the side-by-side timings (R12 d6 part 3).
//
// TWO EMPTY REPLAYS NEVER READ "exactly" HERE, and not because of what this
// call passes: CheckReplays gets onKeys as both its walk and its capture-on
// run, so its own guard -- a walk that found something with both replays
// empty -- cannot fire at this site. What holds is upstream (quill, coop
// main/1463-1464): a walk with no finding has nothing to shrink and so no
// shrunk run, and the diagnosis is not written (run.go's shrunk path); and
// this is called only on that shrunk path, so under --diagnose-full the
// reproduction stays nil and the cover reads "not checked".
func (g *diagnosis) checkReproduction(dir string, p schedule.Project, on, off schedule.Record,
	offRec *webdriver.Recorder, offStamps *stepStamps) error {
	onKeys, err := g.keysOf(dir, p, on, g.recorder, g.stamps)
	if err != nil {
		return err
	}
	offKeys, err := g.keysOf(dir, p, off, offRec, offStamps)
	if err != nil {
		return err
	}
	rep := report.CheckReplays(onKeys, report.ReproductionRun{Findings: offKeys},
		report.ReproductionRun{Findings: onKeys, Captured: g.recorder != nil && g.driver != nil})
	g.reproduction = &rep
	var onSteps []webdriver.StepCapture
	if g.recorder != nil {
		onSteps = g.recorder.Steps
	}
	g.timings = report.SideBySide(offRec.Steps, onSteps)
	return nil
}

func (g *diagnosis) pickUp() {
	if g.driver != nil {
		g.driver.Record(g.recorder)
	}
}

// putDown detaches the recorder from the driver once the report is written, so
// nothing after the reported walk -- the shrink's candidates -- is captured
// into a directory the report does not describe.
func (g *diagnosis) putDown() {
	if g.driver != nil {
		g.driver.Record(nil)
	}
}

// write builds the report from the walk and writes out/report.html, and says
// on stderr where it went and how many pages it would print to.
func (g *diagnosis) write(dir string, p schedule.Project, rec schedule.Record, stderr io.Writer) error {
	in, err := g.input(dir, p, rec)
	if err != nil {
		return err
	}
	r, err := report.Build(in)
	if err != nil {
		return err
	}
	if g.reproduction != nil {
		r.Cover.Reproduction = g.reproduction
	}
	if g.timings != nil {
		r.Timings = g.timings
	}
	path := filepath.Join(g.out, "report.html")
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := report.Render(f, r, g.frames); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	g.wrote = true
	_, _ = fmt.Fprintf(stderr, "run: diagnosis written to %s, about %d printed page(s)\n", path, report.EstimatePages(r))
	if !g.pdf {
		return nil
	}
	// THE PDF IS THE PAGE PRINTED BY THE STAGE'S OWN BROWSER, so a run whose
	// browser did not start has no PDF -- said, and never an empty file. The
	// report.html above is written either way.
	if g.driver == nil {
		return fmt.Errorf("report.pdf was asked for and no browser started to print it; report.html is at %s", path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pdfBound)
	defer cancel()
	pdf, err := g.driver.PrintPDF(ctx, path)
	if err != nil {
		return fmt.Errorf("printing report.pdf: %w", err)
	}
	pdfPath := filepath.Join(g.out, "report.pdf")
	if err := os.WriteFile(pdfPath, pdf, 0o644); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stderr, "run: diagnosis printed to %s\n", pdfPath)
	return nil
}

// pdfBound is how long the print may take. A report is one page the browser
// already rendered once, so a print that outlasts this has hung.
const pdfBound = 2 * time.Minute
