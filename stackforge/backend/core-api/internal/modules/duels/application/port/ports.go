// Package port — интерфейсы, которые нужны application-слою duels.
package port

import (
	"context"
	"errors"
	"time"

	duelsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// ErrNotPending — переход из pending (принять/отклонить/отменить/истечь)
// не применился: вызов уже в другом статусе (параллельный запрос успел
// раньше). Save обновляет дуэль только из pending — атомарно.
var ErrNotPending = apperr.Conflict("вызов уже не ожидает ответа")

// ErrPendingExists — у тройки (вызвавший, вызванный, задача) уже есть
// ожидающий вызов (уникальный индекс duels_one_pending_idx).
var ErrPendingExists = errors.New("вызов уже брошен")

type Repository interface {
	// Save — без id вставляет новый вызов (ErrPendingExists, если такой же
	// уже ждёт ответа), иначе переводит дуэль из pending в её текущий
	// статус (ErrNotPending, если она уже не pending). Остальные переходы
	// (из active) — только через ResolveActiveDuel.
	Save(ctx context.Context, q db.Querier, d *duelsdomain.Duel) error
	// FindPending — ожидающий вызов тройки; nil — нет.
	FindPending(ctx context.Context, challengerID, opponentID, taskID int64) (*duelsdomain.Duel, error)
	// FindRematchBySource — единственный вызов-реванш, созданный из duelID.
	FindRematchBySource(ctx context.Context, duelID int64) (*duelsdomain.Duel, error)
	// ExpireStalePending — гасит просроченные (старше InviteExpiry), но ещё
	// не погашенные ленивым чтением вызовы тройки: иначе протухший вызов
	// держал бы уникальный индекс и не давал бросить новый.
	ExpireStalePending(ctx context.Context, q db.Querier, challengerID, opponentID, taskID int64, cutoff time.Time) error
	// LockRatings — в транзакции q берёт блокировку рейтингов участников (в
	// порядке id — без взаимоблокировок) и читает их текущие значения;
	// пользователя без строки в карте нет (стартовый рейтинг решает
	// application). Разрешение двух дуэлей одного игрока одновременно иначе
	// читало бы один и тот же рейтинг и второе перезаписывало бы первое.
	LockRatings(ctx context.Context, q db.Querier, userIDs ...int64) (map[int64]int, error)
	FindByID(ctx context.Context, id int64) (*duelsdomain.Duel, error)
	// SetPresence/Presence — heartbeat участников комнаты. present=false
	// помечает явный уход; внезапный обрыв определяется по LastSeenAt.
	SetPresence(ctx context.Context, duelID, userID int64, present bool) error
	Presence(ctx context.Context, duelID int64) (map[int64]Presence, error)
	// FindActiveByParticipantAndTask — активная дуэль участника по задаче,
	// КОТОРАЯ УЖЕ НАЧАЛАСЬ И СРОК КОТОРОЙ ЕЩЁ НЕ ВЫШЕЛ
	// (started_at <= now < started_at + RaceExpiry), не просто
	// со status='active': статус на просроченной-но-не-разрешённой дуэли
	// (никто не открыл комнату) остаётся 'active' сколь угодно долго при
	// ленивом разрешении — без фильтра по сроку submissions.duel_id через
	// месяц указывал бы на мёртвую дуэль (см. Волна 2, Блок 1).
	FindActiveByParticipantAndTask(ctx context.Context, userID, taskID int64) (*duelsdomain.Duel, error)
	ListByParticipant(ctx context.Context, userID int64, limit int, cursor int64) ([]*duelsdomain.Duel, int, error)
	FindRating(ctx context.Context, userID int64) (*int, error)

	// ResolveActiveDuel — атомарный переход status: 'active' → newStatus, с
	// записью снимка рейтинга (если задан в outcome). CAS по текущему
	// статусу ('active') в WHERE — единственная защита от двойного
	// применения: оба участника опрашивают комнату каждые 4с, и рано или
	// поздно два запроса увидят одно и то же истёкшее время одновременно
	// (см. Волна 2, Блок 1). ok=false — дуэль уже не была 'active' (кто-то
	// успел раньше), тогда НИЧЕГО не применяется — ни статус, ни рейтинг.
	// q — вызывающая сторона сама оборачивает это в tx.WithinTx вместе с
	// публикацией duels.Finished (см. Волна 2, Блок 5) — тот же приём, что
	// и у Save.
	ResolveActiveDuel(ctx context.Context, q db.Querier, duelID, challengerID, opponentID int64, newStatus duelsdomain.Status, outcome ResolveOutcome) (ok bool, err error)
	// FindRatingSnapshot — before/after обеих сторон для уже завершённой
	// дуэли (см. ResolveActiveDuel); всё nil, если дуэль не ranked, ещё не
	// завершилась или завершилась вничью — снимка тогда не было.
	FindRatingSnapshot(ctx context.Context, duelID int64) (challengerBefore, challengerAfter, opponentBefore, opponentAfter *int, err error)
	// RatingDeltas — изменение рейтинга userID в каждой из переданных дуэлей
	// одним запросом (список «мои дуэли»): after − before его стороны.
	// Дуэли без снимка (дружеская, не завершена, ничья) в карту не попадают.
	RatingDeltas(ctx context.Context, duelIDs []int64, userID int64) (map[int64]int, error)

	// ListRatings — все, у кого есть строка в core.duel_ratings (то есть хотя
	// бы одна сыгранная рейтинговая дуэль), по убыванию рейтинга — источник
	// лестницы Эло целиком (недельное движение, seasons). userIDs сужает до
	// набора, nil — без фильтра.
	ListRatings(ctx context.Context, userIDs []int64) ([]RatingEntry, error)
	// RatingsPage — лидерборд Эло одним запросом: верх из limit строк (рейтинг
	// по убыванию, при равенстве — id по возрастанию), число участников и
	// строка viewerID с местом. userIDs сужает лестницу ("моя группа"), nil —
	// вся.
	RatingsPage(ctx context.Context, userIDs []int64, viewerID int64, limit int) (RatingsPage, error)
	// RatingsAsOf — рейтинг "как было" на cutoff: у каждого, кто к этому
	// моменту завершил хотя бы одну рейтинговую дуэль со снимком рейтинга
	// (см. ResolveActiveDuel), — значение "после" из последней такой дуэли.
	// Источник недельного снимка лестницы Эло (seasons). Без сортировки.
	RatingsAsOf(ctx context.Context, cutoff time.Time) ([]RatingEntry, error)
	// WinsLossesBatch — только для переданного набора (обычно — страница
	// лидерборда + своя строка), не для всех: смысла считать W/L тому, кого
	// не показываем, нет.
	WinsLossesBatch(ctx context.Context, userIDs []int64) (map[int64]WinsLosses, error)
}

type Presence struct {
	Present    bool
	LastSeenAt time.Time
}

// ResolveOutcome — параметры атомарного разрешения дуэли (см.
// Repository.ResolveActiveDuel). WinnerID — nil для ничьей. Рейтинговые
// поля — nil у обеих пар сразу, если дуэль friendly или закончилась
// вничью (снимка нет, в отличие от настоящей победы).
type ResolveOutcome struct {
	WinnerID     *int64
	FinishedAt   time.Time
	FinishReason *duelsdomain.FinishReason

	ChallengerRatingBefore *int
	ChallengerRatingAfter  *int
	OpponentRatingBefore   *int
	OpponentRatingAfter    *int
}

// ApplyElo — заполняет снимок рейтинга победы winnerID (рейтинги до —
// прочитанные под блокировкой, см. Repository.LockRatings) и возвращает
// дельту Эло (duelsdomain.EloDelta).
func (o *ResolveOutcome) ApplyElo(challengerID, winnerID int64, winnerRating, loserRating int) int {
	delta := duelsdomain.EloDelta(winnerRating, loserRating)
	winnerAfter, loserAfter := winnerRating+delta, loserRating-delta
	if winnerID == challengerID {
		o.ChallengerRatingBefore, o.ChallengerRatingAfter = &winnerRating, &winnerAfter
		o.OpponentRatingBefore, o.OpponentRatingAfter = &loserRating, &loserAfter
	} else {
		o.OpponentRatingBefore, o.OpponentRatingAfter = &winnerRating, &winnerAfter
		o.ChallengerRatingBefore, o.ChallengerRatingAfter = &loserRating, &loserAfter
	}
	return delta
}

// RatingOr — рейтинг из карты LockRatings или стартовый def.
func RatingOr(ratings map[int64]int, userID int64, def int) int {
	if r, ok := ratings[userID]; ok {
		return r
	}
	return def
}

// ProgressReader — счёт последней/лучшей сдачи участника в конкретной
// дуэли (см. Волна 2, Блок 1) — мост на submissions.Query
// (internal/platform/composition/bridge): submissionsquery.Service уже
// умеет LatestDuelProgress с этой же сигнатурой, отдельного моста не нужно.
type ProgressReader interface {
	LatestDuelProgress(ctx context.Context, duelID, userID int64) (passed, total int, found bool, err error)
}

// RatingEntry — строка рейтинга Эло без обогащения (ник/дан подтягивает
// composite в platform/httpserver, не сам duels).
type RatingEntry struct {
	UserID int64
	Rating int
}

// RankedRating — строка рейтинга Эло с местом в лестнице (1 — первое).
type RankedRating struct {
	RatingEntry
	Place int
}

// RatingsPage — страница лестницы Эло: Items — верх, Total — сколько всего
// участников, Me — строка зрителя (nil — он ещё не в рейтинге).
type RatingsPage struct {
	Items []RankedRating
	Total int
	Me    *RankedRating
}

// WinsLosses — счётчик побед/поражений в рейтинговых дуэлях.
type WinsLosses struct {
	Wins   int
	Losses int
}

// Task — то, что duels знает о задаче: достаточно факта существования.
// AutoCheckable — задача проверяется автоматически (code_judge, или
// ssh_sandbox с check_mode=auto): дуэль на ней разрешима без участия
// человека. Задачи с ручной проверкой не открывают Win() автоматически
// (submissions.Graded для них не наступает мгновенно), гонка на такой
// задаче никогда не завершится раньше таймера — см. Волна 2, Блок 1.
type Task struct {
	ID            int64
	AutoCheckable bool
}

// TaskReader — узкий порт на задачи.
type TaskReader interface {
	Get(ctx context.Context, id int64) (*Task, error)
}

// User — то, что duels знает о пользователе: идентификатор (проверка существования). Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
// Отсутствующий пользователь — nil без ошибки.
type User struct {
	ID int64
}

type UserReader interface {
	GetByID(ctx context.Context, id int64) (*User, error)
}
