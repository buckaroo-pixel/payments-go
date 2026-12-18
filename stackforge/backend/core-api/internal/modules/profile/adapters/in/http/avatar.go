package http

import (
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/avatar"
	profilequery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/profile/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// avatarDTO — аватар в ответе /me: выбор по слотам (для конструктора),
// пояс по рангу и рамка, которая ему положена.
type avatarDTO struct {
	avatar.Choice
	Belt  string `json:"belt"`
	Frame string `json:"frame"`
}

// frameDTO — рамка аватара пользователя (GET /users/{id}/avatar-frame):
// рамку рисует фронт поверх картинки, id — имя её файла.
type frameDTO struct {
	Belt       string `json:"belt"`
	BeltLabel  string `json:"belt_label"`
	Frame      string `json:"frame"`
	FrameLabel string `json:"frame_label"`
}

type catalogVariantDTO struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type catalogSlotDTO struct {
	ID       string              `json:"id"`
	Label    string              `json:"label"`
	Variants []catalogVariantDTO `json:"variants"`
}

type catalogDTO struct {
	Version int              `json:"version"`
	Slots   []catalogSlotDTO `json:"slots"`
	Forbid  []avatar.Pair    `json:"forbid"`
}

func registerAvatarRoutes(r chi.Router, qry *profilequery.Service, rnd *avatar.Renderer) {
	r.Get("/avatar/catalog", handleAvatarCatalog(rnd.Catalog()))
	r.Get("/avatar/preview.{ext}", handleAvatarPreview(rnd))
	r.Get("/users/{id}/avatar.{ext}", handleUserAvatar(qry, rnd))
	r.Get("/users/{id}/avatar-frame", handleUserAvatarFrame(qry, rnd.Catalog()))
}

// handleAvatarCatalog — слоты и варианты конструктора с подписями и
// запрещёнными парами; маски и палитры наружу не отдаются, картинки рисует
// сервер (предпросмотр).
func handleAvatarCatalog(cat *avatar.Catalog) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slots := make([]catalogSlotDTO, 0, len(cat.Slots()))
		for _, s := range cat.Slots() {
			vs := make([]catalogVariantDTO, 0, len(s.Variants))
			for _, v := range s.Variants {
				vs = append(vs, catalogVariantDTO{ID: v.ID, Label: v.Label})
			}
			slots = append(slots, catalogSlotDTO{ID: s.ID, Label: s.Label, Variants: vs})
		}
		forbid := append(make([]avatar.Pair, 0, len(cat.Forbid())), cat.Forbid()...)
		httpx.WriteJSON(w, http.StatusOK, catalogDTO{Version: cat.Version(), Slots: slots, Forbid: forbid})
	}
}

// handleAvatarPreview — картинка по выбору из query (конструктор, плитки
// вариантов). Результат определяется адресом целиком — кэш на год.
func handleAvatarPreview(rnd *avatar.Renderer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, ok := formatOf(r)
		if !ok {
			httpx.WriteError(w, apperr.NotFound("нет такого формата"))
			return
		}
		q := r.URL.Query()
		ch := avatar.Choice{Background: q.Get("background"), Helmet: q.Get("helmet"), Lower: q.Get("lower"), Crest: q.Get("crest")}
		if !rnd.Catalog().Known(ch) {
			httpx.WriteError(w, apperr.Invalid("нет такого варианта аватара"))
			return
		}
		writeAvatar(w, r, rnd, ch, f, "public, max-age=31536000, immutable")
	}
}

// handleUserAvatar — аватар пользователя: его выбор (или по умолчанию).
// Меняется при сохранении аватара, поэтому кэш короткий, а повторный запрос
// дешёвый (ETag → 304). Рамка по рангу — отдельно (handleUserAvatarFrame).
func handleUserAvatar(qry *profilequery.Service, rnd *avatar.Renderer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, ok := formatOf(r)
		if !ok {
			httpx.WriteError(w, apperr.NotFound("нет такого формата"))
			return
		}
		userID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil {
			httpx.WriteError(w, apperr.Invalid("некорректный id"))
			return
		}
		ch, _, found, err := qry.Avatar(r.Context(), userID)
		if err != nil {
			log.Printf("аватар пользователя %d: %v", userID, err)
			httpx.WriteError(w, err)
			return
		}
		if !found {
			httpx.WriteError(w, apperr.NotFound("пользователь не найден"))
			return
		}
		writeAvatar(w, r, rnd, ch, f, "private, max-age=60")
	}
}

// handleUserAvatarFrame — рамка аватара пользователя по его рангу (ступень
// дана, иначе кю). Меняется с ростом ранга — кэш короткий.
func handleUserAvatarFrame(qry *profilequery.Service, cat *avatar.Catalog) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil {
			httpx.WriteError(w, apperr.Invalid("некорректный id"))
			return
		}
		_, belt, found, err := qry.Avatar(r.Context(), userID)
		if err != nil {
			log.Printf("рамка аватара пользователя %d: %v", userID, err)
			httpx.WriteError(w, err)
			return
		}
		if !found {
			httpx.WriteError(w, apperr.NotFound("пользователь не найден"))
			return
		}
		frame := cat.FrameFor(belt)
		w.Header().Set("Cache-Control", "private, max-age=60")
		httpx.WriteJSON(w, http.StatusOK, frameDTO{Belt: belt, BeltLabel: cat.BeltLabel(belt), Frame: frame.ID, FrameLabel: frame.Label})
	}
}

// formatOf — формат по расширению; png с ?scale=2 — 64 px.
func formatOf(r *http.Request) (avatar.Format, bool) {
	switch chi.URLParam(r, "ext") {
	case "svg":
		return avatar.FormatSVG, true
	case "png":
		if r.URL.Query().Get("scale") == "2" {
			return avatar.FormatPNG2x, true
		}
		return avatar.FormatPNG, true
	}
	return "", false
}

func writeAvatar(w http.ResponseWriter, r *http.Request, rnd *avatar.Renderer, ch avatar.Choice, f avatar.Format, cacheControl string) {
	etag := `"` + rnd.Key(ch, f) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", cacheControl)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body, err := rnd.Render(ch, f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if f == avatar.FormatSVG {
		w.Header().Set("Content-Type", "image/svg+xml")
	} else {
		w.Header().Set("Content-Type", "image/png")
	}
	_, _ = w.Write(body)
}
