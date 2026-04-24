package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	defaultBaseURL = "https://vf.politicalbetting.com"
	defaultPerPage = 30
)

type Client struct {
	http    *http.Client
	baseURL string
	cookie  string
}

func NewClient() *Client {
	return &Client{
		http:    &http.Client{Timeout: 20 * time.Second},
		baseURL: defaultBaseURL,
	}
}

func (c *Client) SetBaseURL(u string)  { c.baseURL = u }
func (c *Client) SetCookie(raw string) { c.cookie = raw }

func (c *Client) Categories(ctx context.Context) ([]Category, error) {
	var out []Category
	if err := c.getJSON(ctx, "/api/v2/categories", url.Values{"limit": {"100"}}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) Discussions(ctx context.Context, categoryID, page int) ([]Discussion, error) {
	q := url.Values{
		"page":  {strconv.Itoa(max(page, 1))},
		"limit": {strconv.Itoa(defaultPerPage)},
	}
	if categoryID > 0 {
		q.Set("categoryID", strconv.Itoa(categoryID))
	}
	var out []Discussion
	if err := c.getJSON(ctx, "/api/v2/discussions", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Comments returns comments for a discussion, newest first. Page 1 is the
// 30 most recent comments; subsequent pages go further back in time.
func (c *Client) Comments(ctx context.Context, discussionID, page int) ([]Comment, error) {
	q := url.Values{
		"discussionID": {strconv.Itoa(discussionID)},
		"page":         {strconv.Itoa(max(page, 1))},
		"limit":        {strconv.Itoa(defaultPerPage)},
		"sort":         {"-dateInserted"},
	}
	var out []Comment
	if err := c.getJSON(ctx, "/api/v2/comments", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	u := c.baseURL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "pb-tui/0.1 (+https://vf.politicalbetting.com)")
	if c.cookie != "" {
		req.Header.Set("Cookie", c.cookie)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("GET %s: %s: %s", u, resp.Status, string(body))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
