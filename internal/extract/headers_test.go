package extract

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rss-scraper/internal/model"
)

func TestParseHeaderLine(t *testing.T) {
	cases := []struct {
		line, name, value string
		ok                bool
	}{
		{"Cookie: DSGVO_ZUSAGE_V1=true", "Cookie", "DSGVO_ZUSAGE_V1=true", true},
		{"user-agent:Mozilla/5.0", "User-Agent", "Mozilla/5.0", true},
		{"X-Empty:", "X-Empty", "", true},
		{"no colon here", "", "", false},
		{": value", "", "", false},
		{"Bad Name: v", "", "", false},
		{"Host: evil.example", "", "", false},
		{"host:x", "", "", false},
	}
	for _, c := range cases {
		name, value, err := ParseHeaderLine(c.line)
		if (err == nil) != c.ok {
			t.Errorf("ParseHeaderLine(%q) err = %v, want ok=%v", c.line, err, c.ok)
			continue
		}
		if c.ok && (name != c.name || value != c.value) {
			t.Errorf("ParseHeaderLine(%q) = %q, %q", c.line, name, value)
		}
	}
}

func TestExtractSendsRuleHeaders(t *testing.T) {
	var gotCookie, gotUA, gotExtra string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		gotUA = r.Header.Get("User-Agent")
		gotExtra = r.Header.Get("X-Test")
		w.Header().Set("Content-Type", "text/html")
		if gotCookie != "consent=yes" {
			fmt.Fprint(w, `<html><body><article><p>Teaser only.</p></article></body></html>`)
			return
		}
		fmt.Fprint(w, `<html><head><title>Full</title></head><body><article><p>`+
			strings.Repeat("The full article text is here behind consent. ", 20)+`</p></article></body></html>`)
	}))
	defer srv.Close()

	rule := &model.SiteRule{
		Host:           hostOf(srv.URL),
		RequestHeaders: []string{"Cookie: consent=yes", "User-Agent: custom-ua/2", "X-Test: 1", "X-Test: 2", "broken line"},
	}
	e := NewExtractor(NewFetcher(testConfig(0, 0)), mapRules{hostOf(srv.URL): rule})
	res, err := e.Extract(context.Background(), srv.URL+"/story")
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if gotCookie != "consent=yes" || gotUA != "custom-ua/2" || gotExtra != "1" {
		t.Errorf("headers sent: cookie=%q ua=%q x-test=%q", gotCookie, gotUA, gotExtra)
	}
	if !strings.Contains(res.ContentHTML, "behind consent") {
		t.Errorf("content = %q, want full article", res.ContentHTML)
	}
}
