// Package consumer — подписка activity на чужие доменные события.
// Локальный контракт входящего события: модуль не импортирует доменные
// типы издателя, связь только по имени события и JSON-полям (см. CLAUDE.md,
// правило зависимостей).
package consumer

const GradedEvent = "submissions.Graded"

type Graded struct {
	SubmissionID int64
	TaskID       int64
	UserID       int64
	Passed       bool
	// DryRun — пробный запуск или контрольный прогон: не зачёт, в ленту не идёт.
	DryRun bool
}

const DuelFinishedEvent = "duels.Finished"

type DuelFinished struct {
	DuelID       int64
	ChallengerID int64
	OpponentID   int64
	WinnerID     *int64
	Mode         string
	EloDelta     *int
}
