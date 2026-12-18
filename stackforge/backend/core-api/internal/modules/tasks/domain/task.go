// Package domain — агрегат Task, принадлежит курсу, форма зависит от его
// типа: для code_judge — language_id + TestCase'ы, для ssh_sandbox —
// check_mode (auto/manual) + checker_script. Ровно одна форма валидна для
// курса данного типа — это инвариант самого Task, а не проверка снаружи в
// application.
package domain

import (
	"errors"
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// Type — тип задачи. Значения совпадают с типами курсов (code_judge,
// ssh_sandbox), но это собственный тип модуля: tasks не импортирует courses.
type Type string

const (
	TypeCodeJudge  Type = "code_judge"
	TypeSSHSandbox Type = "ssh_sandbox"
)

func (t Type) Valid() bool {
	return t == TypeCodeJudge || t == TypeSSHSandbox
}

// ErrSlugExists — задача с таким slug уже существует в этом курсе.
var ErrSlugExists = errors.New("задача с таким slug уже существует в этом курсе")

type Slug string

func NewSlug(s string) (Slug, error) {
	if s == "" {
		return "", apperr.Invalid("slug обязателен")
	}
	return Slug(s), nil
}

func (s Slug) String() string { return string(s) }

type CheckMode string

const (
	CheckModeAuto   CheckMode = "auto"
	CheckModeManual CheckMode = "manual"
)

func (m CheckMode) Valid() bool {
	return m == CheckModeAuto || m == CheckModeManual
}

// Difficulty — общая для обоих типов курса, определяет очки додзё за
// прохождение задачи (см. rank): не любая пройденная задача стоит
// одинаково, сложная должна поднимать ранг заметно быстрее простой.
type Difficulty string

const (
	DifficultyEasy   Difficulty = "easy"
	DifficultyMedium Difficulty = "medium"
	DifficultyHard   Difficulty = "hard"
	DifficultyExpert Difficulty = "expert"
)

// Difficulties — все сложности по возрастанию: easy → expert. Порядок
// «сначала лёгкие»/«сначала сложные» и таблица очков каталога строятся из
// этого списка, а не из копии в SQL.
var Difficulties = []Difficulty{DifficultyEasy, DifficultyMedium, DifficultyHard, DifficultyExpert}

func (d Difficulty) Valid() bool {
	switch d {
	case DifficultyEasy, DifficultyMedium, DifficultyHard, DifficultyExpert:
		return true
	}
	return false
}

// Points — очки додзё за одно прохождение задачи этой сложности. Значения
// растут не линейно, а примерно вдвое — иначе легко набить ранг чистым
// количеством лёгких задач, обесценивая сложные.
func (d Difficulty) Points() int {
	switch d {
	case DifficultyEasy:
		return 2
	case DifficultyMedium:
		return 5
	case DifficultyHard:
		return 10
	case DifficultyExpert:
		return 20
	default:
		return 0
	}
}

// Task — агрегат. Поля приватные, менять — только через методы, которые
// защищают форму задачи в соответствии с её типом.
type Task struct {
	id int64
	// courseID — nil у "миссии" додзё: задачи вне курса, в общем каталоге,
	// доступной без энролла.
	courseID *int64
	// taskType хранится на самой задаче, а не вычисляется из courses.Type()
	// курса-владельца: у миссии без курса взять его больше неоткуда, а после
	// создания тип задачи всё равно неизменен (как и Course.Type()).
	taskType Type
	// lessonID — необязательный: задача как практика конкретного урока (см.
	// пакет lessons). nil — задача в курсе сама по себе, вне какого-либо
	// урока, либо миссия вне курса.
	lessonID    *int64
	slug        Slug
	title       string
	description string
	// difficulty — общее для code_judge и ssh_sandbox, обязательное.
	difficulty Difficulty

	// code_judge
	languageID *int
	// cpuTimeLimit — секунды, поле Judge0 (cpu_time_limit) как есть; nil —
	// дефолт judge0.conf. Настраивается на уровне задачи, а не платформы:
	// сложным алгоритмическим задачам нужен запас больше, чем простым.
	cpuTimeLimit *float64

	// ssh_sandbox
	checkMode     *CheckMode
	checkerScript *string
	// diagnosticScript — необязательный, только при check_mode=manual: не
	// решает pass/fail (в отличие от checkerScript), а даёт проверяющему
	// артефакт вместо голого "студент нажал готово" (см. submissions,
	// SubmitManual).
	diagnosticScript *string
	// sandboxTTLMinutes — необязательный, только для ssh_sandbox: сколько
	// живёт песочница студента для конкретной задачи; nil — дефолт
	// платформы (см. sandboxsessions).
	sandboxTTLMinutes *int

	// kyuTier/danTier — витринные "сколько эта задача примерно стоит на
	// лестнице ранга" (см. rank, та же шкала: кю 10→1, дан 1→7), НЕ влияют
	// на подсчёт очков додзё — тот целиком на difficulty.Points(). Ровно
	// одно из двух непусто. При создании считаются от difficulty
	// (см. defaultTier), дальше редактируются независимо через SetTier —
	// Rename их не трогает.
	kyuTier *int
	danTier *int

	// verifiedAt — см. Волна 2, Блок 4: nil, пока задача не прошла три
	// контрольных прогона (RequiresVerification()==true) — тогда студентам
	// не отдаётся (см. application/query). Задачи, которым автоматическая
	// проверка не нужна (check_mode=manual — каждую сдачу и так смотрит
	// человек), верны с момента создания, гейт их не касается.
	verifiedAt *time.Time

	createdAt time.Time
	updatedAt time.Time
}

// Draft описывает желаемое содержимое задачи — вход для NewTask/Rename,
// одинаковый для обоих типов курса, лишние поля для конкретного типа
// проверяются и отклоняются внутри.
type Draft struct {
	Slug        string
	Title       string
	Description string
	Difficulty  Difficulty
	// LessonID — см. Task.lessonID. Согласованность с курсом задачи
	// проверяет application (пакет tasks/domain не знает про lessons).
	LessonID          *int64
	LanguageID        *int
	CPUTimeLimit      *float64
	CheckMode         *CheckMode
	CheckerScript     *string
	DiagnosticScript  *string
	SandboxTTLMinutes *int
}

// NewTask создаёt новую задачу, проверяя, что её форма соответствует
// taskType — невалидную для данного типа задачу нельзя даже сконструировать.
// courseID — nil для миссии додзё вне курса.
func NewTask(taskType Type, courseID *int64, d Draft) (*Task, error) {
	slug, err := NewSlug(d.Slug)
	if err != nil {
		return nil, err
	}
	if d.Title == "" {
		return nil, apperr.Invalid("title обязателен")
	}
	if err := validateShape(taskType, courseID, d); err != nil {
		return nil, err
	}
	kyuTier, danTier := defaultTier(d.Difficulty)

	t := &Task{
		courseID:          courseID,
		taskType:          taskType,
		lessonID:          d.LessonID,
		slug:              slug,
		title:             d.Title,
		description:       d.Description,
		difficulty:        d.Difficulty,
		languageID:        d.LanguageID,
		cpuTimeLimit:      d.CPUTimeLimit,
		checkMode:         d.CheckMode,
		checkerScript:     d.CheckerScript,
		diagnosticScript:  d.DiagnosticScript,
		sandboxTTLMinutes: d.SandboxTTLMinutes,
		kyuTier:           kyuTier,
		danTier:           danTier,
	}
	t.syncVerification()
	return t, nil
}

// RequiresVerification — только задачи с автоматическим чекером (code_judge,
// ssh_sandbox с check_mode=auto) нуждаются в контрольных прогонах (см.
// Волна 2, Блок 4, Verify) — check_mode=manual каждую сдачу и так смотрит
// человек, дублировать это гейтом бессмысленно.
func (t *Task) RequiresVerification() bool {
	return t.taskType == TypeCodeJudge || (t.checkMode != nil && *t.checkMode == CheckModeAuto)
}

// Verified — можно ли отдавать задачу студентам.
func (t *Task) Verified() bool {
	return !t.RequiresVerification() || t.verifiedAt != nil
}

func (t *Task) VerifiedAt() *time.Time { return t.verifiedAt }

// Verify — отмечает задачу проверенной. Сами три контрольных прогона
// сверяет application-слой (см. application/command, Verify) — здесь
// только мутация состояния, без похода за submissions.
func (t *Task) Verify(at time.Time) error {
	if !t.RequiresVerification() {
		return apperr.Invalid("эта задача не требует проверки — она уже верна")
	}
	t.verifiedAt = &at
	return nil
}

// syncVerification — приводит verifiedAt в соответствие с
// RequiresVerification() после создания или правки формы задачи (см.
// Rename): контент или режим проверки мог поменяться — старые контрольные
// прогоны для новой формы задачи ничего не доказывают, а задача, переставшая
// нуждаться в проверке (например check_mode auto -> manual), не должна
// оставаться скрытой от студентов до случайного нового прогона.
func (t *Task) syncVerification() {
	if t.RequiresVerification() {
		t.verifiedAt = nil
	} else if t.verifiedAt == nil {
		now := time.Now()
		t.verifiedAt = &now
	}
}

// defaultTier — начальный кю/дан-тир новой задачи по её сложности; только
// отправная точка (SetTier меняет её независимо от difficulty впоследствии).
func defaultTier(d Difficulty) (kyuTier, danTier *int) {
	tier := func(v int) *int { return &v }
	switch d {
	case DifficultyEasy:
		return tier(8), nil
	case DifficultyMedium:
		return tier(5), nil
	case DifficultyHard:
		return tier(2), nil
	case DifficultyExpert:
		return nil, tier(1)
	default:
		return nil, nil
	}
}

// Hydrate реконструирует Task из уже персистентного состояния (SELECT-путь
// адаптера) — не проверяет инварианты повторно, доверяет БД.
func Hydrate(
	id int64, courseID *int64, taskType Type, lessonID *int64, slug Slug, title, description string,
	difficulty Difficulty, languageID *int, cpuTimeLimit *float64, checkMode *CheckMode, checkerScript, diagnosticScript *string,
	sandboxTTLMinutes *int, kyuTier, danTier *int, verifiedAt *time.Time, createdAt, updatedAt time.Time,
) *Task {
	return &Task{
		id: id, courseID: courseID, taskType: taskType, lessonID: lessonID, slug: slug, title: title, description: description,
		difficulty: difficulty, languageID: languageID, cpuTimeLimit: cpuTimeLimit, checkMode: checkMode,
		checkerScript: checkerScript, diagnosticScript: diagnosticScript, sandboxTTLMinutes: sandboxTTLMinutes,
		kyuTier: kyuTier, danTier: danTier, verifiedAt: verifiedAt,
		createdAt: createdAt, updatedAt: updatedAt,
	}
}

// MarkPersisted — единственный экспортированный мутатор, которым адаптер
// вправе трогать агрегат снаружи пакета.
func (t *Task) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	t.id = id
	t.createdAt = createdAt
	t.updatedAt = updatedAt
}

// Rename обновляет содержимое задачи (кроме slug и типа — они стабильны:
// slug ключ, а тип задачи, как и Course.Type(), фиксируется при создании
// навсегда — смена формы задним числом рассинхронизировала бы уже
// накопленные сабмиты/тест-кейсы).
func (t *Task) Rename(d Draft) error {
	if d.Title == "" {
		return apperr.Invalid("title обязателен")
	}
	if err := validateShape(t.taskType, t.courseID, d); err != nil {
		return err
	}
	t.title = d.Title
	t.description = d.Description
	t.difficulty = d.Difficulty
	t.lessonID = d.LessonID
	t.languageID = d.LanguageID
	t.cpuTimeLimit = d.CPUTimeLimit
	t.checkMode = d.CheckMode
	t.checkerScript = d.CheckerScript
	t.diagnosticScript = d.DiagnosticScript
	t.sandboxTTLMinutes = d.SandboxTTLMinutes
	// Содержимое/режим проверки могли поменяться — старые контрольные
	// прогоны для новой формы задачи ничего не доказывают (см. Волна 2,
	// Блок 4, syncVerification).
	t.syncVerification()
	return nil
}

// Unverify — старые контрольные прогоны перестали что-то доказывать (см.
// application/command, тест-кейсы code_judge изменились) — вызывается
// снаружи Rename, тем, кто сам не проходит через него (управление
// тест-кейсами).
func (t *Task) Unverify() {
	if t.RequiresVerification() {
		t.verifiedAt = nil
	}
}

// MaxKyuTier/MaxDanTier — границы витринного тира: кю от 1 до 10, дан от 1
// до 7.
const (
	MaxKyuTier = 10
	MaxDanTier = 7
)

// SetTier меняет витринный тир независимо от difficulty (см. package doc у
// kyuTier/danTier) — ровно одно из двух должно быть задано.
func (t *Task) SetTier(kyuTier, danTier *int) error {
	if kyuTier != nil && danTier != nil {
		return apperr.Invalid("kyu_tier и dan_tier взаимоисключающи")
	}
	if kyuTier == nil && danTier == nil {
		return apperr.Invalid("нужен ровно один из kyu_tier/dan_tier")
	}
	if kyuTier != nil && (*kyuTier < 1 || *kyuTier > MaxKyuTier) {
		return apperr.Invalid("kyu_tier должен быть от 1 до 10")
	}
	if danTier != nil && (*danTier < 1 || *danTier > MaxDanTier) {
		return apperr.Invalid("dan_tier должен быть от 1 до 7")
	}
	t.kyuTier = kyuTier
	t.danTier = danTier
	return nil
}

// courseID — nil у миссии вне курса: ручная проверка ей недоступна.
func validateShape(taskType Type, courseID *int64, d Draft) error {
	if !d.Difficulty.Valid() {
		return apperr.Invalid("difficulty обязателен и должен быть easy, medium, hard или expert")
	}
	switch taskType {
	case TypeCodeJudge:
		if d.LanguageID == nil {
			return apperr.Invalid("language_id обязателен для задач курса code_judge")
		}
		if d.CPUTimeLimit != nil && *d.CPUTimeLimit <= 0 {
			return apperr.Invalid("cpu_time_limit должен быть положительным")
		}
		if d.CheckMode != nil || d.CheckerScript != nil || d.DiagnosticScript != nil || d.SandboxTTLMinutes != nil {
			return apperr.Invalid("check_mode/checker_script/diagnostic_script/sandbox_ttl_minutes не применимы для задач курса code_judge")
		}
	case TypeSSHSandbox:
		if d.LanguageID != nil || d.CPUTimeLimit != nil {
			return apperr.Invalid("language_id/cpu_time_limit не применимы для задач курса ssh_sandbox")
		}
		if d.CheckMode == nil || !d.CheckMode.Valid() {
			return apperr.Invalid("check_mode обязателен и должен быть auto или manual для задач курса ssh_sandbox")
		}
		if d.SandboxTTLMinutes != nil && *d.SandboxTTLMinutes <= 0 {
			return apperr.Invalid("sandbox_ttl_minutes должен быть положительным")
		}
		switch *d.CheckMode {
		case CheckModeAuto:
			if d.CheckerScript == nil || *d.CheckerScript == "" {
				return apperr.Invalid("checker_script обязателен при check_mode=auto")
			}
			if d.DiagnosticScript != nil {
				return apperr.Invalid("diagnostic_script не применим при check_mode=auto — checker_script уже даёт вывод")
			}
		case CheckModeManual:
			if d.CheckerScript != nil {
				return apperr.Invalid("checker_script не применим при check_mode=manual")
			}
			// Ручную проверку разбирает преподаватель потока (очередь группы).
			// У миссии вне курса нет ни потока, ни преподавателя — сдача
			// повисла бы в очереди, которую никто не видит.
			if courseID == nil {
				return apperr.Invalid("ручная проверка доступна только задачам курса: у миссии вне курса нет преподавателя")
			}
		}
	default:
		return apperr.Invalid("неизвестный тип задачи")
	}
	return nil
}

func (t *Task) ID() int64                 { return t.id }
func (t *Task) CourseID() *int64          { return t.courseID }
func (t *Task) Type() Type                { return t.taskType }
func (t *Task) LessonID() *int64          { return t.lessonID }
func (t *Task) Slug() Slug                { return t.slug }
func (t *Task) Title() string             { return t.title }
func (t *Task) Description() string       { return t.description }
func (t *Task) Difficulty() Difficulty    { return t.difficulty }
func (t *Task) LanguageID() *int          { return t.languageID }
func (t *Task) CPUTimeLimit() *float64    { return t.cpuTimeLimit }
func (t *Task) CheckMode() *CheckMode     { return t.checkMode }
func (t *Task) CheckerScript() *string    { return t.checkerScript }
func (t *Task) DiagnosticScript() *string { return t.diagnosticScript }
func (t *Task) SandboxTTLMinutes() *int   { return t.sandboxTTLMinutes }
func (t *Task) KyuTier() *int             { return t.kyuTier }
func (t *Task) DanTier() *int             { return t.danTier }
func (t *Task) CreatedAt() time.Time      { return t.createdAt }
func (t *Task) UpdatedAt() time.Time      { return t.updatedAt }

// Created — публикуется после успешного создания задачи. CourseID — nil
// для миссии додзё вне курса.
type Created struct {
	TaskID   int64
	CourseID *int64
	Slug     string
}

func (Created) Name() string { return "tasks.Created" }
