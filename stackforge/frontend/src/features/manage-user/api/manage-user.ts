"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface UserActionResult {
  error?: string;
}

// Действия админа над пользователем: ошибки core-api (нельзя заблокировать
// администратора и т.п.) показываем как есть.
async function call(path: string, method: "POST" | "DELETE", body?: unknown, fallback = "Не удалось выполнить действие") {
  const session = await requireSession();
  try {
    const data = await coreApiFetch<unknown>(path, { method, accessToken: session.accessToken, body });
    return { data };
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : fallback };
  }
}

function refresh(userId: number) {
  revalidatePath(`/admin/users/${userId}`);
  revalidatePath("/admin/users");
}

export async function blockUser(userId: number, reason: string): Promise<UserActionResult> {
  const res = await call(`/admin/users/${userId}/block`, "POST", { reason }, "Не удалось заблокировать");
  if (res.error) return { error: res.error };
  refresh(userId);
  return {};
}

export async function unblockUser(userId: number): Promise<UserActionResult> {
  const res = await call(`/admin/users/${userId}/block`, "DELETE", undefined, "Не удалось разблокировать");
  if (res.error) return { error: res.error };
  refresh(userId);
  return {};
}

export async function verifyUserEmail(userId: number): Promise<UserActionResult> {
  const res = await call(`/admin/users/${userId}/verify-email`, "POST", {}, "Не удалось подтвердить почту");
  if (res.error) return { error: res.error };
  refresh(userId);
  return {};
}

// Одноразовая ссылка сброса пароля; send_email дополнительно шлёт её на
// почту аккаунта (на стендах SMTP не настроен — тогда только ссылка).
export async function issueResetLink(userId: number, sendEmail: boolean): Promise<UserActionResult & { url?: string; emailed?: boolean }> {
  const res = await call(`/admin/users/${userId}/password-reset`, "POST", { send_email: sendEmail }, "Не удалось выписать ссылку");
  if (res.error) return { error: res.error };
  const data = res.data as { url: string; emailed: boolean };
  return { url: data.url, emailed: data.emailed };
}

export async function enrollUser(userId: number, courseId: number): Promise<UserActionResult> {
  const res = await call(`/admin/users/${userId}/enrollments`, "POST", { course_id: courseId }, "Не удалось записать на курс");
  if (res.error) return { error: res.error };
  refresh(userId);
  return {};
}

export async function unenrollUser(userId: number, courseId: number): Promise<UserActionResult> {
  const res = await call(`/admin/users/${userId}/enrollments/${courseId}`, "DELETE", undefined, "Не удалось снять запись");
  if (res.error) return { error: res.error };
  refresh(userId);
  return {};
}
