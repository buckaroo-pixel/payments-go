// Package assistant — Stacky: обучающий тьютор платформы в отдельном
// разделе интерфейса. Листовой модуль (как demorequests — ни одного
// соседа): платформенный контекст берётся из своей базы знаний
// (assistant_knowledge_chunks), не живыми запросами к courses/tasks.
package assistant

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	assistanthttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/adapters/in/http"
	assistantanthropic "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/adapters/out/anthropic"
	assistantopenaicompat "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/adapters/out/openaicompat"
	assistantpostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/adapters/out/postgres"
	assistantcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/command"
	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	assistantquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/query"
	assistanttool "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/tool"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Module struct {
	Command *assistantcommand.Service
	Query   *assistantquery.Service
}

// LLMConfig — выбор движка по явному конфигу (принцип 1 CLAUDE.md), не по
// присутствию переменных: ключ Anthropic и адрес self-hosted эндпоинта
// могут быть заданы одновременно (один — под рукой для разработки, другой —
// прод), угадывать по наличию было бы небезопасно.
type LLMConfig struct {
	// Provider — "anthropic" | "openaicompat"; любое другое значение (в
	// том числе пустое) оставляет движок не настроенным.
	Provider string

	AnthropicAPIKey string
	AnthropicModel  string

	OpenAICompatURL    string
	OpenAICompatAPIKey string
	OpenAICompatModel  string
}

// Data — внешние данные платформы, которые читают инструменты агента. Их
// реализуют мосты в composition/bridge поверх соседних модулей (ассистент —
// листовой модуль и соседей не импортирует). Поле nil — соответствующих
// инструментов у агента нет.
type Data struct {
	Tasks    assistantport.TaskCatalog
	Courses  assistantport.CourseCatalog
	Progress assistantport.ProgressReader
}

func New(pool *pgxpool.Pool, tx db.Transactor, cfg LLMConfig, data Data) *Module {
	repo := assistantpostgres.NewRepository(pool)
	knowledge := assistantpostgres.NewKnowledgeRepository(pool)

	var llm assistantport.LLM
	switch cfg.Provider {
	case "anthropic":
		if c := assistantanthropic.New(cfg.AnthropicAPIKey, cfg.AnthropicModel); c != nil {
			llm = c
		}
	case "openaicompat":
		if c := assistantopenaicompat.New(cfg.OpenAICompatURL, cfg.OpenAICompatAPIKey, cfg.OpenAICompatModel); c != nil {
			llm = c
		}
	}

	// Инструменты агента: справка есть всегда, остальное — если подключены данные.
	tools := []assistanttool.Tool{assistanttool.NewSearchKnowledge(knowledge)}
	if data.Tasks != nil {
		tools = append(tools, assistanttool.NewSearchTasks(data.Tasks), assistanttool.NewGetTask(data.Tasks))
	}

	if data.Courses != nil {
		tools = append(tools, assistanttool.NewSearchCourses(data.Courses), assistanttool.NewGetCourse(data.Courses))
	}
	if data.Progress != nil {
		tools = append(tools, assistanttool.NewGetMyProgress(data.Progress))
	}

	return &Module{
		Command: assistantcommand.NewService(repo, tx, llm, knowledge).WithTools(assistanttool.NewRegistry(tools...)),
		Query:   assistantquery.NewService(repo, assistantpostgres.NewSuggestionRepository(pool)),
	}
}

func (m *Module) RegisterRoutes(r chi.Router, sendLimit func(http.Handler) http.Handler) {
	assistanthttp.RegisterRoutes(r, m.Command, m.Query, sendLimit)
}

// RegisterPublicRoutes — аватар Stacky: статичная картинка без
// пользовательских данных, без authSvc.Middleware (см. assistanthttp.avatar.go).
func (m *Module) RegisterPublicRoutes(r chi.Router) {
	assistanthttp.RegisterPublicRoutes(r)
}
