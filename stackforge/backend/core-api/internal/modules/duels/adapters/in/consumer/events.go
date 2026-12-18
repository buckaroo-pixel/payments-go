package consumer

// Локальный контракт входящего события: модуль не импортирует доменные типы
// издателя, связь только по имени события и JSON-полям.

const GradedEvent = "submissions.Graded"

type Graded struct {
	TaskID int64
	UserID int64
	Passed bool
	// DryRun — пробный запуск или контрольный прогон: гонку не выигрывает.
	DryRun bool
}
