// Package http — HTTP-адаптер модуля users. /me (композиция с рангом и
// рейтингом дуэлей) в этот модуль не входит — см. internal/profile: users
// не должен зависеть от rank/duels, а именно это случилось бы, отдай мы им
// composed-эндпоинт напрямую.
package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/avatar"
	userscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/command"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// DTO — то, что уходит наружу через REST (внутреннее представление агрегата
// не протекает в API). password_hash сюда осознанно не входит.
type DTO struct {
	ID            int64     `json:"id"`
	Email         string    `json:"email"`
	EmailVerified bool      `json:"email_verified"`
	Role          string    `json:"role"`
	Nickname      string    `json:"nickname"`
	FirstName     string    `json:"first_name"`
	LastName      string    `json:"last_name"`
	DisplayName   string    `json:"display_name"`
	Bio           string    `json:"bio"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func NewDTO(u *usersdomain.User) DTO {
	return DTO{
		ID:            u.ID(),
		Email:         u.Email(),
		EmailVerified: u.EmailVerified(),
		Role:          u.Role(),
		Nickname:      u.Nickname(),
		FirstName:     u.FirstName(),
		LastName:      u.LastName(),
		DisplayName:   u.DisplayName(),
		Bio:           u.Bio(),
		CreatedAt:     u.CreatedAt(),
		UpdatedAt:     u.UpdatedAt(),
	}
}

func RegisterRoutes(r chi.Router, cmd *userscommand.Service) {
	r.Patch("/me/profile", handleUpdateProfile(cmd))
	r.Get("/me/nickname-suggestion", handleSuggestNickname(cmd))
	r.Put("/me/avatar", handleSetAvatar(cmd))
}

// handleSetAvatar сохраняет выбор из конструктора аватара; ответ — тот же
// выбор (картинку отдаёт profile по /users/{id}/avatar.svg).
func handleSetAvatar(cmd *userscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteJSONError(w, http.StatusInternalServerError, "нет claims в контексте")
			return
		}
		var req avatar.Choice
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		if err := cmd.SetAvatar(r.Context(), userID, req); err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, req)
	}
}

type updateProfileRequest struct {
	Nickname  string `json:"nickname"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	// Bio — nil (поля нет в запросе) — «о себе» не меняется.
	Bio *string `json:"bio"`
}

// handleUpdateProfile — самообслуживание: студент/преподаватель правит свой
// ник/имя/фамилию. Ничего из этого не уникально и не влияет на логин
// (логин — email, задан при регистрации, здесь вообще не меняется).
func handleUpdateProfile(cmd *userscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteJSONError(w, http.StatusInternalServerError, "нет claims в контексте")
			return
		}

		var req updateProfileRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		u, err := cmd.UpdateProfile(r.Context(), userID, req.Nickname, req.FirstName, req.LastName, req.Bio)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(u))
	}
}

// handleSuggestNickname отдаёт свободный случайный ник: {"nickname": "swift_fox_482"}.
func handleSuggestNickname(cmd *userscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nick, err := cmd.SuggestNickname(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"nickname": nick})
	}
}
