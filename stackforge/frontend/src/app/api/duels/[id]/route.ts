import { NextResponse } from "next/server";
import { auth } from "@/auth";
import { getDuel } from "@/entities/duel";

// DuelRace (widgets/duel-room) поллит этот роут во время активной гонки,
// чтобы заметить победу соперника без перезагрузки страницы — тот же приём,
// что и у NotificationsBell: accessToken server-only, клиенту доступен
// только через собственный route handler.
export async function GET(_req: Request, { params }: { params: Promise<{ id: string }> }) {
  const session = await auth();
  if (!session?.accessToken) {
    return NextResponse.json({ error: "нет активной сессии" }, { status: 401 });
  }
  const { id } = await params;
  try {
    const duel = await getDuel(session.accessToken, id);
    return NextResponse.json(duel);
  } catch {
    return NextResponse.json({ error: "не удалось получить дуэль" }, { status: 502 });
  }
}
