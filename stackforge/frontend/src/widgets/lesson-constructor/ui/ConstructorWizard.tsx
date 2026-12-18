"use client";

import { useActionState, useCallback, useEffect, useRef, useState, useTransition } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import Link from "next/link";
import { ArrowRight, Check, FileX, Play } from "lucide-react";
import { toast } from "sonner";
import { cn } from "cn";
import {
  saveLessonStep,
  saveTaskStep,
  getControlRunStatus,
  submitControlRun,
  verifyTask,
  type ControlRunServerState,
  type ControlRunStatus,
  type LessonStepState,
  type TaskStepState,
} from "@/features/lesson-constructor/api/lesson-constructor";
import { CreateTestCaseForm, TestCaseRow } from "@/features/manage-test-case";
import { TaskShowcaseForm } from "@/features/manage-task";
import { DangerMenu } from "./DangerMenu";
import { SandboxTerminal } from "@/widgets/terminal";
// Импорт из конкретных файлов, а не из барреля entities/*: те реэкспортируют
// "use server-only" api-модуль (см. features/manage-task/ui/TaskForm.tsx).
import type { Course } from "@/entities/course/model/types";
import type { Lesson, LessonDetail } from "@/entities/lesson/model/types";
import { difficultyLabel, type Task, type TestCase, type CheckMode, type Difficulty } from "@/entities/task/model/types";
import type { ControlRunKind } from "@/entities/submission/model/types";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Checkbox } from "@/shared/ui/checkbox";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";
import { MarkdownEditor } from "@/shared/ui/MarkdownEditor";
import { LESSON_THEORY_TEMPLATE, TASK_TEMPLATES } from "@/entities/task/model/templates";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Eyebrow } from "@/shared/ui/kit";
import { Skeleton } from "@/shared/ui/skeleton";
import { EmptyState } from "@/shared/ui";

const STEPS = ["Теория", "Задача", "Чекер", "Публикация"] as const;
const difficultyOptions = Object.entries(difficultyLabel) as [Difficulty, string][];

// TaskCoreDraft — поля шага "Задача" для ssh_sandbox, пока задачи ещё нет:
// core.tasks.check_mode/checker_script обязательны уже на создании
// (tasksdomain.validateShape), а собираются только на шаге "Чекер" — раньше
// этого момента задачу по-настоящему не создать, поэтому эти поля какое-то
// время живут только в памяти мастера (см. StepTask/StepCheckerScript).
interface TaskCoreDraft {
  slug: string;
  title: string;
  description: string;
  difficulty: Difficulty;
}

function initialStep(lesson: Lesson | null, task: Task | null): number {
  if (!lesson) return 0;
  if (!task) return 1;
  return 2;
}

function stepDone(
  index: number,
  lesson: Lesson | null,
  task: Task | null,
  taskDraft: TaskCoreDraft | null,
  testCases: TestCase[],
  courseType: Course["type"],
): boolean {
  if (index === 0) return lesson !== null;
  if (index === 1) return task !== null || taskDraft !== null;
  if (index === 2) {
    if (!task) return false;
    return courseType === "code_judge" ? testCases.length > 0 : !!(task.checker_script || task.check_mode === "manual");
  }
  if (index === 3) return task?.verified === true;
  return false;
}

// Мастер собирает урок+задачу+чекер+публикацию за 4 реальных шага поверх
// тех же POST/PATCH, что уже делают features/manage-lesson|task|test-case
// (плюс features/lesson-constructor, submitControlRun/verifyTask — см. Волна
// 2, Блок 4) — каждый шаг сохраняет по-настоящему, назад можно всегда,
// ничего не откатывается. Шаг "Публикация" — снова настоящий шаг мастера
// (см. StepReview/ControlRunsPanel): dry-run "Запустить тесты" дал реальный
// способ прогнать чекер без побочной сдачи, а tasks.verified_at — реальное
// поле, которое им переключается.
// ControlRunsState — состояние контрольных прогонов с сервера. Первое
// значение приходит из серверного компонента (ConstructorView), дальше
// перечитывается только из обработчиков: переход на шаг "Публикация",
// прогон, публикация. Серверную функцию из эффекта при монтировании не
// зовём — на открытии страницы сразу на этом шаге это вызов во время
// гидрации (React #441).
type ControlRunsState = { status: ControlRunStatus | null; error?: string; refresh: () => Promise<void> };

export function ConstructorWizard({
  course,
  initialLesson,
  initialTask,
  initialTestCases,
  initialControlRuns,
}: {
  course: Course;
  initialLesson: LessonDetail | null;
  initialTask: Task | null;
  initialTestCases: TestCase[];
  initialControlRuns: ControlRunStatus | null;
}) {
  const [lesson, setLesson] = useState<Lesson | LessonDetail | null>(initialLesson);
  const [task, setTask] = useState<Task | null>(initialTask);
  const [taskDraft, setTaskDraft] = useState<TaskCoreDraft | null>(null);
  const [testCases, setTestCases] = useState<TestCase[]>(initialTestCases);
  const [step, setStep] = useState(() => initialStep(initialLesson, initialTask));
  const [maxStep, setMaxStep] = useState(step);
  const [controlRuns, setControlRuns] = useState<ControlRunStatus | null>(initialControlRuns);
  const [controlRunsError, setControlRunsError] = useState<string | undefined>(undefined);

  // taskRef — актуальная задача для refreshControlRuns: задачу могут создать
  // и сразу перейти на "Публикацию" в одном обработчике, до перерисовки.
  const taskRef = useRef(task);
  function updateTask(t: Task) {
    taskRef.current = t;
    setTask(t);
  }

  const refreshControlRuns = useCallback(async () => {
    const current = taskRef.current;
    if (!current) return;
    const result = await getControlRunStatus(current.id);
    if (result.error) {
      setControlRunsError(result.error);
      return;
    }
    setControlRunsError(undefined);
    setControlRuns(result.status!);
  }, []);

  // Переход на шаг "Публикация" (индекс 3) перечитывает прогоны: к этому
  // моменту могли измениться тест-кейсы, а правка обнуляет прогоны на сервере.
  function goToStep(i: number) {
    setStep(i);
    if (i === 3) void refreshControlRuns();
  }

  function advanceAfter(index: number) {
    setStep((s) => Math.max(s, index + 1));
    setMaxStep((m) => Math.max(m, index + 1));
    if (index + 1 === 3) void refreshControlRuns();
  }

  // useCallback — CreateTestCaseForm/TestCaseRow держат колбэк в зависимостях
  // своего эффекта (см. features/manage-test-case): нестабильная ссылка на
  // каждый ре-рендер мастера гоняла бы его по кругу (setTestCases → ре-рендер
  // → новый колбэк → эффект снова → setTestCases…) — поймано вживую при
  // проверке, не гипотетически.
  const onTestCaseCreated = useCallback((tc: TestCase) => setTestCases((prev) => [...prev, tc]), []);
  const onTestCaseSaved = useCallback((tc: TestCase) => setTestCases((prev) => prev.map((x) => (x.id === tc.id ? tc : x))), []);
  const onTestCaseDeleted = useCallback((id: number) => setTestCases((prev) => prev.filter((x) => x.id !== id)), []);

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4 p-5 md:p-8">
      <div className="flex shrink-0 items-start justify-between gap-3">
        <div>
          <Eyebrow tone="brand">мастерская · {course.title}</Eyebrow>
          <div className="mt-1 font-mono text-[19px] font-bold tracking-tight">{lesson ? lesson.title : "Новый урок"}</div>
        </div>
        {/* Шаги сохраняют по-настоящему — закрытая вкладка на середине
            оставляет реальный недоделанный урок/задачу без чекера, и
            "Обзор" честно покажет её как "без чекера". Удалить эту
            недоделку можно прямо отсюда, а не только вернувшись на старые
            /admin/courses|tasks — иначе получился бы мусор без выхода. */}
        {(lesson || task) && (
          <DangerMenu courseId={course.id} lessonId={lesson?.id} taskId={task?.id} taskRedirectTo={lesson ? `/admin/constructor?lessonId=${lesson.id}` : `/admin/courses/${course.id}`} />
        )}
      </div>

      <div className="grid shrink-0 grid-cols-2 gap-1 rounded-md bg-muted p-[3px] md:h-10 md:grid-cols-4">
        {STEPS.map((label, i) => {
          const done = stepDone(i, lesson, task, taskDraft, testCases, course.type);
          const reachable = i <= maxStep;
          return (
            <button
              key={label}
              type="button"
              disabled={!reachable}
              onClick={() => reachable && goToStep(i)}
              className={cn(
                "flex items-center justify-center gap-2 rounded-[3px] font-mono text-[13px] transition-colors",
                step === i ? "bg-background text-foreground" : "text-muted-foreground hover:text-foreground",
                !reachable && "cursor-not-allowed opacity-40 hover:text-muted-foreground",
              )}
            >
              {done ? (
                <Check className="size-3.5 text-success" />
              ) : step === i ? (
                <span className="size-2 shrink-0 rounded-full bg-state" />
              ) : (
                <span className="size-2 shrink-0 rounded-full bg-muted-foreground/40" />
              )}
              {i + 1} · {label}
            </button>
          );
        })}
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {step === 0 && (
          <StepTheory
            courseId={course.id}
            lesson={lesson}
            onSaved={(l) => {
              setLesson((prev) => (prev ? { ...prev, ...l } : { ...l, tasks: [] }));
              advanceAfter(0);
            }}
          />
        )}
        {step === 1 && lesson && (
          <StepTask
            courseId={course.id}
            courseType={course.type}
            lessonId={lesson.id}
            task={task}
            taskDraft={taskDraft}
            onSaved={(t) => {
              updateTask(t);
              advanceAfter(1);
            }}
            onDraftReady={(d) => {
              setTaskDraft(d);
              advanceAfter(1);
            }}
          />
        )}
        {step === 2 && lesson && (task || taskDraft) && (
          <StepChecker
            courseId={course.id}
            courseType={course.type}
            lessonId={lesson.id}
            task={task}
            taskDraft={taskDraft}
            testCases={testCases}
            onTaskSaved={(t) => {
              updateTask(t);
              setTaskDraft(null);
              advanceAfter(2);
            }}
            onTestCaseCreated={onTestCaseCreated}
            onTestCaseSaved={onTestCaseSaved}
            onTestCaseDeleted={onTestCaseDeleted}
            onNext={() => advanceAfter(2)}
          />
        )}
        {step === 3 && (
          <StepReview
            course={course}
            lesson={lesson}
            task={task}
            testCases={testCases}
            onTaskVerified={(t) => updateTask(t)}
            onShowcaseSaved={(t) => updateTask(t)}
            controlRuns={{ status: controlRuns, error: controlRunsError, refresh: refreshControlRuns }}
          />
        )}
      </div>
    </div>
  );
}

function StepTheory({
  courseId,
  lesson,
  onSaved,
}: {
  courseId: number;
  lesson: Lesson | LessonDetail | null;
  onSaved: (l: Lesson) => void;
}) {
  const action = saveLessonStep.bind(null, courseId, lesson?.id);
  const [state, formAction, pending] = useActionState<LessonStepState, FormData>(withKeptForm(action), {});

  useEffect(() => {
    if (state.lesson) onSaved(state.lesson);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state.lesson]);

  return (
    <form action={formAction} className="flex max-w-xl flex-col gap-3">
      {!lesson && (
        <label className="flex flex-col gap-1 text-sm">
          Slug
          <Input name="slug" required />
        </label>
      )}
      <label className="flex flex-col gap-1 text-sm">
        Название
        <Input name="title" defaultValue={lesson?.title} required />
      </label>
      <div className="flex flex-col gap-1 text-sm">
        Теория
        <MarkdownEditor name="theory" defaultValue={lesson?.theory} minRows={14} templates={[LESSON_THEORY_TEMPLATE]} />
      </div>
      {lesson ? (
        // Порядок уроков меняется перетаскиванием на экране курса; здесь позиция
        // только сохраняется как есть.
        <input type="hidden" name="position" value={lesson.position} />
      ) : (
        <label className="flex items-start gap-2.5 text-sm">
          <Checkbox name="draft" className="mt-0.5" />
          <span>
            Черновик — скрыть урок от студентов
            <span className="block text-[12.5px] text-muted-foreground">
              Урок и его задачи не покажутся и не войдут в прогресс, пока вы не опубликуете его на экране курса.
            </span>
          </span>
        </label>
      )}
      <Button type="submit" disabled={pending} className="h-11 w-fit gap-2">
        {pending ? "Сохраняем…" : "Далее"}
        {!pending && <ArrowRight className="size-4" />}
      </Button>
      {state.error && <p className="text-sm text-destructive">{state.error}</p>}
    </form>
  );
}

function StepTask({
  courseId,
  courseType,
  lessonId,
  task,
  taskDraft,
  onSaved,
  onDraftReady,
}: {
  courseId: number;
  courseType: Course["type"];
  lessonId: number;
  task: Task | null;
  taskDraft: TaskCoreDraft | null;
  onSaved: (t: Task) => void;
  onDraftReady: (d: TaskCoreDraft) => void;
}) {
  // ssh_sandbox без задачи по-настоящему создать здесь ещё нельзя:
  // check_mode/checker_script обязательны бэкенду уже на создании (см.
  // tasksdomain.validateShape), а собираются только на следующем шаге
  // "Чекер" — до него копим эти поля только в памяти мастера.
  const deferCreate = courseType === "ssh_sandbox" && !task;

  const action = saveTaskStep.bind(null, courseId, courseType, lessonId, task?.id);
  const [state, formAction, pending] = useActionState<TaskStepState, FormData>(withKeptForm(action), {});
  const [draftError, setDraftError] = useState<string | undefined>(undefined);

  useEffect(() => {
    if (!deferCreate && state.task) onSaved(state.task);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state.task, deferCreate]);

  function handleDraftSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const slug = String(fd.get("slug") ?? "").trim();
    const title = String(fd.get("title") ?? "").trim();
    const difficulty = String(fd.get("difficulty") ?? "") as Difficulty;
    if (!slug) {
      setDraftError("slug обязателен");
      return;
    }
    if (!title || !difficulty) {
      setDraftError("заполните название и сложность");
      return;
    }
    setDraftError(undefined);
    onDraftReady({ slug, title, description: String(fd.get("description") ?? "").trim(), difficulty });
  }

  const fields = (
    <>
      {!task && (
        <label className="flex flex-col gap-1 text-sm">
          Slug
          <Input name="slug" defaultValue={taskDraft?.slug} required />
        </label>
      )}
      <label className="flex flex-col gap-1 text-sm">
        Название
        <Input name="title" defaultValue={task?.title ?? taskDraft?.title} required />
      </label>
      <div className="flex flex-col gap-1 text-sm">
        Условие
        <MarkdownEditor
          name="description"
          defaultValue={task?.description ?? taskDraft?.description}
          minRows={12}
          templates={[TASK_TEMPLATES[courseType]]}
        />
      </div>
      <div className="flex flex-col gap-1 text-sm">
        <Label htmlFor="wizard-task-difficulty">Сложность</Label>
        <Select name="difficulty" defaultValue={task?.difficulty ?? taskDraft?.difficulty} required>
          <SelectTrigger id="wizard-task-difficulty" className="w-full">
            <SelectValue placeholder="Выберите сложность" />
          </SelectTrigger>
          <SelectContent>
            {difficultyOptions.map(([value, label]) => (
              <SelectItem key={value} value={value}>
                {label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {courseType === "code_judge" && (
        <>
          <label className="flex flex-col gap-1 text-sm">
            ID языка выполнения
            <Input name="language_id" type="number" defaultValue={task?.language_id} required />
          </label>
          <label className="flex flex-col gap-1 text-sm">
            Лимит времени, сек (необязательно)
            <Input name="cpu_time_limit" type="number" step="0.1" defaultValue={task?.cpu_time_limit} />
          </label>
        </>
      )}
    </>
  );

  if (deferCreate) {
    return (
      <form onSubmit={handleDraftSubmit} className="flex max-w-xl flex-col gap-3">
        {fields}
        <Button type="submit" className="h-11 w-fit gap-2">
          Далее
          <ArrowRight className="size-4" />
        </Button>
        {draftError && <p className="text-sm text-destructive">{draftError}</p>}
      </form>
    );
  }

  return (
    <form action={formAction} className="flex max-w-xl flex-col gap-3">
      {fields}
      <Button type="submit" disabled={pending} className="h-11 w-fit gap-2">
        {pending ? "Сохраняем…" : "Далее"}
        {!pending && <ArrowRight className="size-4" />}
      </Button>
      {state.error && <p className="text-sm text-destructive">{state.error}</p>}
    </form>
  );
}

function StepChecker({
  courseId,
  courseType,
  lessonId,
  task,
  taskDraft,
  testCases,
  onTaskSaved,
  onTestCaseCreated,
  onTestCaseSaved,
  onTestCaseDeleted,
  onNext,
}: {
  courseId: number;
  courseType: Course["type"];
  lessonId: number;
  task: Task | null;
  taskDraft: TaskCoreDraft | null;
  testCases: TestCase[];
  onTaskSaved: (t: Task) => void;
  onTestCaseCreated: (tc: TestCase) => void;
  onTestCaseSaved: (tc: TestCase) => void;
  onTestCaseDeleted: (id: number) => void;
  onNext: () => void;
}) {
  if (courseType === "code_judge") {
    // code_judge создаётся сразу на шаге "Задача" (see StepTask,
    // deferCreate только про ssh_sandbox) — здесь task гарантированно есть.
    const t = task!;
    return (
      <div className="flex max-w-xl flex-col gap-4">
        {testCases.length === 0 ? (
          <EmptyState icon={FileX} title="Тест-кейсов пока нет" description="Без них проверять решение нечем." />
        ) : (
          <ul className="flex flex-col gap-2">
            {testCases.map((tc) => (
              <TestCaseRow key={tc.id} testCase={tc} taskId={t.id} onSaved={onTestCaseSaved} onDeleted={onTestCaseDeleted} />
            ))}
          </ul>
        )}
        <CreateTestCaseForm taskId={t.id} onCreated={onTestCaseCreated} />
        <Button type="button" onClick={onNext} className="h-11 w-fit gap-2">
          Далее
          <ArrowRight className="size-4" />
        </Button>
      </div>
    );
  }

  return (
    <StepCheckerScript courseId={courseId} courseType={courseType} lessonId={lessonId} task={task} taskDraft={taskDraft} onSaved={onTaskSaved} />
  );
}

function StepCheckerScript({
  courseId,
  courseType,
  lessonId,
  task,
  taskDraft,
  onSaved,
}: {
  courseId: number;
  courseType: Course["type"];
  lessonId: number;
  task: Task | null;
  taskDraft: TaskCoreDraft | null;
  onSaved: (t: Task) => void;
}) {
  const [checkMode, setCheckMode] = useState<CheckMode>(task?.check_mode ?? "auto");
  const action = saveTaskStep.bind(null, courseId, courseType, lessonId, task?.id);
  const [state, formAction, pending] = useActionState<TaskStepState, FormData>(withKeptForm(action), {});

  useEffect(() => {
    if (state.task) onSaved(state.task);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state.task]);

  // core — либо уже сохранённая задача (правим), либо черновик со
  // предыдущего шага (создаём здесь одним запросом впервые, вместе с
  // чекером, — см. StepTask). Гарантированно одно из двух непусто: этот шаг
  // не рендерится, пока в ConstructorWizard нет ни task, ни taskDraft.
  const core = task ?? taskDraft!;

  return (
    <form action={formAction} className="flex max-w-xl flex-col gap-3">
      {/* PATCH /tasks/{id} принимает Draft целиком (Task.Rename), без
          частичного слияния — поля, сохранённые шагом "Задача", пересылаем
          скрытыми инпутами, иначе бэкенд обнулит их этим же запросом. Для
          ещё не созданной ssh_sandbox-задачи тем же запросом досылаем и slug —
          это и есть тот самый первый POST (см. StepTask, deferCreate). */}
      {!task && <input type="hidden" name="slug" value={taskDraft!.slug} />}
      <input type="hidden" name="title" value={core.title} />
      <input type="hidden" name="description" value={core.description} />
      <input type="hidden" name="difficulty" value={core.difficulty} />
      <div className="flex flex-col gap-1 text-sm">
        <Label htmlFor="wizard-check-mode">Проверка</Label>
        <Select name="check_mode" value={checkMode} onValueChange={(v) => setCheckMode(v as CheckMode)}>
          <SelectTrigger id="wizard-check-mode" className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="auto">Авто (checker_script)</SelectItem>
            <SelectItem value="manual">Ручная</SelectItem>
          </SelectContent>
        </Select>
      </div>
      {checkMode === "auto" && (
        <label className="flex flex-col gap-1 text-sm">
          Checker script (bash, читает stdin)
          <Textarea name="checker_script" defaultValue={task?.checker_script} rows={10} className="font-mono text-xs" />
        </label>
      )}
      {checkMode === "manual" && (
        <label className="flex flex-col gap-1 text-sm">
          Diagnostic script (необязательно)
          <Textarea name="diagnostic_script" defaultValue={task?.diagnostic_script} rows={6} className="font-mono text-xs" />
        </label>
      )}
      <label className="flex flex-col gap-1 text-sm">
        TTL песочницы, минут (необязательно)
        <Input name="sandbox_ttl_minutes" type="number" defaultValue={task?.sandbox_ttl_minutes} />
      </label>
      <Button type="submit" disabled={pending} className="h-11 w-fit gap-2">
        {pending ? "Сохраняем…" : "Далее"}
        {!pending && <ArrowRight className="size-4" />}
      </Button>
      {state.error && <p className="text-sm text-destructive">{state.error}</p>}
    </form>
  );
}

function StepReview({
  course,
  lesson,
  task,
  testCases,
  onTaskVerified,
  onShowcaseSaved,
  controlRuns,
}: {
  course: Course;
  lesson: Lesson | LessonDetail | null;
  task: Task | null;
  testCases: TestCase[];
  onTaskVerified: (t: Task) => void;
  onShowcaseSaved: (t: Task) => void;
  controlRuns: ControlRunsState;
}) {
  // Две колонки (ревью волны 2, п. 7): слева итог уже сохранённого и
  // действия, справа контрольные прогоны с "Опубликовать урок" в шапке — в
  // первом экране, а не за фолдом.
  return (
    <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,26rem)_minmax(0,1fr)]">
      <div className="flex flex-col gap-5">
      <div className="rounded-md border p-4">
        <Eyebrow className="mb-1.5">теория</Eyebrow>
        <p className="text-[13.5px]">{lesson ? `${lesson.title} — ${lesson.theory.length} знаков` : "не заполнена"}</p>
      </div>
      <div className="rounded-md border p-4">
        <Eyebrow className="mb-1.5">задача</Eyebrow>
        <p className="text-[13.5px]">{task ? `${task.title} · ${difficultyLabel[task.difficulty]}` : "не создана"}</p>
      </div>
      {/* Тир и теги — витрина, не содержимое: правка не снимает проверку и не
          обнуляет контрольные прогоны справа (см. backend, SaveTaskTier),
          поэтому живёт здесь, рядом с итогом, а не шагом мастера. */}
      {task && (
        <div className="rounded-md border p-4">
          <Eyebrow className="mb-3">тир и теги</Eyebrow>
          <TaskShowcaseForm key={task.id} task={task} onSaved={onShowcaseSaved} />
        </div>
      )}
      {course.type === "code_judge" ? (
        <div className="rounded-md border p-4">
          <Eyebrow className="mb-1.5">тест-кейсы</Eyebrow>
          <p className="text-[13.5px]">{testCases.length === 0 ? "нет ни одного" : `${testCases.length} шт.`}</p>
        </div>
      ) : (
        <div className="rounded-md border p-4">
          <Eyebrow className="mb-1.5">чекер</Eyebrow>
          <p className="text-[13.5px]">
            {task?.checker_script ? "checker_script заполнен" : task?.check_mode === "manual" ? "ручная проверка" : "пуст"}
          </p>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-3">
        {lesson && (
          <Button variant="outline" className="h-11" asChild>
            <Link href={`/courses/${course.id}/lessons/${lesson.id}`}>Открыть как студент</Link>
          </Button>
        )}
        {/* outline, не ember — на этом шаге ember теперь "Опубликовать урок"
            в ControlRunsPanel выше, один на экран (см. CLAUDE.md,
            "Дизайн-система"). */}
        <Button variant="outline" className="h-11" asChild>
          <Link href={`/admin/courses/${course.id}`}>Готово</Link>
        </Button>
      </div>
      </div>

      {task && <ControlRunsPanel courseId={course.id} courseType={course.type} task={task} runs={controlRuns} onVerified={onTaskVerified} />}
    </div>
  );
}

// Только подписи: правило "совпал/не совпал" живёт на сервере
// (tasksdomain.EvaluateControlRun), здесь его копии нет.
const CONTROL_RUN_META: Record<ControlRunKind, { label: string; hint: string }> = {
  reference: { label: "Эталонное решение", hint: "должно пройти" },
  empty: { label: "Пустая попытка", hint: "должна упасть" },
  bypass: { label: "Обходное решение", hint: "должно упасть" },
};
const CONTROL_RUN_ORDER: ControlRunKind[] = ["reference", "empty", "bypass"];

// ControlRunsPanel — три контрольных прогона чекера задачи (см. Волна 2,
// Блок 4). Счётчик, отметки и блокировка "Опубликовать урок" читаются только
// с сервера (getControlRunStatus — тот же расчёт, что и в Verify):
// перезагрузка страницы показывает то же, что было, а вкладка не может
// разойтись с сервером ни в какую сторону. Локально — только "этот прогон
// сейчас выполняется" и текст ошибки запуска.
function ControlRunsPanel({
  courseId,
  courseType,
  task,
  runs,
  onVerified,
}: {
  courseId: number;
  courseType: Course["type"];
  task: Task;
  runs: ControlRunsState;
  onVerified: (t: Task) => void;
}) {
  const { status, error: loadError, refresh } = runs;
  const [verifyPending, startVerify] = useTransition();
  const [verifyError, setVerifyError] = useState<string | undefined>(undefined);

  function handlePublish() {
    setVerifyError(undefined);
    startVerify(async () => {
      const result = await verifyTask(courseId, task.id);
      if (result.error) {
        setVerifyError(result.error);
        toast.error(result.error);
        await refresh();
        return;
      }
      onVerified(result.task!);
      await refresh();
      toast.success("Урок опубликован");
    });
  }

  if (!task.requires_verification) {
    return (
      <div className="rounded-md border p-4">
        <Eyebrow className="mb-1.5">контрольные прогоны</Eyebrow>
        <p className="text-[13.5px] text-muted-foreground">
          Ручная проверка — каждую сдачу и так смотрит человек, контрольные прогоны не нужны.
        </p>
      </div>
    );
  }

  if (loadError && !status) {
    return (
      <div className="rounded-md border p-4">
        <Eyebrow className="mb-1.5">контрольные прогоны</Eyebrow>
        <p className="text-[13.5px] text-destructive">Не удалось получить состояние прогонов: {loadError}</p>
        <Button variant="outline" size="sm" className="mt-3" onClick={() => void refresh()}>
          Повторить
        </Button>
      </div>
    );
  }

  if (!status) {
    return (
      <div className="flex flex-col gap-3 rounded-md border p-4" role="status" aria-label="Загружаем состояние прогонов">
        <Skeleton className="h-5 w-48" />
        {CONTROL_RUN_ORDER.map((k) => (
          <Skeleton key={k} className="h-16 w-full" />
        ))}
      </div>
    );
  }

  if (status.verified) {
    return (
      <div className="rounded-md border p-4">
        <Eyebrow className="mb-1.5">контрольные прогоны</Eyebrow>
        <p className="flex items-center gap-2 text-[13.5px] text-success">
          <Check className="size-4" /> задача проверена, урок опубликован
        </p>
      </div>
    );
  }

  const stateOf = (kind: ControlRunKind) => status.runs.find((r) => r.kind === kind)?.state ?? "none";
  const allMatched = status.matched === status.total;

  return (
    <div className="rounded-md border p-4">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <Eyebrow>контрольные прогоны</Eyebrow>
          <Badge variant={allMatched ? undefined : "destructive"} className="font-mono text-[11px]">
            {status.matched} / {status.total}
          </Badge>
        </div>
        {/* Единственный ember экрана — в шапке панели, чтобы не уезжать за фолд. */}
        <Button className="h-10" disabled={!allMatched || verifyPending} onClick={handlePublish}>
          {verifyPending ? "Публикуем…" : "Опубликовать урок"}
        </Button>
      </div>
      {verifyError && <p className="mb-3 text-[13px] text-destructive">{verifyError}</p>}
      <div className="flex flex-col gap-3">
        {CONTROL_RUN_ORDER.map((kind) =>
          courseType === "code_judge" ? (
            <CodeControlRunRow key={kind} taskId={task.id} kind={kind} state={stateOf(kind)} onRan={refresh} />
          ) : (
            <SandboxControlRunRow key={kind} taskId={task.id} kind={kind} state={stateOf(kind)} onRan={refresh} />
          ),
        )}
      </div>
      {courseType === "ssh_sandbox" && (
        <div className="mt-3 h-[220px] overflow-hidden rounded-md border">
          <SandboxTerminal taskId={task.id} />
        </div>
      )}
    </div>
  );
}

function runStateBadge(state: ControlRunServerState) {
  if (state === "matched") return <Check className="size-4 shrink-0 text-success" />;
  if (state === "mismatched") return <span className="size-2 shrink-0 rounded-full bg-destructive" />;
  return <span className="size-2 shrink-0 rounded-full bg-muted-foreground/40" />;
}

// useControlRun — локальное только "идёт прогон" и ошибка запуска; исход
// после завершения берётся с сервера (onRan → getControlRunStatus).
function useControlRun(taskId: number, kind: ControlRunKind, onRan: () => Promise<void>) {
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | undefined>(undefined);
  function run(code: string | null) {
    setError(undefined);
    startTransition(async () => {
      const result = await submitControlRun(taskId, kind, code);
      if (result.error) setError(result.error);
      await onRan();
    });
  }
  return { pending, error, run };
}

function CodeControlRunRow({
  taskId,
  kind,
  state,
  onRan,
}: {
  taskId: number;
  kind: ControlRunKind;
  state: ControlRunServerState;
  onRan: () => Promise<void>;
}) {
  const meta = CONTROL_RUN_META[kind];
  const [code, setCode] = useState("");
  const needsCode = kind !== "empty";
  const { pending, error, run } = useControlRun(taskId, kind, onRan);

  return (
    <div className="rounded-md border p-3">
      <div className="flex items-center gap-2.5">
        {pending ? <span className="size-2 shrink-0 animate-pulse rounded-full bg-state" /> : runStateBadge(state)}
        <span className="flex-1 text-[13.5px]">{meta.label}</span>
        <span className="font-mono text-[11px] text-muted-foreground">{meta.hint}</span>
      </div>
      {needsCode && (
        <Textarea
          value={code}
          onChange={(e) => setCode(e.target.value)}
          rows={4}
          placeholder="код решения"
          className="mt-2 font-mono text-xs"
        />
      )}
      <Button type="button" variant="outline" size="sm" disabled={pending} onClick={() => run(needsCode ? code : "")} className="mt-2 gap-1.5">
        <Play className="size-3.5" />
        {pending ? "Прогоняем…" : state === "none" ? "Запустить" : "Запустить ещё раз"}
      </Button>
      {state === "mismatched" && !pending && !error && (
        <p className="mt-1.5 text-[12px] text-destructive">
          исход не совпал с ожиданием ({meta.hint}) — проверьте {kind === "reference" ? "решение" : "чекер"}
        </p>
      )}
      {error && <p className="mt-1.5 text-[12px] text-destructive">{error}</p>}
    </div>
  );
}

function SandboxControlRunRow({
  taskId,
  kind,
  state,
  onRan,
}: {
  taskId: number;
  kind: ControlRunKind;
  state: ControlRunServerState;
  onRan: () => Promise<void>;
}) {
  const meta = CONTROL_RUN_META[kind];
  const { pending, error, run } = useControlRun(taskId, kind, onRan);

  return (
    <div className="flex flex-wrap items-center gap-2.5 rounded-md border p-3">
      {pending ? <span className="size-2 shrink-0 animate-pulse rounded-full bg-state" /> : runStateBadge(state)}
      <span className="flex-1 text-[13.5px]">{meta.label}</span>
      <span className="font-mono text-[11px] text-muted-foreground">{meta.hint}</span>
      <Button type="button" variant="outline" size="sm" disabled={pending} onClick={() => run(null)} className="gap-1.5">
        <Play className="size-3.5" />
        {pending ? "Прогоняем…" : "Отметить"}
      </Button>
      {state === "mismatched" && !pending && !error && (
        <p className="w-full text-[12px] text-destructive">исход не совпал с ожиданием ({meta.hint})</p>
      )}
      {error && <p className="w-full text-[12px] text-destructive">{error}</p>}
    </div>
  );
}
