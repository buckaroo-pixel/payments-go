"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

// "/" + type "layout" — колокольчик живёт в SiteHeader, который рендерится
// корневым layout на каждой странице, поэтому ревалидировать нужно весь
// корневой сегмент, а не конкретный путь.

export async function markNotificationRead(id: number): Promise<void> {
  const session = await requireSession();
  await coreApiFetch(`/me/notifications/${id}/read`, { method: "PATCH", accessToken: session.accessToken });
  revalidatePath("/", "layout");
}

export async function markAllNotificationsRead(): Promise<void> {
  const session = await requireSession();
  await coreApiFetch("/me/notifications/read-all", { method: "POST", accessToken: session.accessToken });
  revalidatePath("/", "layout");
}

/** Режим почты: письма сразу или дайджест раз в день; пояс определяет «утро» дайджеста. */
export async function saveEmailModeAction(mode: "instant" | "daily", timezone: string): Promise<{ error?: string }> {
  const session = await requireSession();
  try {
    await coreApiFetch("/me/notification-settings", {
      method: "PUT",
      accessToken: session.accessToken,
      body: { email_mode: mode, timezone, settings: [] },
    });
    return {};
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "не удалось сохранить настройку" };
  }
}

/** Сохранить каналы одной категории; ответ — итоговое состояние (повтор ничего не меняет). */
export async function saveNotificationChannelsAction(category: string, channels: { in_app: boolean; email: boolean }): Promise<{ error?: string }> {
  const session = await requireSession();
  try {
    await coreApiFetch("/me/notification-settings", {
      method: "PUT",
      accessToken: session.accessToken,
      body: { settings: [{ category, ...channels }] },
    });
    return {};
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "не удалось сохранить настройку" };
  }
}
