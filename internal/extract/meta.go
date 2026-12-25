package extract

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// PageImage returns the lead image a page declares in its head: og:image
// (incl. og:image:url / og:image:secure_url), twitter:image, then
// link[rel=image_src]. Relative values resolve against pageURL (or the
// document's <base href>). Only absolute http(s) URLs are returned; ""
// when the page declares none.
func PageImage(body []byte, pageURL string) string {
	doc, err := newDoc(body, pageURL)
	if err != nil {
		return ""
	}
	base := doc.Url.String()
	var og, tw, link string
	walkNodes(doc.Nodes[0], func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		switch n.DataAtom {
		case atom.Meta:
			key := strings.ToLower(attrVal(n, "property"))
			if key == "" {
				key = strings.ToLower(attrVal(n, "name"))
			}
			val := attrVal(n, "content")
			switch key {
			case "og:image", "og:image:url", "og:image:secure_url":
				if og == "" {
					og = usableImageURL(base, val)
				}
			case "twitter:image", "twitter:image:src":
				if tw == "" {
					tw = usableImageURL(base, val)
				}
			}
		case atom.Link:
			if link == "" && relHas(attrVal(n, "rel"), "image_src") {
				link = usableImageURL(base, attrVal(n, "href"))
			}
		}
	})
	for _, u := range []string{og, tw, link} {
		if u != "" {
			return u
		}
	}
	return ""
}

// FirstContentImage returns the src of the first <img> in an (already
// cleaned) HTML fragment with an absolute http(s) URL, "" when none.
func FirstContentImage(fragment, pageURL string) string {
	frag, err := parseFragment(fragment)
	if err != nil {
		return ""
	}
	found := ""
	walkNodes(frag, func(n *html.Node) {
		if found != "" || n.Type != html.ElementNode || n.DataAtom != atom.Img {
			return
		}
		found = usableImageURL(pageURL, attrVal(n, "src"))
	})
	return found
}

// DiscoverIcon returns the best site icon a page (normally the site's
// homepage) declares: among <link rel="icon">, "shortcut icon", and
// "apple-touch-icon" entries, the one with the largest declared sizes
// ("any" counts as largest; png, ico, and svg are preferred over other
// types). When the page declares none, it falls back to /favicon.ico on the
// page's scheme and host. Only absolute http(s) URLs are returned; "" when
// pageURL itself is not one.
func DiscoverIcon(body []byte, pageURL string) string {
	fallback := ""
	if u, err := url.Parse(pageURL); err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") {
		fallback = u.Scheme + "://" + u.Host + "/favicon.ico"
	}
	doc, err := newDoc(body, pageURL)
	if err != nil {
		return fallback
	}
	base := doc.Url.String()

	type cand struct {
		url     string
		size    int
		goodFmt bool
	}
	var best *cand
	walkNodes(doc.Nodes[0], func(n *html.Node) {
		if n.Type != html.ElementNode || n.DataAtom != atom.Link {
			return
		}
		rel := attrVal(n, "rel")
		if !relHas(rel, "icon") && !relHas(rel, "apple-touch-icon") && !relHas(rel, "apple-touch-icon-precomposed") {
			return
		}
		u := usableImageURL(base, attrVal(n, "href"))
		if u == "" {
			return
		}
		// Undeclared sizes rank lowest: they are often the legacy 16px
		// favicon or the 57px iPhone touch icon.
		size := iconSize(attrVal(n, "sizes"))
		c := &cand{url: u, size: size, goodFmt: iconFormatOK(u, attrVal(n, "type"))}
		switch {
		case best == nil:
			best = c
		case c.goodFmt != best.goodFmt:
			if c.goodFmt {
				best = c
			}
		case c.size > best.size:
			best = c
		}
	})
	if best != nil {
		return best.url
	}
	return fallback
}

// relHas reports whether a space-separated rel value contains token
// (case-insensitive).
func relHas(rel, token string) bool {
	for _, f := range strings.Fields(rel) {
		if strings.EqualFold(f, token) {
			return true
		}
	}
	return false
}

// iconSize returns the largest edge declared in a sizes attribute ("16x16
// 32x32", "any"); 0 when undeclared or unparseable. "any" (scalable icons)
// ranks above every fixed size.
func iconSize(sizes string) int {
	max := 0
	for _, f := range strings.Fields(strings.ToLower(sizes)) {
		if f == "any" {
			return 1 << 20
		}
		w, h, ok := strings.Cut(f, "x")
		if !ok {
			continue
		}
		wi, err1 := strconv.Atoi(w)
		hi, err2 := strconv.Atoi(h)
		if err1 != nil || err2 != nil {
			continue
		}
		if hi > wi {
			wi = hi
		}
		if wi > max {
			max = wi
		}
	}
	return max
}

// iconFormatOK reports whether an icon is png, ico, or svg by declared type
// or URL extension. Unknown formats still qualify, just at lower rank.
func iconFormatOK(u, declared string) bool {
	switch strings.ToLower(strings.TrimSpace(declared)) {
	case "image/png", "image/x-icon", "image/vnd.microsoft.icon", "image/svg+xml", "image/ico":
		return true
	}
	p := u
	if pu, err := url.Parse(u); err == nil {
		p = pu.Path
	}
	p = strings.ToLower(p)
	return strings.HasSuffix(p, ".png") || strings.HasSuffix(p, ".ico") || strings.HasSuffix(p, ".svg")
}

// SiteHome returns the URL to discover a feed's site icon from: the feed's
// declared site link when it is absolute http(s), else the scheme and host
// of the feed's own URL. "" when neither is usable.
func SiteHome(feedLink, sourceURL string) string {
	if isHTTPURL(strings.TrimSpace(feedLink)) {
		return strings.TrimSpace(feedLink)
	}
	u, err := url.Parse(sourceURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/"
}

// FeedIcon decides a saved feed's icon after a successful source parse:
// the source feed's channel image (channelImage) whenever it is http(s);
// otherwise, only while current is empty, an icon discovered on the site's
// homepage (SiteHome of feedLink/sourceURL) fetched through f, which shares
// the per-host rate limit with article fetches. A homepage fetch failure
// still yields /favicon.ico on that host. Returns current when nothing
// better is found, so callers store only when the result differs.
func FeedIcon(ctx context.Context, f *Fetcher, current, channelImage, feedLink, sourceURL string) string {
	if u := strings.TrimSpace(channelImage); isHTTPURL(u) {
		return u
	}
	if current != "" || f == nil {
		return current
	}
	home := SiteHome(feedLink, sourceURL)
	if home == "" {
		return current
	}
	body, err := f.Fetch(ctx, home)
	if err != nil {
		if ctx.Err() != nil {
			return current
		}
		body = nil // e.g. a bot-blocked homepage: fall back to /favicon.ico
	}
	return DiscoverIcon(body, home)
}
