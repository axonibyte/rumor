package wire

import "strings"

// At resolves a dotted path against a decoded answer -- `body.error`,
// `body.id` -- and reports whether every segment was there. It is the ONE
// reader of a path into an answer (rook, coop r13.1/14): `[refusal].message`
// (internal/fuzz) and `[[action]].shape` (internal/schedule) both name fields
// this way, and two readers would be free to disagree about the same answer --
// about a non-table in the middle, or an empty segment -- which is exactly the
// drift one reader prevents.
//
// A NON-TABLE IN THE MIDDLE ends the walk as not found, and so does an empty
// path: a path names a value inside a table, and a scalar has no inside. A
// present JSON null is found, with a nil value, so a caller can tell "the
// field is there and null" from "the field is not there".
func At(answer any, path string) (any, bool) {
	if path == "" {
		return nil, false
	}
	cur := answer
	for _, name := range strings.Split(path, ".") {
		tbl, isTable := cur.(map[string]any)
		if !isTable {
			return nil, false
		}
		next, has := tbl[name]
		if !has {
			return nil, false
		}
		cur = next
	}
	return cur, true
}
