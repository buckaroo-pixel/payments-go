package consumer

// Локальный контракт входящего события: модуль не импортирует доменные типы
// издателя, связь только по имени события и JSON-полям.

const UserRegisteredEvent = "users.UserRegistered"

type UserRegistered struct {
	UserID int64
	Email  string
}
