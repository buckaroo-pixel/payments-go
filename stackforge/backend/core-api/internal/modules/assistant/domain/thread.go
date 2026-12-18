// Package domain — агрегаты Stacky: тред (именованный диалог пользователя
// с ассистентом) и сообщение в нём (domain/message.go). Stacky — общий
// обучающий тьютор платформы, НЕ привязан к конкретной задаче/уроку/курсу —
// у треда поэтому нет ни task_id, ни course_id.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// defaultTitle — заголовок нового треда до первого сообщения; после первого
// сообщения меняется автоматически (см. AutoTitle), дальше — только вручную
// (Rename).
const defaultTitle = "Новый чат"

// maxTitleRunes — предел ручного переименования (Rename); автозаголовок
// (AutoTitle) обрезает текст короче этого сам.
const maxTitleRunes = 100

type Thread struct {
	id        int64
	userID    int64
	title     string
	pinned    bool
	createdAt time.Time
	updatedAt time.Time
}

// NewThread — новый тред с дефолтным заголовком; ничего пользовательского
// на вход не принимает, поэтому инвариантов для проверки нет.
func NewThread(userID int64) *Thread {
	return &Thread{userID: userID, title: defaultTitle}
}

// HydrateThread — реконструкция из БД, инварианты не перепроверяются.
func HydrateThread(id, userID int64, title string, pinned bool, createdAt, updatedAt time.Time) *Thread {
	return &Thread{id: id, userID: userID, title: title, pinned: pinned, createdAt: createdAt, updatedAt: updatedAt}
}

func (t *Thread) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	t.id, t.createdAt, t.updatedAt = id, createdAt, updatedAt
}

// Rename — ручное переименование треда владельцем; 1..100 символов.
func (t *Thread) Rename(title string) error {
	title = strings.TrimSpace(title)
	if n := utf8.RuneCountInString(title); n == 0 || n > maxTitleRunes {
		return apperr.Invalid("название треда — от 1 до 100 символов")
	}
	t.title = title
	return nil
}

// AutoTitle — заголовок треда из текста первого сообщения (обрезка, без
// отдельного вызова LLM на титулирование — дёшево и достаточно). Command
// вызывает это только когда в треде ещё не было сообщений; домен сам этого
// не проверяет — ему не видна история.
func (t *Thread) AutoTitle(firstMessageText string) {
	text := strings.Join(strings.Fields(firstMessageText), " ") // схлопнуть пробелы/переносы строк
	const maxAutoTitleRunes = 40
	runes := []rune(text)
	if len(runes) > maxAutoTitleRunes {
		text = string(runes[:maxAutoTitleRunes]) + "…"
	}
	if text == "" {
		return
	}
	t.title = text
}

// SetPinned — закрепить/открепить тред (итоговое состояние, не переключатель:
// повтор запроса ничего не меняет). Активностью не считается — updated_at
// не трогаем.
func (t *Thread) SetPinned(pinned bool) { t.pinned = pinned }

// Touch — обновление updated_at на каждое сообщение треда: двигает тред в
// начало списка (см. assistant_threads_user_updated_idx).
func (t *Thread) Touch(now time.Time) { t.updatedAt = now }

// IsUntitled — заголовок ещё дефолтный: AutoTitle применяется только до
// первого сообщения, Rename его один раз снимает навсегда.
func (t *Thread) IsUntitled() bool { return t.title == defaultTitle }

func (t *Thread) ID() int64            { return t.id }
func (t *Thread) UserID() int64        { return t.userID }
func (t *Thread) Title() string        { return t.title }
func (t *Thread) Pinned() bool         { return t.pinned }
func (t *Thread) CreatedAt() time.Time { return t.createdAt }
func (t *Thread) UpdatedAt() time.Time { return t.updatedAt }
