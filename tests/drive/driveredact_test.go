package drive_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// echoSystem issues a planted credential -- a bearer token in the session's
// body and a cookie -- and ECHOES whatever credential each request carried back
// in its answer, which is the shape of a system that leaks its own secret.
func echoSystem(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sessions", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "PLANTED-COOKIE-7f3a", Path: "/"})
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"token": "PLANTED-BEARER-9c1e"})
	})
	mux.HandleFunc("POST /echo", func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Cookie("sid")
		cookie := ""
		if c != nil {
			cookie = c.Value
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"auth": r.Header.Get("Authorization"), "cookie": cookie})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// A CREDENTIAL THE SYSTEM ECHOES REACHES NO TRANSCRIPT, for either session
// scheme (quill, coop r13.1/20; clause 3's shape). A real `rumor drive http`
// process is opened through wire.Open with a transcript attached, against a
// system that echoes the credential each request carried. TWO ORACLES, the
// precondition first: the driver's RAW answer does carry the planted value --
// so there is a leak to scrub, and an arm over a system that echoed nothing
// could not pass -- and the TRANSCRIPT holds no byte of it, only the
// redaction marker. For the cookie scheme this holds because the cookie's value
// IS the wire's session token, which the transcript scrubs.
//
// WHAT THIS DOES NOT PROVE: a report, frame or image built from the run --
// those are built from the transcript and the browser, and toy-http drives no
// browser; the report's own redaction arms (d7b) carry those.
func TestACredentialTheSystemEchoesReachesNoTranscript(t *testing.T) {
	srv := echoSystem(t)
	for _, c := range []struct{ scheme, auth, planted string }{
		{"bearer", `token = "body.token"`, "PLANTED-BEARER-9c1e"},
		{"cookie", `cookie = "sid"`, "PLANTED-COOKIE-7f3a"},
	} {
		dir := t.TempDir()
		bindingsTOML := `
[http]
base_env = "ECHO_ADDR"

  [http.session]
  method = "POST"
  path = "/sessions"
  scheme = "` + c.scheme + `"
  ` + c.auth + `

[[action]]
name = "echo"
context = "api"
http = { method = "POST", path = "/echo" }
`
		if err := os.WriteFile(filepath.Join(dir, "bindings.toml"), []byte(bindingsTOML), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("ECHO_ADDR", srv.URL)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		sess, err := wire.Open(ctx, wire.Spawn{Command: []string{rumorBin, "drive", "http", dir}, Env: []string{"ECHO_ADDR"}}, 10*time.Second)
		if err != nil {
			cancel()
			t.Fatalf("%s: opening the driver: %v", c.scheme, err)
		}
		tr := &wire.Transcript{}
		sess.Transcribe(tr)
		s, err := sess.StartSession(wire.SessionRequest{Actor: "alice", Context: "api"})
		if err != nil {
			t.Fatalf("%s: session: %v", c.scheme, err)
		}
		resp, err := sess.Execute(wire.ExecuteRequest{Action: "echo", Token: s.Token, Args: map[string]any{}})
		_ = sess.Close()
		cancel()
		if err != nil {
			t.Fatalf("%s: execute: %v", c.scheme, err)
		}
		raw, _ := json.Marshal(resp.Response)
		if !strings.Contains(string(raw), c.planted) {
			t.Fatalf("%s: the driver's answer %s does not carry the planted %q, so the system echoed nothing and "+
				"this arm has no leak to scrub", c.scheme, raw, c.planted)
		}
		// ENCODED WITHOUT HTML ESCAPING: json.Marshal writes "<" as \u003c, and
		// the first cut of this arm read the escaped marker as "nothing was
		// scrubbed" while the scrub had worked.
		var buf strings.Builder
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(tr.Snapshot()); err != nil {
			t.Fatal(err)
		}
		rec := []byte(buf.String())
		if strings.Contains(string(rec), c.planted) || strings.Contains(string(rec), "PLANTED") {
			t.Errorf("%s: the transcript carries the planted credential: %s", c.scheme, rec)
		}
		if !strings.Contains(string(rec), wire.TokenRedacted) {
			t.Errorf("%s: the transcript holds no %q, so nothing was scrubbed: %s", c.scheme, wire.TokenRedacted, rec)
		}
		proof.Logf(t, "PROOF %s: the system echoed the planted credential into the driver's answer, and the transcript holds only %q",
			c.scheme, wire.TokenRedacted)
	}
}
