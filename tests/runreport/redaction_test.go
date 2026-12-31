package runreport_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/tests/runkit"
)

// plantedTitle is the redaction fixture's secret (R12 d7b, rumor#142): the
// value the fixture's scenario enters as create_event's title, which the toy's
// event page echoes into <title> and h1#title. PLANTED THROUGH THE TOY AS IT
// IS (fable, coop main/1523): no change to cmd/toy, only to the fixture's own
// bindings, so the page is the page a real project would show.
const plantedTitle = "PLANTED-d7b-4f19"

// apiRedactionNote is the report cover's sentence on api bodies, written out
// here rather than read off internal/report, so a reworded or dropped note is
// a red and not a test agreeing with its own source.
const apiRedactionNote = "api bodies are scrubbed of the token only; [redaction].sensitive names page elements and cannot reach JSON"

// rawToken is a toy session token in the clear: the toy mints `t` and a
// sequence number, so a token is unsearchable as text and is found by the
// shapes the toy carries it in -- a URL's query and a JSON value.
var rawToken = regexp.MustCompile(`token=t[0-9]+|"token":\s*"t[0-9]+"`)

// redactionToy is examples/toy with the planted title and its two elements
// declared sensitive: h1#title, and <title>, which carries the same value --
// measured at coop r12.7/32, where "#title" alone left the head's <title> in
// every frame. One shrink candidate, as the other diagnosis arms run.
func redactionToy(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(runkit.SuiteDir, "toy-redaction-")
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, "toy")
	if err := os.CopyFS(dir, os.DirFS("../../examples/toy")); err != nil {
		t.Fatal(err)
	}
	edit := func(name, was, now string) {
		t.Helper()
		p := filepath.Join(dir, name)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), was) != 1 {
			t.Fatalf("%s no longer holds %q exactly once, so the fixture cannot be planted", name, was)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(raw), was, now, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	edit("bindings.toml", "  value = \"Standup\"\n", "  value = \""+plantedTitle+"\"\n")
	edit("platform.toml", "browser = { enabled = true }\n", "browser = { enabled = true, shrink_candidates = 1 }\n")
	f, err := os.OpenFile(filepath.Join(dir, "bindings.toml"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n[redaction]\nsensitive = [\"#title\", \"title\"]\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return dir
}

// apiRow is one timeline entry the report tags api: the API transcript.
var apiRow = regexp.MustCompile(`(?s)<div class="row" id="entry-[0-9]+">\s*<span class="tag">[0-9]+</span>\s*<span class="tag">api</span>.*?</div>\s*</div>`)

// A PLANTED SECRET REACHES NO REPORT ARTIFACT IT CAN BE KEPT FROM (R12 d7b,
// rumor#142): a real browser walk of the redaction fixture, diagnosed in full,
// and every byte the diagnosis wrote read for it (scanReport, self-tested in
// redactionscan_test.go). The PRECONDITIONS first, so a fixture that planted
// nothing fails as that and never as a clean scan: the scenario really entered
// the value (the transcript carries it), and the declared elements really
// rendered and were masked (a frame carries the mask's own mark).
//
// THEN: no session token in the clear in any file, with the redaction mark
// present where the toy put it; the planted value in no frame and in no image;
// the cover saying api bodies are scrubbed of the token only.
//
// WHAT THIS DOES NOT PROVE, said here so a green run is not read wider:
//   - PIXELS. The two frames that carry the planted value are the toy's event
//     page, whose source carries the token, so Capture WITHHOLDS their
//     screenshot by its own rule (measured: 4 withheld notes, 8 PNGs, none of
//     an event page). The screenshot's mask over a sensitive element is held by
//     internal/browser's TestTheSecretLeavesNoPixelInTheScreenshot, on pages
//     with no token.
//   - report.pdf's compressed streams: printed from report.html and nothing
//     else (quill, coop r12.7/31), kept true by internal/browser's
//     TestThePrintSendsExactlyItsTwoParameters.
//   - THE API TRANSCRIPT, which carries the planted value as the request's own
//     argument: a page selector cannot reach JSON, and the cover says so
//     (r12.4b). Whether that satisfies "not in ANY report artifact" is
//     fable's to rule into rumor#142 (coop r12.7/33-36), and this arm is held
//     to that ruling.
func TestAPlantedSecretReachesNoReportArtifactItCanBeKeptFrom(t *testing.T) {
	toy := redactionToy(t)
	out := t.TempDir()
	args := []string{"run", toy, "--profile", "clicking", "--seed", "7", "--steps", "20", "--browser-check",
		"--diagnose", out, "--diagnose-full"}
	stdout, stderr, code := run(t, args...)
	pair.Require(t, stdout, stderr)
	if code != 3 || !strings.Contains(stderr, "run: diagnosis written to "+filepath.Join(out, "report.html")) {
		t.Fatalf("the diagnosed run exited %d and did not say it wrote the report:%s\n%s", code, diagnosis(stdout+"\n"+stderr), stderr)
	}
	raw, err := os.ReadFile(filepath.Join(out, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)

	// PRECONDITION 1: the scenario entered the value.
	rows := apiRow.FindAllString(page, -1)
	carried := 0
	for _, r := range rows {
		carried += strings.Count(r, plantedTitle)
	}
	if carried == 0 {
		t.Fatalf("no api row carries %q among %d api row(s): the scenario never entered the secret, so a clean "+
			"scan would prove nothing", plantedTitle, len(rows))
	}
	// PRECONDITION 2: the declared elements rendered and were masked.
	frames, err := filepath.Glob(filepath.Join(out, "frames", "*.html"))
	if err != nil || len(frames) == 0 {
		t.Fatalf("no frame files under %s: %v", out, err)
	}
	// It is read off the ELEMENT, h1#title, which a frame carries masked or
	// not, and never off the mask's own mark: a precondition that read
	// "[masked]" made the dropped-mask mutant fail here, as "never rendered",
	// instead of by the leak it is (measured).
	rendered, maskedFrames, redactedTokens := 0, 0, 0
	for _, f := range frames {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), `id="title"`) {
			rendered++
		}
		if strings.Contains(string(b), "[masked]") {
			maskedFrames++
		}
		// The mark is internal/browser's Redacted, "<token redacted>",
		// written out here rather than imported.
		redactedTokens += strings.Count(string(b), "token=<token redacted>")
	}
	if rendered == 0 {
		t.Fatalf("no frame of %d carries h1#title: the declared element never rendered, so a clean scan would "+
			"prove nothing", len(frames))
	}

	// THE TOKEN: nowhere in the clear, in any file, transcript included; and
	// the redaction mark present, so "nowhere" is the token REPLACED and not a
	// page that never held one.
	var clear []string
	err = filepath.WalkDir(out, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		if m := rawToken.Find(b); m != nil {
			rel, _ := filepath.Rel(out, p)
			clear = append(clear, rel+": "+string(m))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(clear) != 0 {
		t.Errorf("a session token in the clear: %v", clear)
	}
	if redactedTokens == 0 {
		t.Errorf("no frame carries the token's redaction mark: the toy's page puts the token in its URLs, so its " +
			"absence means the frames never held the page that carries one")
	}

	// THE PLANTED VALUE: no frame file, no PNG, no image inlined in the page.
	// report.html's TEXT is read below, against the transcript, and not here.
	leaks, files, images := scanReport(t, out, []string{plantedTitle})
	var kept []string
	for _, l := range leaks {
		if l != "report.html carries secret 0 as text" {
			kept = append(kept, l)
		}
	}
	if len(kept) != 0 {
		t.Errorf("the planted value reached an artifact the mask keeps it from: %v", kept)
	}
	if images == 0 {
		t.Errorf("the scan read %d file(s) and no image, so the screenshots went unread", files)
	}
	if maskedFrames != rendered {
		t.Errorf("%d frame(s) carry h1#title and %d carry the mask's mark: a declared element went unmasked",
			rendered, maskedFrames)
	}
	// report.html's text: every occurrence is inside an api row (pending
	// fable's ruling on the transcript, see above).
	if total := strings.Count(page, plantedTitle); total != carried {
		t.Errorf("report.html carries the planted value %d time(s), %d of them in api rows: %d are outside the "+
			"transcript", total, carried, total-carried)
	}

	// THE COVER SAYS what the transcript keeps.
	if !strings.Contains(page, apiRedactionNote) {
		t.Errorf("the cover does not carry %q, and the transcript carries the planted value", apiRedactionNote)
	}
	proof.Logf(t, "PROOF the redaction fixture's planted value reached no frame and no image of %d file(s) and "+
		"%d image(s); %d frame(s) masked it, %d token(s) redacted in frames, none in the clear; %d occurrence(s) "+
		"in api rows, under the cover's note", files, images, maskedFrames, redactedTokens, carried)
}
