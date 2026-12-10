package wire

import (
	"encoding/json"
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
	// THE ARGS AS THEY CROSSED THE WIRE: encoded and decoded once, so every
	// typed container the caller built -- a []string, a map[string]string --
	// is the json shape the adapter received, and scrub reaches into it. A
	// switch over Go types would let any type it did not name carry the token
	// straight through (quill, coop r12.4b/9). It is also a COPY, never the
	// caller's map: redacting in place would change the args the walk goes on
	// to use.
	if wired, werr := asWired(req.Args); werr != nil {
		x.Error = "the args could not be recorded as they crossed the wire: " + scrubString(werr.Error(), req.Token)
	} else {
		x.Args, _ = scrub(wired, req.Token).(map[string]any)
	}
	if err != nil {
		x.Error = joinErr(x.Error, scrubString(err.Error(), req.Token))
	} else if resp != nil {
		x.IDs, _ = scrub(resp.IDs, req.Token).(map[string]any)
		x.Response = scrub(resp.Response, req.Token)
	}
	t.Exchanges = append(t.Exchanges, x)
}

// asWired is a value as the wire carries it: json-encoded and decoded into
// maps, slices, strings, numbers, booleans and null.
func asWired(v map[string]any) (any, error) {
	if v == nil {
		return map[string]any(nil), nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func joinErr(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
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
