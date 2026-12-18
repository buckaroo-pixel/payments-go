// Package domain — агрегат Submission: попытка студента решить Task.
// Питает прогресс энролла и лидерборд — но не пишет в них напрямую, а зовёт
// enrollment после того, как сама себя сохранила (см. application/command).
package domain

import (
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Status string

const (
	StatusPending      Status = "pending"
	StatusPassed       Status = "passed"
	StatusFailed       Status = "failed"
	StatusManualReview Status = "manual_review"
)

// ControlRunKind — контрольный прогон чекера задачи админом/учителем (см.
// Волна 2, Блок 4): reference — эталонное решение должно пройти, empty —
// пустая попытка должна упасть, bypass — заведомо обходное решение тоже
// должно упасть. Задача считается проверенной (см. tasksdomain, Verify),
// когда сошлись все три — до тех пор студентам не отдаётся.
type ControlRunKind string

const (
	ControlRunReference ControlRunKind = "reference"
	ControlRunEmpty     ControlRunKind = "empty"
	ControlRunBypass    ControlRunKind = "bypass"
)

func (k ControlRunKind) Valid() bool {
	return k == ControlRunReference || k == ControlRunEmpty || k == ControlRunBypass
}

// Submission — агрегат. Поля приватные, менять — только через методы.
type Submission struct {
	id           int64
	taskID       int64
	userID       int64
	status       Status
	code         *string
	output       *string
	gradedBy     *int64
	gradeComment *string
	// duelID — привязка к дуэли, см. AttachToDuel. Проставляется один раз,
	// на создании, до первого Save — неизменна после, отдельного метода
	// изменения нет намеренно.
	duelID *int64
	// dryRun — прогон без зачёта (см. Волна 2, Блок 4): результаты
	// возвращаются как обычно, но сабмит не считается ни в статистику
	// задачи, ни в прогресс энролла, ни в очки додзё — фильтруется на
	// уровне SQL-запросов, читающих "passed" (см. adapters/out/postgres).
	// Проставляется один раз, на создании, неизменно после.
	dryRun bool
	// controlRunKind — задан только у staff-прогонов, которыми проверяется
	// сам чекер (см. ControlRunKind); nil у обычных сдач студента, в т.ч.
	// обычных dry-run "Запустить тесты".
	controlRunKind *ControlRunKind
	// languageID — язык решения (Judge0 language_id), см. language.go; nil
	// у сабмитов без кода и у сабмитов до появления выбора языка — тогда
	// это язык задачи.
	languageID *int

	createdAt time.Time
	updatedAt time.Time
}

func NewSubmission(taskID, userID int64, code *string, dryRun bool) *Submission {
	return &Submission{taskID: taskID, userID: userID, status: StatusPending, code: code, dryRun: dryRun}
}

// AttachToDuel помечает сабмит как попытку внутри конкретной активной
// дуэли — вызывается application-слоем сразу после NewSubmission, до
// первого Save (см. package doc submissions/application/command: "каждая
// сдача по задаче во время гонки", не только выигрышная).
func (s *Submission) AttachToDuel(duelID int64) {
	s.duelID = &duelID
}

func (s *Submission) DuelID() *int64 { return s.duelID }

// MarkControlRun — помечает dry-run сабмит как контрольный прогон
// конкретного вида (см. ControlRunKind). Только dry-run: обычная сдача
// студента не может стать контрольным прогоном чекера задним числом.
func (s *Submission) MarkControlRun(kind ControlRunKind) error {
	if !s.dryRun {
		return apperr.Invalid("контрольным прогоном может быть только пробный запуск (dry_run)")
	}
	if !kind.Valid() {
		return apperr.Invalid("kind должен быть reference, empty или bypass")
	}
	s.controlRunKind = &kind
	return nil
}

// SetLanguage — язык решения; вызывается application-слоем сразу после
// NewSubmission, до первого Save, уже проверенным ResolveLanguage.
func (s *Submission) SetLanguage(languageID int) { s.languageID = &languageID }

func (s *Submission) LanguageID() *int { return s.languageID }

func (s *Submission) DryRun() bool                    { return s.dryRun }
func (s *Submission) ControlRunKind() *ControlRunKind { return s.controlRunKind }

// Hydrate реконструирует Submission из уже персистентного состояния
// (SELECT-путь адаптера).
func Hydrate(id, taskID, userID int64, status Status, code, output *string, gradedBy *int64, gradeComment *string, duelID *int64, dryRun bool, controlRunKind *ControlRunKind, languageID *int, createdAt, updatedAt time.Time) *Submission {
	return &Submission{
		id: id, taskID: taskID, userID: userID, status: status,
		code: code, output: output, gradedBy: gradedBy, gradeComment: gradeComment, duelID: duelID,
		dryRun: dryRun, controlRunKind: controlRunKind, languageID: languageID,
		createdAt: createdAt, updatedAt: updatedAt,
	}
}

// MarkPersisted — заносит id/таймстемпы, сгенерированные БД при
// INSERT/UPDATE ... RETURNING.
func (s *Submission) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	s.id = id
	s.createdAt = createdAt
	s.updatedAt = updatedAt
}

// Complete переводит сабмит в финальное авто-состояние (passed/failed) —
// используется и для code_judge, и для ssh_sandbox check_mode=auto.
func (s *Submission) Complete(status Status, output string) {
	s.status = status
	s.output = &output
}

// MarkManualReview переводит только что созданный сабмит в ожидание ручной
// проверки (ssh_sandbox check_mode=manual) — в отличие от Complete, без
// финального исхода: пока никто не оценил.
func (s *Submission) MarkManualReview() {
	s.status = StatusManualReview
}

// RecordDiagnostic прикладывает вывод diagnostic_script к сабмиту, ждущему
// ручной проверки — в отличие от Complete, не меняет статус: диагностика
// только даёт проверяющему артефакт вместо голого "студент нажал готово",
// само решение passed/failed остаётся за человеком (Grade).
func (s *Submission) RecordDiagnostic(output string) error {
	if s.status != StatusManualReview {
		return apperr.Invalid("диагностику можно приложить только к сабмиту со статусом manual_review")
	}
	s.output = &output
	return nil
}

// Grade — единственный способ оценить сабмит вручную (ssh_sandbox
// check_mode=manual). Оценивать можно только то, что реально ждёт ручной
// проверки, а не что угодно. Комментарий обязателен при отклонении — иначе
// студент получает голый отказ без причины (см. Graded, уходит студенту
// уведомлением); при зачёте необязателен.
func (s *Submission) Grade(graderID int64, passed bool, comment *string) error {
	if s.status != StatusManualReview {
		return apperr.Invalid("оценивать вручную можно только сабмиты со статусом manual_review")
	}
	if !passed && (comment == nil || *comment == "") {
		return apperr.Invalid("при отклонении обязателен комментарий — иначе студент не поймёт, что чинить")
	}
	if passed {
		s.status = StatusPassed
	} else {
		s.status = StatusFailed
	}
	s.gradedBy = &graderID
	s.gradeComment = comment
	return nil
}

func (s *Submission) ID() int64             { return s.id }
func (s *Submission) TaskID() int64         { return s.taskID }
func (s *Submission) UserID() int64         { return s.userID }
func (s *Submission) Status() Status        { return s.status }
func (s *Submission) Code() *string         { return s.code }
func (s *Submission) Output() *string       { return s.output }
func (s *Submission) GradedBy() *int64      { return s.gradedBy }
func (s *Submission) GradeComment() *string { return s.gradeComment }
func (s *Submission) CreatedAt() time.Time  { return s.createdAt }
func (s *Submission) UpdatedAt() time.Time  { return s.updatedAt }

// TestResult — результат одного теста/проверки чекера внутри сабмита.
// Не агрегат — обычное значение, сохраняется вместе с Submission, но не
// через её методы: сама Submission не хранит список тестов, чтобы не
// раздувать агрегат тем, что ему не нужно для собственных инвариантов.
//
// TestCaseID — стабильный якорь для детектора StuckOn у code_judge (тест-
// кейс — строка в БД, её id не меняется, даже если имя переименуют); nil у
// ssh_sandbox, там нет строки test_case вообще — якорь для повтора там имя,
// поэтому у чекера формат обязывает называть свои проверки (см.
// application/command, TriggerCheck).
type TestResult struct {
	TestCaseID *int64
	Name       string
	Passed     bool
	DurationMS *int
	Output     *string
}

// StuckStreak — сколько подряд провалов одного и того же теста считается
// "студент застрял" для очереди учителя (см. application/query, StuckOn).
// Константа, а не параметр запроса — крутить по живым данным, не по вызову.
const StuckStreak = 3

// StuckTest — тест/проверка, проваленная в последних StuckStreak сабмитах
// подряд без единого success между ними.
type StuckTest struct {
	Name     string
	Attempts int
}

// Graded — публикуется при любом финальном исходе сабмита (авто или
// ручном). Обновление прогресса энролла делается прямым вызовом enrollment
// (не через это событие) — это обязательный эффект домена, а не
// опциональный побочный. Событие — для будущих подписчиков (например,
// уведомлений). CourseID — nil, если сабмит по миссии додзё вне курса.
// Comment — только у ручной оценки (Grade), у авто-исхода всегда nil;
// notifications вкладывает его в текст уведомления студенту при отклонении.
// DryRun — подписчики (duels, notifications) обязаны игнорировать
// dry-run-исход: иначе пробный "Запустить тесты" мог бы выиграть дуэль или
// прислать студенту "ты прошёл!" без реального зачёта (см. Волна 2, Блок 4).
// Manual — исход поставил преподаватель (Grade): уведомление студенту идёт
// только о нём, результат автопроверки студент и так видит на экране задачи.
type Graded struct {
	SubmissionID int64
	TaskID       int64
	CourseID     *int64
	UserID       int64
	Passed       bool
	Comment      *string
	DryRun       bool
	Manual       bool
}

func (Graded) Name() string { return "submissions.Graded" }
