import { auth } from "@/auth";
import { fetchAvatarPreview } from "@/entities/avatar/server";
import { relayImage } from "../proxy";

// Предпросмотр конструктора (SVG): выбор и пояс из query, проверяет core-api.
export async function GET(req: Request) {
  const session = await auth();
  if (!session?.accessToken) return new Response(null, { status: 401 });
  const params = new URL(req.url).searchParams;
  const query: Record<string, string> = {};
  for (const key of ["background", "helmet", "lower", "crest"]) {
    query[key] = params.get(key) ?? "";
  }
  try {
    return relayImage(await fetchAvatarPreview(session.accessToken, query, req.headers.get("if-none-match")));
  } catch {
    return new Response(null, { status: 502 });
  }
}
