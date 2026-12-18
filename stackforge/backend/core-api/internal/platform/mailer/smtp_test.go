package mailer

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeSMTPServer — минимальный SMTP-собеседник для одного соединения:
// достаточно команд, чтобы net/smtp.Client (клиент из smtp.go) успешно
// прошёл EHLO/MAIL FROM/RCPT TO/DATA/QUIT. STARTTLS/AUTH сознательно не
// эмулируются здесь — это код stdlib net/smtp, а не наш; важно проверить,
// что smtpMailer.Send правильно ведёт диалог и формирует письмо.
func fakeSMTPServer(t *testing.T) (addr string, received chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("запуск фейкового SMTP-сервера: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	received = make(chan string, 1)

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		r := bufio.NewReader(conn)
		w := conn

		write := func(s string) { _, _ = w.Write([]byte(s)) }

		write("220 fake.smtp ESMTP\r\n")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			cmd := strings.ToUpper(line)

			switch {
			case strings.HasPrefix(cmd, "EHLO"):
				write("250-fake.smtp greets you\r\n250 8BITMIME\r\n")
			case strings.HasPrefix(cmd, "MAIL FROM"):
				write("250 OK\r\n")
			case strings.HasPrefix(cmd, "RCPT TO"):
				write("250 OK\r\n")
			case cmd == "DATA":
				write("354 End data with <CR><LF>.<CR><LF>\r\n")
				var body strings.Builder
				for {
					dataLine, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if strings.TrimRight(dataLine, "\r\n") == "." {
						break
					}
					body.WriteString(dataLine)
				}
				received <- body.String()
				write("250 OK: queued\r\n")
			case cmd == "QUIT":
				write("221 Bye\r\n")
				return
			default:
				write("500 command not recognized\r\n")
			}
		}
	}()

	return ln.Addr().String(), received
}

func TestSMTPMailerSend(t *testing.T) {
	addr, received := fakeSMTPServer(t)
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("разбор адреса фейкового сервера: %v", err)
	}

	m := New(Config{Host: host, Port: port, From: "StackForge <no-reply@stackforge.example>"})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := m.Send(ctx, "student@example.com", "Приглашение на курс", Message{Text: "Перейдите по ссылке: https://example.com/invite/abc", HTML: "<p>Перейдите</p>"}); err != nil {
		t.Fatalf("Send() вернул ошибку: %v", err)
	}

	var body string
	select {
	case body = <-received:
	case <-time.After(2 * time.Second):
		t.Fatal("фейковый сервер не получил DATA")
	}

	if !strings.Contains(body, "To: student@example.com") {
		t.Errorf("письмо не содержит корректный To: %q", body)
	}
	if !strings.Contains(body, "From: StackForge <no-reply@stackforge.example>") {
		t.Errorf("письмо не содержит корректный From: %q", body)
	}
	// Тема — не в чистом виде (кириллица кодируется MIME Q-encoding), но
	// сам факт наличия заголовка Subject с закодированным значением обязан
	// присутствовать.
	if !strings.Contains(body, "Subject: =?UTF-8?q?") {
		t.Errorf("тема письма не закодирована как MIME Q-encoding: %q", body)
	}
	if !strings.Contains(body, "Перейдите по ссылке: https://example.com/invite/abc") {
		t.Errorf("письмо не содержит тело: %q", body)
	}
}

func TestSMTPMailerNotConfigured(t *testing.T) {
	m := New(Config{})
	err := m.Send(context.Background(), "student@example.com", "тема", Message{Text: "тело"})
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("ожидали ErrNotConfigured, получили: %v", err)
	}
}
