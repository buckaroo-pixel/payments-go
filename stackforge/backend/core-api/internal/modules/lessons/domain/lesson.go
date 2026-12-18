// Package domain — агрегат Lesson: теория курса, подкреплённая практикой.
// Практика — обычные tasks.Task, привязанные к уроку через необязательный
// Task.LessonID (см. пакет tasks); сам Lesson про практику ничего не знает,
// чтобы не заводить обратную зависимость lessons -> tasks — их сшивает
// platform/httpserver.handleGetLesson на чтении.
package domain

import (
	"errors"
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// ErrSlugExists — урок с таким slug уже существует в этом курсе.
var ErrSlugExists = errors.New("урок с таким slug уже существует в этом курсе")

type Slug string

func NewSlug(s string) (Slug, error) {
	if s == "" {
		return "", apperr.Invalid("slug обязателен")
	}
	return Slug(s), nil
}

func (s Slug) String() string { return string(s) }

// State — видимость урока. Черновик виден только админу: студентам и
// преподавателям его нет ни в оглавлении, ни по прямой ссылке, а задачи
// черновика не входят в «всего задач» курса и в прогресс. Переходы в обе
// стороны свободны: скрыть уже опубликованный урок можно, прогресс по нему
// просто перестаёт учитываться.
type State string

const (
	StateDraft     State = "draft"
	StatePublished State = "published"
)

func (s State) Valid() bool { return s == StateDraft || s == StatePublished }

// Outline — строка оглавления: урок без теории. Теория — самое тяжёлое поле
// урока (Markdown на несколько КБ), а витрине и сводкам нужны только
// заголовки в порядке прохождения.
type Outline struct {
	ID       int64
	CourseID int64
	Title    string
	// ModuleID — раздел курса; nil — урок без раздела.
	ModuleID *int64
}

// Lesson — агрегат. Живёт только внутри курса: в отличие от задачи (см.
// tasks.Task.CourseID), урок вне курса лишён смысла — нечего проходить по
// порядку без курса, которому принадлежит position.
type Lesson struct {
	id        int64
	courseID  int64
	slug      Slug
	title     string
	theory    string
	position  int
	state     State
	moduleID  *int64
	createdAt time.Time
	updatedAt time.Time
}

// Draft — вход для NewLesson/Rename. State при создании необязателен: пусто —
// опубликованный; Rename состояние не трогает (его меняют Publish/Unpublish).
type Draft struct {
	Slug     string
	Title    string
	Theory   string
	Position int
	State    State
	// ModuleID — раздел курса (необязателен); только при создании, у
	// существующего урока раздел меняет «структура курса».
	ModuleID *int64
}

func NewLesson(courseID int64, d Draft) (*Lesson, error) {
	slug, err := NewSlug(d.Slug)
	if err != nil {
		return nil, err
	}
	if d.Title == "" {
		return nil, apperr.Invalid("title обязателен")
	}

	state := d.State
	if state == "" {
		state = StatePublished
	}
	if !state.Valid() {
		return nil, apperr.Invalid("state должен быть draft или published")
	}

	return &Lesson{
		courseID: courseID,
		slug:     slug,
		title:    d.Title,
		theory:   d.Theory,
		position: d.Position,
		state:    state,
		moduleID: d.ModuleID,
	}, nil
}

// Hydrate реконструирует Lesson из уже персистентного состояния
// (SELECT-путь адаптера) — не проверяет инварианты повторно, доверяет БД.
func Hydrate(id, courseID int64, slug Slug, title, theory string, position int, state State, moduleID *int64, createdAt, updatedAt time.Time) *Lesson {
	return &Lesson{
		id: id, courseID: courseID, slug: slug, title: title, theory: theory,
		position: position, state: state, moduleID: moduleID, createdAt: createdAt, updatedAt: updatedAt,
	}
}

// MarkPersisted — единственный экспортированный мутатор, которым адаптер
// вправе трогать агрегат снаружи пакета.
func (l *Lesson) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	l.id = id
	l.createdAt = createdAt
	l.updatedAt = updatedAt
}

// AssignPosition записывает позицию, выбранную базой при вставке (позиция 0 в
// Draft означает «в конец курса»); вызывает только адаптер хранения.
func (l *Lesson) AssignPosition(p int) { l.position = p }

// Rename обновляет содержимое урока (кроме slug — он стабильный ключ).
func (l *Lesson) Rename(d Draft) error {
	if d.Title == "" {
		return apperr.Invalid("title обязателен")
	}
	l.title = d.Title
	l.theory = d.Theory
	l.position = d.Position
	return nil
}

// Publish делает урок видимым студентам; Unpublish — прячет. Повторный
// вызов ничего не меняет.
func (l *Lesson) Publish()   { l.state = StatePublished }
func (l *Lesson) Unpublish() { l.state = StateDraft }

// Published — виден ли урок студентам.
func (l *Lesson) Published() bool { return l.state == StatePublished }

func (l *Lesson) ID() int64       { return l.id }
func (l *Lesson) CourseID() int64 { return l.courseID }
func (l *Lesson) Slug() Slug      { return l.slug }
func (l *Lesson) Title() string   { return l.title }
func (l *Lesson) Theory() string  { return l.theory }
func (l *Lesson) Position() int   { return l.position }
func (l *Lesson) State() State    { return l.state }

// ModuleID — раздел урока; nil — урок без раздела.
func (l *Lesson) ModuleID() *int64     { return l.moduleID }
func (l *Lesson) CreatedAt() time.Time { return l.createdAt }
func (l *Lesson) UpdatedAt() time.Time { return l.updatedAt }

// Created — публикуется после успешного создания урока.
type Created struct {
	LessonID int64
	CourseID int64
	Slug     string
}

func (Created) Name() string { return "lessons.Created" }
