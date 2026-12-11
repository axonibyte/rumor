package browser

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
)

// ErrNoOutlinePrint is a driver that cannot print a PDF with an outline: one
// with no CDP passthrough, which is every driver but chromium's.
var ErrNoOutlinePrint = errors.New("this browser cannot print a PDF with bookmarks")

// PrintPDF prints the local page at htmlPath -- a report.html -- to a PDF whose
// OUTLINE (its bookmarks) is built from the page's headings, in a session of
// its own that it closes, so no actor's session is touched (R12 d5).
//
// THE ONE CDP CALL IN THE TREE, by fable's waiver of r9/73 at coop r12.5/10,
// FOR THIS CALL AND NOTHING ELSE. The W3C Print command's parameters are
// orientation, scale, background, page, margin, shrinkToFit and pageRanges:
// the SPEC has no outline parameter, so bookmarks cannot come through
// WebDriver on any driver, and this does not expire with a ChromeDriver
// release. Measured on Chromium and ChromeDriver 156: the W3C endpoint printed
// no /Outlines, and Page.printToPDF with generateDocumentOutline printed one
// bookmark per heading. A hygiene arm counts the passthrough's path so the
// waiver cannot widen silently. A driver without it answers ErrNoOutlinePrint,
// and the command line refuses such a browser BEFORE the walk.
func (d *Driver) PrintPDF(ctx context.Context, htmlPath string) ([]byte, error) {
	abs, err := filepath.Abs(htmlPath)
	if err != nil {
		return nil, fmt.Errorf("the report %q has no absolute path: %w", htmlPath, err)
	}
	var opened struct {
		Value struct {
			SessionID string `json:"sessionId"`
			Error     string `json:"error"`
			Message   string `json:"message"`
		} `json:"value"`
	}
	if err := d.call(ctx, http.MethodPost, "/session", d.capabilities(), &opened); err != nil {
		return nil, fmt.Errorf("opening a session to print the report%s: %w", d.whyNoSession(), err)
	}
	if opened.Value.Error != "" || opened.Value.SessionID == "" {
		return nil, fmt.Errorf("the driver refused a session to print the report: %s: %s",
			opened.Value.Error, opened.Value.Message)
	}
	session := opened.Value.SessionID
	defer func() {
		_ = d.call(context.WithoutCancel(ctx), http.MethodDelete, "/session/"+session, nil, nil)
	}()

	var nav struct {
		Value struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		} `json:"value"`
	}
	page := (&url.URL{Scheme: "file", Path: abs}).String()
	if err := d.call(ctx, http.MethodPost, "/session/"+session+"/url", map[string]any{"url": page}, &nav); err != nil {
		return nil, fmt.Errorf("opening the report to print it: %w", err)
	}
	if nav.Value.Error != "" {
		return nil, fmt.Errorf("opening the report to print it: %s: %s", nav.Value.Error, nav.Value.Message)
	}

	var printed struct {
		Value struct {
			Data    string `json:"data"`
			Error   string `json:"error"`
			Message string `json:"message"`
		} `json:"value"`
	}
	if err := d.call(ctx, http.MethodPost, "/session/"+session+"/goog/cdp/execute", map[string]any{
		"cmd": "Page.printToPDF",
		"params": map[string]any{
			"generateDocumentOutline": true,
			"printBackground":         true,
		},
	}, &printed); err != nil {
		// ONLY A DRIVER THAT ANSWERED AND REFUSED THE COMMAND lacks the
		// passthrough. A timeout, a cancelled run or a driver that failed
		// mid-print is that failure and is returned as itself: it says nothing
		// about what this browser can print (quill, coop r12.5/18-19).
		var se *StatusError
		if errors.As(err, &se) && refusedCommand(se.Code, se.W3C) {
			return nil, fmt.Errorf("%w: %v", ErrNoOutlinePrint, err)
		}
		return nil, fmt.Errorf("printing the report: %w", err)
	}
	if printed.Value.Error != "" {
		if refusedCommand(0, printed.Value.Error) {
			return nil, fmt.Errorf("%w: %s: %s", ErrNoOutlinePrint, printed.Value.Error, printed.Value.Message)
		}
		return nil, fmt.Errorf("printing the report: %s: %s", printed.Value.Error, printed.Value.Message)
	}
	pdf, err := base64.StdEncoding.DecodeString(printed.Value.Data)
	if err != nil {
		return nil, fmt.Errorf("the printed report is not base64: %w", err)
	}
	if len(pdf) == 0 {
		return nil, fmt.Errorf("the browser printed the report as an empty PDF")
	}
	return pdf, nil
}

// refusedCommand is a driver's answer that it has no such command: W3C's
// "unknown command" or "unknown method", or a 404 carrying no error name.
func refusedCommand(code int, w3c string) bool {
	switch w3c {
	case "unknown command", "unknown method":
		return true
	case "":
		return code == 404
	}
	return false
}
