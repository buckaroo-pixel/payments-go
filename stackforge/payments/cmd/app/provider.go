package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"
)

// A mock bank: unique key and charge are committed independently of the worker.
// Tables in provider schema are never read by application business logic.
func (a *app) charge(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	key := r.Header.Get("Idempotency-Key")
	var body chargeRequest
	if key == "" || len(key) > 128 || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil || body.Amount <= 0 || body.Currency == "" {
		problem(w, 400, "invalid charge")
		return
	}
	status := "succeeded"
	// Demo order-3 has amount 9900: definitive decline, no money charged.
	if body.Amount == 9900 {
		status = "declined"
	}
	tag, err := a.db.Exec(ctx, `INSERT INTO provider.charges(idem_key,charge_id,amount,currency,status) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, key, id(), body.Amount, body.Currency, status)
	if err != nil {
		a.internal(w, err)
		return
	}
	var result chargeResponse
	var amount int64
	var currency string
	err = a.db.QueryRow(ctx, `SELECT charge_id,amount,currency,status FROM provider.charges WHERE idem_key=$1`, key).Scan(&result.ID, &amount, &currency, &result.Status)
	if err != nil {
		a.internal(w, err)
		return
	}
	if amount != body.Amount || currency != body.Currency {
		problem(w, 409, "same key with different charge parameters")
		return
	}
	// Commit already happened. Simulate an unusable response after successful debit.
	if tag.RowsAffected() == 1 && status == "succeeded" && os.Getenv("MOCK_LOST_RESPONSE") == "1" {
		problem(w, 503, "simulated lost result after debit")
		return
	}
	code := 200
	if result.Status == "declined" {
		code = 402
	}
	reply(w, code, result)
}
