"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Lesson } from "@/entities/lesson";
import type { Task, TaskType } from "@/entities/task";
import type { Submission, ControlRunKind } from "@/entities/submission";

// Конструктор — гид поверх тех же самых POST/PATCH /courses/{id}/lessons,
// /courses/{id}/tasks, /tasks/{id}, что уже использует features/manage-lesson
// и features/manage-task (см. CLAUDE.md, "Шаг 7"): своих новых эндпоинтов
// нет, эти действия просто не редиректят между шагами — редиректы
// features/manage-lesson|task рассчитаны на старые отдельные страницы
// /admin/courses/{id}/lessons/{id} и /admin/tasks/{id}, которые мастер
// заменяет, а не расширяет.

export interface LessonStepState {
  lesson?: Lesson;
  error?: string;
}

export async function saveLessonStep(
  courseId: number,
  lessonId: number | undefined,
  _prevState: LessonStepState,
  formData: FormData,
): Promise<LessonStepState> {
  const slug = String(formData.get("slug") ?? "").trim();
  const title = String(formData.get("title") ?? "").trim();
  const theory = String(formData.get("theory") ?? "").trim();
  // Позиция есть только у существующего урока (порядок меняют перетаскиванием
  // в курсе); у нового её нет — сервер ставит урок в конец.
  const position = Number(formData.get("position") ?? 0);
  // Новый урок можно сразу скрыть от студентов (черновик).
  const draft = formData.get("draft") === "on";
  if (!title) return { error: "название обязательно" };
  if (!lessonId && !slug) return { error: "slug обязателен" };

  const session = await requireSession();
  try {
    const lesson = lessonId
      ? await coreApiFetch<Lesson>(`/lessons/${lessonId}`, {
          method: "PATCH",
          accessToken: session.accessToken,
          body: { title, theory, position },
        })
      : await coreApiFetch<Lesson>(`/courses/${courseId}/lessons`, {
          method: "POST",
          accessToken: session.accessToken,
          body: { slug, title, theory, position, ...(draft ? { state: "draft" } : {}) },
        });
    revalidatePath(`/admin/courses/${courseId}`);
    return { lesson };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось сохранить урок" };
  }
}

export interface TaskStepState {
  task?: Task;
  error?: string;
}

// buildTaskBody — та же развилка по типу курса, что и в features/manage-task
// (backend отклоняет лишние поля своего типа, см. tasksdomain.validateShape).
function buildTaskBody(courseType: TaskType, lessonId: number, formData: FormData): Record<string, unknown> | { error: string } {
  const title = String(formData.get("title") ?? "").trim();
  const description = String(formData.get("description") ?? "").trim();
  const difficulty = String(formData.get("difficulty") ?? "");
  if (!title || !difficulty) return { error: "заполните название и сложность" };

  const body: Record<string, unknown> = { title, description, difficulty, lesson_id: lessonId };

  if (courseType === "code_judge") {
    const languageId = Number(formData.get("language_id"));
    if (!languageId) return { error: "language_id обязателен для задач code_judge" };
    body.language_id = languageId;
    const cpuTimeLimitRaw = String(formData.get("cpu_time_limit") ?? "");
    body.cpu_time_limit = cpuTimeLimitRaw ? Number(cpuTimeLimitRaw) : null;
  } else {
    const checkMode = String(formData.get("check_mode") ?? "auto");
    body.check_mode = checkMode;
    const checkerScript = String(formData.get("checker_script") ?? "").trim();
    const diagnosticScript = String(formData.get("diagnostic_script") ?? "").trim();
    body.checker_script = checkMode === "auto" ? checkerScript : null;
    body.diagnostic_script = checkMode === "manual" && diagnosticScript ? diagnosticScript : null;
    const ttlRaw = String(formData.get("sandbox_ttl_minutes") ?? "");
    body.sandbox_ttl_minutes = ttlRaw ? Number(ttlRaw) : null;
  }
  return body;
}

// saveTaskStep — используется и шагом "Задача" (создаёт), и шагом "Чекер"
// для ssh_sandbox (правит те же поля ещё раз, см. widgets, StepChecker) —
// PATCH /tasks/{id} принимает Draft целиком (Task.Rename), частичного
// патча нет, поэтому форма шага "Чекер" пересылает и уже сохранённые на
// шаге "Задача" поля скрытыми инпутами, не только сам checker_script. slug —
// только из formData (поле есть только в форме создания, см. StepTask) —
// не связанный параметр: у задачи это часть тела запроса, а не контекст вызова.
export async function saveTaskStep(
  courseId: number,
  courseType: TaskType,
  lessonId: number,
  taskId: number | undefined,
  _prevState: TaskStepState,
  formData: FormData,
): Promise<TaskStepState> {
  const body = buildTaskBody(courseType, lessonId, formData);
  if ("error" in body) return body;
  if (!taskId && !String(formData.get("slug") ?? "").trim()) {
    return { error: "slug обязателен" };
  }

  const session = await requireSession();
  try {
    const task = taskId
      ? await coreApiFetch<Task>(`/tasks/${taskId}`, { method: "PATCH", accessToken: session.accessToken, body })
      : await coreApiFetch<Task>(`/courses/${courseId}/tasks`, {
          method: "POST",
          accessToken: session.accessToken,
          body: { ...body, slug: String(formData.get("slug") ?? "").trim() },
        });
    revalidatePath(`/admin/courses/${courseId}`);
    return { task };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось сохранить задачу" };
  }
}

export interface ControlRunState {
  submission?: Submission;
  error?: string;
}

// submitControlRun — контрольный прогон чекера задачи (см. Волна 2, Блок 4):
// staff-only POST /tasks/{id}/control-runs, тот же реальный прогон через
// Judge0/песочницу, что и у студенческой сдачи, просто помеченный kind'ом и
// всегда dry-run на бэкенде (сам сервис это гарантирует, не клиент).
export async function submitControlRun(taskId: number, kind: ControlRunKind, code: string | null): Promise<ControlRunState> {
  const session = await requireSession();
  try {
    const submission = await coreApiFetch<Submission>(`/tasks/${taskId}/control-runs`, {
      method: "POST",
      accessToken: session.accessToken,
      body: { code, kind },
    });
    return { submission };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "контрольный прогон не удался" };
  }
}

export type ControlRunServerState = "none" | "matched" | "mismatched";

// ControlRunStatus — что сервер знает о контрольных прогонах задачи; тот же
// расчёт, на который опирается проверка при публикации (см. backend,
// taskscommand.Service.ControlRunStatus). Единственный источник для счётчика
// и блокировки "Опубликовать урок" — вкладка ничего не хранит сама.
export interface ControlRunStatus {
  verified: boolean;
  requires_verification: boolean;
  matched: number;
  total: number;
  runs: { kind: ControlRunKind; state: ControlRunServerState }[];
}

export async function getControlRunStatus(taskId: number): Promise<{ status?: ControlRunStatus; error?: string }> {
  const session = await requireSession();
  try {
    return { status: await coreApiFetch<ControlRunStatus>(`/tasks/${taskId}/control-runs`, { accessToken: session.accessToken }) };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось получить состояние прогонов" };
  }
}

export interface VerifyState {
  task?: Task;
  error?: string;
}

// verifyTask — задача становится проверенной, когда сошлись все три
// контрольных прогона; сам эндпоинт сверяет их и возвращает точный список
// несошедшихся, если рано (см. backend, taskscommand.Service.Verify).
export async function verifyTask(courseId: number, taskId: number): Promise<VerifyState> {
  const session = await requireSession();
  try {
    const task = await coreApiFetch<Task>(`/tasks/${taskId}/verify`, { method: "POST", accessToken: session.accessToken });
    revalidatePath(`/admin/courses/${courseId}`);
    return { task };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось опубликовать урок" };
  }
}
