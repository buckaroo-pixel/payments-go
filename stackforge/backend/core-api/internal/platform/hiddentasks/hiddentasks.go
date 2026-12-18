// Package hiddentasks — задачи уроков-черновиков. Урок в состоянии draft скрыт
// от студентов и преподавателей, а значит скрыты и его задачи: их нет в
// «всего задач» курса, в прогрессе, журнале, поиске и по прямой ссылке. Знать
// про это нужно и lessons (у кого состояние), и tasks (у кого связь задачи с
// уроком), а модули друг о друге не знают — поэтому правило собрано здесь,
// на уровне платформы, из публичных запросов обоих.
package hiddentasks

import (
	"context"

	lessonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/query"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
)

// Finder находит скрытые задачи.
type Finder struct {
	Lessons *lessonsquery.Service
	Tasks   *tasksquery.Service
}

// ByCourses — id скрытых задач по курсам (курс -> множество id); курса без
// скрытых задач в карте нет. Два запроса независимо от числа курсов.
func (f Finder) ByCourses(ctx context.Context, courseIDs []int64) (map[int64]map[int64]bool, error) {
	out := make(map[int64]map[int64]bool)
	hidden, err := f.Lessons.HiddenIDsByCourses(ctx, courseIDs)
	if err != nil || len(hidden) == 0 {
		return out, err
	}
	// Задачи читаем только по курсам, где есть черновики.
	withDrafts := make([]int64, 0, len(hidden))
	for id := range hidden {
		withDrafts = append(withDrafts, id)
	}
	byLesson, err := f.Tasks.LessonTaskIDsByCourses(ctx, withDrafts)
	if err != nil {
		return nil, err
	}
	for courseID, lessonIDs := range hidden {
		for _, lessonID := range lessonIDs {
			for _, taskID := range byLesson[courseID][lessonID] {
				if out[courseID] == nil {
					out[courseID] = make(map[int64]bool)
				}
				out[courseID][taskID] = true
			}
		}
	}
	return out, nil
}

// ForCourse — скрытые задачи одного курса.
func (f Finder) ForCourse(ctx context.Context, courseID int64) (map[int64]bool, error) {
	all, err := f.ByCourses(ctx, []int64{courseID})
	if err != nil {
		return nil, err
	}
	return all[courseID], nil
}

// All — id скрытых задач всей платформы (поиск, подбор похожих). Черновиков
// уроков немного, поэтому список короткий.
func (f Finder) All(ctx context.Context) ([]int64, error) {
	lessonIDs, err := f.Lessons.AllHiddenIDs(ctx)
	if err != nil || len(lessonIDs) == 0 {
		return []int64{}, err
	}
	return f.Tasks.IDsByLessons(ctx, lessonIDs)
}
