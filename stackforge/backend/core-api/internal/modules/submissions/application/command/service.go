// Package command — операции submissions, которые мутируют состояние:
// SubmitCode/TriggerCheck/SubmitManual/Grade, и их общий хвост finish.
package command

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/orchestratorclient"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// judgeAccepted — код статуса "Accepted" (id статусов — как у Judge0). При
// заданном expected_output orchestrator сам сравнивает stdout и вернёт 4
// (Wrong Answer) при несовпадении — свою логику сравнения строк можно не писать.
const judgeAccepted = 3

// Service — самый "верхний" домен: зависит от узких портов на
// tasks/enrollment/sandboxsessions, а также от orchestratorclient —
// единственного моста к orchestrator.
type Service struct {
	repo            submissionsport.Repository
	tx              db.Transactor
	publisher       submissionsport.EventPublisher
	tasks           submissionsport.TaskReader
	enrollments     submissionsport.EnrollmentProgressRecomputer
	sandboxSessions submissionsport.SandboxSessionReader
	sandboxEnder    submissionsport.SandboxSessionEnder
	orchestrator    *orchestratorclient.Client
	activeDuels     submissionsport.ActiveDuelFinder
}

func NewService(
	repo submissionsport.Repository, tx db.Transactor, publisher submissionsport.EventPublisher,
	tasksReader submissionsport.TaskReader, enrollmentRecomputer submissionsport.EnrollmentProgressRecomputer,
	sandboxSessions submissionsport.SandboxSessionReader, sandboxEnder submissionsport.SandboxSessionEnder,
	orchestrator *orchestratorclient.Client, activeDuels submissionsport.ActiveDuelFinder,
) *Service {
	return &Service{
		repo: repo, tx: tx, publisher: publisher,
		tasks: tasksReader, enrollments: enrollmentRecomputer,
		sandboxSessions: sandboxSessions, sandboxEnder: sandboxEnder, orchestrator: orchestrator,
		activeDuels: activeDuels,
	}
}

// attachActiveDuel — помечает только что созданный сабмит активной дуэлью
// участника по этой задаче, если такая есть прямо сейчас (см. package doc,
// ActiveDuelFinder). Общий хвост для SubmitCode/TriggerCheck/SubmitManual —
// вызывается до finish(), чтобы duel_id попал уже в INSERT, а не отдельным
// UPDATE. Ошибку поиска не считаем фатальной для сдачи решения: если duels
// на секунду недоступны, сабмит всё равно должен пройти, просто без
// привязки к дуэли — гонка не единственный сценарий сдачи этой задачи.
func (s *Service) attachActiveDuel(ctx context.Context, sub *submissionsdomain.Submission, userID, taskID int64) {
	duelID, err := s.activeDuels.FindActiveDuelID(ctx, userID, taskID)
	if err != nil {
		log.Printf("поиск активной дуэли (user=%d, task=%d): %v", userID, taskID, err)
		return
	}
	if duelID != nil {
		sub.AttachToDuel(*duelID)
	}
}

// SubmitCode — путь для задач code_judge: код прогоняется через orchestrator по
// каждому тест-кейсу (включая скрытые — они читаются напрямую из tasks, а
// не через студенческую фильтрацию из HTTP-слоя). dryRun — прогон без
// зачёта (см. Волна 2, Блок 4, "Запустить тесты"): результаты те же самые,
// но не идут в статистику/прогресс/очки (см. finish). languageID — язык
// решения (nil — язык задачи), см. submissionsdomain.ResolveLanguage.
func (s *Service) SubmitCode(ctx context.Context, userID, taskID int64, code string, languageID *int, dryRun bool) (*submissionsdomain.Submission, error) {
	t, testCases, err := s.codeJudgeTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	lang, err := submissionsdomain.ResolveLanguage(*t.LanguageID, languageID)
	if err != nil {
		return nil, err
	}

	sub := submissionsdomain.NewSubmission(taskID, userID, &code, dryRun)
	sub.SetLanguage(lang)
	if !dryRun {
		s.attachActiveDuel(ctx, sub, userID, taskID)
	}

	status, output, results, err := s.runCodeJudge(ctx, t, testCases, code, lang)
	if err != nil {
		return nil, err
	}
	sub.Complete(status, output)

	return s.finish(ctx, sub, t.CourseID, results)
}

func (s *Service) codeJudgeTask(ctx context.Context, taskID int64) (*submissionsport.Task, []*submissionsport.TestCase, error) {
	t, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, nil, err
	}
	if t.LanguageID == nil {
		return nil, nil, apperr.Invalid("задача не принимает код (не code_judge)")
	}
	testCases, err := s.tasks.ListTestCases(ctx, taskID)
	if err != nil {
		return nil, nil, err
	}
	if len(testCases) == 0 {
		return nil, nil, apperr.Invalid("у задачи ещё нет тест-кейсов")
	}
	return t, testCases, nil
}

// runCodeJudge — сам прогон через orchestrator по всем тест-кейсам, вынесен из
// SubmitCode отдельно, чтобы им же пользовался SubmitControlRun (см. Волна
// 2, Блок 4) — один код прогона, не два расходящихся.
func (s *Service) runCodeJudge(ctx context.Context, t *submissionsport.Task, testCases []*submissionsport.TestCase, code string, languageID int) (submissionsdomain.Status, string, []submissionsdomain.TestResult, error) {
	// Прогоняем все тест-кейсы, не останавливаясь на первой ошибке — иначе
	// студент видит только "не прошло" без единой зацепки, что чинить.
	// Скрытые кейсы — в счётчике и в результатах (по id, без деталей входа/
	// выхода — незачем выдавать их содержимое через текст ошибки; детектор
	// StuckOn всё равно должен их видеть, чтобы застревание на скрытом
	// тесте тоже подсвечивалось учителю).
	passedCount := 0
	hiddenFailed := 0
	var failedVisible []string
	results := make([]submissionsdomain.TestResult, 0, len(testCases))
	for i, tc := range testCases {
		result, err := s.orchestrator.JudgeSubmit(ctx, orchestratorclient.JudgeSubmitRequest{
			SourceCode:     code,
			LanguageID:     languageID,
			Stdin:          tc.Input,
			ExpectedOutput: tc.ExpectedOutput,
			CPUTimeLimit:   t.CPUTimeLimit,
		})
		if err != nil {
			return "", "", nil, fmt.Errorf("проверка кода: %w", err)
		}

		name := tc.Name
		if name == "" {
			name = fmt.Sprintf("тест %d", i+1)
		}
		tcID := tc.ID
		res := submissionsdomain.TestResult{TestCaseID: &tcID, Name: name, Passed: result.Status.ID == judgeAccepted}

		if result.Status.ID == judgeAccepted {
			passedCount++
			results = append(results, res)
			continue
		}
		if tc.Hidden {
			hiddenFailed++
			results = append(results, res)
			continue
		}
		got := ""
		if result.Stdout != nil {
			got = *result.Stdout
		}
		detail := fmt.Sprintf("вход %q: ожидалось %q, получено %q (%s)", tc.Input, tc.ExpectedOutput, got, result.Status.Description)
		failedVisible = append(failedVisible, detail)
		res.Output = &detail
		results = append(results, res)
	}

	status := submissionsdomain.StatusFailed
	if passedCount == len(testCases) {
		status = submissionsdomain.StatusPassed
	}
	return status, formatCodeJudgeOutput(passedCount, len(testCases), failedVisible, hiddenFailed), results, nil
}

// TriggerCheck — путь для задач ssh_sandbox с check_mode=auto: чекер-скрипт
// задачи выполняется в песочнице студента через stdin (не пишется на диск —
// студент не должен видеть/менять его логику). sandbox_id берётся из
// sandboxsessions по (userID, taskID), а не от клиента — иначе студент мог
// бы подсунуть чужой sandbox_id и погонять чекер не в своей песочнице.
// dryRun — см. SubmitCode.
func (s *Service) TriggerCheck(ctx context.Context, userID, taskID int64, dryRun bool) (*submissionsdomain.Submission, error) {
	t, err := s.autoCheckTask(ctx, taskID)
	if err != nil {
		return nil, err
	}

	sub := submissionsdomain.NewSubmission(taskID, userID, nil, dryRun)
	if !dryRun {
		s.attachActiveDuel(ctx, sub, userID, taskID)
	}

	status, output, results, err := s.runChecker(ctx, userID, taskID, *t.CheckerScript)
	if err != nil {
		return nil, err
	}
	sub.Complete(status, output)

	return s.finish(ctx, sub, t.CourseID, results)
}

func (s *Service) autoCheckTask(ctx context.Context, taskID int64) (*submissionsport.Task, error) {
	t, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if t.CheckMode == nil || *t.CheckMode != submissionsport.CheckModeAuto {
		return nil, apperr.Invalid("задача не поддерживает автопроверку")
	}
	return t, nil
}

// runChecker — сам прогон чекер-скрипта в песочнице пользователя, вынесен
// из TriggerCheck отдельно, чтобы им же пользовался SubmitControlRun (см.
// Волна 2, Блок 4).
func (s *Service) runChecker(ctx context.Context, userID, taskID int64, script string) (submissionsdomain.Status, string, []submissionsdomain.TestResult, error) {
	sandboxID, err := s.sandboxSessions.ActiveSandboxID(ctx, userID, taskID)
	if err != nil {
		return "", "", nil, err
	}
	result, err := s.orchestrator.SandboxExec(ctx, sandboxID, orchestratorclient.SandboxExecRequest{
		Cmd:   []string{"bash", "-s"},
		Stdin: script,
	})
	if err != nil {
		return "", "", nil, fmt.Errorf("выполнение чекера: %w", err)
	}
	status := submissionsdomain.StatusFailed
	if result.ExitCode == 0 {
		status = submissionsdomain.StatusPassed
	}
	return status, result.Output, parseCheckerResults(result.Output, result.ExitCode == 0), nil
}

// manualRepeatWindow — повтор ручной отправки в этом окне возвращает уже
// созданный сабмит (см. SubmitManual); позже — новая попытка.
const manualRepeatWindow = time.Minute

// SubmitManual — студент отмечает задачу с check_mode=manual как
// выполненную; сабмит ждёт оценки teacher/admin (Grade), прогресс энролла
// не меняется до тех пор. Если у задачи задан diagnostic_script и песочница
// студента ещё жива — прикладываем его вывод как артефакт для
// проверяющего; если песочницы уже нет или выполнение упало — не блокируем
// отправку из-за этого, просто отправляем без диагностики.
func (s *Service) SubmitManual(ctx context.Context, userID, taskID int64) (*submissionsdomain.Submission, error) {
	t, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if t.CheckMode == nil || *t.CheckMode != submissionsport.CheckModeManual {
		return nil, apperr.Invalid("задача не требует ручной проверки")
	}

	// dryRun=false всегда — ручная проверка не даёт мгновенного вердикта
	// (см. Волна 2, Блок 4), "пробный запуск" здесь не имеет смысла: сабмит
	// в любом случае просто ждёт человека.
	sub := submissionsdomain.NewSubmission(taskID, userID, nil, false)
	sub.MarkManualReview()
	s.attachActiveDuel(ctx, sub, userID, taskID)

	if t.DiagnosticScript != nil {
		if sandboxID, err := s.sandboxSessions.ActiveSandboxID(ctx, userID, taskID); err == nil {
			if result, err := s.orchestrator.SandboxExec(ctx, sandboxID, orchestratorclient.SandboxExecRequest{
				Cmd:   []string{"bash", "-s"},
				Stdin: *t.DiagnosticScript,
			}); err == nil {
				sub.RecordDiagnostic(result.Output)
			}
		}
	}

	var existing *submissionsdomain.Submission
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		var err error
		existing, err = s.repo.FindRecentManualReview(ctx, q, userID, taskID, time.Now().Add(-manualRepeatWindow))
		if err != nil || existing != nil {
			return err
		}
		return s.repo.Save(ctx, q, sub)
	}); err != nil {
		return nil, err
	}
	if existing != nil {
		// Повтор отправки (двойной клик) — та же отправка, без второй
		// строки в очереди проверки учителя.
		return existing, nil
	}

	// Работа зафиксирована (артефакт диагностики, если был, уже в output) —
	// живая песочница дальше не нужна физически, а держать её до истечения
	// TTL/reap — тратить ресурсы впустую и оставлять studenту соблазн
	// продолжить менять что-то в уже "сданной" среде. Ошибку не
	// пробрасываем: сабмит уже сохранён, отсутствие/поломка песочницы —
	// не повод проваливать отправку на проверку (reaper всё равно подчистит).
	if err := s.sandboxEnder.End(ctx, userID, taskID); err != nil {
		log.Printf("завершение песочницы после ручной отправки (task=%d, user=%d): %v", taskID, userID, err)
	}

	return sub, nil
}

// SubmitControlRun — контрольный прогон чекера задачи (см. Волна 2, Блок 4,
// submissionsdomain.ControlRunKind): staff-only, роль проверяется в
// HTTP-слое (та же граница, что и у остальных staff-действий). Всегда
// dry-run — задача становится проверенной (tasksdomain, Verify) по итогам
// трёх таких прогонов, но ни один из них сам не должен засчитаться как
// обычная сдача. code — только для code_judge (обязателен); для
// ssh_sandbox чекер гоняется в уже поднятой песочнице caller'а (userID),
// той же, что и у обычного TriggerCheck.
func (s *Service) SubmitControlRun(ctx context.Context, userID, taskID int64, code *string, kind submissionsdomain.ControlRunKind) (*submissionsdomain.Submission, error) {
	t, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}

	var status submissionsdomain.Status
	var output string
	var results []submissionsdomain.TestResult

	if t.LanguageID != nil {
		if code == nil {
			return nil, apperr.Invalid("для контрольного прогона code_judge нужен код")
		}
		testCases, err := s.tasks.ListTestCases(ctx, taskID)
		if err != nil {
			return nil, err
		}
		if len(testCases) == 0 {
			return nil, apperr.Invalid("у задачи ещё нет тест-кейсов")
		}
		status, output, results, err = s.runCodeJudge(ctx, t, testCases, *code, *t.LanguageID)
		if err != nil {
			return nil, err
		}
	} else {
		if t.CheckMode == nil || *t.CheckMode != submissionsport.CheckModeAuto {
			return nil, apperr.Invalid("контрольный прогон возможен только для задач с автопроверкой")
		}
		status, output, results, err = s.runChecker(ctx, userID, taskID, *t.CheckerScript)
		if err != nil {
			return nil, err
		}
	}

	sub := submissionsdomain.NewSubmission(taskID, userID, code, true)
	if t.LanguageID != nil {
		sub.SetLanguage(*t.LanguageID)
	}
	if err := sub.MarkControlRun(kind); err != nil {
		return nil, err
	}
	sub.Complete(status, output)

	return s.finish(ctx, sub, t.CourseID, results)
}

// Grade — teacher/admin оценивает сабмит со статусом manual_review.
func (s *Service) Grade(ctx context.Context, graderID, submissionID int64, passed bool, comment *string) (*submissionsdomain.Submission, error) {
	sub, err := s.repo.FindByID(ctx, submissionID)
	if err != nil {
		return nil, err
	}
	if sub == nil {
		return nil, apperr.NotFound("сабмит не найден")
	}
	if err := sub.Grade(graderID, passed, comment); err != nil {
		return nil, err
	}

	t, err := s.tasks.Get(ctx, sub.TaskID())
	if err != nil {
		return nil, err
	}
	// Оценивает человек — своих результатов по тестам у Grade нет (см.
	// Complete в SubmitCode/TriggerCheck выше, там они уже сохранены при
	// первой отправке).
	return s.finish(ctx, sub, t.CourseID, nil)
}

// checkLineRe — протокол чекера ssh_sandbox: "CHECK <имя> <PASS|FAIL>
// [сообщение]" построчно в stdout. Имя — без пробелов внутри самого
// маркера, дальше до PASS/FAIL — как договорились, именно так его видит
// студент и учитель. Старые чекеры без CHECK-строк не ломаются (см.
// parseCheckerResults) — формат обязателен только для новых/переписанных
// задач.
// Разделители — только пробел и таб ([ \t]), не \s: \s захватывает перевод
// строки, и строка "CHECK a PASS" без сообщения съедала следующую CHECK-строку.
var checkLineRe = regexp.MustCompile(`(?m)^CHECK[ \t]+(.+?)[ \t]+(PASS|FAIL)(?:[ \t]+(.*))?[ \t]*\r?$`)

// parseCheckerResults разбирает CHECK-строки из вывода чекера. Если ни
// одной не найдено (старый формат) — синтезирует один результат по exit
// code, чтобы детектор StuckOn и список тестов в уроке не оставались
// пустыми для ещё не переписанных задач.
func parseCheckerResults(output string, passed bool) []submissionsdomain.TestResult {
	matches := checkLineRe.FindAllStringSubmatch(output, -1)
	if len(matches) == 0 {
		return []submissionsdomain.TestResult{{Name: "проверка", Passed: passed}}
	}
	results := make([]submissionsdomain.TestResult, 0, len(matches))
	for _, m := range matches {
		res := submissionsdomain.TestResult{Name: m[1], Passed: m[2] == "PASS"}
		if m[3] != "" {
			msg := m[3]
			res.Output = &msg
		}
		results = append(results, res)
	}
	return results
}

// finish публикует событие, сохраняет результаты по тестам (если есть — см.
// parseCheckerResults/SubmitCode) и — если сабмит зачтён — пересчитывает
// прогресс энролла через enrollment (прямой вызов, не событие: это
// обязательный эффект домена submissions, а не опциональный побочный).
// courseID — nil для миссии додзё вне курса: у неё нет энролла и прогресса
// курса, пересчитывать нечего (очки додзё считает DojoPoints — ему тип
// задачи и курс не важны).
func (s *Service) finish(ctx context.Context, sub *submissionsdomain.Submission, courseID *int64, testResults []submissionsdomain.TestResult) (*submissionsdomain.Submission, error) {
	passed := sub.Status() == submissionsdomain.StatusPassed

	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.Save(ctx, q, sub); err != nil {
			return err
		}
		if err := s.repo.SaveTestResults(ctx, q, sub.ID(), testResults); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, submissionsdomain.Graded{
			SubmissionID: sub.ID(), TaskID: sub.TaskID(), CourseID: courseID, UserID: sub.UserID(), Passed: passed,
			Comment: sub.GradeComment(), DryRun: sub.DryRun(), Manual: sub.GradedBy() != nil,
		})
	}); err != nil {
		return nil, err
	}

	// dry-run (включая контрольные прогоны) не считается ни в прогресс
	// энролла, ни в статистику/очки — те читаются напрямую из
	// core.submissions по WHERE-условию (см. adapters/out/postgres), этот
	// early return нужен только для энролла, который иначе вызвался бы
	// с числами, посчитанными БЕЗ учёта фильтра — сам подсчёт ниже уже
	// исключает dry-run, но вызывать его ради пробного прогона незачем.
	if !passed || courseID == nil || sub.DryRun() {
		return sub, nil
	}

	taskIDs, err := s.tasks.ListTaskIDsByCourse(ctx, *courseID)
	if err != nil {
		return nil, fmt.Errorf("пересчёт прогресса: %w", err)
	}

	passedCount, err := s.repo.CountDistinctPassedTasks(ctx, sub.UserID(), taskIDs)
	if err != nil {
		return nil, fmt.Errorf("пересчёт прогресса: %w", err)
	}

	if err := s.enrollments.RecomputeProgress(ctx, sub.UserID(), *courseID, passedCount, len(taskIDs)); err != nil {
		// Ни один путь сдачи (SubmitCode/TriggerCheck/SubmitManual) не требует
		// энролла — студент вполне может пройти курсовую задачу, не будучи
		// формально записан на курс. Сам сабмит к этому моменту уже сохранён
		// зачтённым; отсутствие энролла означает только "прогресс курса
		// обновлять нечего", а не повод откатывать уже состоявшийся зачёт
		// ошибкой на весь запрос.
		if apperr.IsNotFound(err) {
			return sub, nil
		}
		return nil, fmt.Errorf("пересчёт прогресса: %w", err)
	}
	return sub, nil
}

// formatCodeJudgeOutput собирает человекочитаемый отчёт по всем
// тест-кейсам. Детали даются только по открытым провалившимся кейсам —
// содержимое скрытых наружу не идёт, только их количество в счётчике.
func formatCodeJudgeOutput(passedCount, total int, failedVisible []string, hiddenFailed int) string {
	if passedCount == total {
		return fmt.Sprintf("пройдено %d из %d тест-кейсов", passedCount, total)
	}

	lines := []string{fmt.Sprintf("пройдено %d из %d тест-кейсов", passedCount, total)}
	lines = append(lines, failedVisible...)
	if hiddenFailed > 0 {
		lines = append(lines, fmt.Sprintf("не пройдено скрытых тест-кейсов: %d", hiddenFailed))
	}
	return strings.Join(lines, "\n")
}
