package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// searchItemDTO — строка пикера пользователей: ровно то, что нужно, чтобы
// опознать человека в списке, без дат и флагов профиля.
type searchItemDTO struct {
	ID          int64     `json:"id"`
	Email       string    `json:"email"`
	Nickname    string    `json:"nickname"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
}

type searchResponse struct {
	Items []searchItemDTO `json:"items"`
}

func newSearchResponse(list []*usersdomain.User) searchResponse {
	items := make([]searchItemDTO, len(list))
	for i, u := range list {
		items[i] = searchItemDTO{ID: u.ID(), Email: u.Email(), Nickname: u.Nickname(), DisplayName: u.DisplayName(), Role: u.Role(), CreatedAt: u.CreatedAt()}
	}
	return searchResponse{Items: items}
}

// RegisterAdminRoutes монтирует админские маршруты users. canManage — только
// admin: ответ содержит email, чужие почты не-admin не показываем.
func RegisterAdminRoutes(r chi.Router, qry *usersquery.Service, canManage func(http.Handler) http.Handler) {
	r.With(canManage).Get("/admin/users", handleSearch(qry))
	r.With(canManage).Get("/admin/user-directory", handleDirectory(qry))
}

// RegisterStaffRoutes — пикер студентов для преподавателя и админа
// (добавление в поток). canStaff — teacher или admin.
func RegisterStaffRoutes(r chi.Router, qry *usersquery.Service, canStaff func(http.Handler) http.Handler) {
	r.With(canStaff).Get("/users/students", handleSearchStudents(qry))
}

// RegisterPublicSearchRoutes — поиск соперника по нику для любого
// авторизованного пользователя. Роут монтируется внутри общей auth-группы;
// приватные поля пользователя в ответ не входят.
func RegisterPublicSearchRoutes(r chi.Router, qry *usersquery.Service) {
	r.Get("/users/search", handleSearchPublic(qry))
}

// studentItemDTO — строка пикера студентов: без email, преподавателю чужие
// адреса не нужны.
type studentItemDTO struct {
	ID          int64  `json:"id"`
	Nickname    string `json:"nickname"`
	DisplayName string `json:"display_name"`
}

// handleSearchStudents — GET /users/students?q= — студенты по префиксу ника.
func handleSearchStudents(qry *usersquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := qry.SearchStudents(r.Context(), r.URL.Query().Get("q"))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		items := make([]studentItemDTO, len(list))
		for i, u := range list {
			items[i] = studentItemDTO{ID: u.ID(), Nickname: u.Nickname(), DisplayName: u.DisplayName()}
		}
		httpx.WriteJSON(w, http.StatusOK, map[string][]studentItemDTO{"items": items})
	}
}

func handleSearchPublic(qry *usersquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := qry.SearchPublic(r.Context(), r.URL.Query().Get("q"))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		items := make([]studentItemDTO, len(list))
		for i, u := range list {
			items[i] = studentItemDTO{ID: u.ID(), Nickname: u.Nickname(), DisplayName: u.DisplayName()}
		}
		httpx.WriteJSON(w, http.StatusOK, map[string][]studentItemDTO{"items": items})
	}
}

// handleSearch — GET /admin/users?q=&role= — поиск для пикеров админки
// (владелец потока, студент в поток), см. usersquery.Service.Search.
func handleSearch(qry *usersquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := qry.Search(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("role"))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newSearchResponse(list))
	}
}

// DirectoryItemDTO — строка списка пользователей админа.
type DirectoryItemDTO struct {
	ID            int64      `json:"id"`
	Email         string     `json:"email"`
	Nickname      string     `json:"nickname"`
	FirstName     string     `json:"first_name"`
	LastName      string     `json:"last_name"`
	DisplayName   string     `json:"display_name"`
	Role          string     `json:"role"`
	EmailVerified bool       `json:"email_verified"`
	CreatedAt     time.Time  `json:"created_at"`
	LastSeenAt    *time.Time `json:"last_seen_at"`
	BlockedAt     *time.Time `json:"blocked_at"`
	BlockedReason string     `json:"blocked_reason"`
}

// NewDirectoryItemDTO — DTO пользователя админа; LastSeenAt nil — не заходил.
func NewDirectoryItemDTO(u *usersdomain.User, lastSeenAt *time.Time) DirectoryItemDTO {
	return DirectoryItemDTO{
		ID: u.ID(), Email: u.Email(), Nickname: u.Nickname(), FirstName: u.FirstName(), LastName: u.LastName(),
		DisplayName: u.DisplayName(), Role: u.Role(), EmailVerified: u.EmailVerified(), CreatedAt: u.CreatedAt(),
		LastSeenAt: lastSeenAt, BlockedAt: u.BlockedAt(), BlockedReason: u.BlockedReason(),
	}
}

// handleDirectory — GET /admin/user-directory?q=&role=&status=&sort=&limit=&cursor=
// — страница пользователей для экрана «Пользователи» (в отличие от пикера
// GET /admin/users: пагинация, статусы, порядок, число найденных).
func handleDirectory(qry *usersquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		params := pagination.ParseOffsetParams(r)
		v := r.URL.Query()
		list, total, err := qry.ListAdmin(r.Context(), usersport.AdminFilter{
			Q: v.Get("q"), Role: v.Get("role"), Status: v.Get("status"), Sort: v.Get("sort"),
			Limit: params.Limit, Offset: params.Offset,
		})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		items := make([]DirectoryItemDTO, len(list))
		for i, it := range list {
			items[i] = NewDirectoryItemDTO(it.User, it.LastSeenAt)
		}
		httpx.WriteJSON(w, http.StatusOK, pagination.NewOffsetPage(items, params, total))
	}
}
