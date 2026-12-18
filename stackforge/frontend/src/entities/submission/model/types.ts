export type SubmissionStatus = "pending" | "passed" | "failed" | "manual_review";

// TestResult — результат одного теста/проверки чекера (волна 1,
// submission_test_results). Ровно один элемент с name="проверка" — старый
// чекер без CHECK-строк, синтезированный результат (см. виджет lesson-panel,
// isSynthesized): показывать как список из одного пункта нельзя, выглядит
// как поломка.
export interface TestResult {
  name: string;
  passed: boolean;
  duration_ms?: number;
  output?: string;
}

// ControlRunKind — контрольный прогон чекера задачи (см. Волна 2, Блок 4):
// reference — эталонное решение должно пройти, empty — пустая попытка
// должна упасть, bypass — заведомо обходное решение тоже должно упасть.
export type ControlRunKind = "reference" | "empty" | "bypass";

export interface Submission {
  id: number;
  task_id: number;
  user_id: number;
  status: SubmissionStatus;
  code?: string;
  // language_id — язык решения (Judge0); нет у сабмитов без кода и у старых
  // сабмитов — тогда это язык задачи.
  language_id?: number;
  output?: string;
  graded_by?: number;
  // grade_comment — причина отклонения при ручной проверке (обязателен на
  // бэкенде при passed=false, см. submissions, Submission.Grade); у
  // авто-исхода и у ещё не оценённого сабмита нет.
  grade_comment?: string;
  // dry_run/control_run_kind — см. Волна 2, Блок 4: прогон без зачёта, не
  // идёт в статистику/прогресс/очки. control_run_kind — только у staff-
  // прогонов, которыми проверяется сам чекер задачи.
  dry_run: boolean;
  control_run_kind?: ControlRunKind;
  test_results?: TestResult[];
  created_at: string;
  updated_at: string;
}

export const submissionStatusLabel: Record<SubmissionStatus, string> = {
  pending: "в очереди",
  passed: "зачтено",
  failed: "не пройдено",
  manual_review: "на проверке",
};
