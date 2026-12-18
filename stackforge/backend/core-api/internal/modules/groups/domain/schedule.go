package domain

import (
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// Расписание потока — подсказки, а не замки. У урока потока может быть дата
// открытия (OpensAt) и срок (DueAt); урок при этом доступен всегда: блокировать
// урок до даты не будем, одна точка залипания не должна останавливать курс.
// Расписание говорит студенту «открывается с…» и «срок до…», преподавателю — кто
// просрочил.

// ScheduleEntry — расписание одного урока потока. Хотя бы одна из дат задана.
type ScheduleEntry struct {
	LessonID int64
	OpensAt  *time.Time
	DueAt    *time.Time
}

// Validate проверяет запись: хотя бы одна дата, открытие не позже срока.
func (e ScheduleEntry) Validate() error {
	if e.OpensAt == nil && e.DueAt == nil {
		return apperr.Invalid("у урока не задана ни дата открытия, ни срок")
	}
	if e.OpensAt != nil && e.DueAt != nil && e.OpensAt.After(*e.DueAt) {
		return apperr.Invalid("урок не может открываться позже срока сдачи")
	}
	return nil
}

// ScheduleState — состояние урока по расписанию, как его видит студент.
type ScheduleState string

const (
	ScheduleNone     ScheduleState = ""         // расписания нет
	ScheduleUpcoming ScheduleState = "upcoming" // ещё не открыт по плану
	ScheduleOpen     ScheduleState = "open"     // идёт, срок не горит
	ScheduleDueSoon  ScheduleState = "due_soon" // срок через двое суток или меньше
	ScheduleOverdue  ScheduleState = "overdue"  // срок прошёл, задачи не сданы
	ScheduleDone     ScheduleState = "done"     // все задачи урока сданы
)

// DueSoonWindow — за сколько до срока урок считается «срок скоро».
const DueSoonWindow = 48 * time.Hour

// EvaluateSchedule — состояние урока по расписанию на момент now. hasTasks —
// есть ли в уроке задачи (у урока-теории сдавать нечего: просрочить его нельзя),
// done — все ли они сданы студентом. Правило одно для студента и журнала.
func EvaluateSchedule(e ScheduleEntry, now time.Time, hasTasks, done bool) ScheduleState {
	if e.OpensAt == nil && e.DueAt == nil {
		return ScheduleNone
	}
	if hasTasks && done {
		return ScheduleDone
	}
	if hasTasks && e.DueAt != nil && now.After(*e.DueAt) {
		return ScheduleOverdue
	}
	if e.OpensAt != nil && now.Before(*e.OpensAt) {
		return ScheduleUpcoming
	}
	if hasTasks && e.DueAt != nil && e.DueAt.Sub(now) <= DueSoonWindow {
		return ScheduleDueSoon
	}
	return ScheduleOpen
}

// IsOverdueCell — ячейка журнала просрочена: срок урока прошёл, а задача не сдана.
func IsOverdueCell(status CellStatus, due *time.Time, now time.Time) bool {
	return due != nil && now.After(*due) && status != CellPassed
}

// IsLateCell — задача сдана уже после срока урока.
func IsLateCell(passedAt, due *time.Time) bool {
	return passedAt != nil && due != nil && passedAt.After(*due)
}

// ReminderKind — вид напоминания по расписанию потока.
type ReminderKind string

const (
	// ReminderOpened — урок открылся по расписанию.
	ReminderOpened ReminderKind = "opened"
	// ReminderDueSoon — срок сдачи наступит меньше чем через ReminderSoonWindow.
	ReminderDueSoon ReminderKind = "soon"
)

const (
	// ReminderSoonWindow — за сколько до срока напоминать.
	ReminderSoonWindow = 24 * time.Hour
	// ReminderRecentWindow — как давно мог открыться урок, чтобы о нём ещё объявить:
	// расписание, заданное задним числом (урок открылся давно), напоминания не даёт.
	ReminderRecentWindow = 24 * time.Hour
)

// ReminderDue — событие «наступило время напоминания»: по расписанию потока урок
// открылся (Kind opened) или срок сдачи наступит меньше чем через сутки (Kind soon).
// At — момент из расписания, к которому относится напоминание (открытие или срок): по
// нему подписчик узнаёт, что расписание не изменилось с постановки события. Событие
// «сухое» — получателей определяют на момент срабатывания (кто к этому времени ещё не
// сдал), а не при постановке. Публикует планировщик (platform/scheduler) в назначенное
// время; подписчик — notifications.
type ReminderDue struct {
	GroupID  int64        `json:"group_id"`
	LessonID int64        `json:"lesson_id"`
	Kind     ReminderKind `json:"kind"`
	At       time.Time    `json:"at"`
}

func (ReminderDue) Name() string { return "groups.ReminderDue" }

// PlannedReminder — напоминание с назначенным временем срабатывания.
type PlannedReminder struct {
	Due    ReminderDue
	FireAt time.Time
}

// PlanReminders — какие напоминания и на какое время ставить по записи расписания
// (на момент now):
//   - «открылся» — в момент открытия; если открытие уже прошло, но не раньше
//     ReminderRecentWindow назад — сразу; более давнее не объявляется;
//   - «срок скоро» — за ReminderSoonWindow до срока, но не раньше открытия урока; если
//     срок уже ближе суток — сразу; прошедший срок напоминаний не даёт.
func PlanReminders(groupID int64, e ScheduleEntry, now time.Time) []PlannedReminder {
	var out []PlannedReminder
	if e.OpensAt != nil {
		switch {
		case e.OpensAt.After(now):
			out = append(out, PlannedReminder{Due: ReminderDue{GroupID: groupID, LessonID: e.LessonID, Kind: ReminderOpened, At: *e.OpensAt}, FireAt: *e.OpensAt})
		case e.OpensAt.After(now.Add(-ReminderRecentWindow)):
			out = append(out, PlannedReminder{Due: ReminderDue{GroupID: groupID, LessonID: e.LessonID, Kind: ReminderOpened, At: *e.OpensAt}, FireAt: now})
		}
	}
	if e.DueAt != nil && e.DueAt.After(now) {
		fire := e.DueAt.Add(-ReminderSoonWindow)
		if e.OpensAt != nil && fire.Before(*e.OpensAt) {
			fire = *e.OpensAt
		}
		if fire.Before(now) {
			fire = now
		}
		out = append(out, PlannedReminder{Due: ReminderDue{GroupID: groupID, LessonID: e.LessonID, Kind: ReminderDueSoon, At: *e.DueAt}, FireAt: fire})
	}
	return out
}
