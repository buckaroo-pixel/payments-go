package domain

import (
	"testing"
	"time"
)

func TestNewSlugRequiresNonEmpty(t *testing.T) {
	if _, err := NewSlug(""); err == nil {
		t.Error("NewSlug(\"\") должен вернуть ошибку")
	}
	slug, err := NewSlug("two-sum")
	if err != nil {
		t.Fatalf("NewSlug() вернул ошибку: %v", err)
	}
	if slug.String() != "two-sum" {
		t.Errorf("String() = %q, ожидали two-sum", slug.String())
	}
}

func TestCheckModeValid(t *testing.T) {
	cases := map[CheckMode]bool{
		CheckModeAuto:   true,
		CheckModeManual: true,
		CheckMode(""):   false,
		CheckMode("x"):  false,
	}
	for mode, want := range cases {
		if got := mode.Valid(); got != want {
			t.Errorf("CheckMode(%q).Valid() = %v, ожидали %v", mode, got, want)
		}
	}
}

func TestDifficultyValidAndPoints(t *testing.T) {
	cases := []struct {
		d      Difficulty
		valid  bool
		points int
	}{
		{DifficultyEasy, true, 2},
		{DifficultyMedium, true, 5},
		{DifficultyHard, true, 10},
		{DifficultyExpert, true, 20},
		{Difficulty("legendary"), false, 0},
		{Difficulty(""), false, 0},
	}
	for _, tc := range cases {
		if got := tc.d.Valid(); got != tc.valid {
			t.Errorf("Difficulty(%q).Valid() = %v, ожидали %v", tc.d, got, tc.valid)
		}
		if got := tc.d.Points(); got != tc.points {
			t.Errorf("Difficulty(%q).Points() = %d, ожидали %d", tc.d, got, tc.points)
		}
	}
	// Очки растут вдвое от ступени к ступени не случайно (см. комментарий у
	// Points) — фиксируем это как явный инвариант, а не только конкретные
	// цифры: лёгкая задача не должна стоить дороже сложной ни при каком
	// будущем изменении баланса очков.
	if !(DifficultyEasy.Points() < DifficultyMedium.Points() &&
		DifficultyMedium.Points() < DifficultyHard.Points() &&
		DifficultyHard.Points() < DifficultyExpert.Points()) {
		t.Error("очки сложности должны строго возрастать easy < medium < hard < expert")
	}
}

func validCodeJudgeDraft() Draft {
	langID := 71
	return Draft{Slug: "two-sum", Title: "Two Sum", Difficulty: DifficultyEasy, LanguageID: &langID}
}

func validSSHSandboxAutoDraft() Draft {
	mode := CheckModeAuto
	script := "#!/bin/bash\ndiff <(curl -s localhost) expected.txt"
	return Draft{Slug: "fix-nginx", Title: "Почини nginx", Difficulty: DifficultyMedium, CheckMode: &mode, CheckerScript: &script}
}

func TestNewTaskCodeJudgeHappyPath(t *testing.T) {
	task, err := NewTask(TypeCodeJudge, nil, validCodeJudgeDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	if task.Type() != TypeCodeJudge || *task.LanguageID() != 71 {
		t.Errorf("task = %+v, поля не соответствуют Draft", task)
	}
}

func TestNewTaskCodeJudgeRequiresLanguageID(t *testing.T) {
	d := validCodeJudgeDraft()
	d.LanguageID = nil
	if _, err := NewTask(TypeCodeJudge, nil, d); err == nil {
		t.Error("code_judge без language_id должен быть невалиден")
	}
}

func TestNewTaskCodeJudgeRejectsSSHFields(t *testing.T) {
	mode := CheckModeAuto
	d := validCodeJudgeDraft()
	d.CheckMode = &mode
	if _, err := NewTask(TypeCodeJudge, nil, d); err == nil {
		t.Error("code_judge с check_mode должен быть невалиден — поле не применимо к этому типу")
	}
}

func TestNewTaskCodeJudgeRejectsNonPositiveCPULimit(t *testing.T) {
	zero := 0.0
	d := validCodeJudgeDraft()
	d.CPUTimeLimit = &zero
	if _, err := NewTask(TypeCodeJudge, nil, d); err == nil {
		t.Error("cpu_time_limit <= 0 должен быть невалиден")
	}
}

func TestNewTaskSSHSandboxAutoHappyPath(t *testing.T) {
	task, err := NewTask(TypeSSHSandbox, testCourseID(), validSSHSandboxAutoDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	if *task.CheckMode() != CheckModeAuto || task.CheckerScript() == nil {
		t.Errorf("task = %+v, ожидали check_mode=auto с checker_script", task)
	}
}

func TestNewTaskSSHSandboxAutoRequiresCheckerScript(t *testing.T) {
	d := validSSHSandboxAutoDraft()
	d.CheckerScript = nil
	if _, err := NewTask(TypeSSHSandbox, testCourseID(), d); err == nil {
		t.Error("check_mode=auto без checker_script должен быть невалиден")
	}

	empty := ""
	d2 := validSSHSandboxAutoDraft()
	d2.CheckerScript = &empty
	if _, err := NewTask(TypeSSHSandbox, testCourseID(), d2); err == nil {
		t.Error("check_mode=auto с пустым checker_script должен быть невалиден")
	}
}

func TestNewTaskSSHSandboxAutoRejectsDiagnosticScript(t *testing.T) {
	d := validSSHSandboxAutoDraft()
	diag := "echo diagnostics"
	d.DiagnosticScript = &diag
	if _, err := NewTask(TypeSSHSandbox, testCourseID(), d); err == nil {
		t.Error("diagnostic_script при check_mode=auto должен быть невалиден — checker_script уже даёт вывод")
	}
}

func TestNewTaskSSHSandboxManualHappyPath(t *testing.T) {
	mode := CheckModeManual
	d := Draft{Slug: "fix-nginx", Title: "Почини nginx", Difficulty: DifficultyMedium, CheckMode: &mode}
	task, err := NewTask(TypeSSHSandbox, testCourseID(), d)
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	if *task.CheckMode() != CheckModeManual {
		t.Errorf("CheckMode() = %v, ожидали manual", *task.CheckMode())
	}
}

func TestNewTaskSSHSandboxManualRejectsCheckerScript(t *testing.T) {
	mode := CheckModeManual
	script := "echo not allowed"
	d := Draft{Slug: "fix-nginx", Title: "Почини nginx", Difficulty: DifficultyMedium, CheckMode: &mode, CheckerScript: &script}
	if _, err := NewTask(TypeSSHSandbox, testCourseID(), d); err == nil {
		t.Error("checker_script при check_mode=manual должен быть невалиден")
	}
}

func TestNewTaskSSHSandboxRequiresCheckMode(t *testing.T) {
	d := Draft{Slug: "fix-nginx", Title: "Почини nginx", Difficulty: DifficultyMedium}
	if _, err := NewTask(TypeSSHSandbox, testCourseID(), d); err == nil {
		t.Error("ssh_sandbox без check_mode должен быть невалиден")
	}
}

func TestNewTaskSSHSandboxRejectsCodeJudgeFields(t *testing.T) {
	langID := 71
	d := validSSHSandboxAutoDraft()
	d.LanguageID = &langID
	if _, err := NewTask(TypeSSHSandbox, testCourseID(), d); err == nil {
		t.Error("ssh_sandbox с language_id должен быть невалиден — поле не применимо к этому типу")
	}
}

func TestNewTaskSSHSandboxRejectsNonPositiveSandboxTTL(t *testing.T) {
	zero := 0
	d := validSSHSandboxAutoDraft()
	d.SandboxTTLMinutes = &zero
	if _, err := NewTask(TypeSSHSandbox, testCourseID(), d); err == nil {
		t.Error("sandbox_ttl_minutes <= 0 должен быть невалиден")
	}
}

func TestNewTaskRequiresDifficulty(t *testing.T) {
	d := validCodeJudgeDraft()
	d.Difficulty = ""
	if _, err := NewTask(TypeCodeJudge, nil, d); err == nil {
		t.Error("отсутствующая difficulty должна быть невалидна")
	}
}

func TestNewTaskRequiresTitle(t *testing.T) {
	d := validCodeJudgeDraft()
	d.Title = ""
	if _, err := NewTask(TypeCodeJudge, nil, d); err == nil {
		t.Error("отсутствующий title должен быть невалиден")
	}
}

func TestNewTaskUnknownType(t *testing.T) {
	if _, err := NewTask(Type("bogus"), nil, validCodeJudgeDraft()); err == nil {
		t.Error("неизвестный тип задачи должен быть невалиден")
	}
}

func TestRenamePreservesSlugAndType(t *testing.T) {
	task, err := NewTask(TypeCodeJudge, nil, validCodeJudgeDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	originalSlug, originalType := task.Slug(), task.Type()

	newLangID := 62
	if err := task.Rename(Draft{Title: "Two Sum (обновлено)", Difficulty: DifficultyMedium, LanguageID: &newLangID}); err != nil {
		t.Fatalf("Rename() вернул ошибку: %v", err)
	}
	if task.Slug() != originalSlug {
		t.Error("Rename не должен менять slug")
	}
	if task.Type() != originalType {
		t.Error("Rename не должен менять тип задачи")
	}
	if task.Title() != "Two Sum (обновлено)" || task.Difficulty() != DifficultyMedium || *task.LanguageID() != 62 {
		t.Errorf("task после Rename = %+v", task)
	}
}

func TestRenameRejectsInvalidShape(t *testing.T) {
	task, err := NewTask(TypeCodeJudge, nil, validCodeJudgeDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	if err := task.Rename(Draft{Title: "Новое имя", Difficulty: DifficultyMedium}); err == nil {
		t.Error("Rename на code_judge без language_id должен быть невалиден — тот же validateShape, что и при создании")
	}
}

func validSSHSandboxManualDraft() Draft {
	mode := CheckModeManual
	return Draft{Slug: "fix-nginx", Title: "Почини nginx", Difficulty: DifficultyMedium, CheckMode: &mode}
}

func TestCodeJudgeRequiresVerification(t *testing.T) {
	task, err := NewTask(TypeCodeJudge, nil, validCodeJudgeDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	if !task.RequiresVerification() {
		t.Error("code_judge должен требовать проверки")
	}
	if task.Verified() {
		t.Error("новая code_judge задача не должна быть проверена сразу")
	}
}

func TestSSHSandboxAutoRequiresVerification(t *testing.T) {
	task, err := NewTask(TypeSSHSandbox, testCourseID(), validSSHSandboxAutoDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	if !task.RequiresVerification() {
		t.Error("ssh_sandbox check_mode=auto должен требовать проверки")
	}
	if task.Verified() {
		t.Error("новая auto-задача не должна быть проверена сразу")
	}
}

func TestSSHSandboxManualAlwaysVerified(t *testing.T) {
	task, err := NewTask(TypeSSHSandbox, testCourseID(), validSSHSandboxManualDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	if task.RequiresVerification() {
		t.Error("check_mode=manual не должен требовать проверки — каждую сдачу и так смотрит человек")
	}
	if !task.Verified() {
		t.Error("manual-задача должна считаться проверенной с момента создания")
	}
}

func TestVerifyRejectsTaskThatDoesNotRequireIt(t *testing.T) {
	task, err := NewTask(TypeSSHSandbox, testCourseID(), validSSHSandboxManualDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	if err := task.Verify(time.Now()); err == nil {
		t.Error("Verify() на задаче, которой проверка не нужна, должен вернуть ошибку")
	}
}

func TestVerifyMarksVerified(t *testing.T) {
	task, err := NewTask(TypeCodeJudge, nil, validCodeJudgeDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	now := time.Now()
	if err := task.Verify(now); err != nil {
		t.Fatalf("Verify() вернул ошибку: %v", err)
	}
	if !task.Verified() {
		t.Error("Verified() должен вернуть true после Verify()")
	}
	if task.VerifiedAt() == nil || !task.VerifiedAt().Equal(now) {
		t.Errorf("VerifiedAt() = %v, ожидали %v", task.VerifiedAt(), now)
	}
}

func TestRenameResetsVerification(t *testing.T) {
	task, err := NewTask(TypeCodeJudge, nil, validCodeJudgeDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	if err := task.Verify(time.Now()); err != nil {
		t.Fatalf("Verify() вернул ошибку: %v", err)
	}
	newLangID := 62
	if err := task.Rename(Draft{Title: "Two Sum (обновлено)", Difficulty: DifficultyMedium, LanguageID: &newLangID}); err != nil {
		t.Fatalf("Rename() вернул ошибку: %v", err)
	}
	if task.Verified() {
		t.Error("Rename должен сбрасывать проверенность — старые контрольные прогоны для новой формы задачи ничего не доказывают")
	}
}

func TestRenameSwitchingToManualAutoVerifies(t *testing.T) {
	task, err := NewTask(TypeSSHSandbox, testCourseID(), validSSHSandboxAutoDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	if err := task.Rename(validSSHSandboxManualDraft()); err != nil {
		t.Fatalf("Rename() вернул ошибку: %v", err)
	}
	if !task.Verified() {
		t.Error("переключение на check_mode=manual должно сразу считаться проверенным")
	}
}

func TestUnverifyOnlyAffectsTasksThatRequireIt(t *testing.T) {
	manual, err := NewTask(TypeSSHSandbox, testCourseID(), validSSHSandboxManualDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	manual.Unverify()
	if !manual.Verified() {
		t.Error("Unverify() не должен трогать задачу, которой проверка не нужна")
	}

	auto, err := NewTask(TypeCodeJudge, nil, validCodeJudgeDraft())
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	_ = auto.Verify(time.Now())
	auto.Unverify()
	if auto.Verified() {
		t.Error("Unverify() должен сбросить проверенность у задачи, которой она нужна")
	}
}

func TestEvaluateControlRun(t *testing.T) {
	cases := []struct {
		kind          ControlRunKind
		found, passed bool
		want          ControlRunState
	}{
		{ControlRunReference, false, false, ControlRunNone},
		{ControlRunReference, true, true, ControlRunMatched},
		{ControlRunReference, true, false, ControlRunMismatched},
		{ControlRunEmpty, true, false, ControlRunMatched},
		{ControlRunEmpty, true, true, ControlRunMismatched},
		{ControlRunBypass, true, false, ControlRunMatched},
		{ControlRunBypass, false, false, ControlRunNone},
	}
	for _, c := range cases {
		if got := EvaluateControlRun(c.kind, c.found, c.passed); got != c.want {
			t.Errorf("%s found=%v passed=%v: %s, ожидали %s", c.kind, c.found, c.passed, got, c.want)
		}
	}
}

// Ручная проверка — только у задачи курса: у миссии вне курса нет
// преподавателя, сдача зависла бы в очереди.
func TestManualCheckOnlyInCourse(t *testing.T) {
	manual := CheckModeManual
	d := Draft{Slug: "manual-task", Title: "Ручная", Difficulty: DifficultyEasy, CheckMode: &manual}
	if _, err := NewTask(TypeSSHSandbox, nil, d); err == nil {
		t.Fatal("миссия вне курса с ручной проверкой должна отклоняться")
	}
	courseID := int64(1)
	if _, err := NewTask(TypeSSHSandbox, &courseID, d); err != nil {
		t.Fatalf("задача курса с ручной проверкой: %v", err)
	}
}

// testCourseID — задача курса: DevOps-задачи в тестах — курсовые (ручная
// проверка вне курса запрещена, см. TestManualCheckOnlyInCourse).
func testCourseID() *int64 {
	id := int64(1)
	return &id
}
