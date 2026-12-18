package http

import (
	"context"
	"encoding/json"
	"errors"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	submissionscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/command"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// DTO — то, что реально уходит наружу через REST.
type DTO struct {
	ID     int64                    `json:"id"`
	TaskID int64                    `json:"task_id"`
	UserID int64                    `json:"user_id"`
	Status submissionsdomain.Status `json:"status"`
	Code   *string                  `json:"code,omitempty"`
	// LanguageID — язык решения (Judge0 language_id); нет у сабмитов без
	// кода и у старых сабмитов — тогда это язык задачи.
	LanguageID   *int    `json:"language_id,omitempty"`
	Output       *string `json:"output,omitempty"`
	GradedBy     *int64  `json:"graded_by,omitempty"`
	GradeComment *string `json:"grade_comment,omitempty"`
	// DryRun/ControlRunKind — см. Волна 2, Блок 4. DryRun всегда в ответе
	// (не omitempty): фронт обязан явно показать "это пробный запуск, не
	// засчитано" и не спутать его с обычной зачтённой сдачей.
	DryRun         bool            `json:"dry_run"`
	ControlRunKind *string         `json:"control_run_kind,omitempty"`
	TestResults    []TestResultDTO `json:"test_results,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// TestResultDTO — результат одного теста/проверки чекера (см. submissions,
// TestResult). Список теста в уроке/дуэли и детектор "валит один и тот же
// тест N раз подряд" в ростере группы держатся на этом поле.
type TestResultDTO struct {
	Name       string  `json:"name"`
	Passed     bool    `json:"passed"`
	DurationMS *int    `json:"duration_ms,omitempty"`
	Output     *string `json:"output,omitempty"`
}

func NewTestResultDTOList(list []submissionsdomain.TestResult) []TestResultDTO {
	dtos := make([]TestResultDTO, len(list))
	for i, res := range list {
		dtos[i] = TestResultDTO{Name: res.Name, Passed: res.Passed, DurationMS: res.DurationMS, Output: res.Output}
	}
	return dtos
}

// NewDTO — results может быть nil, если вызывающий их не подтягивал (не
// каждому списку они нужны сразу) — поле test_results тогда просто
// опускается (omitempty).
func NewDTO(s *submissionsdomain.Submission, results []submissionsdomain.TestResult) DTO {
	var kind *string
	if k := s.ControlRunKind(); k != nil {
		str := string(*k)
		kind = &str
	}
	return DTO{
		ID: s.ID(), TaskID: s.TaskID(), UserID: s.UserID(), Status: s.Status(),
		Code: s.Code(), LanguageID: s.LanguageID(), Output: s.Output(), GradedBy: s.GradedBy(), GradeComment: s.GradeComment(),
		DryRun: s.DryRun(), ControlRunKind: kind,
		TestResults: NewTestResultDTOList(results),
		CreatedAt:   s.CreatedAt(), UpdatedAt: s.UpdatedAt(),
	}
}

// NewDTOListWithResults — батчем подтягивает результаты по всем сабмитам
// списка одним запросом (см. query.TestResultsBatch), без N+1.
func NewDTOListWithResults(ctx context.Context, qry *submissionsquery.Service, list []*submissionsdomain.Submission) ([]DTO, error) {
	ids := make([]int64, len(list))
	for i, s := range list {
		ids[i] = s.ID()
	}
	results, err := qry.TestResultsBatch(ctx, ids)
	if err != nil {
		return nil, err
	}
	dtos := make([]DTO, len(list))
	for i, s := range list {
		dtos[i] = NewDTO(s, results[s.ID()])
	}
	return dtos, nil
}

// RegisterRoutes монтирует HTTP-адаптер модуля. rateLimitSubmitCode и
// rateLimitTriggerCheck — точечные лимиты поверх общего per-user: прогон
// через go-judge/выполнение чекера в песочнице ощутимо дороже обычного CRUD.
// canManage (admin — тот же гейт, что и на создание/правку самих задач, см.
// tasks.RegisterRoutes/canManageContent) гейтит контрольные прогоны (см.
// Волна 2, Блок 4) — это часть авторства задачи, не проверка чужой работы,
// поэтому не canGradeAndView (teacher тоже туда попадает, а task-контент
// строит только admin).
func RegisterRoutes(r chi.Router, cmd *submissionscommand.Service, qry *submissionsquery.Service, rateLimitSubmitCode, rateLimitTriggerCheck, canGradeAndView, canManage func(http.Handler) http.Handler) {
	r.With(rateLimitSubmitCode).Post("/tasks/{id}/submissions/code", handleSubmitCode(cmd, qry))
	r.With(rateLimitTriggerCheck).Post("/tasks/{id}/submissions/check", handleTriggerCheck(cmd, qry))
	r.Post("/tasks/{id}/submissions/manual", handleSubmitManual(cmd, qry))
	r.With(canManage).Post("/tasks/{id}/control-runs", handleSubmitControlRun(cmd, qry))
	r.Get("/me/submissions", handleMySubmissions(qry))
	r.Get("/tasks/{id}/submissions/mine", handleMyPassedForTask(qry))
	r.Get("/tasks/{id}/submissions/latest", handleMyLatestForTask(qry))
	r.Get("/tasks/{id}/submissions/history", handleMyHistoryForTask(qry))
	r.Get("/tasks/{id}/languages", handleLanguages(qry))
	r.With(canGradeAndView).Get("/tasks/{id}/submissions", handleByTask(qry))
	r.With(canGradeAndView).Patch("/submissions/{id}/grade", handleGrade(cmd, qry))
}

// submitCodeRequest — LanguageID необязателен: без него решение
// прогоняется на языке задачи (см. submissionsdomain.ResolveLanguage).
type submitCodeRequest struct {
	Code       string `json:"code"`
	LanguageID *int   `json:"language_id"`
	DryRun     bool   `json:"dry_run"`
}

func handleSubmitCode(cmd *submissionscommand.Service, qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req submitCodeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Code == "" {
			httpx.WriteError(w, apperr.Invalid("обязателен непустой code"))
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		sub, err := cmd.SubmitCode(r.Context(), userID, taskID, req.Code, req.LanguageID, req.DryRun)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		writeSubmission(w, r.Context(), qry, sub)
	}
}

// triggerCheckRequest — тело необязательно (обычная отправка шлёт пустой
// POST) — decodeOptionalJSON тогда просто оставляет DryRun=false.
type triggerCheckRequest struct {
	DryRun bool `json:"dry_run"`
}

// decodeOptionalJSON — тело запроса необязательно: пустой POST — валидный
// вызов с нулевыми значениями полей, не ошибка "невалидный JSON".
func decodeOptionalJSON(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func handleTriggerCheck(cmd *submissionscommand.Service, qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req triggerCheckRequest
		if err := decodeOptionalJSON(r, &req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		sub, err := cmd.TriggerCheck(r.Context(), userID, taskID, req.DryRun)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		writeSubmission(w, r.Context(), qry, sub)
	}
}

// controlRunRequest — Code обязателен только для code_judge (проверяет
// application-слой, не HTTP: HTTP не знает тип задачи).
type controlRunRequest struct {
	Code *string `json:"code,omitempty"`
	Kind string  `json:"kind"`
}

// handleSubmitControlRun — контрольный прогон чекера задачи, см. Волна 2,
// Блок 4. Staff-only (canManage в RegisterRoutes) — обычный студент не
// может пометить свою сдачу "эталонной".
func handleSubmitControlRun(cmd *submissionscommand.Service, qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req controlRunRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		kind := submissionsdomain.ControlRunKind(req.Kind)
		if !kind.Valid() {
			httpx.WriteError(w, apperr.Invalid("kind должен быть reference, empty или bypass"))
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		sub, err := cmd.SubmitControlRun(r.Context(), userID, taskID, req.Code, kind)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		writeSubmission(w, r.Context(), qry, sub)
	}
}

func handleSubmitManual(cmd *submissionscommand.Service, qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		sub, err := cmd.SubmitManual(r.Context(), userID, taskID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		// SubmitManual не запускает тесты — оценивает человек, результатов
		// по тестам нет и не будет.
		httpx.WriteJSON(w, http.StatusCreated, NewDTO(sub, nil))
	}
}

// writeSubmission — 201 с сабмитом и его результатами по тестам (уже
// сохранены в той же транзакции, что и сам сабмит — см. application/command,
// finish).
func writeSubmission(w http.ResponseWriter, ctx context.Context, qry *submissionsquery.Service, sub *submissionsdomain.Submission) {
	results, err := qry.TestResults(ctx, sub.ID())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, NewDTO(sub, results))
}

func handleMySubmissions(qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		params := pagination.ParseParams(r)
		list, total, err := qry.ListMine(r.Context(), userID, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		p, err := page(r.Context(), qry, list, params, total)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, p)
	}
}

// handleMyPassedForTask — какими своими сабмитами по задаче можно подкрепить
// комментарий (см. comments, Create); список маленький (попытки одного
// человека по одной задаче), без пагинации.
func handleMyPassedForTask(qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		list, err := qry.ListMyPassedForTask(r.Context(), userID, taskID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dtos, err := NewDTOListWithResults(r.Context(), qry, list)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, dtos)
	}
}

// handleMyLatestForTask — последний сабмит пользователя по задаче, любого
// статуса (см. экран урока: панель тестов или "ждёт ручной проверки"), не
// только успешный, как handleMyPassedForTask (тот — под совсем другую
// задачу, комментарии). null в теле, если сабмитов ещё не было — не 404, это
// не ошибка, а нормальное "ещё не пробовал".
func handleMyLatestForTask(qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		sub, err := qry.LatestForTask(r.Context(), userID, taskID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if sub == nil {
			httpx.WriteJSON(w, http.StatusOK, nil)
			return
		}
		results, err := qry.TestResults(r.Context(), sub.ID())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(sub, results))
	}
}

// handleMyHistoryForTask — все свои попытки по задаче, от новых к старым
// (вкладка «Попытки» на странице задачи): любого статуса, включая пробные
// запуски — у каждой в DTO dry_run. Та же пагинация, что у очереди
// проверки, но только свои: user_id берётся из токена, не из запроса.
func handleMyHistoryForTask(qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		params := pagination.ParseParams(r)
		list, total, err := qry.ListByTask(r.Context(), taskID, &userID, scope.Filter{}, nil, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		p, err := page(r.Context(), qry, list, params, total)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, p)
	}
}

// LanguageDTO — язык, на котором можно прислать решение задачи.
type LanguageDTO struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// handleLanguages — языки решения задачи (выбор в редакторе): язык задачи
// первым и с default=true, дальше белый список (см.
// submissionsdomain.LanguagesFor). У задачи без кода (песочница) — [].
func handleLanguages(qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		list, err := qry.Languages(r.Context(), taskID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dtos := make([]LanguageDTO, len(list))
		for i, l := range list {
			dtos[i] = LanguageDTO{ID: l.ID, Name: l.Name, Default: i == 0}
		}
		httpx.WriteJSON(w, http.StatusOK, dtos)
	}
}

// handleByTask — очередь сабмитов задачи для teacher/admin (в т.ч. на
// ручную проверку).
// handleByTask — очередь проверки задачи; ?user_id= сужает до попыток
// одного студента (ссылка "посмотреть попытки" из колонки внимания потока,
// см. groups) — тот же маршрут, тот же список, просто с фильтром.
func handleByTask(qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var userID *int64
		if raw := r.URL.Query().Get("user_id"); raw != "" {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				httpx.WriteError(w, apperr.Invalid("невалидный user_id"))
				return
			}
			userID = &id
		}

		var status *submissionsdomain.Status
		if raw := r.URL.Query().Get("status"); raw != "" {
			s := submissionsdomain.Status(raw)
			switch s {
			case submissionsdomain.StatusPending, submissionsdomain.StatusPassed, submissionsdomain.StatusFailed, submissionsdomain.StatusManualReview:
				status = &s
			default:
				httpx.WriteError(w, apperr.Invalid("невалидный status"))
				return
			}
		}

		params := pagination.ParseParams(r)
		list, total, err := qry.ListByTask(r.Context(), taskID, userID, scope.From(r.Context()), status, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		p, err := page(r.Context(), qry, list, params, total)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, p)
	}
}

// page — курсор следующей страницы это id последнего элемента текущей;
// выставляем его только когда страница полная (== Limit) — если короче,
// дальше по этому фильтру точно ничего нет.
func page(ctx context.Context, qry *submissionsquery.Service, list []*submissionsdomain.Submission, params pagination.Params, total int) (pagination.Page[DTO], error) {
	dtos, err := NewDTOListWithResults(ctx, qry, list)
	if err != nil {
		return pagination.Page[DTO]{}, err
	}
	p := pagination.NewPage(dtos, params, total)
	if len(dtos) == params.Limit {
		p.NextCursor = dtos[len(dtos)-1].ID
	}
	return p, nil
}

// gradeRequest — Comment обязателен при passed=false, проверяет домен
// (Submission.Grade), не HTTP-слой — единственное место с этим инвариантом.
type gradeRequest struct {
	Passed  bool    `json:"passed"`
	Comment *string `json:"comment,omitempty"`
}

// writeGraded — то же самое, что writeSubmission, но со статусом 200 (не
// создание, оценка уже существующего сабмита).
func writeGraded(w http.ResponseWriter, ctx context.Context, qry *submissionsquery.Service, sub *submissionsdomain.Submission) {
	results, err := qry.TestResults(ctx, sub.ID())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, NewDTO(sub, results))
}

func handleGrade(cmd *submissionscommand.Service, qry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req gradeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		graderID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		sub, err := cmd.Grade(r.Context(), graderID, id, req.Passed, req.Comment)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		writeGraded(w, r.Context(), qry, sub)
	}
}
