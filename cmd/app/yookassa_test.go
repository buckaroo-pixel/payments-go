package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestYooSettings(t *testing.T) {
	t.Setenv("PAYMENT_GATEWAY", "yookassa_test")
	t.Setenv("PUBLIC_BASE_URL", "http://localhost:8081")
	t.Setenv("YOOKASSA_SHOP_ID", "123")
	t.Setenv("YOOKASSA_SECRET_KEY", "test_example")
	t.Setenv("YOOKASSA_VAT_CODE", "1")
	t.Setenv("YOOKASSA_PAYMENT_MODE", "full_payment")
	for _, role := range []string{"api", "worker"} {
		if err := validateGateway(role); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PAYMENT_GATEWAY", "yookassa_live")
	for _, role := range []string{"api", "worker"} {
		if validateGateway(role) == nil {
			t.Fatalf("unsafe live %s", role)
		}
	}
}

func TestYooPayment(t *testing.T) {
	t.Setenv("YOOKASSA_SHOP_ID", "123")
	t.Setenv("YOOKASSA_SECRET_KEY", "test_example")
	t.Setenv("PUBLIC_BASE_URL", "https://example.com")
	t.Setenv("YOOKASSA_VAT_CODE", "1")
	t.Setenv("YOOKASSA_PAYMENT_MODE", "full_prepayment")
	for _, method := range []string{"card", "sbp"} {
		p := payment{ID: "abc", Gateway: "yookassa_test", Amount: 2450, Currency: "RUB", Method: method}
		body, err := paymentRequest(p.ID, p.Amount, method, "buyer@example.com", []fiscalLine{newLine("Кружка", 1225, 2)})
		if err != nil {
			t.Fatal(err)
		}
		typ := map[string]string{"card": "bank_card", "sbp": "sbp"}[method]
		raw := `{"id":"remote","test":true,"metadata":{"payment_id":"abc"},"payment_method":{"type":"` + typ + `"},"amount":{"value":"24.50","currency":"RUB"},`
		response := raw + `"status":"pending","confirmation":{"confirmation_url":"https://yoomoney.ru/pay"}}`
		code := 503
		client := &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			u, k, ok := r.BasicAuth()
			if !ok || u != "123" || k != "test_example" || r.URL.Host != "api.yookassa.ru" {
				t.Fatal("auth or host")
			}
			if p.ProviderID == "" {
				b, _ := io.ReadAll(r.Body)
				if r.Method != "POST" || r.Header.Get("Idempotence-Key") != "payment:abc" || r.URL.Path != "/v3/payments" || string(b) != string(body) {
					t.Fatal("unstable creation")
				}
				var req struct {
					Capture bool
					Amount  money
					Method  struct{ Type string } `json:"payment_method_data"`
					Receipt struct {
						Items    []fiscalLine
						Customer struct{ Email string }
					}
					Confirmation struct {
						Return string `json:"return_url"`
					}
				}
				if json.Unmarshal(b, &req) != nil || !req.Capture || req.Amount != rub(2450) || req.Method.Type != typ || req.Receipt.Customer.Email != "buyer@example.com" || len(req.Receipt.Items) != 1 || req.Receipt.Items[0] != newLine("Кружка", 1225, 2) || req.Confirmation.Return != "https://example.com/checkout?result=abc" {
					t.Fatal(string(b))
				}
			} else if r.Method != "GET" || r.URL.Path != "/v3/payments/remote" || r.Header.Get("Idempotence-Key") != "" {
				t.Fatal("must poll existing payment")
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(response))}, nil
		})}
		call := func(want bool) {
			t.Helper()
			_, err := fetchYoo(context.Background(), client, p, body)
			if (err == nil) != want {
				t.Fatalf("response %s err %v", response, err)
			}
		}
		call(false)
		code = 200
		call(true)
		p.ProviderID = "remote"
		response = strings.Replace(response, "yoomoney.ru", "yoomoney.ru.example.com", 1)
		call(false)
		response = raw + `"status":"canceled","paid":false}`
		call(true)
		response = raw + `"status":"succeeded","paid":true,"receipt_registration":"succeeded"}`
		call(true)
		valid := response
		for from, to := range map[string]string{`"paid":true`: `"paid":false`, "remote": "other", "abc": "xyz", "RUB": "USD", "24.50": "24.51", `"test":true`: `"test":false`, "succeeded": "waiting_for_capture"} {
			response = strings.Replace(valid, from, to, 1)
			call(false)
		}
	}
}
