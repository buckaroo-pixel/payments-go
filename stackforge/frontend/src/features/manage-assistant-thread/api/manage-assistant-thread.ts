"use server";

import { revalidatePath } from "next/cache";
import { requireSession } from "@/shared/session";
import {
  createAssistantThread,
  renameAssistantThread,
  deleteAssistantThread,
  deleteAssistantThreads,
  setAssistantThreadPinned,
  setAssistantThreadsPinned,
} from "@/entities/assistant-thread";

export interface AssistantThreadActionResult {
  error?: string;
}

// Создание треда с пустого экрана (первое сообщение создаёт чат): не
// редиректит — клиент должен сначала положить текст первого сообщения и только потом
// перейти в тред.
export async function startThreadAction(): Promise<{ id?: number; error?: string }> {
  const session = await requireSession();
  try {
    const thread = await createAssistantThread(session.accessToken);
    revalidatePath("/stacky", "layout");
    return { id: thread.id };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось создать чат" };
  }
}

// Переименование и удаление НЕ дёргают revalidatePath/redirect — список
// тредов обновляется локально, оптимистично, в widgets/stacky-threads-list
// (клиентское состояние), без лишнего обращения к серверу за всей рейкой и
// без побочного перехода на другой экран.
export async function renameThreadAction(threadId: number, title: string): Promise<AssistantThreadActionResult> {
  const trimmed = title.trim();
  if (!trimmed) return { error: "название не может быть пустым" };
  const session = await requireSession();
  try {
    await renameAssistantThread(session.accessToken, threadId, trimmed);
    return {};
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось переименовать чат" };
  }
}

export async function setThreadPinnedAction(threadId: number, pinned: boolean): Promise<AssistantThreadActionResult> {
  const session = await requireSession();
  try {
    await setAssistantThreadPinned(session.accessToken, threadId, pinned);
    return {};
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось изменить закрепление" };
  }
}

export async function deleteThreadAction(threadId: number): Promise<AssistantThreadActionResult> {
  const session = await requireSession();
  try {
    await deleteAssistantThread(session.accessToken, threadId);
    return {};
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось удалить чат" };
  }
}

// Массовое удаление одним запросом (POST /assistant/threads/delete): сервер
// возвращает id реально удалённых, список убирает только их.
export async function deleteThreadsAction(
  threadIds: number[],
): Promise<{ deleted: number[]; error?: string }> {
  const session = await requireSession();
  try {
    const { deleted } = await deleteAssistantThreads(session.accessToken, threadIds);
    const failed = threadIds.length - deleted.length;
    return failed > 0 ? { deleted, error: `не удалось удалить чатов: ${failed}` } : { deleted };
  } catch (err) {
    return { deleted: [], error: err instanceof Error ? err.message : "не удалось удалить чаты" };
  }
}

// Массовое закрепление/открепление одним запросом (PUT /assistant/threads/pin).
export async function setThreadsPinnedAction(
  threadIds: number[],
  pinned: boolean,
): Promise<{ changed: number[]; error?: string }> {
  const session = await requireSession();
  try {
    const { changed } = await setAssistantThreadsPinned(session.accessToken, threadIds, pinned);
    const failed = threadIds.length - changed.length;
    return failed > 0 ? { changed, error: `не удалось изменить чатов: ${failed}` } : { changed };
  } catch (err) {
    return { changed: [], error: err instanceof Error ? err.message : "не удалось изменить закрепление" };
  }
}
