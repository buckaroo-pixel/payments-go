// Package port — интерфейсы, которые нужны application-слою activity.
package port

import (
	"context"
	"time"

	activitydomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Repository — хранение Entry и снимка очков/кю/дана для консьюмера (см.
// package doc в domain — снимок нужен только для расчёта "+N"/роста ранга,
// сам по себе наружу не отдаётся).
type Repository interface {
	// Save — append-only; строка с уже записанным ключом дедупликации
	// (user_id, dedup_key) молча пропускается: inserted=false, e остаётся
	// без id. Так повторная доставка события не дописывает вторую строку.
	Save(ctx context.Context, q db.Querier, e *activitydomain.Entry) (inserted bool, err error)
	// ListByUser — лента, свежее сверху, keyset-пагинация той же формы, что
	// и у остальных списков модуля (см. submissions.ListByUser).
	ListByUser(ctx context.Context, userID int64, limit int, cursor int64) ([]*activitydomain.Entry, int, error)
	// ListByUserDay — события одного календарного дня UTC (день — полночь
	// UTC), свежее сверху, та же keyset-пагинация; total — событий в этот
	// день. Источник «активность за день» при клике по клетке календаря.
	ListByUserDay(ctx context.Context, userID int64, day time.Time, limit int, cursor int64) ([]*activitydomain.Entry, int, error)
	// ListActiveDates — календарные даты (без времени), в которые у
	// пользователя было хотя бы одно событие с occurred_at >= since —
	// источник полоски практики (см. Волна 2, Блок 5): само наличие дня
	// проекция уже знает, дополнительно не пересчитывается.
	ListActiveDates(ctx context.Context, userID int64, since time.Time) ([]time.Time, error)
	// CountByDay — число событий по календарным дням UTC (ключ
	// "2006-01-02") в полуинтервале [from, until) — календарь активности
	// профиля за выбранный год.
	CountByDay(ctx context.Context, userID int64, from, until time.Time) (map[string]int, error)

	// RankSnapshot — последний известный снимок очков додзё/кю/дана
	// пользователя; found=false — записи ещё не было (первое событие).
	RankSnapshot(ctx context.Context, userID int64) (points int, kyu, dan *int, found bool, err error)
	SaveRankSnapshot(ctx context.Context, q db.Querier, userID int64, points int, kyu, dan *int) error
}

// Task — то, что activity знает о задаче: название (для текста строки),
// урок, которому она практика (для проверки "закрыт ли урок"), и очки
// додзё за неё (для "+N" в строке сдачи — ровно столько задача добавила
// к карьерной сумме при первом прохождении).
type Task struct {
	ID       int64
	Title    string
	LessonID *int64
	Points   int
}

type TaskReader interface {
	Get(ctx context.Context, id int64) (*Task, error)
}

// Lesson — то, что activity знает об уроке: название и id всех его задач
// (для проверки "все ли задачи урока уже сданы этим пользователем").
type Lesson struct {
	ID      int64
	Title   string
	TaskIDs []int64
}

type LessonReader interface {
	Get(ctx context.Context, id int64) (*Lesson, error)
}

// SubmissionsReader — узкий порт на submissions: id ПЕРВОГО зачтённого (не
// пробного) сабмита пользователя по каждой задаче из набора — задачи без
// зачёта в карте отсутствуют (по нему решается, первое ли это прохождение
// и закрыло ли оно урок — детерминированно, как бы поздно и сколько раз ни
// пришло событие), и текущие очки додзё (проверка роста кю).
type SubmissionsReader interface {
	FirstPassedSubmissionIDs(ctx context.Context, userID int64, taskIDs []int64) (map[int64]int64, error)
	DojoPoints(ctx context.Context, userID int64) (int, error)
}

// RankReader — узкий порт на rank: текущий кю (пересчитывается rank'ом из
// очков додзё на каждый вызов — см. rankquery.Service.Get, package doc
// "ранг вычисляется, не хранится") и дан по переданному рейтингу дуэлей
// (чистая функция, без похода в БД).
type RankReader interface {
	Kyu(ctx context.Context, userID int64) (int, error)
	Dan(rating int) (dan int, ok bool) //nolint:contextcheck // чистая функция, см. rankquery.Service.Dan
}

// DuelRatingReader — текущий рейтинг дуэлей пользователя (см. duelsquery.Rating).
type DuelRatingReader interface {
	Rating(ctx context.Context, userID int64) (int, error)
}
