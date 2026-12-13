package wire_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

const transcriptTok = "tok-transcript-8810"

// A TRANSCRIPT RECORDS WHAT CROSSED THE WIRE, AND ONLY THAT (R12 d4b, rook's
// ruling at coop r12.4b/1): per execute, the caller's step and actor, the
// action and args sent, and the ids and response answered -- the actor's
// token redacted wherever it appears, in a key or a value, at any depth. The
// adapter here echoes the token back in both halves, so a redaction that
// covered only the request, or only strings at the top, would leave it.
// And the CALLER'S args are not touched: the walk goes on using them.
func TestATranscriptRecordsWhatCrossedTheWireTokenRedacted(t *testing.T) {
	answer := mustJSON(t, wire.ExecuteResponse{
		Envelope: wire.Envelope{Kind: wire.KindExecute, Contract: wire.ContractVersion, ID: "2"},
		IDs:      map[string]any{"event": "e7", "echo-" + transcriptTok: "k"},
		Response: map[string]any{"status": 200, "body": map[string]any{
			"note":   "issued " + transcriptTok,
			"tokens": []any{transcriptTok, "other"},
		}},
	})
	sess := open(t, cannedAdapter(t, realDescribeLine(t), answer))
	tr := &wire.Transcript{}
	sess.Transcribe(tr)
	tr.Stamp(3, "alice")
	args := map[string]any{"name": "picnic", "auth": "Bearer " + transcriptTok,
		// TWO LEVELS DOWN in the request too (quill, coop r12.4b/2 R1), and a
		// key NAMED like a token whose value is not one: redaction goes by
		// value, never by a key's name, so that value must survive.
		"nested": map[string]any{"deep": []any{"x", transcriptTok}},
		"token":  "plain-value"}
	if _, err := sess.Execute(wire.ExecuteRequest{Action: "create_event", Token: transcriptTok, Args: args}); err != nil {
		t.Fatal(err)
	}
	if args["auth"] != "Bearer "+transcriptTok {
		t.Errorf("the caller's args were changed in place: %v", args)
	}
	got := tr.Snapshot()
	if len(got) != 1 {
		t.Fatalf("recorded %d exchanges, want 1: %+v", len(got), got)
	}
	x := got[0]
	if x.Step != 3 || x.Actor != "alice" || x.Action != "create_event" || x.Error != "" {
		t.Errorf("the exchange reads %+v", x)
	}
	nested, _ := x.Args["nested"].(map[string]any)
	deep, _ := nested["deep"].([]any)
	if x.Args["name"] != "picnic" || x.Args["auth"] != "Bearer "+wire.TokenRedacted ||
		len(deep) != 2 || deep[0] != "x" || deep[1] != wire.TokenRedacted || x.Args["token"] != "plain-value" {
		t.Errorf("the args read %v", x.Args)
	}
	if x.IDs["event"] != "e7" {
		t.Errorf("the ids read %v", x.IDs)
	}
	raw, _ := json.Marshal(x)
	if bytes.Contains(raw, []byte(transcriptTok)) {
		t.Errorf("the recorded exchange carries the token: %s", raw)
	}
	resp, _ := x.Response.(map[string]any)
	body, _ := resp["body"].(map[string]any)
	toks, _ := body["tokens"].([]any)
	if resp["status"] != float64(200) || body["note"] != "issued "+wire.TokenRedacted ||
		len(toks) != 2 || toks[0] != wire.TokenRedacted || toks[1] != "other" {
		t.Errorf("the recorded response reads %v", x.Response)
	}
	if _, ok := x.IDs["echo-"+wire.TokenRedacted]; !ok {
		t.Errorf("a token inside an ids KEY is not redacted: %v", x.IDs)
	}
}

// A FAILED EXCHANGE IS RECORDED TOO, with its error and nothing invented: ids
// and response null, the adapter's own detail in the error, the token
// redacted from it. A transcript that kept only answered exchanges would show
// a reader a run where nothing went wrong.
func TestAFailedExchangeIsRecordedWithItsError(t *testing.T) {
	fault := mustJSON(t, wire.ErrorResponse{
		Envelope: wire.Envelope{Kind: wire.KindError, Contract: wire.ContractVersion, ID: "2"},
		Error:    wire.Fault{Kind: wire.FaultInternal, Detail: "refused for " + transcriptTok},
	})
	sess := open(t, cannedAdapter(t, realDescribeLine(t), fault))
	tr := &wire.Transcript{}
	sess.Transcribe(tr)
	tr.Stamp(5, "bob")
	if _, err := sess.Execute(wire.ExecuteRequest{Action: "join_event", Token: transcriptTok}); err == nil {
		t.Fatal("a fault envelope read as a success")
	}
	got := tr.Snapshot()
	if len(got) != 1 {
		t.Fatalf("recorded %d exchanges, want 1", len(got))
	}
	x := got[0]
	if x.Step != 5 || x.Actor != "bob" || !strings.Contains(x.Error, "refused for "+wire.TokenRedacted) ||
		x.IDs != nil || x.Response != nil {
		t.Errorf("the failed exchange reads %+v", x)
	}
	raw, _ := json.Marshal(x)
	if bytes.Contains(raw, []byte(transcriptTok)) || !bytes.Contains(raw, []byte(`"response":null`)) {
		t.Errorf("the failed exchange's JSON is %s", raw)
	}
}

// NO TRANSCRIPT, NOTHING RECORDED; Transcribe(nil) stops a running one. The
// session answers the same either way.
func TestTranscribeNilRecordsNothing(t *testing.T) {
	ok := func(id string) string {
		return mustJSON(t, wire.ExecuteResponse{
			Envelope: wire.Envelope{Kind: wire.KindExecute, Contract: wire.ContractVersion, ID: id},
			IDs:      map[string]any{},
		})
	}
	sess := open(t, cannedAdapter(t, realDescribeLine(t), ok("2"), ok("3")))
	tr := &wire.Transcript{}
	sess.Transcribe(tr)
	if _, err := sess.Execute(wire.ExecuteRequest{Action: "a"}); err != nil {
		t.Fatal(err)
	}
	sess.Transcribe(nil)
	if _, err := sess.Execute(wire.ExecuteRequest{Action: "b"}); err != nil {
		t.Fatal(err)
	}
	if got := tr.Snapshot(); len(got) != 1 || got[0].Action != "a" {
		t.Errorf("after Transcribe(nil) the transcript holds %+v", got)
	}
}

// A TYPED CONTAINER IS SCRUBBED TOO (quill, coop r12.4b/9): args built in Go
// may hold a []string or a map[string]string, which a switch over json's
// shapes would pass through with the token in it. The transcript records the
// args as the wire carried them -- json -- so every container is reached.
func TestATypedContainerInTheArgsIsScrubbed(t *testing.T) {
	answer := mustJSON(t, wire.ExecuteResponse{
		Envelope: wire.Envelope{Kind: wire.KindExecute, Contract: wire.ContractVersion, ID: "2"},
		IDs:      map[string]any{},
	})
	sess := open(t, cannedAdapter(t, realDescribeLine(t), answer))
	tr := &wire.Transcript{}
	sess.Transcribe(tr)
	args := map[string]any{
		"typed_slice": []string{"x", transcriptTok},
		"typed_map":   map[string]string{"k": transcriptTok},
		"typed_deep":  map[string][]string{"a": {transcriptTok}},
	}
	if _, err := sess.Execute(wire.ExecuteRequest{Action: "a", Token: transcriptTok, Args: args}); err != nil {
		t.Fatal(err)
	}
	x := tr.Snapshot()[0]
	raw, _ := json.Marshal(x)
	if bytes.Contains(raw, []byte(transcriptTok)) {
		t.Errorf("a typed container carried the token through: %s", raw)
	}
	slice, _ := x.Args["typed_slice"].([]any)
	if len(slice) != 2 || slice[0] != "x" || slice[1] != wire.TokenRedacted {
		t.Errorf("the typed slice reads %v", x.Args["typed_slice"])
	}
	if got, ok := args["typed_slice"].([]string); !ok || got[1] != transcriptTok {
		t.Errorf("the caller's typed args were changed: %v", args)
	}
}

// ARGS THAT CANNOT CROSS THE WIRE ARE RECORDED AS SUCH, never dropped: a func
// value has no json form, the exchange fails, and the transcript says the
// args could not be recorded beside the failure.
func TestUnencodableArgsAreSaidNotDropped(t *testing.T) {
	sess := open(t, fakeSpawn())
	tr := &wire.Transcript{}
	sess.Transcribe(tr)
	_, err := sess.Execute(wire.ExecuteRequest{Action: sess.Described().Actions[0].Name,
		Args: map[string]any{"f": func() {}}})
	if err == nil {
		t.Fatal("an execute whose args have no json form succeeded")
	}
	got := tr.Snapshot()
	if len(got) != 1 || !strings.Contains(got[0].Error, "could not be recorded as they crossed the wire") ||
		got[0].Args != nil {
		t.Errorf("unencodable args recorded as %+v", got)
	}
}
