package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func gateway() string {
	if mode := os.Getenv("PAYMENT_GATEWAY"); mode != "" {
		return mode
	}
	return "mock"
}
func shopID() string { return os.Getenv("YOOKASSA_SHOP_ID") }
func validateGateway(role string) error {
	mode := gateway()
	if mode == "mock" {
		return nil
	}
	if mode != "yookassa_test" && mode != "yookassa_live" {
		return errors.New("unknown PAYMENT_GATEWAY")
	}
	if !regexp.MustCompile("^[0-9]+$").MatchString(shopID()) {
		return errors.New("invalid YOOKASSA_SHOP_ID")
	}
	live := mode == "yookassa_live"
	if role == "worker" {
		prefix := "test_"
		if live {
			prefix = "live_"
		}
		key := os.Getenv("YOOKASSA_SECRET_KEY")
		if !strings.HasPrefix(key, prefix) || len(key) <= len(prefix) {
			return errors.New("missing or incompatible YooKassa key")
		}
		return nil
	}
	base, err := url.Parse(os.Getenv("PUBLIC_BASE_URL"))
	if err != nil || base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || (base.Path != "" && base.Path != "/") || (base.Scheme != "https" && !(base.Scheme == "http" && !live && (base.Hostname() == "localhost" || base.Hostname() == "127.0.0.1"))) {
		return errors.New("set PUBLIC_BASE_URL to the shop HTTPS origin")
	}
	vat, err := strconv.Atoi(os.Getenv("YOOKASSA_VAT_CODE"))
	if err != nil || vat < 1 || vat > 12 {
		return errors.New("set YOOKASSA_VAT_CODE")
	}
	switch os.Getenv("YOOKASSA_PAYMENT_MODE") {
	case "full_payment", "full_prepayment":
	default:
		return errors.New("set YOOKASSA_PAYMENT_MODE")
	}
	if live && (os.Getenv("DEMO_PHONE_CODES") != "0" || !strings.HasPrefix(os.Getenv("SMS_GATEWAY_URL"), "https://") || os.Getenv("SMS_GATEWAY_TOKEN") == "") {
		return errors.New("live requires real SMS verification")
	}
	return nil
}

type money struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

func rub(n int64) money { return money{fmt.Sprintf("%d.%02d", n/100, n%100), "RUB"} }

type fiscalLine struct {
	Description string `json:"description"`
	Quantity    string `json:"quantity"`
	Amount      money  `json:"amount"`
	VAT         int    `json:"vat_code"`
	Mode        string `json:"payment_mode"`
	Subject     string `json:"payment_subject"`
}

func newLine(name string, price int64, qty int) fiscalLine {
	vat, _ := strconv.Atoi(os.Getenv("YOOKASSA_VAT_CODE"))
	return fiscalLine{name, strconv.Itoa(qty), rub(price), vat, os.Getenv("YOOKASSA_PAYMENT_MODE"), "commodity"}
}
func yooMethod(method string) string {
	if method == "card" {
		return "bank_card"
	}
	return method
}
func paymentRequest(id string, amount int64, method, email string, items []fiscalLine) ([]byte, error) {
	return json.Marshal(map[string]any{
		"amount": rub(amount), "capture": true,
		"payment_method_data": map[string]string{"type": yooMethod(method)},
		"confirmation":        map[string]string{"type": "redirect", "return_url": strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/") + "/checkout?result=" + id},
		"description":         "Заказ Контур " + id,
		"metadata":            map[string]string{"payment_id": id},
		"receipt":             map[string]any{"customer": map[string]string{"email": email}, "items": items},
	})
}

type yooResult struct {
	ID, Status string
	Test       *bool
	Paid       bool
	Amount     money
	Metadata   struct {
		PaymentID string `json:"payment_id"`
	}
	Method       struct{ Type string } `json:"payment_method"`
	Confirmation struct {
		URL string `json:"confirmation_url"`
	}
	Registration string `json:"receipt_registration"`
}

var yooClient = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var remoteID = regexp.MustCompile("^[a-zA-Z0-9-]{1,64}$")

func fetchYoo(ctx context.Context, client *http.Client, p payment, payload []byte) (yooResult, error) {
	var result yooResult
	endpoint := "https://api.yookassa.ru/v3/payments"
	method := "POST"
	if p.ProviderID != "" {
		if !remoteID.MatchString(p.ProviderID) {
			return result, errors.New("invalid payment ID")
		}
		method = "GET"
		endpoint += "/" + p.ProviderID
		payload = nil
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(payload))
	if err != nil {
		return result, err
	}
	req.SetBasicAuth(shopID(), os.Getenv("YOOKASSA_SECRET_KEY"))
	if method == "POST" {
		req.Header.Set("Idempotence-Key", providerKey(p.ID))
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return result, errors.New("YooKassa unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return result, fmt.Errorf("YooKassa HTTP %d", resp.StatusCode)
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&result); err != nil {
		return result, errors.New("invalid YooKassa JSON")
	}
	if !remoteID.MatchString(result.ID) || (p.ProviderID != "" && result.ID != p.ProviderID) || result.Metadata.PaymentID != p.ID || result.Amount != rub(p.Amount) || p.Currency != "RUB" || result.Test == nil || *result.Test != (p.Gateway == "yookassa_test") || result.Method.Type != yooMethod(p.Method) {
		return result, errors.New("YooKassa payment mismatch")
	}
	switch result.Status {
	case "succeeded":
		if !result.Paid {
			return result, errors.New("unpaid success")
		}
	case "canceled":
		if result.Paid {
			return result, errors.New("paid cancellation")
		}
	case "pending":
		if s := result.Confirmation.URL; s != "" {
			u, err := url.Parse(s)
			if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || !trustedCheckout(u.Hostname()) {
				return result, errors.New("unexpected confirmation URL")
			}
		}
	default:
		return result, errors.New("unexpected YooKassa status")
	}
	return result, nil
}
func trustedCheckout(host string) bool {
	for _, domain := range []string{"yoomoney.ru", "yookassa.ru"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

// Only the first phase can POST. Once a remote ID is known all retries are GETs.
func processYoo(ctx context.Context, tx pgx.Tx, p payment) error {
	var body []byte
	var shop string
	var failures int
	var expired bool
	err := tx.QueryRow(ctx, "SELECT gateway_request,shop_id,gateway_errors,created_at<now()-interval '23 hours' FROM payments WHERE id=$1", p.ID).Scan(&body, &shop, &failures, &expired)
	if err != nil {
		return err
	}
	paidAlready := p.Status == "succeeded"
	delay := time.Duration(0)
	if p.Gateway != gateway() || shop != shopID() || len(body) == 0 || (expired && p.ProviderID == "") {
		p.Status = "review"
		err = errors.New("gateway changed or creation retry window expired")
	} else {
		p.Attempts++
		var r yooResult
		r, err = fetchYoo(ctx, yooClient, p, body)
		if err != nil {
			failures++
			p.Status = "retry"
			delay = retryDelay(failures)
			if failures >= 8 {
				p.Status = "review"
				delay = 0
			}
		} else {
			failures = 0
			p.ProviderID = r.ID
			p.Registration = r.Registration
			switch r.Status {
			case "succeeded":
				p.Status = "succeeded"
			case "canceled":
				p.Status = "failed"
			case "pending":
				p.Status = "pending"
				if r.Confirmation.URL != "" {
					p.ConfirmationURL = r.Confirmation.URL
				}
				delay = 5 * time.Second
				if p.Attempts > 24 {
					delay = 30 * time.Second
				}
				if expired {
					p.Status = "review"
					delay = 0
				}
			}
		}
	}
	// A receipt lookup must never undo a confirmed payment.
	if paidAlready && p.Status != "succeeded" {
		p.Status = "succeeded"
		p.Registration = "pending"
		delay = 0
	}
	if p.Status == "succeeded" && p.Registration == "pending" && !expired && failures < 8 && shop == shopID() && gateway() == p.Gateway {
		delay = 30 * time.Second
	}
	if p.Status == "succeeded" && p.Registration != "succeeded" && delay == 0 {
		slog.Warn("Check fiscal receipt in YooKassa", "payment_id", p.ID, "registration", p.Registration)
	}
	if terminal(p.Status) {
		p.ConfirmationURL = ""
	}
	last := ""
	if err != nil {
		last = err.Error()
		slog.Warn("YooKassa processing", "payment_id", p.ID, "error", last)
	}
	_, err = tx.Exec(ctx, `UPDATE payments SET status=$2,attempts=$3,provider_id=$4,last_error=$5,confirmation_url=$6,registration=$7,gateway_errors=$8,updated_at=now() WHERE id=$1`, p.ID, p.Status, p.Attempts, p.ProviderID, last, p.ConfirmationURL, p.Registration, failures)
	if err != nil {
		return err
	}
	if delay > 0 {
		_, err = tx.Exec(ctx, `INSERT INTO outbox(payment_id,available_at) VALUES($1,$2) ON CONFLICT(payment_id) DO UPDATE SET available_at=EXCLUDED.available_at`, p.ID, time.Now().Add(delay))
		if err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return saveReceipt(p)
}
