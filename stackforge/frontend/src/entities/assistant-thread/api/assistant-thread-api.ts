import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { AssistantThread } from "../model/types";

export function listAssistantThreads(accessToken: string, cursor?: string | number, limit?: number) {
  return coreApiFetch<Page<AssistantThread>>("/assistant/threads", {
    accessToken,
    query: { cursor, limit },
  });
}

export function createAssistantThread(accessToken: string) {
  return coreApiFetch<AssistantThread>("/assistant/threads", { method: "POST", accessToken });
}

export function renameAssistantThread(accessToken: string, threadId: number, title: string) {
  return coreApiFetch<void>(`/assistant/threads/${threadId}`, {
    method: "PATCH",
    accessToken,
    body: { title },
  });
}

// PUT итогового состояния закрепления (не переключатель — повтор безопасен).
export function setAssistantThreadPinned(accessToken: string, threadId: number, pinned: boolean) {
  return coreApiFetch<void>(`/assistant/threads/${threadId}/pin`, {
    method: "PUT",
    accessToken,
    body: { pinned },
  });
}

// Массовое закрепление/открепление одним запросом: сервер возвращает id
// реально затронутых.
export function setAssistantThreadsPinned(accessToken: string, ids: number[], pinned: boolean) {
  return coreApiFetch<{ changed: number[] }>("/assistant/threads/pin", {
    method: "PUT",
    accessToken,
    body: { ids, pinned },
  });
}

export function deleteAssistantThreads(accessToken: string, ids: number[]) {
  return coreApiFetch<{ deleted: number[] }>("/assistant/threads/delete", {
    method: "POST",
    accessToken,
    body: { ids },
  });
}

export function deleteAssistantThread(accessToken: string, threadId: number) {
  return coreApiFetch<void>(`/assistant/threads/${threadId}`, { method: "DELETE", accessToken });
}
