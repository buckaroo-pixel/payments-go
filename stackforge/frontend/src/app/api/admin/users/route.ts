import { NextResponse } from "next/server";
import { auth } from "@/auth";
import { CoreApiError } from "@/shared/api";
import { searchUsers, type UserRole } from "@/entities/user";

const ROLES: readonly UserRole[] = ["student", "teacher", "admin"];

// Пикер пользователей (features/manage-group) — клиентский компонент;
// accessToken server-only, поэтому запрос к core-api идёт отсюда (тот же
// приём, что у глобального поиска). Роль admin проверяет сам core-api.
export async function GET(req: Request) {
  const session = await auth();
  if (!session?.accessToken) {
    return NextResponse.json({ error: "нет активной сессии" }, { status: 401 });
  }
  const params = new URL(req.url).searchParams;
  const rawRole = params.get("role") ?? "";
  const role = ROLES.find((r) => r === rawRole);
  try {
    return NextResponse.json(await searchUsers(session.accessToken, params.get("q") ?? "", role));
  } catch (err) {
    if (err instanceof CoreApiError) {
      return NextResponse.json({ error: err.message }, { status: err.status });
    }
    return NextResponse.json({ error: "поиск пользователей недоступен" }, { status: 502 });
  }
}
