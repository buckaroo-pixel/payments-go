import "server-only";

// Отдаёт браузеру картинку core-api как есть: тело, ETag и Cache-Control;
// 304 — без тела. Ошибка core-api — пустой ответ с тем же статусом (img
// просто не нарисуется, под ним фон-заглушка bg-muted).
export function relayImage(upstream: Response): Response {
  const headers = new Headers();
  for (const name of ["Content-Type", "ETag", "Cache-Control"]) {
    const value = upstream.headers.get(name);
    if (value) headers.set(name, value);
  }
  if (upstream.status === 304) return new Response(null, { status: 304, headers });
  if (!upstream.ok) return new Response(null, { status: upstream.status });
  return new Response(upstream.body, { status: 200, headers });
}
