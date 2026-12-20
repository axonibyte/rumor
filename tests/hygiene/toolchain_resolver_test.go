package hygiene

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// THE TOOLCHAIN RESOLVERS IN ci.yml PICK THE FIRST NAME THAT IS ON PATH, so the
// ORDER of the names is the whole decision. 7e2d6a0 taught them go127 and wrote
// `for c in go go127 go126 go125`, and run 719 still compiled with go1.26.10:
// the runner's bare `go` IS go1.26.10, it is found first, and go127 is never
// reached. Nothing caught it, because nothing in the tree read the resolvers at
// all (rook, coop rumor/1979). These two arms are that oracle.
//
// A RESOLVER IS KEYED ON ITS GRAMMAR, NOT ON THE WORD "go". ci.yml also loops
// over every Go name to PRINT each one's version -- a probe that assigns
// nothing and breaks on nothing, where order changes only the print order. A
// search for `for c in go` counts that probe as a resolver, which is how "ten
// places" was counted for nine. The pick is the loop whose body assigns GO or
// FMT and breaks.
var (
	resolverLoop = regexp.MustCompile(`^\s*for c in ([a-z0-9 ]+); do$`)
	resolverPick = regexp.MustCompile(`\{ (GO|FMT)="\$c"; break; \}`)
	anyPick      = regexp.MustCompile(`(GO|FMT)="\$c"`)
)

func ciLines(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", ".forgejo", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("reading ci.yml: %v", err)
	}
	return strings.Split(string(raw), "\n")
}

// workflow is one file under .forgejo/workflows, read whole.
type workflow struct {
	name  string
	lines []string
}

// workflows reads EVERY workflow, and the directory is the list. The arms
// above and below that take ciLines read ci.yml alone, and for the ones that
// now take this instead that was the narrowing rumor#155 is: tag-pipeline.yml
// resolves a toolchain twice, in the same shell grammar, to compile the
// RELEASE -- and it went on trying go127 first for twenty-six days after
// ci.yml stopped, with every arm in this file green, because no arm that
// knows which numbered name should lead had ever opened it. A file named here
// would be the same defect one file later, so no file is named: a workflow
// added tomorrow is read tomorrow, and one with no resolver adds nothing.
func workflows(t *testing.T) []workflow {
	t.Helper()
	dir := filepath.Join("..", "..", ".forgejo", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("listing the workflows: %v", err)
	}
	var out []workflow
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yml") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("reading %s: %v", e.Name(), err)
		}
		out = append(out, workflow{e.Name(), strings.Split(string(raw), "\n")})
	}
	if len(out) == 0 {
		t.Fatalf("no .yml under %s: there is no workflow to read, and a pass would be a pass on nothing", dir)
	}
	return out
}

// declaredToolchain turns go.mod's directive into the name a FreeBSD box
// installs that toolchain under: `go 1.26.0` is `go126`. It returns the
// directive as written, for messages, and the name.
func declaredToolchain(t *testing.T) (directive, name string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatalf("reading go.mod: %v", err)
	}
	m := regexp.MustCompile(`(?m)^go (\d+)\.(\d+)`).FindStringSubmatch(string(raw))
	if m == nil {
		t.Fatalf("go.mod states no `go <major>.<minor>` directive, so this arm has no rule to " +
			"derive and cannot say which toolchain a resolver should lead with")
	}
	return m[0], "go" + m[1] + m[2]
}

// TestEveryToolchainResolverTriesTheBareNameLast is the structural half: over
// EVERY resolver in the file, the unnumbered name comes last. Before any
// numbered name, it shadows every newer toolchain the runner carries.
func TestEveryToolchainResolverTriesTheBareNameLast(t *testing.T) {
	lines := ciLines(t)
	sites, assignments := 0, 0
	for _, l := range lines {
		assignments += len(anyPick.FindAllString(l, -1))
	}
	for i := 0; i+1 < len(lines); i++ {
		m := resolverLoop.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		p := resolverPick.FindStringSubmatch(lines[i+1])
		if p == nil {
			continue // the version probe: it picks nothing, so its order decides nothing
		}
		sites++
		bare := map[string]string{"GO": "go", "FMT": "gofmt"}[p[1]]
		names := strings.Fields(m[1])
		for j, n := range names {
			if n == bare && j != len(names)-1 {
				t.Errorf("ci.yml:%d resolves %s as %v, with bare %q at position %d of %d: "+
					"the first name on PATH wins, so a bare name ahead of the numbered ones "+
					"shadows every newer toolchain the runner has -- run 719 compiled with "+
					"go1.26.10 while go1.27.4 was installed", i+1, p[1], names, bare, j+1, len(names))
			}
		}
	}
	// THE VACUITY GUARD IS A SELF-CONSISTENCY CHECK, NOT A COUNT TO KEEP. An
	// exact "9 and 1" would rot the first time anyone added a resolver, and the
	// usual answer to a rotted number is to edit it. Instead every assignment of
	// GO or FMT from $c in the file must sit in a loop this arm recognised: two
	// counts derived from the same file, so a resolver written in a shape the
	// regexes miss -- which would let this arm pass on nothing -- is a failure.
	if sites == 0 || sites != assignments {
		t.Errorf("recognised %d resolver loop(s) but the file assigns GO or FMT from $c %d "+
			"time(s): a resolver this arm cannot read is one whose order it cannot check",
			sites, assignments)
	}
	// THE PROOF LINE IS GATED ON THE VERDICT. Printed unconditionally it said
	// "every one of the file's 10 GO/FMT picks recognised" on the very run where
	// the guard above had just found 9 -- and ci.yml MINES PROOF lines out of
	// test.log, so a failing arm would have published a passing claim.
	if !t.Failed() {
		proof.Logf(t, "PROOF %d resolver(s) in ci.yml, every one trying its bare name last, and "+
			"every one of the file's %d GO/FMT picks recognised", sites, assignments)
	}
}

// TestAResolverPicksTheNumberedToolchainOverABareOldOne is the behavioural half,
// so the structural rule above is shown to MEAN what it claims: the first GO
// resolver is cut out of ci.yml and RUN, under a PATH holding stub toolchains.
func TestAResolverPicksTheNumberedToolchainOverABareOldOne(t *testing.T) {
	lines := ciLines(t)
	var loop []string
	for i := 0; i+1 < len(lines) && loop == nil; i++ {
		if resolverLoop.MatchString(lines[i]) && strings.Contains(lines[i+1], `{ GO="$c"; break; }`) {
			for j := i; j < len(lines); j++ {
				loop = append(loop, lines[j])
				if strings.TrimSpace(lines[j]) == "done" {
					break
				}
			}
		}
	}
	if loop == nil {
		t.Fatal("no GO resolver found in ci.yml, so there is nothing to drive")
	}

	run := func(t *testing.T, stubs map[string]string) string {
		t.Helper()
		return runResolver(t, loop, stubs)
	}

	// run 719's runner exactly: an old bare `go` beside a newer go127.
	t.Run("an old bare go beside go127", func(t *testing.T) {
		if got := run(t, map[string]string{"go": "go1.26.10", "go127": "go1.27.4"}); got != "PICKED=go127" {
			t.Errorf("got %q, want PICKED=go127: the resolver chose the bare go1.26.10 "+
				"over an installed go1.27.4", got)
		}
	})
	// AND THE BARE NAME IS STILL THE FALLBACK. Moving it last must not lose it: a
	// box carrying only an unnumbered `go` still gets a toolchain.
	t.Run("a bare go alone", func(t *testing.T) {
		if got := run(t, map[string]string{"go": "go1.27.4"}); got != "PICKED=go" {
			t.Errorf("got %q, want PICKED=go: a box with only a bare go was left with "+
				"no toolchain", got)
		}
	})
}

// runResolver runs one resolver loop, cut out of a workflow, under a PATH that
// holds nothing but the named stub toolchains, and reports what it picked.
func runResolver(t *testing.T, loop []string, stubs map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, version := range stubs {
		body := "#!/bin/sh\necho \"go version " + version + " freebsd/amd64\"\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script := strings.Join(loop, "\n") + "\necho \"PICKED=$GO\"\n"
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Env = []string{"PATH=" + dir}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("running the extracted resolver: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestEveryWorkflowResolverPicksTheDeclaredToolchainOnABoxThatHasThemAll is the
// behavioural half of the leader rule, as the arm above is of the bare-name one,
// and it is the only thing in the tree that RUNS tag-pipeline.yml's resolvers
// before a tag does.
//
// THAT WORKFLOW RUNS ONLY ON A TAG. No push exercises it, so a change to the
// order its two resolvers try is first executed by the release it compiles
// (rook, coop r12/73). So each GO resolver in every workflow is cut out and run
// here under a PATH holding a stub for EVERY name the loop itself tries -- the
// box that has them all, which is the box where order is the whole decision --
// and it must pick the toolchain go.mod declares.
//
// WHAT THIS DOES NOT PROVE. It runs the loop and nothing after it: not that the
// step then compiles with what the loop picked, not that the runner carries the
// declared toolchain at all, and nothing about the pipeline's signing or
// publishing. The first is the build step's own PROOF line (`compiled by:`),
// read off the first real tag; the second is a provisioning fact no test in a
// tree can hold.
func TestEveryWorkflowResolverPicksTheDeclaredToolchainOnABoxThatHasThemAll(t *testing.T) {
	directive, want := declaredToolchain(t)
	driven, picks := 0, 0
	for _, wf := range workflows(t) {
		for _, l := range wf.lines {
			picks += strings.Count(l, `{ GO="$c"; break; }`)
		}
		for i := 0; i+1 < len(wf.lines); i++ {
			m := resolverLoop.FindStringSubmatch(wf.lines[i])
			if m == nil || !strings.Contains(wf.lines[i+1], `{ GO="$c"; break; }`) {
				continue
			}
			var loop []string
			for j := i; j < len(wf.lines); j++ {
				loop = append(loop, wf.lines[j])
				if strings.TrimSpace(wf.lines[j]) == "done" {
					break
				}
			}
			stubs := map[string]string{}
			for _, n := range strings.Fields(m[1]) {
				stubs[n] = "stub-" + n
			}
			driven++
			if got := runResolver(t, loop, stubs); got != "PICKED="+want {
				t.Errorf("%s:%d resolves %v, and on a box carrying every one of those names it gave %q, "+
					"want PICKED=%s: go.mod declares %s, and this step would compile with a toolchain "+
					"the module never asked for", wf.name, i+1, strings.Fields(m[1]), got, want, directive)
			}
		}
	}
	// Two counts from the same files, as in the first arm: a GO pick this arm
	// did not drive is a resolver whose behaviour nobody ran.
	if driven == 0 || driven != picks {
		t.Errorf("drove %d GO resolver(s) but the workflows pick GO from $c %d time(s): a resolver "+
			"in a shape this arm cannot cut out is one it did not run", driven, picks)
	}
	if !t.Failed() {
		proof.Logf(t, "PROOF all %d GO resolver(s) across the workflows, run under a PATH holding every "+
			"name each one tries, pick %s -- the toolchain %s declares", driven, want, directive)
	}
}

// TestEveryListOfGoToolchainNamesInTheTreePutsTheBareNameLast is the arm the
// two above should have been from the start. They read ci.yml ALONE, and that
// was a narrowing nobody stated: the same bare-first order survived in
// tag-pipeline.yml (the RELEASE build, which did not even know go127), in three
// docs/cli.md run blocks the release gate executes, in release-gate.py's
// docs-stale arm, in d4control.py, in two Go suites that enumerate the build,
// and in docsrun_test.go's hint, which PRESCRIBED the old order to whoever
// read the failure (rook, coop rumor/2002). Every one of them was a resolver
// whose first name wins, in four languages.
//
// SO THIS ARM KEYS ON THE NAMES, NOT ON A LANGUAGE'S GRAMMAR. Any run of two or
// more Go toolchain names -- `go`, or `go` and three digits -- joined only by
// spaces, commas, quotes and brackets is a list of toolchains, whatever syntax
// holds it; and in every such list the bare name comes last or not at all. A
// presence probe, whose order decides nothing, is held to the same rule rather
// than exempted: an exemption is a judgement the arm would have to make, and
// reordering a probe costs nothing.
var toolchainRun = regexp.MustCompile(`\bgo(?:1[0-9]{2})?\b(?:[\s,"'()\[\]{}` + "`" + `]+\bgo(?:1[0-9]{2})?\b)+`)
var toolchainName = regexp.MustCompile(`\bgo(?:1[0-9]{2})?\b`)

// treeListExempt is EXACTLY what this arm does not read, each with its reason.
//   - this file: it quotes the defective order in prose, and its fixtures must.
//   - docs/testing-methodology.md's one line: a case study recording what the
//     workflows resolved AT THE TIME. Rewriting it to today's order would make
//     the history false; it is exempt by its exact text, so a NEW occurrence
//     anywhere in that document is still read.
//   - CHANGELOG.md's one line: a RELEASED entry, which describes what that
//     version shipped. Same reason, same exactness.
var treeListExempt = map[string]string{
	"tests/hygiene/toolchain_resolver_test.go": "",
	"docs/testing-methodology.md":              "settled this — resolve `go go126 go125`, then",
	"CHANGELOG.md":                             "sites and `tag-pipeline.yml` at two: resolve the first of `go`, `go126`,",
}

// toolchainList is one list of Go toolchain names, where the tree holds it.
type toolchainList struct {
	rel   string
	line  int
	names []string
}

// listsOn reads one line for its lists of toolchain names. A run with no
// numbered name in it is not one: "go go" in prose is not a list of toolchains.
func listsOn(line string) [][]string {
	var out [][]string
	for _, run := range toolchainRun.FindAllString(line, -1) {
		names := toolchainName.FindAllString(run, -1)
		if firstNumbered(names) != "" {
			out = append(out, names)
		}
	}
	return out
}

// firstNumbered is the first name in a list that is not the bare one, or "".
func firstNumbered(names []string) string {
	for _, n := range names {
		if n != "go" {
			return n
		}
	}
	return ""
}

// treeToolchainLists reads every tracked file for its lists, skipping exactly
// what exempt names: a whole file where the text is empty, otherwise the lines
// holding that text.
func treeToolchainLists(t *testing.T, exempt map[string]string) (lists []toolchainList, files int) {
	t.Helper()
	root := filepath.Join("..", "..")
	out, err := exec.Command("git", "-C", root, "ls-files").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	for _, rel := range strings.Fields(string(out)) {
		exemptLine, isExempt := exempt[rel]
		if isExempt && exemptLine == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil || strings.ContainsRune(string(raw[:min(len(raw), 8000)]), 0) {
			continue // unreadable or binary: no list of names lives there
		}
		files++
		for n, line := range strings.Split(string(raw), "\n") {
			if isExempt && strings.Contains(line, exemptLine) {
				continue
			}
			for _, names := range listsOn(line) {
				lists = append(lists, toolchainList{rel, n + 1, names})
			}
		}
	}
	return lists, files
}

func TestEveryListOfGoToolchainNamesInTheTreePutsTheBareNameLast(t *testing.T) {
	found, files := treeToolchainLists(t, treeListExempt)
	lists := len(found)
	for _, l := range found {
		for j, nm := range l.names {
			if nm == "go" && j != len(l.names)-1 {
				t.Errorf("%s:%d lists Go toolchains as %v with the bare name at position %d of %d: "+
					"wherever such a list is a resolver the first name on PATH wins, so a bare `go` "+
					"ahead of the numbered ones shadows every newer toolchain the box carries",
					l.rel, l.line, l.names, j+1, len(l.names))
			}
		}
	}
	if lists == 0 {
		t.Fatalf("read %d file(s) and found no list of Go toolchain names at all: the arm's pattern "+
			"has stopped matching the tree, and a pass here would be a pass on nothing", files)
	}
	if !t.Failed() {
		proof.Logf(t, "PROOF %d list(s) of Go toolchain names across %d tracked file(s), every one with the bare name last",
			lists, files)
	}
}

// TestEveryResolverLeadsWithTheToolchainGoModDeclares is the SEMANTIC half,
// and it exists because the structural one above cannot see this.
//
// WHAT THE OTHER ARM MISSES. It holds the bare name LAST, which stops a stock
// `go` shadowing the numbered ones. It says nothing about the order AMONG the
// numbered names -- so for nineteen days ci.yml resolved `go127` first and
// every run compiled under go1.27.4 while go.mod declared `go 1.26.0`, with
// this file green throughout. That was a deliberate remedy (GO-2026-6859 was
// unfixed in the go126 the jail had, ibis coop main/801), not an accident; but
// a remedy and a drift look identical to a test that only checks the tail.
//
// SO THE RULE IS DERIVED FROM go.mod RATHER THAN WRITTEN HERE. The arm reads
// the directive, turns `1.26.0` into the package name `go126`, and requires
// every resolver to try that name before any other numbered one. Nobody has to
// retype a literal when the directive moves: raise go.mod to 1.27 and this arm
// demands go127 leads, which is the other half of the choice cal was given
// (coop main/1016) and the shape that cannot go stale.
//
// IT IS NOT A PIN. A bare `go` still wins when the jail has one -- the
// operator's call, as ci.yml says -- and names for OTHER versions may follow in
// any order; what is fixed is that the declared toolchain is tried first.
//
// AND IT READ ci.yml ALONE, WHICH WAS THE SAME NARROWING THE BARE-NAME ARM HAD
// (rumor#155). On 2026-11-18 ci.yml's ten loops moved to go126 and nothing else
// did: the two Go suites that enumerate the build, release-gate.py's docs-stale
// arm, d4control.py, drive-gomod-accuracy.py and BOTH of tag-pipeline.yml's
// resolvers -- the release build -- went on trying go127 first. On a box with
// both, the tree was tested under one compiler and enumerated, gated and
// released under another, and this arm was green, because a rule about every
// resolver had been written against one file. rook listed five (rumor#155); the
// release build was not among them and was found by counting every list in the
// tree (coop r12/72), which is why the reading below names no file.
//
// SO IT HAS TWO HALVES NOW, AND THEY ARE THE TWO KEYS THE BARE-NAME RULE HAS.
//
//   - BY GRAMMAR, over every workflow: the shell loops that pick, read exactly
//     as before, gofmt's resolver included.
//   - BY NAME, over every tracked file: in ANY list of toolchain names, in any
//     language, the first numbered name is the declared one. That is what reads
//     a Go slice and a Python tuple, and it reads the failure messages and the
//     help text beside them too, since each is a list of the same names: a
//     message left naming go127 first fails here like the loop it describes.
//
// A PROBE AND A SET ARE HELD TO IT RATHER THAN EXEMPTED, for the reason the
// bare-name arm gives: telling a list whose order decides something from one
// whose order decides nothing is a judgement this arm would have to make, and
// putting go126 first in a probe costs nothing.
//
// A LIST MUST SIT ON ONE LINE. The reading is by line, so a list wrapped across
// two is read as two, and the tail of one -- `go125, go` -- leads with the
// wrong name. That is refused rather than excused: a rule that forgave a list
// holding one numbered name would forgive the resolver `go127 go` with it.
//
// WHAT THE NAME HALF DOES NOT PROVE. It reads the ORDER OF NAMES ON A LINE. It
// does not know that a list is the one a loop iterates, so it would pass a
// correct tuple beside code that ignores it; it does not pair a message with
// its loop beyond the leader, which only the shell grammar's fourth arm does;
// and it reads `go` names only, not gofmt's, which no file but ci.yml resolves.
// What a workflow's loop actually PICKS is the behavioural arm above.
func TestEveryResolverLeadsWithTheToolchainGoModDeclares(t *testing.T) {
	directive, want := declaredToolchain(t)
	numbered := regexp.MustCompile(`^go[0-9]+$|^gofmt[0-9]+$`)

	// BY GRAMMAR. Each recognised resolver is remembered by where it is, for the
	// guard between the two halves below.
	checked := 0
	shellSites := map[string][]string{}
	for _, wf := range workflows(t) {
		rel := ".forgejo/workflows/" + wf.name
		for i := 0; i+1 < len(wf.lines); i++ {
			loop := resolverLoop.FindStringSubmatch(wf.lines[i])
			if loop == nil {
				continue
			}
			if resolverPick.FindStringSubmatch(wf.lines[i+1]) == nil {
				continue // the version probe again: it picks nothing
			}
			names := strings.Fields(loop[1])
			// The gofmt resolvers carry gofmt126/gofmt127; the rule is the same one
			// keyed to the same directive, so the expected leader is prefixed to match.
			lead := want
			if strings.HasPrefix(names[0], "gofmt") {
				lead = "gofmt" + strings.TrimPrefix(want, "go")
			} else {
				shellSites[rel+":"+strconv.Itoa(i+1)] = names
			}
			var first string
			for _, n := range names {
				if numbered.MatchString(n) {
					first = n
					break
				}
			}
			if first == "" {
				t.Errorf("%s:%d resolves %v with no numbered name at all: the bare name is the "+
					"jail's choice of version, so this loop cannot honour go.mod's directive", wf.name, i+1, names)
				continue
			}
			checked++
			if first != lead {
				t.Errorf("%s:%d resolves %v, trying %q before %q. go.mod declares %s, so this workflow "+
					"would compile with a toolchain the module never asked for -- which is exactly what "+
					"ran for nineteen days with the bare-name arm green (coop main/1016)",
					wf.name, i+1, names, first, lead, directive)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no resolver with a numbered name was checked, so this arm proved nothing: " +
			"either the workflows' loops changed shape or the regexes no longer read them")
	}

	// BY NAME.
	found, files := treeToolchainLists(t, treeLeaderExempt)
	seen := map[string]bool{}
	holding := map[string]bool{}
	for _, l := range found {
		seen[l.rel+":"+strconv.Itoa(l.line)] = true
		holding[l.rel] = true
		if first := firstNumbered(l.names); first != want {
			t.Errorf("%s:%d lists Go toolchains as %v, with %q the first numbered name. go.mod declares "+
				"%s, so wherever this list is a resolver it tries a toolchain the module never asked "+
				"for before the one it did, and wherever it is a message it tells the reader the wrong "+
				"name to install -- %s leads, as in ci.yml. (If this is the TAIL of a list wrapped from "+
				"the line above, keep the list on one line: this arm reads lines.)",
				l.rel, l.line, l.names, first, directive, want)
		}
	}
	if len(found) == 0 {
		t.Fatalf("read %d file(s) and found no list of Go toolchain names at all: the name half's "+
			"pattern has stopped matching the tree, and a pass here would be a pass on nothing", files)
	}
	// THE TWO HALVES CHECK EACH OTHER, AND THAT IS THE NAME HALF'S VACUITY GUARD.
	// Every GO resolver the grammar recognised is a list of names on a line, so
	// the name half must have read a list on that very line. Two patterns, one
	// file: if the name pattern rots it stops seeing lines the grammar still
	// does, and that is a failure here instead of a quiet pass on fewer lists.
	for at, names := range shellSites {
		if !seen[at] {
			t.Errorf("%s is a resolver over %v by the shell grammar, and the name half read no list "+
				"there: it is passing on lists it can no longer see", at, names)
		}
	}
	if !t.Failed() {
		proof.Logf(t, "PROOF go.mod declares %s; all %d shell resolver(s) across the workflows lead with "+
			"the matching numbered toolchain, and so does every one of the %d list(s) of toolchain names "+
			"in the %d tracked file(s) that hold one", directive, checked, len(found), len(holding))
	}
}

// treeLeaderExempt is EXACTLY what the name half above does not read.
//   - this file: it quotes the defective orders in prose, and its fixtures must.
//   - CHANGELOG.md's one line: a RELEASED entry (0.1.79) quoting the stale
//     message as it was printed. It is exempt by its exact text, so a new
//     occurrence anywhere else in the changelog is still read.
var treeLeaderExempt = map[string]string{
	"tests/hygiene/toolchain_resolver_test.go": "",
	"CHANGELOG.md": `not: nine GO messages went on saying "no go127, go126, go125 or go", and the`,
}

// TestTheLeaderRuleRefusesEachShapeTheDefectWasWrittenIn is the name half's
// own test. The lines are the ones rumor#155 was, as they stood at v0.1.83 --
// a Go slice, a Python tuple, a shell loop, a failure message, a help string --
// beside each one as it stands now. A reader that cannot tell the first of each
// pair from the second in every one of those syntaxes is not reading them, and
// the arm above would be green over files it never understood.
func TestTheLeaderRuleRefusesEachShapeTheDefectWasWrittenIn(t *testing.T) {
	for _, c := range []struct {
		shape, was, now string
	}{
		{"a Go slice",
			`	for _, c := range []string{"go127", "go126", "go125", "go"} {`,
			`	for _, c := range []string{"go126", "go127", "go125", "go"} {`},
		{"a Python tuple",
			`    for candidate in ("go127", "go126", "go125", "go"):`,
			`    for candidate in ("go126", "go127", "go125", "go"):`},
		{"a shell loop",
			`          for c in go127 go126 go125 go; do`,
			`          for c in go126 go127 go125 go; do`},
		{"a failure message",
			`	t.Fatal("no go127, go126, go125 or go on PATH: this gate cannot enumerate anything")`,
			`	t.Fatal("no go126, go127, go125 or go on PATH: this gate cannot enumerate anything")`},
		{"a help string",
			`                    help="go binary (default: the first of go127, go126, go125, go on "`,
			`                    help="go binary (default: the first of go126, go127, go125, go on "`},
	} {
		was, now := listsOn(c.was), listsOn(c.now)
		if len(was) != 1 || len(now) != 1 {
			t.Errorf("%s: read %d list(s) in the old line and %d in the new, want one in each: "+
				"the pattern does not read this syntax", c.shape, len(was), len(now))
			continue
		}
		if got := firstNumbered(was[0]); got != "go127" {
			t.Errorf("%s: the line as it stood leads with %q by this reader, want go127: it would not "+
				"have been refused", c.shape, got)
		}
		if got := firstNumbered(now[0]); got != "go126" {
			t.Errorf("%s: the line as it stands leads with %q by this reader, want go126", c.shape, got)
		}
	}
	// The tail of a wrapped list IS refused, which is why a list sits on one line.
	if tail := listsOn(`# go125, go that exists -- the bare name LAST`); len(tail) != 1 || firstNumbered(tail[0]) != "go125" {
		t.Errorf("the tail of a wrapped list read as %v, want one list led by go125", tail)
	}
	// And prose that merely repeats the bare name is not a list at all.
	if prose := listsOn(`a bare go, go figure`); len(prose) != 0 {
		t.Errorf("prose with no numbered name read as %v, want no list", prose)
	}
}

// TestEveryResolvedToolchainIsAlsoTheBareNameInItsStep is the third arm, and it
// exists because the other two check WHICH Go a step chooses and neither checks
// what the step's own `go` resolves to AFTERWARDS.
//
// RUN 1287 IS THE CASE. With go126 leading, the vulnerability step's $GO was
// go1.26.11 and govulncheck was rebuilt under it -- and govulncheck SHELLS OUT
// to the bare `go`, which on that runner is a symlink to go127. Its go1.26
// loader then met go1.27's `go list` and refused go1.27-tagged files in two
// dependencies. The gate BLOCKED rather than passing, which is the gate working;
// the defect was that one step saw two Gos. Both existing arms were green
// through it, because a chosen toolchain and an inherited PATH are different
// facts.
//
// SO THE RULE IS STRUCTURAL: wherever a step resolves the toolchain, it must
// also put that toolchain's own GOROOT/bin first on PATH, so the bare name in
// the step -- and in anything the step spawns -- is the Go the loop picked.
// fable ruled it for every step rather than for the one that failed (coop
// main/1019), so this arm reads every step and not just that one.
//
// GOROOT/bin IS THE ONLY DIRECTORY THAT WORKS, which is why the arm requires
// that spelling and not merely "some PATH export": /usr/local/bin carries
// go126, go127 AND the bare `go` symlink, so prepending the directory $GO lives
// in changes nothing at all.
func TestEveryResolvedToolchainIsAlsoTheBareNameInItsStep(t *testing.T) {
	lines := ciLines(t)
	// The resolution sites are the loops that pick, which the arms above
	// already identify; each must be followed -- before the step can run
	// anything -- by the export derived from that same $GO.
	// GO RESOLUTIONS ONLY, AND THE NARROWING IS EXACTLY ONE SITE WIDE. The
	// file also resolves gofmt into $FMT, and that site is excluded for a
	// stated reason rather than for convenience: GOROOT_BIN is derived from
	// `$GO env GOROOT`, gofmt has no `env` subcommand and no $GO exists in
	// that step, so there is nothing to derive from. It is also not the
	// hazard -- the gofmt step invokes "$FMT" explicitly and spawns nothing
	// that calls a Go, which is what run 1287's defect required. The first
	// arm in this file still holds that step's own order.
	resolutions, exports := 0, 0
	for i := 0; i+1 < len(lines); i++ {
		if resolverLoop.FindStringSubmatch(lines[i]) == nil {
			continue
		}
		pick := resolverPick.FindStringSubmatch(lines[i+1])
		if pick == nil {
			continue // the version probe: it picks nothing and runs nothing
		}
		if pick[1] != "GO" {
			continue // the gofmt resolver, excluded for the reason above
		}
		resolutions++
	}
	for _, l := range lines {
		if strings.Contains(l, `export PATH="$GOROOT_BIN:$PATH"`) {
			exports++
		}
	}
	if resolutions == 0 {
		t.Fatal("no resolver that picks a toolchain was found, so this arm proved nothing: " +
			"ci.yml's loops changed shape or the regexes no longer read them")
	}
	if exports != resolutions {
		t.Errorf("ci.yml resolves a toolchain at %d site(s) but exports its GOROOT/bin onto PATH "+
			"%d time(s). A step that resolves $GO and leaves PATH alone still has the jail's bare "+
			"`go` -- a symlink to another version on this runner -- so anything it SPAWNS compiles "+
			"with a Go the loop did not choose. That is run 1287: govulncheck rebuilt under "+
			"go1.26.11 shelling out to go1.27.4's `go list` (coop main/1018, ruled main/1019)",
			resolutions, exports)
	}
	// AND THE DERIVATION IS CHECKED, NOT JUST THE COUNT. An export of a
	// hard-coded directory would satisfy the count and pin the file to one
	// jail's layout; it has to come from the chosen toolchain itself.
	const derive = `GOROOT_BIN="$(timeout 30 "$GO" env GOROOT)/bin"`
	if got := strings.Count(strings.Join(lines, "\n"), derive); got != resolutions {
		t.Errorf("%d site(s) derive GOROOT_BIN from the chosen $GO, want %d: a literal path would "+
			"satisfy the export count while pinning this file to one jail's layout", got, resolutions)
	}
	proof.Logf(t, "PROOF all %d toolchain resolution(s) in ci.yml put the chosen toolchain's own "+
		"GOROOT/bin first on PATH, derived from that $GO, so no step sees two Gos", resolutions)
}

// TestEveryResolverFailureNamesItsOwnOrder is the fourth arm, and it reads the
// one line of each resolver the other three never look at: the message printed
// when no name in the loop is on PATH.
//
// THE MESSAGE WAS LEFT BEHIND WHEN THE ORDER MOVED. On 2026-11-18 go126 took the
// lead from go127 (coop main/1016) and every GO loop changed, while all nine GO
// failure messages went on saying "no go127, go126, go125 or go" -- quill found
// three of them (coop main/1336), rook counted nine (main/1350), and THIS ARM,
// written before any was fixed, found a tenth: the gofmt resolver's message
// still named "gofmt, gofmt127, gofmt126 or gofmt125", the order from before run
// 719 put the bare name last. The other three arms were green through all of it,
// because they check what a loop does and the message is not part of the loop.
//
// A STALE MESSAGE MISLEADS EXACTLY THE READER WHO NEEDS IT: it prints only on a
// runner with no Go at all, which is a provisioning failure, and the person
// provisioning the runner reads it to learn which name CI looks for first.
//
// SO THE RULE IS AN EXACT PAIRING. Every resolver's message must name the loop's
// own names in the loop's own order, as "no A, B, C or D on PATH". The message is
// derived from the line after the loop, never from a list in this file, so the
// expectation cannot agree with itself (tests/hygiene's own rule).
//
// EVERY WORKFLOW, NOT ci.yml ALONE (rumor#155). tag-pipeline.yml's two
// resolvers are written in the same grammar and print the same message, and a
// change to their order is the next chance to leave one behind. The resolvers
// in Go and Python have no such pairing: their messages are held to the LEADER
// only, by the name half of the arm above, which says so.
func TestEveryResolverFailureNamesItsOwnOrder(t *testing.T) {
	failure := regexp.MustCompile(`test -n "\$(GO|FMT)" \|\| \{ echo "no (.+?) on PATH`)
	anyFailure := regexp.MustCompile(`echo "no .+? on PATH`)

	total := 0
	for _, wf := range workflows(t) {
		lines := wf.lines
		sites, paired := 0, 0
		for i := 0; i+1 < len(lines); i++ {
			loop := resolverLoop.FindStringSubmatch(lines[i])
			if loop == nil {
				continue
			}
			pick := resolverPick.FindStringSubmatch(lines[i+1])
			if pick == nil {
				continue // the version probe: it prints nothing on failure
			}
			sites++
			names := strings.Fields(loop[1])

			// The message sits after the loop's `done`; three lines is the shape
			// every resolver in the workflows has, and a resolver whose message is
			// further away is reported as unpaired rather than searched for.
			var msg []string
			at := 0
			for j := i + 2; j < len(lines) && j <= i+3; j++ {
				if m := failure.FindStringSubmatch(lines[j]); m != nil && m[1] == pick[1] {
					msg, at = splitNames(m[2]), j+1
					break
				}
			}
			if msg == nil {
				t.Errorf("%s:%d resolves %s as %v, and no `test -n \"$%s\" || { echo \"no ... on PATH` "+
					"follows within two lines of its loop: a resolver that fails silently, or whose "+
					"message this arm cannot find, is one whose message it cannot check",
					wf.name, i+1, pick[1], names, pick[1])
				continue
			}
			paired++
			if strings.Join(msg, " ") != strings.Join(names, " ") {
				t.Errorf("%s:%d's failure message names %v, but its loop at %s:%d tries %v: "+
					"the message is read by whoever provisions a runner with no Go, to learn which "+
					"name the workflow looks for FIRST, and this one tells them the wrong one",
					wf.name, at, msg, wf.name, i+1, names)
			}
		}

		// THE VACUITY GUARD COUNTS BOTH SIDES OF THE PAIRING FROM THE FILE. Every
		// resolver must have been paired, and every "no ... on PATH" message in the
		// file must belong to a resolver: a message this arm never reached is one a
		// future order change can leave behind again. It is held PER FILE, so a
		// workflow with no resolver must also print no such message.
		messages := 0
		for _, l := range lines {
			messages += len(anyFailure.FindAllString(l, -1))
		}
		if paired != sites || messages != paired {
			t.Errorf("%s: recognised %d resolver(s), paired %d with a failure message, and the file "+
				"prints %d \"no ... on PATH\" message(s): all three must agree, or some message "+
				"is one this arm cannot check", wf.name, sites, paired, messages)
		}
		total += paired
	}
	if total == 0 {
		t.Fatal("no resolver was paired with a message in any workflow, so this arm proved nothing")
	}
	if !t.Failed() {
		proof.Logf(t, "PROOF all %d resolver(s) across the workflows print a failure message naming the "+
			"loop's own names in the loop's own order", total)
	}
}

// splitNames reads "A, B, C or D" into [A B C D]. A message spelled any other
// way yields a list that cannot equal the loop's, so it fails as a mismatch
// rather than being skipped.
func splitNames(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ", ") {
		out = append(out, strings.Split(part, " or ")...)
	}
	return out
}
