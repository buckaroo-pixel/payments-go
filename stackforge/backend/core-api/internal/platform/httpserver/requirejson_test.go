package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Тело не в JSON — 415; JSON (в том числе с charset), запросы без тела и GET — проходят.
func TestRequireJSONBody(t *testing.T) {
	h := requireJSONBody(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	cases := []struct {
		name, method, contentType, body string
		want                            int
	}{
		{"json", http.MethodPost, "application/json", `{}`, http.StatusOK},
		{"json с charset", http.MethodPost, "application/json; charset=utf-8", `{}`, http.StatusOK},
		{"text/plain", http.MethodPost, "text/plain", `{}`, http.StatusUnsupportedMediaType},
		{"форма", http.MethodPut, "application/x-www-form-urlencoded", `a=b`, http.StatusUnsupportedMediaType},
		{"без типа", http.MethodPatch, "", `{}`, http.StatusUnsupportedMediaType},
		{"без тела", http.MethodPost, "", ``, http.StatusOK},
		{"GET", http.MethodGet, "", ``, http.StatusOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(c.method, "/x", strings.NewReader(c.body))
			if c.contentType != "" {
				req.Header.Set("Content-Type", c.contentType)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.want {
				t.Fatalf("код %d, ожидали %d", rec.Code, c.want)
			}
		})
	}
}
