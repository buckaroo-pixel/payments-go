package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	invitescommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/command"
	invitesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/query"
	invitesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// DTO — приглашение в списке для преподавателя/админа (ростер приглашений
// курса). Токен сюда намеренно не входит — это одноразовый секрет,
// отдаётся клиенту только один раз, в ответе на создание (см.
// createResponse). Исключение — многоразовая ссылка: её токен виден в
// списке, чтобы ссылку можно было скопировать снова.
type DTO struct {
	ID         int64      `json:"id"`
	CourseID   int64      `json:"course_id"`
	Email      *string    `json:"email"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RedeemedAt *time.Time `json:"redeemed_at"`
	CreatedAt  time.Time  `json:"created_at"`
	// Многоразовая ссылка: MaxUses nil — без лимита; Token отдаётся только
	// для неё — ссылку нужно уметь скопировать снова (преподавателю/админу).
	MultiUse  bool   `json:"multi_use"`
	MaxUses   *int   `json:"max_uses"`
	UsesCount int    `json:"uses_count"`
	Token     string `json:"token,omitempty"`
}

func NewDTO(i *invitesdomain.Invite) DTO {
	return DTO{
		ID:         i.ID(),
		CourseID:   i.CourseID(),
		Email:      i.Email(),
		ExpiresAt:  i.ExpiresAt(),
		RedeemedAt: i.RedeemedAt(),
		CreatedAt:  i.CreatedAt(),
		MultiUse:   i.MultiUse(),
		MaxUses:    i.MaxUses(),
		UsesCount:  i.UsesCount(),
		Token:      reusableToken(i),
	}
}

func reusableToken(i *invitesdomain.Invite) string {
	if i.MultiUse() {
		return i.Token()
	}
	return ""
}

func NewDTOList(list []*invitesdomain.Invite) []DTO {
	dtos := make([]DTO, len(list))
	for i, inv := range list {
		dtos[i] = NewDTO(inv)
	}
	return dtos
}

// RegisterRoutes монтирует HTTP-адаптер модуля. redeem — единственный
// маршрут без canGradeAndView: гасить приглашение должен любой
// аутентифицированный пользователь, сам за себя.
func RegisterRoutes(r chi.Router, cmd *invitescommand.Service, qry *invitesquery.Service, canGradeAndView func(http.Handler) http.Handler) {
	r.With(canGradeAndView).Post("/courses/{id}/invites", handleCreate(cmd))
	r.With(canGradeAndView).Get("/courses/{id}/invites", handleList(qry))
	r.With(canGradeAndView).Delete("/invites/{id}", handleRevoke(cmd))
	r.Post("/invites/{token}/redeem", handleRedeem(cmd))
}

type createRequest struct {
	Email    *string `json:"email"`
	TTLHours *int    `json:"ttl_hours"`
	// MultiUse — многоразовая ссылка (без email); MaxUses — лимит записей.
	MultiUse bool `json:"multi_use"`
	MaxUses  *int `json:"max_uses"`
}

// createResponse — единственное место, где токен приглашения уходит наружу:
// клиенту он нужен сразу после создания, чтобы собрать ссылку для отправки.
// DTO (используемый дальше в handleList) его не содержит.
type createResponse struct {
	DTO
	Token string `json:"token"`
}

// handleCreate создаёт приглашение на курс — именное (если указан email)
// или ссылочное (иначе).
func handleCreate(cmd *invitescommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		var req createRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		var ttl time.Duration
		if req.TTLHours != nil {
			ttl = time.Duration(*req.TTLHours) * time.Hour
		}

		var inv *invitesdomain.Invite
		if req.Email != nil && *req.Email != "" {
			inv, err = cmd.CreateManual(r.Context(), courseID, userID, *req.Email, ttl)
		} else if req.MultiUse {
			inv, err = cmd.CreateReusableLink(r.Context(), courseID, userID, ttl, req.MaxUses)
		} else {
			inv, err = cmd.CreateLink(r.Context(), courseID, userID, ttl)
		}
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, createResponse{DTO: NewDTO(inv), Token: inv.Token()})
	}
}

// handleList отдаёт страницу приглашений курса — для преподавателя/админа.
// Без токенов (см. DTO). ?state=pending (по умолчанию) — только ждущие,
// ?state=all — вся история; limit/cursor — общая keyset-пагинация.
func handleList(qry *invitesquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		params := pagination.ParseParams(r)
		list, total, err := qry.ListByCourse(r.Context(), courseID, r.URL.Query().Get("state"), params.Limit, params.Cursor)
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

// handleRevoke отзывает ещё не погашенное приглашение.
func handleRevoke(cmd *invitescommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		if err := cmd.Revoke(r.Context(), id); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type redeemResponse struct {
	CourseID int64 `json:"course_id"`
}

// handleRedeem гасит приглашение по токену из ссылки — для текущего
// пользователя. Токен — строка из URL, не числовой id, поэтому не
// httpx.ParseIDParam.
func handleRedeem(cmd *invitescommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := chi.URLParam(r, "token")

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		inv, err := cmd.Redeem(r.Context(), token, userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, redeemResponse{CourseID: inv.CourseID()})
	}
}
