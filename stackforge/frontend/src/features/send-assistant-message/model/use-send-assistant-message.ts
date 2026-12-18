"use client";

import { useCallback, useRef, useState } from "react";
import type { AssistantStep } from "@/entities/assistant-message";

// Что отправляем: новое сообщение, правку вопроса (editMessageId) или
// ответ заново (regenerate).
export interface SendPayload {
  text?: string;
  editMessageId?: number;
  regenerate?: boolean;
}

// id, под которыми сервер сохранил вопрос и ответ хода.
export interface TurnIds {
  userMessageId: number;
  assistantMessageId: number;
}

interface SendOptions {
  onDelta: (chunk: string) => void;
  // Агент начал вызов инструмента (id, имя, подпись) и закончил его (шаг с
  // итогом и карточками) — события step_start / step_done.
  onStepStart?: (step: { id: string; name: string; label: string }) => void;
  onStepDone?: (step: AssistantStep) => void;
  onDone: (ids: TurnIds | null) => void;
  onError: (message: string) => void;
}

// Стримит ответ Stacky: обычный fetch + чтение ReadableStream, не
// EventSource (EventSource умеет только GET, а здесь нужно отправить текст
// сообщения POST'ом) — SSE-кадры (event:/data:, разделённые пустой
// строкой) разбираются вручную. См. прокси
// app/api/assistant/threads/[id]/messages/route.ts и backend
// assistant/adapters/in/http/stream.go (события delta/step_start/step_done/done/error).
export function useSendAssistantMessage(threadId: number) {
  const [pending, setPending] = useState(false);
  const abortRef = useRef<AbortController | null>(null);

  const send = useCallback(
    async (payload: SendPayload, { onDelta, onStepStart, onStepDone, onDone, onError }: SendOptions) => {
      const controller = new AbortController();
      abortRef.current = controller;
      setPending(true);
      try {
        const res = await fetch(`/api/assistant/threads/${threadId}/messages`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            text: payload.text,
            edit_message_id: payload.editMessageId,
            regenerate: payload.regenerate,
          }),
          signal: controller.signal,
        });
        if (!res.ok || !res.body) {
          onError((await res.text().catch(() => "")) || "Stacky недоступен");
          return;
        }

        const reader = res.body.getReader();
        const decoder = new TextDecoder();
        let buffer = "";
        let finished = false;
        while (!finished) {
          const { value, done } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });

          let sep = buffer.indexOf("\n\n");
          while (sep !== -1) {
            const frame = buffer.slice(0, sep);
            buffer = buffer.slice(sep + 2);
            finished = handleFrame(frame, { onDelta, onStepStart, onStepDone, onDone, onError }) || finished;
            sep = buffer.indexOf("\n\n");
          }
        }
      } catch (err) {
        if ((err as Error).name !== "AbortError") {
          onError(err instanceof Error ? err.message : "Stacky не ответил");
        }
      } finally {
        setPending(false);
        abortRef.current = null;
      }
    },
    [threadId],
  );

  const cancel = useCallback(() => abortRef.current?.abort(), []);

  return { send, cancel, pending };
}

// handleFrame — один SSE-кадр; возвращает true, если поток закончен
// (done/error — после них других кадров не будет).
function handleFrame(frame: string, { onDelta, onStepStart, onStepDone, onDone, onError }: SendOptions): boolean {
  let event: string | undefined;
  const dataLines: string[] = [];
  for (const line of frame.split("\n")) {
    if (line.startsWith("event: ")) event = line.slice("event: ".length);
    else if (line.startsWith("data: ")) dataLines.push(line.slice("data: ".length));
  }
  const data = dataLines.join("\n");

  switch (event) {
    case "delta":
      try {
        onDelta((JSON.parse(data) as { text: string }).text);
      } catch {
        // кадр не разобрался — пропускаем, следующий может быть валидным
      }
      return false;
    case "step_start":
      try {
        onStepStart?.(JSON.parse(data) as { id: string; name: string; label: string });
      } catch {
        // кадр не разобрался — пропускаем
      }
      return false;
    case "step_done":
      try {
        onStepDone?.(JSON.parse(data) as AssistantStep);
      } catch {
        // кадр не разобрался — пропускаем
      }
      return false;
    case "done": {
      let ids: TurnIds | null = null;
      try {
        const d = JSON.parse(data) as { user_message_id?: number; assistant_message_id?: number };
        if (d.user_message_id && d.assistant_message_id) {
          ids = { userMessageId: d.user_message_id, assistantMessageId: d.assistant_message_id };
        }
      } catch {
        // done без id — клиент останется с локальными id
      }
      onDone(ids);
      return true;
    }
    case "error":
      try {
        onError((JSON.parse(data) as { error: string }).error);
      } catch {
        onError("Stacky не ответил");
      }
      return true;
    default:
      return false;
  }
}
