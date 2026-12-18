// Аватар-конструктор «кабуто» (backend internal/avatar): выбор по слотам,
// пояс и рамка по рангу. Картинку шлема рисует core-api, рамку кладёт фронт
// поверх (model/frames).

export type AvatarSlotId = "background" | "helmet" | "lower" | "crest";

export interface AvatarChoice {
  background: string;
  helmet: string;
  lower: string;
  crest: string;
}

// Аватар в /me: выбор (или по умолчанию), пояс и рамка по рангу.
export interface MyAvatar extends AvatarChoice {
  belt: string;
  frame: string;
}

export interface AvatarCatalog {
  version: number;
  slots: { id: AvatarSlotId; label: string; variants: { id: string; label: string }[] }[];
  // Пары фон/шлем, где шлем теряется на фоне: такой выбор сервер не примет.
  forbid: { background: string; helmet: string }[];
}
