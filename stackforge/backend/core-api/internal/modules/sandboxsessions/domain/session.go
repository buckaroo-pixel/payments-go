// Package domain привязывает песочницу orchestrator к конкретному
// (user, task) — без этого TriggerCheck в submissions пришлось бы доверять
// sandbox_id, присланному клиентом, а это позволило бы одному студенту
// запустить проверку в чужой песочнице. Песочница не публикует порт на
// хост вообще (подключается к внутренней docker-сети, см. orchestrator) —
// создать/уничтожить её можно только через core-api, а достучаться до
// терминала — через terminal-proxy, который резолвит sandbox_id через
// внутренний эндпоинт core-api и проксирует WS прямо в orchestrator (см.
// infra/nginx/terminal-proxy.conf).
package domain

import "time"

// Session — агрегат. Ровно одна активная сессия на пару (user, task) —
// это гарантирует уникальный индекс в БД, а не проверка в коде.
type Session struct {
	id        int64
	taskID    int64
	userID    int64
	sandboxID string
	createdAt time.Time
}

func NewSession(taskID, userID int64, sandboxID string) *Session {
	return &Session{taskID: taskID, userID: userID, sandboxID: sandboxID}
}

// Hydrate реконструирует Session из уже персистентного состояния
// (SELECT-путь адаптера).
func Hydrate(id, taskID, userID int64, sandboxID string, createdAt time.Time) *Session {
	return &Session{id: id, taskID: taskID, userID: userID, sandboxID: sandboxID, createdAt: createdAt}
}

// MarkPersisted — заносит id/createdAt, сгенерированные БД при INSERT.
func (s *Session) MarkPersisted(id int64, createdAt time.Time) {
	s.id = id
	s.createdAt = createdAt
}

func (s *Session) ID() int64            { return s.id }
func (s *Session) TaskID() int64        { return s.taskID }
func (s *Session) UserID() int64        { return s.userID }
func (s *Session) SandboxID() string    { return s.sandboxID }
func (s *Session) CreatedAt() time.Time { return s.createdAt }
