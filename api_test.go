package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func newFixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var path string
		switch r.URL.Path {
		case "/api/v2/categories":
			path = "tests/fixtures/categories.json"
		case "/api/v2/discussions":
			path = "tests/fixtures/discussions.json"
		case "/api/v2/comments":
			path = "tests/fixtures/comments.json"
		default:
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile(filepath.FromSlash(path))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCategories(t *testing.T) {
	srv := newFixtureServer(t)
	c := NewClient()
	c.SetBaseURL(srv.URL)

	cats, err := c.Categories(context.Background())
	if err != nil {
		t.Fatalf("Categories: %v", err)
	}
	if len(cats) == 0 {
		t.Fatal("expected at least one category")
	}
	if cats[0].Name == "" {
		t.Errorf("category name is empty: %+v", cats[0])
	}
	if cats[0].CategoryID == 0 {
		t.Errorf("category ID is zero: %+v", cats[0])
	}
}

func TestDiscussions(t *testing.T) {
	srv := newFixtureServer(t)
	c := NewClient()
	c.SetBaseURL(srv.URL)

	ds, err := c.Discussions(context.Background(), 0, 1)
	if err != nil {
		t.Fatalf("Discussions: %v", err)
	}
	if len(ds) == 0 {
		t.Fatal("expected at least one discussion")
	}
	d := ds[0]
	if d.DiscussionID == 0 {
		t.Errorf("discussionID is zero: %+v", d)
	}
	if d.Name == "" {
		t.Errorf("discussion name is empty: %+v", d)
	}
	if d.InsertUser.Name == "" {
		t.Errorf("insertUser.Name is empty: %+v", d.InsertUser)
	}
	if d.DateInserted.IsZero() {
		t.Errorf("DateInserted did not decode: %+v", d)
	}
}

func TestComments(t *testing.T) {
	srv := newFixtureServer(t)
	c := NewClient()
	c.SetBaseURL(srv.URL)

	cs, err := c.Comments(context.Background(), 13508, 1)
	if err != nil {
		t.Fatalf("Comments: %v", err)
	}
	if len(cs) == 0 {
		t.Fatal("expected at least one comment")
	}
	if cs[0].CommentID == 0 || cs[0].Body == "" {
		t.Errorf("comment missing fields: %+v", cs[0])
	}
}

func TestCookieAttached(t *testing.T) {
	var gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)

	c := NewClient()
	c.SetBaseURL(srv.URL)
	c.SetCookie("Vanilla=abc123")

	if _, err := c.Categories(context.Background()); err != nil {
		t.Fatalf("Categories: %v", err)
	}
	if gotCookie != "Vanilla=abc123" {
		t.Errorf("cookie header not forwarded, got %q", gotCookie)
	}
}

func TestNon2xxReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)

	c := NewClient()
	c.SetBaseURL(srv.URL)
	if _, err := c.Categories(context.Background()); err == nil {
		t.Fatal("expected error on 403, got nil")
	}
}
