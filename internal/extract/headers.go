package extract

import (
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/net/http/httpguts"
)

// FetchOptions adjusts one fetch. The zero value is a plain fetch.
type FetchOptions struct {
	// Headers are set on the request after the defaults, so they override
	// User-Agent and Accept.
	Headers http.Header
	// Browser renders the page in headless Chromium instead of a plain
	// HTTP GET. Fails with ErrExtract when no browser is configured.
	Browser bool
}

// ParseHeaderLine splits one "Name: value" rule line. It rejects lines
// without a colon, invalid header names, values with control characters,
// and the Host header (rules must not redirect requests to other vhosts).
func ParseHeaderLine(line string) (name, value string, err error) {
	name, value, ok := strings.Cut(line, ":")
	if !ok {
		return "", "", fmt.Errorf("header %q: expected \"Name: value\"", line)
	}
	name = strings.TrimSpace(name)
	value = strings.TrimSpace(value)
	if name == "" || !httpguts.ValidHeaderFieldName(name) {
		return "", "", fmt.Errorf("header %q: invalid header name", line)
	}
	if strings.EqualFold(name, "Host") {
		return "", "", fmt.Errorf("header %q: the Host header cannot be set", line)
	}
	if !httpguts.ValidHeaderFieldValue(value) {
		return "", "", fmt.Errorf("header %q: invalid header value", line)
	}
	return http.CanonicalHeaderKey(name), value, nil
}

// HeadersFromLines builds an http.Header from rule header lines. Invalid
// lines are skipped (they are validated on save); the first line for a
// name wins, matching rule composition.
func HeadersFromLines(lines []string) http.Header {
	if len(lines) == 0 {
		return nil
	}
	h := http.Header{}
	for _, line := range lines {
		name, value, err := ParseHeaderLine(line)
		if err != nil {
			continue
		}
		if _, dup := h[name]; dup {
			continue
		}
		h.Set(name, value)
	}
	if len(h) == 0 {
		return nil
	}
	return h
}
