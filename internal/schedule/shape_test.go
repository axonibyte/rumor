package schedule

import (
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
)

// AN ACCEPTED ANSWER IS JUDGED FIELD BY FIELD AGAINST ITS DECLARED SHAPE
// (vocabulary v10, fable's ruling at coop r13.1/5). THE ABSENCE FIRST: an
// answer that carries every declared field at its declared type yields no
// finding, so the arms below are not satisfied by a judge that always finds
// one. Then each kind on its own field, both at once in SORTED field order (two
// attempts of one seed must name the same misses), a JSON null read as the
// wrong type rather than as absent, any JSON number read as `number`, and an
// answer that is not a table at all -- every declared field absent from it.
// The record's words name the action, the field, the declared type and what
// came back (item 4: a wrong declaration must be readable from the record).
func TestAnAcceptedAnswerIsJudgedFieldByFieldAgainstItsShape(t *testing.T) {
	// THE ANSWER IS THE TOY'S SHAPE, {status, body}, AND THE KEYS ARE PATHS
	// (rook, coop r13.1/14): the first cut read top-level keys only and passed
	// on a fixture that answered flat, while the toy answers every accepted
	// action as {status, body} -- so on the toy every field read absent.
	a := bindings.Action{Name: "create_event", Shape: map[string]string{
		"body.id": "string", "body.capacity": "number", "body.open": "bool"}}
	ans := func(body map[string]any) map[string]any { return map[string]any{"status": 201.0, "body": body} }
	good := ans(map[string]any{"id": "e1", "capacity": 3.0, "open": true, "extra": "ignored"})
	if got := ShapeMisses("alice", a, good); len(got) != 0 {
		t.Fatalf("an answer matching its shape yielded %d finding(s): %+v -- every arm below would pass for "+
			"a judge that always finds one", len(got), got)
	}
	if got := ShapeMisses("alice", bindings.Action{Name: "x"}, map[string]any{}); got != nil {
		t.Errorf("an action declaring no shape yielded %+v, want nil", got)
	}

	check := func(name string, answer any, want [][3]string) {
		t.Helper()
		got := ShapeMisses("alice", a, answer)
		if len(got) != len(want) {
			t.Fatalf("%s: %d finding(s), want %d: %+v", name, len(got), len(want), got)
		}
		for i, w := range want {
			f := got[i]
			if f.Value != engine.FindingShape || f.Kind != w[0] || !f.Defined {
				t.Errorf("%s[%d]: value %q kind %q defined %v, want %q %q true", name, i, f.Value, f.Kind, f.Defined,
					engine.FindingShape, w[0])
			}
			if f.Overlay == nil || f.Overlay.Rule != "engine.shape" || !strings.Contains(f.Overlay.Detail, w[1]) ||
				!strings.Contains(f.Overlay.Detail, w[2]) || !strings.Contains(f.Overlay.Detail, "create_event") {
				t.Errorf("%s[%d]: overlay %+v does not name the action, %q and %q", name, i, f.Overlay, w[1], w[2])
			}
		}
	}
	check("dropped INSIDE body", ans(map[string]any{"id": "e1", "open": true}),
		[][3]string{{engine.ShapeAbsent, `"body.capacity"`, "declares as number"}})
	check("type", ans(map[string]any{"id": 7.0, "capacity": 3.0, "open": true}),
		[][3]string{{engine.ShapeType, `"body.id" as number (7)`, "declares as string"}})
	check("both, sorted", ans(map[string]any{"id": "e1", "capacity": "3"}),
		[][3]string{{engine.ShapeType, `"body.capacity" as string`, "declares as number"},
			{engine.ShapeAbsent, `"body.open"`, "declares as bool"}})
	check("null is the wrong type, not absence", ans(map[string]any{"id": nil, "capacity": 3.0, "open": true}),
		[][3]string{{engine.ShapeType, `"body.id" as null`, "declares as string"}})
	check("a non-table mid-path is every field absent", map[string]any{"status": 201.0, "body": "ok"},
		[][3]string{{engine.ShapeAbsent, `"body.capacity"`, ""}, {engine.ShapeAbsent, `"body.id"`, ""}, {engine.ShapeAbsent, `"body.open"`, ""}})
	check("the flat answer the first cut read: every PATH absent", map[string]any{"id": "e1", "capacity": 3.0, "open": true},
		[][3]string{{engine.ShapeAbsent, `"body.capacity"`, ""}, {engine.ShapeAbsent, `"body.id"`, ""}, {engine.ShapeAbsent, `"body.open"`, ""}})
}
