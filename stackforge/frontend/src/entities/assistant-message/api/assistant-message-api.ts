import "server-only";
import { coreApiFetch, coreApiStreamPost, type Page } from "@/shared/api";
import type { AssistantMessage } from "../model/types";

export function listAssistantMessages(accessToken: string, threadId: number, cursor?: string | number, limit?: number) {
  return coreApiFetch<Page<AssistantMessage>>(`/assistant/threads/${threadId}/messages`, {
    accessToken,
    query: { cursor, limit },
  });
}

// Поток ответа Stacky (SSE: delta/done/error, см. backend
// assistant/adapters/in/http/stream.go) — POST, не GET, поэтому прокси
// (route handler) не может использовать EventSource и делает обычный
// fetch, отдавая тело браузеру как есть.
// Тело — один из трёх режимов: новое сообщение (text), правка вопроса
// (text + edit_message_id) или ответ заново (regenerate).
export interface StreamAssistantBody {
  text?: string;
  edit_message_id?: number;
  regenerate?: boolean;
}

export function streamAssistantMessage(
  accessToken: string,
  threadId: number,
  body: StreamAssistantBody,
  signal: AbortSignal,
) {
  return coreApiStreamPost(`/assistant/threads/${threadId}/messages`, accessToken, JSON.stringify(body), signal);
}
