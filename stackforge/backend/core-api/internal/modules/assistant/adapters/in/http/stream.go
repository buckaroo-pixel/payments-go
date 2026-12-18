package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	assistantcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/command"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

const (
	// streamWriteDeadline — дедлайн на каждую запись; общий WriteTimeout
	// сервера (120 с) долгоживущий ответ иначе оборвал бы (тот же приём, что у
	// notifications/adapters/in/http/http.go.handleStream).
	streamWriteDeadline = 30 * time.Second
	// streamPing — пока движок думает над первым токеном (или между
	// редкими дельтами), соединение не должно выглядеть "тихим" дольше
	// read-таймаута реверс-прокси перед Next.js (у nginx дефолт — 60 с);
	// тот же приём и тот же интервал, что у notifications (streamPing).
	streamPing = 25 * time.Second
)

// sendMessageRequest — три режима одного эндпоинта: обычное сообщение
// (text), правка вопроса (text + edit_message_id) и ответ заново
// (regenerate, без текста).
type sendMessageRequest struct {
	Text          string `json:"text"`
	EditMessageID int64  `json:"edit_message_id"`
	Regenerate    bool   `json:"regenerate"`
}

// handleSendMessage — SSE-ответ Stacky. Движок стримит дельты синхронно
// внутри вызова cmd.SendMessage (как у judge.Submit — без канала), поэтому
// он выполняется в отдельной горутине: это освобождает основную горутину
// слать keep-alive пинги в паузах между дельтами. Без пингов долгая пауза
// перед первым токеном (или между редкими дельтами) выглядела бы для
// реверс-прокси "тихим" соединением и рвалась бы по его read-таймауту
// раньше, чем движок успевает ответить. Запись в w идёт из двух горутин
// разом, поэтому — под одним мьютексом.
func handleSendMessage(cmd *assistantcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		threadID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		var req sendMessageRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		h := w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)

		rc := http.NewResponseController(w)
		var mu sync.Mutex
		write := func(raw string) bool {
			mu.Lock()
			defer mu.Unlock()
			_ = rc.SetWriteDeadline(time.Now().Add(streamWriteDeadline))
			if _, err := io.WriteString(w, raw); err != nil {
				return false
			}
			return rc.Flush() == nil
		}
		writeEvent := func(event, data string) bool { return write("event: " + event + "\ndata: " + data + "\n\n") }

		onDelta := func(delta string) error {
			payload, _ := json.Marshal(map[string]string{"text": delta})
			if !writeEvent("delta", string(payload)) {
				return errors.New("клиент отключился")
			}
			return nil
		}

		// Шаги агента (вызовы инструментов) идут теми же SSE-событиями:
		// step_start — вызов начат (подпись для интерфейса), step_done — итог
		// со сводкой и карточками найденного.
		sink := assistantcommand.Stream{
			Delta: onDelta,
			StepStart: func(id, name, label string) error {
				payload, _ := json.Marshal(map[string]string{"id": id, "name": name, "label": label})
				if !writeEvent("step_start", string(payload)) {
					return errors.New("клиент отключился")
				}
				return nil
			},
			StepDone: func(step assistantdomain.Step) error {
				payload, _ := json.Marshal(newStepDTO(step))
				if !writeEvent("step_done", string(payload)) {
					return errors.New("клиент отключился")
				}
				return nil
			},
		}

		// Буфер 1 — горутина не подвисает, даже если обработчик уже вышел
		// по отключению клиента (см. case <-r.Context().Done() ниже).
		type outcome struct {
			turn *assistantcommand.Turn
			err  error
		}
		done := make(chan outcome, 1)
		go func() {
			var turn *assistantcommand.Turn
			var err error
			switch {
			case req.Regenerate:
				turn, err = cmd.Regenerate(r.Context(), userID, threadID, sink)
			case req.EditMessageID > 0:
				turn, err = cmd.EditMessage(r.Context(), userID, threadID, req.EditMessageID, req.Text, sink)
			default:
				turn, err = cmd.SendMessage(r.Context(), userID, threadID, req.Text, sink)
			}
			done <- outcome{turn, err}
		}()

		ping := time.NewTicker(streamPing)
		defer ping.Stop()
		for {
			select {
			case res := <-done:
				if err := res.err; err != nil {
					msg := "внутренняя ошибка"
					if appErr, ok := apperr.As(err); ok {
						msg = appErr.Msg
					}
					payload, _ := json.Marshal(map[string]string{"error": msg})
					writeEvent("error", string(payload))
					return
				}
				// id нужны клиенту для правки вопроса и перегенерации ответа.
				payload, _ := json.Marshal(map[string]int64{
					"user_message_id":      res.turn.User.ID(),
					"assistant_message_id": res.turn.Assistant.ID(),
				})
				writeEvent("done", string(payload))
				return
			case <-ping.C:
				if !write(": ping\n\n") {
					return
				}
			case <-r.Context().Done():
				return
			}
		}
	}
}
