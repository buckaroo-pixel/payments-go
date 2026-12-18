package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// MaxModuleTitle — длина названия раздела: он стоит заголовком над уроками.
const MaxModuleTitle = 120

// Module — раздел курса: именованная группа подряд идущих уроков. Необязателен:
// урок без раздела (Lesson.ModuleID() == nil) — обычный случай. Порядок уроков
// один на курс и хранится в уроках; раздел знает только своё название и
// положение среди разделов (для пустых).
type Module struct {
	id        int64
	courseID  int64
	title     string
	position  int
	createdAt time.Time
	updatedAt time.Time
}

// NewModule создаёт раздел курса; название обрезается и не бывает пустым.
func NewModule(courseID int64, title string) (*Module, error) {
	title, err := normalizeModuleTitle(title)
	if err != nil {
		return nil, err
	}
	return &Module{courseID: courseID, title: title}, nil
}

func normalizeModuleTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", apperr.Invalid("название раздела обязательно")
	}
	if utf8.RuneCountInString(title) > MaxModuleTitle {
		return "", apperr.Invalid("название раздела длиннее 120 символов")
	}
	return title, nil
}

// HydrateModule реконструирует раздел из хранилища.
func HydrateModule(id, courseID int64, title string, position int, createdAt, updatedAt time.Time) *Module {
	return &Module{id: id, courseID: courseID, title: title, position: position, createdAt: createdAt, updatedAt: updatedAt}
}

// Rename меняет название.
func (m *Module) Rename(title string) error {
	title, err := normalizeModuleTitle(title)
	if err != nil {
		return err
	}
	m.title = title
	return nil
}

// MarkPersisted — вызывает адаптер хранения после вставки/обновления;
// position выбирает база (раздел встаёт последним).
func (m *Module) MarkPersisted(id int64, position int, createdAt, updatedAt time.Time) {
	m.id, m.position, m.createdAt, m.updatedAt = id, position, createdAt, updatedAt
}

func (m *Module) ID() int64            { return m.id }
func (m *Module) CourseID() int64      { return m.courseID }
func (m *Module) Title() string        { return m.title }
func (m *Module) Position() int        { return m.position }
func (m *Module) CreatedAt() time.Time { return m.createdAt }
func (m *Module) UpdatedAt() time.Time { return m.updatedAt }

// Placement — место урока в новой структуре курса: урок и его раздел (nil —
// без раздела). Порядок элементов — порядок уроков.
type Placement struct {
	LessonID int64
	ModuleID *int64
}
