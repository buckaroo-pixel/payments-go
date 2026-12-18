"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface ScheduleItem {
  lesson_id: number;
  // ISO-время в UTC или null (не задано); хотя бы одно из двух у записи.
  opens_at: string | null;
  due_at: string | null;
}

export interface SaveScheduleState {
  error?: string;
}

// saveSchedule — расписание потока целиком (PUT /groups/{id}/schedule): уроки, которых
// нет в items или у которых нет дат, остаются без расписания. Расписание — подсказки,
// доступ к урокам не меняет.
export async function saveSchedule(groupId: number, items: ScheduleItem[]): Promise<SaveScheduleState> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/groups/${groupId}/schedule`, { method: "PUT", accessToken: session.accessToken, body: { items } });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось сохранить расписание" };
  }
  revalidatePath(`/groups/${groupId}/schedule`);
  revalidatePath(`/groups/${groupId}/journal`);
  revalidatePath(`/groups/${groupId}/analytics`);
  return {};
}
