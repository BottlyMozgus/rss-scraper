package extract

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"rss-scraper/internal/config"
)

// fallbackUserAgent is used when the browser's own user agent cannot be
// read. A plain desktop Chrome string; the real one replaces it at start.
const fallbackUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// defaultAcceptLanguage is sent unless a rule sets Accept-Language.
const defaultAcceptLanguage = "en-US,en;q=0.9"

// stealthScript runs before any page script. It only hides the most common
// automation marker; it does not try to defeat serious bot detection.
const stealthScript = `Object.defineProperty(Navigator.prototype, 'webdriver', {get: () => undefined});`

// scrollScript scrolls down in viewport steps so lazy-loaded content and
// images get requested, then returns to the top.
const scrollScript = `(async () => {
  for (let i = 0; i < 8; i++) {
    window.scrollBy(0, window.innerHeight);
    await new Promise(r => setTimeout(r, 150));
    if (window.innerHeight + window.scrollY >= document.body.scrollHeight) break;
  }
  window.scrollTo(0, 0);
  return true;
})()`

// errNoBrowser is wrapped into ErrExtract when a rule asks for browser
// fetching but no Chromium binary is configured.
var errNoBrowser = errors.New("browser fetch mode requires Chromium; set FTRSS_BROWSER_PATH")

// Browser renders pages in a shared headless Chromium. The process starts
// lazily on the first fetch and restarts when it has died. Each fetch runs
// in its own tab inside a fresh browser context, so cookies never leak
// between fetches. Safe for concurrent use.
type Browser struct {
	path    string
	timeout time.Duration
	wait    time.Duration
	sem     chan struct{}

	mu          sync.Mutex
	closed      bool
	allocCancel context.CancelFunc
	browserCtx  context.Context
	browserStop context.CancelFunc
	userAgent   string
}

// NewBrowser builds a Browser from configuration. It starts nothing;
// Available reports false when no binary is configured.
func NewBrowser(cfg *config.Config) *Browser {
	max := cfg.BrowserMax
	if max <= 0 {
		max = 1
	}
	timeout := cfg.BrowserTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	wait := cfg.BrowserWait
	if wait < 0 {
		wait = 0
	}
	return &Browser{
		path:    cfg.BrowserPath,
		timeout: timeout,
		wait:    wait,
		sem:     make(chan struct{}, max),
	}
}

// Available reports whether a browser binary is configured.
func (b *Browser) Available() bool { return b != nil && b.path != "" }

// Close stops the browser process if it runs. Later fetches fail.
func (b *Browser) Close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	b.stopLocked()
}

// stopLocked tears down the running browser. Caller holds b.mu.
func (b *Browser) stopLocked() {
	if b.browserStop != nil {
		b.browserStop() // kills the process and waits for it to exit
	}
	if b.allocCancel != nil {
		b.allocCancel()
	}
	b.browserCtx, b.browserStop, b.allocCancel = nil, nil, nil
}

// ensure returns the context of a running browser, starting (or
// restarting after a crash) as needed.
func (b *Browser) ensure() (context.Context, string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, "", fmt.Errorf("%w: browser is shut down", ErrExtract)
	}
	if b.browserCtx != nil && b.browserCtx.Err() == nil {
		return b.browserCtx, b.userAgent, nil
	}
	b.stopLocked() // clean up a dead instance

	opts := []chromedp.ExecAllocatorOption{
		chromedp.ExecPath(b.path),
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.Headless,
		chromedp.NoSandbox,
		chromedp.DisableGPU,
		chromedp.WindowSize(1366, 900),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("disable-background-networking", true),
		chromedp.Flag("disable-breakpad", true),
		chromedp.Flag("disable-extensions", true),
		chromedp.Flag("disable-sync", true),
		chromedp.Flag("disable-features", "Translate"),
		chromedp.Flag("metrics-recording-only", true),
		chromedp.Flag("mute-audio", true),
		chromedp.Flag("hide-scrollbars", true),
		chromedp.Flag("password-store", "basic"),
		chromedp.Flag("lang", "en-US"),
	}
	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), opts...)
	browserCtx, browserStop := chromedp.NewContext(allocCtx)
	// The first Run starts the process and binds its life to browserCtx,
	// which has no deadline (chromedp's StartTimeout bounds the start).
	ua, err := chromedp.Run(browserCtx, chromedp.Evaluate[string](`navigator.userAgent`))
	if err != nil {
		browserStop()
		allocCancel()
		return nil, "", fmt.Errorf("%w: start browser %s: %v", ErrExtract, b.path, err)
	}
	ua = strings.Replace(ua, "HeadlessChrome", "Chrome", 1)
	if ua == "" {
		ua = fallbackUserAgent
	}
	b.allocCancel, b.browserCtx, b.browserStop, b.userAgent = allocCancel, browserCtx, browserStop, ua
	return browserCtx, ua, nil
}

// fetch renders rawURL and returns document.documentElement.outerHTML.
// headers come from the rule: Cookie lines become cookies for the page
// URL, User-Agent and Accept-Language go through the emulation override,
// anything else is sent as an extra HTTP header.
func (b *Browser) fetch(ctx context.Context, rawURL string, headers http.Header) ([]byte, error) {
	if !b.Available() {
		return nil, fmt.Errorf("%w: %v", ErrExtract, errNoBrowser)
	}
	select {
	case b.sem <- struct{}{}:
		defer func() { <-b.sem }()
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %s: %v", ErrExtract, rawURL, ctx.Err())
	}

	browserCtx, defaultUA, err := b.ensure()
	if err != nil {
		return nil, err
	}

	tabCtx, tabCancel := chromedp.NewContext(browserCtx, chromedp.WithNewBrowserContext())
	defer tabCancel()
	tctx, cancel := context.WithTimeout(tabCtx, b.timeout)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel) // caller cancellation ends the tab
	defer stop()

	body, status, err := b.render(tctx, rawURL, headers, defaultUA)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%w: %s: %v", ErrExtract, rawURL, ctx.Err())
		}
		return nil, fmt.Errorf("%w: browser fetch %s: %v", ErrExtract, rawURL, err)
	}
	switch {
	case status == 0 || (status >= 200 && status < 300):
	case status == http.StatusTooManyRequests:
		return nil, fmt.Errorf("%w: %s", ErrRateLimited, rawURL)
	case status == http.StatusForbidden:
		return nil, fmt.Errorf("%w: %s", ErrForbidden, rawURL)
	default:
		return nil, fmt.Errorf("%w: %s: HTTP %d", ErrExtract, rawURL, status)
	}
	if len(body) > maxResponseSize {
		return nil, fmt.Errorf("%w: %s: response larger than %d bytes", ErrExtract, rawURL, maxResponseSize)
	}
	return body, nil
}

// render runs the tab steps. status is the HTTP status of the final main
// document response, 0 when none was seen.
func (b *Browser) render(ctx context.Context, rawURL string, headers http.Header, defaultUA string) ([]byte, int, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, 0, err
	}

	ua := defaultUA
	lang := defaultAcceptLanguage
	extra := network.Headers{}
	var cookies []*network.CookieParam
	for name, vals := range headers {
		v := strings.Join(vals, ", ")
		switch http.CanonicalHeaderKey(name) {
		case "User-Agent":
			ua = v
		case "Accept-Language":
			lang = v
		case "Cookie":
			for _, val := range vals {
				cookies = append(cookies, parseCookiePairs(val, u)...)
			}
		default:
			extra[name] = v
		}
	}

	// Track the main frame's document response; after redirects the last
	// one received is the page that rendered.
	var (
		statusMu sync.Mutex
		status   int
		mainID   cdp.FrameID
	)
	setup := chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		tree, err := cdp.Call(ctx, t, page.GetFrameTree, cdp.Empty{})
		if err != nil {
			return err
		}
		statusMu.Lock()
		mainID = tree.FrameTree.Frame.ID
		statusMu.Unlock()
		if _, err := cdp.Call(ctx, t, emulation.SetUserAgentOverride, emulation.SetUserAgentOverrideParams{
			UserAgent: ua, AcceptLanguage: lang,
		}); err != nil {
			return err
		}
		if _, err := cdp.Call(ctx, t, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{
			Source: stealthScript,
		}); err != nil {
			return err
		}
		if len(cookies) > 0 {
			if _, err := cdp.Call(ctx, t, network.SetCookies, network.SetCookiesParams{Cookies: cookies}); err != nil {
				return fmt.Errorf("set cookies: %w", err)
			}
		}
		if len(extra) > 0 {
			if _, err := cdp.Call(ctx, t, network.SetExtraHTTPHeaders, network.SetExtraHTTPHeadersParams{Headers: extra}); err != nil {
				return fmt.Errorf("set headers: %w", err)
			}
		}
		return nil
	})
	if err := chromedp.Do(ctx, setup); err != nil {
		return nil, 0, err
	}
	if err := chromedp.Listen(ctx, func(ev any) {
		e, ok := ev.(*network.EventResponseReceived)
		if !ok || e.Type != network.ResourceTypeDocument || e.Response == nil {
			return
		}
		statusMu.Lock()
		if e.FrameID == mainID {
			status = int(e.Response.Status)
		}
		statusMu.Unlock()
	}); err != nil {
		return nil, 0, err
	}

	// Navigate and wait for the load event. Pages whose load never fires
	// (a hanging third-party resource) get two thirds of the budget; the
	// DOM rendered by then is still used.
	deadline, _ := ctx.Deadline()
	navCtx, navCancel := context.WithTimeout(ctx, time.Until(deadline)*2/3)
	navErr := chromedp.Do(navCtx, chromedp.Navigate(rawURL))
	navCancel()
	if navErr != nil {
		if ctx.Err() != nil || !errors.Is(navErr, context.DeadlineExceeded) {
			return nil, 0, navErr
		}
	}

	if err := chromedp.Do(ctx, chromedp.Sleep(b.wait)); err != nil {
		return nil, 0, err
	}
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](scrollScript, chromedp.EvalAwaitPromise)); err != nil {
		// A page without a body (or a script error) cannot scroll; the
		// HTML is still worth reading.
		_ = err
	}
	html, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.documentElement.outerHTML`))
	if err != nil {
		return nil, 0, err
	}
	statusMu.Lock()
	st := status
	statusMu.Unlock()
	return []byte("<!DOCTYPE html>\n" + html), st, nil
}

// parseCookiePairs turns a Cookie header value ("a=1; b=2") into cookies
// scoped to the page's host.
func parseCookiePairs(header string, u *url.URL) []*network.CookieParam {
	var out []*network.CookieParam
	for _, pair := range strings.Split(header, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(pair), "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		out = append(out, &network.CookieParam{
			Name:   name,
			Value:  strings.TrimSpace(value),
			URL:    u.Scheme + "://" + u.Host + "/",
			Path:   "/",
			Secure: u.Scheme == "https",
		})
	}
	return out
}
