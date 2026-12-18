// Package profile — составной модуль «профиль» (/me): без своего агрегата и
// хранилища, только чтение из users, rank и duels. Здесь же показ аватаров:
// картинке нужны и выбор (users), и пояс по рангу (rank, duels).
package profile

import (
	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/avatar"
	profilehttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/profile/adapters/in/http"
	profileport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/profile/application/port"
	profilequery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/profile/application/query"
)

// Module — собранный модуль profile.
type Module struct {
	Query    *profilequery.Service
	renderer *avatar.Renderer
}

// New строит модуль поверх query-сервисов users, rank и duels.
func New(users profileport.UserReader, rank profileport.RankReader, duelRating profileport.DuelRatingReader, dan profileport.DanReader, avatars profileport.AvatarReader) *Module {
	return &Module{
		Query:    profilequery.NewService(users, rank, duelRating, dan, avatars),
		renderer: avatar.NewRenderer(avatar.Kabuto(), avatarCacheSize),
	}
}

// avatarCacheSize — сколько готовых картинок держать в памяти процесса.
// SVG — 3–6 КБ, 4096 штук — около 20 МБ в худшем случае.
const avatarCacheSize = 4096

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router) {
	profilehttp.RegisterRoutes(r, m.Query, m.renderer)
}
