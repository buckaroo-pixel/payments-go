package consumer

import "time"

// Локальный контракт входящего события: модуль не импортирует доменные типы
// издателя, связь только по имени события и JSON-полям.

const ProgressUpdatedEvent = "enrollment.ProgressUpdated"

type ProgressUpdated struct {
	UserID    int64
	CourseID  int64
	Progress  int
	UpdatedAt time.Time
}

// UserDeletedEvent — удаление аккаунта (модуль users): участника нужно убрать
// из проекции лидерборда.
const UserDeletedEvent = "users.UserDeleted"

type UserDeleted struct {
	UserID int64
}
