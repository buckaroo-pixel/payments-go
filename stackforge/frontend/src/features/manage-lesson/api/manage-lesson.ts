"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface LessonFormState {
  error?: string;
}

// createLesson/updateLesson — удалены вместе со старой AdminLessonDetailView
// (см. CLAUDE.md, "Шаг 9"): создание и правку урока теперь делает мастер
// (features/lesson-constructor, saveLessonStep — тот же POST/PATCH
// /courses/{id}/lessons и /lessons/{id}). deleteLesson остаётся — им
// пользуется widgets/lesson-constructor.

export async function deleteLesson(lessonId: number, courseId: number) {
  const session = await requireSession();
  await coreApiFetch(`/lessons/${lessonId}`, { method: "DELETE", accessToken: session.accessToken });
  revalidatePath(`/admin/courses/${courseId}`);
  redirect(`/admin/courses/${courseId}`);
}

// applyStructure — структура курса целиком (PUT /courses/{id}/structure):
// уроки в порядке прохождения, раздел каждого (null — без раздела) и порядок
// разделов. Сервер применяет всё атомарно или отвечает 409, если состав уроков
// или разделов успел измениться.
export async function applyStructure(
  courseId: number,
  lessons: { id: number; module_id: number | null }[],
  modules: number[],
): Promise<LessonFormState> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/courses/${courseId}/structure`, {
      method: "PUT",
      accessToken: session.accessToken,
      body: { lessons, modules },
    });
  } catch (err) {
    revalidatePath(`/admin/courses/${courseId}`);
    return { error: err instanceof Error ? err.message : "не удалось изменить структуру курса" };
  }
  revalidatePath(`/admin/courses/${courseId}`);
  revalidatePath(`/courses/${courseId}`);
  return {};
}

// Разделы курса: создать, переименовать, удалить (уроки раздела остаются в курсе
// без раздела).
async function moduleRequest(courseId: number, path: string, method: "POST" | "PATCH" | "DELETE", body?: { title: string }): Promise<LessonFormState> {
  const session = await requireSession();
  try {
    await coreApiFetch(path, { method, accessToken: session.accessToken, body });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось изменить раздел" };
  }
  revalidatePath(`/admin/courses/${courseId}`);
  revalidatePath(`/courses/${courseId}`);
  return {};
}

export async function createModule(courseId: number, title: string) {
  return moduleRequest(courseId, `/courses/${courseId}/modules`, "POST", { title });
}

export async function renameModule(moduleId: number, courseId: number, title: string) {
  return moduleRequest(courseId, `/modules/${moduleId}`, "PATCH", { title });
}

export async function deleteModule(moduleId: number, courseId: number) {
  return moduleRequest(courseId, `/modules/${moduleId}`, "DELETE");
}

// duplicateLesson — копия урока вместе с практикой (POST /lessons/{id}/duplicate),
// встаёт сразу за оригиналом. Возвращает число задач копии, которым нужны
// контрольные прогоны заново.
export async function duplicateLesson(lessonId: number, courseId: number): Promise<LessonFormState & { unverified?: number }> {
  const session = await requireSession();
  try {
    const res = await coreApiFetch<{ unverified_tasks: number }>(`/lessons/${lessonId}/duplicate`, {
      method: "POST",
      accessToken: session.accessToken,
      body: {},
    });
    revalidatePath(`/admin/courses/${courseId}`);
    revalidatePath(`/courses/${courseId}`);
    return { unverified: res.unverified_tasks };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось скопировать урок" };
  }
}

// publishLesson/unpublishLesson — открыть урок студентам или спрятать
// (POST /lessons/{id}/publish|unpublish). Задачи скрытого урока не входят в
// прогресс курса; переход в обе стороны свободен.
async function setLessonState(lessonId: number, courseId: number, action: "publish" | "unpublish"): Promise<LessonFormState> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/lessons/${lessonId}/${action}`, { method: "POST", accessToken: session.accessToken });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось изменить состояние урока" };
  }
  revalidatePath(`/admin/courses/${courseId}`);
  revalidatePath(`/courses/${courseId}`);
  return {};
}

export async function publishLesson(lessonId: number, courseId: number) {
  return setLessonState(lessonId, courseId, "publish");
}

export async function unpublishLesson(lessonId: number, courseId: number) {
  return setLessonState(lessonId, courseId, "unpublish");
}
