import { coreApiRaw } from "@/shared/api";
import { relayImage } from "../../avatars/proxy";

// Аватар Stacky (SVG) — статичная картинка без пользовательских данных:
// прокси к core-api без токена (эндпоинт публичный, см. backend
// assistant/adapters/in/http/avatar.go). Тот же relayImage, что у реальных
// пользовательских аватаров (app/api/avatars/*) — ETag/Cache-Control как есть.
export async function GET(req: Request) {
  try {
    return relayImage(await coreApiRaw("/assistant/avatar.svg", { ifNoneMatch: req.headers.get("if-none-match") }));
  } catch {
    return new Response(null, { status: 502 });
  }
}
