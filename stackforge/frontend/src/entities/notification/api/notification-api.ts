import "server-only";
import { coreApiFetch, coreApiStream, type Page } from "@/shared/api";
import type { Notification } from "../model/types";
import type { NotificationSettings } from "../model/settings";

export function listNotifications(accessToken: string, cursor?: string | number, limit?: number) {
  return coreApiFetch<Page<Notification>>("/me/notifications", {
    accessToken,
    query: { cursor, limit },
  });
}

export function getUnreadNotificationsCount(accessToken: string) {
  return coreApiFetch<{ count: number }>("/me/notifications/unread-count", { accessToken });
}

// Поток событий «список уведомлений изменился» (SSE, см. backend
// notifications/adapters/in/http, handleStream).
export function openNotificationsStream(accessToken: string, signal: AbortSignal) {
  return coreApiStream("/me/notifications/stream", accessToken, signal);
}

export function getNotificationSettings(accessToken: string) {
  return coreApiFetch<NotificationSettings>("/me/notification-settings", { accessToken });
}
