// Package domain — Entry: одна строка ленты активности студента. Только
// четыре вида, больше не придумываем (см. CLAUDE.md, Волна 2, Блок 5):
// сдача зачтена, дуэль сыграна, урок закрыт, ранг вырос. Агрегат без
// command-мутаций снаружи модуля — единственный писатель на весь модуль —
// application/command.Service, вызываемый только из adapters/in/consumer
// (проекция из реальных доменных событий, не с фронта и не по расписанию).
package domain

import (
	"fmt"
	"time"
)

type Kind string

const (
	KindSubmissionPassed Kind = "submission_passed"
	KindDuelPlayed       Kind = "duel_played"
	KindLessonClosed     Kind = "lesson_closed"
	KindRankIncreased    Kind = "rank_increased"
)

// Entry — поля приватные, создаётся только через NewEntry с уже готовым
// человекочитаемым текстом (title/gain считает вызывающая сторона один раз,
// не хранит сырые числа для пересборки на каждое чтение).
type Entry struct {
	id         int64
	userID     int64
	kind       Kind
	title      string
	gain       string
	dedupKey   string
	occurredAt time.Time
}

// NewEntry — dedupKey — естественный ключ факта в пределах пользователя
// (см. TaskKey/LessonKey/…): одна строка на факт, как бы часто ни пришло
// породившее его событие (повторная доставка, повторное решение).
func NewEntry(userID int64, kind Kind, title, gain, dedupKey string) *Entry {
	return &Entry{userID: userID, kind: kind, title: title, gain: gain, dedupKey: dedupKey}
}

// Ключи дедупликации строк ленты (core.activity.dedup_key): задача сдана —
// один раз на задачу, урок закрыт — один раз на урок, ступень ранга —
// один раз на ступень, дуэль — один раз на дуэль.
func TaskKey(taskID int64) string     { return fmt.Sprintf("task:%d", taskID) }
func LessonKey(lessonID int64) string { return fmt.Sprintf("lesson:%d", lessonID) }
func KyuKey(kyu int) string           { return fmt.Sprintf("kyu:%d", kyu) }
func DanKey(dan int) string           { return fmt.Sprintf("dan:%d", dan) }
func DuelKey(duelID int64) string     { return fmt.Sprintf("duel:%d", duelID) }

// Hydrate реконструирует Entry из уже персистентного состояния (SELECT-путь
// адаптера).
func Hydrate(id, userID int64, kind Kind, title, gain string, occurredAt time.Time) *Entry {
	return &Entry{id: id, userID: userID, kind: kind, title: title, gain: gain, occurredAt: occurredAt}
}

// MarkPersisted — заносит id/occurred_at, сгенерированные БД при INSERT.
func (e *Entry) MarkPersisted(id int64, occurredAt time.Time) {
	e.id = id
	e.occurredAt = occurredAt
}

func (e *Entry) ID() int64             { return e.id }
func (e *Entry) UserID() int64         { return e.userID }
func (e *Entry) Kind() Kind            { return e.kind }
func (e *Entry) Title() string         { return e.title }
func (e *Entry) Gain() string          { return e.gain }
func (e *Entry) DedupKey() string      { return e.dedupKey }
func (e *Entry) OccurredAt() time.Time { return e.occurredAt }
