package store

import (
	"context"
	"database/sql"
	"testing"

	"rss-scraper/internal/model"
)

func TestItemImageLifecycle(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	fid := mkFeed(t, s)

	it := &model.Item{GUID: "g", URL: "https://items.test/a", ImageURL: "https://img.test/feed.jpg"}
	if _, err := s.UpsertItem(ctx, fid, it); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Item(ctx, it.ID)
	if got.ImageURL != "https://img.test/feed.jpg" {
		t.Fatalf("insert image = %q", got.ImageURL)
	}
	// Extraction neither wipes nor overrides the feed image.
	if err := s.UpdateItemContent(ctx, it.ID, "<p>x</p>", true, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetItemImageIfEmpty(ctx, it.ID, "https://img.test/og.jpg"); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Item(ctx, it.ID); got.ImageURL != "https://img.test/feed.jpg" {
		t.Fatalf("after extraction image = %q", got.ImageURL)
	}

	// A sync without a feed image keeps the stored one.
	it2 := &model.Item{GUID: "g", URL: "https://items.test/a"}
	if _, err := s.UpsertItem(ctx, fid, it2); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Item(ctx, it.ID); got.ImageURL != "https://img.test/feed.jpg" {
		t.Fatalf("after empty sync image = %q", got.ImageURL)
	}

	// An item without a feed image takes the extracted one.
	bare := &model.Item{GUID: "h", URL: "https://items.test/b"}
	if _, err := s.UpsertItem(ctx, fid, bare); err != nil {
		t.Fatal(err)
	}
	if err := s.SetItemImageIfEmpty(ctx, bare.ID, "https://img.test/og.jpg"); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Item(ctx, bare.ID); got.ImageURL != "https://img.test/og.jpg" {
		t.Fatalf("extracted image = %q", got.ImageURL)
	}
}

func TestSetFeedIcon(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	fid := mkFeed(t, s)
	if err := s.SetFeedIcon(ctx, fid, "https://s.test/favicon.png"); err != nil {
		t.Fatal(err)
	}
	f, err := s.Feed(ctx, fid)
	if err != nil || f.IconURL != "https://s.test/favicon.png" {
		t.Fatalf("icon = %q err %v", f.IconURL, err)
	}
	if err := s.SetFeedIcon(ctx, 9999, "x"); err != sql.ErrNoRows {
		t.Fatalf("missing feed err = %v", err)
	}
}
