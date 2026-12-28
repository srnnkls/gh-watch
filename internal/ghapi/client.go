// Package ghapi is a REST client for the GitHub API that revalidates responses with ETags.
package ghapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/auth"
)

// CacheEntry is the last successful response body of a URL and its ETag.
type CacheEntry struct {
	ETag string          `json:"etag"`
	Body json.RawMessage `json:"body"`
}

// Client issues GET requests, sending If-None-Match and reusing the cached body on 304.
type Client struct {
	HTTP    *http.Client
	BaseURL string // ends with "/"

	mu           sync.Mutex
	cache        map[string]CacheEntry
	pollInterval time.Duration
	remaining    int
	limit        int
}

// New returns a client authenticated like gh for its default host.
func New() (*Client, error) {
	httpClient, err := api.DefaultHTTPClient()
	if err != nil {
		return nil, fmt.Errorf("creating HTTP client: %w", err)
	}
	httpClient.Timeout = 2 * time.Minute
	host, _ := auth.DefaultHost()
	return &Client{HTTP: httpClient, BaseURL: restPrefix(host)}, nil
}

func restPrefix(host string) string {
	host = auth.NormalizeHostname(host)
	if auth.IsEnterprise(host) {
		return fmt.Sprintf("https://%s/api/v3/", host)
	}
	return fmt.Sprintf("https://api.%s/", host)
}

// Get decodes the first page of path into out, revalidating with the cached ETag.
func (c *Client) Get(ctx context.Context, path string, out any) error {
	body, _, err := c.do(ctx, c.url(path), "", true)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decoding %s: %w", path, err)
	}
	return nil
}

// GetAll calls page with each page of a paginated list, following Link rel="next".
func (c *Client) GetAll(ctx context.Context, path string, page func(body []byte) error) error {
	next := c.url(path)
	for next != "" {
		body, header, err := c.do(ctx, next, "", true)
		if err != nil {
			return err
		}
		if err := page(body); err != nil {
			return err
		}
		next = nextLink(header.Get("Link"))
	}
	return nil
}

// Raw returns the body of path without revalidation, e.g. job logs.
func (c *Client) Raw(ctx context.Context, path, accept string) ([]byte, error) {
	body, _, err := c.do(ctx, c.url(path), accept, false)
	return body, err
}

// Cache returns a copy of the ETag cache.
func (c *Client) Cache() map[string]CacheEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.cache)
}

// SetCache replaces the ETag cache, e.g. with one restored from disk.
func (c *Client) SetCache(cache map[string]CacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache = maps.Clone(cache)
}

// PollInterval is the largest X-Poll-Interval GitHub sent on the last response that carried one.
func (c *Client) PollInterval() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pollInterval
}

func (c *Client) url(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return c.BaseURL + strings.TrimPrefix(path, "/")
}

func (c *Client) do(ctx context.Context, url, accept string, conditional bool) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, nil, fmt.Errorf("building request: %w", err)
	}
	if accept == "" {
		accept = "application/vnd.github+json"
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	c.mu.Lock()
	cached, haveCached := c.cache[url]
	c.mu.Unlock()
	if conditional && haveCached && cached.ETag != "" {
		req.Header.Set("If-None-Match", cached.ETag)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("sending request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	c.observe(resp.Header)

	switch {
	case resp.StatusCode == http.StatusNotModified && haveCached:
		return cached.Body, resp.Header, nil
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return nil, nil, fmt.Errorf("unexpected response: %w", api.HandleHTTPError(resp))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("reading response: %w", err)
	}
	if etag := resp.Header.Get("ETag"); conditional && etag != "" {
		c.mu.Lock()
		if c.cache == nil {
			c.cache = make(map[string]CacheEntry)
		}
		c.cache[url] = CacheEntry{ETag: etag, Body: body}
		c.mu.Unlock()
	}
	return body, resp.Header, nil
}

// RateLimit is the core REST quota left as of the last response, if one reported it.
func (c *Client) RateLimit() (remaining, limit int, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.remaining, c.limit, c.limit > 0
}

func (c *Client) observe(h http.Header) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if seconds, err := strconv.Atoi(h.Get("X-Poll-Interval")); err == nil && seconds > 0 {
		c.pollInterval = time.Duration(seconds) * time.Second
	}
	if resource := h.Get("X-RateLimit-Resource"); resource != "" && resource != "core" {
		return
	}
	remaining, errR := strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	limit, errL := strconv.Atoi(h.Get("X-RateLimit-Limit"))
	if errR == nil && errL == nil && limit > 0 {
		c.remaining, c.limit = remaining, limit
	}
}

var nextLinkRE = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

func nextLink(link string) string {
	if m := nextLinkRE.FindStringSubmatch(link); m != nil {
		return m[1]
	}
	return ""
}

// Login returns the login of the authenticated user.
func (c *Client) Login(ctx context.Context) (string, error) {
	var user struct {
		Login string `json:"login"`
	}
	if err := c.Get(ctx, "user", &user); err != nil {
		return "", fmt.Errorf("looking up the authenticated user: %w", err)
	}
	return user.Login, nil
}
