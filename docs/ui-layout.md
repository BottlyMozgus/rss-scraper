# rss-scraper — UI layout notes (for implementation)

Overall feel: minimal, modern admin tool. Light theme only. Typography is
Jost (geometric, Futura-like; self-hosted variable woff2, latin subset) for
headings, brand and nav, and Roboto (self-hosted variable woff2, latin
subset) for body text, with a monospace stack for code, URLs and selectors.
Neutral cool-grey palette with a single indigo accent (#4339c8): white
surfaces on a near-white background, hairline borders, generous whitespace,
rounded corners (8 to 10px). No framework: plain server-rendered HTML +
minimal vanilla JS (fragments, no SPA). All pages share a slim top bar:
product name "Full-Text RSS", nav links [Feeds] [Rules] [On-demand], and a
Logout button when authed. Fonts are preloaded and served from
/static/fonts/ with the OFL license files next to them; the UI makes no
external requests.

## Pages

### /login
Centered card (380px, white surface, hairline border, 10px radius): h1
"Full-Text RSS" in Jost, a one-line muted tagline, password input, full-width
indigo "Sign in" button. Error text in red below field on failure. No other
chrome.

### /admin/feeds (list — default after login)
Table with columns: Title (link to detail), Source URL (truncated, muted),
Interval (e.g. "60m"), Last refresh (relative + status dot: green ok / red
error), Errors (⚠ + count if any), row actions [Refresh] [Edit] [Delete].
"Add feed" button top-right opens /admin/feeds/new.

### /admin/feeds/new + /admin/feeds/<id>/edit
Form fields: Source URL* (text), Title (text, placeholder "auto from feed"),
Refresh interval (select: 15m/30m/60m/3h/6h/12h/24h, default 60m),
Max items (number 1-500, default 20; entries the feed URL returns).
On edit: additionally shows the generated feed URL with a Copy button
(`http://<host>/feed/<token>.xml`), and buttons Save / Cancel / Delete.

### /admin/feeds/<id> (detail = status view)
Header: title, source URL, status line (last refresh time + ok/error + error
message if any), buttons [Refresh now] [Edit].
Sections:
1. "Items" table: Title (link to original), State badge
   (extracted=green / summary-fallback=amber / pending=grey), Fetched at.
   Row click opens /admin/feeds/<id>/items/<itemId> preview.
2. Preview page: two-column: rendered cleaned HTML (article) | raw HTML in
   <code> block. Back link.

### /admin/rules (list)
Table: Host, Content selector (code), Strip selectors (count), URL rewrite
("from → to" or —), actions [Edit] [Delete]. "Add rule" top-right.

### /admin/rules/new + /admin/rules/<id>/edit
Fields: Host* (text, e.g. "example.com"), Content selector (text, e.g.
"article.post"), Strip selectors (textarea, one CSS selector per line),
URL rewrite from / to (two text inputs, optional). Save / Cancel / Delete.
Helper text: "Rules override Readability for the given host suffix."

### /admin/rules/picker
Entry points: "Pick rule" on the item preview page (`?item=<id>`), "Pick from
an article" on /admin/rules, and a tip under the content selector on the new
rule form. With no `url` it shows a URL field and an Open button.
With a URL: header (h1 "Rule picker", host and article link, Back button);
two columns below. Left: the sanitized article in a tall sandboxed iframe
(min 70vh, sticky), with an error message under it if the frame fails to load.
Right, top to bottom: current rule state (New / Exists badge), pick controls
(Include / Exclude radios, Preview, Reset, "Select parent" for the last pick),
selector list (badge, selector, match count, Find, Remove), preview pane
(mode badge, character count, cleaned article, scrolls at 55vh) and the Save
form (host, content selector, strip selectors, Save rule, Cancel).
Click includes, Alt/Shift-click excludes. Below 900px the columns stack.
Without JS the controls and preview are hidden and the Save form still works.

### /admin/ondemand
One field: feed URL + Generate button → navigates to
/on-demand?url=<encoded>, which streams the converted XML (Content-Type
application/rss+xml). Below, a short usage note about the URL pattern for
bookmarking into readers.

## Components / conventions
- Status dot: 8px circle, green #1a7f37 / red #c92a2a / grey #9aa3ad; pending pulses.
- Badges: small pill (Jost), 11.5px uppercase, tinted background
  (green/amber/grey; danger red for invalid selectors).
- Buttons: Jost 14px, 8px radius. Default = white with hairline border;
  primary = solid indigo; destructive = white with red border and red text,
  always behind a confirm dialog (Delete feed/rule).
- Inputs: 14.5px Roboto, 8px radius, 1px cool-grey border; on focus the border
  turns indigo with a soft indigo ring (no outline, keyboard focus still
  visible via the ring plus :focus-visible outlines on links and buttons).
- Toast/flash line at top of page after actions ("Feed added", "Refresh started").
- Manual refresh triggers POST + page reload showing updated status; while a
  refresh runs the status dot pulses (CSS animation).
- Empty states: one sentence + action link ("No feeds yet. Add your first feed.").
- No client-side framework; forms post and redirect; <500 lines of JS total.
- WCAG AA contrast; keyboard focus outlines visible; all controls real <button>/<a>.

Copy tone: terse, imperative. No marketing language.
