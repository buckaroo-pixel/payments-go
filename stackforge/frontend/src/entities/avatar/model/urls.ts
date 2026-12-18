import type { AvatarChoice } from "./types";

// Адреса картинок — через прокси web (app/api/avatars): accessToken только на
// сервере, core-api наружу не опубликован.

/** Аватар пользователя. version — код своего аватара: после сохранения адрес меняется и кэш браузера не мешает. */
export function userAvatarUrl(userId: number, version?: string) {
  return `/api/avatars/users/${userId}${version ? `?v=${encodeURIComponent(version)}` : ""}`;
}

/** Рамка аватара пользователя по его рангу: прокси отвечает переадресацией на файл рамки. */
export function userAvatarFrameUrl(userId: number) {
  return `/api/avatars/users/${userId}/frame`;
}

/** Предпросмотр выбора в конструкторе; адрес определяет картинку целиком. */
export function avatarPreviewUrl(choice: AvatarChoice, catalogVersion: number) {
  const q = new URLSearchParams({ ...choice, v: String(catalogVersion) });
  return `/api/avatars/preview?${q}`;
}

/** Код выбора — как в core-api (фон.шлем.защита.гребень). */
export function avatarCode(choice: AvatarChoice) {
  return [choice.background, choice.helmet, choice.lower, choice.crest].join(".");
}

/** Запрещена ли пара фон/шлем (шлем теряется на фоне). */
export function isForbidden(forbid: { background: string; helmet: string }[], choice: AvatarChoice) {
  return forbid.some((p) => p.background === choice.background && p.helmet === choice.helmet);
}
