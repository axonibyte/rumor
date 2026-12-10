package wire

import (
	"strings"
	"sync"
)

// Exchange is one api exchange AS IT CROSSED THE WIRE (R12 d4b, rook's ruling
// at coop r12.4b/1): what rumor sent the adapter and what the adapter
// answered, per execute, and nothing the wire does not carry. An HTTP method,
// path or status is the adapter's own knowledge -- an execute carries an
// action and its args, and its answer carries ids and a response typed `any`
// -- so none is a field here; a report that needs them is a contract revision
// of its own, not a guess made here.
//
// ONLY THE TOKEN IS REDACTED (quill, coop r12.4b/2 R2). `[redaction].sensitive`
// names CSS selectors on PAGES, and an api body is not a page, so a field the
// project counts as sensitive -- a card number in a response -- is carried
// here as answered. Nothing can mask it without a declaration for json, which
// does not exist; a reader deciding whether to share a report must be told so.
type Exchange struct {
	// Step and Actor are the caller's (Transcript.Stamp): the session knows
	// neither.
	Step  int    `json:"step"`
	Actor string `json:"actor"`
	// Action and Args are what was sent, the actor's token redacted wherever
	// it appears in them.
	Action string         `json:"action"`
	Args   map[string]any `json:"args"`
	// IDs and Response are what the adapter answered, the token redacted;
	// both null when the exchange failed.
	IDs      map[string]any `json:"ids"`
	Response any            `json:"response"`
	// Error is why the exchange failed -- a fault envelope, a timeout, a
	// poisoned session -- redacted; empty when it was answered.
	Error string `json:"error"`
}

// TokenRedacted is what a token reads in a transcript: the act named, so a
// reader can tell a redacted value from an empty one.
const TokenRedacted = "<token redacted>"

// Transcript is what a caller hands a Session (Transcribe) to have every
// execute recorded as it crossed the wire. It records and changes nothing
// the session answers.
type Transcript struct {
	mu    sync.Mutex
	step  int
	actor string
	// Exchanges is every execute recorded, in the order sent.
	Exchanges []Exchange
}

// Stamp sets the step and actor the exchanges recorded next belong to, which
// only the caller knows.
func (t *Transcript) Stamp(step int, actor string) {
	t.mu.Lock()
	t.step, t.actor = step, actor
	t.mu.Unlock()
}

// Snapshot answers the exchanges recorded so far, as a copy.
func (t *Transcript) Snapshot() []Exchange {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Exchange(nil), t.Exchanges...)
}

func (t *Transcript) add(req ExecuteRequest, resp *ExecuteResponse, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	x := Exchange{Step: t.step, Actor: t.actor, Action: req.Action}
	// A COPY, NEVER THE CALLER'S MAP: redacting in place would change the
	// args the walk goes on to use.
	x.Args, _ = scrub(req.Args, req.Token).(map[string]any)
	if err != nil {
		x.Error = scrubString(err.Error(), req.Token)
	} else if resp != nil {
		x.IDs, _ = scrub(resp.IDs, req.Token).(map[string]any)
		x.Response = scrub(resp.Response, req.Token)
	}
	t.Exchanges = append(t.Exchanges, x)
}

// Transcribe has the session record every execute into t from here on; nil
// stops it.
func (s *Session) Transcribe(t *Transcript) { s.transcript = t }

// scrub answers a deep copy of a decoded JSON value with every occurrence of
// token in a string replaced by TokenRedacted. A nil map stays nil.
func scrub(v any, token string) any {
	switch x := v.(type) {
	case map[string]any:
		if x == nil {
			return map[string]any(nil)
		}
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[scrubString(k, token)] = scrub(e, token)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = scrub(e, token)
		}
		return out
	case string:
		return scrubString(x, token)
	}
	return v
}

func scrubString(s, token string) string {
	if token == "" {
		return s
	}
	return strings.ReplaceAll(s, token, TokenRedacted)
}
