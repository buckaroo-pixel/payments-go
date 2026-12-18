import type { DefaultSession } from "next-auth";

// Расширяем встроенные типы Auth.js: помимо стандартного профиля нам нужен
// access_token, который выпускает сам core-api (пробрасывается в
// Authorization для остальных запросов), и роли — приходят готовым полем
// в ответе core-api (см. src/auth.ts), а не парсятся из токена на клиенте.
//
// Augment "@auth/core/*" напрямую, а не "next-auth"/"next-auth/jwt": те
// лишь реэкспортируют типы из @auth/core (`export * from "@auth/core/..."`),
// а колбэки NextAuth() типизированы через оригинальный, а не реэкспортный
// модуль — аугментация реэкспорта в него не мержится.
declare module "@auth/core/types" {
  interface Session extends DefaultSession {
    accessToken?: string;
    roles: string[];
    error?: "RefreshAccessTokenError" | "RefreshTokenMissing";
    // Только транспорт для updateSession (src/auth.ts): новая пара токенов
    // после смены пароля. Колбэк session это поле никогда не заполняет.
    rotatedTokens?: {
      access_token: string;
      refresh_token: string;
      expires_at: number;
      roles: string[];
    };
  }

  // Возвращается authorize() Credentials-провайдера (src/auth.ts) и
  // читается в jwt({ user }) на первый вход.
  interface User {
    accessToken?: string;
    refreshToken?: string;
    expiresAt?: number;
    roles?: string[];
  }
}

declare module "@auth/core/jwt" {
  interface JWT {
    accessToken?: string;
    refreshToken?: string;
    expiresAt?: number;
    roles?: string[];
    error?: "RefreshAccessTokenError" | "RefreshTokenMissing";
  }
}
