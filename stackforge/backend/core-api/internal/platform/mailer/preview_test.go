package mailer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Просмотр писем глазами: MAIL_PREVIEW=/tmp/mail go test -run Preview ./internal/platform/mailer/
// кладёт в каталог по HTML-файлу на каждое письмо и index.html со ссылками на
// них — открыть index.html в браузере. Без переменной тест пропускается.
func TestPreviewLetters(t *testing.T) {
	dir := os.Getenv("MAIL_PREVIEW")
	if dir == "" {
		t.Skip("MAIL_PREVIEW не задан")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const link = "https://stage.stackforge.su/verify-email?token=0a1b2c3d4e5f"
	type item struct {
		name, subject string
		msg           Message
	}
	var items []item
	add := func(name string, subject string, msg Message) { items = append(items, item{name, subject, msg}) }
	s, m := VerifyEmail(link)
	add("verify-email", s, m)
	s, m = PasswordReset(link)
	add("password-reset", s, m)
	s, m = ConfirmNewEmail(link)
	add("confirm-new-email", s, m)
	s, m = EmailChangeRequested("new@example.com")
	add("email-change-requested", s, m)
	s, m = EmailChanged("new@example.com")
	add("email-changed", s, m)
	s, m = AccountDeleted()
	add("account-deleted", s, m)
	s, m = CourseInvite("Python: основы", "https://stage.stackforge.su/invite/abc123")
	add("course-invite", s, m)

	var index strings.Builder
	index.WriteString(`<!doctype html><meta charset="utf-8"><title>Письма StackForge</title><body style="font-family:sans-serif;padding:24px"><h1>Письма StackForge</h1><ul>`)
	for _, it := range items {
		if err := os.WriteFile(filepath.Join(dir, it.name+".html"), []byte(it.msg.HTML), 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&index, `<li><a href="%s.html">%s</a> — %s</li>`, it.name, it.name, it.subject)
	}
	index.WriteString(`</ul>`)
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(index.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Письмо уходит multipart/alternative, и ни одна строка не длиннее 998 символов.
func TestBuildMessageAlternative(t *testing.T) {
	_, msg := VerifyEmail("https://x.test/verify-email?token=abc")
	raw := string(buildMessage("a@x.test", "b@x.test", "Тема", msg))
	if !strings.Contains(raw, "multipart/alternative") || !strings.Contains(raw, "text/html") || !strings.Contains(raw, "text/plain") {
		t.Fatalf("нет частей письма:\n%s", raw)
	}
	for _, line := range strings.Split(raw, "\r\n") {
		for _, l := range strings.Split(line, "\n") {
			if len(l) > 998 {
				t.Fatalf("строка длиннее 998 символов: %d", len(l))
			}
		}
	}
	if !strings.Contains(msg.Text, "https://x.test/verify-email?token=abc") {
		t.Error("ссылка должна быть и в текстовом виде")
	}
}
