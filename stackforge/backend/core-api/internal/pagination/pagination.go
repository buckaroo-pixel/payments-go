// Package pagination — общий "shared kernel" для списочных эндпоинтов,
// которые реально растут вместе с использованием платформы (сабмиты,
// ростер курса).
//
// Курсорная (keyset) пагинация, не OFFSET: OFFSET заставляет БД физически
// прочитать и отбросить offset строк на каждый запрос — на маленькой
// таблице разницы не видно, но на разросшейся истории сабмитов запрос
// десятой "страницы" начинает деградировать линейно с offset. Курсор
// (id < cursor, с индексом по (фильтр, id DESC)) обращается сразу к нужному
// месту через индекс, независимо от того, какая по счёту это страница.
package pagination

import (
	"net/http"
	"strconv"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
)

// Params — разобранные и подчищенные query-параметры limit/cursor.
type Params struct {
	Limit  int
	Cursor int64 // 0 — с начала (самые новые записи)
}

// ParseParams читает limit/cursor из query-параметров запроса. Невалидные
// или отсутствующие значения тихо заменяются дефолтами — пагинация не то
// место, где стоит возвращать 400 из-за опечатки в необязательном параметре.
func ParseParams(r *http.Request) Params {
	limit := DefaultLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}

	var cursor int64
	if v := r.URL.Query().Get("cursor"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			cursor = n
		}
	}

	return Params{Limit: limit, Cursor: cursor}
}

// Page — единый конверт для страницы результатов. NextCursor заполняет
// вызывающий код (пагинация не знает, как достать id из произвольного T) —
// обычно это id последнего элемента страницы, если страница получилась
// полной (len(Items) == Limit); если короче — дальше точно ничего нет.
type Page[T any] struct {
	Items      []T   `json:"items"`
	Limit      int   `json:"limit"`
	NextCursor int64 `json:"next_cursor,omitempty"`
	TotalCount int   `json:"total_count"`
}

func NewPage[T any](items []T, params Params, total int) Page[T] {
	if items == nil {
		items = []T{}
	}
	return Page[T]{Items: items, Limit: params.Limit, TotalCount: total}
}
