// Package http — HTTP-адаптер groups. Роль (teacher/admin) на все маршруты
// проверяет мидлвара canView снаружи (см. RegisterRoutes) — "свой поток или
// admin" внутри неё не выразить, поэтому это отдельная проверка в
// application-слое (actorID/actorIsAdmin, см. command/query).
package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	groupscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/command"
	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	groupsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/query"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// DTO — поток в ответе.
type DTO struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Institution string    `json:"institution"`
	Term        string    `json:"term"`
	CourseID    int64     `json:"course_id"`
	OwnerID     int64     `json:"owner_id"`
	CreatedAt   time.Time `json:"created_at"`
}

func NewDTO(g *groupsdomain.Group) DTO {
	return DTO{
		ID: g.ID(), Name: g.Name(), Institution: g.Institution(), Term: g.Term(),
		CourseID: g.CourseID(), OwnerID: g.OwnerID(), CreatedAt: g.CreatedAt(),
	}
}

func NewDTOList(list []*groupsdomain.Group) []DTO {
	dtos := make([]DTO, len(list))
	for i, g := range list {
		dtos[i] = NewDTO(g)
	}
	return dtos
}

type summaryDTO struct {
	MemberCount     int `json:"member_count"`
	AverageProgress int `json:"average_progress"`
	SolvedTotal     int `json:"solved_total"`
	InReviewCount   int `json:"in_review_count"`
}

func newSummaryDTO(s *groupsquery.Summary) summaryDTO {
	return summaryDTO{
		MemberCount: s.MemberCount, AverageProgress: s.AverageProgress,
		SolvedTotal: s.SolvedTotal, InReviewCount: s.InReviewCount,
	}
}

// attentionDTO — nil (опускается, omitempty), если студент "идёт по плану".
type attentionDTO struct {
	Type     string `json:"type"`
	TestName string `json:"test_name,omitempty"`
	Attempts int    `json:"attempts,omitempty"`
	Days     int    `json:"days,omitempty"`
	// TaskID — только у type=stuck_test, см. groups query.Attention.
	TaskID int64 `json:"task_id,omitempty"`
}

type rosterEntryDTO struct {
	UserID      int64         `json:"user_id"`
	Nickname    string        `json:"nickname"`
	ProgressPct int           `json:"progress_pct"`
	SolvedCount int           `json:"solved_count"`
	Attention   *attentionDTO `json:"attention,omitempty"`
}

func newRosterDTOList(list []groupsquery.RosterEntry) []rosterEntryDTO {
	dtos := make([]rosterEntryDTO, len(list))
	for i, e := range list {
		dto := rosterEntryDTO{UserID: e.UserID, Nickname: e.Nickname, ProgressPct: e.ProgressPct, SolvedCount: e.SolvedCount}
		if e.Attention != nil {
			dto.Attention = &attentionDTO{
				Type: e.Attention.Kind, TestName: e.Attention.TestName,
				Attempts: e.Attention.Attempts, Days: e.Attention.Days, TaskID: e.Attention.TaskID,
			}
		}
		dtos[i] = dto
	}
	return dtos
}

type pendingSubmissionDTO struct {
	SubmissionID int64     `json:"submission_id"`
	UserID       int64     `json:"user_id"`
	TaskID       int64     `json:"task_id"`
	TaskTitle    string    `json:"task_title"`
	SubmittedAt  time.Time `json:"submitted_at"`
}

func newReviewQueueDTOList(list []groupsport.PendingSubmission) []pendingSubmissionDTO {
	dtos := make([]pendingSubmissionDTO, len(list))
	for i, p := range list {
		dtos[i] = pendingSubmissionDTO{
			SubmissionID: p.SubmissionID, UserID: p.UserID, TaskID: p.TaskID,
			TaskTitle: p.TaskTitle, SubmittedAt: p.SubmittedAt,
		}
	}
	return dtos
}

// RegisterRoutes монтирует HTTP-адаптер модуля. canManage — только admin
// (создание/удаление/смена владельца потока); canView — teacher(свои)+admin,
// "свой ли поток" разбирается внутри application-слоя, не здесь.
func RegisterRoutes(r chi.Router, cmd *groupscommand.Service, qry *groupsquery.Service, canManage, canView func(http.Handler) http.Handler) {
	r.With(canManage).Post("/groups", handleCreate(cmd))
	r.With(canManage).Delete("/groups/{id}", handleDelete(cmd))
	r.With(canManage).Patch("/groups/{id}/owner", handleChangeOwner(cmd))

	r.With(canView).Get("/groups", handleList(qry))
	r.With(canView).Get("/groups/{id}", handleGet(qry))
	r.With(canView).Post("/groups/{id}/members", handleAddMember(cmd))
	r.With(canView).Delete("/groups/{id}/members/{userID}", handleRemoveMember(cmd))
	r.With(canView).Post("/groups/{id}/members/{userID}/notes", handleSendNote(cmd))
	r.With(canView).Get("/groups/{id}/summary", handleSummary(qry))
	r.With(canView).Get("/groups/{id}/roster", handleRoster(qry))
	r.With(canView).Get("/groups/{id}/review-queue", handleReviewQueue(qry))
	// Журнал «участник × задача», ведомость для деканата и аналитика по
	// курсу — одни данные, см. journal.go.
	r.With(canView).Get("/groups/{id}/journal", handleJournal(qry))
	r.With(canView).Get("/groups/{id}/journal.csv", handleJournalCSV(qry))
	r.With(canView).Get("/groups/{id}/analytics", handleAnalytics(qry))
	// Расписание потока: даты открытия и сроки уроков — подсказки, не замки.
	r.With(canView).Get("/groups/{id}/schedule", handleSchedule(qry))
	r.With(canView).Put("/groups/{id}/schedule", handleSetSchedule(cmd))
}

// actor — текущий пользователь и признак admin, общие для всех хендлеров
// ниже (свой-поток-или-admin разбирает application-слой).
func actor(r *http.Request) (id int64, isAdmin bool, err error) {
	id, err = auth.CurrentUserID(r.Context())
	if err != nil {
		return 0, false, err
	}
	claims, _ := auth.ClaimsFromContext(r.Context())
	return id, claims.HasRole("admin"), nil
}

type createRequest struct {
	Name        string `json:"name"`
	Institution string `json:"institution"`
	Term        string `json:"term"`
	CourseID    int64  `json:"course_id"`
	OwnerID     int64  `json:"owner_id"`
}

func handleCreate(cmd *groupscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req createRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		g, err := cmd.Create(r.Context(), req.Name, req.Institution, req.Term, req.CourseID, req.OwnerID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, NewDTO(g))
	}
}

func handleDelete(cmd *groupscommand.Service) http.HandlerFunc {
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

type changeOwnerRequest struct {
	OwnerID int64 `json:"owner_id"`
}

func handleChangeOwner(cmd *groupscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req changeOwnerRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		g, err := cmd.ChangeOwner(r.Context(), id, req.OwnerID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(g))
	}
}

// handleList — institution из query-параметра используется только для
// admin (см. query.Service.List); teacher и так видит только свои потоки.
func handleList(qry *groupsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		params := pagination.ParseParams(r)
		q := r.URL.Query()
		f := groupsport.ListFilter{Institution: q.Get("institution"), Query: q.Get("q")}
		if len([]rune(f.Query)) > 100 {
			httpx.WriteError(w, apperr.Invalid("поиск не длиннее 100 символов"))
			return
		}
		if s := q.Get("course_id"); s != "" {
			id, err := strconv.ParseInt(s, 10, 64)
			if err != nil || id <= 0 {
				httpx.WriteError(w, apperr.Invalid("неверный курс"))
				return
			}
			f.CourseID = id
		}
		list, total, err := qry.ListPage(r.Context(), actorID, isAdmin, f, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		page := pagination.NewPage(NewDTOList(list), params, total)
		if len(list) == params.Limit {
			page.NextCursor = list[len(list)-1].ID()
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

func handleGet(qry *groupsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		g, err := qry.Get(r.Context(), actorID, isAdmin, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(g))
	}
}

type memberRequest struct {
	UserID int64 `json:"user_id"`
}

func handleAddMember(cmd *groupscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req memberRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if err := cmd.AddMember(r.Context(), actorID, isAdmin, id, req.UserID); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleRemoveMember(cmd *groupscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, err := strconv.ParseInt(chi.URLParam(r, "userID"), 10, 64)
		if err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный id студента"))
			return
		}
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if err := cmd.RemoveMember(r.Context(), actorID, isAdmin, id, userID); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type sendNoteRequest struct {
	Text string `json:"text"`
}

func handleSendNote(cmd *groupscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, err := strconv.ParseInt(chi.URLParam(r, "userID"), 10, 64)
		if err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный id студента"))
			return
		}
		var req sendNoteRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if err := cmd.SendNote(r.Context(), actorID, isAdmin, id, userID, req.Text); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleSummary(qry *groupsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		sum, err := qry.Summary(r.Context(), actorID, isAdmin, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newSummaryDTO(sum))
	}
}

func handleRoster(qry *groupsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		roster, err := qry.Roster(r.Context(), actorID, isAdmin, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newRosterDTOList(roster))
	}
}

func handleReviewQueue(qry *groupsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		params := pagination.ParseParams(r)
		queue, total, err := qry.ReviewQueue(r.Context(), actorID, isAdmin, id, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		page := pagination.NewPage(newReviewQueueDTOList(queue), params, total)
		if len(queue) == params.Limit {
			page.NextCursor = queue[len(queue)-1].SubmissionID
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}
