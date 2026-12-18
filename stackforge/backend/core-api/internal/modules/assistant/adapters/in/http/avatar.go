package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/avatar"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// RegisterPublicRoutes — аватар Stacky: статичная картинка, одна на всех,
// без пользовательских данных внутри — публичная, без authSvc.Middleware
// (тот же приём, что у demorequests.RegisterPublicRoutes).
func RegisterPublicRoutes(r chi.Router) {
	r.Get("/assistant/avatar.{ext}", handleStackyAvatar)
}

func handleStackyAvatar(w http.ResponseWriter, r *http.Request) {
	var body []byte
	var contentType string
	switch chi.URLParam(r, "ext") {
	case "svg":
		body, contentType = avatar.StackySVG(), "image/svg+xml"
	case "png":
		scale := 1
		if r.URL.Query().Get("scale") == "2" {
			scale = 2
		}
		var err error
		body, err = avatar.StackyPNG(scale)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		contentType = "image/png"
	default:
		httpx.WriteError(w, apperr.NotFound("нет такого формата"))
		return
	}
	// Образ зашит в бинарник и не меняется без релиза — кэш на год, как у
	// предпросмотра конструктора (не зависит от выбора пользователя).
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(body)
}
