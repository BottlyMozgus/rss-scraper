package extract

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"rss-scraper/internal/config"
	"rss-scraper/internal/model"
)

// browserConfig returns a test config with a detected browser, skipping the
// test when none is installed.
func browserConfig(t *testing.T) *config.Config {
	t.Helper()
	path := config.DetectBrowser()
	if path == "" {
		t.Skip("no Chromium/Chrome on PATH; browser fetch tests skipped")
	}
	cfg := testConfig(0, 0)
	cfg.BrowserPath = path
	cfg.BrowserTimeout = 30 * time.Second
	cfg.BrowserWait = 300 * time.Millisecond
	cfg.BrowserMax = 2
	return cfg
}

const jsArticle = `<!DOCTYPE html>
<html><head><title>JS Article</title></head>
<body>
<nav>menu</nav>
<article id="story"><p>Loading...</p></article>
<script>
setTimeout(function () {
  var a = document.getElementById('story');
  var cookieOK = document.cookie.indexOf('consent=yes') >= 0 ? ' Consent cookie seen.' : '';
  a.innerHTML = '<h1>JS Article</h1>' +
    '<p>This paragraph was rendered by JavaScript after a delay.' + cookieOK + '</p>' +
    '<p>' + 'Readers only see this sentence once the script has run. '.repeat(15) + '</p>';
}, 200);
</script>
</body></html>`

func TestBrowserRendersJSContent(t *testing.T) {
	cfg := browserConfig(t)
	var gotCookie, gotUA, gotExtra atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/story" {
			http.NotFound(w, r)
			return
		}
		gotCookie.Store(r.Header.Get("Cookie"))
		gotUA.Store(r.Header.Get("User-Agent"))
		gotExtra.Store(r.Header.Get("X-Test"))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, jsArticle)
	}))
	defer srv.Close()

	f := NewFetcher(cfg)
	defer f.Close()
	rule := &model.SiteRule{
		Host:            hostOf(srv.URL),
		ContentSelector: "#story",
		FetchMode:       model.FetchModeBrowser,
		RequestHeaders:  []string{"Cookie: consent=yes", "X-Test: on"},
	}
	e := NewExtractor(f, mapRules{hostOf(srv.URL): rule})
	res, err := e.Extract(context.Background(), srv.URL+"/story")
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if !strings.Contains(res.ContentHTML, "rendered by JavaScript") {
		t.Errorf("content lacks JS-rendered text: %q", res.ContentHTML)
	}
	if !strings.Contains(res.ContentHTML, "Consent cookie seen.") {
		t.Errorf("cookie not visible to the page: %q", res.ContentHTML)
	}
	assertClean(t, res.ContentHTML)
	if c, _ := gotCookie.Load().(string); !strings.Contains(c, "consent=yes") {
		t.Errorf("Cookie header = %q", c)
	}
	if x, _ := gotExtra.Load().(string); x != "on" {
		t.Errorf("X-Test = %q", x)
	}
	if ua, _ := gotUA.Load().(string); strings.Contains(ua, "Headless") || !strings.Contains(ua, "Chrome") {
		t.Errorf("User-Agent = %q, want desktop Chrome", ua)
	}

	// The same page over plain HTTP has no article text.
	plain, err := NewExtractor(NewFetcher(testConfig(0, 0)), mapRules{hostOf(srv.URL): {Host: rule.Host, ContentSelector: "#story"}}).
		Extract(context.Background(), srv.URL+"/story")
	if err == nil && strings.Contains(plain.ContentHTML, "rendered by JavaScript") {
		t.Errorf("plain HTTP fetch unexpectedly saw JS content")
	}

	// A second fetch reuses the running browser.
	if _, err := f.FetchWith(context.Background(), srv.URL+"/story", FetchOptions{Browser: true}); err != nil {
		t.Errorf("second fetch: %v", err)
	}
}

func TestBrowserStatusMapping(t *testing.T) {
	cfg := browserConfig(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/403":
			w.WriteHeader(http.StatusForbidden)
		case "/429":
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
		fmt.Fprint(w, "<html><body>nope</body></html>")
	}))
	defer srv.Close()
	f := NewFetcher(cfg)
	defer f.Close()
	opts := FetchOptions{Browser: true}
	if _, err := f.FetchWith(context.Background(), srv.URL+"/403", opts); !errors.Is(err, ErrForbidden) {
		t.Errorf("403 err = %v", err)
	}
	if _, err := f.FetchWith(context.Background(), srv.URL+"/429", opts); !errors.Is(err, ErrRateLimited) {
		t.Errorf("429 err = %v", err)
	}
	if _, err := f.FetchWith(context.Background(), srv.URL+"/404", opts); !errors.Is(err, ErrExtract) {
		t.Errorf("404 err = %v", err)
	}
}

func TestBrowserModeWithoutBrowserFails(t *testing.T) {
	cfg := testConfig(0, 0) // BrowserPath empty
	srv := servePage(t, articleHTML, "")
	f := NewFetcher(cfg)
	defer f.Close()
	_, err := f.FetchWith(context.Background(), srv.URL+"/story", FetchOptions{Browser: true})
	if !errors.Is(err, ErrExtract) || !strings.Contains(err.Error(), "FTRSS_BROWSER_PATH") {
		t.Errorf("err = %v, want ErrExtract naming FTRSS_BROWSER_PATH", err)
	}
}
