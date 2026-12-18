package http

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	sandboxcommand "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/command"
	sandboxquery "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/query"
	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/httpx"
	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/lifecycle"
)

// RegisterRoutes монтирует HTTP-адаптер модуля.
func RegisterRoutes(r chi.Router, cmd *sandboxcommand.Service, qry *sandboxquery.Service) {
	r.Post("/sandboxes", handleCreate(cmd))
	r.Get("/sandboxes/{id}", handleStatus(qry))
	r.Post("/sandboxes/{id}/exec", handleExec(cmd))
	r.Get("/sandboxes/{id}/terminal", handleTerminal(newTerminalHub(cmd)))
	r.Delete("/sandboxes/{id}", handleDestroy(cmd))
}

type createRequest struct {
	TaskID string `json:"task_id"`
	// TTLMinutes — сколько песочнице жить максимум, считает core-api (дефолт
	// платформы или переопределение задачи), orchestrator только соблюдает.
	TTLMinutes int `json:"ttl_minutes"`
}

func handleCreate(cmd *sandboxcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req createRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TaskID == "" || req.TTLMinutes <= 0 {
			http.Error(w, "обязательны task_id и положительный ttl_minutes", http.StatusBadRequest)
			return
		}

		info, err := cmd.Create(r.Context(), req.TaskID, time.Duration(req.TTLMinutes)*time.Minute)
		if err != nil {
			log.Printf("create sandbox: %v", err)
			http.Error(w, "не удалось создать песочницу", http.StatusInternalServerError)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, info)
	}
}

func handleStatus(qry *sandboxquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")

		info, err := qry.Status(r.Context(), id)
		if err != nil {
			log.Printf("sandbox status %s: %v", id, err)
			http.Error(w, "песочница не найдена", http.StatusNotFound)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, info)
	}
}

type execRequest struct {
	Cmd   []string `json:"cmd"`
	Stdin string   `json:"stdin"`
}

func handleExec(cmd *sandboxcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")

		var req execRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Cmd) == 0 {
			http.Error(w, "обязателен непустой cmd", http.StatusBadRequest)
			return
		}

		result, err := cmd.Exec(r.Context(), id, req.Cmd, req.Stdin)
		if err != nil {
			log.Printf("exec in sandbox %s: %v", id, err)
			http.Error(w, "не удалось выполнить команду", http.StatusInternalServerError)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, result)
	}
}

func handleDestroy(cmd *sandboxcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")

		if err := cmd.Destroy(r.Context(), id); err != nil {
			log.Printf("destroy sandbox %s: %v", id, err)
			http.Error(w, "не удалось удалить песочницу", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// upgrader — без проверки Origin: источник трафика всегда terminal-proxy
// (nginx) внутри docker-сети, доступ он уже проверил по токену из query
// (auth_request → core-api), cookie-сессий тут нет — подделать запрос со
// стороннего сайта нечем. Проверку нужно выключать явно: нулевой
// websocket.Upgrader{} сверяет Origin с Host и отдаёт 403, а Origin у
// браузера — адрес сайта (stage.stackforge.su), Host — orchestrator:8081;
// из-за этого терминал на стейджинге не открывался.
var upgrader = websocket.Upgrader{CheckOrigin: allowAnyOrigin}

func allowAnyOrigin(*http.Request) bool { return true }

const (
	defaultTerminalCols = 80
	defaultTerminalRows = 24
)

// resizeMessage — единственное control-сообщение протокола, текстовым
// фреймом. Всё остальное (бинарные фреймы в обе стороны) — сырые байты
// терминала, без обёрток и префиксов.
type resizeMessage struct {
	Type string `json:"type"`
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// Keepalive WS: сервер шлёт ping, браузер отвечает pong сам. Без этого
// промежуточные прокси (nginx, внешний TLS-терминатор) рвут молчащее
// соединение — а терминал молчит, пока студент думает.
const (
	terminalPingEvery = 20 * time.Second
	terminalPongWait  = 60 * time.Second
)

// handleTerminal — WS-мост между браузером и интерактивным bash внутри
// песочницы (см. sandboxport.Sandbox.AttachTerminal). Протокол простой:
// бинарные фреймы — сырой ввод/вывод терминала в обе стороны, текстовые —
// только resize, JSON {type,cols,rows}. Начальный размер приходит query-
// параметрами (nginx прокидывает исходный URL браузера без изменений).
// Шелл живёт в terminalHub и переживает обрыв соединения: браузер
// переподключается к тому же шеллу и получает недавний вывод.
func handleTerminal(hub *terminalHub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		cols := queryUint16(r, "cols", defaultTerminalCols)
		rows := queryUint16(r, "rows", defaultTerminalRows)

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("апгрейд WS терминала песочницы %s: %v", id, err)
			return
		}
		defer conn.Close()

		term, err := hub.acquire(id, cols, rows)
		if err != nil {
			log.Printf("подключение терминала к песочнице %s: %v", id, err)
			return
		}
		if !term.attach(conn) {
			return
		}
		defer term.detach(conn)

		_ = conn.SetReadDeadline(time.Now().Add(terminalPongWait))
		conn.SetPongHandler(func(string) error {
			return conn.SetReadDeadline(time.Now().Add(terminalPongWait))
		})
		stopPing := make(chan struct{})
		defer close(stopPing)
		go func() {
			ticker := time.NewTicker(terminalPingEvery)
			defer ticker.Stop()
			for {
				select {
				case <-stopPing:
					return
				case <-lifecycle.Done():
					// Процесс останавливается: закрываем WS кодом 1001 (going away) —
					// браузер переподключается сам (не 1000/4001), уже к новому экземпляру.
					_ = conn.WriteControl(websocket.CloseMessage,
						websocket.FormatCloseMessage(websocket.CloseGoingAway, "сервер перезапускается"),
						time.Now().Add(terminalWriteWait))
					_ = conn.Close()
					return
				case <-ticker.C:
					if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(terminalWriteWait)); err != nil {
						return
					}
				}
			}
		}()

		for {
			msgType, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			// Любое сообщение от клиента — признак жизни.
			_ = conn.SetReadDeadline(time.Now().Add(terminalPongWait))
			switch msgType {
			case websocket.BinaryMessage:
				if _, err := term.session.Write(data); err != nil {
					return
				}
			case websocket.TextMessage:
				var msg resizeMessage
				if err := json.Unmarshal(data, &msg); err == nil && msg.Type == "resize" {
					if err := term.session.Resize(msg.Cols, msg.Rows); err != nil {
						log.Printf("resize терминала песочницы %s: %v", id, err)
					}
				}
			}
		}
	}
}

func queryUint16(r *http.Request, key string, def uint16) uint16 {
	v, err := strconv.ParseUint(r.URL.Query().Get(key), 10, 16)
	if err != nil || v == 0 {
		return def
	}
	return uint16(v)
}
