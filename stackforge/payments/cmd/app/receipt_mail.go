package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (a *app) migrateCheckout(ctx context.Context) error {
	_, err := a.db.Exec(ctx, `
		ALTER TABLE payments
			ADD COLUMN IF NOT EXISTS gateway text NOT NULL DEFAULT 'mock',
 ADD COLUMN IF NOT EXISTS shop_id text NOT NULL DEFAULT '',
 ADD COLUMN IF NOT EXISTS gateway_request bytea,
 ADD COLUMN IF NOT EXISTS confirmation_url text NOT NULL DEFAULT '',
 ADD COLUMN IF NOT EXISTS registration text NOT NULL DEFAULT '',
 ADD COLUMN IF NOT EXISTS gateway_errors integer NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS method text NOT NULL DEFAULT 'card',
			ADD COLUMN IF NOT EXISTS sbp_confirmed boolean NOT NULL DEFAULT false,
			ADD COLUMN IF NOT EXISTS receipt_email text NOT NULL DEFAULT '',
			ADD COLUMN IF NOT EXISTS receipt_sent boolean NOT NULL DEFAULT false,
			ADD COLUMN IF NOT EXISTS receipt_retry_at timestamptz NOT NULL DEFAULT now();
		CREATE INDEX IF NOT EXISTS payments_pending_receipt ON payments (receipt_retry_at)
			WHERE status='succeeded' AND receipt_email<>'' AND NOT receipt_sent;
	`)
	return err
}

func (a *app) receiptMailLoop() {
	for {
		found, err := a.sendNextReceipt()
		if err != nil {
			slog.Warn("receipt mail processing failed", "error", err)
		}
		if err != nil || !found {
			time.Sleep(2 * time.Second)
		}
	}
}

func (a *app) sendNextReceipt() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	var p payment
	var recipient string
	err = tx.QueryRow(ctx, `
		SELECT id, order_id, amount, currency, method, gateway, receipt_email, created_at FROM payments
		WHERE status='succeeded' AND receipt_email<>'' AND NOT receipt_sent AND receipt_retry_at<=now()
		ORDER BY receipt_retry_at LIMIT 1 FOR UPDATE SKIP LOCKED
	`).Scan(&p.ID, &p.OrderID, &p.Amount, &p.Currency, &p.Method, &p.Gateway, &recipient, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := sendReceiptMail(ctx, p, recipient); err != nil {
		slog.Warn("receipt SMTP delivery will be retried", "payment_id", p.ID)
		_, err = tx.Exec(ctx, "UPDATE payments SET receipt_retry_at=now()+interval '1 minute' WHERE id=$1", p.ID)
		if err != nil {
			return false, err
		}
	} else if _, err := tx.Exec(ctx, "UPDATE payments SET receipt_sent=true WHERE id=$1", p.ID); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func sendReceiptMail(ctx context.Context, p payment, recipient string) error {
	p.Status = "succeeded"
	if err := saveReceipt(p); err != nil {
		return err
	}
	raw, err := os.ReadFile(receiptPath(p))
	if err != nil {
		return err
	}
	var body bytes.Buffer
	msg := multipart.NewWriter(&body)
	part, err := msg.CreatePart(textproto.MIMEHeader{"Content-Type": {"text/plain; charset=UTF-8"}, "Content-Transfer-Encoding": {"8bit"}})
	if err != nil {
		return err
	}
	fmt.Fprintf(part, "%s. Подтверждение оплаты в PDF прикреплено к письму.\r\nПлатёж: %s\r\nСумма: %d.%02d %s\r\n", p.paymentLabel(), p.ID, p.Amount/100, p.Amount%100, p.Currency)
	part, err = msg.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/pdf"}, "Content-Disposition": {"attachment; filename=\"receipt-" + p.ID + ".pdf\""}, "Content-Transfer-Encoding": {"base64"}})
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	for len(encoded) > 0 {
		n := min(76, len(encoded))
		fmt.Fprintf(part, "%s\r\n", encoded[:n])
		encoded = encoded[n:]
	}
	if err := msg.Close(); err != nil {
		return err
	}
	addr, from := os.Getenv("SMTP_ADDR"), os.Getenv("SMTP_FROM")
	sender, err := mail.ParseAddress(from)
	if err != nil || sender.Address != from || strings.ContainsAny(from, "\r\n") {
		return errors.New("invalid SMTP_FROM")
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	security := os.Getenv("SMTP_SECURITY")
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(7 * time.Second)); err != nil {
		return err
	}
	if security == "tls" {
		conn = tls.Client(conn, tlsConfig)
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	switch security {
	case "tls":
	case "local":
		if addr != "mailpit:1025" {
			return errors.New("local SMTP is reserved for Mailpit")
		}
	case "", "starttls":
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	default:
		return errors.New("invalid SMTP_SECURITY")
	}
	if username := os.Getenv("SMTP_USERNAME"); username != "" {
		if err := client.Auth(smtp.PlainAuth("", username, os.Getenv("SMTP_PASSWORD"), host)); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(recipient); err != nil {
		return err
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(data, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"%s\"\r\n\r\n%s",
		from, recipient, mime.QEncoding.Encode("UTF-8", "Подтверждение оплаты"), time.Now().Format(time.RFC1123Z),
		p.ID, strings.SplitN(from, "@", 2)[1], msg.Boundary(), body.String())
	if err != nil {
		return err
	}
	return data.Close()
}
