package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	duelscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/command"
	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	duelsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/query"
	duelsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// UserReader — узкий порт только для этого HTTP-слоя (имена участников в
// выдаче, см. toView) — не часть доменного Service, потому что это забота
// представления, а не бизнес-правило.
// User — то, что HTTP-слой знает о пользователе: имя для выдачи.
type User struct{ DisplayName, Nickname string }

type UserReader interface {
	GetByID(ctx context.Context, id int64) (*User, error)
}

// DTO — сырое представление дуэли. Имена соперников подмешивает этот
// HTTP-адаптер (см. toView, по аналогии с comments.DTO/view).
type DTO struct {
	ID           int64                     `json:"id"`
	TaskID       int64                     `json:"task_id"`
	ChallengerID int64                     `json:"challenger_id"`
	OpponentID   int64                     `json:"opponent_id"`
	Mode         duelsdomain.Mode          `json:"mode"`
	Status       duelsdomain.Status        `json:"status"`
	WinnerID     *int64                    `json:"winner_id,omitempty"`
	CreatedAt    time.Time                 `json:"created_at"`
	ServerTime   time.Time                 `json:"server_time"`
	StartedAt    *time.Time                `json:"started_at,omitempty"`
	FinishedAt   *time.Time                `json:"finished_at,omitempty"`
	RematchOfID  *int64                    `json:"rematch_of_id,omitempty"`
	FinishReason *duelsdomain.FinishReason `json:"finish_reason,omitempty"`
	// InviteExpiresAt — общий дедлайн ответа на вызов. Нужен лобби, чтобы
	// оба клиента показывали один отсчёт по серверному времени.
	InviteExpiresAt *time.Time `json:"invite_expires_at,omitempty"`
	// ExpiresAt — дедлайн гонки (startedAt + RaceExpiry, см. domain) —
	// только для активной дуэли: RaceExpiry — константа домена, а не
	// значение из БД, до сих пор наружу не отдавалась.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

func NewDTO(d *duelsdomain.Duel) DTO {
	dto := DTO{
		ID: d.ID(), TaskID: d.TaskID(), ChallengerID: d.ChallengerID(), OpponentID: d.OpponentID(),
		Mode: d.Mode(), Status: d.Status(), WinnerID: d.WinnerID(),
		CreatedAt: d.CreatedAt(), ServerTime: time.Now().UTC(), StartedAt: d.StartedAt(), FinishedAt: d.FinishedAt(),
		RematchOfID: d.RematchOfID(), FinishReason: d.FinishReason(),
	}
	if d.Status() == duelsdomain.StatusPending {
		expires := d.CreatedAt().Add(duelsdomain.InviteExpiry)
		dto.InviteExpiresAt = &expires
	}
	if d.Status() == duelsdomain.StatusActive && d.StartedAt() != nil {
		expires := d.StartedAt().Add(duelsdomain.RaceExpiry)
		dto.ExpiresAt = &expires
	}
	return dto
}

// RegisterRoutes монтирует HTTP-адаптер модуля. users — узкий порт только
// для этого HTTP-слоя (имена участников в выдаче). ratings/dan/snapshot —
// только для комнаты дуэли (см. roomView); ratings и snapshot структурно
// удовлетворяются самим qry (methods Rating/RatingSnapshot). progress —
// счёт тестов участников (мост на submissions.Query, см. composition.go).
func RegisterRoutes(r chi.Router, cmd *duelscommand.Service, qry *duelsquery.Service, users UserReader, tasks TaskTitleReader, ratings RatingReader, dan DanReader, snapshot RatingSnapshotReader, progress ProgressReader) {
	r.Post("/duels", handleCreate(cmd, users))
	r.Get("/duels/mine", handleListMine(qry, users, tasks))
	r.Get("/duels/{id}", handleGet(qry, users, ratings, dan, snapshot, progress))
	r.Post("/duels/{id}/accept", handleAccept(cmd, users))
	r.Post("/duels/{id}/decline", handleDecline(cmd, users))
	r.Post("/duels/{id}/cancel", handleCancel(cmd, users))
	r.Post("/duels/{id}/concede", handleConcede(cmd, users))
	r.Post("/duels/{id}/rematch", handleRematch(cmd, users))
	r.Post("/duels/{id}/presence", handlePresence(cmd))
}

// view — дуэль вместе с именами участников: фронтенду незачем отдельно
// резолвить challenger/opponent по id (тот же приём, что и comments.view).
type view struct {
	DTO
	ChallengerName string `json:"challenger_name"`
	OpponentName   string `json:"opponent_name"`
	// Ники — адрес публичного профиля участника; пусто, если его нет.
	ChallengerNickname string `json:"challenger_nickname"`
	OpponentNickname   string `json:"opponent_nickname"`
}

// participant — имя и ник участника; пропавший — «#id» без ника.
func participant(ctx context.Context, users UserReader, userID int64) (name, nickname string) {
	u, err := users.GetByID(ctx, userID)
	if err != nil || u == nil {
		return fmt.Sprintf("#%d", userID), ""
	}
	return u.DisplayName, u.Nickname
}

func toView(ctx context.Context, users UserReader, d *duelsdomain.Duel) view {
	dto := NewDTO(d)
	v := view{DTO: dto}
	v.ChallengerName, v.ChallengerNickname = participant(ctx, users, dto.ChallengerID)
	v.OpponentName, v.OpponentNickname = participant(ctx, users, dto.OpponentID)
	return v
}

// TaskTitleReader — названия задач по набору id одним запросом (список
// «мои дуэли»), мост на tasks (internal/platform/composition/bridge).
// Задачи, которой нет, в карте нет — строка тогда остаётся без названия.
type TaskTitleReader interface {
	Titles(ctx context.Context, ids []int64) (map[int64]string, error)
}

// listItem — строка списка «мои дуэли»: дуэль глазами зрителя. TaskTitle —
// вместо голого «#id»; MyRatingDelta — изменение рейтинга зрителя, только у
// рейтинговой дуэли со снимком (победа или поражение, не ничья).
type listItem struct {
	view
	TaskTitle     string `json:"task_title,omitempty"`
	MyRatingDelta *int   `json:"my_rating_delta,omitempty"`
}

// RatingReader — рейтинг дуэлей по id пользователя; *duelsquery.Service уже
// удовлетворяет этому интерфейсу структурно (метод Rating у него есть для
// profileport.DuelRatingReader, см. profile) — отдельного моста не нужно.
type RatingReader interface {
	Rating(ctx context.Context, userID int64) (int, error)
}

// Dan — дан участника комнаты дуэли; тот же локальный тип, что у profile
// (profileport.Dan), но свой — модули не делятся типами (см. CLAUDE.md).
type Dan struct {
	Dan    int
	Virtue string
}

// DanReader — дан по рейтингу, см. profileport.DanReader — тот же паттерн,
// мост в internal/platform/composition/bridge (модуль rank).
type DanReader interface {
	Dan(rating int) (Dan, bool)
}

type danView struct {
	Dan    int    `json:"dan"`
	Virtue string `json:"virtue"`
}

// RatingSnapshotReader — before/after обеих сторон уже завершённой
// рейтинговой дуэли; *duelsquery.Service удовлетворяет структурно (метод
// RatingSnapshot), отдельного моста не нужно (тот же приём, что и у
// RatingReader выше).
type RatingSnapshotReader interface {
	RatingSnapshot(ctx context.Context, duelID int64) (chBefore, chAfter, opBefore, opAfter *int, err error)
}

// ProgressReader — счёт последней/лучшей сдачи участника в этой дуэли (см.
// Волна 2, Блок 1) — мост на submissions.Query (internal/platform/
// composition/bridge), structurally совпадает с duelsport.ProgressReader.
type ProgressReader interface {
	LatestDuelProgress(ctx context.Context, duelID, userID int64) (passed, total int, found bool, err error)
}

type RoomStateReader interface {
	Presence(ctx context.Context, duelID int64) (map[int64]duelsport.Presence, error)
	Rematch(ctx context.Context, duelID int64) (*duelsdomain.Duel, error)
}

type progressView struct {
	Passed int `json:"passed"`
	Total  int `json:"total"`
}

// eloStakeView — предсказанная дельта для каждой стороны, ЕСЛИ она победит
// прямо сейчас, по текущим рейтингам (см. duelsdomain.EloDelta) — только
// ranked, только пока исход ещё не решён (pending/active): после
// finished/expired фронт показывает настоящую дельту из
// ChallengerRatingBefore/After, не предсказание.
type eloStakeView struct {
	ChallengerIfWin int `json:"challenger_if_win"`
	OpponentIfWin   int `json:"opponent_if_win"`
}

type presenceView struct {
	Online     bool       `json:"online"`
	LastSeenAt *time.Time `json:"last_seen_at,omitempty"`
}

type eventView struct {
	Type    string    `json:"type"`
	ActorID *int64    `json:"actor_id,omitempty"`
	At      time.Time `json:"at"`
}

const presenceTTL = 15 * time.Second

// roomView — дуэль вместе с рейтингом/даном обеих сторон, счётом гонки и
// ставкой/снимком Эло: только для GET /duels/{id} (комната дуэли), не для
// списков — иначе список "Мои дуэли" удвоил бы N+1 по рейтингам/прогрессу
// поверх уже имеющегося N+1 по именам.
type roomView struct {
	view
	ChallengerRating int      `json:"challenger_rating"`
	OpponentRating   int      `json:"opponent_rating"`
	ChallengerDan    *danView `json:"challenger_dan,omitempty"`
	OpponentDan      *danView `json:"opponent_dan,omitempty"`

	// Прогресс гонки — только фракция пройденных тестов, никогда какие
	// именно (см. Волна 2, Блок 1: полоса соперника не должна выдавать код
	// или список проваленных тестов). nil — сдач по этой дуэли ещё не было.
	ChallengerProgress *progressView `json:"challenger_progress,omitempty"`
	OpponentProgress   *progressView `json:"opponent_progress,omitempty"`

	EloStake *eloStakeView `json:"elo_stake,omitempty"`

	ChallengerRatingBefore *int `json:"challenger_rating_before,omitempty"`
	ChallengerRatingAfter  *int `json:"challenger_rating_after,omitempty"`
	OpponentRatingBefore   *int `json:"opponent_rating_before,omitempty"`
	OpponentRatingAfter    *int `json:"opponent_rating_after,omitempty"`

	ChallengerPresence presenceView `json:"challenger_presence"`
	OpponentPresence   presenceView `json:"opponent_presence"`
	Events             []eventView  `json:"events"`
	Rematch            *view        `json:"rematch,omitempty"`
}

func toRoomView(ctx context.Context, users UserReader, ratings RatingReader, dan DanReader, snapshot RatingSnapshotReader, progress ProgressReader, state RoomStateReader, d *duelsdomain.Duel) (roomView, error) {
	v := toView(ctx, users, d)

	challengerRating, err := ratings.Rating(ctx, d.ChallengerID())
	if err != nil {
		return roomView{}, err
	}
	opponentRating, err := ratings.Rating(ctx, d.OpponentID())
	if err != nil {
		return roomView{}, err
	}

	rv := roomView{view: v, ChallengerRating: challengerRating, OpponentRating: opponentRating, Events: duelEvents(d)}
	presence, err := state.Presence(ctx, d.ID())
	if err != nil {
		return roomView{}, err
	}
	rv.ChallengerPresence = toPresenceView(presence[d.ChallengerID()])
	rv.OpponentPresence = toPresenceView(presence[d.OpponentID()])
	rematch, err := state.Rematch(ctx, d.ID())
	if err != nil {
		return roomView{}, err
	}
	if rematch != nil {
		v := toView(ctx, users, rematch)
		rv.Rematch = &v
	}
	if dv, ok := dan.Dan(challengerRating); ok {
		rv.ChallengerDan = &danView{Dan: dv.Dan, Virtue: dv.Virtue}
	}
	if dv, ok := dan.Dan(opponentRating); ok {
		rv.OpponentDan = &danView{Dan: dv.Dan, Virtue: dv.Virtue}
	}

	if passed, total, found, err := progress.LatestDuelProgress(ctx, d.ID(), d.ChallengerID()); err != nil {
		return roomView{}, err
	} else if found {
		rv.ChallengerProgress = &progressView{Passed: passed, Total: total}
	}
	if passed, total, found, err := progress.LatestDuelProgress(ctx, d.ID(), d.OpponentID()); err != nil {
		return roomView{}, err
	} else if found {
		rv.OpponentProgress = &progressView{Passed: passed, Total: total}
	}

	if d.Mode() == duelsdomain.ModeRanked {
		switch d.Status() {
		case duelsdomain.StatusPending, duelsdomain.StatusActive:
			rv.EloStake = &eloStakeView{
				ChallengerIfWin: duelsdomain.EloDelta(challengerRating, opponentRating),
				OpponentIfWin:   duelsdomain.EloDelta(opponentRating, challengerRating),
			}
		case duelsdomain.StatusFinished, duelsdomain.StatusExpired:
			chBefore, chAfter, opBefore, opAfter, err := snapshot.RatingSnapshot(ctx, d.ID())
			if err != nil {
				return roomView{}, err
			}
			rv.ChallengerRatingBefore, rv.ChallengerRatingAfter = chBefore, chAfter
			rv.OpponentRatingBefore, rv.OpponentRatingAfter = opBefore, opAfter
		}
	}
	return rv, nil
}

func toPresenceView(p duelsport.Presence) presenceView {
	if p.LastSeenAt.IsZero() {
		return presenceView{}
	}
	seen := p.LastSeenAt
	return presenceView{Online: p.Present && time.Since(seen) <= presenceTTL, LastSeenAt: &seen}
}

func duelEvents(d *duelsdomain.Duel) []eventView {
	challengerID, opponentID := d.ChallengerID(), d.OpponentID()
	events := []eventView{{Type: "challenged", ActorID: &challengerID, At: d.CreatedAt()}}
	if d.StartedAt() != nil {
		acceptedAt := d.StartedAt().Add(-duelsdomain.StartDelay)
		events = append(events,
			eventView{Type: "accepted", ActorID: &opponentID, At: acceptedAt},
			eventView{Type: "started", At: *d.StartedAt()},
		)
	}
	if d.FinishedAt() == nil {
		return events
	}
	terminal := eventView{Type: string(d.Status()), At: *d.FinishedAt()}
	if d.FinishReason() != nil {
		terminal.Type = string(*d.FinishReason())
	}
	switch terminal.Type {
	case "declined":
		terminal.ActorID = &opponentID
	case "cancelled":
		terminal.ActorID = &challengerID
	case "solved":
		terminal.ActorID = d.WinnerID()
	case "conceded":
		if d.WinnerID() != nil {
			loserID := challengerID
			if *d.WinnerID() == challengerID {
				loserID = opponentID
			}
			terminal.ActorID = &loserID
		}
	}
	return append(events, terminal)
}

// requireParticipant — комнату дуэли (счёт соперника, рейтинг, дан) видят
// только участники. Условие сейчас накрывает любой статус; чтобы разрешить
// просмотр посторонним ПОСЛЕ завершения (например, шеринг результата) —
// добавить сюда `&& d.Status() != duelsdomain.StatusFinished &&
// d.Status() != duelsdomain.StatusExpired`, не трогая вызывающий код (см.
// Волна 2, Блок 1).
func requireParticipant(w http.ResponseWriter, userID int64, d *duelsdomain.Duel) bool {
	if userID != d.ChallengerID() && userID != d.OpponentID() {
		httpx.WriteError(w, apperr.Forbidden("доступ только для участников дуэли"))
		return false
	}
	return true
}

type challengeRequest struct {
	OpponentID int64            `json:"opponent_id"`
	TaskID     int64            `json:"task_id"`
	Mode       duelsdomain.Mode `json:"mode"`
}

func handleCreate(cmd *duelscommand.Service, users UserReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req challengeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		d, err := cmd.Challenge(r.Context(), userID, req.OpponentID, req.TaskID, req.Mode)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, toView(r.Context(), users, d))
	}
}

func handleListMine(qry *duelsquery.Service, users UserReader, tasks TaskTitleReader) http.HandlerFunc {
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

		duelIDs := make([]int64, len(list))
		taskIDs := make([]int64, 0, len(list))
		seen := make(map[int64]bool, len(list))
		for i, d := range list {
			duelIDs[i] = d.ID()
			if !seen[d.TaskID()] {
				seen[d.TaskID()] = true
				taskIDs = append(taskIDs, d.TaskID())
			}
		}
		titles, err := tasks.Titles(r.Context(), taskIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		deltas, err := qry.RatingDeltas(r.Context(), duelIDs, userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		items := make([]listItem, len(list))
		for i, d := range list {
			items[i] = listItem{view: toView(r.Context(), users, d), TaskTitle: titles[d.TaskID()]}
			if delta, ok := deltas[d.ID()]; ok {
				items[i].MyRatingDelta = &delta
			}
		}
		page := pagination.NewPage(items, params, total)
		if len(items) == params.Limit {
			page.NextCursor = items[len(items)-1].ID
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

func handleGet(qry *duelsquery.Service, users UserReader, ratings RatingReader, dan DanReader, snapshot RatingSnapshotReader, progress ProgressReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		d, err := qry.Get(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !requireParticipant(w, userID, d) {
			return
		}
		rv, err := toRoomView(r.Context(), users, ratings, dan, snapshot, progress, qry, d)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, rv)
	}
}

func handleAccept(cmd *duelscommand.Service, users UserReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		d, err := cmd.Accept(r.Context(), userID, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, toView(r.Context(), users, d))
	}
}

func handleDecline(cmd *duelscommand.Service, users UserReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		d, err := cmd.Decline(r.Context(), userID, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, toView(r.Context(), users, d))
	}
}

func handleCancel(cmd *duelscommand.Service, users UserReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		d, err := cmd.Cancel(r.Context(), userID, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, toView(r.Context(), users, d))
	}
}

// handleConcede — капитуляция активной гонки (см. duelscommand.Service.Concede):
// стоит ровно столько же, сколько поражение по таймеру (см. CLAUDE.md,
// Волна 2, Блок 1) — не отдельная сущность на фронте, а обычный переход
// дуэли, кнопка "Сдаться" просто дёргает этот эндпоинт.
func handleConcede(cmd *duelscommand.Service, users UserReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		d, err := cmd.Concede(r.Context(), userID, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, toView(r.Context(), users, d))
	}
}

func handleRematch(cmd *duelscommand.Service, users UserReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		d, err := cmd.Rematch(r.Context(), userID, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, toView(r.Context(), users, d))
	}
}

type presenceRequest struct {
	Present bool `json:"present"`
}

func handlePresence(cmd *duelscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		var req presenceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		if err := cmd.SetPresence(r.Context(), userID, id, req.Present); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
