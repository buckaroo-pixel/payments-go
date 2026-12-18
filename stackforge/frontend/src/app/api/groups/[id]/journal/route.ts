import { NextResponse } from "next/server";
import { auth } from "@/auth";
import { coreApiRaw } from "@/shared/api";

// Ведомость потока (CSV) — скачивается браузером, а core-api наружу не
// опубликован: файл идёт через этот прокси как есть, с заголовками
// core-api (имя файла, кодировка). ?tz= — пояс браузера для дат зачёта.
export async function GET(req: Request, { params }: { params: Promise<{ id: string }> }) {
  const session = await auth();
  if (!session?.accessToken) {
    return NextResponse.json({ error: "нет активной сессии" }, { status: 401 });
  }
  const { id } = await params;
  if (!/^\d+$/.test(id)) return new Response(null, { status: 404 });
  const tz = new URL(req.url).searchParams.get("tz") ?? undefined;
  const res = await coreApiRaw(`/groups/${id}/journal.csv`, { accessToken: session.accessToken, query: { tz } });
  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { error?: string } | null;
    return NextResponse.json({ error: body?.error ?? "ведомость недоступна" }, { status: res.status });
  }
  return new Response(res.body, {
    headers: {
      "Content-Type": res.headers.get("Content-Type") ?? "text/csv; charset=utf-8",
      "Content-Disposition": res.headers.get("Content-Disposition") ?? 'attachment; filename="vedomost.csv"',
      "Cache-Control": "no-store",
    },
  });
}
