package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mmcdole/gofeed"

	"rss-scraper/internal/model"
)

func TestFeedTokenRendersStoredIconAndItemImage(t *testing.T) {
	s, st := testServer(t)
	ctx := context.Background()
	feed, extracted, _ := seedFeedWithItems(t, st)
	if err := st.SetFeedIcon(ctx, feed.ID, "https://src.example/icon-128.png"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetItemImageIfEmpty(ctx, extracted.ID, "https://img.example/lead.jpg"); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.Routes().ServeHTTP(rec, httptest.NewRequest("GET", "/feed/"+feed.Token+".xml", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	parsed, err := gofeed.NewParser().ParseString(rec.Body.String())
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Image == nil || parsed.Image.URL != "https://src.example/icon-128.png" || parsed.Image.Title != "Seed Feed" {
		t.Errorf("channel image = %+v", parsed.Image)
	}
	if !strings.Contains(rec.Body.String(), "<link>https://src.example/</link>") {
		t.Errorf("channel image link missing:\n%s", rec.Body.String())
	}
	it := parsed.Items[0]
	if len(it.Enclosures) != 1 || it.Enclosures[0].URL != "https://img.example/lead.jpg" {
		t.Errorf("enclosure = %+v, want stored image", it.Enclosures)
	}
	if !strings.Contains(rec.Body.String(), `<media:thumbnail url="https://img.example/lead.jpg">`) {
		t.Errorf("media:thumbnail missing")
	}
}

func TestInlineRefreshStoresIconAndImages(t *testing.T) {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>S</title><link>%[1]s/</link><description>d</description>
<item><title>With enclosure</title><link>%[1]s/a.html</link><guid>a</guid><description>sa</description>
<enclosure url="https://cdn.example/feed-a.jpg" type="image/jpeg"/></item>
<item><title>Without</title><link>%[1]s/b.html</link><guid>b</guid><description>sb</description></item>
</channel></rss>`, srv.URL)
	})
	page := `<html><head><title>T</title><meta property="og:image" content="/og.jpg"></head><body><article>
<p>Article body text that is long enough to be picked by readability as the main content block of the page.</p>
<p>Another paragraph with more words so the article candidate wins clearly over everything else.</p>
</article></body></html>`
	mux.HandleFunc("/a.html", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, page) })
	mux.HandleFunc("/b.html", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, page) })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><head><link rel="icon" href="/i32.png" sizes="32x32"><link rel="icon" href="/i128.png" sizes="128x128"></head></html>`)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	s, st := testServer(t)
	ctx := context.Background()
	f := &model.Feed{SourceURL: srv.URL + "/feed.xml", Title: "S"}
	if _, err := st.CreateFeed(ctx, f); err != nil {
		t.Fatal(err)
	}
	if err := s.inlineRefresh(ctx, f.ID); err != nil {
		t.Fatalf("inlineRefresh: %v", err)
	}
	got, _ := st.Feed(ctx, f.ID)
	if got.IconURL != srv.URL+"/i128.png" {
		t.Errorf("icon = %q, want largest declared", got.IconURL)
	}
	items, _ := st.ItemsForFeed(ctx, f.ID, 10)
	byGUID := map[string]model.Item{}
	for _, it := range items {
		byGUID[it.GUID] = it
	}
	if u := byGUID["a"].ImageURL; u != "https://cdn.example/feed-a.jpg" {
		t.Errorf("item a image = %q, want feed enclosure", u)
	}
	if u := byGUID["b"].ImageURL; u != srv.URL+"/og.jpg" {
		t.Errorf("item b image = %q, want og:image", u)
	}

	// Detail and list dots carry the http(s) URLs for the templates.
	req := httptest.NewRequest("GET", "/admin/feeds", nil)
	list := feedsListDot([]model.Feed{*got}, s.baseURL(req))
	if list.Feeds[0].IconURL != got.IconURL || list.Feeds[0].FeedURL != "http://example.com/feed/"+got.Token+".xml" {
		t.Errorf("feed row = %+v", list.Feeds[0])
	}
}

func TestHTTPURLOrEmpty(t *testing.T) {
	for in, want := range map[string]string{
		"https://a.example/i.png": "https://a.example/i.png",
		"javascript:alert(1)":     "",
		"data:image/png;base64,A": "",
		"/relative.png":           "",
		"":                        "",
	} {
		if got := httpURLOrEmpty(in); got != want {
			t.Errorf("httpURLOrEmpty(%q) = %q, want %q", in, got, want)
		}
	}
}
