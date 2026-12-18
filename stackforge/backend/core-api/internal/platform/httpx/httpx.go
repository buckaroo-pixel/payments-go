// Package httpx — общие хелперы HTTP-адаптеров всех модулей: единый
// JSON-конверт ответа/ошибки, разбор стандартных параметров запроса. Без
// этого пакета каждый модуль изобретал бы свой формат ответа при вынесении
// в отдельный сервис.
package httpx

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// errorResponse — единый конверт ошибки для всех ответов API.
type errorResponse struct {
	Error string `json:"error"`
}

// WriteJSONError — единая точка записи ошибки в JSON-конверте. http.Error
// напрямую в хендлерах не использовать — тогда часть ответов API будет
// text/plain, а часть JSON.
func WriteJSONError(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, errorResponse{Error: msg})
}

// WriteError сопоставляет доменную ошибку (apperr) с HTTP-кодом в одном
// месте — хендлерам не нужно знать про статусы конкретных доменных ошибок.
func WriteError(w http.ResponseWriter, err error) {
	if appErr, ok := apperr.As(err); ok {
		status := http.StatusInternalServerError
		switch appErr.Kind {
		case apperr.KindInvalid:
			status = http.StatusBadRequest
		case apperr.KindNotFound:
			status = http.StatusNotFound
		case apperr.KindConflict:
			status = http.StatusConflict
		case apperr.KindForbidden:
			status = http.StatusForbidden
		case apperr.KindUnavailable:
			status = http.StatusServiceUnavailable
		}
		WriteJSONError(w, status, appErr.Msg)
		return
	}
	log.Printf("internal error: %v", err)
	WriteJSONError(w, http.StatusInternalServerError, "внутренняя ошибка")
}

func ParseIDParam(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		return 0, apperr.Invalid("невалидный id")
	}
	return id, nil
}

// RequireCurrentUserID — id текущего пользователя из JWT, с готовым
// ответом на ошибку: общий паттерн у всех хендлеров, которым нужно
// действие "от имени текущего пользователя".
func RequireCurrentUserID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		log.Printf("current user: %v", err)
		WriteJSONError(w, http.StatusInternalServerError, "не удалось определить пользователя")
		return 0, false
	}
	return userID, true
}
