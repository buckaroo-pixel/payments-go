import { Bell, Palette, ShieldCheck, UserRound, Mail, type LucideIcon } from "lucide-react";

// Разделы экрана настроек; раздел живёт в адресе (?section=…), сервер рисует
// только открытый. Только то, за чем есть реальные настройки.
export const SETTINGS_SECTIONS = [
  { id: "profile", label: "Профиль", description: "Аватар, имя, никнейм и «о себе»", icon: UserRound },
  { id: "account", label: "Аккаунт", description: "Почта, вход и удаление аккаунта", icon: Mail },
  { id: "security", label: "Безопасность", description: "Пароль и устройства, на которых выполнен вход", icon: ShieldCheck },
  { id: "notifications", label: "Уведомления", description: "Что приходит в колокольчик и на почту", icon: Bell },
  { id: "appearance", label: "Оформление", description: "Светлая или тёмная тема", icon: Palette },
] as const satisfies readonly { id: string; label: string; description: string; icon: LucideIcon }[];

export type SettingsSectionId = (typeof SETTINGS_SECTIONS)[number]["id"];

/** Неизвестное или пустое значение параметра — первый раздел, не ошибка. */
export function parseSettingsSection(raw: string | string[] | undefined): SettingsSectionId {
  const value = Array.isArray(raw) ? raw[0] : raw;
  return SETTINGS_SECTIONS.find((s) => s.id === value)?.id ?? "profile";
}
