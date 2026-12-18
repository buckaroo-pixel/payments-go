package main

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/skip2/go-qrcode"
)

//go:embed sbp.html
var sbpHTML string

func sbpPage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_, _ = w.Write([]byte(sbpHTML))
}

func (a *app) sbpQR(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	p, err := readPayment(a.db.QueryRow(ctx, "SELECT "+columns+" FROM payments WHERE id=$1", r.PathValue("id")))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (p.Gateway != "mock" || p.Status != "awaiting_sbp")) {
		problem(w, 404, "QR code not available")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	base := &url.URL{Scheme: "http", Host: r.Host}
	if r.TLS != nil {
		base.Scheme = "https"
	}
	if configured := os.Getenv("PUBLIC_BASE_URL"); configured != "" {
		base, err = url.Parse(configured)
		if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
			problem(w, 503, "invalid public base URL")
			return
		}
	}
	png, err := qrcode.Encode(base.JoinPath("sbp", p.ID).String(), qrcode.Medium, 256)
	if err != nil {
		a.internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

func (a *app) confirmSBP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer tx.Rollback(context.Background())
	paymentID := r.PathValue("id")
	tag, err := tx.Exec(ctx, "UPDATE payments SET sbp_confirmed=true, updated_at=now() WHERE id=$1 AND gateway='mock' AND method='sbp' AND NOT sbp_confirmed", paymentID)
	if err != nil {
		a.internal(w, err)
		return
	}
	if tag.RowsAffected() == 1 {
		if _, err := tx.Exec(ctx, "INSERT INTO outbox(payment_id) VALUES($1)", paymentID); err != nil {
			a.internal(w, err)
			return
		}
	}
	p, err := readPayment(tx.QueryRow(ctx, "SELECT "+columns+" FROM payments WHERE id=$1", paymentID))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (p.Gateway != "mock" || p.Method != "sbp")) {
		problem(w, 404, "SBP payment not found")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 202, p)
}
