package domain

import (
	"time"
	_ "time/tzdata" // часовые пояса нужны и в минимальном образе без системной базы
)

// EmailMode — как приходят письма-уведомления: каждое сразу или одним дайджестом в день.
type EmailMode string

const (
	ModeInstant EmailMode = "instant"
	ModeDaily   EmailMode = "daily"
)

// DefaultTimezone — пояс, пока человек не выбрал свой (браузер присылает его при
// сохранении режима).
const DefaultTimezone = "Europe/Moscow"

// DigestHour — во сколько по местному времени уходит дайджест.
const DigestHour = 8

// EmailSettings — режим почты и пояс пользователя.
type EmailSettings struct {
	Mode     EmailMode
	Timezone string
}

// DefaultEmailSettings — значения, пока пользователь ничего не менял.
func DefaultEmailSettings() EmailSettings {
	return EmailSettings{Mode: ModeInstant, Timezone: DefaultTimezone}
}

// ValidMode — известный режим.
func ValidMode(m string) bool { return EmailMode(m) == ModeInstant || EmailMode(m) == ModeDaily }

// ValidTimezone — название пояса из базы IANA («Europe/Moscow»).
func ValidTimezone(tz string) bool {
	if tz == "" || tz == "Local" {
		return false
	}
	_, err := time.LoadLocation(tz)
	return err == nil
}

// Transactional — уведомление-квитанция, которое всегда уходит сразу, даже в режиме
// дайджеста: оплату ждут здесь и сейчас, а не завтра утром.
func Transactional(kind string) bool { return kind == "purchase" }

// NextDigestTime — ближайшее после now время отправки дайджеста (DigestHour по местному
// времени пояса tz); неизвестный пояс заменяется поясом по умолчанию.
func NextDigestTime(now time.Time, tz string) time.Time {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc, _ = time.LoadLocation(DefaultTimezone)
	}
	local := now.In(loc)
	t := time.Date(local.Year(), local.Month(), local.Day(), DigestHour, 0, 0, 0, loc)
	if !t.After(now) {
		t = time.Date(local.Year(), local.Month(), local.Day()+1, DigestHour, 0, 0, 0, loc)
	}
	return t.UTC()
}

// DigestItem — одно накопленное уведомление дайджеста.
type DigestItem struct {
	ID        int64
	Kind      string
	Title     string
	Body      string
	Link      *string
	CreatedAt time.Time
}

// DigestDue — «пора отправить дайджест пользователю» (его публикует планировщик в
// назначенное время).
type DigestDue struct {
	UserID int64     `json:"user_id"`
	At     time.Time `json:"at"`
}

func (DigestDue) Name() string { return "notifications.DigestDue" }
