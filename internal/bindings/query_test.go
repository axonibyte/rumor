package bindings

import "testing"

// R13 d2, ARM 1: WHAT A MALFORMED QUERY MUST BE REFUSED FOR, BY NAME.
//
// DRIVEN AND NOT DECLARED. This project's most-repeated defect is a refusal
// written in a comment that nothing performs -- arm 19's lesson, and
// bindings.go's own Query field carried exactly that for a phase ("AND
// SOMETHING REFUSES IT NOW, which it did not when this sentence was written").
// So every row below mutates a well-formed document and asserts the refusal
// names its PATH and says something a reader can act on.
//
// The table's shape is TestWhatCannotBeReadAsBindingsIsRefused's, deliberately:
// one idiom for one job (see query.go's note on mirroring observationHTTP).
func TestWhatCannotBeReadAsADirectQueryIsRefused(t *testing.T) {
	// obs0 reaches the first observation, which wellFormed() declares with
	// args = ["event"] -- the argument every row below binds or fails to.
	obs0 := func(doc map[string]any) map[string]any {
		return doc["observation"].([]any)[0].(map[string]any)
	}
	// args ARE DECLARED HERE AND THE CONTROL IS WHY. wellFormed()'s first
	// observation declares none, so without this every placeholder row below
	// would be refused with "it supplies none" -- passing the table while
	// testing nothing about the cross-check. The control arm caught exactly
	// that on this file's first run.
	direct := func(doc map[string]any, q map[string]any) {
		o := obs0(doc)
		o["source"] = "direct"
		o["component"] = "store"
		o["args"] = []any{"event"}
		o["query"] = q
	}

	for _, tc := range []struct {
		name, path, want string
		mutate           func(map[string]any)
	}{
		{"no statement", "observation[0].query.sql", "a query declares the statement it asks", func(doc map[string]any) {
			direct(doc, map[string]any{"returns": "number"})
		}},
		{"an empty statement", "observation[0].query.sql", "would read as an answer of absence", func(doc map[string]any) {
			direct(doc, map[string]any{"sql": "   ", "returns": "number"})
		}},
		{"no declared meaning", "observation[0].query.returns", "declares what its answer MEANS", func(doc map[string]any) {
			direct(doc, map[string]any{"sql": "SELECT 1"})
		}},
		{"a third kind of answer", "observation[0].query.returns", "reads number and text", func(doc map[string]any) {
			direct(doc, map[string]any{"sql": "SELECT 1", "returns": "json"})
		}},
		// THE CROSS-CHECK AGAINST THE DECLARED ARGS, which is http.go's rule
		// for a path template and is the same rule here: a placeholder naming
		// an argument the observation does not supply can never be bound.
		{"a placeholder the observation does not supply", "observation[0].query.sql", "does not supply", func(doc map[string]any) {
			direct(doc, map[string]any{
				"sql":     "SELECT count(*) FROM attendance WHERE event_id = {evt}",
				"returns": "number",
			})
		}},
		// AND THE ARM THAT MAKES "A VALUE CANNOT BECOME SYNTAX" STRUCTURAL.
		// Each of these three would have to be honoured by SUBSTITUTING the
		// argument into the statement, because no driver can bind a parameter
		// inside a literal or an identifier. Refused at declare time, so the
		// driver never has to decide and no reviewer has to trust that it
		// decided well.
		{"a placeholder inside a string literal", "observation[0].query.sql", "stands alone and is BOUND", func(doc map[string]any) {
			direct(doc, map[string]any{
				"sql":     "SELECT count(*) FROM attendance WHERE event_id = '{event}'",
				"returns": "number",
			})
		}},
		{"a placeholder spliced into an identifier", "observation[0].query.sql", "stands alone and is BOUND", func(doc map[string]any) {
			direct(doc, map[string]any{
				"sql":     "SELECT count(*) FROM attendance_{event}",
				"returns": "number",
			})
		}},
		{"a placeholder spliced into a qualified name", "observation[0].query.sql", "stands alone and is BOUND", func(doc map[string]any) {
			direct(doc, map[string]any{
				"sql":     "SELECT count(*) FROM public.{event}",
				"returns": "number",
			})
		}},
		// A STATEMENT ON A SOURCE THAT ASKS THE STORE NOTHING. The engine would
		// ignore it, which is the state a project must not be able to reach
		// quietly: it means the author believes a read is happening that is
		// not.
		{"a statement on an api observation", "observation[0].query", "asks the store nothing", func(doc map[string]any) {
			o := obs0(doc)
			o["args"] = []any{"event"}
			o["query"] = map[string]any{"sql": "SELECT 1", "returns": "number"}
		}},
	} {
		doc := wellFormed()
		tc.mutate(doc)
		rep := Parse(doc)
		if rep.OK() {
			t.Errorf("%s: accepted", tc.name)
			continue
		}
		if !names(rep.Refusals, tc.path, tc.want) {
			t.Errorf("%s: refusals are %v", tc.name, rep.Refusals)
		}
	}
}

// AND THE CONTROL THE TABLE ABOVE IS USELESS WITHOUT: a well-formed query is
// ACCEPTED, and its params are derived from the statement rather than declared
// twice. Without this row every refusal above could be a decoder that refuses
// everything, which is the failure mode a refusal table cannot see on its own.
func TestAWellFormedDirectQueryIsCarriedWithItsParamsDerived(t *testing.T) {
	doc := wellFormed()
	o := doc["observation"].([]any)[0].(map[string]any)
	o["source"] = "direct"
	o["component"] = "store"
	o["args"] = []any{"event"}
	o["query"] = map[string]any{
		"sql":     "SELECT count(*) FROM attendance WHERE event_id = {event} AND event_id <> {event}",
		"returns": "number",
	}
	rep := Parse(doc)
	if !rep.OK() {
		t.Fatalf("a well-formed query was refused: %v", rep.Refusals)
	}
	q := rep.Bindings.Observations[0].Query
	if q == nil {
		t.Fatal("the query table was read and dropped: Observations[0].Query is nil")
	}
	if q.Returns != "number" {
		t.Errorf("returns is %q, wanted number", q.Returns)
	}
	// ONCE, NOT TWICE: the same argument bound in two places is one parameter
	// to supply, and a reader who sees it listed twice cannot tell whether the
	// driver will supply one value or two.
	if len(q.Params) != 1 || q.Params[0] != "event" {
		t.Errorf("params are %v, wanted [event] exactly once", q.Params)
	}
}
