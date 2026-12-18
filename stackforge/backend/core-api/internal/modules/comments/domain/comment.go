// Package domain — обсуждение задачи после её прохождения. Комментарий
// обязан ссылаться на собственный зачтённый сабмит автора по этой же
// задаче (см. application/command, Create) — это и есть гейт "только для
// решивших", и источник "как человек решил", показываемого вместе с
// текстом корневого комментария (вкладка «Решения»).
//
// Ветки — ровно один уровень: корневой комментарий и ответы на него. Ответ
// на ответ крепится к тому же корню и помнит, кому отвечали (replyToUserID —
// «ответ @ник»). Удаление мягкое: удалённый корень с живыми ответами
// остаётся заглушкой, иначе ответы повисли бы без контекста (см. VisibleHeads).
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// MaxTextLen — предел длины комментария в символах.
const MaxTextLen = 4000

// Comment — агрегат. Текст неизменяем после создания (кроме удаления) — в
// отличие от задач/уроков, редактировать обсуждение задним числом смысла
// нет. likeCount меняется отдельно, через SetLikeCount — не через Save,
// реакция не переиздаёт весь агрегат.
type Comment struct {
	id            int64
	taskID        int64
	userID        int64
	submissionID  int64
	parentID      *int64
	replyToUserID *int64
	text          string
	likeCount     int
	dislikeCount  int
	deletedAt     *time.Time
	createdAt     time.Time
}

func normalizeText(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", apperr.Invalid("текст комментария обязателен")
	}
	if utf8.RuneCountInString(text) > MaxTextLen {
		return "", apperr.Invalid("комментарий длиннее 4000 символов")
	}
	return text, nil
}

// NewComment — корневой комментарий ветки.
func NewComment(taskID, userID, submissionID int64, text string) (*Comment, error) {
	text, err := normalizeText(text)
	if err != nil {
		return nil, err
	}
	return &Comment{taskID: taskID, userID: userID, submissionID: submissionID, text: text}, nil
}

// NewReply — ответ на parent. Ответ на ответ крепится к корню ветки
// parent'а (вложенность — один уровень), replyToUserID — автор parent'а.
// На удалённый комментарий ответить нельзя: отвечать уже не на что.
func NewReply(parent *Comment, userID, submissionID int64, text string) (*Comment, error) {
	if parent.IsDeleted() {
		return nil, apperr.Invalid("нельзя ответить на удалённый комментарий")
	}
	text, err := normalizeText(text)
	if err != nil {
		return nil, err
	}
	rootID := parent.RootID()
	replyTo := parent.userID
	return &Comment{
		taskID: parent.taskID, userID: userID, submissionID: submissionID,
		parentID: &rootID, replyToUserID: &replyTo, text: text,
	}, nil
}

// Hydrate реконструирует Comment из уже персистентного состояния
// (SELECT-путь адаптера).
func Hydrate(id, taskID, userID, submissionID int64, parentID, replyToUserID *int64, text string, likeCount int, deletedAt *time.Time, createdAt time.Time) *Comment {
	return &Comment{
		id: id, taskID: taskID, userID: userID, submissionID: submissionID,
		parentID: parentID, replyToUserID: replyToUserID, text: text,
		likeCount: likeCount, deletedAt: deletedAt, createdAt: createdAt,
	}
}

// MarkPersisted — заносит id/createdAt, сгенерированные БД при INSERT.
func (c *Comment) MarkPersisted(id int64, createdAt time.Time) {
	c.id = id
	c.createdAt = createdAt
}

// MarkDeleted — мягкое удаление: текст стирается, строка остаётся ради
// ответов (см. VisibleHeads). Повторное удаление ничего не меняет.
func (c *Comment) MarkDeleted(at time.Time) {
	if c.deletedAt != nil {
		return
	}
	c.deletedAt = &at
	c.text = ""
}

// SetLikeCount — подменяет счётчик живым значением из Redis (см.
// application, ListThreads/React). like_count в Postgres — только
// периодически сбрасываемое зеркало, не путь чтения.
func (c *Comment) SetLikeCount(n int) { c.likeCount = n }

// SetReactionCounts — живые «нравится» и «не нравится» из Redis для
// сортировки веток. Число «не нравится» только внутри домена: наружу его
// не отдаёт ни один DTO.
func (c *Comment) SetReactionCounts(rc ReactionCounts) {
	c.likeCount = rc.Likes
	c.dislikeCount = rc.Dislikes
}

// RootID — id корня ветки: свой у корня, parentID у ответа.
func (c *Comment) RootID() int64 {
	if c.parentID != nil {
		return *c.parentID
	}
	return c.id
}

func (c *Comment) ID() int64             { return c.id }
func (c *Comment) TaskID() int64         { return c.taskID }
func (c *Comment) UserID() int64         { return c.userID }
func (c *Comment) SubmissionID() int64   { return c.submissionID }
func (c *Comment) ParentID() *int64      { return c.parentID }
func (c *Comment) ReplyToUserID() *int64 { return c.replyToUserID }
func (c *Comment) IsRoot() bool          { return c.parentID == nil }
func (c *Comment) Text() string          { return c.text }
func (c *Comment) LikeCount() int        { return c.likeCount }
func (c *Comment) DeletedAt() *time.Time { return c.deletedAt }
func (c *Comment) IsDeleted() bool       { return c.deletedAt != nil }
func (c *Comment) CreatedAt() time.Time  { return c.createdAt }
