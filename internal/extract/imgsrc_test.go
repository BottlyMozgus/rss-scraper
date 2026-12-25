package extract

import (
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// orfPage is a trimmed copy of a wien.orf.at story: a <picture> opener whose
// <img> has srcset only, followed by lazy-loaded figures whose src is a data:
// SVG placeholder with the real URL in data-src / data-srcset.
const orfPage = `<!DOCTYPE html>
<html lang="de"><head><title>Stefan Ruzowitzky wird 65 Jahre - wien.ORF.at</title>
<meta property="og:image" content="https://ibs.orf.at/wie?image=https%3A%2F%2Foekastatic.orf.at%2Fmims%2Fmaster.jpg" />
<link rel="icon" type="image/png" href="https://oekastatic.orf.at/favicons/favicon-16x16.png" sizes="16x16">
</head><body>
<header><nav><a href="/">wien.ORF.at</a> <img src="https://oekastatic.orf.at/images/icon.wie.svg" alt="wien.ORF.at"></nav></header>
<main class="content contentpage" id="content">
<div id="ss-storyWrapper" class="story-wrapper">
  <figure class="image opener">
  <picture>
     <source media="(min-width: 601px)" width="3957" height="1583"
        srcset="https://oekastatic.orf.at/mims/2021/18/30/crops/w=640,q=70,r=2/3292655_opener_324330_filmpreis1.jpg?s=15 2x, https://oekastatic.orf.at/mims/2021/18/30/crops/w=640,q=60,r=3/3292655_opener_324330_filmpreis1.jpg?s=7a 3x" />
     <source media="(max-width: 600px)" width="640" height="360"
        srcset="https://oekastatic.orf.at/mims/2021/18/30/crops/w=800,h=450,q=70/925176_master_324330_filmpreis1.jpg?s=35 800w, https://oekastatic.orf.at/mims/2021/18/30/crops/w=1280,h=720,q=60/925176_master_324330_filmpreis1.jpg?s=cf 1280w" />
     <img srcset="https://oekastatic.orf.at/mims/2021/18/30/crops/w=875,q=90/3292655_opener_324330_filmpreis1.jpg?s=b2f9" alt="Stefan Ruzowitzky " width="3957" height="1583" />
  </picture>
  <footer class="credit"><span class="copyright">APA/AOEF</span></footer>
  </figure>
  <div id="ss-shunter" class="shunter"><div class="story-lead">
     <h1 class="story-lead-headline">Stefan Ruzowitzky wird 65 Jahre</h1>
     <p class="story-lead-text"><strong>Stefan Ruzowitzky feiert heute seinen 65. Geburtstag. Bekannt wurde der österreichische Filmemacher mit dem Bauerndrama „Die Siebtelbauern“. Für „Die Fälscher“ erhielt er 2008 den ersten Auslands-Oscar für Österreich.</strong></p>
  </div></div>
  <div id="ss-storyContent" class="story-content"><div class="story-story">
     <p>Ruzowitzky wurde 1961 in Wien geboren. Aufgewachsen ist er aber in Düsseldorf und Linz. Schon früh feilte er an seiner künstlerischen Karriere. In der Volksschule soll er bereits mit viel Hingabe „Max und Moritz“ gespielt haben.</p><p>Des Weiteren drehte er Musikvideos für N’Sync, die Scorpions, Stefan Raab oder die Prinzen. Bereits sein erstes verfilmtes Drehbuch „Tempo“ bekam den Max-Ophüls-Preis in Saarbrücken. Zahlreiche Auszeichnungen bekam auch sein Film „Die Siebtelbauern“.</p>
     <figure class="image bigpicture landscape">
       <img class="lazy-loading"
          src="data:image/svg+xml;charset=utf-8,%3Csvg%20xmlns%3D'http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg'%20viewBox%3D'0%200%202358%201572'%2F%3E"
          data-src="https://oekastatic.orf.at/mims/2021/52/20/crops/w=1280,q=90/1187018_bigpicture_422920_meldungsliste18.jpg?s=b09b"
          data-srcset="https://oekastatic.orf.at/mims/2021/52/20/crops/w=1280,q=70,r=1/1187018_bigpicture.jpg?s=8b 1x, https://oekastatic.orf.at/mims/2021/52/20/crops/w=1280,q=60,r=1.5/1187018_bigpicture.jpg?s=aa 1.5x"
          alt="Ankunft von Oscar-Preistraeger Stefan Ruzowitzky" />
       <figcaption class="caption">Ruzowitzky gewann den ersten Oscar für einen österreichischen Beitrag</figcaption>
     </figure>
     <h2>Gewann als erster Österreicher einen Auslandsoscar</h2><p>Mit „Die Männer ihrer Majestät“ folgte ein Flop. 2003 machte er das mit „Anatomie 2“ vergessen. Den Höhepunkt seiner Karriere erreicht er 2008. In diesem Jahr gewann er mit „Die Fälscher“ den Auslandsoscar.</p><p>Einen weiteren Erfolg konnte er mit dem Kinderfilm „Hexe Lilli – Der Drache und das magische Buch“ erzielen. Darauf folgte mit dem Thriller „Cold Blood“ mit Eric Bana und Olivia Wilde ein Misserfolg.</p>
     <figure class="image bigpicture landscape">
       <img class="lazy-loading"
          src="data:image/svg+xml;charset=utf-8,%3Csvg%2F%3E"
          data-src="https://oekastatic.orf.at/mims/2026/52/39/crops/w=1280,q=90/3292661_bigpicture_1278839_abd.jpg?s=5a68"
          alt="Regisseur Stefan Ruzowitzky" />
     </figure>
  </div></div>
</div>
</main>
<footer><img src="https://oekastatic.orf.at/images/orf-brick.svg" alt="ORF-Logo"></footer>
</body></html>`

const orfURL = "https://wien.orf.at/stories/3384306/"

var imgSrcRE = regexp.MustCompile(`<img[^>]*\ssrc="([^"]*)"`)

func imgSrcs(s string) []string {
	var out []string
	for _, m := range imgSrcRE.FindAllStringSubmatch(s, -1) {
		out = append(out, html.UnescapeString(m[1]))
	}
	return out
}

func TestExtractORFPictureAndLazyImages(t *testing.T) {
	e := NewExtractor(nil, nil)
	res, err := e.ExtractBody([]byte(orfPage), orfURL, nil)
	if err != nil {
		t.Fatalf("ExtractBody: %v", err)
	}
	srcs := imgSrcs(res.ContentHTML)
	want := []string{
		"https://oekastatic.orf.at/mims/2021/18/30/crops/w=875,q=90/3292655_opener_324330_filmpreis1.jpg?s=b2f9",
		"https://oekastatic.orf.at/mims/2021/52/20/crops/w=1280,q=90/1187018_bigpicture_422920_meldungsliste18.jpg?s=b09b",
		"https://oekastatic.orf.at/mims/2026/52/39/crops/w=1280,q=90/3292661_bigpicture_1278839_abd.jpg?s=5a68",
	}
	for _, w := range want {
		found := false
		for _, s := range srcs {
			if s == w {
				found = true
			}
		}
		if !found {
			t.Errorf("content lacks image %q; srcs = %q\n%s", w, srcs, res.ContentHTML)
		}
	}
	for _, s := range srcs {
		if s == orfURL || s == "" || strings.HasPrefix(s, "data:") {
			t.Errorf("bad image src %q in content", s)
		}
	}
	if !strings.HasPrefix(res.ImageURL, "https://ibs.orf.at/") {
		t.Errorf("ImageURL = %q, want og:image", res.ImageURL)
	}
}

func firstImg(t *testing.T, markup string) *html.Node {
	t.Helper()
	root, err := parseFragment(markup)
	if err != nil {
		t.Fatal(err)
	}
	var img *html.Node
	walkNodes(root, func(n *html.Node) {
		if img == nil && n.Type == html.ElementNode && n.DataAtom == atom.Img {
			img = n
		}
	})
	if img == nil {
		t.Fatalf("no img in %q", markup)
	}
	return img
}

func TestBestImageSrc(t *testing.T) {
	const base = "https://news.example/a/story/"
	cases := []struct{ name, markup, want string }{
		{"plain src", `<img src="/i/a.jpg">`, "https://news.example/i/a.jpg"},
		{"data src uses data-src", `<img src="data:image/gif;base64,AA" data-src="/i/lazy.jpg">`, "https://news.example/i/lazy.jpg"},
		{"lazy-src", `<img data-lazy-src="https://cdn.example/l.png">`, "https://cdn.example/l.png"},
		{"original", `<img data-original="o.png">`, "https://news.example/a/story/o.png"},
		{"srcset w largest", `<img srcset="s.jpg 320w, l.jpg 1280w, m.jpg 640w">`, "https://news.example/a/story/l.jpg"},
		{"srcset x largest", `<img srcset="a.jpg 1x, b.jpg 2x">`, "https://news.example/a/story/b.jpg"},
		{"srcset comma urls", `<img srcset="https://c.example/w=640,q=70/a.jpg 1x, https://c.example/w=640,q=60/b.jpg 1.5x">`, "https://c.example/w=640,q=60/b.jpg"},
		{"srcset no descriptor", `<img srcset="https://c.example/only.jpg">`, "https://c.example/only.jpg"},
		{"data-srcset", `<img src="" data-srcset="x.jpg 1x, y.jpg 3x">`, "https://news.example/a/story/y.jpg"},
		{"picture source", `<picture><source srcset="p1.jpg 800w, p2.jpg 1600w"><img alt="x"></picture>`, "https://news.example/a/story/p2.jpg"},
		{"empty src never page url", `<img src="">`, ""},
		{"hash src never page url", `<img src="#">`, ""},
		{"page url itself rejected", `<img src="https://news.example/a/story/">`, ""},
		{"javascript rejected", `<img src="javascript:alert(1)">`, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := bestImageSrc(firstImg(t, c.markup), base); got != c.want {
				t.Errorf("bestImageSrc = %q, want %q", got, c.want)
			}
		})
	}
}

func TestNormalizeImagesDropsUnusable(t *testing.T) {
	got := normalizeImages(`<p>a<img src="data:image/gif;base64,AA">b<img data-src="/x.jpg" alt="x"></p>`, "https://s.example/p")
	if strings.Contains(got, "data:") {
		t.Errorf("data: image kept: %q", got)
	}
	if !strings.Contains(got, `src="https://s.example/x.jpg"`) {
		t.Errorf("lazy image not resolved: %q", got)
	}
}

func TestPageImageAndFirstContentImage(t *testing.T) {
	page := `<html><head>
<meta name="twitter:image" content="https://t.example/tw.jpg">
<link rel="image_src" href="/link.jpg">
</head><body><p>x</p></body></html>`
	if got := PageImage([]byte(page), "https://s.example/a"); got != "https://t.example/tw.jpg" {
		t.Errorf("PageImage twitter = %q", got)
	}
	page2 := `<html><head><meta property="og:image" content="/og.png"><link rel="image_src" href="/link.jpg"></head></html>`
	if got := PageImage([]byte(page2), "https://s.example/a"); got != "https://s.example/og.png" {
		t.Errorf("PageImage og = %q", got)
	}
	page3 := `<html><head><link rel="image_src" href="/link.jpg"><meta property="og:image" content="data:image/png;base64,AA"></head></html>`
	if got := PageImage([]byte(page3), "https://s.example/a"); got != "https://s.example/link.jpg" {
		t.Errorf("PageImage link = %q", got)
	}
	if got := PageImage([]byte(`<html><head></head></html>`), "https://s.example/a"); got != "" {
		t.Errorf("PageImage none = %q", got)
	}
	if got := FirstContentImage(`<p>t</p><p><img src="https://i.example/1.jpg"></p><img src="https://i.example/2.jpg">`, "https://s.example/"); got != "https://i.example/1.jpg" {
		t.Errorf("FirstContentImage = %q", got)
	}
}

func TestExtractResultImageFallsBackToContent(t *testing.T) {
	page := `<html><head><title>T</title></head><body><article>
<p>Long enough article body text that readability accepts as the main content of the page, with more words.</p>
<p><img src="/pics/lead.jpg" alt="lead"></p>
<p>Another paragraph of article text so the candidate scores well against the rest of the page.</p>
</article></body></html>`
	res, err := NewExtractor(nil, nil).ExtractBody([]byte(page), "https://s.example/post", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.ImageURL != "https://s.example/pics/lead.jpg" {
		t.Errorf("ImageURL = %q, want first content image", res.ImageURL)
	}
}

func TestDiscoverIcon(t *testing.T) {
	orfHome := `<html><head>
<link rel="shortcut icon" type="image/png" href="https://oekastatic.orf.at/favicons/favicon-32x32.png">
<link rel="icon" type="image/png" href="https://oekastatic.orf.at/favicons/favicon-16x16.png" sizes="16x16">
<link rel="icon" type="image/png" href="https://oekastatic.orf.at/favicons/favicon-128x128.png" sizes="128x128">
<link rel="icon" type="image/png" href="https://oekastatic.orf.at/favicons/favicon-96x96.png" sizes="96x96">
<link rel="apple-touch-icon" href="https://oekastatic.orf.at/touch-icon-iphone.png"/>
<link rel="apple-touch-icon" sizes="120x120" href="https://oekastatic.orf.at/touch-icon-iphone-retina.png"/>
</head><body></body></html>`
	if got := DiscoverIcon([]byte(orfHome), "https://wien.orf.at/"); got != "https://oekastatic.orf.at/favicons/favicon-128x128.png" {
		t.Errorf("ORF icon = %q", got)
	}
	touch := `<html><head><link rel="icon" href="/f.ico"><link rel="apple-touch-icon" sizes="180x180" href="/apple.png"></head></html>`
	if got := DiscoverIcon([]byte(touch), "https://s.example/blog/"); got != "https://s.example/apple.png" {
		t.Errorf("touch icon = %q", got)
	}
	svg := `<html><head><link rel="icon" href="/i.svg" type="image/svg+xml" sizes="any"><link rel="icon" href="/i.png" sizes="64x64"></head></html>`
	if got := DiscoverIcon([]byte(svg), "https://s.example/"); got != "https://s.example/i.svg" {
		t.Errorf("svg icon = %q", got)
	}
	fmtPref := `<html><head><link rel="icon" href="/i.gif" sizes="256x256"><link rel="icon" href="/i.png" sizes="32x32"></head></html>`
	if got := DiscoverIcon([]byte(fmtPref), "https://s.example/"); got != "https://s.example/i.png" {
		t.Errorf("format preference icon = %q", got)
	}
	if got := DiscoverIcon([]byte(`<html><head></head></html>`), "https://s.example/x/y"); got != "https://s.example/favicon.ico" {
		t.Errorf("fallback icon = %q", got)
	}
	if got := DiscoverIcon(nil, "ftp://s.example/"); got != "" {
		t.Errorf("non-http page icon = %q, want empty", got)
	}
}

func TestSiteHome(t *testing.T) {
	if got := SiteHome("https://wien.orf.at/", "https://rss.orf.at/wien.xml"); got != "https://wien.orf.at/" {
		t.Errorf("SiteHome link = %q", got)
	}
	if got := SiteHome("", "https://rss.orf.at/wien.xml"); got != "https://rss.orf.at/" {
		t.Errorf("SiteHome source = %q", got)
	}
}
