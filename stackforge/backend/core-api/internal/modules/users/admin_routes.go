package users

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	usershttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/adapters/in/http"
)

// RegisterAdminRoutes монтирует админские маршруты модуля (поиск
// пользователей для пикеров); canManage — ролевой гейт admin снаружи.
func (m *Module) RegisterAdminRoutes(r chi.Router, canManage func(http.Handler) http.Handler) {
	usershttp.RegisterAdminRoutes(r, m.Query, canManage)
}

// RegisterStaffRoutes — пикер студентов для преподавателя/админа; canStaff —
// ролевой гейт teacher+admin снаружи.
func (m *Module) RegisterStaffRoutes(r chi.Router, canStaff func(http.Handler) http.Handler) {
	usershttp.RegisterStaffRoutes(r, m.Query, canStaff)
}
