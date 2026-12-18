package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	taskscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/command"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
)

// DTO — полное представление задачи, для admin/teacher. CourseID отсутствует
// в JSON (omitempty) у миссии додзё вне курса.
type DTO struct {
	ID                int64                  `json:"id"`
	CourseID          *int64                 `json:"course_id,omitempty"`
	Type              tasksdomain.Type       `json:"type"`
	LessonID          *int64                 `json:"lesson_id,omitempty"`
	Slug              string                 `json:"slug"`
	Title             string                 `json:"title"`
	Description       string                 `json:"description"`
	Difficulty        tasksdomain.Difficulty `json:"difficulty"`
	LanguageID        *int                   `json:"language_id,omitempty"`
	CPUTimeLimit      *float64               `json:"cpu_time_limit,omitempty"`
	CheckMode         *tasksdomain.CheckMode `json:"check_mode,omitempty"`
	CheckerScript     *string                `json:"checker_script,omitempty"`
	DiagnosticScript  *string                `json:"diagnostic_script,omitempty"`
	SandboxTTLMinutes *int                   `json:"sandbox_ttl_minutes,omitempty"`
	KyuTier           *int                   `json:"kyu_tier,omitempty"`
	DanTier           *int                   `json:"dan_tier,omitempty"`
	// Verified/RequiresVerification — см. Волна 2, Блок 4. Всегда в ответе
	// (не omitempty): фронт-конструктор должен явно увидеть false, не
	// спутать его с отсутствием поля.
	Verified             bool     `json:"verified"`
	RequiresVerification bool     `json:"requires_verification"`
	Tags                 []string `json:"tags,omitempty"`
	// SolvedCount/SuccessRatePct/State — витринные поля каталога миссий,
	// заполняются composite-хендлером в httpserver.go (нужны и tasks, и
	// submissions сразу, ни один модуль не должен знать про другой — см.
	// package doc там же, handleListMissions). nil, если не запрашивались —
	// не 0 по умолчанию, чтобы не выглядеть настоящим нулевым значением.
	SolvedCount    *int    `json:"solved_count,omitempty"`
	SuccessRatePct *int    `json:"success_rate_pct,omitempty"`
	State          *string `json:"state,omitempty"`
	// Available/LevelDistance — тот же предикат/дистанция, что и в проценте
	// по ветке (см. rankdomain.Available/LevelDistance), решает httpserver.go
	// (тянет и tasks, и rank, и duels сразу) — tasks про ранг не знает.
	Available     *bool `json:"available,omitempty"`
	LevelDistance *int  `json:"level_distance,omitempty"`
	// Reaction — оценки задачи, только в одиночном GET /tasks/{id} (списки
	// их не несут).
	Reaction  *ReactionDTO `json:"reaction,omitempty"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// NewDTO — CPUTimeLimit/SandboxTTLMinutes идут и студенту тоже (в отличие
// от checker_script/diagnostic_script): это ограничение, с которым студент
// работает, а не логика проверки, которую можно обойти, увидев её.
func NewDTO(t *tasksdomain.Task) DTO {
	return DTO{
		ID: t.ID(), CourseID: t.CourseID(), Type: t.Type(), LessonID: t.LessonID(), Slug: t.Slug().String(), Title: t.Title(), Description: t.Description(),
		Difficulty: t.Difficulty(),
		LanguageID: t.LanguageID(), CPUTimeLimit: t.CPUTimeLimit(), CheckMode: t.CheckMode(), CheckerScript: t.CheckerScript(),
		DiagnosticScript:  t.DiagnosticScript(),
		SandboxTTLMinutes: t.SandboxTTLMinutes(),
		KyuTier:           t.KyuTier(), DanTier: t.DanTier(),
		Verified: t.Verified(), RequiresVerification: t.RequiresVerification(),
		CreatedAt: t.CreatedAt(), UpdatedAt: t.UpdatedAt(),
	}
}

// NewStudentDTO — то же самое, но без checker_script/diagnostic_script:
// студент не должен видеть логику проверки (ни то, что решает pass/fail,
// ни то, что просто собирает диагностику для проверяющего), только то, что
// задача проверяется автоматически или руками.
func NewStudentDTO(t *tasksdomain.Task) DTO {
	dto := NewDTO(t)
	dto.CheckerScript = nil
	dto.DiagnosticScript = nil
	return dto
}

// ReactionDTO — оценки задачи для зрителя: число «нравится» и своя оценка
// (null — не оценивал). Числа «не нравится» в ответе нет намеренно.
type ReactionDTO struct {
	LikeCount  int     `json:"like_count"`
	MyReaction *string `json:"my_reaction"`
}

func newReactionDTO(s tasksdomain.ReactionSummary) *ReactionDTO {
	dto := &ReactionDTO{LikeCount: s.LikeCount}
	if s.Mine != tasksdomain.ReactionNone {
		mine := string(s.Mine)
		dto.MyReaction = &mine
	}
	return dto
}

type TestCaseDTO struct {
	ID             int64  `json:"id"`
	TaskID         int64  `json:"task_id"`
	Name           string `json:"name"`
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
	Hidden         bool   `json:"hidden"`
}

// NewTestCaseDTO — position (1-based, порядковый номер в списке задачи)
// используется только как фолбэк для незаполненного имени ("тест N"), сам
// по себе наружу не идёт. position=0 (одиночный create/update, вне списка,
// порядковый номер неизвестен) — фолбэк без числа, просто "тест".
func NewTestCaseDTO(c *tasksdomain.TestCase, position int) TestCaseDTO {
	name := c.Name()
	if name == "" {
		if position == 0 {
			name = "тест"
		} else {
			name = fmt.Sprintf("тест %d", position)
		}
	}
	return TestCaseDTO{ID: c.ID(), TaskID: c.TaskID(), Name: name, Input: c.Input(), ExpectedOutput: c.ExpectedOutput(), Hidden: c.Hidden()}
}

// NewTestCaseDTOList отдаёт все кейсы как есть — для admin/teacher.
func NewTestCaseDTOList(list []*tasksdomain.TestCase) []TestCaseDTO {
	dtos := make([]TestCaseDTO, len(list))
	for i, c := range list {
		dtos[i] = NewTestCaseDTO(c, i+1)
	}
	return dtos
}

// NewStudentTestCaseDTOList прячет hidden-кейсы целиком — студент не должен
// знать ни вход, ни ожидаемый выход скрытой проверки. Позиция для фолбэка
// имени считается по полному списку (включая скрытые), чтобы нумерация не
// перескакивала для студента и для teacher/admin по-разному.
func NewStudentTestCaseDTOList(list []*tasksdomain.TestCase) []TestCaseDTO {
	dtos := make([]TestCaseDTO, 0, len(list))
	for i, c := range list {
		if c.Hidden() {
			continue
		}
		dtos = append(dtos, NewTestCaseDTO(c, i+1))
	}
	return dtos
}

// RegisterRoutes монтирует HTTP-адаптер модуля.
func RegisterRoutes(r chi.Router, cmd *taskscommand.Service, qry *tasksquery.Service, canManage func(http.Handler) http.Handler) {
	r.Get("/courses/{id}/tasks", handleListByCourse(qry))
	r.With(canManage).Post("/courses/{id}/tasks", handleCreate(cmd))

	// Каталог "Миссий" (GET /tasks) — составной эндпоинт с submissions
	// (статистика решения, состояние для текущего пользователя), живёт в
	// httpserver.go (handleListMissions), не здесь — см. его package doc.
	r.With(canManage).Post("/tasks", handleCreateStandalone(cmd))

	r.Get("/tasks/{id}", handleGet(qry))
	r.Put("/tasks/{id}/reaction", handleReact(cmd, qry))
	r.With(canManage).Patch("/tasks/{id}", handleUpdate(cmd))
	r.With(canManage).Patch("/tasks/{id}/tier", handleSetTier(cmd))
	r.With(canManage).Put("/tasks/{id}/tags", handleSetTags(cmd, qry))
	r.With(canManage).Post("/tasks/{id}/verify", handleVerify(cmd))
	r.With(canManage).Get("/tasks/{id}/control-runs", handleControlRunStatus(cmd))
	r.With(canManage).Delete("/tasks/{id}", handleDelete(cmd))

	r.Get("/tasks/{id}/test-cases", handleListTestCases(qry))
	r.With(canManage).Post("/tasks/{id}/test-cases", handleCreateTestCase(cmd))
	r.With(canManage).Patch("/test-cases/{id}", handleUpdateTestCase(cmd))
	r.With(canManage).Delete("/test-cases/{id}", handleDeleteTestCase(cmd))
}

type taskRequest struct {
	// Type — только для миссий вне курса (POST /tasks): у курсовой задачи
	// тип всегда берётся из курса, поле игнорируется.
	Type tasksdomain.Type `json:"type"`
	// LessonID — задача как практика урока (см. пакет lessons); необязательно.
	LessonID          *int64                 `json:"lesson_id"`
	Slug              string                 `json:"slug"`
	Title             string                 `json:"title"`
	Description       string                 `json:"description"`
	Difficulty        tasksdomain.Difficulty `json:"difficulty"`
	LanguageID        *int                   `json:"language_id"`
	CPUTimeLimit      *float64               `json:"cpu_time_limit"`
	CheckMode         *tasksdomain.CheckMode `json:"check_mode"`
	CheckerScript     *string                `json:"checker_script"`
	DiagnosticScript  *string                `json:"diagnostic_script"`
	SandboxTTLMinutes *int                   `json:"sandbox_ttl_minutes"`
}

func (r taskRequest) draft() tasksdomain.Draft {
	return tasksdomain.Draft{
		Slug: r.Slug, Title: r.Title, Description: r.Description, Difficulty: r.Difficulty,
		LessonID:   r.LessonID,
		LanguageID: r.LanguageID, CPUTimeLimit: r.CPUTimeLimit,
		CheckMode: r.CheckMode, CheckerScript: r.CheckerScript,
		DiagnosticScript: r.DiagnosticScript, SandboxTTLMinutes: r.SandboxTTLMinutes,
	}
}

// isStaff — teacher/admin видят задачу целиком (включая checker_script и
// скрытые тест-кейсы), студент — нет.
func isStaff(r *http.Request) bool {
	claims, ok := auth.ClaimsFromContext(r.Context())
	return ok && (claims.HasRole("teacher") || claims.HasRole("admin"))
}

// visibleTasks — только проверенные задачи (см. Волна 2, Блок 4,
// Task.Verified) — то, что студент вправе увидеть в списке вообще, не
// вопрос "какие поля показать" (тем занимается NewStudentDTO).
func visibleTasks(list []*tasksdomain.Task) []*tasksdomain.Task {
	visible := make([]*tasksdomain.Task, 0, len(list))
	for _, t := range list {
		if t.Verified() {
			visible = append(visible, t)
		}
	}
	return visible
}

func tasksDTOList(list []*tasksdomain.Task, convert func(*tasksdomain.Task) DTO) []DTO {
	dtos := make([]DTO, len(list))
	for i, t := range list {
		dtos[i] = convert(t)
	}
	return dtos
}

// WithTags — батчем подставляет теги в уже собранный список DTO (без N+1).
// Экспортирован — переиспользуется composite-хендлером каталога миссий в
// httpserver.go (см. handleListMissions).
func WithTags(ctx context.Context, qry *tasksquery.Service, dtos []DTO) ([]DTO, error) {
	if len(dtos) == 0 {
		return dtos, nil
	}
	ids := make([]int64, len(dtos))
	for i, dto := range dtos {
		ids[i] = dto.ID
	}
	tags, err := qry.TagsBatch(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, dto := range dtos {
		dtos[i].Tags = tags[dto.ID]
	}
	return dtos, nil
}

func handleListByCourse(qry *tasksquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		list, err := qry.ListByCourse(r.Context(), courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		convert := NewStudentDTO
		staff := isStaff(r)
		if staff {
			convert = NewDTO
		} else {
			// Непроверенная задача не отдаётся студентам вовсе (см. Волна 2,
			// Блок 4) — не просто скрытые поля, как у checker_script.
			list = visibleTasks(list)
		}
		// Задачи уроков-черновиков шлюз курса прячет от всех, кроме админа.
		if hidden := scope.HiddenTasks(r.Context()); len(hidden) > 0 {
			kept := list[:0:0]
			for _, t := range list {
				if !hidden[t.ID()] {
					kept = append(kept, t)
				}
			}
			list = kept
		}
		dtos, err := WithTags(r.Context(), qry, tasksDTOList(list, convert))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, dtos)
	}
}

func handleCreateStandalone(cmd *taskscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req taskRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		t, err := cmd.CreateStandalone(r.Context(), req.Type, req.draft())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, NewDTO(t))
	}
}

func handleGet(qry *tasksquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		t, err := qry.Get(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		staff := isStaff(r)
		if !staff && !t.Verified() {
			// Не 200 с урезанными полями (как у checker_script) — задача
			// целиком не существует для студента, пока не проверена (см.
			// Волна 2, Блок 4).
			httpx.WriteError(w, apperr.NotFound("задача не найдена"))
			return
		}
		dto := NewStudentDTO(t)
		if staff {
			dto = NewDTO(t)
		}
		tags, err := qry.Tags(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dto.Tags = tags
		if userID, err := auth.CurrentUserID(r.Context()); err == nil {
			summary, err := qry.Reactions(r.Context(), id, userID)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			dto.Reaction = newReactionDTO(summary)
		}
		httpx.WriteJSON(w, http.StatusOK, dto)
	}
}

// reactionRequest — {"value": "like" | "dislike" | null}: PUT задаёт
// итоговую оценку, повтор запроса ничего не меняет.
type reactionRequest struct {
	Value *string `json:"value"`
}

// handleReact — оценка задачи. Непроверенную задачу студент не видит (см.
// handleGet) — и оценить не может.
func handleReact(cmd *taskscommand.Service, qry *tasksquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req reactionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		reaction, err := tasksdomain.ParseReaction(req.Value)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		t, err := qry.Get(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !isStaff(r) && !t.Verified() {
			httpx.WriteError(w, apperr.NotFound("задача не найдена"))
			return
		}
		summary, err := cmd.React(r.Context(), id, userID, reaction)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newReactionDTO(summary))
	}
}

func handleCreate(cmd *taskscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req taskRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		t, err := cmd.Create(r.Context(), courseID, req.draft())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, NewDTO(t))
	}
}

func handleUpdate(cmd *taskscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req taskRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		t, err := cmd.Update(r.Context(), id, req.draft())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(t))
	}
}

type setTierRequest struct {
	KyuTier *int `json:"kyu_tier"`
	DanTier *int `json:"dan_tier"`
}

// handleSetTier — отдельно от handleUpdate: тир не часть содержимого
// задачи, редактируется независимо от difficulty (см. tasksdomain, package
// doc у kyuTier/danTier).
func handleSetTier(cmd *taskscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req setTierRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		t, err := cmd.SetTier(r.Context(), id, req.KyuTier, req.DanTier)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(t))
	}
}

// handleVerify — задача становится проверенной, когда сошлись все три
// контрольных прогона (см. Волна 2, Блок 4, taskscommand.Service.Verify);
// команда сама сверяет их и возвращает ошибку со списком несошедшихся.
func handleVerify(cmd *taskscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		t, err := cmd.Verify(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(t))
	}
}

type controlRunDTO struct {
	Kind  string `json:"kind"`
	State string `json:"state"` // none | matched | mismatched
}

type controlRunStatusDTO struct {
	Verified             bool            `json:"verified"`
	RequiresVerification bool            `json:"requires_verification"`
	Matched              int             `json:"matched"`
	Total                int             `json:"total"`
	Runs                 []controlRunDTO `json:"runs"`
}

// handleControlRunStatus — что сервер знает о контрольных прогонах задачи;
// тот же расчёт, на который опирается Verify (см.
// taskscommand.Service.ControlRunStatus). Конструктор рисует счётчик и
// блокировку "Опубликовать урок" только по этому ответу.
func handleControlRunStatus(cmd *taskscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		st, err := cmd.ControlRunStatus(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dto := controlRunStatusDTO{Verified: st.Verified, RequiresVerification: st.RequiresVerification, Matched: st.Matched(), Total: len(st.Runs), Runs: make([]controlRunDTO, len(st.Runs))}
		for i, run := range st.Runs {
			dto.Runs[i] = controlRunDTO{Kind: string(run.Kind), State: string(run.State)}
		}
		httpx.WriteJSON(w, http.StatusOK, dto)
	}
}

type setTagsRequest struct {
	Tags []string `json:"tags"`
}

func handleSetTags(cmd *taskscommand.Service, qry *tasksquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req setTagsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		if err := cmd.SetTags(r.Context(), id, req.Tags); err != nil {
			httpx.WriteError(w, err)
			return
		}
		tags, err := qry.Tags(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, setTagsRequest{Tags: tags})
	}
}

func handleDelete(cmd *taskscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		if err := cmd.Delete(r.Context(), id); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleListTestCases(qry *tasksquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		list, err := qry.ListTestCases(r.Context(), taskID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		if isStaff(r) {
			httpx.WriteJSON(w, http.StatusOK, NewTestCaseDTOList(list))
		} else {
			httpx.WriteJSON(w, http.StatusOK, NewStudentTestCaseDTOList(list))
		}
	}
}

type testCaseRequest struct {
	Name           string `json:"name"`
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
	Hidden         bool   `json:"hidden"`
}

func handleCreateTestCase(cmd *taskscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req testCaseRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		c, err := cmd.AddTestCase(r.Context(), taskID, req.Name, req.Input, req.ExpectedOutput, req.Hidden)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, NewTestCaseDTO(c, 0))
	}
}

func handleUpdateTestCase(cmd *taskscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req testCaseRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		c, err := cmd.UpdateTestCase(r.Context(), id, req.Name, req.Input, req.ExpectedOutput, req.Hidden)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewTestCaseDTO(c, 0))
	}
}

func handleDeleteTestCase(cmd *taskscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		if err := cmd.DeleteTestCase(r.Context(), id); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
