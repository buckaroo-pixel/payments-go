package pagination

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
)

// Offset-курсор — для списков, чей порядок не по id: каталог миссий
// сортируется по уровню зрителя, сложности, дате, проценту сдач — ключ
// сортировки то вычисляется под конкретного пользователя, то берётся из
// статистики другого модуля, и keyset по нему пришлось бы собирать из
// нескольких выражений. Каталог — сотни, от силы тысячи строк, OFFSET на
// таком объёме не деградирует заметно (в отличие от истории сабмитов, ради
// которой заведён keyset выше).
//
// Курсор непрозрачный (base64 от "o:<смещение>"): клиент передаёт его как
// есть и не должен разбирать — если каталог когда-нибудь переедет на
// keyset, формат курсора сменится без правки фронта. Цена OFFSET — задача,
// заведённая между запросами страниц, сдвигает выдачу на одну строку
// (повтор или пропуск на стыке); клиент при дозагрузке отбрасывает повторы
// по id.

// OffsetParams — разобранные limit и смещение из непрозрачного курсора.
type OffsetParams struct {
	Limit  int
	Offset int
}

const offsetPrefix = "o:"

// ParseOffsetParams читает limit/cursor. Как и ParseParams, на мусор не
// ругается: невалидный курсор — с начала, limit — дефолт и потолок.
func ParseOffsetParams(r *http.Request) OffsetParams {
	limit := ParseParams(r).Limit
	return OffsetParams{Limit: limit, Offset: DecodeOffsetCursor(r.URL.Query().Get("cursor"))}
}

// EncodeOffsetCursor — непрозрачный курсор на смещение offset.
func EncodeOffsetCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(offsetPrefix + strconv.Itoa(offset)))
}

// DecodeOffsetCursor — смещение из курсора; пустой или битый курсор — 0.
func DecodeOffsetCursor(cursor string) int {
	if cursor == "" {
		return 0
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0
	}
	s, ok := strings.CutPrefix(string(raw), offsetPrefix)
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// OffsetPage — тот же конверт, что и Page, но курсор — строка: у Page он
// число (id последней строки), и менять его тип значило бы сломать семь
// уже работающих эндпоинтов. Для фронта форма одна — {items, limit,
// next_cursor, total_count}.
type OffsetPage[T any] struct {
	Items      []T    `json:"items"`
	Limit      int    `json:"limit"`
	NextCursor string `json:"next_cursor,omitempty"`
	TotalCount int    `json:"total_count"`
}

// NewOffsetPage — страница items со смещения params.Offset из total строк;
// next_cursor проставляется, только если за страницей что-то осталось.
func NewOffsetPage[T any](items []T, params OffsetParams, total int) OffsetPage[T] {
	if items == nil {
		items = []T{}
	}
	p := OffsetPage[T]{Items: items, Limit: params.Limit, TotalCount: total}
	if next := params.Offset + len(items); len(items) > 0 && next < total {
		p.NextCursor = EncodeOffsetCursor(next)
	}
	return p
}
