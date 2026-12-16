package run_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/fake"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// shapingProject is refusingProject's fixture with join_event ACCEPTED (status
// 200, declared and answered) and a `shape` declared on it, the fake adapter
// answering `answer` -- the same discriminator, one key over.
func shapingProject(t *testing.T, answer map[string]any) string {
	t.Helper()
	dir := refusingProjectFor(t, "join_event", 200, 200, "")
	p := filepath.Join(dir, "bindings.toml")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "response = { status = 200 }"
	if strings.Count(string(b), anchor) != 1 {
		t.Fatalf("the fixture does not carry %q exactly once, so the shape cannot be planted", anchor)
	}
	s := strings.Replace(string(b), anchor, anchor+"\nshape = { \"body.joined\" = \"bool\" }", 1)
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	sf := fake.Default()
	rec := sf.Execute["join_event"]
	rec.Response = answer
	sf.Execute["join_event"] = rec
	raw, err := json.MarshalIndent(sf, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "surface.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// AN ACCEPTED ANSWER OUT OF ITS DECLARED SHAPE IS THE FINDING `shape`, END TO
// END THROUGH THE VERB (R13 d1; vocabulary v10, fable's ruling at coop
// r13.1/5). One seed, one difference: what the system answers to an ACCEPTED
// join_event whose bindings declare `shape = { joined = "bool" }`.
//
// THE ABSENCE FIRST: answering the field at its type finds nothing and exits
// 0, so the cells after it are not satisfied by a run that always finds one.
// Then a DROPPED field is kind `absent` and a STRING where a bool is declared is
// kind `type`; each exits 3, prints `FOUND shape of kind ...` with `the walk
// continued`, and -- the half that separates this from a refusal -- the claim
// STILL APPENDS: join_event lines carry a minted handle, which a refused
// join_event never does (TestARefusedActionAppendsNoClaimAndIsRecordedAsRefused).
//
// WHAT THIS DOES NOT PROVE: anything about the wire layer, or about a real HTTP
// answer; the fake adapter answers from a surface file (quill, coop r13.1/1).
func TestAnAnswerOutOfItsDeclaredShapeIsAFindingAndTheClaimStands(t *testing.T) {
	// THE TOY'S SHAPE, {status, body} (rook, coop r13.1/14): the first cut's
	// fixture answered flat and so could not see a judge that read top-level
	// keys only.
	good := map[string]any{"status": 200.0, "body": map[string]any{"joined": true}}
	out, errb, code := run(t, "run", shapingProject(t, good), "--seed", "2", "--steps", "10")
	if code != 0 || strings.Contains(out, "FOUND shape") {
		t.Fatalf("an answer in its shape exits %d or found a shape -- the cells below would pass for a run "+
			"that always finds one\nstdout %s\nstderr %s", code, out, errb)
	}
	if !strings.Contains(out, ".join_event#") {
		t.Fatalf("the accepting run minted no join_event handle, so this arm compares nothing:\n%s", out)
	}

	for _, c := range []struct {
		name, kind string
		answer     map[string]any
		words      string
	}{
		{"dropped inside body", "absent", map[string]any{"status": 200.0, "body": map[string]any{}},
			`join_event's answer carries no "body.joined", which its shape declares as bool`},
		{"mistyped", "type", map[string]any{"status": 200.0, "body": map[string]any{"joined": "yes"}},
			`join_event's answer carries "body.joined" as string (yes), which its shape declares as bool`},
	} {
		out, errb, code := run(t, "run", shapingProject(t, c.answer), "--seed", "2", "--steps", "10")
		if code != 3 {
			t.Errorf("%s: exit %d, want 3 (a finding)\nstdout %s\nstderr %s", c.name, code, out, errb)
		}
		want := "run: FOUND shape of kind " + c.kind + " after step "
		if !strings.Contains(out, want) || !strings.Contains(out, c.words+", the walk continued") {
			t.Errorf("%s: stdout lacks %q with %q:\n%s", c.name, want, c.words, out)
		}
		if strings.Contains(out, "REFUSED") {
			t.Errorf("%s: an accepted answer out of shape was read as a refusal:\n%s", c.name, out)
		}
		if !strings.Contains(out, ".join_event#") {
			t.Errorf("%s: no join_event handle was minted, so the claim did not append -- a shape miss is "+
				"the system answering wrongly, not declining:\n%s", c.name, out)
		}
		proof.Logf(t, "PROOF %s: exit %d, %d FOUND shape line(s) of kind %s, the join_event claim minted",
			c.name, code, strings.Count(out, "FOUND shape"), c.kind)
	}
}

// A RESUMED FLOW'S ANSWER IS JUDGED TOO, AND ITS MISS BELONGS TO THE STEP THAT
// STOPPED. The resume is a second acceptance path (walk.go's resumeFlow) and
// its record is the stopped step's, not the step it runs under. The twin's
// publish_doc_ui is stopped once by the fake and completes on the re-check; its
// shape declares a field the fake's flow answer never carries, so the miss can
// only arise on the resume. THE CONTROL: the same seed with NO stop finds the
// miss at the step that drew the action, and the stop-once run must name the
// SAME step -- a resume that attributed it to the step it ran under would
// move the line.
func TestAResumedFlowsAnswerIsJudgedAndBelongsToTheStepThatStopped(t *testing.T) {
	shaped := func(t *testing.T, dir string) {
		t.Helper()
		p := filepath.Join(dir, "bindings.toml")
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		const anchor = "name = \"publish_doc_ui\"\ncontext = \"browser\""
		if strings.Count(string(b), anchor) != 1 {
			t.Fatalf("the twin does not declare publish_doc_ui as this arm edits it")
		}
		s := strings.Replace(string(b), anchor, anchor+"\nshape = { \"body.published_as\" = \"string\" }", 1)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	plainDir := filepath.Join(t.TempDir(), "twin")
	if out, err := exec.Command("cp", "-r", filepath.Join("..", "..", "examples", "twin"), plainDir).CombinedOutput(); err != nil {
		t.Fatalf("copying the twin: %v %s", err, out)
	}
	shaped(t, plainDir)
	plain, _, _ := run(t, "run", plainDir, "--seed", flowSeed, "--steps", "6")
	want := shapeLine(plain)
	if want == "" {
		t.Fatalf("the unstopped twin found no shape miss, so there is nothing for the resume to match:\n%s", plain)
	}

	dir := twinWithStopFlow(t, "publish_doc_ui:1:wait:1")
	shaped(t, dir)
	out, errb, _ := run(t, "run", dir, "--seed", flowSeed, "--steps", "6")
	if !strings.Contains(out, "publish_doc_ui") {
		t.Fatalf("seed %s did not draw the browser action, so this arm is vacuous\n%s", flowSeed, out)
	}
	if got := shapeLine(out); got != want {
		t.Errorf("the stop-once run's shape line is %q, the unstopped run's %q: the resumed answer was not "+
			"judged, or its miss was given to the step the resume ran under\nstdout %s\nstderr %s", got, want, out, errb)
	}
	proof.Logf(t, "PROOF a flow stopped once and resumed is judged on its resumed answer: %q", want)
}

// shapeLine is the run's first `FOUND shape` line, or "".
func shapeLine(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "run: FOUND shape") {
			return l
		}
	}
	return ""
}
