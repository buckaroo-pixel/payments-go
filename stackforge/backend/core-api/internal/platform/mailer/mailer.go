// Package mailer — отправка email через внешний SMTP-сервер. Единственный
// сегодняшний потребитель — приглашения на курс (см. internal/invites,
// cmd/core-api/main.go, subscribeInviteEmails), но контракт не завязан на
// это: любой домен, которому в будущем понадобится письмо, зависит от
// Mailer, а не от internal/mailer/smtp.go напрямую.
package mailer

import (
	"context"
	"errors"
)

// ErrNotConfigured — SMTP_HOST не задан. Это не поломка: до момента, пока
// реальный SMTP не подключат через ENV (см. .env.example), сервис обязан
// продолжать работать без доставки писем, а не падать при старте —
// подключение SMTP осознанно отложено на будущее.
var ErrNotConfigured = errors.New("SMTP не настроен")

// Mailer — контракт отправки одного письма. from берётся из конфигурации
// самого Mailer (SMTP_FROM), не передаётся вызывающим — единая точка
// правды для адреса отправителя.
type Mailer interface {
	Send(ctx context.Context, to, subject string, msg Message) error
}

// configurable — необязательная возможность Mailer: сообщить, подключена ли отправка.
type configurable interface{ Configured() bool }

// IsConfigured — подключён ли SMTP (SMTP_HOST задан). Реализации без этой
// возможности считаются подключёнными.
func IsConfigured(m Mailer) bool {
	if c, ok := m.(configurable); ok {
		return c.Configured()
	}
	return m != nil
}
