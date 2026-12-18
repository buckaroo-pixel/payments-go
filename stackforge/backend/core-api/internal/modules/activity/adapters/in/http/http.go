// Package http — HTTP-адаптер модуля activity: только чтение (GET), запись
// целиком идёт консьюмером (см. adapters/in/consumer) — своих write-роутов
// у модуля нет и не будет.
package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	activityquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/application/query"
	activitydomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// DTO — то, что реально уходит наружу через REST.
type DTO struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	Title      string    `json:"title"`
	Gain       string    `json:"gain"`
	OccurredAt time.Time `json:"occurred_at"`
}

func NewDTO(e *activitydomain.Entry) DTO {
	return DTO{ID: e.ID(), Kind: string(e.Kind()), Title: e.Title(), Gain: e.Gain(), OccurredAt: e.OccurredAt()}
}

func NewDTOList(list []*activitydomain.Entry) []DTO {
	// []DTO{}, не nil — пустая лента сериализуется в "[]", не "null" (см.
	// CLAUDE.md, "Заглушек нет" — правило на бэкенде).
	dtos := make([]DTO, len(list))
	for i, e := range list {
		dtos[i] = NewDTO(e)
	}
	return dtos
}

func RegisterRoutes(r chi.Router, qry *activityquery.Service) {
	r.Get("/me/activity", handleListMine(qry))
	r.Get("/me/activity/streak", handleStreak(qry))
	r.Get("/me/activity/practice-strip", handlePracticeStrip(qry))
	// Публичные — для профиля пользователя: лента и календарь за год. Лента
	// и так состоит из публичных фактов (сдал, сыграл, закрыл урок, вырос
	// ранг), видных в лидерборде и обсуждениях.
	r.Get("/users/{id}/activity", handleListUser(qry))
	r.Get("/users/{id}/activity/calendar", handleCalendar(qry))
}

func handleListUser(qry *activityquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		params := pagination.ParseParams(r)
		// ?date=YYYY-MM-DD — только события этого дня UTC (клик по клетке
		// календаря профиля); без параметра — вся лента.
		var list []*activitydomain.Entry
		var total int
		if raw := r.URL.Query().Get("date"); raw != "" {
			day, perr := time.Parse("2006-01-02", raw)
			if perr != nil {
				httpx.WriteError(w, apperr.Invalid("некорректная дата, ожидается ГГГГ-ММ-ДД"))
				return
			}
			list, total, err = qry.ListDay(r.Context(), userID, day, params.Limit, params.Cursor)
		} else {
			list, total, err = qry.ListMine(r.Context(), userID, params.Limit, params.Cursor)
		}
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dtos := NewDTOList(list)
		page := pagination.NewPage(dtos, params, total)
		if len(dtos) == params.Limit {
			page.NextCursor = dtos[len(dtos)-1].ID
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

type calendarDayDTO struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
	Level int    `json:"level"`
}

// calendarResponse — дни подряд с понедельника (неделя — столбец из семи
// дней, последняя неполная), уровни заливки и серии считает сервер.
type calendarResponse struct {
	Year          int              `json:"year"`
	Days          []calendarDayDTO `json:"days"`
	Total         int              `json:"total"`
	CurrentStreak int              `json:"current_streak"`
	LongestStreak int              `json:"longest_streak"`
}

func handleCalendar(qry *activityquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		year := time.Now().UTC().Year()
		if raw := r.URL.Query().Get("year"); raw != "" {
			year, err = strconv.Atoi(raw)
			if err != nil || year < 1970 || year > time.Now().UTC().Year() {
				httpx.WriteError(w, apperr.Invalid("некорректный год"))
				return
			}
		}
		cal, err := qry.Calendar(r.Context(), userID, year)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		days := make([]calendarDayDTO, len(cal.Days))
		for i, d := range cal.Days {
			days[i] = calendarDayDTO{Date: d.Date.Format("2006-01-02"), Count: d.Count, Level: d.Level}
		}
		httpx.WriteJSON(w, http.StatusOK, calendarResponse{
			Year: year, Days: days, Total: cal.Total, CurrentStreak: cal.CurrentStreak, LongestStreak: cal.LongestStreak,
		})
	}
}

func handleListMine(qry *activityquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		params := pagination.ParseParams(r)
		list, total, err := qry.ListMine(r.Context(), userID, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dtos := NewDTOList(list)
		page := pagination.NewPage(dtos, params, total)
		if len(dtos) == params.Limit {
			page.NextCursor = dtos[len(dtos)-1].ID
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

// streakResponse — обёрнуто объектом, не голым числом: явный контракт,
// который можно расширить (например датой начала серии) не ломая клиентов.
type streakResponse struct {
	Days int `json:"days"`
}

func handleStreak(qry *activityquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		days, err := qry.Streak(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, streakResponse{Days: days})
	}
}

type practiceStripResponse struct {
	// Days — PracticeDays штук, старые слева, сегодня справа. []bool{}
	// никогда не nil — make() с фиксированной длиной в query.Service.
	Days []bool `json:"days"`
}

func handlePracticeStrip(qry *activityquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		strip, err := qry.PracticeStrip(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, practiceStripResponse{Days: strip})
	}
}
