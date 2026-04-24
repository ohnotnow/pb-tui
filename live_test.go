package main

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLiveAPI hits the real vf.politicalbetting.com API. Opt-in: set
// PBTUI_LIVE=1 to enable. Useful for sanity checking the client after changes
// to the API client or when Vanilla rolls out a new version.
func TestLiveAPI(t *testing.T) {
	if os.Getenv("PBTUI_LIVE") == "" {
		t.Skip("set PBTUI_LIVE=1 to run live API smoke test")
	}
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cats, err := c.Categories(ctx)
	if err != nil {
		t.Fatalf("Categories: %v", err)
	}
	if len(cats) == 0 {
		t.Fatal("no categories returned from live API")
	}
	t.Logf("live: %d categories (first: %q)", len(cats), cats[0].Name)

	ds, err := c.Discussions(ctx, cats[0].CategoryID, 1)
	if err != nil {
		t.Fatalf("Discussions: %v", err)
	}
	if len(ds) == 0 {
		t.Fatalf("no discussions in %q", cats[0].Name)
	}
	t.Logf("live: %d discussions (first: %q by %s)", len(ds), ds[0].Name, ds[0].InsertUser.Name)

	cs, err := c.Comments(ctx, ds[0].DiscussionID, 1)
	if err != nil {
		t.Fatalf("Comments: %v", err)
	}
	t.Logf("live: %d comments on discussion %d", len(cs), ds[0].DiscussionID)
}
