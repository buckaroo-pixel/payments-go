// Package domain — вызов один-на-один на конкретной задаче: кто первым
// получит зачтённый сабмит после начала дуэли, тот победил. Гонка
// отслеживается подпиской на существующее событие submissions.Graded (см.
// application/command, HandleGradedSubmission) — домен submissions ничего
// не знает про дуэли, зависимость только в одну сторону.
package domain

import (
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Mode string

const (
	ModeFriendly Mode = "friendly"
	ModeRanked   Mode = "ranked"
)

func (m Mode) Valid() bool { return m == ModeFriendly || m == ModeRanked }

type Status string

const (
	StatusPending   Status = "pending"
	StatusActive    Status = "active"
	StatusFinished  Status = "finished"
	StatusDeclined  Status = "declined"
	StatusCancelled Status = "cancelled"
	StatusExpired   Status = "expired"
)

type FinishReason string

const (
	FinishReasonSolved   FinishReason = "solved"
	FinishReasonConceded FinishReason = "conceded"
	FinishReasonTimeout  FinishReason = "timeout"
)

// InviteExpiry/RaceExpiry — константы, не переменные окружения: это решения
// о продолжительности игровой механики, а не параметры среды деплоя.
const (
	InviteExpiry = 10 * time.Minute
	RaceExpiry   = 30 * time.Minute
	// StartDelay даёт обоим участникам одинаковое время открыть комнату
	// после принятия вызова. started_at хранит уже будущий общий момент,
	// поэтому отсчёт не зависит от скорости конкретного браузера.
	StartDelay = 5 * time.Second
)

// Duel — агрегат. Поля приватные, статус меняется только через методы,
// которые защищают допустимые переходы.
type Duel struct {
	id           int64
	taskID       int64
	challengerID int64
	opponentID   int64
	mode         Mode
	status       Status
	winnerID     *int64
	createdAt    time.Time
	startedAt    *time.Time
	finishedAt   *time.Time
	rematchOfID  *int64
	finishReason *FinishReason
}

func NewDuel(taskID, challengerID, opponentID int64, mode Mode) (*Duel, error) {
	if challengerID == opponentID {
		return nil, apperr.Invalid("нельзя вызвать на дуэль самого себя")
	}
	if !mode.Valid() {
		return nil, apperr.Invalid("mode должен быть friendly или ranked")
	}
	return &Duel{
		taskID: taskID, challengerID: challengerID, opponentID: opponentID,
		mode: mode, status: StatusPending,
	}, nil
}

// NewRematch создаёт обычный вызов с привязкой к завершённой дуэли.
// Проверку участников и состояния исходной дуэли делает application.
func NewRematch(sourceID, taskID, challengerID, opponentID int64, mode Mode) (*Duel, error) {
	d, err := NewDuel(taskID, challengerID, opponentID, mode)
	if err != nil {
		return nil, err
	}
	d.rematchOfID = &sourceID
	return d, nil
}

// Hydrate реконструирует Duel из уже персистентного состояния (SELECT-путь
// адаптера).
func Hydrate(id, taskID, challengerID, opponentID int64, mode Mode, status Status, winnerID *int64, createdAt time.Time, startedAt, finishedAt *time.Time, rematchOfID *int64, finishReason *FinishReason) *Duel {
	return &Duel{
		id: id, taskID: taskID, challengerID: challengerID, opponentID: opponentID,
		mode: mode, status: status, winnerID: winnerID,
		createdAt: createdAt, startedAt: startedAt, finishedAt: finishedAt,
		rematchOfID: rematchOfID, finishReason: finishReason,
	}
}

// MarkPersisted — заносит id/createdAt, сгенерированные БД при INSERT.
func (d *Duel) MarkPersisted(id int64, createdAt time.Time) {
	d.id = id
	d.createdAt = createdAt
}

// Accept — принять вызов может только тот, кого вызвали, и только пока
// приглашение ещё не истекло (см. application, expireIfNeeded).
func (d *Duel) Accept(userID int64) error {
	if userID != d.opponentID {
		return apperr.Forbidden("принять вызов может только приглашённый")
	}
	if d.status != StatusPending {
		return apperr.Invalid("вызов уже не ожидает ответа")
	}
	now := time.Now().Add(StartDelay)
	d.status = StatusActive
	d.startedAt = &now
	return nil
}

// Decline — отклонить может только приглашённый.
func (d *Duel) Decline(userID int64) error {
	if userID != d.opponentID {
		return apperr.Forbidden("отклонить вызов может только приглашённый")
	}
	if d.status != StatusPending {
		return apperr.Invalid("вызов уже не ожидает ответа")
	}
	d.status = StatusDeclined
	now := time.Now()
	d.finishedAt = &now
	return nil
}

// Cancel — отменить неотвеченный вызов может только тот, кто его бросил.
// Отдельный от Decline статус: "я передумал" и "меня отклонили" — разные по
// смыслу исходы, схлопывать их в один status было бы потерей информации.
func (d *Duel) Cancel(userID int64) error {
	if userID != d.challengerID {
		return apperr.Forbidden("отменить вызов может только вызвавший")
	}
	if d.status != StatusPending {
		return apperr.Invalid("вызов уже не ожидает ответа")
	}
	d.status = StatusCancelled
	now := time.Now()
	d.finishedAt = &now
	return nil
}

// Win — фиксирует победу участника userID: гонка завершена. Вызывается
// только из HandleGradedSubmission, не из HTTP — участник дуэль не
// "завершает" сам, это следствие обычного зачёта сабмита.
func (d *Duel) Win(userID int64) error {
	if d.status != StatusActive {
		return apperr.Invalid("дуэль не активна")
	}
	if userID != d.challengerID && userID != d.opponentID {
		return apperr.Invalid("победитель должен быть участником дуэли")
	}
	now := time.Now()
	d.status = StatusFinished
	d.winnerID = &userID
	d.finishedAt = &now
	reason := FinishReasonSolved
	d.finishReason = &reason
	return nil
}

// Concede — капитуляция: userID признаёт поражение, победителем становится
// второй участник — тот же исход, что и Win(), просто вызванный
// проигравшим, а не доказанный зачтённым сабмитом. Cчитается настоящим
// поражением, включая рейтинг (см. application/command, resolveWithWinner):
// иначе сдаваться было бы выгоднее, чем ждать честного проигрыша по
// таймеру — сдача обязана стоить ровно столько же (см. CLAUDE.md,
// "Волна 2, Блок 1").
func (d *Duel) Concede(userID int64) (winnerID int64, err error) {
	if d.status != StatusActive {
		return 0, apperr.Invalid("дуэль не активна")
	}
	if userID != d.challengerID && userID != d.opponentID {
		return 0, apperr.Invalid("сдаться может только участник дуэли")
	}
	winnerID = d.challengerID
	if userID == d.challengerID {
		winnerID = d.opponentID
	}
	now := time.Now()
	d.status = StatusFinished
	d.winnerID = &winnerID
	d.finishedAt = &now
	reason := FinishReasonConceded
	d.finishReason = &reason
	return winnerID, nil
}

// Expire — переводит просроченную дуэль в expired; тихо ничего не делает,
// если срок ещё не вышел. Вызывается application на каждом чтении —
// отдельный тикер/reaper для этого избыточен: дуэль не держит реальных
// ресурсов, в отличие от песочницы.
func (d *Duel) Expire(now time.Time) bool {
	if d.status == StatusPending && now.After(d.createdAt.Add(InviteExpiry)) {
		d.status = StatusExpired
		d.finishedAt = &now
		return true
	}
	return false
}

// PastRaceDeadline — истекло ли время гонки для активной дуэли; чистая
// проверка, без мутации. Вызывается до похода за прогрессом участников
// (см. application/query, expireIfNeeded) — сначала дёшево проверяем
// время, и только если оно вышло, идём за счётом тестов.
func (d *Duel) PastRaceDeadline(now time.Time) bool {
	return d.status == StatusActive && d.startedAt != nil && now.After(d.startedAt.Add(RaceExpiry))
}

// ResolveExpiry — переводит истёкшую активную гонку в expired, с
// опциональным победителем по итогам счёта тестов (nil — настоящая ничья,
// см. Волна 2, Блок 1: разница в счёте или таймер без единой сдачи —
// оба случая ничья, различает их только подпись на фронте, не домен).
// false — дуэль уже не подходит (не активна или время ещё не вышло);
// фактическую защиту от двойного применения даёт атомарный UPDATE в
// репозитории (см. duelsport.Repository.ResolveActiveDuel), не эта
// проверка — она только для читаемости вызывающего кода.
func (d *Duel) ResolveExpiry(now time.Time, winnerID *int64) bool {
	if !d.PastRaceDeadline(now) {
		return false
	}
	d.status = StatusExpired
	d.winnerID = winnerID
	d.finishedAt = &now
	reason := FinishReasonTimeout
	d.finishReason = &reason
	return true
}

func (d *Duel) ID() int64                   { return d.id }
func (d *Duel) TaskID() int64               { return d.taskID }
func (d *Duel) ChallengerID() int64         { return d.challengerID }
func (d *Duel) OpponentID() int64           { return d.opponentID }
func (d *Duel) Mode() Mode                  { return d.mode }
func (d *Duel) Status() Status              { return d.status }
func (d *Duel) WinnerID() *int64            { return d.winnerID }
func (d *Duel) CreatedAt() time.Time        { return d.createdAt }
func (d *Duel) StartedAt() *time.Time       { return d.startedAt }
func (d *Duel) FinishedAt() *time.Time      { return d.finishedAt }
func (d *Duel) RematchOfID() *int64         { return d.rematchOfID }
func (d *Duel) FinishReason() *FinishReason { return d.finishReason }

// Challenged — публикуется при вызове на дуэль (command.Service.Challenge).
// Остальные переходы (Accept/Decline/Cancel/Win) уведомление не порождают:
// только "появилось что-то новое", не каждое изменение статуса.
type Challenged struct {
	DuelID       int64
	ChallengerID int64
	OpponentID   int64
	TaskID       int64
}

func (Challenged) Name() string { return "duels.Challenged" }

// Accepted — приглашённый принял вызов; уведомляет вызвавшего и ведёт его
// прямо в комнату ожидания/общего отсчёта.
type Accepted struct {
	DuelID       int64
	ChallengerID int64
	OpponentID   int64
	TaskID       int64
	StartedAt    time.Time
}

func (Accepted) Name() string { return "duels.Accepted" }

// Finished — публикуется при любом окончательном исходе гонки: победа (в
// том числе капитуляция) или истечение таймера, ничья включительно (см.
// Волна 2, Блок 5) — источник строки "дуэль сыграна" в ленте активности.
// WinnerID — nil при ничьей. EloDelta — величина изменения рейтинга (знак
// зависит от перспективы читателя: +EloDelta победителю, −EloDelta
// проигравшему — величина одна и та же по построению, см. EloDelta), nil
// для friendly или ничьей (снимка рейтинга тогда нет).
type Finished struct {
	DuelID       int64
	ChallengerID int64
	OpponentID   int64
	WinnerID     *int64
	Mode         Mode
	EloDelta     *int
}

func (Finished) Name() string { return "duels.Finished" }
