package http

import (
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/avatar"
	profilequery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/profile/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

func RegisterRoutes(r chi.Router, qry *profilequery.Service, rnd *avatar.Renderer) {
	r.Get("/me", handleMe(qry))
	r.Get("/profiles/{nickname}", handlePublicProfile(qry))
	registerAvatarRoutes(r, qry, rnd)
}

// userDTO — публичная часть профиля пользователя; JSON-поля совпадают с
// контрактом /me (плоско встраиваются в ответ).
type userDTO struct {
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

// rankDTO — ранг додзё (кю) в ответе /me.
type rankDTO struct {
	Kyu           int    `json:"kyu"`
	Points        int    `json:"points"`
	Virtue        string `json:"virtue"`
	NextThreshold int    `json:"next_threshold,omitempty"`
}

// danDTO — дан по рейтингу дуэлей; в ответе отсутствует (omitempty на самом
// Dan в meResponse), пока рейтинг ниже 1-го дана.
type danDTO struct {
	Dan           int    `json:"dan"`
	Virtue        string `json:"virtue"`
	NextThreshold int    `json:"next_threshold,omitempty"`
}

type meResponse struct {
	userDTO
	// NicknameChangeableAt — когда можно сменить ник; нет поля — можно сейчас.
	NicknameChangeableAt *time.Time `json:"nickname_changeable_at,omitempty"`
	Roles                []string   `json:"roles"`
	Rank                 rankDTO    `json:"rank"`
	// DuelRating — рейтинг дуэлей (Эло), отдельный трек поверх кю-лестницы.
	DuelRating int `json:"duel_rating"`
	// DuelWins/DuelLosses — только рейтинговые завершённые дуэли (см. duels,
	// WinsLossesBatch) — карточка ранга на Главной.
	DuelWins   int     `json:"duel_wins"`
	DuelLosses int     `json:"duel_losses"`
	Dan        *danDTO `json:"dan,omitempty"`
	// Avatar — аватар-конструктор: выбор по слотам (или по умолчанию) и пояс.
	Avatar avatarDTO `json:"avatar"`
}

// handleMe возвращает профиль текущего пользователя вместе с ролями из
// токена, текущим рангом додзё и рейтингом дуэлей. Пользователь
// гарантированно существует (создан при регистрации, см. users, Create) —
// заводить его на лету не нужно.
func handleMe(qry *profilequery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteJSONError(w, http.StatusInternalServerError, "нет claims в контексте")
			return
		}
		claims, _ := auth.ClaimsFromContext(r.Context())

		p, err := qry.Get(r.Context(), userID)
		if err != nil {
			log.Printf("получение профиля %d: %v", userID, err)
			httpx.WriteError(w, err)
			return
		}

		var dan *danDTO
		if p.Dan != nil {
			d := danDTO(*p.Dan)
			dan = &d
		}

		httpx.WriteJSON(w, http.StatusOK, meResponse{
			userDTO: userDTO{
				ID: p.User.ID, Email: p.User.Email, EmailVerified: p.User.EmailVerified, Role: p.User.Role,
				Nickname: p.User.Nickname, FirstName: p.User.FirstName, LastName: p.User.LastName,
				DisplayName: p.User.DisplayName, Bio: p.User.Bio, CreatedAt: p.User.CreatedAt, UpdatedAt: p.User.UpdatedAt,
			},
			NicknameChangeableAt: p.User.NicknameChangeableAt,
			Roles:                claims.Roles,
			Rank:                 rankDTO(p.Rank),
			DuelRating:           p.DuelRating,
			DuelWins:             p.DuelWins,
			DuelLosses:           p.DuelLosses,
			Dan:                  dan,
			Avatar:               avatarDTO{Choice: p.Avatar, Belt: p.Belt, Frame: avatar.Kabuto().FrameFor(p.Belt).ID},
		})
	}
}

// publicProfileResponse — публичный профиль (GET /profiles/{nickname}):
// то, что видно любому вошедшему. Почты, подтверждения и ролей из токена
// здесь нет — только то, что человек и так показывает в лидерборде и
// обсуждениях, плюс «о себе».
type publicProfileResponse struct {
	ID          int64     `json:"id"`
	Nickname    string    `json:"nickname"`
	DisplayName string    `json:"display_name"`
	Bio         string    `json:"bio"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
	Rank        rankDTO   `json:"rank"`
	DuelRating  int       `json:"duel_rating"`
	DuelWins    int       `json:"duel_wins"`
	DuelLosses  int       `json:"duel_losses"`
	Dan         *danDTO   `json:"dan,omitempty"`
	// Frame — рамка аватара по рангу (картинку шлема отдаёт
	// /users/{id}/avatar.svg).
	Frame string `json:"frame"`
}

func handlePublicProfile(qry *profilequery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := qry.GetByNickname(r.Context(), chi.URLParam(r, "nickname"))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var dan *danDTO
		if p.Dan != nil {
			d := danDTO(*p.Dan)
			dan = &d
		}
		httpx.WriteJSON(w, http.StatusOK, publicProfileResponse{
			ID: p.User.ID, Nickname: p.User.Nickname, DisplayName: p.User.DisplayName, Bio: p.User.Bio,
			Role: p.User.Role, CreatedAt: p.User.CreatedAt,
			Rank: rankDTO(p.Rank), DuelRating: p.DuelRating, DuelWins: p.DuelWins, DuelLosses: p.DuelLosses, Dan: dan,
			Frame: avatar.Kabuto().FrameFor(p.Belt).ID,
		})
	}
}
