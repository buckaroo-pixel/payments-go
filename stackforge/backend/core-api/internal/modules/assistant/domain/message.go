package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// maxMessageRunes — предел длины одного сообщения: достаточно для живого
// диалога, но не резиновый — длинные сообщения раздувают контекстное окно,
// отправляемое в LLM на каждый следующий ход того же треда.
const maxMessageRunes = 4000

type Message struct {
	id        int64
	threadID  int64
	role      Role
	content   string
	steps     []Step
	createdAt time.Time
}

// NewUserMessage — сообщение студента; текст обязателен и ограничен длиной.
func NewUserMessage(threadID int64, content string) (*Message, error) {
	return newMessage(threadID, RoleUser, content)
}

// NewAssistantMessage — ответ Stacky; та же проверка непустоты — пустой
// ответ движка означает ошибку вызова, а не валидное сообщение.
func NewAssistantMessage(threadID int64, content string) (*Message, error) {
	return newMessage(threadID, RoleAssistant, content)
}

func newMessage(threadID int64, role Role, content string) (*Message, error) {
	content = strings.TrimSpace(content)
	if n := utf8.RuneCountInString(content); n == 0 {
		return nil, apperr.Invalid("сообщение не может быть пустым")
	} else if n > maxMessageRunes {
		return nil, apperr.Invalid("сообщение длиннее 4000 символов")
	}
	return &Message{threadID: threadID, role: role, content: content}, nil
}

// HydrateMessage — реконструкция из БД, инварианты не перепроверяются.
func HydrateMessage(id, threadID int64, role Role, content string, createdAt time.Time) *Message {
	return &Message{id: id, threadID: threadID, role: role, content: content, createdAt: createdAt}
}

// WithSteps прикладывает к сообщению ассистента шаги работы агента.
func (m *Message) WithSteps(steps []Step) *Message {
	m.steps = steps
	return m
}

func (m *Message) MarkPersisted(id int64, createdAt time.Time) {
	m.id, m.createdAt = id, createdAt
}

func (m *Message) ID() int64       { return m.id }
func (m *Message) ThreadID() int64 { return m.threadID }
func (m *Message) Role() Role      { return m.role }
func (m *Message) Content() string { return m.content }

// Steps — шаги агента (вызовы инструментов); у вопроса пользователя и ответа без инструментов пусто.
func (m *Message) Steps() []Step        { return m.steps }
func (m *Message) CreatedAt() time.Time { return m.createdAt }
