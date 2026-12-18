package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type app struct {
	db    *pgxpool.Pool
	redis *redis.Client
}
type payment struct {
	CreatedAt          time.Time `json:"created_at"`
	Gateway            string    `json:"gateway"`
	ConfirmationURL    string    `json:"confirmation_url,omitempty"`
	Registration       string    `json:"receipt_registration,omitempty"`
	ID                 string    `json:"id"`
	OrderID            string    `json:"order_id"`
	Amount             int64     `json:"amount"`
	Currency           string    `json:"currency"`
	Status             string    `json:"status"`
	Attempts           int       `json:"attempts"`
	ProviderID         string    `json:"provider_id"`
	Method             string    `json:"method"`
	ReceiptEmailStatus string    `json:"receipt_email_status,omitempty"`
}

const columns = "id, order_id, amount, currency, CASE WHEN gateway='mock' AND method='sbp' AND NOT sbp_confirmed THEN 'awaiting_sbp' ELSE status END, attempts, provider_id, method, CASE WHEN receipt_email='' THEN '' WHEN receipt_sent THEN 'sent' WHEN status='succeeded' THEN 'pending' ELSE '' END,gateway,confirmation_url,registration,created_at"

type scanner interface{ Scan(...any) error }

func readPayment(row scanner) (p payment, err error) {
	err = row.Scan(&p.ID, &p.OrderID, &p.Amount, &p.Currency, &p.Status, &p.Attempts, &p.ProviderID, &p.Method, &p.ReceiptEmailStatus, &p.Gateway, &p.ConfirmationURL, &p.Registration, &p.CreatedAt)
	return
}
func id() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, code int, message string) {
	reply(w, code, map[string]string{"error": message})
}
func (a *app) internal(w http.ResponseWriter, err error) {
	slog.Error("request failed", "error", err)
	problem(w, 503, "service temporarily unavailable")
}
func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if len(os.Args) != 2 {
		panic("usage: app api|publisher|worker|provider")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		panic(err)
	}
	defer db.Close()
	if err = db.Ping(ctx); err != nil {
		panic(err)
	}
	a := &app{db: db, redis: redis.NewClient(&redis.Options{Addr: os.Getenv("REDIS_ADDR")})}
	defer a.redis.Close()
	var runErr error
	if os.Args[1] == "api" || os.Args[1] == "worker" {
		if err := validateGateway(os.Args[1]); err != nil {
			panic(err)
		}
		if err := a.migrateCheckout(ctx); err != nil {
			panic(err)
		}
	}
	switch os.Args[1] {
	case "api":
		if err := seedCatalog(ctx, db); err != nil {
			panic(err)
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /{$}", storefront)
		mux.HandleFunc("GET /shop.png", storefrontImage)
		mux.HandleFunc("GET /catalog-photos.png", catalogImage)
		mux.HandleFunc("GET /checkout", checkout)
		mux.HandleFunc("GET /course", a.courseCheckout)
		mux.HandleFunc("GET /api/captcha", a.captcha)
		mux.HandleFunc("POST /api/captcha/verify", a.verifyCaptcha)
		mux.HandleFunc("POST /api/phone-code", a.issuePhoneCode)
		mux.HandleFunc("GET /sbp/{id}", sbpPage)
		mux.HandleFunc("GET /api/payments/{id}/qr", a.sbpQR)
		mux.HandleFunc("POST /api/payments/{id}/confirm-sbp", a.confirmSBP)
		mux.HandleFunc("GET /api/payments/{id}/receipt", a.receipt)
		mux.HandleFunc("POST /api/payments", a.createPayment)
		mux.HandleFunc("GET /api/payments/{id}", a.getPayment)
		mux.HandleFunc("GET /metrics", a.metrics)
		runErr = serve(mux)
	case "provider":
		mux := http.NewServeMux()
		mux.HandleFunc("POST /charge", a.charge)
		runErr = serve(mux)
	case "publisher":
		runErr = a.publishLoop()
	case "worker":
		go a.receiptMailLoop()
		runErr = a.workLoop()
	default:
		panic("unknown mode")
	}
	if runErr != nil {
		slog.Error("process stopped; supervisor will restart it", "error", runErr)
		os.Exit(1)
	}
}
func serve(handler http.Handler) error {
	return (&http.Server{Addr: ":8080", Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe()
}
func retryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 6 {
		attempt = 6
	}
	return time.Duration(1<<uint(attempt)) * time.Second
}
func terminal(s string) bool     { return s == "succeeded" || s == "failed" || s == "review" }
func (p payment) String() string { return fmt.Sprintf("payment=%s status=%s", p.ID, p.Status) }
