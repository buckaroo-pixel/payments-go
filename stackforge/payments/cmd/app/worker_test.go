package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestRetryDelay(t *testing.T) {
	for i, want := range []time.Duration{2, 4, 8, 16, 32, 64, 64} {
		if got := retryDelay(i + 1); got != want*time.Second {
			t.Fatalf("attempt %d: %s", i+1, got)
		}
	}
}
func TestLostResponseUsesSameProviderKey(t *testing.T) {
	var mu sync.Mutex
	charges := map[string]bool{}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		key := r.Header.Get("Idempotency-Key")
		if key != "payment:abc" {
			t.Errorf("unexpected key %q", key)
		}
		if !charges[key] {
			charges[key] = true
			w.WriteHeader(503)
			return
		}
		reply(w, 200, chargeResponse{ID: "charge-1", Status: "succeeded"})
	}))
	defer server.Close()
	t.Setenv("PROVIDER_URL", server.URL)
	p := payment{ID: "abc", Amount: 100, Currency: "RUB"}
	if _, err := callProvider(context.Background(), p); err == nil {
		t.Fatal("first response must be unknown")
	}
	result, err := callProvider(context.Background(), p)
	if err != nil || result.ID != "charge-1" {
		t.Fatalf("retry: %+v %v", result, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(charges) != 1 || calls != 2 {
		t.Fatalf("charges=%d calls=%d", len(charges), calls)
	}
}
func TestUnexpectedProviderResponseIsNotSuccess(t *testing.T) {
	for _, body := range []string{`{}`, `{"id":"x","status":"pending"}`, `not-json`} {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
			defer server.Close()
			t.Setenv("PROVIDER_URL", server.URL)
			if _, err := callProvider(context.Background(), payment{ID: "a", Amount: 100, Currency: "RUB"}); err == nil {
				t.Fatal("must not mark invalid response as paid")
			}
		})
	}
}
