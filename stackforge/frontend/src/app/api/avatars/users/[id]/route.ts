import { auth } from "@/auth";
import { fetchUserAvatar } from "@/entities/avatar/server";
import { relayImage } from "../../proxy";

// Аватар пользователя (SVG) — прокси к core-api с токеном из сессии.
export async function GET(req: Request, { params }: { params: Promise<{ id: string }> }) {
  const session = await auth();
  if (!session?.accessToken) return new Response(null, { status: 401 });
  const { id } = await params;
  if (!/^\d+$/.test(id)) return new Response(null, { status: 404 });
  try {
    return relayImage(await fetchUserAvatar(session.accessToken, id, req.headers.get("if-none-match")));
  } catch {
    return new Response(null, { status: 502 });
  }
}
