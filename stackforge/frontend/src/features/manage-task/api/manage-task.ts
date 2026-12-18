"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Task } from "@/entities/task";

export interface TaskFormState {
  error?: string;
}

// buildTaskBody — форма одинаковая для code_judge и ssh_sandbox (см.
// TaskForm), но core-api принимает только поля своего типа — лишние оно
// отклонит (см. tasks.validateShape), поэтому собираем тело строго по type.
function buildTaskBody(formData: FormData): Record<string, unknown> | { error: string } {
  const type = String(formData.get("type") ?? "");
  const slug = String(formData.get("slug") ?? "").trim();
  const title = String(formData.get("title") ?? "").trim();
  const description = String(formData.get("description") ?? "").trim();
  const difficulty = String(formData.get("difficulty") ?? "");
  const lessonIdRaw = String(formData.get("lesson_id") ?? "");

  if (!title || !difficulty) {
    return { error: "заполните название и сложность" };
  }

  const body: Record<string, unknown> = {
    slug,
    title,
    description,
    difficulty,
    // "none" — сентинел shadcn Select (Radix запрещает пустую строку как
    // значение SelectItem, она зарезервирована под сброс выбора).
    lesson_id: lessonIdRaw && lessonIdRaw !== "none" ? Number(lessonIdRaw) : null,
  };

  if (type === "code_judge") {
    const languageId = Number(formData.get("language_id"));
    if (!languageId) {
      return { error: "language_id обязателен для задач code_judge" };
    }
    body.language_id = languageId;
    const cpuTimeLimitRaw = String(formData.get("cpu_time_limit") ?? "");
    body.cpu_time_limit = cpuTimeLimitRaw ? Number(cpuTimeLimitRaw) : null;
  } else if (type === "ssh_sandbox") {
    const checkMode = String(formData.get("check_mode") ?? "");
    if (!checkMode) {
      return { error: "режим проверки обязателен для задач ssh_sandbox" };
    }
    body.check_mode = checkMode;
    const checkerScript = String(formData.get("checker_script") ?? "").trim();
    const diagnosticScript = String(formData.get("diagnostic_script") ?? "").trim();
    body.checker_script = checkMode === "auto" ? checkerScript : null;
    body.diagnostic_script = checkMode === "manual" && diagnosticScript ? diagnosticScript : null;
    const ttlRaw = String(formData.get("sandbox_ttl_minutes") ?? "");
    body.sandbox_ttl_minutes = ttlRaw ? Number(ttlRaw) : null;
  } else {
    return { error: "выберите тип задачи" };
  }

  return body;
}

export async function createTask(
  courseId: number,
  _prevState: TaskFormState,
  formData: FormData,
): Promise<TaskFormState> {
  if (!String(formData.get("slug") ?? "").trim()) {
    return { error: "slug обязателен" };
  }
  const body = buildTaskBody(formData);
  if ("error" in body) return body;

  const session = await requireSession();
  let task: Task;
  try {
    task = await coreApiFetch<Task>(`/courses/${courseId}/tasks`, {
      method: "POST",
      accessToken: session.accessToken,
      body,
    });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось создать задачу" };
  }
  revalidatePath(`/admin/courses/${courseId}`);
  redirect(`/admin/tasks/${task.id}`);
}

export async function createStandaloneTask(_prevState: TaskFormState, formData: FormData): Promise<TaskFormState> {
  if (!String(formData.get("slug") ?? "").trim()) {
    return { error: "slug обязателен" };
  }
  const type = String(formData.get("type") ?? "");
  const body = buildTaskBody(formData);
  if ("error" in body) return body;
  body.type = type;
  delete body.lesson_id; // миссия вне курса не может быть частью урока

  const session = await requireSession();
  let task: Task;
  try {
    task = await coreApiFetch<Task>("/tasks", {
      method: "POST",
      accessToken: session.accessToken,
      body,
    });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось создать миссию" };
  }
  revalidatePath("/admin/missions");
  redirect(`/admin/tasks/${task.id}`);
}

export async function updateTask(
  taskId: number,
  _prevState: TaskFormState,
  formData: FormData,
): Promise<TaskFormState> {
  const body = buildTaskBody(formData);
  if ("error" in body) return body;

  const session = await requireSession();
  try {
    await coreApiFetch(`/tasks/${taskId}`, {
      method: "PATCH",
      accessToken: session.accessToken,
      body,
    });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось обновить задачу" };
  }
  revalidatePath(`/admin/tasks/${taskId}`);
  return {};
}

export async function deleteTask(taskId: number, redirectTo: string) {
  const session = await requireSession();
  await coreApiFetch(`/tasks/${taskId}`, { method: "DELETE", accessToken: session.accessToken });
  revalidatePath(redirectTo);
  redirect(redirectTo);
}

export interface ShowcaseState {
  task?: Task;
  error?: string;
}

// saveTaskShowcase — витрина каталога: тир (PATCH /tasks/{id}/tier) и теги
// (PUT /tasks/{id}/tags). Два независимых эндпоинта, шлём только то, что
// изменилось (null — не трогать). Возвращает задачу с тиром и тегами так, как
// их сохранил сервер: теги он нормализует сам (tasksdomain.NormalizeTags).
export async function saveTaskShowcase(
  task: Task,
  tier: { kyu_tier: number | null; dan_tier: number | null } | null,
  tags: string[] | null,
): Promise<ShowcaseState> {
  const session = await requireSession();
  let saved: Task = task;
  try {
    if (tier) {
      saved = await coreApiFetch<Task>(`/tasks/${task.id}/tier`, {
        method: "PATCH",
        accessToken: session.accessToken,
        body: tier,
      });
    }
    let savedTags = task.tags ?? [];
    if (tags) {
      const res = await coreApiFetch<{ tags: string[] }>(`/tasks/${task.id}/tags`, {
        method: "PUT",
        accessToken: session.accessToken,
        body: { tags },
      });
      savedTags = res.tags;
    }
    saved = { ...saved, tags: savedTags };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось сохранить тир и теги" };
  }
  revalidatePath(`/admin/tasks/${task.id}`);
  revalidatePath("/admin/missions");
  revalidatePath("/missions");
  if (task.course_id !== undefined) revalidatePath(`/admin/courses/${task.course_id}`);
  return { task: saved };
}
