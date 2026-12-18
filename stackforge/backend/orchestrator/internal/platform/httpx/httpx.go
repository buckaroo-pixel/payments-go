// Package httpx — общий хелпер HTTP-адаптеров sandbox/judge: единый вывод
// успешного JSON-ответа. Ошибки orchestrator отдаёт как есть через
// http.Error (текстом, не JSON-конвертом) — вызывающий здесь всегда
// core-api по внутренней сети, не браузер, отдельный формат ошибки не нужен.
package httpx

import (
	"encoding/json"
	"net/http"
)

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
