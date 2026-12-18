package httpserver

import (
	"log"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

// Секреты, которые не должны попадать в журнал запросов: токен ссылки-
// приглашения живёт в пути, тикет/токен — в query (OWASP: чувствительные
// данные не в логах).
var (
	inviteTokenPathRe = regexp.MustCompile(`^(/invites/)[^/]+(/redeem)$`)
	secretQueryKeys   = []string{"token", "ticket", "code", "key"}
)

// redactURI — адрес запроса для журнала: токен приглашения в пути и секретные
// параметры query заменены на «***».
func redactURI(u *url.URL) string {
	path := inviteTokenPathRe.ReplaceAllString(u.Path, "${1}***${2}")
	if u.RawQuery == "" {
		return path
	}
	q := u.Query()
	for _, k := range secretQueryKeys {
		if q.Has(k) {
			q.Set(k, "***")
		}
	}
	return path + "?" + q.Encode()
}

// accessLogFormatter — формат журнала запросов как у chi middleware.Logger,
// но с замаскированными секретами в адресе.
type accessLogFormatter struct{}

func (accessLogFormatter) NewLogEntry(r *http.Request) middleware.LogEntry {
	return &accessLogEntry{method: r.Method, uri: redactURI(r.URL), remote: r.RemoteAddr, requestID: middleware.GetReqID(r.Context())}
}

type accessLogEntry struct {
	method, uri, remote, requestID string
}

func (e *accessLogEntry) Write(status, bytes int, _ http.Header, elapsed time.Duration, _ any) {
	prefix := ""
	if e.requestID != "" {
		prefix = "[" + e.requestID + "] "
	}
	log.Printf("%s%q from %s - %03d %dB in %s", prefix, e.method+" "+e.uri, e.remote, status, bytes, elapsed)
}

func (e *accessLogEntry) Panic(v any, stack []byte) {
	middleware.PrintPrettyStack(v)
}
