import { NextResponse } from "next/server";
import { auth } from "@/auth";
import { coreApiFetch, CoreApiError } from "@/shared/api";

// Импорт курса из файла экспорта: server action упёрлась бы в лимит тела в
// 1 МБ, а курс с тест-кейсами бывает больше (core-api принимает до 16 МиБ).
// Тело — документ экспорта и необязательный override {title, slug}; роль admin
// проверяет core-api.
export async function POST(req: Request) {
  const session = await auth();
  if (!session?.accessToken) {
    return NextResponse.json({ error: "нет активной сессии" }, { status: 401 });
  }
  let body: unknown;
  try {
    body = await req.json();
  } catch {
    return NextResponse.json({ error: "файл не похож на экспорт курса: невалидный JSON" }, { status: 400 });
  }
  try {
    const created = await coreApiFetch<unknown>("/courses/import", { method: "POST", accessToken: session.accessToken, body });
    return NextResponse.json(created, { status: 201 });
  } catch (err) {
    if (err instanceof CoreApiError) {
      return NextResponse.json({ error: err.message }, { status: err.status });
    }
    return NextResponse.json({ error: "импорт недоступен" }, { status: 502 });
  }
}
