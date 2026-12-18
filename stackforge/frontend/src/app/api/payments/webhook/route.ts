// Webhook платёжного провайдера. core-api наружу не опубликован, а провайдер шлёт
// уведомления на публичный адрес сайта, поэтому этот маршрут просто передаёт запрос
// дальше как есть: тело байт в байт (подпись считается по нему) и заголовки
// провайдера (подпись обычно в них). Входа здесь нет — доверие по подписи, которую
// проверяет core-api; маршрут исключён из proxy.ts.
export const dynamic = "force-dynamic";

// Заголовки, которые не пересылаем: их выставляет сам fetch или они про соединение.
const SKIP = new Set(["host", "connection", "content-length", "transfer-encoding", "accept-encoding"]);

export async function POST(req: Request) {
  const base = process.env.CORE_API_URL;
  if (!base) return new Response("не настроен адрес core-api", { status: 500 });

  const headers = new Headers();
  req.headers.forEach((value, key) => {
    if (!SKIP.has(key.toLowerCase())) headers.set(key, value);
  });
  const res = await fetch(new URL("/payments/webhook", base), { method: "POST", headers, body: await req.arrayBuffer(), cache: "no-store" });
  return new Response(await res.text(), { status: res.status, headers: { "Content-Type": res.headers.get("Content-Type") ?? "application/json" } });
}
