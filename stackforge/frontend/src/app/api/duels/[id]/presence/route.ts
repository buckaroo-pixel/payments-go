import { NextResponse } from "next/server";
import { auth } from "@/auth";
import { coreApiFetch, CoreApiError } from "@/shared/api";

export async function POST(request: Request, { params }: { params: Promise<{ id: string }> }) {
  const session = await auth();
  if (!session?.accessToken) {
    return NextResponse.json({ error: "нет активной сессии" }, { status: 401 });
  }
  const { id } = await params;
  const body = await request.json().catch(() => ({ present: true }));
  try {
    await coreApiFetch<void>(`/duels/${id}/presence`, {
      method: "POST",
      accessToken: session.accessToken,
      body: { present: body?.present !== false },
    });
    return new Response(null, { status: 204 });
  } catch (error) {
    const status = error instanceof CoreApiError ? error.status : 502;
    return NextResponse.json({ error: "heartbeat дуэли недоступен" }, { status });
  }
}
