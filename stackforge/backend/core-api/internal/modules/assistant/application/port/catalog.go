package port

import "context"

// Actor — от чьего имени агент выполняет инструмент: ровно этому пользователю
// инструмент показывает то, что ему показал бы обычный интерфейс (видимость,
// статусы решённого). Роль и прочее мост достаёт сам по UserID.
type Actor struct {
	UserID int64
}

// TaskQuery — фильтры поиска задач для инструмента search_tasks. Пустые поля
// не фильтруют; условия складываются через И.
type TaskQuery struct {
	Text         string
	Branch       string   // code_judge | ssh_sandbox, "" — обе
	Difficulties []string // easy | medium | hard | expert, любая из
	Tags         []string // у задачи должны быть все
	// Level "mine" — только тиры, доступные пользователю по его рангу.
	Level string
	// Tier — ровно этот тир: k1–k10 (кю) или d1–d7 (дан).
	Tier         string
	OnlyUnsolved bool
	// Sort: "" (по уровню пользователя), easy, hard, fresh, points.
	Sort  string
	Limit int
}

// TaskBrief — краткая карточка задачи для результата инструмента. State —
// состояние пользователя: new / attempted / solved.
type TaskBrief struct {
	ID         int64
	Title      string
	Branch     string
	Difficulty string
	Tier       string // «5 кю», «2 дан» или пусто
	Tags       []string
	Points     int
	State      string
	CourseID   *int64
}

// TaskDetail — задача целиком (без тест-кейсов, эталонов и чекер-скриптов).
type TaskDetail struct {
	TaskBrief
	Description string
}

// TaskCatalog — поиск и чтение задач платформы. Реализует мост в
// composition/bridge поверх модулей tasks, submissions, rank, courses —
// ассистент (листовой модуль) их не импортирует. Видимость как в интерфейсе:
// студент не видит непроверенные задачи и задачи черновиков курсов.
type TaskCatalog interface {
	// SearchTasks — до q.Limit задач и сколько всего подходит под фильтры.
	SearchTasks(ctx context.Context, actor Actor, q TaskQuery) (items []TaskBrief, total int, err error)
	// GetTask — nil без ошибки, если задачи нет или пользователь её не видит.
	GetTask(ctx context.Context, actor Actor, id int64) (*TaskDetail, error)
}

// CourseBrief — краткая карточка курса для результата инструмента. Enrolled и
// Progress — запись и прогресс самого пользователя (0, если не записан).
type CourseBrief struct {
	ID          int64
	Title       string
	Description string
	Branch      string // code_judge | ssh_sandbox
	State       string // live | draft | archived
	Lessons     int
	Tasks       int
	Enrolled    bool
	Progress    int
}

// LessonBrief — урок в оглавлении: сколько в нём задач и сколько из них
// решено пользователем.
type LessonBrief struct {
	ID     int64
	Title  string
	Tasks  int
	Passed int
}

// CourseDetail — курс с оглавлением. NextLesson — урок, с которого
// пользователю продолжать (первый с нерешёнными задачами), nil — нечего
// продолжать (курс пройден или задач нет).
type CourseDetail struct {
	CourseBrief
	Lessons    []LessonBrief
	NextLesson *LessonBrief
}

// CourseCatalog — поиск и чтение курсов. Видимость как в интерфейсе: черновики
// видит только администратор.
type CourseCatalog interface {
	// SearchCourses — до limit курсов и сколько подходит всего; пустой text —
	// весь каталог.
	SearchCourses(ctx context.Context, actor Actor, text string, limit int) (items []CourseBrief, total int, err error)
	// GetCourse — nil без ошибки, если курса нет или он пользователю недоступен.
	GetCourse(ctx context.Context, actor Actor, id int64) (*CourseDetail, error)
}

// CourseProgress — прогресс пользователя по одному курсу, на который он записан.
type CourseProgress struct {
	CourseID   int64
	Title      string
	Progress   int
	NextLesson *LessonBrief
}

// Progress — сводка пользователя: ранг, очки, решённое, рейтинг дуэлей и
// курсы в процессе.
type Progress struct {
	Kyu        int
	Dan        *int
	Points     int
	NextKyuAt  int // очков додзё до порога следующего кю; 0 — выше некуда
	Solved     int
	DuelRating int
	Courses    []CourseProgress
}

// ProgressReader — сводка прогресса самого пользователя.
type ProgressReader interface {
	MyProgress(ctx context.Context, actor Actor) (*Progress, error)
}
