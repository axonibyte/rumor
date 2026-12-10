package browser

import (
	"context"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// burn holds the box at load while an arm runs, so the measurement this arm
// stands on (coop r11/72: a throw heard in its own step 4 of 15 idle and 0 of
// 15 under load) is the condition it is checked under. It returns the stop.
//
// THE SPIN IS THE POINT, so it is written as a spin on a flag rather than as a
// select with an empty default (staticcheck SA5004 names that shape, rightly,
// as an accident everywhere else).
func burn() func() {
	var stopped atomic.Bool
	var wg sync.WaitGroup
	for i := 0; i < runtime.NumCPU(); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stopped.Load() {
			}
		}()
	}
	return func() { stopped.Store(true); wg.Wait() }
}

// window is one step through Window: the opening boundary discarded, the
// navigation, the closing boundary kept -- the walk's own shape.
func window(t *testing.T, ctx context.Context, d *Driver, w *Watch, session, base, page string) ([]Fault, []string) {
	t.Helper()
	if _, _, err := w.Window(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.navigate(ctx, session, base, page, ""); err != nil {
		t.Fatal(err)
	}
	f, r, err := w.Window(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return f, r
}

// TestAThrowCarriesTheRealmOfTheStepThatRaisedIt is the identity half of the
// late-throw limit (coop r11/70-73). Under load, a page that throws and then a
// clean page, n times: the throw may be HEARD in either window -- that is the
// measured fact this arm does not pin -- but it always CARRIES the realm the
// throwing step's window recorded, and never the clean step's. The PREMISE is
// asserted first: each navigation's document is PLACED by its own window's
// boundary -- the getRealms query, not the realmCreated event, which this arm
// caught lagging the barrier under load (CI run 857, coop r11/166) -- or there
// would be nothing to attribute by.
func TestAThrowCarriesTheRealmOfTheStepThatRaisedIt(t *testing.T) {
	ctx, d, w, session, base := realWatch(t, "", func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/throw" {
			page(rw, `<script>throw new Error("planted throw")</script>`)
			return
		}
		page(rw, `<p>clean</p>`)
	})
	stop := burn()
	defer stop()

	const n = 8
	late := 0
	for i := 0; i < n; i++ {
		fa, ra := window(t, ctx, d, w, session, base, "/throw")
		fb, rb := window(t, ctx, d, w, session, base, "/clean")
		if len(ra) != 1 || len(rb) != 1 || ra[0] == rb[0] {
			t.Fatalf("trial %d: each navigation's boundary must place exactly one document of its own, got %v then %v", i, ra, rb)
		}
		var throw *Fault
		for _, set := range [][]Fault{fa, fb} {
			for j := range set {
				if strings.Contains(set[j].Text, "planted throw") {
					throw = &set[j]
				}
			}
		}
		if throw == nil {
			t.Fatalf("trial %d: the throw was heard in neither window", i)
		}
		if throw.Realm != ra[0] {
			t.Errorf("trial %d: the throw carries realm %q, and the step that raised it recorded %q (the clean step after it recorded %q)",
				i, throw.Realm, ra[0], rb[0])
		}
		for _, f := range fa {
			if strings.Contains(f.Text, "planted throw") {
				goto onTime
			}
		}
		late++
	onTime:
	}
	t.Logf("of %d throws, %d were heard after their own step's boundary; every one carried its own step's realm", n, late)
}

// TestAResponseAndARateFaultCarryNoRealm: only a console entry names a
// document. A 5xx or a rate fault says nothing about which page it came from,
// so the walk keeps attributing those by window, and an empty Realm is how it
// knows to.
func TestAResponseAndARateFaultCarryNoRealm(t *testing.T) {
	f, ok := counts("network.responseCompleted", []byte(`{"response":{"url":"http://h/x","status":503}}`), "")
	if !ok || f.Realm != "" {
		t.Fatalf("a 5xx: %+v, %v", f, ok)
	}
	f, ok = counts("log.entryAdded", []byte(`{"level":"error","text":"x","source":{"realm":"R1"}}`), "")
	if !ok || f.Realm != "R1" {
		t.Fatalf("a console error did not carry its realm: %+v, %v", f, ok)
	}
}
