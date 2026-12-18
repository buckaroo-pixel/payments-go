package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

func (a *app) createPayment(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	key := r.Header.Get("Idempotency-Key")
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		problem(w, 400, "Idempotency-Key required, maximum 128 bytes")
		return
	}
	var body struct {
		OrderID        string         `json:"order_id"`
		ShopOrder      bool           `json:"shop_order"`
		Items          map[string]int `json:"items"`
		Method         string         `json:"method"`
		ReceiptEmail   string         `json:"receipt_email"`
		Phone          string         `json:"phone"`
		PhoneChallenge string         `json:"phone_challenge"`
		PhoneCode      string         `json:"phone_code"`
		CaptchaToken   string         `json:"captcha_token"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil || len(body.OrderID) > 128 || (body.OrderID == "" && len(body.Items) == 0) {
		problem(w, 400, "expected order_id")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		problem(w, 400, "expected one JSON object")
		return
	}
	if gateway() != "mock" && !body.ShopOrder {
		problem(w, 400, "shop_order required for YooKassa")
		return
	}
	if body.Items != nil && (!body.ShopOrder || body.OrderID != "" || len(body.Items) == 0) {
		problem(w, 400, "expected cart items or a single order")
		return
	}
	if body.ShopOrder {
		if body.Items == nil {
			body.Items = map[string]int{body.OrderID: 1}
		}
		for product, quantity := range body.Items {
			if !isShopProduct(product) {
				problem(w, 404, "product not found")
				return
			}
			if quantity < 1 || quantity > 99 {
				problem(w, 400, "quantity must be between 1 and 99")
				return
			}
		}
	}
	if body.Method == "" {
		body.Method = "card"
	}
	if body.Method != "card" && body.Method != "sbp" {
		problem(w, 400, "unknown payment method")
		return
	}
	body.ReceiptEmail = strings.TrimSpace(body.ReceiptEmail)
	if body.ShopOrder || body.ReceiptEmail != "" || body.Method == "sbp" {
		address, err := mail.ParseAddress(body.ReceiptEmail)
		if err != nil || len(body.ReceiptEmail) > 254 || address.Address != body.ReceiptEmail ||
			strings.ContainsAny(body.ReceiptEmail, "\r\n") {
			problem(w, 400, "invalid receipt email")
			return
		}
	}
	// Redis reduces duplicate work. PostgreSQL constraints enforce correctness.
	lockKey, token := "payment-request:"+key, id()
	ok, err := a.redis.SetNX(ctx, lockKey, token, 10*time.Second).Result()
	if err != nil {
		a.internal(w, err)
		return
	}
	if !ok {
		w.Header().Set("Retry-After", "1")
		problem(w, 409, "request in progress; retry with the same key")
		return
	}
	defer func() {
		releaseCtx, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		_, err := a.redis.Eval(releaseCtx, `if redis.call('get',KEYS[1]) == ARGV[1] then return redis.call('del',KEYS[1]) else return 0 end`, []string{lockKey}, token).Result()
		if err != nil {
			slog.Warn("lock release failed", "error", err)
		}
	}()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback(context.Background())
	var existing bool
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM payments WHERE idem_key=$1 OR (NOT $3 AND order_id=$2))", key, body.OrderID, body.ShopOrder).Scan(&existing)
	if err != nil {
		a.internal(w, err)
		return
	}
	if existing {
		problem(w, 409, "order or idempotency key already used")
		return
	}
	_, err = a.redis.GetDel(ctx, "verified:"+body.CaptchaToken).Result()
	if errors.Is(err, redis.Nil) {
		problem(w, 422, "invalid or expired captcha")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if body.ShopOrder || strings.HasPrefix(body.OrderID, "sf-") || body.Method == "sbp" {
		ok, err := a.verifyPhoneCode(ctx, body.PhoneChallenge, normalizePhone(body.Phone), body.PhoneCode)
		if err != nil {
			a.internal(w, err)
			return
		}
		if !ok {
			problem(w, 422, "invalid or expired phone code")
			return
		}
	}
	var lines []fiscalLine
	var amount int64
	var currency string
	items := body.Items
	if !body.ShopOrder {
		items = map[string]int{body.OrderID: 1}
	}
	for product, quantity := range items {
		var price int64
		var itemCurrency string
		err = tx.QueryRow(ctx, "SELECT amount,currency FROM orders WHERE id=$1 FOR SHARE", product).Scan(&price, &itemCurrency)
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 404, "order not found")
			return
		}
		if err != nil {
			a.internal(w, err)
			return
		}
		if currency != "" && currency != itemCurrency {
			problem(w, 400, "cart must use a single currency")
			return
		}
		if gateway() != "mock" {
			name := ""
			for _, c := range catalog {
				if c.ID == product && c.Price*100 == price {
					name = c.Name
					break
				}
			}
			if name == "" || itemCurrency != "RUB" {
				problem(w, 400, "invalid catalog item or price")
				return
			}
			lines = append(lines, newLine(name, price, quantity))
		}
		currency = itemCurrency
		amount += price * int64(quantity)
	}
	orderID := body.OrderID
	if body.ShopOrder {
		orderID = "shop-" + id()
		if _, err := tx.Exec(ctx, "INSERT INTO orders(id,amount,currency) VALUES($1,$2,$3)", orderID, amount, currency); err != nil {
			a.internal(w, err)
			return
		}
	}
	newID := id()
	var payload []byte
	if gateway() != "mock" {
		payload, err = paymentRequest(newID, amount, body.Method, body.ReceiptEmail, lines)
		if err != nil {
			a.internal(w, err)
			return
		}
	}
	tag, err := tx.Exec(ctx, `INSERT INTO payments(id,order_id,idem_key,amount,currency,method,receipt_email,gateway,shop_id,gateway_request) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT DO NOTHING`, newID, orderID, key, amount, currency, body.Method, body.ReceiptEmail, gateway(), shopID(), payload)
	if err != nil {
		a.internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		// Includes races after Redis TTL expiry and a different key for the same order.
		problem(w, 409, "order already has a payment or key belongs to another order")
		return
	}
	if body.Method != "sbp" || gateway() != "mock" {
		if _, err := tx.Exec(ctx, "INSERT INTO outbox(payment_id) VALUES($1)", newID); err != nil {
			a.internal(w, err)
			return
		}
	}
	p, err := readPayment(tx.QueryRow(ctx, "SELECT "+columns+" FROM payments WHERE id=$1", newID))
	if err != nil {
		a.internal(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		a.internal(w, err)
		return
	}
	slog.Info("payment accepted", "payment_id", p.ID, "order_id", p.OrderID)
	reply(w, 202, p)
}
func (a *app) getPayment(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	p, err := readPayment(a.db.QueryRow(ctx, "SELECT "+columns+" FROM payments WHERE id=$1", r.PathValue("id")))
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "payment not found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, p)
}
func (a *app) metrics(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	rows, err := a.db.Query(ctx, "SELECT status,count(*) FROM payments GROUP BY status")
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	result := "# TYPE payments_by_status gauge\n"
	for rows.Next() {
		var s string
		var n int64
		if err = rows.Scan(&s, &n); err != nil {
			a.internal(w, err)
			return
		}
		result += fmt.Sprintf("payments_by_status{status=%q} %d\n", s, n)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	var oldest float64
	var retries int64
	err = a.db.QueryRow(ctx, `SELECT COALESCE(max(EXTRACT(EPOCH FROM (now()-created_at))) FILTER (WHERE status IN ('pending','retry')),0), COALESCE(sum(GREATEST(attempts-1,0)) FILTER (WHERE gateway='mock'),0) FROM payments`).Scan(&oldest, &retries)
	if err != nil {
		a.internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "%s# TYPE payments_oldest_pending_seconds gauge\npayments_oldest_pending_seconds %f\n# TYPE payments_retries gauge\npayments_retries %d\n", result, oldest, retries)
}
