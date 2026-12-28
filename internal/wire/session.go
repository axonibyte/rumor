package wire

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// DefaultRequestTimeout bounds ONE exchange inside a kept session.
//
// IT IS PER EXCHANGE AND NOT PER RUN, which is the whole difference from
// Describe. Describe bounds the entire call with exec.CommandContext, so the
// timeout and the process's lifetime are the same thing -- correct for a
// handshake and wrong for a run, where the context that kills the adapter has
// to outlive every individual request. A run-long ceiling would also mean one
// slow action and one wedged adapter are the same observation.
const DefaultRequestTimeout = 60 * time.Second

// answer is one line off the adapter's stdout, or the reason there will not be
// another.
type answer struct {
	line []byte
	err  error
}

// Session is one adapter spawned, described, and KEPT for the whole run, which
// is what docs/contract.md's transport section says the wire client does:
// "The wire client spawns the adapter from [adapter].command in platform.toml,
// sends describe first, and keeps the process for the whole run."
//
// WHY A SECOND ENTRY POINT BESIDE Describe RATHER THAN A WIDER Describe:
// Describe's own comment records that it kills the process rather than waiting,
// so that "an adapter that keeps the connection open for a run it is not going
// to get" cannot hold a probe to its timeout. That is right for validate's one
// question and is exactly what a run must not do. The two share `Spawn.start`
// and nothing above it: a probe closes stdin and kills, a run keeps both.
//
// ONE OUTSTANDING REQUEST AT A TIME is the protocol's rule, and what enforces
// it here is the ID CHECK rather than a flag (contract.md:36): "`id` is a check
// rather than a router: a response whose `id` is not the outstanding request's
// is a wire refusal naming both." That is also what an adapter writing an
// unsolicited line produces -- the next exchange reads that line and finds a
// stale id.
//
// I WROTE A REENTRANCY FLAG FIRST AND REMOVED IT. Because an exchange returns
// before the next can start, nothing single-threaded can reach it; the only
// caller that could is a concurrent one, which this type does not support, and
// a test driving two goroutines at an unsynchronized bool would be a data race
// the race detector should refuse. docs/testing-methodology.md's "An
// unreachable guard is not a cautious one" is the rule, and a guard that
// cannot be tested while advertising protection is worse than its absence: the
// id check catches the observable consequence either way.
//
// A Session IS NOT SAFE FOR CONCURRENT USE, deliberately: the protocol says
// "where N sessions are wanted, N processes" rather than N outstanding requests
// on one, because the engine owns the timing.
//
// EVERY FAILURE HERE IS could-not-run AND NEVER A REFUSAL OF THE PROJECT, the
// rule the top of client.go states. A timed-out or malformed exchange POISONS
// the session: the stream is mid-line or the adapter is wedged, and a later
// request on it could only read somebody else's answer. The poison is sticky
// and every subsequent call returns it, so a caller cannot accidentally carry
// on against a dead adapter.
type Session struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	answers chan answer
	done    chan struct{}
	// once makes Close idempotent under CONCURRENCY and not only in sequence.
	// The select-then-close it replaces was two steps: two callers could both
	// find `done` open and the second `close(done)` would panic. sync.Once also
	// gives the second caller a stronger guarantee than the old early return --
	// Do BLOCKS until the first call's teardown has finished, so a Close that
	// returns means the adapter is stopped rather than merely being stopped.
	once     sync.Once
	cancel   context.CancelFunc
	describe DescribeResponse
	timeout  time.Duration
	n        int
	dead     error
	// transcript, when set (Transcribe), records every execute as it crossed
	// the wire (R12 d4b). Nil is the default and records nothing.
	transcript *Transcript
	// launched is when the adapter was spawned, so an EOF can say how long
	// after launch it came (rumor#214): "never started" and "ran and died" are
	// different faults, and the record could not tell them apart.
	launched time.Time
	// waitOnce, waited and waitErr reap the process ONCE. The EOF path reaps it
	// to name its exit, and Close reaps it to stop it; cmd.Wait may be called
	// only once, and calling it before the reads finish could lose output, so
	// both paths share this one waiter, started only after stdout has closed or
	// when Close is called.
	waitOnce sync.Once
	waited   chan struct{}
	waitErr  error
	// stderr holds the tail of what the adapter wrote to stderr. It travels
	// only in AdapterGone.Stderr, never in an error's text.
	stderr *stderrTail
}

// Open spawns the adapter, sends `describe` as its first message, keeps the
// process, and hands back the session.
//
// The context governs the PROCESS and must outlive the run; `timeout` governs
// each exchange, the describe included -- the handshake is simply the first
// one, so there is no second ceiling to keep in step with this one.
func Open(ctx context.Context, s Spawn, timeout time.Duration) (*Session, error) {
	if len(s.Command) == 0 {
		return nil, fmt.Errorf("the platform declares no [adapter].command, so there is nothing to spawn")
	}
	if timeout <= 0 {
		timeout = DefaultRequestTimeout
	}
	ctx, cancel := context.WithCancel(ctx)
	launched := time.Now()
	tail := &stderrTail{}
	cmd, stdin, stdout, err := s.start(ctx, tail)
	if err != nil {
		cancel()
		return nil, err
	}

	sess := &Session{
		cmd:      cmd,
		stdin:    stdin,
		answers:  make(chan answer, 4),
		done:     make(chan struct{}),
		cancel:   cancel,
		timeout:  timeout,
		launched: launched,
		waited:   make(chan struct{}),
		stderr:   tail,
	}

	// ONE READER GOROUTINE, because a pipe read cannot carry a deadline: the
	// only way to bound an exchange is to read somewhere else and select. It
	// sends on `done` as well as `answers` so a poisoned session does not leave
	// it blocked on a send nobody will receive.
	go func() {
		br := bufio.NewReader(stdout)
		for {
			raw, rerr := br.ReadBytes('\n')
			if len(raw) > 0 {
				select {
				case sess.answers <- answer{line: raw}:
				case <-sess.done:
					return
				}
			}
			if rerr != nil {
				select {
				case sess.answers <- answer{err: rerr}:
				case <-sess.done:
				}
				return
			}
		}
	}()

	msg, err := sess.exchange(DescribeRequest{}, KindDescribe)
	if err != nil {
		_ = sess.Close()
		return nil, err
	}
	resp, ok := msg.(DescribeResponse)
	if !ok {
		_ = sess.Close()
		return nil, fmt.Errorf("the adapter answered %q where a describe was asked", msg.Env().Kind)
	}
	sess.describe = resp
	return sess, nil
}

// Described is the adapter's own account of its surface, from the handshake.
// It is held rather than re-asked: the protocol sends describe once.
func (s *Session) Described() DescribeResponse { return s.describe }

// Execute runs one action against the system under test.
func (s *Session) Execute(req ExecuteRequest) (ExecuteResponse, error) {
	resp, err := s.execute(req)
	if t := s.transcript; t != nil {
		if err != nil {
			t.add(req, nil, err)
		} else {
			t.add(req, &resp, nil)
		}
	}
	return resp, err
}

func (s *Session) execute(req ExecuteRequest) (ExecuteResponse, error) {
	var zero ExecuteResponse
	msg, err := s.exchange(req, KindExecute)
	if err != nil {
		return zero, err
	}
	resp, ok := msg.(ExecuteResponse)
	if !ok {
		return zero, s.poison(fmt.Errorf("the adapter answered %q where an execute was asked", msg.Env().Kind))
	}
	return resp, nil
}

// Flow asks the adapter to drive one action's declared UI steps (R9.1).
//
// IT IS A SIBLING OF Execute AND NOT A MODE OF IT, for the reason the kind is
// separate: a caller reading this method knows it is driving a browser, and a
// caller reading Execute knows it is not.
func (s *Session) Flow(req FlowRequest) (FlowResponse, error) {
	var zero FlowResponse
	msg, err := s.exchange(req, KindFlow)
	if err != nil {
		return zero, err
	}
	resp, ok := msg.(FlowResponse)
	if !ok {
		return zero, s.poison(fmt.Errorf("the adapter answered %q where a flow was asked", msg.Env().Kind))
	}
	return resp, nil
}

// Observe asks the adapter what it sees.
func (s *Session) Observe(req ObserveRequest) (ObserveResponse, error) {
	var zero ObserveResponse
	msg, err := s.exchange(req, KindObserve)
	if err != nil {
		return zero, err
	}
	resp, ok := msg.(ObserveResponse)
	if !ok {
		return zero, s.poison(fmt.Errorf("the adapter answered %q where an observe was asked", msg.Env().Kind))
	}
	return resp, nil
}

// Clock sets or advances the system under test's own test clock.
//
// THE ANSWER IS THE WORLD'S TIME AND NOT AN ACKNOWLEDGEMENT (fable, coop
// r7/51): the engine writes the ledger's clock fact from what comes back, so
// an adapter that rounds forward has answered for the world and the ledger
// records the world. What the engine does with a `t` it did not ask for --
// refuse it, and by which name -- belongs to the caller in internal/schedule,
// because this package carries the protocol and not the run's policy.
//
// AN ADAPTER THAT DOES NOT KNOW THE KIND ANSWERS A FAULT, which `exchange`
// returns as an ordinary error with the session left usable. That is the
// refusal D10 asks for, and it is reachable only because the contract version
// did not move: a bump would have refused this adapter at the handshake, one
// phase earlier and by the wrong name.
func (s *Session) Clock(req ClockRequest) (ClockResponse, error) {
	var zero ClockResponse
	msg, err := s.exchange(req, KindClock)
	if err != nil {
		return zero, err
	}
	resp, ok := msg.(ClockResponse)
	if !ok {
		return zero, s.poison(fmt.Errorf("the adapter answered %q where a clock was asked", msg.Env().Kind))
	}
	return resp, nil
}

// StartSession asks the adapter for an actor's session in some context.
//
// NAMED StartSession AND NOT Session because the type is already called that;
// the protocol's kind is still `session` and nothing on the wire changes.
func (s *Session) StartSession(req SessionRequest) (SessionResponse, error) {
	var zero SessionResponse
	msg, err := s.exchange(req, KindSession)
	if err != nil {
		return zero, err
	}
	resp, ok := msg.(SessionResponse)
	if !ok {
		return zero, s.poison(fmt.Errorf("the adapter answered %q where a session was asked", msg.Env().Kind))
	}
	return resp, nil
}

// exchange writes one request and reads the one response to it.
//
// The request's envelope is set HERE and not by the caller: the id is the
// session's own counter, so no caller can reuse one or skip one, and the
// contract version is this build's. A caller that could set the id could
// defeat the check that the id exists to make.
func (s *Session) exchange(req Message, kind Kind) (Message, error) {
	if s.dead != nil {
		return nil, s.dead
	}
	s.n++
	id := strconv.Itoa(s.n)
	env := Envelope{Kind: kind, Contract: ContractVersion, ID: id}

	body, ok := stampEnvelope(req, kind, env)
	if !ok {
		return nil, fmt.Errorf("wire: %q is not a request kind this session can send", kind)
	}

	line, err := json.Marshal(body)
	if err != nil {
		return nil, s.poison(fmt.Errorf("encoding the %s request: %w", kind, err))
	}

	if _, err := s.stdin.Write(append(line, '\n')); err != nil {
		// A WRITE THAT FAILS IS USUALLY AN ADAPTER ALREADY GONE (a broken pipe),
		// the other half of rumor#214: an adapter that dies at once races this
		// write, and the loser of the race reported no exit either.
		after := time.Since(s.launched).Round(time.Millisecond)
		return nil, s.poison(&AdapterGone{What: "writing " + string(kind) + " to the adapter failed", After: after,
			Exit: s.exitDetail(exitBound), Stderr: s.stderr.String(), Err: err})
	}

	var got answer
	select {
	case got = <-s.answers:
	case <-time.After(s.timeout):
		return nil, s.poison(fmt.Errorf("the adapter did not answer the %s request %s within %s: "+
			"the exchange is unfinished, so this session cannot be used again", kind, id, s.timeout))
	}
	if got.err != nil && len(got.line) == 0 {
		// EOF WITH NOTHING READ IS THE ADAPTER DECLINING TO SPEAK, and
		// docs/contract.md is explicit that EOF before the run ends is
		// could-not-run with the status in the detail. Until rumor#214 the
		// detail carried no status: the process's exit and how long after
		// launch it closed are what tell "it never started" from "it died".
		after := time.Since(s.launched).Round(time.Millisecond)
		return nil, s.poison(&AdapterGone{What: "the adapter answered nothing to the " + string(kind) + " request and closed",
			After: after, Exit: s.exitDetail(exitBound), Stderr: s.stderr.String(), Err: got.err})
	}

	msg, derr := DecodeResponse(got.line)
	if derr != nil {
		return nil, s.poison(fmt.Errorf("the adapter's answer to the %s request is not a well-formed "+
			"response: %w", kind, derr))
	}
	if gotID := msg.Env().ID; gotID != id {
		// THE REFUSAL NAMES BOTH, which is contract.md:36's own wording. It is
		// also what an unsolicited line produces: the next exchange reads it
		// and finds an id that is not the one outstanding.
		return nil, s.poison(fmt.Errorf("the adapter answered id %q where the outstanding %s request "+
			"was id %q: id is a check and not a router, so this session cannot be trusted to be in "+
			"step again", gotID, kind, id))
	}
	if errResp, ok := msg.(ErrorResponse); ok {
		// AN ERROR ENVELOPE IS NOT A POISON. It is a well-formed answer to
		// this request, and contract.md is explicit that every envelope is
		// could-not-run and that an adapter cannot refuse a project -- so the
		// session stays usable and the caller decides what the fault means.
		return nil, fmt.Errorf("the adapter answered a %s fault to the %s request: %s",
			errResp.Error.Kind, kind, errResp.Error.Detail)
	}
	return msg, nil
}

// poison records why this session is finished and returns that reason, so a
// call site can `return s.poison(err)` and a later call gets the same answer
// rather than a fresh and more confusing one.
func (s *Session) poison(err error) error {
	if s.dead == nil {
		s.dead = err
	}
	return s.dead
}

// Close stops the adapter.
//
// IT GIVES EOF A BOUNDED CHANCE BEFORE KILLING, through stopAdapter -- see its
// comment for the race this had and for why the kill is kept. Closing stdin is
// not a courtesy to a well-behaved adapter, it is the stop signal: the
// adapter's own teardown is a `defer`, and a defer does not run under SIGKILL,
// so killing at once made whether it cleaned up a coin flip.
//
// THE CANCEL COMES LAST AND THAT ORDER IS THE FIX. `s.cancel()` is the cancel
// of an exec.CommandContext, so calling it IS a kill -- it was running before
// the wait, which meant the grace this function now takes could never have been
// taken. Nothing is lost by moving it: the process is already reaped by then,
// and the call still releases the context.
func (s *Session) Close() error {
	s.once.Do(func() {
		close(s.done)
		if s.stdin != nil {
			_ = s.stdin.Close()
		}
		if s.cmd != nil && s.cmd.Process != nil {
			// THE SAME GRACE AND KILL AS stopAdapter, through the session's one
			// waiter: the EOF path may already have reaped this process to name
			// its exit, and a second cmd.Wait would answer "Wait was already
			// called" at once and skip the grace.
			s.reap()
			select {
			case <-s.waited:
			case <-time.After(StopGrace):
				_ = s.cmd.Process.Kill()
				<-s.waited
			}
		}
		s.cancel()
	})
	return nil
}

// exitBound is how long the EOF path waits for an adapter that closed its
// stdout to exit, so its status can be named. An adapter that closes stdout
// and keeps running is reported as such rather than waited on.
const exitBound = 2 * time.Second

// reap starts the session's one waiter.
func (s *Session) reap() {
	s.waitOnce.Do(func() {
		go func() {
			s.waitErr = s.cmd.Wait()
			close(s.waited)
		}()
	})
}

// exitDetail names how the adapter ended: "exited with status 0", the
// process's own "exit status N" or "signal: ...", or that it was still running
// when the bound ran out.
func (s *Session) exitDetail(bound time.Duration) string {
	if s.cmd == nil || s.cmd.Process == nil {
		return "no process to reap"
	}
	s.reap()
	select {
	case <-s.waited:
		return exitWords(s.waitErr)
	case <-time.After(bound):
		return fmt.Sprintf("still running %s after it closed its stdout", bound)
	}
}

// exitWords names how a reaped adapter ended: "exited with status 0", the
// process's own "exit status N" or "signal: ...", or why reaping failed.
func exitWords(waitErr error) string {
	if waitErr == nil {
		return "exited with status 0"
	}
	var exit *exec.ExitError
	if errors.As(waitErr, &exit) {
		return exit.Error()
	}
	return "reaping it failed: " + waitErr.Error()
}

// AdapterGone is an exchange that failed because the adapter closed, or could
// not be written to, before it answered (rumor#214). What is a whole clause,
// subject included; Error adds how long after launch, and how the process
// ended -- the exit status
// docs/contract.md:46-47 asks for in the detail.
//
// Stderr IS RAW AND IS NEVER PART OF Error(). It is the tail of what the
// adapter wrote to stderr, which can quote anything the adapter was given,
// a store's DSN included. So a caller that only formats this error cannot
// leak it, and a caller that shows it must redact it first: cmd/rumor runs it
// through the store's redaction (fable, coop rumor/2696).
type AdapterGone struct {
	What   string
	After  time.Duration
	Exit   string
	Stderr string
	Err    error
}

func (e *AdapterGone) Error() string {
	return fmt.Sprintf("%s %s after it was launched (%s): %v", e.What, e.After, e.Exit, e.Err)
}

func (e *AdapterGone) Unwrap() error { return e.Err }

// stderrTailBytes bounds what is kept of an adapter's stderr: enough for its
// last words, never an unbounded buffer behind a chatty adapter.
const stderrTailBytes = 2048

// stderrTail keeps the last stderrTailBytes an adapter wrote to stderr.
type stderrTail struct {
	mu      sync.Mutex
	b       []byte
	dropped int
}

func (t *stderrTail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if over := len(t.b) - stderrTailBytes; over > 0 {
		t.dropped += over
		t.b = append([]byte(nil), t.b[over:]...)
	}
	return len(p), nil
}

// String is the tail, prefixed with how much was dropped when anything was.
func (t *stderrTail) String() string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dropped > 0 {
		return fmt.Sprintf("[%d earlier byte(s) dropped]\n%s", t.dropped, t.b)
	}
	return string(t.b)
}

// stampEnvelope puts the envelope on one request and hands back the value to
// encode, reporting false for a kind it has no case for.
//
// IT IS A FUNCTION AND NOT A SWITCH INSIDE `exchange` for one reason: `Session`
// needs a live process, so a switch in there can only be reached by spawning an
// adapter, and the kind that was MISSING from it shipped green because no test
// spawned one to send a flow. Out here, every kind in the `requests` table can
// be driven through it in microseconds, which is what
// TestEveryRequestKindCanBeStamped does.
//
// THE ENVELOPE IS STAMPED BY TYPE, not through a promoted field on an
// interface value: Message carries Env() and nothing settable, so each
// request shape is named once here. The same go1.26 language floor that
// keeps Describe's literal spelled out applies (see client.go).
func stampEnvelope(req Message, kind Kind, env Envelope) (any, bool) {
	var body any
	switch kind {
	case KindDescribe:
		r, _ := req.(DescribeRequest)
		r.Envelope = env
		body = r
	case KindExecute:
		r, _ := req.(ExecuteRequest)
		r.Envelope = env
		body = r
	case KindObserve:
		r, _ := req.(ObserveRequest)
		r.Envelope = env
		body = r
	case KindSession:
		r, _ := req.(SessionRequest)
		r.Envelope = env
		body = r
	case KindClock:
		r, _ := req.(ClockRequest)
		r.Envelope = env
		body = r
	case KindFlow:
		// MISSING UNTIL R9.1's SECOND HEAD, and `Session.Flow` therefore NEVER
		// WORKED: `fdfc6e3` added the method, the kind, both shape tables, the
		// decoder cases and the fake's answer, and every suite stayed green
		// because nothing called the method. It returned "flow is not a request
		// kind this session can send" on every call. Found by writing the
		// end-to-end arm that tests/wire now carries -- a method with no caller
		// is a method with no evidence, which is the finding
		// TestTheKeptSessionObserves already records against `.Observe(`.
		r, _ := req.(FlowRequest)
		r.Envelope = env
		body = r
	default:
		return nil, false
	}
	return body, true
}
