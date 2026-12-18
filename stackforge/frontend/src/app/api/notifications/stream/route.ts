import { auth } from "@/auth";
import { openNotificationsStream } from "@/entities/notification";

// Прокси SSE-потока core-api для колокольчика: accessToken server-only,
// поэтому браузер подключается сюда, а не в core-api напрямую. Тело
// отдаётся как есть, без разбора. core-api сам закрывает поток раньше
// истечения токена — EventSource переподключается, и здесь из сессии
// берётся уже свежий токен.
export async function GET(request: Request) {
  const session = await auth();
  if (!session?.accessToken) {
    return new Response("нет активной сессии", { status: 401 });
  }
  let upstream: Response;
  try {
    upstream = await openNotificationsStream(session.accessToken, request.signal);
  } catch {
    return new Response("поток уведомлений недоступен", { status: 502 });
  }
  if (!upstream.ok || !upstream.body) {
    return new Response("поток уведомлений недоступен", { status: 502 });
  }
  return new Response(upstream.body, {
    headers: {
      "Content-Type": "text/event-stream",
      "Cache-Control": "no-cache, no-transform",
      // Внешний nginx иначе копит ответ в буфере, и события приходят пачкой.
      "X-Accel-Buffering": "no",
    },
  });
}
