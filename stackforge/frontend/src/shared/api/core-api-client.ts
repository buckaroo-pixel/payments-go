import "server-only";
import { headers as requestHeaders } from "next/headers";

// Низкоуровневый транспорт к core-api — без доменных типов (те живут в
// entities/*/api). Только сервер (Server Components/Actions/Route
// Handlers): CORE_API_URL смотрит на внутренний адрес контейнера
// (http://core-api:8080, порт наружу не публикуется), "server-only" не даёт
// этому модулю случайно попасть в клиентский бандл.

// CoreApiError оборачивает {"error": "..."} — единый конверт ошибок
// core-api (см. backend/core-api/internal/httpapi/errors.go).
export class CoreApiError extends Error {
  constructor(
    message: string,
    public readonly status: number,
  ) {
    super(message);
    this.name = "CoreApiError";
  }
}

// Page — общий конверт страницы. Курсор обычно число (id последней строки,
// keyset); у списков, отсортированных не по id (каталог миссий), —
// непрозрачная строка: её передают обратно как есть, не разбирая.
export interface Page<T, C extends number | string = number> {
  items: T[];
  limit: number;
  next_cursor?: C;
  total_count: number;
}

interface RequestOptions {
  accessToken?: string;
  method?: "GET" | "POST" | "PATCH" | "PUT" | "DELETE";
  body?: unknown;
  query?: Record<string, string | number | undefined>;
  // Next 16 по умолчанию не кэширует fetch — кэш/ревалидацию включаем явно
  // там, где это осмысленно (см. node_modules/next/dist/docs/01-app/
  // 03-api-reference/functions/fetch.md).
  cache?: RequestCache;
  revalidate?: number | false;
}

function buildURL(path: string, query?: RequestOptions["query"]): string {
  const base = process.env.CORE_API_URL;
  if (!base) {
    throw new Error("переменная окружения CORE_API_URL обязательна");
  }
  const url = new URL(path, base);
  if (query) {
    for (const [key, value] of Object.entries(query)) {
      if (value !== undefined) url.searchParams.set(key, String(value));
    }
  }
  return url.toString();
}

// clientIP — адрес браузера, пришедший к Next от внешнего прокси. Все
// запросы к core-api идут с одного IP контейнера web; без этого заголовка
// лимит core-api "N запросов в минуту с IP" был бы общим на всех
// пользователей сразу и исчерпывался несколькими людьми (429 → упавший
// серверный рендер → React #441). core-api наружу не опубликован, ходят в
// него только наши контейнеры, поэтому заголовку можно верить (chi RealIP).
async function clientIP(): Promise<string | null> {
  try {
    const h = await requestHeaders();
    return h.get("x-forwarded-for")?.split(",")[0]?.trim() || h.get("x-real-ip");
  } catch {
    // Вне HTTP-запроса (сборка, пререндер) заголовков нет.
    return null;
  }
}

export async function coreApiFetch<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { accessToken, method = "GET", body, query, cache, revalidate } = options;

  const headers: Record<string, string> = {};
  if (accessToken) headers.Authorization = `Bearer ${accessToken}`;
  const ip = await clientIP();
  if (ip) headers["X-Forwarded-For"] = ip;
  if (body !== undefined) headers["Content-Type"] = "application/json";

  const res = await fetch(buildURL(path, query), {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
    cache,
    next: revalidate !== undefined ? { revalidate } : undefined,
  });

  if (res.status === 204) {
    return undefined as T;
  }

  const text = await res.text();
  const data = text ? JSON.parse(text) : undefined;

  if (!res.ok) {
    const message =
      (data && typeof data === "object" && "error" in data ? String(data.error) : undefined) ??
      `core-api ответил ${res.status}`;
    throw new CoreApiError(message, res.status);
  }

  return data as T;
}

// coreApiStream — сырой потоковый ответ core-api (Server-Sent Events) без
// разбора тела: route handler отдаёт его браузеру как есть. signal —
// сигнал отмены входящего запроса, чтобы с закрытием вкладки закрывался и
// поток к core-api.
export async function coreApiStream(path: string, accessToken: string, signal: AbortSignal): Promise<Response> {
  const headers: Record<string, string> = { Authorization: `Bearer ${accessToken}`, Accept: "text/event-stream" };
  const ip = await clientIP();
  if (ip) headers["X-Forwarded-For"] = ip;
  return fetch(buildURL(path), { headers, signal, cache: "no-store" });
}

// coreApiStreamPost — то же самое, но POST с телом (отправка сообщения
// Stacky): EventSource умеет только GET, а здесь браузеру нужно отправить
// текст и получить потоковый ответ, поэтому прокси делает обычный fetch и
// отдаёт тело как есть.
export async function coreApiStreamPost(path: string, accessToken: string, body: string, signal: AbortSignal): Promise<Response> {
  const headers: Record<string, string> = {
    Authorization: `Bearer ${accessToken}`,
    Accept: "text/event-stream",
    "Content-Type": "application/json",
  };
  const ip = await clientIP();
  if (ip) headers["X-Forwarded-For"] = ip;
  return fetch(buildURL(path), { method: "POST", headers, body, signal, cache: "no-store" });
}

// coreApiRaw — сырой ответ core-api без разбора тела (картинки аватаров):
// route handler отдаёт его браузеру как есть, вместе с ETag/Cache-Control.
// ifNoneMatch — условный запрос браузера, core-api отвечает 304. accessToken
// не нужен для публичных картинок без пользовательских данных (аватар
// Stacky — один на всех, эндпоинт без authSvc.Middleware).
export async function coreApiRaw(
  path: string,
  options: { accessToken?: string; query?: RequestOptions["query"]; ifNoneMatch?: string | null },
): Promise<Response> {
  const headers: Record<string, string> = {};
  if (options.accessToken) headers.Authorization = `Bearer ${options.accessToken}`;
  if (options.ifNoneMatch) headers["If-None-Match"] = options.ifNoneMatch;
  const ip = await clientIP();
  if (ip) headers["X-Forwarded-For"] = ip;
  return fetch(buildURL(path, options.query), { headers, cache: "no-store" });
}
