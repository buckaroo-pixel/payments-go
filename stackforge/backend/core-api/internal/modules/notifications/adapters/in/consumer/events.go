package consumer

import "time"

// Локальный контракт входящих событий: модуль не импортирует доменные типы
// издателей, связь только по имени события и JSON-полям.

const (
	StudentEnrolledEvent = "enrollment.StudentEnrolled"
	GradedEvent          = "submissions.Graded"
	ChallengedEvent      = "duels.Challenged"
	AcceptedEvent        = "duels.Accepted"
	// OrderPaidEvent — заказ платформенного курса оплачен (orders).
	OrderPaidEvent = "orders.OrderPaid"
	// ReminderDueEvent — время напоминания по расписанию потока наступило (урок открылся
	// или срок сдачи скоро).
	ReminderDueEvent = "groups.ReminderDue"
)

type StudentEnrolled struct {
	UserID   int64
	CourseID int64
}

type Graded struct {
	TaskID   int64
	CourseID *int64
	UserID   int64
	Passed   bool
	// Comment — причина отклонения при ручной проверке (см. submissions,
	// Submission.Grade — обязателен при passed=false); у авто-исхода nil.
	Comment *string
	// DryRun — пробный запуск или контрольный прогон: не зачёт, уведомления нет.
	DryRun bool
	// Manual — исход поставил преподаватель; об автопроверке уведомления нет.
	Manual bool
}

type Challenged struct {
	DuelID       int64
	ChallengerID int64
	OpponentID   int64
	TaskID       int64
}

type Accepted struct {
	DuelID       int64
	ChallengerID int64
	OpponentID   int64
	TaskID       int64
}

// ReminderDue — «наступило время напоминания» по расписанию потока (его публикует
// планировщик в назначенное время). Kind: "opened" (урок открылся) или "soon" (срок
// меньше чем через сутки); At — момент из расписания, к которому относится напоминание.
// Получателей определяет groups на момент срабатывания.
type ReminderDue struct {
	GroupID  int64     `json:"group_id"`
	LessonID int64     `json:"lesson_id"`
	Kind     string    `json:"kind"`
	At       time.Time `json:"at"`
}

// OrderPaid — «заказ оплачен» (orders): издатель не задаёт имён JSON-полей, поэтому
// ключи — имена полей его структуры (декодер регистр не различает).
type OrderPaid struct {
	OrderID   int64
	UserID    int64
	CourseID  int64
	AmountRub int
}
