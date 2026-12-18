import { auth } from "@/auth";
import { streamAssistantMessage, type StreamAssistantBody } from "@/entities/assistant-message";

// Прокси потокового ответа Stacky: POST, не GET (отправляем текст
// сообщения), поэтому браузер не может использовать EventSource и сам
// делает fetch + читает тело как ReadableStream (см.
// features/send-assistant-message). accessToken server-only — прокси
// нужен по той же причине, что и у /api/notifications/stream.
export async function POST(request: Request, { params }: { params: Promise<{ id: string }> }) {
  const session = await auth();
  if (!session?.accessToken) {
    return new Response("нет активной сессии", { status: 401 });
  }

  const { id } = await params;
  const threadId = Number(id);
  if (!Number.isInteger(threadId)) {
    return new Response("невалидный id треда", { status: 400 });
  }

  const payload = await request.json().catch(() => null);
  const regenerate = payload?.regenerate === true;
  const editId = Number.isInteger(payload?.edit_message_id) && payload.edit_message_id > 0 ? payload.edit_message_id : 0;
  const text = typeof payload?.text === "string" ? payload.text : "";
  if (!regenerate && !text.trim()) {
    return new Response("сообщение не может быть пустым", { status: 400 });
  }
  const body: StreamAssistantBody = regenerate
    ? { regenerate: true }
    : editId
      ? { text, edit_message_id: editId }
      : { text };

  let upstream: Response;
  try {
    upstream = await streamAssistantMessage(session.accessToken, threadId, body, request.signal);
  } catch {
    return new Response("Stacky недоступен", { status: 502 });
  }
  if (!upstream.ok) {
    const message = await upstream.text().catch(() => "");
    return new Response(message || "Stacky недоступен", { status: upstream.status });
  }
  if (!upstream.body) {
    return new Response("Stacky недоступен", { status: 502 });
  }

  return new Response(upstream.body, {
    headers: {
      "Content-Type": "text/event-stream",
      "Cache-Control": "no-cache, no-transform",
      "X-Accel-Buffering": "no",
    },
  });
}
