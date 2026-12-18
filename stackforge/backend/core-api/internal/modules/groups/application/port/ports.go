// Package port — интерфейсы, которые нужны application-слою groups.
package port

import (
	"context"
	"time"

	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// ErrNoteAlreadySentToday — дневной лимит заметок на пару уже исчерпан.
var ErrNoteAlreadySentToday = apperr.Invalid("этому студенту заметка сегодня уже отправлена")

// Repository — порт хранения агрегата Group + состава участников (отдельная
// таблица, не часть агрегата — см. package doc в domain).
type Repository interface {
	Save(ctx context.Context, q db.Querier, g *groupsdomain.Group) error
	// FindRecentDuplicate — в транзакции q берёт блокировку по (курс,
	// владелец) и ищет поток с тем же названием, вузом и семестром,
	// созданный после since: повтор создания (двойной клик) — тот же поток.
	FindRecentDuplicate(ctx context.Context, q db.Querier, g *groupsdomain.Group, since time.Time) (*groupsdomain.Group, error)
	FindByID(ctx context.Context, id int64) (*groupsdomain.Group, error)
	Delete(ctx context.Context, id int64) (bool, error)
	// ListByOwner — свои потоки (teacher).
	ListByOwner(ctx context.Context, ownerID int64) ([]*groupsdomain.Group, error)
	// ListAll — все потоки (admin); institution — фильтр, пустая строка — без фильтра.
	ListAll(ctx context.Context, institution string) ([]*groupsdomain.Group, error)
	// ListByOwnerPage/ListAllPage — те же списки страницей: id ASC, курсор —
	// id последнего на предыдущей странице (0 — с начала), плюс общее число.
	// ListFilter сужает выдачу (все поля необязательны, фильтры складываются через И).
	ListByOwnerPage(ctx context.Context, ownerID int64, f ListFilter, limit int, cursor int64) ([]*groupsdomain.Group, int, error)
	ListAllPage(ctx context.Context, f ListFilter, limit int, cursor int64) ([]*groupsdomain.Group, int, error)
	// ListAllNewestPage — страница всех потоков по убыванию id (обзор
	// мастерской: свежие сверху), курсор — id последнего потока прошлой
	// страницы (0 — с начала), и общее их число.
	ListAllNewestPage(ctx context.Context, limit int, cursor int64) ([]*groupsdomain.Group, int, error)
	// CountInstitutions — сколько разных вузов среди всех потоков.
	CountInstitutions(ctx context.Context) (int, error)

	AddMember(ctx context.Context, groupID, userID int64) error
	RemoveMember(ctx context.Context, groupID, userID int64) (bool, error)
	// ListMemberIDs — только id: детали участника (ник, прогресс, попытки)
	// собирает query через узкие порты на users/enrollment/submissions, а не
	// сам repository — та же граница, что и везде между Repository и
	// composed read-моделью.
	ListMemberIDs(ctx context.Context, groupID int64) ([]int64, error)
	// ListMemberIDsByGroups — участники каждого потока из набора одним
	// запросом (порядок внутри потока — как у ListMemberIDs); потока без
	// участников в карте нет.
	ListMemberIDsByGroups(ctx context.Context, groupIDs []int64) (map[int64][]int64, error)
	// ListPeerUserIDs — все, с кем userID делит хотя бы один поток, включая
	// самого userID (фильтр "моя группа" в лидерборде, см. platform/httpserver).
	ListPeerUserIDs(ctx context.Context, userID int64) ([]int64, error)
	// IsMember — студент действительно в этом потоке (не в любом другом) —
	// заметку можно послать только своему студенту.
	IsMember(ctx context.Context, groupID, userID int64) (bool, error)

	// ListSchedule — расписание потока (только у уроков, где оно задано).
	ListSchedule(ctx context.Context, groupID int64) ([]groupsdomain.ScheduleEntry, error)
	// ReplaceSchedule заменяет расписание потока целиком (в транзакции q).
	ReplaceSchedule(ctx context.Context, q db.Querier, groupID int64, entries []groupsdomain.ScheduleEntry) error
	// ListScheduleForUser — расписание потока, в котором пользователь учится на
	// курсе (если он в нескольких потоках одного курса — в последнем, куда его
	// добавили); пусто, если потока нет.
	ListScheduleForUser(ctx context.Context, userID, courseID int64) ([]groupsdomain.ScheduleEntry, error)

	// SaveTeacherNote/HasNoteToday — см. groupsdomain.TeacherNote. Дневной
	// лимит проверяется HasNoteToday ради понятного сообщения без похода на
	// запись; гонку двух одновременных отправок решает уникальный индекс —
	// SaveTeacherNote возвращает ErrNoteAlreadySentToday.
	SaveTeacherNote(ctx context.Context, q db.Querier, n *groupsdomain.TeacherNote) error
	HasNoteToday(ctx context.Context, teacherID, studentID int64) (bool, error)
	// DeleteTeacherNote — откат только что сохранённой заметки, если
	// уведомление студенту не доставлено (дневной лимит не сгорает зря).
	DeleteTeacherNote(ctx context.Context, id int64) error
}

// --- courses ---

// Course — то, что groups знает о курсе: название для витрины и состояние
// — новый поток нельзя завести на архивный курс (см. Волна 2, Блок 2;
// уже идущие потоки архива не касаются — они продолжаются как есть).
type Course struct {
	ID    int64
	Title string
	State string
	// Platform — курс для самостоятельного обучения (без потоков).
	Platform bool
}

type CourseReader interface {
	Get(ctx context.Context, id int64) (*Course, error)
}

// --- users ---

// User — то, что groups знает о пользователе: ник, для витрины и ростера,
// имя и фамилия — для журнала и ведомости.
type User struct {
	ID        int64
	Nickname  string
	FirstName string
	LastName  string
}

type UserReader interface {
	GetByID(ctx context.Context, id int64) (*User, error)
	// GetMany — участники потока одним запросом (журнал); пропавших нет.
	GetMany(ctx context.Context, ids []int64) ([]User, error)
	// LastSeenAt — nil, если пользователь ещё не логинился (см. users,
	// Touch/LastSeenAt). Источник "внимание: не заходил N дней".
	LastSeenAt(ctx context.Context, id int64) (*time.Time, error)
	// LastSeenAtBatch — то же для набора пользователей одним запросом; кто
	// ни разу не заходил, в карте отсутствует.
	LastSeenAtBatch(ctx context.Context, ids []int64) (map[int64]time.Time, error)
}

// --- enrollment ---

// EnrollmentReader — прогресс всех, кто записан на курс потока; groups сам
// фильтрует до своих участников, не заводит отдельный метод "по списку id"
// в enrollment ради одного этого места.
type EnrollmentReader interface {
	ProgressByCourse(ctx context.Context, courseID int64) (map[int64]int, error)
	// ProgressFor — прогресс на курсах courseIDs только у userIDs, одним
	// запросом: курс → пользователь → процент (сводка многих потоков разом).
	ProgressFor(ctx context.Context, courseIDs, userIDs []int64) (map[int64]map[int64]int, error)
	// Enroll — членство в потоке подразумевает запись на его курс: если
	// участника ещё не было в enrollment, AddMember записывает его заодно
	// (тот же приём, что и в invites при погашении приглашения).
	Enroll(ctx context.Context, userID, courseID int64) error
}

// --- tasks ---

// TaskIDsReader — id всех задач курса, для подсчёта "сдано N" и для
// перебора при поиске "застрял на тесте" (см. SubmissionsReader.StuckOn).
type TaskIDsReader interface {
	ListIDsByCourse(ctx context.Context, courseID int64) ([]int64, error)
	// ListIDsByCourses — то же для набора курсов одним запросом.
	ListIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64][]int64, error)
}

// --- submissions ---

// PendingSubmission — сабмит, ждущий ручной проверки, для очереди потока.
type PendingSubmission struct {
	SubmissionID int64
	UserID       int64
	TaskID       int64
	TaskTitle    string
	SubmittedAt  time.Time
}

// StuckTest — тест/проверка, которую участник валит подряд (см.
// submissions, StuckOn) — источник колонки "внимание".
type StuckTest struct {
	Name     string
	Attempts int
}

type SubmissionsReader interface {
	SolvedCount(ctx context.Context, userID int64, taskIDs []int64) (int, error)
	// StuckOn — по конкретной задаче; ростер одного потока перебирает задачи
	// курса на каждого участника (см. application/query) — при размере
	// курса и потока в десятки задач/студентов это не проблема. Сводка
	// многих потоков разом (Digests) идёт через StuckPairs.
	StuckOn(ctx context.Context, userID, taskID int64) (*StuckTest, error)
	// StuckPairs — то же правило для всех пар (участник, задача) из наборов
	// одним запросом: карта участник → задачи, на которых он застрял.
	StuckPairs(ctx context.Context, userIDs, taskIDs []int64) (map[int64][]int64, error)
	// ListPendingReview — страница сабмитов в статусе manual_review по
	// задачам курса от участников потока (фильтр в SQL), старые первыми
	// (курсор — id сабмита), и их общее число.
	ListPendingReview(ctx context.Context, taskIDs, userIDs []int64, limit int, cursor int64) ([]PendingSubmission, int, error)
	// CountPendingReview — размер той же очереди (счётчик «на проверке»).
	CountPendingReview(ctx context.Context, taskIDs, userIDs []int64) (int, error)
	// ProgressCells — журнал: по паре (участник, задача) с не пробными
	// сдачами — попытки, первая сдача, первый зачёт, ожидание проверки.
	ProgressCells(ctx context.Context, userIDs, taskIDs []int64) ([]ProgressCell, error)
}

// ProgressCell — сдачи участника по задаче (см. SubmissionsReader).
type ProgressCell struct {
	UserID         int64
	TaskID         int64
	Attempts       int
	AttemptsToPass int
	FirstAttemptAt time.Time
	FirstPassedAt  *time.Time
	InReview       bool
}

// --- содержимое курса (tasks + lessons) ---

// Lesson — урок курса для разделов журнала, в порядке оглавления.
type Lesson struct {
	ID    int64
	Title string
}

// Task — задача курса: столбец журнала. LessonID — nil у задачи без урока;
// Points — очки задачи (по сложности, как в додзё).
type Task struct {
	ID       int64
	Title    string
	LessonID *int64
	Points   int
}

// CourseContentReader — уроки и задачи курса в порядке курса (журнал).
type CourseContentReader interface {
	ListLessons(ctx context.Context, courseID int64) ([]Lesson, error)
	ListTasks(ctx context.Context, courseID int64) ([]Task, error)
}

// --- notifications ---

// NotificationSender — доставка заметки студенту тем же каналом, что и
// уведомления о проверке (см. модуль notifications). groups не знает формат
// хранения уведомлений — только просит отправить; результат, который
// вызывающая сторона не использует (само уведомление), сужен до error —
// тот же приём, что и у EnrollmentReader.Enroll.
type NotificationSender interface {
	// dedupKey — одно уведомление на ключ (повтор не дублирует колокольчик).
	Notify(ctx context.Context, userID int64, kind, title, body string, link *string, dedupKey string) error
}

// ReminderScheduler — постановка напоминаний по расписанию в планировщик отложенных
// событий (platform/scheduler): у каждого своё назначенное время.
type ReminderScheduler interface {
	// ReplaceReminders заменяет напоминания потока: несработавшие прежние отменяются,
	// новые ставятся (в транзакции q). Уже сработавшие остаются историей, поэтому то
	// же напоминание повторно не сработает.
	ReplaceReminders(ctx context.Context, q db.Querier, groupID int64, reminders []groupsdomain.PlannedReminder) error
}

// ListFilter — отбор страницы потоков: вуз (точное совпадение), подстрока
// названия или вуза без учёта регистра, курс.
type ListFilter struct {
	Institution string
	Query       string
	CourseID    int64
}
