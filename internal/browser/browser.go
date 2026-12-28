// Package browser drives a real browser over W3C WebDriver, which is the half
// R9.1b adds behind the `flow` seam v0.1.48 shipped with a fake.
//
// WHY WebDriver AND NOT CDP (fable's ruling at coop r9/73, on the measurement at
// r9/71): the protocol is spoken by a DRIVER PROCESS beside the browser --
// chromedriver for chromium and its kin, geckodriver for firefox -- so one code
// path reaches both families, where CDP reaches chromium alone and would make
// `firefox` a name the scan selects and cannot speak to.
//
// WHAT THIS PACKAGE DOES AND WHAT IT DOES NOT. It starts the driver, opens one
// SESSION PER ACTOR, and stops both. It executes no flow step: the four step
// kinds are issue 122's deliverable 2 and a head of their own, so nothing here
// knows what `navigate` or `click` mean. A package that did both would make the
// lifecycle untestable without a page to drive.
//
// ONE SESSION PER ACTOR IS THE ISOLATION, and it is the protocol's rather than
// ours: a W3C session carries its own cookie jar and storage, so two actors in
// two sessions cannot see each other's logins without us arranging anything.
// The arm proves that against a real browser rather than trusting the sentence.
package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// StopGrace is how long a driver gets to exit after its signal before it is
// killed, matching internal/wire's own grace for an adapter: a process that
// cleans up after itself is given the chance to, and one that will not cannot
// hold a run open.
const StopGrace = 3 * time.Second

// ReadyTimeout bounds the wait for the driver's own `/status`, and it is a
// BOUND rather than a sleep: the loop asks and stops asking, so a driver that
// never answers is an error naming the wait and not a hung run.
//
// SET FROM TWO MEASURED DISTRIBUTIONS, uncensored, under fable's method at coop
// r9/103. Every run's answer-time was recorded with a 120s ceiling so nothing
// was cut off at a threshold:
//
//	sll-driver-01 (rook, r9/104)  N=20  hw.ncpu 4  load 1.21
//	    min 25.8   median 63.9   p90 65.1   MAX 68.3 ms
//	matrix        (ibis, r9/105)  N=20  hw.ncpu 8  load 2.31
//	    min 21.1   median 21.5   p95 31.8   MAX 32.7 ms
//
// 0 censored in 40 runs, and the combined observed tail is 68.3ms. 10s is ~146x
// that, which leaves room for a cold start and for CI contention that NEITHER
// distribution sampled.
//
// THE BOUND WENT DOWN, NOT UP, AND MY FIRST TWO READINGS WERE BOTH WRONG. I set
// 20s against a fake that answers in microseconds. rook's 1-in-6 failure then
// made me raise it to 60s, which was a margin I chose and called measured
// (r9/101, corrected at r9/102). Their distribution settles it: nothing takes
// between 68ms and 20s, so that failure was never a SLOW driver and no amount of
// waiting could have turned it into a pass -- 60s would only have delayed the
// same message by 40 seconds.
//
// WHICH MAKES THE BOUND A DISCRIMINATOR AND NOT A BUDGET. A driver that has
// exited is answered at once below. A driver that is alive and answering
// `ready:false` cannot be told from a slow one by waiting -- but healthy
// readiness is TENS OF MILLISECONDS on both boxes, so one that is still not
// ready after 10s is stuck, and saying so quickly is the whole value of the
// number.
const ReadyTimeout = 10 * time.Second

// RequestBound is how long ONE WebDriver call may take, and it is named because
// a failure has to be able to say which budget it was.
//
// THREE BOUNDS CAN END A CALL and they are not the same fault: the FLOW's budget
// (the caller's ctx deadline, which waitBudget reads as the step's), this one,
// and ReadyTimeout at start. A reader told only "context deadline exceeded"
// cannot tell which to raise, or whether the run was simply cancelled -- which
// is the gap r9/154's contended red left: an arm's own 2s expired on a POST to
// /element and the error named no budget at all.
//
// IT IS LONGER THAN ANY STEP SHOULD TAKE AND SHORTER THAN THE WIRE'S OWN
// REQUEST BOUND (wire.DefaultRequestTimeout, 60s), so a driver that stops
// answering is this package's finding rather than the engine's timeout.
const RequestBound = 30 * time.Second

// Driver is a running WebDriver process and the sessions opened through it.
type Driver struct {
	base     string
	path     string
	browser  string
	cmd      *exec.Cmd
	http     *http.Client
	headless bool

	// tmpdir is a directory this process made and owns, handed to the driver
	// as TMPDIR so everything it and the browser scatter lands INSIDE it. See
	// Start for why that is the fix and teardown discipline is not.
	tmpdir string

	// stopOnce makes teardown idempotent, which it has to be now that a
	// termination signal can start one: the handler's goroutine and a caller
	// in Close would otherwise both signal the group and both read d.exited,
	// and this type has no other lock. Once also BLOCKS the second caller
	// until the first has finished, so a Close racing the handler returns
	// after the browsers are actually gone rather than beside them.
	stopOnce sync.Once

	// exited is closed when the driver process has been reaped, and it is the
	// ONLY place cmd.Wait is called. Two Waits on one Cmd is a bug -- the
	// second answers an error and the first's result is lost -- so the reaper
	// is started once beside the process and both the readiness wait and the
	// teardown read this channel instead of waiting again.
	exited chan struct{}

	// sessions maps an ACTOR to its session id, which is the whole of "one
	// context per actor": the key is the actor, so asking twice answers the
	// same session and two actors can never be handed one.
	sessions map[string]string

	// opened counts the sessions this driver has opened over its life, which
	// is what lets a caller SHOW that work went through the browser: a shrink
	// that replayed through the adapter instead opens none (124 d4).
	opened int

	// runnerFaults counts the errors call() returned that are the RUNNER'S --
	// a DriverBoundError, or a StatusError on session teardown -- taken where
	// they are made and upstream of every formatter (rumor#188's witness;
	// fable's ruling at coop rumor/2529). A shrink names each runner fault on
	// stdout, and that line was the only record a fault had happened: a test
	// comparing two runs could not tell a real stall from a printed claim of
	// one. This count is the claim's independent witness. ATOMIC because
	// nothing proves call() is never reached from two goroutines at once.
	runnerFaults atomic.Int64

	// bidi is each actor's WebDriver BiDi URL, which its session answered with
	// because capabilities() asks for one. Empty for a driver that offers none,
	// which WatchFor refuses by name rather than watching in silence.
	bidi map[string]string

	// worlds remembers, per system address, whether anything answers there --
	// nil for proved, an error for the refusal to repeat.
	//
	// IT EXISTS BECAUSE A NAVIGATION TO NOTHING SUCCEEDS. Measured: with the
	// adapter reporting `http://127.0.0.1:1`, chromedriver answered the
	// navigate 200 and loaded CHROME'S OWN ERROR PAGE, so the click that
	// followed found no element and the walk recorded "the page would not
	// perform it" -- a REFUSAL attributed to a system that was never reached.
	// W3C WebDriver carries no HTTP status for a navigation, so the browser
	// cannot be asked; the address can.
	//
	// CACHED BECAUSE IT IS ONE FACT PER RUN, not one per step: a walk drives
	// many flows against one base and a dial per navigate would be a cost with
	// no second answer. A world that dies mid-run fails at the browser instead,
	// which is a true report of a different thing.
	worlds map[string]error

	// recorder, when set (Record), captures every step a flow performs. Nil
	// is the default and captures nothing (R12 d1).
	recorder *Recorder

	// watches is each actor's open Watch, so a capture can bracket the faults
	// its own reads provoke out of the step's (R12 d1a, quill's C1).
	watches map[string]*Watch

	// browserArgs are extra browser arguments, appended to every session's.
	// Only the capture arms set it, to drive a device scale factor other than
	// 1; a session already opened keeps the arguments it was opened with.
	browserArgs []string
}

// whyCallEnded names WHICH budget ended a call, because the transport's own
// error does not.
//
// MEASURED, AND IT COST A RED NOBODY COULD READ: r9/154's contended red was
// `TestTheActorsTokenReachesNoOutput` failing at load 6.8 to 9.2 with a POST to
// .../element that "hit its deadline" -- and the arm could not tell, nor could
// its reader, whether the FLOW's budget had run out, the driver had stopped
// answering, or the run had been cancelled. Those three want different answers:
// raise the flow's budget, look at the driver, or nothing at all.
//
// THE CALLER'S DEADLINE IS THE FLOW'S BUDGET, which is waitBudget's reading of
// fable's ruling (coop r9/110) rather than a second meaning invented here: the
// ctx a flow is driven with IS the step's budget, so a call that ends on it has
// spent exactly that.
//
// A CANCELLED RUN IS NOT A BUDGET AT ALL and says so: a reader chasing a
// timeout when the run was stopped is looking for a fault that never happened.
func (d *Driver) whyCallEnded(ctx context.Context, method, path string, err error) error {
	// THE ERROR AND THE CONTEXT ARE READ TOGETHER, AND READING THE CONTEXT ALONE
	// WAS THIS FUNCTION'S OWN DEFECT. rook, coop rumor/1973, drove a
	// "connection reset by peer" that arrived while the flow's budget happened to
	// have expired, and got back "ran out of THE FLOW'S BUDGET ... the driver's
	// own bound of 30s and this run's readiness bound of 10s are untouched" -- a
	// diagnosis that clears precisely the thing that had failed. The `%w` tail
	// kept the real error, so nothing was LOST; the sentence in front of it was
	// wrong, which is worse than saying nothing.
	//
	// AND KEYING ON THE ERROR ALONE CANNOT WORK EITHER, which is rook's
	// refutation of their own first fix (coop r9/160, go1.26) and re-measured
	// here on go1.27.2 against a wedged server --
	// TestTheTOOLCHAINCannotTellTheBoundsApartByErrorAlone pins it:
	//
	//	caller ctx deadline       errors.Is(DeadlineExceeded) TRUE   os.IsTimeout TRUE
	//	client Timeout, ctx live  errors.Is(DeadlineExceeded) TRUE   os.IsTimeout TRUE
	//	caller cancelled          errors.Is(Canceled)         TRUE   os.IsTimeout FALSE
	//
	// Go wraps the client's OWN timeout as context.DeadlineExceeded as well, and
	// os.IsTimeout holds for both, so NO predicate over the error can say whose
	// bound ended the call. `ctx.Err()` is the only thing that can.
	//
	// SO THE TEST IS CONJUNCTIVE: the ERROR says whether a bound ended the call
	// at all, and the CONTEXT says WHOSE. Neither of them alone is a diagnosis,
	// and the grid in budget_test.go drives all three context states against all
	// four error shapes rather than moving one input at a time -- which is how
	// four cells passed over this.
	//
	// THE CALLER'S DEADLINE IS THE FLOW'S BUDGET, which is waitBudget's reading of
	// fable's ruling (coop r9/110) rather than a second meaning invented here: the
	// ctx a flow is driven with IS the step's budget, so a call that ends on it has
	// spent exactly that.
	bound := errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err)
	switch {
	case bound && errors.Is(ctx.Err(), context.DeadlineExceeded):
		over := ""
		if dl, ok := ctx.Deadline(); ok {
			over = fmt.Sprintf(", which was %s ago", time.Since(dl).Round(time.Millisecond))
		}
		return fmt.Errorf("%s %s ran out of THE FLOW'S BUDGET%s: the budget is the deadline this "+
			"flow was driven with, so this step had that long for every call it made -- the "+
			"driver's own bound of %s and this run's readiness bound of %s are untouched: %w",
			method, path, over, RequestBound, ReadyTimeout, err)
	case errors.Is(err, context.Canceled) && errors.Is(ctx.Err(), context.Canceled):
		return fmt.Errorf("%s %s stopped because THIS RUN WAS CANCELLED, which is no budget "+
			"expiring and names no fault in the driver: %w", method, path, err)
	case bound:
		return &DriverBoundError{Method: method, Path: path, Bound: RequestBound, Err: err}
	default:
		// A FAILURE NO BOUND EXPLAINS, AND BOTH FACTS ARE NAMED WHEN BOTH ARE
		// TRUE. A transport failure alongside a context that is already done is
		// two true things, and neither is the other's cause: reporting only the
		// context clears the driver, and reporting only the error hides that the
		// step had no time left to try again either.
		if cerr := ctx.Err(); cerr != nil {
			return fmt.Errorf("%s %s failed on its own and NO BOUND EXPLAINS IT, though this run's "+
				"context was ALSO already done (%v): the two are both true and neither caused "+
				"the other, so the call is the thing to look at: %w", method, path, cerr, err)
		}
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
}

// freePort asks the kernel for a port and gives it back.
//
// THE RACE IS NAMED RATHER THAN HIDDEN: between the close here and the driver's
// own bind, another process could take it. READINESS DOES NOT CLOSE IT: waitReady
// proves that something on the port speaks WebDriver and is ready, not that it is
// the process Start launched, so a stranger that took the port and answered ready
// would be accepted as the driver. This line once claimed the opposite. rumor#211
// is where it was shown false: a fake that never bound left the number free for
// the whole ReadyTimeout, a parallel package's driver took it, and Start
// succeeded. For a real driver the window is its own bind time, not ten seconds,
// and a driver that loses its port usually exits -- the `exited` branch -- but
// nothing here proves the answerer is ours.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := l.Addr().(*net.TCPAddr).Port
	if cerr := l.Close(); cerr != nil {
		return 0, cerr
	}
	return port, nil
}

// Start launches the driver and waits for it to answer, or says why not.
//
// THE BROWSER IS PASSED AND NOT GUESSED. The scan resolved a specific binary
// (cmd/rumor's pairs), and a driver left to find its own would be free to pick
// a different install than the one the skip line named -- so the path travels
// into the session's capabilities and the two cannot disagree.
// THERE IS NO BOUND PARAMETER, and that is deliberate after one measured
// mistake: I first made the readiness bound an argument so a cell could hold it
// cheaply, and the mutant that passed 1s from the stage SURVIVED -- nothing held
// the value production sends. A constant cannot be passed wrongly. The cells
// reach the bound through waitReady directly and through a driver that is SLOW
// to come up, which is the case that matters anyway.
func Start(ctx context.Context, driverPath, browserPath string, headless bool) (*Driver, error) {
	port, err := freePort()
	if err != nil {
		return nil, fmt.Errorf("no local port for the webdriver: %w", err)
	}
	cmd := exec.Command(driverPath, fmt.Sprintf("--port=%d", port))

	// A TMPDIR THIS PROCESS OWNS, because NO teardown stops the scattering.
	// DRIVEN, four arms, swept to zero before each (quill, coop r9/399):
	//
	//	DELETE + SIGTERM the driver only       3 dirs left, 7 chrome ALIVE
	//	DELETE + SIGTERM the driver and chrome 3 dirs left, none alive
	//	no DELETE + SIGKILL everything         4 dirs left, none alive
	//	the second teardown + TMPDIR owned     0 in /tmp, 3 inside the owned tree
	//
	// The cleanest possible stop -- session deleted, both processes asked
	// politely -- still leaves three, so this is not something teardown can be
	// disciplined into. It is three per session: 1,921 dirs in quill's jail is
	// about 640 sessions, and the 4,576 in CI's is the same arithmetic at CI's
	// volume.
	//
	// AND IT HAS TO BE TMPDIR RATHER THAN --user-data-dir, which was the first
	// proposal. The session profile is one of the four shapes; the others are
	// org.chromium.Chromium.chromium_chrome_url_fetcher_* and bare
	// org.chromium.Chromium.*, which belong to CHROME and not to any session,
	// so no user-data-dir can name them. TMPDIR catches all four because it
	// changes where they are made rather than trying to name them afterwards.
	//
	// THAT IS ALSO WHAT MAKES CLEANUP SAFE IN A SHARED JAIL. The removal is
	// one path this process chose, so it cannot reach another tenant's files:
	// isolex had 9,041 entries beside ours in the ci jail, and a glob over
	// someone else's naming scheme is the instrument that already misread this
	// leak twice.
	// AND THE SWEEP, before this run makes its own: a SIGKILLed predecessor
	// strands its tree where nothing in-process can reach it, so the next run
	// reclaims it. See orphans.go for why the pid is in the name.
	sweepOnFirstStart()
	tmpdir, err := ownedTmpdir()
	if err != nil {
		return nil, fmt.Errorf("making a temporary directory for the browser: %w", err)
	}
	cmd.Env = append(os.Environ(), "TMPDIR="+tmpdir)
	// ITS OWN PROCESS GROUP, SO THE WHOLE TREE CAN BE STOPPED. A webdriver
	// SPAWNS THE BROWSER, and signalling the driver alone does not take the
	// browser with it -- MEASURED 2026-11-08 while driving the flow arms: with
	// chromedriver reaped and gone, six `chrome:` processes were still alive,
	// reparented onto the test binary, and `go test` waited on them until it was
	// killed at 110s having passed in 0.8s. The same orphans explain 19 stray
	// processes found in this jail earlier the same night.
	//
	// SO "NOTHING IS LEFT RUNNING" NEEDED THIS TO BE TRUE. Closing the sessions
	// asks the browser to go and the driver acknowledges before it has gone, so
	// a signal to the driver can outrun the browser's own exit. A group makes
	// the guarantee structural instead of a race: one signal reaches the driver
	// and everything it started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		// The directory was made before the process existed, so the one path
		// that returns without a Driver has to remove it itself: nothing else
		// holds a reference to it from here.
		_ = os.RemoveAll(tmpdir)
		return nil, fmt.Errorf("starting %s: %w", driverPath, err)
	}
	d := &Driver{
		base:     fmt.Sprintf("http://127.0.0.1:%d", port),
		path:     driverPath,
		browser:  browserPath,
		cmd:      cmd,
		http:     &http.Client{Timeout: RequestBound},
		headless: headless,
		tmpdir:   tmpdir,
		sessions: map[string]string{}, worlds: map[string]error{}, bidi: map[string]string{},
		exited: make(chan struct{}),
	}
	go func() {
		_ = cmd.Wait()
		close(d.exited)
	}()
	// FROM HERE THERE IS A GROUP TO LOSE, so the signal handler must be able
	// to find it. Registered before the readiness wait and not after: a driver
	// that never reports ready has still STARTED, and that is exactly the
	// window CI's timeout lands in.
	rememberDriver(d)
	// AND THE GROUP GOES INTO THE TREE, because a SIGKILL runs none of this
	// and the only thing that can reach these processes afterwards is a later
	// run reading the handle off disk. Setpgid made the driver its own group
	// leader, so the pid IS the pgid. See orphans.go.
	recordPGID(tmpdir, cmd.Process.Pid)
	if err := d.waitReady(ctx, ReadyTimeout); err != nil {
		d.stopProcess()
		return nil, err
	}
	return d, nil
}

// waitReady polls the driver's own readiness endpoint until it says ready.
//
// A DRIVER THAT HAS EXITED IS ANSWERED AT ONCE AND NOT AT THE BOUND. The bound
// is for a driver that is slow to come up; a process that is already gone will
// never answer, and spending ReadyTimeout finding that out would turn the
// commonest failure on a misconfigured box -- a `driver` on PATH that is not a
// webdriver at all -- into a 20-second stall per run. The reason is also more
// precise: "it exited" and "it never answered" are different faults.
func (d *Driver) waitReady(ctx context.Context, bound time.Duration) error {
	deadline := time.Now().Add(bound)
	var last error
	// answered RECORDS THAT /status PARSED AT LEAST ONCE, which is what the two
	// bound messages below turn on. It is not "the port was reachable": a
	// connection that opens and returns garbage leaves this false, which is the
	// right side of the line, since what the caller needs to know is whether the
	// thing on that port spoke WebDriver.
	answered := false
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		select {
		case <-d.exited:
			return fmt.Errorf("%s exited before it answered /status, so it is not a webdriver "+
				"this build can drive (last: %v)", d.path, last)
		default:
		}
		var out struct {
			Value struct {
				Ready bool `json:"ready"`
			} `json:"value"`
		}
		if err := d.call(ctx, http.MethodGet, "/status", nil, &out); err != nil {
			last = err
		} else if out.Value.Ready {
			return nil
		} else {
			answered = true
			last = fmt.Errorf("the driver answered /status and is not ready")
		}
		time.Sleep(50 * time.Millisecond)
	}
	// THE MESSAGE NAMES STUCK, NOT SLOW. Measured readiness is tens of
	// milliseconds on both boxes this phase has (see ReadyTimeout), so a driver
	// that answered and never readied inside the bound is not behind -- it is
	// not coming. "within 10s" alone invites the reader to grant it more time,
	// which is the reading that cost rook a 1-in-6 failure misfiled as slowness.
	//
	// AND IT SAYS WHICH OF TWO FAULTS IT WAS, because one message for both made
	// rook's 2-in-6 at r9/106 unattributable. Until R9.2's d5 this returned
	// "answered /status but never became ready" UNCONDITIONALLY: a driver that
	// never bound its port produced a sentence asserting it had answered, with a
	// `connection refused` wrapped inside the same string -- the headline
	// claiming the half that did not happen. Driven on 2026-11-13: a program
	// accepting --port and never listening gave
	//
	//	deaddriver answered /status but never became ready within 10s [...]
	//	  : GET /status: dial tcp 127.0.0.1:44848: connect: connection refused
	//
	// THE PARENTHETICAL WAS NOT ENOUGH. It conceded that a stolen port "reads
	// the same way", which is true and is a weaker thing than the main clause
	// needed: a reader quoting the headline -- or a relay written from a job
	// log -- files a never-reachable driver as a stuck one. An ambiguity named
	// in a clause does not repair an assertion made in the sentence.
	//
	// `answered` IS SET ONLY WHERE /status PARSED, which is the one place the
	// two cases are distinguishable; a transport error cannot tell a stolen port
	// from a driver that is not a webdriver, and this message no longer pretends
	// it can.
	if !answered {
		return fmt.Errorf("%s never answered /status within %s, so nothing proves it is "+
			"listening on the port it was given -- a driver that is not a webdriver, a port "+
			"taken between being chosen and being bound, and a driver still coming up read "+
			"alike here, and measured readiness is tens of milliseconds on this phase's "+
			"boxes: %w", d.path, bound, last)
	}
	return fmt.Errorf("%s answered /status but never became ready within %s, and measured "+
		"readiness is tens of milliseconds on this phase's boxes -- so it is stuck rather than "+
		"slow, and waiting longer would not help: %w", d.path, bound, last)
}

// capabilities is what a new session asks for.
//
// `--no-sandbox` IS ABSENT AND THAT IS DELIBERATE (issue 122's deliverable 1,
// on the measurement at coop rumor/1920): headless chromium runs with its
// sandbox ON as an ordinary user given a writable HOME, and the flag is needed
// only when running as root. A CI step must never carry it, so the driver does
// not put it there for them.
func (d *Driver) capabilities() map[string]any {
	opts := map[string]any{}
	if d.browser != "" {
		opts["binary"] = d.browser
	}
	args := []string{}
	if d.headless {
		args = append(args, "--headless=new")
	}
	args = append(args, d.browserArgs...)
	opts["args"] = args
	return map[string]any{
		"capabilities": map[string]any{
			"alwaysMatch": map[string]any{
				"goog:chromeOptions":  opts,
				"moz:firefoxOptions":  map[string]any{"args": args},
				"acceptInsecureCerts": false,
				// BiDi, for the watchdog's console and statuses (coop r9/164).
				// Asked of every session so that the actor who meets a fault is
				// already listening; a driver that cannot is told apart at
				// WatchFor, by the URL being absent.
				"webSocketUrl": true,
			},
		},
	}
}

// SessionFor is the actor's own session, opened on first ask.
//
// ASKED TWICE IT ANSWERS ONCE. An actor acts many times in a walk, and a
// session per ACT rather than per ACTOR would throw away the cookies that make
// the actor one person.
func (d *Driver) SessionFor(ctx context.Context, actor string) (string, error) {
	if actor == "" {
		return "", fmt.Errorf("a browser session belongs to an actor and none was named")
	}
	if id, ok := d.sessions[actor]; ok {
		return id, nil
	}
	var out struct {
		Value struct {
			SessionID    string `json:"sessionId"`
			Error        string `json:"error"`
			Message      string `json:"message"`
			Capabilities struct {
				WebSocketURL string `json:"webSocketUrl"`
			} `json:"capabilities"`
		} `json:"value"`
	}
	if err := d.call(ctx, http.MethodPost, "/session", d.capabilities(), &out); err != nil {
		return "", fmt.Errorf("opening a session for %q%s: %w", actor, d.whyNoSession(), err)
	}
	if out.Value.Error != "" {
		return "", fmt.Errorf("the driver refused a session for %q: %s: %s",
			actor, out.Value.Error, out.Value.Message)
	}
	if out.Value.SessionID == "" {
		return "", fmt.Errorf("the driver answered a session for %q with no sessionId", actor)
	}
	d.sessions[actor] = out.Value.SessionID
	d.bidi[actor] = out.Value.Capabilities.WebSocketURL
	d.opened++
	return out.Value.SessionID, nil
}

// whyNoSession adds the one thing a driver's own answer cannot say: that this
// run asked for a HEADED browser on a box with no display to draw it on.
//
// MEASURED, which is why the clause exists at all: `--headed` here answers
// `POST /session` with a 500 and "Chrome instance exited. Examine ChromeDriver
// verbose log to determine the cause" -- true, unhelpful, and it sends its
// reader to a log the run did not keep. The run already knows the two facts
// that explain it.
//
// IT IS A CLAUSE AND NOT A REFUSAL BEFORE THE RUN, deliberately: a display can
// be reached in ways this check cannot enumerate -- an Xvfb started around the
// run, a nested compositor, an environment a wrapper sets -- so refusing up
// front on an absent DISPLAY would refuse runs that would have worked. The
// driver's own failure stays the verdict; this only says what it most likely
// means.
//
// AND IT SAYS NOTHING WHEN HEADLESS, because then the display is irrelevant and
// a reader chasing a mention of it would be chasing a red herring.
func (d *Driver) whyNoSession() string {
	if d.headless {
		return ""
	}
	if os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		return ""
	}
	return " (this run asked for a HEADED browser and neither DISPLAY nor " +
		"WAYLAND_DISPLAY is set, so there is nothing for it to draw on: a headed browser " +
		"needs a display, and headless is the default for exactly this reason)"
}

// Actors is who holds a session, sorted, so a caller reporting them is
// deterministic and a test can read them.
func (d *Driver) Actors() []string {
	out := make([]string, 0, len(d.sessions))
	for a := range d.sessions {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// Close deletes every session this driver opened and then stops it.
//
// THE SESSIONS GO FIRST, and a failure to delete one does not stop the others
// or the process: a browser left running is the leak this method exists to
// prevent, so the teardown is best-effort per session and unconditional for the
// process. The errors are joined and returned so a caller can SAY a session
// would not close, which is a fact about the browser and not a reason to keep
// it alive.
func (d *Driver) Close(ctx context.Context) error {
	var failed closeFailures
	for _, actor := range d.Actors() {
		id := d.sessions[actor]
		if err := d.call(ctx, http.MethodDelete, "/session/"+id, nil, nil); err != nil {
			failed = append(failed, sessionFailure{actor: actor, id: id, err: err})
		}
		delete(d.sessions, actor)
	}
	d.stopProcess()
	if len(failed) > 0 {
		return closeFailures(failed)
	}
	return nil
}

// Opened is how many sessions this driver has opened since it started.
func (d *Driver) Opened() int { return d.opened }

// RunnerFaults is how many runner faults this driver has returned over its
// life: the driver's own count, not a count of anything printed.
func (d *Driver) RunnerFaults() int { return int(d.runnerFaults.Load()) }

// isRunnerFault reports whether err, or anything it wraps, says it is the
// runner's fault -- the same test internal/shrink applies to name one.
func isRunnerFault(err error) bool {
	var rf interface{ RunnerFault() bool }
	return errors.As(err, &rf) && rf.RunnerFault()
}

// Reset deletes every session and forgets what this driver knew about the world,
// keeping the driver process running: the next SessionFor opens a fresh
// session with an empty cookie jar.
//
// IT IS WHAT A SHRINK CANDIDATE NEEDS (issue 124's deliverable 4). Each
// candidate replays on a world restored to the checkpoint, and an actor whose
// session survived from the previous candidate would carry cookies a world that
// no longer exists issued -- and a restore rebinds the port, so the cached
// "something answers there" is about a different address too. Restarting the
// driver would do it as well and cost a process per candidate; this costs a
// session per actor, which is the measured price (1.1-1.4s each quiet).
func (d *Driver) Reset(ctx context.Context) error {
	var failed closeFailures
	for _, actor := range d.Actors() {
		id := d.sessions[actor]
		if err := d.call(ctx, http.MethodDelete, "/session/"+id, nil, nil); err != nil {
			failed = append(failed, sessionFailure{actor: actor, id: id, err: err})
		}
	}
	d.sessions, d.bidi, d.worlds = map[string]string{}, map[string]string{}, map[string]error{}
	if len(failed) > 0 {
		return closeFailures(failed)
	}
	return nil
}

// stopProcess asks the driver to go, gives it a bounded grace, then kills it --
// internal/wire's stopAdapter shape (reap in a goroutine, select on the reap
// against a deadline, kill then collect), for its reason: a process that will
// not leave cannot hold a run open.
//
// THE ASK IS A SIGNAL AND NOT A CLOSED STDIN, which is where this departs from
// stopAdapter: an adapter reads its protocol on stdin and takes EOF as the word
// to stop, while a webdriver reads HTTP and would never notice. os.Interrupt is
// the portable ask -- chromedriver and geckodriver both stop on it -- and Kill
// is what makes the wait bounded whether or not it was heard.
// A TERMINATION SIGNAL CAN ALSO START THIS, so it runs at most once per
// driver and a second caller waits for the first rather than racing it. See
// orphans.go.
func (d *Driver) stopProcess() {
	d.stopOnce.Do(d.stopProcessOnce)
}

func (d *Driver) stopProcessOnce() {
	forgetDriver(d)
	if d.cmd == nil || d.cmd.Process == nil {
		return
	}
	// THE GROUP AND NOT THE PROCESS: a negative pid signals the whole group, so
	// the browser the driver spawned goes with it. The driver's own pid is the
	// group id because Start asked for Setpgid.
	pid := d.cmd.Process.Pid
	signalGroup(pid, syscall.SIGTERM)
	select {
	case <-d.exited:
	case <-time.After(StopGrace):
		signalGroup(pid, syscall.SIGKILL)
		// BOUNDED, AND IT WAS NOT (quill, coop r9/437, who drove it): this
		// read `<-d.exited` with nothing behind it, so a SIGKILL that does not
		// land -- a wedged driver, a signal that cannot be delivered -- left
		// teardown blocked FOREVER. In CI that is a hang inside the suite, and
		// the outer budget then reports rc 124: a teardown defect wearing a
		// box problem's clothes, indistinguishable from the 1800s kill that
		// nine heads were read as.
		//
		// GIVING UP HERE IS RIGHT, because the tree is no longer the casualty:
		// the emptiness check below sees a live group and KEEPS it, so a run
		// that cannot stop its browsers hands them to the next run's sweep
		// instead of hanging and stranding them unreachable.
		select {
		case <-d.exited:
		case <-time.After(StopGrace):
		}
	}
	// AND AGAIN AFTER THE REAP, because the driver exiting is not the browser
	// exiting: the first signal is the polite one and a browser mid-teardown can
	// outlive it. A signal to a group with no members left is harmless, which is
	// what makes this cheap rather than conditional.
	signalGroup(pid, syscall.SIGKILL)
	d.cmd = nil

	// THE TREE IS NOT THIS RUN'S TO DELETE, and that is the whole fix (quill,
	// coop r9/457). Verifying emptiness before removing was necessary and NOT
	// sufficient: task 1251 went green with groupEmptied answering true, the
	// removal running, and 46 chrome alive in the driver's group afterwards.
	// killpg reaches the members that exist AT THAT INSTANT and chrome forks
	// helpers continuously, so a helper started after the last membership look
	// inherits the group and survives. A tighter loop cannot close that --
	// every check has an after.
	//
	// SO THE HANDLE OUTLIVES THE RUN BY CONSTRUCTION rather than by winning a
	// timing argument: teardown signals the group and verifies, and the NEXT
	// run's sweep does the removal. The ordering that makes it safe is already
	// there and already guarded -- the sweep skips any tree whose owner pid is
	// alive, so a run's own tree is untouchable until that run exits.
	//
	// THE COST IS ONE RUN'S TREES ON DISK, bounded because every Start sweeps:
	// measured at ~205 KB per chromium scatter dir over 7,731 of them, and
	// about three per session, so a tree is roughly 600 KB and a whole run's
	// worth is tens of megabytes.
	//
	// AND THE VERIFICATION STILL EARNS ITS PLACE: a group that will not empty
	// is named here, because a run that cannot stop its browsers is a finding
	// and not a tidy exit.
	if !groupEmptied(pid, StopGrace) {
		fmt.Fprintf(os.Stderr, "browser: group %d still has members after SIGKILL; "+
			"%s is left for a later sweep\n", pid, d.tmpdir)
	}
}

// groupEmptied waits for a process group to actually have no members, which is
// the precondition stopProcessOnce used to assert in prose.
//
// IT ASKS THE SAME QUESTION reapGroup DOES, deliberately: the sweep already
// loops on membership before it escalates, and the teardown being less careful
// than its own backup is the defect this closes.
func groupEmptied(pgid int, within time.Duration) bool {
	for i := 0; i < int(within/(100*time.Millisecond)); i++ {
		if !groupHasMembers(pgid) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return !groupHasMembers(pgid)
}

// signalGroup signals a whole process group and says nothing about the result:
// the group may already be empty, which is the success case and not an error.
func signalGroup(pid int, sig syscall.Signal) {
	// THROUGH THE SAME SEAM THE SWEEP USES, so an arm can drive the case
	// where a signal does not land -- which is the only way to reach the
	// unbounded wait this file used to have.
	_ = signalGroupOf(pid, sig)
}

// call is the one place a WebDriver request is made, so the base, the timeout
// and the decoding cannot come apart between callers.
// StatusError is a call the driver ANSWERED with a non-2xx status: the status
// as a value, and the W3C error name from the body where it carries one, so a
// caller can tell "the driver refused this command" from a call that never got
// an answer (quill, coop r12.5/18-19). Its message is the one call wrote as
// prose before it was a type.
type StatusError struct {
	Method, Path, Status string
	Code                 int
	W3C                  string // the body's value.error, "" when it has none
	Body                 string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s %s answered %s: %s", e.Method, e.Path, e.Status, e.Body)
}

// RunnerFault reports a SESSION TEARDOWN the driver answered with a 5xx: the
// runner's fault and not the candidate's, by the same test as the driver's own
// bound -- nothing the candidate or the product did (rumor#188's widening,
// fable at coop rumor/2440). The full suite caught one: "DELETE /session/<id>
// answered 500 ... cannot kill Chrome" while a shrink reset sessions before a
// candidate, and the shrink aborted.
//
// NARROW ON PURPOSE. A 5xx on any other command can be the page's doing (a
// script error surfaces as "unknown error" too), and a 4xx on teardown means
// the session was already gone, so neither is claimed here. Only
// DELETE /session/<id> itself, not a sub-path such as /window, at 500 or above.
func (e *StatusError) RunnerFault() bool {
	return e.Method == http.MethodDelete && isSessionPath(e.Path) && e.Code >= 500
}

// isSessionPath is /session/<id> with nothing after the id.
func isSessionPath(p string) bool {
	id, ok := strings.CutPrefix(p, "/session/")
	return ok && id != "" && !strings.Contains(id, "/")
}

func (d *Driver) call(ctx context.Context, method, path string, body any, out any) (err error) {
	// EVERY RUNNER FAULT IS COUNTED ON THE WAY OUT, because both kinds are
	// made inside this call (whyCallEnded's bound, and the status check
	// below) and nowhere else.
	defer func() {
		if isRunnerFault(err) {
			d.runnerFaults.Add(1)
		}
	}()
	var rdr *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, d.base+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.http.Do(req)
	if err != nil {
		return d.whyCallEnded(ctx, method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	// THE STATUS IS READ, AND IT WAS NOT. A DELETE is sent with nowhere to
	// decode a body into, so without this a driver answering 500 to "close
	// this session" was indistinguishable from one that closed it -- which is
	// a browser left running and a teardown that reported success. W3C errors
	// also carry a body, but only a request with somewhere to put it could see
	// that, so the status is the check that covers every call here.
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		se := &StatusError{Method: method, Path: path, Status: resp.Status, Code: resp.StatusCode,
			Body: strings.TrimSpace(string(snippet))}
		var w3c struct {
			Value struct {
				Error string `json:"error"`
			} `json:"value"`
		}
		if json.Unmarshal(snippet, &w3c) == nil {
			se.W3C = w3c.Value.Error
		}
		return se
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// DriverBoundError is a driver call that ran out of THE DRIVER'S OWN REQUEST
// BOUND while the flow's budget still had time: the driver stopped answering
// one call. Its text is the sentence this package always gave it.
//
// IT IS A TYPE, NOT ONLY A SENTENCE (rumor#188, fable's ruling at coop
// rumor/2391), because a shrink has to tell a RUNNER fault -- a chromedriver
// that stalled under load -- from a candidate's own verdict. One such stall in
// one candidate's replay aborted a whole shrink and left only stderr to say
// so. RunnerFault is the method internal/shrink asks for through errors.As, so
// that package names no browser type and a matcher on this wording is never
// needed.
type DriverBoundError struct {
	Method, Path string
	Bound        time.Duration
	Err          error
}

func (e *DriverBoundError) Error() string {
	return fmt.Sprintf("%s %s ran out of THE DRIVER'S OWN REQUEST BOUND of %s while the flow's "+
		"budget still had time: the driver stopped answering one call, which is this "+
		"package's fault to report and not the step's: %v", e.Method, e.Path, e.Bound, e.Err)
}

func (e *DriverBoundError) Unwrap() error { return e.Err }

// RunnerFault reports that this error is the runner's, not the subject's.
func (e *DriverBoundError) RunnerFault() bool { return true }

// sessionFailure is one session a Close or Reset could not delete.
type sessionFailure struct {
	actor, id string
	err       error
}

// closeFailures is every session a Close or Reset could not delete, as ONE
// error that reads as the sentence it always did and keeps each failure in the
// chain (rumor#188's sibling). Joined as text, a driver that stalled on one
// DELETE became a string, so a shrink resetting sessions before a candidate
// could neither name it as a runner fault nor retry it: the full suite caught
// exactly that on 2026-12-25. errors.Is and errors.As now reach every one.
type closeFailures []sessionFailure

func (f closeFailures) Error() string {
	parts := make([]string, len(f))
	for i, x := range f {
		parts[i] = fmt.Sprintf("%s (%s): %v", x.actor, x.id, x.err)
	}
	return fmt.Sprintf("%d session(s) would not close: %s", len(f), strings.Join(parts, "; "))
}

func (f closeFailures) Unwrap() []error {
	out := make([]error, len(f))
	for i, x := range f {
		out[i] = x.err
	}
	return out
}
