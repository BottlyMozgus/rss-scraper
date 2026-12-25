package extract

import (
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// lazySrcAttrs are the attributes lazy-loading scripts read the real image
// URL from, in preference order.
var lazySrcAttrs = []string{"data-src", "data-lazy-src", "data-original"}

// bestImageSrc returns the absolute http(s) URL an <img> element displays,
// resolved against base, or "" when it has none. Candidates in order:
//
//  1. a real src (not empty, not data:)
//  2. data-src, data-lazy-src, data-original (lazy loaders)
//  3. the largest candidate of srcset, then data-srcset
//  4. the largest candidate of the parent <picture>'s <source> srcsets
//
// A candidate that resolves to base itself (an empty or "#" reference) is
// rejected, so the result is never the page URL.
func bestImageSrc(n *html.Node, base string) string {
	if u := usableImageURL(base, attrVal(n, "src")); u != "" {
		return u
	}
	for _, k := range lazySrcAttrs {
		if u := usableImageURL(base, attrVal(n, k)); u != "" {
			return u
		}
	}
	for _, k := range []string{"srcset", "data-srcset"} {
		if u := usableImageURL(base, largestSrcsetURL(attrVal(n, k))); u != "" {
			return u
		}
	}
	if p := n.Parent; p != nil && p.Type == html.ElementNode && p.DataAtom == atom.Picture {
		for c := p.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || c.DataAtom != atom.Source {
				continue
			}
			for _, k := range []string{"srcset", "data-srcset"} {
				if u := usableImageURL(base, largestSrcsetURL(attrVal(c, k))); u != "" {
					return u
				}
			}
		}
	}
	return ""
}

// usableImageURL resolves ref against base and returns it when it is an
// absolute http(s) URL other than base itself; "" otherwise. data: and
// empty references never qualify.
func usableImageURL(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || ref == "#" || strings.HasPrefix(strings.ToLower(ref), "data:") {
		return ""
	}
	abs := resolveURL(base, ref)
	if !isHTTPURL(abs) || sameDocument(abs, base) {
		return ""
	}
	return abs
}

// sameDocument reports whether a and b point at the same document, ignoring
// fragments.
func sameDocument(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil {
		return a == b
	}
	ua.Fragment, ub.Fragment = "", ""
	return ua.String() == ub.String()
}

// isHTTPURL reports whether u is an absolute http(s) URL with a host.
func isHTTPURL(u string) bool {
	pu, err := url.Parse(u)
	return err == nil && pu.Host != "" && (pu.Scheme == "http" || pu.Scheme == "https")
}

// srcsetCandidate is one entry of a srcset list.
type srcsetCandidate struct {
	url   string
	value float64 // width (w) or density (x) descriptor; 0 when absent
}

// parseSrcset splits a srcset attribute into candidates following the HTML
// parsing rules: the URL runs to the next whitespace (so URLs containing
// commas, such as "w=640,q=70", survive), and descriptors run to the next
// comma.
func parseSrcset(s string) []srcsetCandidate {
	var out []srcsetCandidate
	i := 0
	for i < len(s) {
		// Skip separators.
		for i < len(s) && (isSpace(s[i]) || s[i] == ',') {
			i++
		}
		if i >= len(s) {
			break
		}
		start := i
		for i < len(s) && !isSpace(s[i]) {
			i++
		}
		u := s[start:i]
		desc := ""
		if strings.HasSuffix(u, ",") {
			// "a.jpg, b.jpg": the comma ends the candidate, no descriptors.
			u = strings.TrimRight(u, ",")
		} else {
			dStart := i
			depth := 0
			for i < len(s) {
				c := s[i]
				if c == '(' {
					depth++
				} else if c == ')' && depth > 0 {
					depth--
				} else if c == ',' && depth == 0 {
					break
				}
				i++
			}
			desc = strings.TrimSpace(s[dStart:i])
		}
		if u == "" {
			continue
		}
		out = append(out, srcsetCandidate{url: u, value: descriptorValue(desc)})
	}
	return out
}

// descriptorValue reads the numeric part of a "800w" or "2x" descriptor.
func descriptorValue(desc string) float64 {
	for _, f := range strings.Fields(desc) {
		if len(f) < 2 {
			continue
		}
		switch f[len(f)-1] {
		case 'w', 'x', 'W', 'X':
			if v, err := strconv.ParseFloat(f[:len(f)-1], 64); err == nil && v > 0 {
				return v
			}
		}
	}
	return 0
}

// largestSrcsetURL returns the srcset candidate with the largest width or
// density descriptor, the first candidate when none has one, "" when empty.
func largestSrcsetURL(s string) string {
	cands := parseSrcset(s)
	if len(cands) == 0 {
		return ""
	}
	best := cands[0]
	for _, c := range cands[1:] {
		if c.value > best.value {
			best = c
		}
	}
	return best.url
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// normalizeImagesIn rewrites every <img> under root to carry its best
// resolved src (see bestImageSrc) and removes images that have none, so
// lazy-loaded and srcset-only images survive Clean (which keeps src only)
// and no image falls back to the page URL.
func normalizeImagesIn(root *html.Node, base string) {
	var imgs []*html.Node
	walkNodes(root, func(n *html.Node) {
		if n.Type == html.ElementNode && n.DataAtom == atom.Img {
			imgs = append(imgs, n)
		}
	})
	for _, n := range imgs {
		src := bestImageSrc(n, base)
		if src == "" {
			if n.Parent != nil {
				n.Parent.RemoveChild(n)
			}
			continue
		}
		setAttr(n, "src", src)
	}
}

// normalizeImages is normalizeImagesIn over an HTML fragment string.
func normalizeImages(fragment, base string) string {
	frag, err := parseFragment(fragment)
	if err != nil {
		return fragment
	}
	normalizeImagesIn(frag, base)
	return renderChildren(frag)
}

// setAttr sets (or adds) attribute key on n.
func setAttr(n *html.Node, key, val string) {
	for i := range n.Attr {
		if n.Attr[i].Key == key && n.Attr[i].Namespace == "" {
			n.Attr[i].Val = val
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: key, Val: val})
}

// renderChildren serializes the children of n.
func renderChildren(n *html.Node) string {
	var sb strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&sb, c)
	}
	return sb.String()
}
