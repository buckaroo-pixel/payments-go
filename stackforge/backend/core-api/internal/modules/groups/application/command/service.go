// Package command — операции groups, которые мутируют состояние:
// Create/Delete/ChangeOwner (admin) и AddMember/RemoveMember (владелец или
// admin). Авторизация "своя группа или admin" — здесь, не в HTTP-мидлваре:
// это бизнес-правило про конкретный ресурс, а не общая роль.
package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Service struct {
	repo          groupsport.Repository
	tx            db.Transactor
	courses       groupsport.CourseReader
	enrollments   groupsport.EnrollmentReader
	notifications groupsport.NotificationSender
	content       groupsport.CourseContentReader
	reminders     groupsport.ReminderScheduler
}

func NewService(
	repo groupsport.Repository, tx db.Transactor,
	coursesReader groupsport.CourseReader, enrollmentReader groupsport.EnrollmentReader, notifications groupsport.NotificationSender,
	content groupsport.CourseContentReader, reminders groupsport.ReminderScheduler,
) *Service {
	return &Service{repo: repo, tx: tx, courses: coursesReader, enrollments: enrollmentReader, notifications: notifications, content: content, reminders: reminders}
}

// Create — только admin (проверка роли — в HTTP-слое, RequireAnyRole; здесь
// только то, что не выразить ролью: курс должен существовать и не быть
// архивным — новый поток на архивном курсе заводить нельзя (см. Волна 2,
// Блок 2), уже идущие потоки архивация не трогает. Сравнение с литералом
// "archived", не coursesdomain.StateArchived — модули друг друга не
// импортируют (см. CLAUDE.md, правило зависимостей).
func (s *Service) Create(ctx context.Context, name, institution, term string, courseID, ownerID int64) (*groupsdomain.Group, error) {
	course, err := s.courses.Get(ctx, courseID)
	if err != nil {
		return nil, err
	}
	if course.State == "archived" {
		return nil, apperr.Invalid("нельзя завести новый поток на архивном курсе")
	}
	if course.Platform {
		return nil, apperr.Invalid("у платформенного курса нет потоков: он для самостоятельного обучения")
	}
	g, err := groupsdomain.NewGroup(name, institution, term, courseID, ownerID)
	if err != nil {
		return nil, err
	}
	// Повтор создания того же потока (двойной клик) — тот же поток, а не
	// второй с половиной студентов в каждом.
	var dup *groupsdomain.Group
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		var err error
		if dup, err = s.repo.FindRecentDuplicate(ctx, q, g, time.Now().Add(-createRepeatWindow)); err != nil || dup != nil {
			return err
		}
		return s.repo.Save(ctx, q, g)
	}); err != nil {
		return nil, err
	}
	if dup != nil {
		return dup, nil
	}
	return g, nil
}

// createRepeatWindow — окно, в котором такой же поток того же владельца на
// том же курсе считается повтором создания.
const createRepeatWindow = 10 * time.Minute

// Delete — только admin.
func (s *Service) Delete(ctx context.Context, id int64) error {
	found, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return apperr.NotFound("поток не найден")
	}
	return nil
}

// ChangeOwner — передать поток другому преподавателю. Только admin.
func (s *Service) ChangeOwner(ctx context.Context, id, newOwnerID int64) (*groupsdomain.Group, error) {
	g, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, apperr.NotFound("поток не найден")
	}
	g.SetOwner(newOwnerID)
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.Save(ctx, q, g)
	}); err != nil {
		return nil, err
	}
	return g, nil
}

// AddMember — владелец потока или admin. Членство подразумевает запись на
// курс потока: если участника ещё не было в enrollment, зачисляем заодно
// (тот же приём, что и в invites при погашении приглашения) — иначе прогресс
// в ростере всегда был бы пустым до отдельного, легко забываемого шага.
func (s *Service) AddMember(ctx context.Context, actorID int64, actorIsAdmin bool, groupID, userID int64) error {
	g, err := s.repo.FindByID(ctx, groupID)
	if err != nil {
		return err
	}
	if g == nil {
		return apperr.NotFound("поток не найден")
	}
	if !actorIsAdmin && !g.IsOwnedBy(actorID) {
		return apperr.Forbidden("это не ваш поток")
	}
	if err := s.enrollments.Enroll(ctx, userID, g.CourseID()); err != nil {
		return err
	}
	return s.repo.AddMember(ctx, groupID, userID)
}

// RemoveMember — владелец потока или admin. Не отчисляет с курса (энролл
// остаётся) — состав потока и запись на курс разные вещи, снятие с потока
// не должно откатывать уже накопленный прогресс студента по курсу.
func (s *Service) RemoveMember(ctx context.Context, actorID int64, actorIsAdmin bool, groupID, userID int64) error {
	g, err := s.repo.FindByID(ctx, groupID)
	if err != nil {
		return err
	}
	if g == nil {
		return apperr.NotFound("поток не найден")
	}
	if !actorIsAdmin && !g.IsOwnedBy(actorID) {
		return apperr.Forbidden("это не ваш поток")
	}
	found, err := s.repo.RemoveMember(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if !found {
		return apperr.NotFound("студент не состоит в потоке")
	}
	return nil
}

// SendNote — короткая заметка студенту от владельца потока или admin, не
// больше раза в день на пару (преподаватель, студент), см. CLAUDE.md,
// Волна 2, Блок 7. Сначала заметка записывается — уникальный индекс дня
// пропускает ровно одну из одновременных отправок (двойной клик), и
// уведомление уходит только за неё, с ключом по id заметки; если
// уведомление не доставлено, заметка откатывается — неудачная доставка не
// тратит дневной лимит преподавателя (ответа у студента нет, это
// одноразовая отправка, а не диалог).
func (s *Service) SendNote(ctx context.Context, actorID int64, actorIsAdmin bool, groupID, studentID int64, text string) error {
	g, err := s.repo.FindByID(ctx, groupID)
	if err != nil {
		return err
	}
	if g == nil {
		return apperr.NotFound("поток не найден")
	}
	if !actorIsAdmin && !g.IsOwnedBy(actorID) {
		return apperr.Forbidden("это не ваш поток")
	}
	isMember, err := s.repo.IsMember(ctx, groupID, studentID)
	if err != nil {
		return err
	}
	if !isMember {
		return apperr.NotFound("студент не состоит в потоке")
	}
	sentToday, err := s.repo.HasNoteToday(ctx, actorID, studentID)
	if err != nil {
		return err
	}
	if sentToday {
		return groupsport.ErrNoteAlreadySentToday
	}

	note, err := groupsdomain.NewTeacherNote(actorID, studentID, text)
	if err != nil {
		return err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SaveTeacherNote(ctx, q, note)
	}); err != nil {
		return err
	}
	key := fmt.Sprintf("teacher_note:%d", note.ID())
	if err := s.notifications.Notify(ctx, studentID, "teacher_note", "Заметка от преподавателя", note.Body(), nil, key); err != nil {
		if delErr := s.repo.DeleteTeacherNote(ctx, note.ID()); delErr != nil {
			return errors.Join(err, delErr)
		}
		return err
	}
	return nil
}

// SetSchedule заменяет расписание потока целиком: владелец потока или admin.
// Расписание — подсказки, а не замки (см. groupsdomain.ScheduleEntry). Урок обязан
// быть в курсе потока (опубликованный), повтор урока — ошибка запроса; запись без
// дат расписанием не считается и отбрасывается (так «очистить урок» — прислать его
// без дат или не присылать).
func (s *Service) SetSchedule(ctx context.Context, actorID int64, actorIsAdmin bool, groupID int64, entries []groupsdomain.ScheduleEntry) error {
	g, err := s.repo.FindByID(ctx, groupID)
	if err != nil {
		return err
	}
	if g == nil {
		return apperr.NotFound("поток не найден")
	}
	if !actorIsAdmin && !g.IsOwnedBy(actorID) {
		return apperr.Forbidden("это не ваш поток")
	}
	lessons, err := s.content.ListLessons(ctx, g.CourseID())
	if err != nil {
		return err
	}
	inCourse := make(map[int64]bool, len(lessons))
	for _, l := range lessons {
		inCourse[l.ID] = true
	}
	seen := make(map[int64]bool, len(entries))
	kept := make([]groupsdomain.ScheduleEntry, 0, len(entries))
	for _, e := range entries {
		if !inCourse[e.LessonID] {
			return apperr.Invalid("урок не принадлежит курсу потока")
		}
		if seen[e.LessonID] {
			return apperr.Invalid("урок указан в расписании дважды")
		}
		seen[e.LessonID] = true
		if e.OpensAt == nil && e.DueAt == nil {
			continue
		}
		if err := e.Validate(); err != nil {
			return err
		}
		kept = append(kept, e)
	}
	// Расписание и напоминания по нему меняются одной транзакцией: у каждого
	// напоминания своё назначенное время, воркер планировщика проснётся к нему сам.
	now := time.Now()
	var planned []groupsdomain.PlannedReminder
	for _, e := range kept {
		planned = append(planned, groupsdomain.PlanReminders(groupID, e, now)...)
	}
	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.ReplaceSchedule(ctx, q, groupID, kept); err != nil {
			return err
		}
		if s.reminders == nil {
			return nil
		}
		return s.reminders.ReplaceReminders(ctx, q, groupID, planned)
	})
}
