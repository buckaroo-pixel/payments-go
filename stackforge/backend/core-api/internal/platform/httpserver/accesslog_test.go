package httpserver

import (
	"net/url"
	"testing"
)

// Секреты в адресе маскируются, остальное не трогается.
func TestRedactURI(t *testing.T) {
	cases := map[string]string{
		"/invites/abc123def/redeem":            "/invites/***/redeem",
		"/tasks/5/comments":                    "/tasks/5/comments",
		"/tasks/5/comments?sort=best&limit=20": "/tasks/5/comments?limit=20&sort=best",
		"/x?token=SECRET&a=1":                  "/x?a=1&token=%2A%2A%2A",
		"/tasks/9/terminal?ticket=T&cols=80":   "/tasks/9/terminal?cols=80&ticket=%2A%2A%2A",
	}
	for in, want := range cases {
		u, _ := url.Parse(in)
		if got := redactURI(u); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}
