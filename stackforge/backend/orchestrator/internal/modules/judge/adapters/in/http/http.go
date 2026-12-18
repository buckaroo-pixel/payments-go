package http

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"

	judgecommand "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/application/command"
	judgedomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/domain"
	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/httpx"
)

// RegisterRoutes монтирует HTTP-адаптер модуля.
func RegisterRoutes(r chi.Router, cmd *judgecommand.Service) {
	r.Post("/judge/submit", handleSubmit(cmd))
}

func handleSubmit(cmd *judgecommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req judgedomain.SubmitRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SourceCode == "" || req.LanguageID == 0 {
			http.Error(w, "обязательны source_code и language_id", http.StatusBadRequest)
			return
		}

		result, err := cmd.Submit(r.Context(), req)
		if err != nil {
			log.Printf("judge submit: %v", err)
			http.Error(w, "не удалось отправить код на проверку", http.StatusInternalServerError)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, result)
	}
}
