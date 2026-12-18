import { NextResponse } from "next/server";
import { auth } from "@/auth";
import { searchCatalog } from "@/entities/search";

// GlobalSearch — клиентский компонент; accessToken server-only, поэтому
// запрос к core-api идёт отсюда (тот же приём, что у счётчика уведомлений).
export async function GET(req: Request) {
  const session = await auth();
  if (!session?.accessToken) {
    return NextResponse.json({ error: "нет активной сессии" }, { status: 401 });
  }
  const q = new URL(req.url).searchParams.get("q") ?? "";
  try {
    return NextResponse.json(await searchCatalog(session.accessToken, q));
  } catch {
    return NextResponse.json({ error: "поиск недоступен" }, { status: 502 });
  }
}
