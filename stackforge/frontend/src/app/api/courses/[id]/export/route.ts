import { NextResponse } from "next/server";
import { auth } from "@/auth";
import { coreApiRaw } from "@/shared/api";

// Экспорт курса (JSON) — скачивается браузером, а core-api наружу не
// опубликован: файл идёт через этот прокси как есть, с заголовками core-api
// (имя файла). Роль admin проверяет сам core-api.
export async function GET(_req: Request, { params }: { params: Promise<{ id: string }> }) {
  const session = await auth();
  if (!session?.accessToken) {
    return NextResponse.json({ error: "нет активной сессии" }, { status: 401 });
  }
  const { id } = await params;
  if (!/^\d+$/.test(id)) return new Response(null, { status: 404 });
  const res = await coreApiRaw(`/courses/${id}/export`, { accessToken: session.accessToken });
  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { error?: string } | null;
    return NextResponse.json({ error: body?.error ?? "экспорт недоступен" }, { status: res.status });
  }
  return new Response(res.body, {
    headers: {
      "Content-Type": "application/json; charset=utf-8",
      "Content-Disposition": res.headers.get("Content-Disposition") ?? 'attachment; filename="course.json"',
      "Cache-Control": "no-store",
    },
  });
}
