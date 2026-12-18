import { NextResponse } from "next/server";
import { auth } from "@/auth";
import { getUnreadNotificationsCount, listNotifications } from "@/entities/notification";

// NotificationsBell — клиентский компонент, поллит этот роут, чтобы
// обновлять и счётчик, и сам список без перезагрузки страницы. accessToken
// server-only (см. shared/api/core-api-client.ts) — достаётся здесь из
// сессии на сервере и никогда не уходит в браузер.
export async function GET() {
  const session = await auth();
  if (!session?.accessToken) {
    return NextResponse.json({ error: "нет активной сессии" }, { status: 401 });
  }
  try {
    const [page, { count }] = await Promise.all([
      listNotifications(session.accessToken),
      getUnreadNotificationsCount(session.accessToken),
    ]);
    return NextResponse.json({ items: page.items ?? [], unread_count: count });
  } catch {
    return NextResponse.json({ error: "не удалось получить уведомления" }, { status: 502 });
  }
}
