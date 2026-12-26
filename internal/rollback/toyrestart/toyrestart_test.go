// Package toyrestart's test drives the provider against the real toy.
//
// IT BUILDS THE BINARY IT DRIVES, as tests/validate's TestMain does: a provider
// that restarts a process cannot be tested against a stub, and a hard-coded
// path to a binary nobody rebuilt is how this session's drill driver spent an
// afternoon reporting a staleness in its harness as eighteen failing arms.
package toyrestart

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/rollback"

	_ "modernc.org/sqlite" // registers "sqlite", to read the toy's store mirror
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "toyrestart-bin-*")
	if err != nil {
		panic(err)
	}
	bin := filepath.Join(dir, "toy")
	cmd := exec.Command("go", "build", "-o", bin, "../../../cmd/toy")
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
	out, err := cmd.CombinedOutput()
	if err != nil {
		// A FAILED BUILD FAILS THE SUITE rather than skipping it: every test
		// here would otherwise pass over a provider that could start nothing.
		panic("building cmd/toy: " + err.Error() + "\n" + string(out))
	}
	if err := os.Setenv("TOY_BIN", bin); err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// TestRemoveWorldRemovesTheWorld is issue 88's other half, and the larger one by
// count: ratchet measured 374 toy-world-* directories against 135 for every
// test binary put together (coop rumor/946).
//
// THE DIRECTORY OUTLIVED EVERY RUN BY CONSTRUCTION. open() made it, Discard
// removed only the saved world FILE of one checkpoint, and nothing removed the
// directory -- so no run leaked it by accident; every run leaked it by design.
//
// THE PRECONDITION IS ASSERTED BEFORE THE SUCCESS INDICATOR, so a failure
// reads as "the world was never there" rather than as a missing removal
// thirty lines of inference later.
func TestRemoveWorldRemovesTheWorld(t *testing.T) {
	p := openProvider(t)
	dir := p.dir
	if dir == "" {
		t.Fatal("the provider carries no world directory, so this arm cannot see a removal")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the world directory is not there BEFORE Close, so nothing below is about Close: %v", err)
	}
	p.RemoveWorld()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("after RemoveWorld the world directory is still on disk: %s (stat error %v)", dir, err)
	}
	// AND A SECOND CALL IS A NO-OP RATHER THAN A RemoveAll(""): openProvider
	// registers RemoveWorld with t.Cleanup, so this test calls it twice by its
	// own construction, and an uncleared p.dir would make the second call
	// remove whatever that stale path then names.
	p.RemoveWorld()
	if p.dir != "" {
		t.Errorf("p.dir is %q after RemoveWorld, so a second call has a path to remove", p.dir)
	}
}

func openProvider(t *testing.T) *provider {
	t.Helper()
	p, err := rollback.Open(Name, rollback.Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatalf("opening %s: %v", Name, err)
	}
	tp, ok := p.(*provider)
	if !ok {
		t.Fatalf("Open returned %T, want *provider", p)
	}
	// THE WORLD GOES WITH THE TEST, not just the process. Close stops the toy
	// and leaves the files by contract, so a helper that registers only Close
	// leaves one toy-world-* behind per test -- which is where issue 88's 374
	// directories came from. RemoveWorld stops the toy too, so this is the
	// whole teardown and not an addition to it.
	t.Cleanup(tp.RemoveWorld)
	return tp
}

// touch makes the world move: it creates a user through the toy's own API, so
// testClientBudget is how long THIS TEST's own HTTP client waits.
//
// IT IS AN INSTRUMENT'S PATIENCE AND NOT AN ORACLE: nothing in this package
// asserts latency, and ratchet measured at coop r5/192 that the only `time.`
// references here were the two client timeouts -- so raising it weakens no
// assertion. That is the condition that made it raisable at all.
//
// 5s -> 60s ON THE MEASUREMENT fable's r5/206 required before it moved, taken
// 2026-10-26 at vm.loadavg 7.09 on the shared four-CPU box: one request to the
// toy is 2.0ms median and 24.2ms worst over 30, and a process start to its
// first answered request is 10.4ms median and 27.2ms worst over 12. So 5s was
// already ~185x the worst work, and an expiry was never a slow request -- it is
// a stall of five seconds or more, and this number buys tolerance of one up to
// sixty. It matches cmd/toy-adapter's requestBudget deliberately: two budgets
// over the same work that disagreed by 2x would make one of them the real one
// and nobody could say which.
const testClientBudget = 60 * time.Second

// the change is one the application made rather than one the test wrote into
// the file behind its back.
func touch(t *testing.T, p *provider, name string) {
	t.Helper()
	body := strings.NewReader(`{"name":"` + name + `"}`)
	req, err := http.NewRequest(http.MethodPost, "http://"+p.Addr()+"/users", body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: testClientBudget}).Do(req)
	if err != nil {
		t.Fatalf("creating the user %s after %s: %v -- this is the TEST CLIENT's budget "+
			"giving up, not the toy failing; one request measured 2.0ms median and 24.2ms "+
			"worst at loadavg 7.09, so an expiry here is a stall and not a slow request",
			name, testClientBudget, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("creating the user %s: status %d", name, resp.StatusCode)
	}
}

func TestTheProviderIsRegisteredUnderTheNameThePlatformAsks(t *testing.T) {
	found := false
	for _, n := range rollback.Registered() {
		if n == Name {
			found = true
		}
	}
	if !found {
		t.Fatalf("%q is not registered; registered: %v", Name, rollback.Registered())
	}
	// examples/toy/platform.toml names this provider, and a mismatch between
	// that file and this constant would surface only as a run that could not
	// open its rollback -- long after the project parsed.
	raw, err := os.ReadFile("../../../examples/toy/platform.toml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`provider = "`+Name+`"`)) {
		t.Errorf("examples/toy/platform.toml does not name %q", Name)
	}
}

func TestAnUnknownProviderNamesWhatIsRegistered(t *testing.T) {
	_, err := rollback.Open("no-such-provider", rollback.Options{Dir: t.TempDir()})
	if err == nil {
		t.Fatal("an unknown provider opened")
	}
	if !strings.Contains(err.Error(), Name) {
		t.Errorf("the error does not name what IS registered, which is where the typo shows: %v", err)
	}
}

func TestOpeningWithNoDirectoryIsRefused(t *testing.T) {
	if _, err := rollback.Open(Name, rollback.Options{}); err == nil {
		t.Error("the provider opened with no directory to work in")
	}
}

func TestDescribeNamesTheComponentThePlatformCovers(t *testing.T) {
	p := openProvider(t)
	d := p.Describe()
	if d.Provider != Name {
		t.Errorf("Describe says %q", d.Provider)
	}
	if len(d.Covers) != 1 || d.Covers[0] != component {
		t.Errorf("Covers is %v, want [%s]: validate's arm 6 compares this against "+
			"platform.toml's [[rollback]].covers and the adapter's components", d.Covers, component)
	}
	if d.How == "" {
		t.Error("How is empty: a verdict that says restored without saying by what mechanism is hard to disbelieve")
	}
}

// THE WHOLE LOOP, and the address is part of the proof: a restore that did not
// restart would hand back the same port.
func TestCheckpointRestoreVerifyPutsTheWorldBack(t *testing.T) {
	p := openProvider(t)
	ctx := context.Background()
	before := p.Addr()
	if !Reachable(before) {
		t.Fatalf("the toy is not listening on %s after open", before)
	}

	touch(t, p, "alice")
	cp, err := p.Checkpoint(ctx)
	if err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	if err := p.Verify(ctx, cp); err != nil {
		t.Fatalf("verify straight after checkpoint: %v", err)
	}
	saved, err := os.ReadFile(p.StateFile())
	if err != nil {
		t.Fatal(err)
	}

	touch(t, p, "bob")
	if err := p.Verify(ctx, cp); !errors.Is(err, rollback.ErrDirty) {
		t.Fatalf("verify over a moved world: %v, want ErrDirty", err)
	}

	if err := p.Restore(ctx, cp); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if err := p.Verify(ctx, cp); err != nil {
		t.Fatalf("verify after restore: %v", err)
	}
	now, err := os.ReadFile(p.StateFile())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(now, saved) {
		t.Errorf("the world after restore is not the world saved")
	}
	if after := p.Addr(); after == before {
		t.Errorf("the address is still %s, so nothing restarted: this provider's whole "+
			"mechanism is that the process goes down and the file becomes authoritative", after)
	}
	if !Reachable(p.Addr()) {
		t.Errorf("nothing is listening on %s after the restore", p.Addr())
	}
	if Reachable(before) {
		t.Errorf("the old toy is still listening on %s", before)
	}

	// AND THE RESTORED WORLD IS THE APPLICATION'S, not just the file's: bob is
	// gone as far as the running server is concerned, which is what a shrink
	// step needs and what a file copy under a live process would not give.
	req, _ := http.NewRequest(http.MethodPost, "http://"+p.Addr()+"/users", strings.NewReader(`{"name":"bob"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: testClientBudget}).Do(req)
	if err != nil {
		t.Fatalf("re-creating bob: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("re-creating bob after the restore: status %d, want 201 -- the restored server "+
			"still believes bob exists, so the restore did not reach the application", resp.StatusCode)
	}
}

// THE CORPSE CASE, which is the reason Verify asks two questions. The file is
// byte-perfect precisely because nothing is running, and a verify that compared
// only bytes would call that clean.
func TestVerifyRefusesAWorldWhoseFileIsPerfectAndWhoseServerIsDead(t *testing.T) {
	p := openProvider(t)
	ctx := context.Background()
	touch(t, p, "alice")
	cp, err := p.Checkpoint(ctx)
	if err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	if err := p.Verify(ctx, cp); err != nil {
		t.Fatalf("verify on a live clean world: %v", err)
	}

	addr := p.Addr()
	p.Close() // the file is untouched; only the process is gone
	if Reachable(addr) {
		t.Fatalf("the toy is still listening on %s after Close", addr)
	}
	err = p.Verify(ctx, cp)
	if !errors.Is(err, rollback.ErrDirty) {
		t.Fatalf("verify over a dead toy: %v, want ErrDirty", err)
	}
	if !strings.Contains(err.Error(), "the file matches") {
		t.Errorf("the refusal does not say which half held: %v", err)
	}
}

// A DIFFERENCE OF THE SAME LENGTH IS STILL A DIFFERENCE, and this arm exists
// because the battery could not tell a byte comparison from a length one:
// driven at 2187e7a, replacing `string(got) != string(want)` with
// `len(got) != len(want)` left every test in this package passing. The reason
// is that the only moved world any arm built was one with an EXTRA user, which
// changes the length as a side effect -- so the arm that pins Verify's
// comparison was true for a reason unrelated to what it asserts.
//
// THE EDIT GOES BEHIND THE APPLICATION'S BACK, deliberately, which is the one
// place in this file that is right: `touch` moves the world the way the
// application would because the subject there is the world. The subject here is
// Verify's COMPARISON, and an equal-length change is not something the toy's
// API can be asked for.
func TestVerifyIsDirtyOnADifferenceOfTheSameLength(t *testing.T) {
	p := openProvider(t)
	ctx := context.Background()
	touch(t, p, "alice")
	cp, err := p.Checkpoint(ctx)
	if err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	if err := p.Verify(ctx, cp); err != nil {
		t.Fatalf("verify on a clean world: %v", err)
	}

	before, err := os.ReadFile(p.StateFile())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(before, []byte("alice")) {
		t.Fatalf("the world does not hold the name this arm edits: %s", before)
	}
	after := bytes.Replace(before, []byte("alice"), []byte("alicz"), 1)
	if len(after) != len(before) {
		t.Fatalf("the edit changed the length, %d to %d, which is the case the "+
			"other arms already cover", len(before), len(after))
	}
	if bytes.Equal(after, before) {
		t.Fatal("the edit changed nothing")
	}
	if err := os.WriteFile(p.StateFile(), after, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := p.Verify(ctx, cp); !errors.Is(err, rollback.ErrDirty) {
		t.Fatalf("verify over a world that differs by one byte: %v, want ErrDirty", err)
	}
}

// A WORLD THAT IS GONE IS DIRTY, not clean, and nothing was asserting it: the
// absent-file branch reads as an empty world, and with `got = want` substituted
// there -- driven at 2187e7a -- the whole package stayed green. The branch is
// reachable in the one case a shrink step cares about most, a restore that
// removed the file and a checkpoint that was not empty.
func TestVerifyIsDirtyWhenTheWorldIsGoneAndTheCheckpointIsNot(t *testing.T) {
	p := openProvider(t)
	ctx := context.Background()
	touch(t, p, "alice")
	cp, err := p.Checkpoint(ctx)
	if err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	saved, err := os.ReadFile(p.StateFile())
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) == 0 {
		t.Fatal("the checkpoint is empty, so this arm is not the case it names")
	}
	if err := os.Remove(p.StateFile()); err != nil {
		t.Fatal(err)
	}
	if err := p.Verify(ctx, cp); !errors.Is(err, rollback.ErrDirty) {
		t.Fatalf("verify with the world removed: %v, want ErrDirty", err)
	}
}

// AN EMPTY WORLD IS A WORLD. A checkpoint taken before anything happened has to
// restore to an ABSENT file, not an empty one: the toy reads an empty file as a
// fresh start but a zero-byte file written where JSON is expected is the kind of
// thing a strict decoder is right to refuse, so the provider removes it instead.
func TestAnEmptyWorldRestoresToNoFileAtAll(t *testing.T) {
	p := openProvider(t)
	ctx := context.Background()
	cp, err := p.Checkpoint(ctx)
	if err != nil {
		t.Fatalf("checkpoint of an empty world: %v", err)
	}
	if _, err := os.Stat(p.StateFile()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the world already exists before anything happened: %v", err)
	}

	touch(t, p, "alice")
	if _, err := os.Stat(p.StateFile()); err != nil {
		t.Fatalf("the world was not written: %v", err)
	}
	if err := p.Verify(ctx, cp); !errors.Is(err, rollback.ErrDirty) {
		t.Fatalf("verify after the world moved: %v, want ErrDirty", err)
	}

	if err := p.Restore(ctx, cp); err != nil {
		t.Fatalf("restore to the empty world: %v", err)
	}
	if _, err := os.Stat(p.StateFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the state file exists after restoring an empty checkpoint, and the toy would "+
			"have to decode it: %v", err)
	}
	if err := p.Verify(ctx, cp); err != nil {
		t.Errorf("verify after restoring the empty world: %v", err)
	}
	// And the restored toy accepts alice again, which it would refuse if the
	// old world had survived.
	touch(t, p, "alice")
}

func TestDiscardForgetsTheCheckpointAndSaysSoAfterwards(t *testing.T) {
	p := openProvider(t)
	ctx := context.Background()
	touch(t, p, "alice")
	cp, err := p.Checkpoint(ctx)
	if err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	if err := p.Discard(ctx, cp); err != nil {
		t.Fatalf("discard: %v", err)
	}
	for _, c := range []struct {
		what string
		err  error
	}{
		{"verify", p.Verify(ctx, cp)},
		{"restore", p.Restore(ctx, cp)},
		{"discard twice", p.Discard(ctx, cp)},
	} {
		if !errors.Is(c.err, rollback.ErrUnknownCheckpoint) {
			t.Errorf("%s after discard: %v, want ErrUnknownCheckpoint", c.what, c.err)
		}
	}
}

func TestAnUnknownCheckpointIsNotDirty(t *testing.T) {
	p := openProvider(t)
	ctx := context.Background()
	err := p.Verify(ctx, rollback.Checkpoint{ID: "cp-nobody-issued"})
	if errors.Is(err, rollback.ErrDirty) {
		t.Error("a handle this provider never issued came back as a DIRTY world, which is a " +
			"statement about the world rather than about the caller")
	}
	if !errors.Is(err, rollback.ErrUnknownCheckpoint) {
		t.Errorf("verify on an unknown checkpoint: %v", err)
	}
}

// A CANCELLED CONTEXT STOPS EVERY VERB, because a shrink that cannot be bounded
// is a shrink that stops the run (docs/design.md: every candidate runs against a
// verified clean rollback, and a hung restore would hold the whole bisection).
func TestACancelledContextRefusesEveryVerb(t *testing.T) {
	p := openProvider(t)
	live := context.Background()
	touch(t, p, "alice")
	cp, err := p.Checkpoint(live)
	if err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Checkpoint(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("checkpoint under a cancelled context: %v", err)
	}
	for _, c := range []struct {
		what string
		err  error
	}{
		{"restore", p.Restore(ctx, cp)},
		{"verify", p.Verify(ctx, cp)},
		{"discard", p.Discard(ctx, cp)},
	} {
		if !errors.Is(c.err, context.Canceled) {
			t.Errorf("%s under a cancelled context: %v", c.what, c.err)
		}
	}
}

func TestTwoCheckpointsAreIndependent(t *testing.T) {
	p := openProvider(t)
	ctx := context.Background()
	touch(t, p, "alice")
	first, err := p.Checkpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	touch(t, p, "bob")
	second, err := p.Checkpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID {
		t.Fatalf("both checkpoints are %q", first.ID)
	}
	if err := p.Verify(ctx, second); err != nil {
		t.Errorf("verify the newer checkpoint: %v", err)
	}
	if err := p.Verify(ctx, first); !errors.Is(err, rollback.ErrDirty) {
		t.Errorf("verify the older checkpoint over the newer world: %v, want ErrDirty", err)
	}
	if err := p.Restore(ctx, first); err != nil {
		t.Fatalf("restore the older: %v", err)
	}
	if err := p.Verify(ctx, first); err != nil {
		t.Errorf("verify the older after restoring it: %v", err)
	}
	// And the newer is now the dirty one, which is what makes these two
	// independent rather than a stack.
	if err := p.Verify(ctx, second); !errors.Is(err, rollback.ErrDirty) {
		t.Errorf("verify the newer after restoring the older: %v, want ErrDirty", err)
	}
}

// openProviderZoned is openProvider with a DECLARED zone env name, which is
// what cmd/rumor hands through from `[adapter].zone_env`. "" is a project that
// declared none.
func openProviderZoned(t *testing.T, zoneEnv string) *provider {
	t.Helper()
	p, err := rollback.Open(Name, rollback.Options{Dir: t.TempDir(), ZoneEnv: zoneEnv})
	if err != nil {
		t.Fatalf("opening %s with zone_env %q: %v", Name, zoneEnv, err)
	}
	tp, ok := p.(*provider)
	if !ok {
		t.Fatalf("Open returned %T, want *provider", p)
	}
	t.Cleanup(tp.RemoveWorld)
	return tp
}

// zoneTheToyReads asks the APPLICATION, not the provider's argv. The quota body
// carries the zone the toy reads its own instants in, so this proves the
// restarted process is configured -- an assertion over the arguments would pass
// on a toy that ignored them.
func zoneTheToyReads(t *testing.T, p *provider) string {
	t.Helper()
	cl := &http.Client{Timeout: testClientBudget}
	post := func(path, token string, body any) map[string]any {
		t.Helper()
		raw, merr := json.Marshal(body)
		if merr != nil {
			t.Fatal(merr)
		}
		req, rerr := http.NewRequest(http.MethodPost, "http://"+p.Addr()+path, bytes.NewReader(raw))
		if rerr != nil {
			t.Fatal(rerr)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, derr := cl.Do(req)
		if derr != nil {
			t.Fatalf("POST %s: %v -- the TEST CLIENT's budget, not the toy failing", path, derr)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST %s: status %d", path, resp.StatusCode)
		}
		var out map[string]any
		if jerr := json.NewDecoder(resp.Body).Decode(&out); jerr != nil {
			t.Fatalf("POST %s: decoding: %v", path, jerr)
		}
		return out
	}
	post("/users", "", map[string]any{"name": "zoneprobe"})
	tok, _ := post("/sessions", "", map[string]any{"actor": "zoneprobe", "context": "api"})["token"].(string)
	if tok == "" {
		t.Fatal("the session carried no token, so the allowance cannot be read")
	}
	req, err := http.NewRequest(http.MethodGet, "http://"+p.Addr()+"/invite-quota", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := cl.Do(req)
	if err != nil {
		t.Fatalf("GET /invite-quota: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /invite-quota: status %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("GET /invite-quota: decoding: %v", err)
	}
	zone, _ := out["zone"].(string)
	if zone == "" {
		t.Fatalf("the allowance carries no zone, so this arm cannot see one: %v", out)
	}
	return zone
}

// THE DECLARED NAME IS WHAT THE RESTART READS, and the two cells below are each
// way round because the defect they close (rook coop rumor/1808) read a LITERAL
// `TOY_ZONE`: a cell that only set the declared name would have passed on the
// old code whenever the two names agreed, which in this project they do.
//
// SO TOY_ZONE IS SET TO A DIFFERENT ZONE IN BOTH. The old code answers
// America/Chicago to both arms -- a wrong ANSWER in each, not a missing one,
// which is what makes the pair discriminating rather than reassuring.
func TestTheRestartReadsTheZoneEnvTheProjectDeclared(t *testing.T) {
	t.Setenv("TOY_ZONE", "America/Chicago")
	t.Setenv("ZZ_DECLARED_ZONE", "Pacific/Kiritimati")
	if os.Getenv("TOY_ZONE") != "America/Chicago" {
		t.Fatal("the literal's variable is not set, so a provider reading it could not be caught")
	}
	p := openProviderZoned(t, "ZZ_DECLARED_ZONE")
	if got := zoneTheToyReads(t, p); got != "Pacific/Kiritimati" {
		t.Errorf("the toy reads instants in %q, want Pacific/Kiritimati -- %s", got,
			"America/Chicago is the literal TOY_ZONE, so that answer is the defect")
	}
}

func TestTheRestartPassesNoZoneWhereNoneIsDeclared(t *testing.T) {
	t.Setenv("TOY_ZONE", "America/Chicago")
	p := openProviderZoned(t, "")
	if got := zoneTheToyReads(t, p); got != "UTC" {
		t.Errorf("with no zone_env declared the toy reads instants in %q, want UTC -- "+
			"a provider reaching for TOY_ZONE configures a world the project never asked for", got)
	}
}

// THE STORE MIRROR FOLLOWS A RESTORE (R13 d2; the two cells rook named at coop
// r13.2/26 for quill's hole at /25). The toy rebuilds its sqlite mirror from the
// world it LOADS, and toyrestart restarts it on every restore, so after a restore
// the store must hold exactly the checkpoint's world. TOY_STORE reaches the
// restarted toy by inheritance (toyrestart sets no cmd.Env), which is the
// mechanism these cells also prove.
func TestTheStoreMirrorHoldsExactlyTheCheckpointsRowsAfterARestore(t *testing.T) {
	store := filepath.Join(t.TempDir(), "mirror.db")
	t.Setenv("TOY_STORE", store)
	p := openProvider(t)
	ctx := context.Background()

	ev, bob := eventWithAttendee(t, p, "bob")
	cp, err := p.Checkpoint(ctx)
	if err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	carolTok, carol := session(t, p, "carol")
	join(t, p, ev, carolTok)
	if got, want := mirrorAttendees(t, store, ev), sorted(bob, carol); got != want {
		t.Fatalf("PRECONDITION: before the restore the mirror's attendees of %s are %q, want %q: "+
			"the mirror does not follow a save, so the restore below would prove nothing", ev, got, want)
	}

	if err := p.Restore(ctx, cp); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := mirrorAttendees(t, store, ev); got != bob {
		t.Errorf("after the restore the mirror's attendees of %s are %q, want exactly %q (bob): the "+
			"store still holds a join the restored world never had", ev, got, bob)
	}
}

// AND AN EMPTY CHECKPOINT EMPTIES IT, which is quill's hole exactly: a restore
// to an empty world REMOVES the state file, and a mirror rebuilt by re-reading
// that file would skip and keep the old rows. The cell above is this one's
// partner, so "empty" here cannot pass by the mirror never being written.
func TestTheStoreMirrorIsEmptyAfterRestoringAnEmptyCheckpoint(t *testing.T) {
	store := filepath.Join(t.TempDir(), "mirror.db")
	t.Setenv("TOY_STORE", store)
	p := openProvider(t)
	ctx := context.Background()

	cp, err := p.Checkpoint(ctx)
	if err != nil {
		t.Fatalf("checkpoint of an empty world: %v", err)
	}
	ev, _ := eventWithAttendee(t, p, "bob")
	if n := mirrorRows(t, store, "events"); n != 1 {
		t.Fatalf("PRECONDITION: the mirror holds %d event(s) after one was created, want 1", n)
	}

	if err := p.Restore(ctx, cp); err != nil {
		t.Fatalf("restore to the empty world: %v", err)
	}
	if _, err := os.Stat(p.StateFile()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("PRECONDITION: the state file exists after restoring an empty checkpoint, so this "+
			"is not the removed-file path the cell exists for: %v", err)
	}
	for _, table := range []string{"events", "attendees"} {
		if n := mirrorRows(t, store, table); n != 0 {
			t.Errorf("after restoring the empty world the mirror's %s holds %d row(s), want 0: "+
				"the previous world (event %s) is still in the store", table, n, ev)
		}
	}
}

// eventWithAttendee creates alice, an event open to every role, and the named
// user joined to it, and returns the event's id and that user's id.
func eventWithAttendee(t *testing.T, p *provider, who string) (string, string) {
	t.Helper()
	alice, _ := session(t, p, "alice")
	code, body := call(t, p, http.MethodPost, "/events", alice, map[string]any{
		"title": "mirrored", "capacity": 5, "visible_to": []string{"admin", "member", "guest"}})
	id, _ := body["id"].(string)
	if code != http.StatusCreated || id == "" {
		t.Fatalf("creating the event: status %d, body %v", code, body)
	}
	tok, uid := session(t, p, who)
	join(t, p, id, tok)
	return id, uid
}

// session creates the named user and a session for them, and returns the
// session's token and the user's id.
func session(t *testing.T, p *provider, name string) (string, string) {
	t.Helper()
	code, ubody := call(t, p, http.MethodPost, "/users", "", map[string]any{"name": name})
	uid, _ := ubody["id"].(string)
	if code != http.StatusCreated || uid == "" {
		t.Fatalf("creating the user %s: status %d, body %v", name, code, ubody)
	}
	code, body := call(t, p, http.MethodPost, "/sessions", "", map[string]any{"actor": name, "context": "api"})
	tok, _ := body["token"].(string)
	if code != http.StatusCreated || tok == "" {
		t.Fatalf("a session for %s: status %d, body %v", name, code, body)
	}
	return tok, uid
}

func join(t *testing.T, p *provider, ev, tok string) {
	t.Helper()
	if code, body := call(t, p, http.MethodPost, "/events/"+ev+"/join", tok, nil); code != http.StatusOK {
		t.Fatalf("joining %s: status %d, body %v", ev, code, body)
	}
}

func call(t *testing.T, p *provider, method, path, tok string, body any) (int, map[string]any) {
	t.Helper()
	raw := []byte{}
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, "http://"+p.Addr()+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := (&http.Client{Timeout: testClientBudget}).Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// mirrorAttendees reads the mirror the way a store-backed observation would:
// from the file, through sqlite, never through the toy. It answers the user ids
// sorted and comma-joined, so a cell compares one string.
func mirrorAttendees(t *testing.T, store, ev string) string {
	t.Helper()
	db := openMirror(t, store)
	rows, err := db.Query(`SELECT user_id FROM attendees WHERE event_id = ? ORDER BY user_id`, ev)
	if err != nil {
		t.Fatalf("reading the mirror's attendees of %s: %v", ev, err)
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return strings.Join(ids, ",")
}

func mirrorRows(t *testing.T, store, table string) int {
	t.Helper()
	var n int
	if err := openMirror(t, store).QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatalf("counting the mirror's %s: %v", table, err)
	}
	return n
}

func openMirror(t *testing.T, store string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", store)
	if err != nil {
		t.Fatalf("opening the mirror %s: %v", store, err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func sorted(ids ...string) string {
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

// A MIRROR THAT CANNOT BE WRITTEN REFUSES START (quill, coop r13.2/25: "a start
// CONDITION, not best effort"). TOY_STORE names a DIRECTORY, which sqlite cannot
// open as a database, so the toy's first mirror write fails and the toy must not
// come up serving a world its store does not hold. The two cells above are this
// one's partner: with a writable path the same toy starts.
func TestAStoreMirrorThatCannotBeWrittenRefusesStart(t *testing.T) {
	t.Setenv("TOY_STORE", t.TempDir())
	p, err := rollback.Open(Name, rollback.Options{Dir: t.TempDir()})
	if err == nil {
		if tp, ok := p.(*provider); ok {
			tp.RemoveWorld()
		}
		t.Fatalf("the toy started with a store mirror it could not write: a store that silently " +
			"fell behind the world would be a second world")
	}
}
