package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed checkout.html
var checkoutHTML string

//go:embed shop.html
var shopHTML string

//go:embed shop.png
var shopImage []byte

//go:embed catalog-photos.png
var catalogPhotos []byte

func storefront(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = storefrontTemplate.Execute(w, catalog)
}

func storefrontImage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(shopImage)
}

func catalogImage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(catalogPhotos)
}

func checkout(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = checkoutTemplate.Execute(w, catalog)
}

func (a *app) captcha(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	left, right, token := rand.IntN(40)+10, rand.IntN(9)+1, id()
	if err := a.redis.Set(ctx, "captcha:"+token, strconv.Itoa(left+right), 3*time.Minute).Err(); err != nil {
		a.internal(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, map[string]any{"id": token, "left": left, "right": right})
}

func receiptPath(p payment) string {
	dir := os.Getenv("RECEIPTS_DIR")
	if dir == "" {
		dir = "receipts"
	}
	return filepath.Join(dir, p.ID+".json")
}

func saveReceipt(p payment) error {
	if p.Status != "succeeded" {
		return nil
	}
	path := receiptPath(p)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".receipt-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	p.ReceiptEmailStatus = ""
	writeErr := encoder.Encode(p)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (a *app) receipt(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	p, err := readPayment(a.db.QueryRow(ctx, "SELECT "+columns+" FROM payments WHERE id=$1", r.PathValue("id")))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && p.Status != "succeeded") {
		problem(w, 404, "receipt not available")
		return
	}
	if err != nil {
		a.internal(w, err)
		return
	}
	if err := saveReceipt(p); err != nil {
		a.internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="receipt-`+p.ID+`.json"`)
	http.ServeFile(w, r, receiptPath(p))
}
