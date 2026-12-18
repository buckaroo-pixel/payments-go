package http

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// RoleChanger — узкий порт HTTP-слоя на command.Service (ровно одна
// операция): так хендлер тестируется без Postgres.
type RoleChanger interface {
	ChangeRole(ctx context.Context, actorID, targetID int64, role string) (*usersdomain.User, error)
}

// RegisterAdminRoleRoutes — смена роли пользователя, только admin. Гейт
// ставится здесь же, а не снаружи: без него маршрут не имеет смысла.
func RegisterAdminRoleRoutes(r chi.Router, cmd RoleChanger) {
	r.With(auth.RequireRole(usersdomain.RoleAdmin)).Patch("/admin/users/{id}/role", handleChangeRole(cmd))
}

type changeRoleRequest struct {
	Role string `json:"role"`
}

// handleChangeRole — PATCH /admin/users/{id}/role {"role": "teacher"}.
// Отвечает обновлённым пользователем. В токене самого пользователя роль
// сменится при его следующем /auth/refresh (не позже 15 минут).
func handleChangeRole(cmd RoleChanger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteJSONError(w, http.StatusInternalServerError, "нет claims в контексте")
			return
		}
		targetID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil || targetID <= 0 {
			httpx.WriteError(w, apperr.Invalid("некорректный id пользователя"))
			return
		}
		var req changeRoleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		u, err := cmd.ChangeRole(r.Context(), actorID, targetID, req.Role)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(u))
	}
}
