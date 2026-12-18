import { NextResponse } from "next/server";
import { auth } from "@/auth";
import { CoreApiError } from "@/shared/api";
import { searchStudents } from "@/entities/user";

// Пикер студентов (features/manage-group, добавление в поток) для
// преподавателя и админа — токен server-only, поэтому через этот роут.
// Роль teacher/admin проверяет core-api.
export async function GET(req: Request) {
  const session = await auth();
  if (!session?.accessToken) {
    return NextResponse.json({ error: "нет активной сессии" }, { status: 401 });
  }
  const q = new URL(req.url).searchParams.get("q") ?? "";
  try {
    return NextResponse.json(await searchStudents(session.accessToken, q));
  } catch (err) {
    if (err instanceof CoreApiError) {
      return NextResponse.json({ error: err.message }, { status: err.status });
    }
    return NextResponse.json({ error: "поиск студентов недоступен" }, { status: 502 });
  }
}
