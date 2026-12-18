// Package http — HTTP-адаптер модуля reviews.
package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	reviewscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/application/command"
	reviewsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/application/query"
	reviewsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// SummaryDTO — сводка оценок: сколько отзывов и средняя (до десятых; 0 — отзывов нет).
type SummaryDTO struct {
	Count   int     `json:"count"`
	Average float64 `json:"average"`
}

// ReviewDTO — отзыв для показа. Mine — отзыв текущего пользователя.
type ReviewDTO struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"user_id"`
	AuthorName string    `json:"author_name"`
	Nickname   string    `json:"nickname"`
	Rating     int       `json:"rating"`
	Body       string    `json:"body"`
	Mine       bool      `json:"mine"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// MyReviewDTO — собственный отзыв (null, если не оставлял).
type MyReviewDTO struct {
	Rating int    `json:"rating"`
	Body   string `json:"body"`
}

// ListDTO — страница отзывов: общий конверт плюс сводка и собственный отзыв.
type ListDTO struct {
	Items      []ReviewDTO  `json:"items"`
	Limit      int          `json:"limit"`
	NextCursor int64        `json:"next_cursor,omitempty"`
	TotalCount int          `json:"total_count"`
	Summary    SummaryDTO   `json:"summary"`
	Mine       *MyReviewDTO `json:"mine"`
}

func NewSummaryDTO(s reviewsdomain.Summary) SummaryDTO {
	return SummaryDTO{Count: s.Count, Average: s.Average}
}

// RegisterRoutes монтирует маршруты отзывов. canModerate — админ: может удалить
// чужой отзыв.
func RegisterRoutes(r chi.Router, cmd *reviewscommand.Service, qry *reviewsquery.Service, canModerate func(http.Handler) http.Handler) {
	r.Get("/courses/{id}/reviews", handleList(qry))
	r.Put("/courses/{id}/review", handleRate(cmd))
	r.Delete("/courses/{id}/review", handleRemoveMine(cmd))
	r.With(canModerate).Delete("/courses/{id}/reviews/{userID}", handleRemoveOther(cmd))
}

func handleList(qry *reviewsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		params := pagination.ParseParams(r)
		page, err := qry.List(r.Context(), courseID, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		mine, err := qry.Mine(r.Context(), userID, courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		out := ListDTO{
			Items: make([]ReviewDTO, len(page.Items)), Limit: params.Limit, NextCursor: page.NextCursor,
			TotalCount: page.TotalCount, Summary: NewSummaryDTO(page.Summary),
		}
		for i, v := range page.Items {
			out.Items[i] = ReviewDTO{
				ID: v.ID, UserID: v.UserID, AuthorName: v.AuthorName, Nickname: v.Nickname, Rating: v.Rating, Body: v.Body,
				Mine: v.UserID == userID, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
			}
		}
		if mine != nil {
			out.Mine = &MyReviewDTO{Rating: mine.Rating(), Body: mine.Body()}
		}
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

type rateRequest struct {
	Rating int    `json:"rating"`
	Body   string `json:"body"`
}

func handleRate(cmd *reviewscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req rateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		rv, err := cmd.Rate(r.Context(), userID, courseID, req.Rating, req.Body)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, MyReviewDTO{Rating: rv.Rating(), Body: rv.Body()})
	}
}

func handleRemoveMine(cmd *reviewscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if err := cmd.Remove(r.Context(), userID, courseID); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleRemoveOther(cmd *reviewscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		authorID, err := strconv.ParseInt(chi.URLParam(r, "userID"), 10, 64)
		if err != nil || authorID <= 0 {
			httpx.WriteError(w, apperr.Invalid("некорректный id автора"))
			return
		}
		if err := cmd.Remove(r.Context(), authorID, courseID); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
