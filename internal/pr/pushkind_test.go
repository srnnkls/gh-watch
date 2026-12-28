package pr

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justincampbell/gh-watch/internal/ghapi"
)

func TestPushKind(t *testing.T) {
	tests := []struct {
		status int
		body   string
		want   string
	}{
		{200, `{"status":"ahead"}`, "normal"},
		{200, `{"status":"identical"}`, "normal"},
		{200, `{"status":"diverged"}`, "force"},
		{200, `{"status":"behind"}`, "force"},
		{404, `{"message":"Not Found"}`, "force"},
		{500, `{"message":"boom"}`, "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.want+tt.body, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/o/r/compare/aaa...bbb" {
					t.Errorf("unexpected path %s", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()

			client := &ghapi.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/"}
			if got := PushKind(t.Context(), client, "o", "r", "aaa", "bbb"); got != tt.want {
				t.Errorf("PushKind = %s, want %s", got, tt.want)
			}
		})
	}
}
