// Package redact removes a store's DSN, and its password, from text.
//
// IT EXISTS SO THE REDACTION CARRIES NO DATABASE DRIVER. internal/store holds
// the drivers, and internal/validate -- which must redact a dead adapter's
// stderr (rumor#218) -- has none in its graph and should not gain them to
// remove a string. The logic is store's own, moved here unchanged, and store
// delegates to it, so store's existing cells still drive it.
package redact

import (
	"net/url"
	"strings"
)

// DSN returns text with dsn replaced by <dsn>, and the DSN's password -- as
// written and as decoded -- replaced by <redacted>.
func DSN(text, dsn string) string {
	if dsn != "" {
		text = strings.ReplaceAll(text, dsn, "<dsn>")
	}
	if pw := password(dsn); pw != "" {
		text = strings.ReplaceAll(text, pw, "<redacted>")
		// AND ITS DECODED FORM: password() reads the userinfo as written, so a
		// password with percent-encoded specials comes back encoded, while a
		// driver that parsed the URL prints it decoded -- and a literal replace
		// of the encoded form misses that (quill's positional worry at coop
		// r13.2/45, sharpened; store's TestRedactRemovesAPercentEncodedPasswordInEitherForm).
		if dec, derr := url.PathUnescape(pw); derr == nil && dec != pw && dec != "" {
			text = strings.ReplaceAll(text, dec, "<redacted>")
		}
	}
	return text
}

// password is the userinfo password of a URL-form DSN, or "".
func password(dsn string) string {
	at := strings.LastIndex(dsn, "@")
	scheme := strings.Index(dsn, "://")
	if at < 0 || scheme < 0 || at < scheme {
		return ""
	}
	userinfo := dsn[scheme+3 : at]
	if i := strings.Index(userinfo, ":"); i >= 0 {
		return userinfo[i+1:]
	}
	return ""
}
