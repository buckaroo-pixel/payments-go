package mailer

import (
	"context"
	"crypto/tls"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
)

// Config — параметры подключения к SMTP. Собирается один раз в
// platform/config и передаётся явно, как и остальные зависимости.
type Config struct {
	Host     string
	Port     string
	Username string
	Password string
	// From — адрес отправителя целиком, включая необязательное отображаемое
	// имя ("StackForge <no-reply@stackforge.example>" или просто email).
	From string
}

type smtpMailer struct {
	cfg Config
}

// New — stdlib net/smtp, без стороннего SDK: почта не горячий путь и не
// требует шаблонизации/трекинга открытий — усложнять клиент незачем.
func New(cfg Config) Mailer {
	return &smtpMailer{cfg: cfg}
}

// Configured — задан ли SMTP_HOST.
func (m *smtpMailer) Configured() bool { return m.cfg.Host != "" }

func (m *smtpMailer) Send(ctx context.Context, to, subject string, msg Message) error {
	if m.cfg.Host == "" {
		return ErrNotConfigured
	}

	port := m.cfg.Port
	if port == "" {
		port = "587"
	}
	addr := net.JoinHostPort(m.cfg.Host, port)

	// net/smtp не умеет отменяться посреди диалога — контекст уважаем
	// только на установлении TCP-соединения, дальше диалог короткий
	// (несколько команд) и не оправдывает более тяжёлую реализацию.
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("соединение с SMTP %s: %w", addr, err)
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		return fmt.Errorf("SMTP handshake %s: %w", addr, err)
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: m.cfg.Host}); err != nil {
			return fmt.Errorf("STARTTLS %s: %w", addr, err)
		}
	}

	if m.cfg.Username != "" {
		if ok, _ := client.Extension("AUTH"); ok {
			auth := smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)
			if err := client.Auth(auth); err != nil {
				return fmt.Errorf("авторизация на SMTP %s: %w", addr, err)
			}
		}
	}

	if err := client.Mail(m.cfg.From); err != nil {
		return fmt.Errorf("MAIL FROM: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("RCPT TO %s: %w", to, err)
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP DATA: %w", err)
	}
	if _, err := w.Write(buildMessage(m.cfg.From, to, subject, msg)); err != nil {
		_ = w.Close()
		return fmt.Errorf("запись письма: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("завершение письма: %w", err)
	}

	return client.Quit()
}

// buildMessage — тема кодируется MIME Q-encoding (в теме почти всегда
// русский текст). Письмо — multipart/alternative: текстовый и HTML-вид,
// оба UTF-8 с явным 8bit — современные relay (Gmail, SendGrid, Mailgun и т.д.)
// поддерживают 8BITMIME, лишний слой base64/quoted-printable не нужен.
func buildMessage(from, to, subject string, msg Message) []byte {
	const boundary = "stackforge-alt-7f3a9c"
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\n", from, to, mime.QEncoding.Encode("UTF-8", subject))
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)
	for _, part := range []struct{ typ, body string }{{"text/plain", msg.Text}, {"text/html", msg.HTML}} {
		if part.body == "" {
			continue
		}
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; charset=\"UTF-8\"\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", boundary, part.typ, part.body)
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return []byte(b.String())
}
