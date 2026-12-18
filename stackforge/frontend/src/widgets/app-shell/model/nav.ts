import type { LucideIcon } from "lucide-react";
import { Bot, BookOpen, Bug, FileText, Home, Inbox, ReceiptText, ScrollText, Swords, Target, Trophy, UserCog, Users } from "lucide-react";
import type { Session } from "next-auth";
import { hasRole } from "@/shared/session";

export type Role = "student" | "teacher" | "admin";

/** Одна роль в базе — приоритет только на случай, если токен вернёт больше одной. */
export function resolveRole(session: Pick<Session, "roles">): Role {
  if (hasRole(session, "admin")) return "admin";
  if (hasRole(session, "teacher")) return "teacher";
  return "student";
}

/** Стартовый маршрут роли — см. src/app/page.tsx (туда уводит `/`). */
export const HOME_ROUTE: Record<Role, string> = {
  student: "/",
  teacher: "/groups",
  admin: "/admin",
};

type NavItem = { href: string; label: string; icon: LucideIcon };
type NavGroup = { section: string; items: NavItem[] };

export const NAV_BY_ROLE: Record<Role, NavGroup[]> = {
  student: [
    {
      section: "Обучение",
      items: [
        { href: "/", label: "Главная", icon: Home },
        { href: "/courses", label: "Курсы", icon: BookOpen },
        { href: "/stacky", label: "Stacky", icon: Bot },
      ],
    },
    {
      section: "Додзё",
      items: [
        { href: "/missions", label: "Миссии", icon: Target },
        { href: "/duels", label: "Дуэли", icon: Swords },
        { href: "/leaderboard", label: "Лидерборд", icon: Trophy },
      ],
    },
  ],
  teacher: [
    {
      section: "Обучение",
      items: [{ href: "/stacky", label: "Stacky", icon: Bot }],
    },
    {
      section: "Поток",
      items: [
        { href: "/groups", label: "Группа", icon: Users },
        { href: "/courses", label: "Курс", icon: BookOpen },
      ],
    },
    {
      section: "Додзё",
      items: [{ href: "/leaderboard", label: "Лидерборд", icon: Trophy }],
    },
  ],
  admin: [
    {
      section: "Обучение",
      items: [{ href: "/stacky", label: "Stacky", icon: Bot }],
    },
    {
      section: "Платформа",
      items: [
        { href: "/admin", label: "Обзор", icon: Home },
        { href: "/groups", label: "Потоки вузов", icon: Users },
        { href: "/admin/users", label: "Пользователи", icon: UserCog },
        { href: "/admin/orders", label: "Заказы", icon: ReceiptText },
        { href: "/admin/demo-requests", label: "Заявки на демо", icon: Inbox },
        { href: "/admin/bug-reports", label: "Баг-репорты", icon: Bug },
        { href: "/admin/course-requests", label: "Правки курсов", icon: FileText },
        { href: "/admin/audit-log", label: "Журнал действий", icon: ScrollText },
      ],
    },
    {
      // Конструктор урока пунктом меню не является: урок собирают внутри
      // курса, а не "переходят в создание" — вход из курса и из "Обзора".
      section: "Мастерская",
      items: [
        { href: "/admin/courses", label: "Курсы", icon: BookOpen },
        { href: "/admin/missions", label: "Каталог задач", icon: Target },
      ],
    },
    {
      section: "Додзё",
      items: [{ href: "/leaderboard", label: "Лидерборд", icon: Trophy }],
    },
  ],
};

/**
 * Заголовок панели по префиксу маршрута — у экрана без своего заголовка
 * данных (<PageTitle>) шапка называет секцию целиком.
 * Для маршрутов с динамическим сегментом (/courses/[id] и т.п.) показывает
 * заголовок раздела, не название конкретной сущности — это появится вместе
 * с самим экраном на его шаге, не раньше.
 */
const ROUTE_META: { prefix: string; crumb: string; title: string }[] = [
  { prefix: "/courses", crumb: "додзё / курсы", title: "Курсы" },
  { prefix: "/missions", crumb: "додзё / миссии", title: "Задачи вне курсов" },
  { prefix: "/duels", crumb: "додзё / дуэли", title: "Дуэли" },
  { prefix: "/leaderboard", crumb: "додзё / лидерборд", title: "Лидерборд" },
  { prefix: "/groups", crumb: "поток", title: "Группы" },
  { prefix: "/me/submissions", crumb: "додзё / мои сабмиты", title: "Мои сабмиты" },
  { prefix: "/stacky", crumb: "обучение", title: "Stacky" },
  { prefix: "/users/", crumb: "додзё / профиль", title: "Профиль" },
  { prefix: "/profile/avatar", crumb: "аккаунт / настройки", title: "Аватар" },
  { prefix: "/profile", crumb: "аккаунт", title: "Настройки" },
  { prefix: "/admin/constructor", crumb: "мастерская / конструктор", title: "Конструктор урока" },
  { prefix: "/admin/courses", crumb: "мастерская / курсы", title: "Курсы платформы" },
  { prefix: "/admin/missions", crumb: "мастерская / каталог", title: "Каталог задач" },
  { prefix: "/admin/demo-requests", crumb: "платформа / заявки", title: "Заявки на демо" },
  { prefix: "/admin/bug-reports", crumb: "платформа / репорты", title: "Баг-репорты" },
  { prefix: "/admin/course-requests", crumb: "платформа / заявки", title: "Заявки на правку курсов" },
  { prefix: "/admin/audit-log", crumb: "платформа / журнал", title: "Журнал действий" },
  { prefix: "/admin/orders", crumb: "платформа / заказы", title: "Заказы курсов" },
  { prefix: "/admin/users", crumb: "платформа / пользователи", title: "Пользователи" },
  { prefix: "/admin", crumb: "платформа / обзор", title: "Мастерская StackForge" },
  { prefix: "/", crumb: "додзё / главная", title: "Главная" },
];

export function routeMeta(pathname: string, me?: { nickname: string } | null): { crumb: string; title: string } {
  const match = ROUTE_META.find((m) => (m.prefix === "/" ? pathname === "/" : pathname.startsWith(m.prefix)));
  const meta = match ?? { crumb: "stackforge", title: "StackForge" };
  // Главная — «путь» конкретного человека, лидерборд —
  // текущий сезон (календарный месяц по UTC, см. CLAUDE.md, «Сезон»).
  // По нику, а не по имени: имя в родительном падеже («Путь Марины») кодом
  // надёжно не склонить, а «Путь Студент» читается как ошибка.
  if (pathname === "/" && me) return { ...meta, title: `Путь @${me.nickname}` };
  if (pathname === "/leaderboard") return { ...meta, title: `Сезон · ${currentSeasonMonth()}` };
  return meta;
}

function currentSeasonMonth(): string {
  return new Date().toLocaleString("ru-RU", { month: "long", timeZone: "UTC" });
}

/**
 * Активный пункт меню для текущего пути — самый длинный совпадающий href
 * среди пунктов роли, а не первый попавшийся: у админа "Обзор" (/admin) и
 * "Каталог задач" (/admin/missions) иначе подсвечивались бы вместе на
 * /admin/missions, потому что оба совпадают по префиксу.
 */
export function activeHref(pathname: string, role: Role): string | undefined {
  let best: string | undefined;
  for (const group of NAV_BY_ROLE[role]) {
    for (const item of group.items) {
      const matches = item.href === "/" ? pathname === "/" : pathname === item.href || pathname.startsWith(`${item.href}/`);
      if (matches && (!best || item.href.length > best.length)) {
        best = item.href;
      }
    }
  }
  return best;
}
