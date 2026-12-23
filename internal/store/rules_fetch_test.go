package store

// rules_fetch_test.go: per-rule fetch mode and request headers.

import (
	"context"
	"reflect"
	"testing"

	"rss-scraper/internal/model"
)

func TestRuleFetchOptionsRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir() + "/fetch.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	ctx := context.Background()

	r := &model.SiteRule{
		Host:           "derstandard.at",
		FetchMode:      model.FetchModeBrowser,
		RequestHeaders: []string{"Cookie: DSGVO_ZUSAGE_V1=true", "Accept-Language: de"},
	}
	id, err := s.CreateSiteRule(ctx, r)
	if err != nil {
		t.Fatalf("CreateSiteRule: %v", err)
	}
	got, err := s.SiteRule(ctx, id)
	if err != nil {
		t.Fatalf("SiteRule: %v", err)
	}
	if got.FetchMode != model.FetchModeBrowser || !reflect.DeepEqual(got.RequestHeaders, r.RequestHeaders) {
		t.Errorf("round trip = %q %v", got.FetchMode, got.RequestHeaders)
	}

	got.FetchMode = ""
	got.RequestHeaders = nil
	if err := s.UpdateSiteRule(ctx, got); err != nil {
		t.Fatalf("UpdateSiteRule: %v", err)
	}
	got, err = s.SiteRule(ctx, id)
	if err != nil {
		t.Fatalf("SiteRule: %v", err)
	}
	if got.FetchMode != "" || got.RequestHeaders != nil {
		t.Errorf("after clearing = %q %v", got.FetchMode, got.RequestHeaders)
	}
}

func TestRuleForHostComposesFetchOptions(t *testing.T) {
	s, err := Open(t.TempDir() + "/fetchc.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	ctx := context.Background()

	rules := []*model.SiteRule{
		{Host: "example.com", FetchMode: model.FetchModeHTTP, RequestHeaders: []string{"cookie: broad=1", "X-Broad: yes"}},
		{Host: "www.example.com", RequestHeaders: []string{"Cookie: exact=1"}},
		{Host: "www.example.com", FetchMode: model.FetchModeBrowser},
	}
	for _, r := range rules {
		if _, err := s.CreateSiteRule(ctx, r); err != nil {
			t.Fatalf("CreateSiteRule: %v", err)
		}
	}
	c, err := s.RuleForHost(ctx, "www.example.com")
	if err != nil || c == nil {
		t.Fatalf("RuleForHost = %v err %v", c, err)
	}
	// Exact-host rules come first: the first non-empty mode is "browser".
	if c.FetchMode != model.FetchModeBrowser {
		t.Errorf("fetch mode = %q, want browser", c.FetchMode)
	}
	// Earlier rule wins per header name, case-insensitively.
	want := []string{"Cookie: exact=1", "X-Broad: yes"}
	if !reflect.DeepEqual(c.RequestHeaders, want) {
		t.Errorf("headers = %v, want %v", c.RequestHeaders, want)
	}

	c, err = s.RuleForHost(ctx, "other.example.com")
	if err != nil || c == nil {
		t.Fatalf("RuleForHost other = %v err %v", c, err)
	}
	if c.FetchMode != model.FetchModeHTTP || len(c.RequestHeaders) != 2 {
		t.Errorf("broad only = %q %v", c.FetchMode, c.RequestHeaders)
	}
}
