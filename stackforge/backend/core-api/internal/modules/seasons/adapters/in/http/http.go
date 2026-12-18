// Package http — HTTP-адаптер seasons: только чтение, доступно любой роли.
package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	seasonscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/application/command"
	seasonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

const (
	pastLimit  = 12
	currentTop = 5
)

type currentDTO struct {
	Period   string    `json:"period"` // "2026-09"
	EndsAt   time.Time `json:"ends_at"`
	DaysLeft int       `json:"days_left"`
	// Top/Me — лестница сезона: очки, заработанные в этом месяце.
	Top []standingDTO `json:"top"`
	Me  *standingDTO  `json:"me"`
	// Title — сёгун сезона: верх лестницы сезона и сколько суток UTC подряд,
	// считая сегодняшние, он её верх; null — в месяце ещё никто ничего не
	// заработал.
	Title *titleDTO `json:"title"`
	// Best — лучшее место запросившего по закрытым сезонам; null — он не
	// попадал в итоги ни одного.
	Best *bestDTO `json:"best"`
}

type titleDTO struct {
	Holder   standingDTO `json:"holder"`
	HeldDays int         `json:"held_days"`
}

type bestDTO struct {
	Period string `json:"period"`
	Place  int    `json:"place"`
}

type standingDTO struct {
	Place    int    `json:"place"`
	UserID   int64  `json:"user_id"`
	Nickname string `json:"nickname"`
	Points   int    `json:"points"`
	Solved   int    `json:"solved"`
}

type pastDTO struct {
	Period   string        `json:"period"`
	ClosedAt time.Time     `json:"closed_at"`
	Winner   *standingDTO  `json:"winner"`
	Top      []standingDTO `json:"top"`
	// Me — строка запросившего в итогах сезона; null — он в сезоне ничего
	// не заработал.
	Me *standingDTO `json:"me"`
}

func toStanding(v seasonsquery.StandingView) standingDTO {
	return standingDTO{Place: v.Place, UserID: v.UserID, Nickname: v.Nickname, Points: v.Points, Solved: v.Solved}
}

func RegisterRoutes(r chi.Router, cmd *seasonscommand.Service, qry *seasonsquery.Service) {
	r.Get("/seasons/current", func(w http.ResponseWriter, req *http.Request) {
		now := time.Now()
		if err := cmd.Sync(req.Context(), now); err != nil {
			httpx.WriteError(w, err)
			return
		}
		viewerID, ok := httpx.RequireCurrentUserID(w, req)
		if !ok {
			return
		}
		st, err := qry.CurrentStandings(req.Context(), now, viewerID, currentTop)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		c := qry.Current(now)
		dto := currentDTO{Period: c.Period.Format("2006-01"), EndsAt: c.EndsAt, DaysLeft: c.DaysLeft, Top: make([]standingDTO, len(st.Top))}
		for i, t := range st.Top {
			dto.Top[i] = toStanding(t)
		}
		if st.Me != nil {
			m := toStanding(*st.Me)
			dto.Me = &m
		}
		if st.Title != nil {
			dto.Title = &titleDTO{Holder: toStanding(st.Title.Holder), HeldDays: st.Title.HeldDays}
		}
		best, err := qry.Best(req.Context(), viewerID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if best != nil {
			dto.Best = &bestDTO{Period: best.Period.Format("2006-01"), Place: best.Place}
		}
		httpx.WriteJSON(w, http.StatusOK, dto)
	})
	r.Get("/seasons/past", func(w http.ResponseWriter, req *http.Request) {
		if err := cmd.Sync(req.Context(), time.Now()); err != nil {
			httpx.WriteError(w, err)
			return
		}
		viewerID, ok := httpx.RequireCurrentUserID(w, req)
		if !ok {
			return
		}
		list, err := qry.Past(req.Context(), pastLimit, viewerID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		out := make([]pastDTO, len(list))
		for i, p := range list {
			d := pastDTO{Period: p.Period.Format("2006-01"), ClosedAt: p.ClosedAt, Top: make([]standingDTO, len(p.Top))}
			for j, t := range p.Top {
				d.Top[j] = toStanding(t)
			}
			if p.Winner != nil {
				w := toStanding(*p.Winner)
				d.Winner = &w
			}
			if p.Me != nil {
				m := toStanding(*p.Me)
				d.Me = &m
			}
			out[i] = d
		}
		httpx.WriteJSON(w, http.StatusOK, out)
	})
}
