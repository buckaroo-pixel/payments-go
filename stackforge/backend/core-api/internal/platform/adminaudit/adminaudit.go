// Package adminaudit — журнал действий администраторов. Не доменный модуль:
// миддлвар на авторизованной группе роутера пишет в core.admin_audit_log
// каждый успешный изменяющий запрос админа под /admin/*, а экран
// «Журнал действий» читает его постранично. Так журнал единый для всех
// модулей и не требует правки каждого обработчика.
package adminaudit

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
)

// maxBody — сколько байт тела читаем ради безопасных полей деталей.
const maxBody = 64 << 10

// detailKeys — скалярные поля тела, которые попадают в журнал. Белый список:
// пароли, токены и прочее в журнал не уходят.
var detailKeys = []string{"role", "state", "reason", "course_id", "login", "send_email", "ttl_hours"}

// Log — запись и чтение журнала.
type Log struct{ pool *pgxpool.Pool }

// New создаёт журнал поверх пула Postgres.
func New(pool *pgxpool.Pool) *Log { return &Log{pool: pool} }

// Entry — строка журнала для экрана.
type Entry struct {
	ID            int64          `json:"id"`
	ActorID       *int64         `json:"actor_id"`
	ActorNickname string         `json:"actor_nickname"`
	Method        string         `json:"method"`
	Route         string         `json:"route"`
	Action        string         `json:"action"`
	TargetKind    string         `json:"target_kind"`
	TargetID      *int64         `json:"target_id"`
	Details       map[string]any `json:"details"`
	CreatedAt     time.Time      `json:"created_at"`
}

// Middleware пишет в журнал успешные POST/PUT/PATCH/DELETE админа под /admin/*.
// Ставится после authSvc.Middleware: без claims запрос не интересует.
func (l *Log) Middleware(next http.Handler) http.Handler {
	if l == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions ||
			!strings.HasPrefix(r.URL.Path, "/admin/") {
			next.ServeHTTP(w, r)
			return
		}
		claims, ok := auth.ClaimsFromContext(r.Context())
		if !ok || !claims.HasRole("admin") {
			next.ServeHTTP(w, r)
			return
		}
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(io.LimitReader(r.Body, maxBody+1))
			if len(body) > maxBody {
				// Слишком большое тело (импорт курса) — деталей не берём, но и
				// обработчику его целиком уже не вернуть: склеиваем прочитанное с остатком.
				r.Body = struct {
					io.Reader
					io.Closer
				}{io.MultiReader(bytes.NewReader(body), r.Body), r.Body}
				body = nil
			} else {
				r.Body = io.NopCloser(bytes.NewReader(body))
			}
		}
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		if status < 200 || status >= 300 {
			return
		}
		route := r.URL.Path
		var target *int64
		if rc := chi.RouteContext(r.Context()); rc != nil {
			if p := rc.RoutePattern(); p != "" {
				route = p
			}
			if s := rc.URLParam("id"); s != "" {
				if n, err := strconv.ParseInt(s, 10, 64); err == nil {
					target = &n
				}
			}
		}
		actor, _ := strconv.ParseInt(claims.Subject, 10, 64)
		details := pickDetails(body)
		raw, _ := json.Marshal(details)
		// Контекст запроса к этому моменту может быть отменён клиентом — пишем отдельным.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := l.pool.Exec(ctx,
			`INSERT INTO core.admin_audit_log (actor_id, method, route, target_id, details, status)
			 VALUES ($1, $2, $3, $4, $5, $6)`, actor, r.Method, route, target, raw, status)
		if err != nil {
			slog.Error("журнал действий админа: запись не удалась", "route", route, "error", err)
		}
	})
}

// pickDetails достаёт из JSON-тела безопасные скалярные поля (+ число логинов).
func pickDetails(body []byte) map[string]any {
	out := map[string]any{}
	if len(body) == 0 {
		return out
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(body, &m) != nil {
		return out
	}
	for _, k := range detailKeys {
		raw, ok := m[k]
		if !ok {
			continue
		}
		var v any
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		switch x := v.(type) {
		case string:
			if len(x) > 200 {
				x = x[:200]
			}
			out[k] = x
		case float64, bool:
			out[k] = x
		}
	}
	if raw, ok := m["logins"]; ok {
		var a []string
		if json.Unmarshal(raw, &a) == nil {
			out["logins_count"] = len(a)
		}
	}
	return out
}

// Filter — отбор страницы журнала.
type Filter struct {
	Section string // users | orders | courses | demo-requests | bug-reports | course-requests; пусто — все
	ActorID int64
}

// Sections — допустимые значения Filter.Section.
var Sections = map[string]bool{"users": true, "orders": true, "courses": true, "demo-requests": true, "bug-reports": true, "course-requests": true}

// List — страница журнала, новые сверху (keyset по id), и число записей под фильтром.
func (l *Log) List(ctx context.Context, f Filter, cursor int64, limit int) ([]Entry, int, error) {
	where := []string{"TRUE"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.Section != "" {
		add("a.route LIKE ?", "/admin/"+f.Section+"%")
	}
	if f.ActorID > 0 {
		add("a.actor_id = ?", f.ActorID)
	}
	cond := strings.Join(where, " AND ")

	var total int
	if err := l.pool.QueryRow(ctx, "SELECT count(*) FROM core.admin_audit_log a WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	pageArgs := append([]any{}, args...)
	pageCond := cond
	if cursor > 0 {
		pageArgs = append(pageArgs, cursor)
		pageCond += " AND a.id < $" + strconv.Itoa(len(pageArgs))
	}
	pageArgs = append(pageArgs, limit)
	rows, err := l.pool.Query(ctx,
		`SELECT a.id, a.actor_id, COALESCE(u.nickname, ''), a.method, a.route, a.target_id, a.details, a.created_at
		   FROM core.admin_audit_log a LEFT JOIN core.users u ON u.id = a.actor_id
		  WHERE `+pageCond+` ORDER BY a.id DESC LIMIT $`+strconv.Itoa(len(pageArgs)), pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]Entry, 0, limit)
	for rows.Next() {
		var e Entry
		var raw []byte
		if err := rows.Scan(&e.ID, &e.ActorID, &e.ActorNickname, &e.Method, &e.Route, &e.TargetID, &raw, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		e.Details = map[string]any{}
		_ = json.Unmarshal(raw, &e.Details)
		e.Action = Describe(e.Method, e.Route)
		e.TargetKind = targetKind(e.Route)
		out = append(out, e)
	}
	return out, total, rows.Err()
}

var labels = map[string]string{
	"PATCH /admin/users/{id}/role":                    "Сменил роль пользователя",
	"POST /admin/users/{id}/block":                    "Заблокировал пользователя",
	"DELETE /admin/users/{id}/block":                  "Разблокировал пользователя",
	"POST /admin/users/{id}/password-reset":           "Создал ссылку сброса пароля",
	"POST /admin/users/{id}/verify-email":             "Подтвердил почту пользователя",
	"POST /admin/users/{id}/enrollments":              "Записал пользователя на курс",
	"DELETE /admin/users/{id}/enrollments/{courseID}": "Снял пользователя с курса",
	"POST /admin/courses/{id}/access":                 "Выдал доступ к курсу",
	"POST /admin/courses/{id}/access/bulk":            "Выдал доступ к курсу списком",
	"POST /admin/orders/{id}/confirm":                 "Подтвердил оплату заказа вручную",
	"POST /admin/orders/{id}/cancel":                  "Отменил заказ",
	"PATCH /admin/demo-requests/{id}":                 "Сменил статус заявки на демо",
	"POST /admin/demo-requests/{id}/crm":              "Отправил заявку на демо в CRM",
	"PATCH /admin/bug-reports/{id}":                   "Сменил статус баг-репорта",
	"POST /admin/course-requests/{id}/claim":          "Взял заявку на правку курса в работу",
	"POST /admin/course-requests/{id}/close":          "Закрыл заявку на правку курса",
}

// Describe — человекочитаемое действие по методу и шаблону маршрута.
func Describe(method, route string) string {
	if s, ok := labels[method+" "+route]; ok {
		return s
	}
	return method + " " + route
}

func targetKind(route string) string {
	rest := strings.TrimPrefix(route, "/admin/")
	kind, _, _ := strings.Cut(rest, "/")
	return kind
}
