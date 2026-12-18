import { NextResponse } from "next/server";
import { auth } from "@/auth";
import { coreApiFetch, CoreApiError } from "@/shared/api";

// xterm.js в браузере открывает WebSocket к terminal-proxy напрямую, минуя
// Next.js-сервер (см. terminal-proxy.conf и резолв песочницы в core-api) —
// нативный WebSocket API не умеет проставлять заголовок Authorization, а
// access_token в адрес класть нельзя (попадёт в логи nginx и историю).
// Поэтому браузер получает здесь одноразовый тикет на 60 секунд: access_token
// остаётся только в httpOnly-cookie сессии Auth.js и уходит в core-api с
// сервера.
export async function GET() {
  const session = await auth();
  if (!session?.accessToken) {
    return NextResponse.json({ error: "нет активной сессии" }, { status: 401 });
  }
  try {
    const { ticket } = await coreApiFetch<{ ticket: string }>("/me/terminal-ticket", {
      method: "POST",
      accessToken: session.accessToken,
    });
    return NextResponse.json({ ticket });
  } catch (e) {
    const status = e instanceof CoreApiError ? e.status : 502;
    return NextResponse.json({ error: "не удалось получить тикет терминала" }, { status });
  }
}
