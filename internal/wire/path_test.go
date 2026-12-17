package wire

import "testing"

// At IS THE ONE READER OF A PATH INTO AN ANSWER, and until R13 d1b it had no arm
// of its own -- it was guarded only through its two callers, internal/schedule
// and internal/fuzz (quill, coop r13/14). Each case is a reading the callers
// rely on: a nested value, a miss at each depth, a non-table mid-path, an empty
// path, and a PRESENT null, which is found with a nil value -- the case a caller
// needs to tell "the field is there and null" from "the field is not there",
// and the one quill's mutant read as absent with internal/fuzz still green.
func TestAtResolvesAPathAndTellsANullFromAnAbsence(t *testing.T) {
	answer := map[string]any{"status": 200.0, "body": map[string]any{
		"id": "e1", "gone": nil, "inner": map[string]any{"n": 3.0}, "text": "x"}}
	for _, c := range []struct {
		path  string
		want  any
		found bool
	}{
		{"status", 200.0, true},
		{"body.id", "e1", true},
		{"body.inner.n", 3.0, true},
		{"body.gone", nil, true},
		{"body.absent", nil, false},
		{"absent.id", nil, false},
		{"body.text.more", nil, false},
		{"body.inner.n.more", nil, false},
		{"", nil, false},
	} {
		got, found := At(answer, c.path)
		if found != c.found || got != c.want {
			t.Errorf("At(%q) = %v, %v; want %v, %v", c.path, got, found, c.want, c.found)
		}
	}
	if v, found := At("not a table", "a"); found || v != nil {
		t.Errorf("At on a scalar answer = %v, %v; want nothing found", v, found)
	}
}
