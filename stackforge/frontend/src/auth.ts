import NextAuth, { CredentialsSignin } from "next-auth";
import Credentials from "next-auth/providers/credentials";
import { LOGIN_THROTTLED_CODE } from "@/shared/lib/login-throttled";

// LoginThrottledError — core-api ответил 429: пауза после неудачных попыток
// входа (или лимит по адресу). Код уходит в signIn() и показывается форме, чтобы
// человек видел «подождите», а не думал, что пароль неверный.
export class LoginThrottledError extends CredentialsSignin {
  code = LOGIN_THROTTLED_CODE;
}

// Обновляем access_token заранее, а не по факту истечения — иначе первый
// запрос к core-api после протухания токена гарантированно словит 401.
const REFRESH_SKEW_MS = 10_000;

interface TokenResponse {
  access_token: string;
  refresh_token: string;
  expires_at: number;
  roles: string[];
}

async function refreshAccessToken(refreshToken: string): Promise<TokenResponse> {
  const res = await fetch(`${process.env.CORE_API_URL}/auth/refresh`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ refresh_token: refreshToken }),
  });
  if (!res.ok) {
    throw new Error(`обновление токена: ${res.status}`);
  }
  return res.json() as Promise<TokenResponse>;
}

// updateSession (unstable_update Auth.js) — серверная замена токенов текущей
// сессии без повторного входа: смена пароля отзывает все refresh-токены, и
// core-api выдаёт этой сессии новую пару (см. features/change-password).
export const { handlers, auth, signIn, signOut, unstable_update: updateSession } = NextAuth({
  providers: [
    Credentials({
      credentials: { login: {}, password: {} },
      // Свой логин, без внешнего IdP — пароль
      // транзитом проходит через сервер Next.js на core-api, который сам
      // проверяет bcrypt-хеш и выпускает пару access/refresh-токенов.
      async authorize(credentials, request) {
        // login — email или никнейм, core-api различает их по '@' (см.
        // backend users query.GetByLogin).
        const login = credentials?.login;
        const password = credentials?.password;
        if (typeof login !== "string" || typeof password !== "string" || !login || !password) {
          return null;
        }

        // Адрес и User-Agent браузера — core-api кладёт их в сведения о сессии
        // (список устройств в настройках) и считает по адресу лимит входа.
        const headers: Record<string, string> = { "Content-Type": "application/json" };
        const forwardedFor = request?.headers?.get("x-forwarded-for");
        const userAgent = request?.headers?.get("user-agent");
        if (forwardedFor) headers["X-Forwarded-For"] = forwardedFor;
        if (userAgent) headers["User-Agent"] = userAgent;

        const res = await fetch(`${process.env.CORE_API_URL}/auth/login`, {
          method: "POST",
          headers,
          body: JSON.stringify({ login, password }),
        });
        if (res.status === 429) throw new LoginThrottledError();
        if (!res.ok) {
          // Неверный логин/пароль — намеренно не различаем какой именно
          // (не хинтить). SignInForm покажет одну общую ошибку.
          return null;
        }

        const tokens = (await res.json()) as TokenResponse;
        return {
          id: login,
          accessToken: tokens.access_token,
          refreshToken: tokens.refresh_token,
          expiresAt: tokens.expires_at,
          roles: tokens.roles,
        };
      },
    }),
  ],
  events: {
    // Выход гасит refresh-токен и в core-api (POST /auth/logout), иначе он
    // оставался бы живым до конца своих 30 дней. Best effort: сбой core-api
    // выход не блокирует — сессия в браузере всё равно удаляется.
    async signOut(message) {
      const refreshToken = "token" in message ? message.token?.refreshToken : undefined;
      if (!refreshToken) return;
      await fetch(`${process.env.CORE_API_URL}/auth/logout`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ refresh_token: refreshToken }),
      }).catch(() => undefined);
    },
  },
  callbacks: {
    async jwt({ token, user, trigger, session }) {
      // Первый вход — кладём токены как есть. user (а не account) —
      // провайдер-агностичный сигнал "первый вход".
      if (user) {
        token.accessToken = user.accessToken;
        token.refreshToken = user.refreshToken;
        token.expiresAt = user.expiresAt;
        token.roles = user.roles ?? [];
        delete token.error;
        return token;
      }

      // Новая пара от core-api после смены пароля (updateSession). Прежний
      // refresh_token уже отозван — без замены сессия вылетела бы на вход
      // через 15 минут.
      const rotated = trigger === "update" ? (session as { rotatedTokens?: TokenResponse } | undefined)?.rotatedTokens : undefined;
      if (rotated?.access_token && rotated.refresh_token) {
        return {
          ...token,
          accessToken: rotated.access_token,
          refreshToken: rotated.refresh_token,
          expiresAt: rotated.expires_at,
          roles: rotated.roles,
          error: undefined,
        };
      }

      if (token.expiresAt && Date.now() < token.expiresAt * 1000 - REFRESH_SKEW_MS) {
        return token;
      }

      if (!token.refreshToken) {
        return { ...token, error: "RefreshTokenMissing" };
      }

      try {
        const refreshed = await refreshAccessToken(token.refreshToken);
        return {
          ...token,
          accessToken: refreshed.access_token,
          refreshToken: refreshed.refresh_token,
          expiresAt: refreshed.expires_at,
          roles: refreshed.roles,
          error: undefined,
        };
      } catch {
        return { ...token, error: "RefreshAccessTokenError" };
      }
    },
    async session({ session, token }) {
      session.accessToken = token.accessToken;
      session.roles = token.roles ?? [];
      session.error = token.error;
      return session;
    },
    // Используется proxy.ts (см. src/proxy.ts) — единая точка входа
    // "залогинен/нет" для гейта роутов.
    authorized({ auth, request }) {
      // "/" — публичный лендинг для гостя (page.tsx сам решает, что
      // рисовать); proxy идёт через него только ради обновления сессии.
      // "/verify/…" — проверка подлинности сертификата по номеру, нужна работодателю без входа.
      // "/catalog…" — публичная витрина платформенных курсов: так же открыта
      // гостю, proxy идёт через неё ради обновления сессии у вошедших.
      const path = request.nextUrl.pathname;
      if (path === "/" || path === "/catalog" || path.startsWith("/catalog/") || path.startsWith("/verify/")) return true;
      // Сессия с ошибкой обновления токена — как без сессии: закрытые
      // страницы ведут на вход, а не падают на 401 от core-api.
      return !!auth?.user && !auth.error;
    },
  },
  pages: {
    signIn: "/login",
  },
  // Всегда за собственной сетью docker-compose и nginx перед всем стеком
  // (см. infra/nginx/), Host-заголовок больше некому подделать до того, как
  // он дойдёт до контейнера web — без этого Auth.js отвечает
  // "UntrustedHost" на любой запрос в контейнере (сам себя автоматически
  // доверяет только на известных платформах вроде Vercel).
  trustHost: true,
});
