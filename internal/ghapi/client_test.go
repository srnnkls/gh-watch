package ghapi

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Client{HTTP: srv.Client(), BaseURL: srv.URL + "/"}
}

func TestGetRevalidatesWithETag(t *testing.T) {
	var conditional, served int
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		served++
		if r.Header.Get("If-None-Match") == `"v1"` {
			conditional++
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = io.WriteString(w, `{"n":7}`)
	})

	for range 3 {
		var out struct{ N int }
		if err := c.Get(t.Context(), "thing", &out); err != nil {
			t.Fatalf("Get: %v", err)
		}
		if out.N != 7 {
			t.Fatalf("expected cached body to decode to 7, got %d", out.N)
		}
	}
	if served != 3 || conditional != 2 {
		t.Errorf("expected 1 full and 2 conditional requests, got %d served, %d conditional", served, conditional)
	}
}

func TestSetCacheRestoresETags(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != `"saved"` {
			t.Errorf("expected restored ETag, got %q", r.Header.Get("If-None-Match"))
		}
		w.WriteHeader(http.StatusNotModified)
	})
	c.SetCache(map[string]CacheEntry{c.BaseURL + "thing": {ETag: `"saved"`, Body: []byte(`{"n":3}`)}})

	var out struct{ N int }
	if err := c.Get(t.Context(), "thing", &out); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if out.N != 3 {
		t.Errorf("expected restored body, got %d", out.N)
	}
	if got := c.Cache()[c.BaseURL+"thing"].ETag; got != `"saved"` {
		t.Errorf("expected cache to keep the ETag, got %q", got)
	}
}

func TestGetAllFollowsLinkHeader(t *testing.T) {
	var base string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", fmt.Sprintf(`<%sitems?page=2>; rel="next", <%sitems?page=2>; rel="last"`, base, base))
			_, _ = io.WriteString(w, `[1,2]`)
			return
		}
		_, _ = io.WriteString(w, `[3]`)
	})
	base = c.BaseURL

	var pages []string
	err := c.GetAll(t.Context(), "items", func(body []byte) error {
		pages = append(pages, string(body))
		return nil
	})
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if len(pages) != 2 || pages[0] != "[1,2]" || pages[1] != "[3]" {
		t.Errorf("unexpected pages %v", pages)
	}
}

func TestPollIntervalHeader(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Poll-Interval", "90")
		_, _ = io.WriteString(w, `{}`)
	})
	var out struct{}
	if err := c.Get(t.Context(), "x", &out); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got := c.PollInterval(); got != 90*time.Second {
		t.Errorf("expected 90s poll interval, got %s", got)
	}
}

func TestErrorsAreHTTPErrors(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"message":"Not Found"}`)
	})
	var out struct{}
	err := c.Get(t.Context(), "missing", &out)
	var httpErr *api.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 HTTPError, got %v", err)
	}
}

func TestRawSkipsRevalidation(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != "" {
			t.Error("Raw must not send If-None-Match")
		}
		if r.Header.Get("Accept") != "text/plain" {
			t.Errorf("expected custom Accept, got %q", r.Header.Get("Accept"))
		}
		w.Header().Set("ETag", `"x"`)
		_, _ = io.WriteString(w, "log")
	})
	for range 2 {
		body, err := c.Raw(t.Context(), "logs", "text/plain")
		if err != nil || string(body) != "log" {
			t.Fatalf("Raw = %q, %v", body, err)
		}
	}
	if len(c.Cache()) != 0 {
		t.Errorf("Raw must not populate the cache")
	}
}

func TestLogin(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"login":"octocat"}`)
	})
	if got, err := c.Login(t.Context()); err != nil || got != "octocat" {
		t.Errorf("Login = %q, %v", got, err)
	}
}

func TestRateLimitTracksCoreQuota(t *testing.T) {
	resource := "core"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Resource", resource)
		w.Header().Set("X-RateLimit-Remaining", "120")
		w.Header().Set("X-RateLimit-Limit", "5000")
		_, _ = io.WriteString(w, `{}`)
	})
	if _, _, ok := c.RateLimit(); ok {
		t.Error("expected no quota before any response")
	}
	var out struct{}
	_ = c.Get(t.Context(), "x", &out)
	if remaining, limit, ok := c.RateLimit(); !ok || remaining != 120 || limit != 5000 {
		t.Errorf("RateLimit = %d, %d, %v", remaining, limit, ok)
	}
	resource = "search"
	c.SetCache(nil)
	_ = c.Get(t.Context(), "y", &out)
	if remaining, _, _ := c.RateLimit(); remaining != 120 {
		t.Errorf("expected other resources to be ignored, got %d", remaining)
	}
}
