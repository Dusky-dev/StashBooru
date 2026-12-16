package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCrossSiteWriteGuard(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := crossSiteWriteGuard(ok)

	cases := []struct {
		name    string
		method  string
		path    string
		headers map[string]string
		want    int
	}{
		{"same-origin UI write", "POST", "/image/trash", map[string]string{"Origin": "http://stash.local:9999", "Sec-Fetch-Site": "same-origin"}, 204},
		{"non-browser client", "POST", "/image/upscaler-config", nil, 204},
		{"cross-site form post", "POST", "/image/trash", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}, 403},
		{"other port on same host", "POST", "/image/upscaler-config", map[string]string{"Origin": "http://stash.local:8080", "Sec-Fetch-Site": "same-site"}, 403},
		{"cross-site without Origin", "POST", "/cache-budget", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"opaque origin", "DELETE", "/anything", map[string]string{"Origin": "null"}, 403},
		{"cross-site read stays allowed", "GET", "/booru-browser/sources", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}, 204},
		{"preflight passes through", "OPTIONS", "/image/trash", map[string]string{"Origin": "https://evil.example"}, 204},
		{"graphql keeps upstream behaviour", "POST", "/graphql", map[string]string{"Origin": "https://tool.example", "Sec-Fetch-Site": "cross-site"}, 204},
		{"login form", "POST", "/login", map[string]string{"Origin": "https://evil.example"}, 204},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://stash.local:9999"+tc.path, nil)
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
