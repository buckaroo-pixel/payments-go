// Package port — узкие интерфейсы Stacky: репозиторий, LLM-движок
// (принцип 1 CLAUDE.md — провайдер-агностичность: другой движок — новая
// реализация LLM, вызывающий код не меняется) и поиск по базе знаний.
package port

import (
	"context"
	"encoding/json"

	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository interface {
	SaveThread(ctx context.Context, q db.Querier, t *assistantdomain.Thread) error
	FindThread(ctx context.Context, id int64) (*assistantdomain.Thread, error)
	// ListThreadsByUser — страница тредов, последняя активность сверху
	// (updated_at DESC, id DESC); cursor — id последнего треда предыдущей
	// страницы (0 — с начала), как у обычной id-курсорной пагинации, только
	// позиция восстанавливается по паре (updated_at, id) этой строки.
	ListThreadsByUser(ctx context.Context, userID int64, limit int, cursor int64) ([]*assistantdomain.Thread, int, error)
	DeleteThread(ctx context.Context, id int64) error
	// DeleteThreadsByUser — удаляет из ids только треды userID одним
	// запросом и возвращает id реально удалённых: чужие и уже
	// несуществующие молча пропускаются (повтор запроса идемпотентен).
	DeleteThreadsByUser(ctx context.Context, userID int64, ids []int64) ([]int64, error)

	// SetPinnedByUser — закрепляет/открепляет из ids только треды userID одним
	// запросом, updated_at не трогает; возвращает id реально затронутых (чужие
	// и несуществующие пропускаются).
	SetPinnedByUser(ctx context.Context, userID int64, ids []int64, pinned bool) ([]int64, error)
	// FindMessage — сообщение по id (nil — нет такого).
	FindMessage(ctx context.Context, id int64) (*assistantdomain.Message, error)
	// DeleteMessagesFrom — удаляет сообщение fromID и все более поздние
	// сообщения того же треда (правка вопроса и перегенерация ответа
	// отбрасывают хвост диалога).
	DeleteMessagesFrom(ctx context.Context, q db.Querier, threadID, fromID int64) error

	// SaveMessage — идемпотентно: повтор того же (thread_id, role, content)
	// в пределах короткого окна возвращает уже сохранённую строку, не
	// создаёт вторую (двойной клик/ретрай во время медленного стрима).
	SaveMessage(ctx context.Context, q db.Querier, m *assistantdomain.Message) error
	// ListMessagesByThread — страница истории треда, новые сверху (id DESC).
	ListMessagesByThread(ctx context.Context, threadID int64, limit int, cursor int64) ([]*assistantdomain.Message, int, error)
	// RecentMessages — последние limit сообщений треда, в хронологическом
	// порядке (старые → новые) — контекстное окно для LLM.
	RecentMessages(ctx context.Context, threadID int64, limit int) ([]*assistantdomain.Message, error)
}

// RoleTool — роль сообщения с результатом вызова инструмента (только внутри
// хода: в БД такие сообщения не пишутся, см. command.Service).
const RoleTool assistantdomain.Role = "tool"

// ToolSpec — описание инструмента для модели: имя, назначение и JSON Schema
// аргументов (объект).
type ToolSpec struct {
	Name        string
	Description string
	Parameters  json.RawMessage
}

// ToolCall — вызов инструмента, который запросила модель. Arguments — JSON
// как пришёл от модели (может быть невалидным — инструмент сам разбирает и
// возвращает понятную ошибку).
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// CompletionMessage — одна реплика истории в запросе к LLM. ToolCalls есть у
// ответа ассистента, запросившего вызовы; ToolCallID — у RoleTool, на какой
// вызов он отвечает.
type CompletionMessage struct {
	Role       assistantdomain.Role
	Content    string
	ToolCalls  []ToolCall
	ToolCallID string
}

// CompletionRequest — то, что движок получает на один ход диалога.
type CompletionRequest struct {
	System   string
	Messages []CompletionMessage // хронологически, последнее — новое сообщение юзера
	// Tools — инструменты, доступные модели в этом ходе; пусто — отвечает
	// только текстом.
	Tools []ToolSpec
}

// TurnResult — итог одного обращения к модели: текст и/или запрошенные вызовы
// инструментов. Вызовы есть — вызывающий исполняет их и обращается снова.
type TurnResult struct {
	Text      string
	ToolCalls []ToolCall
}

// LLM — движок генерации ответа. Синхронный вызов с callback на каждый
// дельта-чанк текста (тот же приём, что у judge.Submit — без канала: чанк
// сразу пишется в http.ResponseWriter вызывающим HTTP-хендлером). Другой
// провайдер — новая реализация этого интерфейса, вызывающий код не
// меняется (принцип 1 CLAUDE.md).
type LLM interface {
	// StreamTurn вызывает onDelta на каждый полученный от провайдера фрагмент
	// текста, в порядке получения. Result.Text — весь собранный текст хода,
	// Result.ToolCalls — вызовы инструментов, если модель их запросила (их
	// аргументы приходят кусками и собираются здесь целиком). Ошибка onDelta
	// (клиент отключился) прерывает стрим и возвращается обёрнутой.
	StreamTurn(ctx context.Context, req CompletionRequest, onDelta func(delta string) error) (TurnResult, error)
}

// SuggestionSource — подсказки-вопросы для пустого экрана Stacky.
type SuggestionSource interface {
	// RandomSuggestions — до limit вопросов в случайном порядке, по одному из
	// каждой темы, затем по второму и т.д. (набор разнообразен по темам).
	RandomSuggestions(ctx context.Context, limit int) ([]string, error)
}

// KnowledgeChunk — один фрагмент базы знаний платформы.
type KnowledgeChunk struct {
	Title   string
	Content string
}

// KnowledgeSearch — pg_trgm-поиск по базе знаний платформы (тот же приём,
// что и у GET /search): без векторной БД (CLAUDE.md, принцип 7).
type KnowledgeSearch interface {
	SearchChunks(ctx context.Context, query string, limit int) ([]KnowledgeChunk, error)
}
