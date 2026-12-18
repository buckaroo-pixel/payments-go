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
	"os"
	"time"

	"github.com/jackc/pgx/v5"
)

type chargeRequest struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}
type chargeResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func providerKey(paymentID string) string { return "payment:" + paymentID }
func callProvider(ctx context.Context, p payment) (chargeResponse, error) {
	var result chargeResponse
	body, err := json.Marshal(chargeRequest{p.Amount, p.Currency})
	if err != nil {
		return result, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", os.Getenv("PROVIDER_URL"), bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", providerKey(p.ID))
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 && resp.StatusCode != 402 {
		return result, fmt.Errorf("provider HTTP %d: result unknown", resp.StatusCode)
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&result); err != nil {
		return result, err
	}
	if result.ID == "" {
		return result, fmt.Errorf("missing provider ID")
	}
	if (resp.StatusCode == 200 && result.Status == "succeeded") || (resp.StatusCode == 402 && result.Status == "declined") {
		return result, nil
	}
	return result, fmt.Errorf("unexpected provider result")
}
func (a *app) process(paymentID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	// Intentionally keep a row lock during the bounded HTTP call: simplest demo.
	p, err := readPayment(tx.QueryRow(ctx, "SELECT "+columns+" FROM payments WHERE id=$1 FOR UPDATE", paymentID))
	if errors.Is(err, pgx.ErrNoRows) {
		slog.Error("unknown payment in queue", "payment_id", paymentID)
		return nil
	}
	if err != nil {
		return err
	}
	if p.Status == "awaiting_sbp" {
		return nil
	}
	if terminal(p.Status) && !(p.Gateway != "mock" && p.Status == "succeeded" && p.Registration == "pending" && p.ProviderID != "") {
		return saveReceipt(p)
	}
	// Duplicate deliveries must not bypass the retry delay.
	var waiting bool
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM outbox WHERE payment_id=$1 AND available_at>now())", p.ID).Scan(&waiting)
	if err != nil {
		return err
	}
	if waiting {
		return nil
	}
	if p.Gateway != "mock" {
		return processYoo(ctx, tx, p)
	}
	p.Attempts++
	result, callErr := callProvider(ctx, p)
	lastError := ""
	if callErr == nil {
		p.Status = "succeeded"
		if result.Status == "declined" {
			p.Status = "failed"
		}
		p.ProviderID = result.ID
	} else {
		p.Status = "retry"
		lastError = callErr.Error()
		if p.Attempts >= 5 {
			p.Status = "review"
		} // Unknown is never claimed to be a decline.
		slog.Warn("provider result unknown", "payment_id", p.ID, "attempt", p.Attempts, "error", callErr)
	}
	_, err = tx.Exec(ctx, `UPDATE payments SET status=$2,attempts=$3,provider_id=$4,last_error=$5,updated_at=now() WHERE id=$1`, p.ID, p.Status, p.Attempts, p.ProviderID, lastError)
	if err != nil {
		return err
	}
	if p.Status == "retry" {
		_, err = tx.Exec(ctx, `INSERT INTO outbox(payment_id,available_at) VALUES($1,$2) ON CONFLICT(payment_id) DO UPDATE SET available_at=EXCLUDED.available_at`, p.ID, time.Now().Add(retryDelay(p.Attempts)))
		if err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if err = saveReceipt(p); err != nil {
		return err
	}
	slog.Info("payment processed", "payment_id", p.ID, "status", p.Status, "attempt", p.Attempts)
	return nil
}
