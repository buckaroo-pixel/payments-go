import { CoreApiError } from "@/shared/api";
import { redirect } from "next/navigation";
import { SESSION_EXPIRED_PATH, requireSession } from "@/shared/session";
import { getMe } from "@/entities/user";
import { listNotifications, getUnreadNotificationsCount } from "@/entities/notification";
import { getMyStreak } from "@/entities/activity";
import { resolveRole } from "../model/nav";
import { PageTitleProvider } from "../model/page-title";
import { ActiveSheetProvider } from "../model/active-sheet";
import { ReportBugButton } from "@/features/report-bug";
import { PageTransition } from "./PageTransition";
import { Sidebar } from "./Sidebar";
import { Topbar } from "./Topbar";

/**
 * Каркас авторизованного приложения: шапка + сайдбар (по роли) + панель
 * рабочей области. Один общий layout для (app) — считает роль и профиль
 * один раз здесь, а не в каждой странице отдельно (см. src/app/(app)/layout.tsx).
 */
export async function AppShell({ children }: { children: React.ReactNode }) {
  const session = await requireSession();
  const role = resolveRole(session);

  // /me заводит пользователя при первом входе — если он ещё не успел
  // создаться (гонка на самый первый запрос сессии), просто не показываем
  // ник/ранг в этом рендере, а не роняем весь каркас.
  const me = await getMe(session.accessToken).catch((err) => {
    // Токен не принят core-api (сменился секрет, пользователь удалён) —
    // сессия протухла, ведём на вход; остальные ошибки каркас не роняют.
    if (err instanceof CoreApiError && err.status === 401) redirect(SESSION_EXPIRED_PATH);
    return null;
  });
  // Первая страница уведомлений + счётчик — колокольчик гидрируется этим
  // снапшотом, дальше сам поллит счётчик. Поломанный core-api не должен
  // ронять каркас — при ошибке просто пустой список.
  const notificationsData = await Promise.all([
    listNotifications(session.accessToken),
    getUnreadNotificationsCount(session.accessToken),
  ]).catch(() => null);
  const initialNotifications = notificationsData?.[0].items ?? [];
  const initialUnreadCount = notificationsData?.[1].count ?? 0;

  // Серия — только для студента (то же условие, что и у дан-чипа рядом),
  // поломанный core-api не должен ронять каркас — при ошибке чип просто не
  // показывается, серию можно попробовать увидеть на любой другой странице.
  const streakDays = role === "student" ? await getMyStreak(session.accessToken).then((r) => r.days).catch(() => null) : null;

  return (
    <ActiveSheetProvider>
      <PageTitleProvider>
      <div className="flex h-dvh min-h-[560px] flex-col overflow-hidden bg-background text-foreground">
        {/* Для клавиатуры: первый Tab предлагает пропустить шапку и сайдбар. */}
        <a
          href="#main-content"
          className="sr-only focus:not-sr-only focus:absolute focus:left-3 focus:top-3 focus:z-50 focus:rounded-md focus:border focus:bg-card focus:px-3 focus:py-2 focus:text-sm"
        >
          К содержимому
        </a>
        <Topbar
          role={role}
          me={me}
          initialNotifications={initialNotifications}
          initialUnreadCount={initialUnreadCount}
          streakDays={streakDays}
        />

        <div className="flex min-h-0 flex-1 bg-card">
          <Sidebar role={role} me={me} className="hidden lg:flex" />

          <div className="relative flex min-w-0 flex-1 flex-col overflow-hidden border-t bg-background lg:rounded-tl-2xl lg:border-l">
            {/* Точечная сетка/отступы vs full-bleed решает сам PageTransition —
                зависит от текущего пути (см. его package doc). */}
            <PageTransition>{children}</PageTransition>
            <ReportBugButton placement="floating" />
          </div>
        </div>
      </div>
      </PageTitleProvider>
    </ActiveSheetProvider>
  );
}
