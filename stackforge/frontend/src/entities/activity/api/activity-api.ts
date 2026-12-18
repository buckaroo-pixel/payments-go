import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { ActivityCalendar, ActivityEntry } from "../model/types";

export function listMyActivity(accessToken: string, limit?: number) {
  return coreApiFetch<Page<ActivityEntry>>("/me/activity", { accessToken, query: { limit } });
}

export function getMyStreak(accessToken: string) {
  return coreApiFetch<{ days: number }>("/me/activity/streak", { accessToken });
}

export function getMyPracticeStrip(accessToken: string) {
  return coreApiFetch<{ days: boolean[] }>("/me/activity/practice-strip", { accessToken });
}

// date (ГГГГ-ММ-ДД, день по UTC) — только события этого дня: клик по клетке
// календаря профиля.
export function listUserActivity(accessToken: string, userId: number, limit?: number, date?: string) {
  return coreApiFetch<Page<ActivityEntry>>(`/users/${userId}/activity`, { accessToken, query: { limit, date } });
}

export function getUserActivityCalendar(accessToken: string, userId: number, year?: number) {
  return coreApiFetch<ActivityCalendar>(`/users/${userId}/activity/calendar`, { accessToken, query: { year } });
}
