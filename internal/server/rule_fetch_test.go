package server

// rule_fetch_test.go: fetch_mode and request_headers through the API and
// the rule form.

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"rss-scraper/internal/model"
)

func TestAPIRuleFetchOptions(t *testing.T) {
	s, _ := testServer(t)
	h := s.Routes()
	rec, out := apiRequest(t, h, "POST", "/api/rules",
		`{"host":"derstandard.at","fetch_mode":"browser","request_headers":["cookie:  DSGVO_ZUSAGE_V1=true",""]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d body=%s", rec.Code, rec.Body.String())
	}
	if out["fetch_mode"] != "browser" {
		t.Errorf("fetch_mode = %v", out["fetch_mode"])
	}
	hs, _ := out["request_headers"].([]any)
	if len(hs) != 1 || hs[0] != "Cookie: DSGVO_ZUSAGE_V1=true" {
		t.Errorf("request_headers = %v, want canonical single line", out["request_headers"])
	}

	cases := []string{
		`{"host":"x.example","fetch_mode":"chrome"}`,
		`{"host":"x.example","request_headers":["no colon"]}`,
		`{"host":"x.example","request_headers":["Bad Name: v"]}`,
		`{"host":"x.example","request_headers":["Host: other.example"]}`,
		`{"host":"x.example","request_headers":[": v"]}`,
	}
	for _, body := range cases {
		rec, _ := apiRequest(t, h, "POST", "/api/rules", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s -> %d, want 400", body, rec.Code)
		}
	}
}

func TestRuleFormFetchOptions(t *testing.T) {
	s, st := testServer(t)
	h := s.Routes()
	form := url.Values{
		"host":            {"derstandard.at"},
		"fetch_mode":      {"browser"},
		"request_headers": {"Cookie: DSGVO_ZUSAGE_V1=true\r\n\r\nAccept-Language: de-AT\r\n"},
	}
	rec := postForm(t, h, "/admin/rules/new", form.Encode())
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create = %d body=%s", rec.Code, rec.Body.String())
	}
	rules, _ := st.SiteRules(context.Background())
	if len(rules) != 1 {
		t.Fatalf("rules = %d", len(rules))
	}
	r := rules[0]
	want := []string{"Cookie: DSGVO_ZUSAGE_V1=true", "Accept-Language: de-AT"}
	if r.FetchMode != "browser" || !reflect.DeepEqual(r.RequestHeaders, want) {
		t.Errorf("rule = %q %v", r.FetchMode, r.RequestHeaders)
	}

	// The edit form shows both values and the list shows the badge.
	page := authedGet(t, h, "/admin/rules/"+strconv.FormatInt(r.ID, 10)+"/edit").Body.String()
	if !strings.Contains(page, `<option value="browser" selected>`) || !strings.Contains(page, "DSGVO_ZUSAGE_V1=true") {
		t.Errorf("edit form lacks fetch options")
	}
	if !strings.Contains(authedGet(t, h, "/admin/rules").Body.String(), ">browser</span>") {
		t.Errorf("rules list lacks browser badge")
	}

	// Invalid header line re-renders with a message.
	bad := url.Values{"host": {"x.example"}, "request_headers": {"Host: evil"}}
	rec = postForm(t, h, "/admin/rules/new", bad.Encode())
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Host header") {
		t.Errorf("bad header = %d, want re-render with message", rec.Code)
	}
}

func TestPickerSaveKeepsFetchOptions(t *testing.T) {
	s, st := testServer(t)
	h := s.Routes()
	rule := &model.SiteRule{Host: "site.example", ContentSelector: "article", FetchMode: "browser", RequestHeaders: []string{"Cookie: a=1"}}
	if _, err := st.CreateSiteRule(context.Background(), rule); err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"host":             {"site.example"},
		"content_selector": {"main"},
		"rule_id":          {strconv.FormatInt(rule.ID, 10)},
		"return":           {"/admin/rules"},
	}
	rec := postForm(t, h, "/admin/rules/picker", form.Encode())
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("picker save = %d body=%s", rec.Code, rec.Body.String())
	}
	got, err := st.SiteRule(context.Background(), rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ContentSelector != "main" || got.FetchMode != "browser" || len(got.RequestHeaders) != 1 {
		t.Errorf("after picker save = %+v", got)
	}
}
