"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { Me } from "@/entities/user";
import type { Notification } from "@/entities/notification";
import { GlobalSearch } from "@/widgets/global-search";
import { NotificationsBell } from "@/widgets/notifications-bell";
import { ReportBugButton } from "@/features/report-bug";
import { ThemeToggle } from "@/features/theme-toggle";
import { plural } from "@/shared/lib";
import { Button } from "@/shared/ui/button";
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from "@/shared/ui/sheet";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/shared/ui/tooltip";
import { Flame, Menu } from "lucide-react";
import { routeMeta, type Role } from "../model/nav";
import { useSheetSlot } from "../model/active-sheet";
import { usePageTitle } from "../model/page-title";
import { Sidebar } from "./Sidebar";

export function Topbar({
  role,
  me,
  initialNotifications,
  initialUnreadCount,
  streakDays,
}: {
  role: Role;
  me: Me | null;
  initialNotifications: Notification[];
  initialUnreadCount: number;
  streakDays?: number | null;
}) {
  const pathname = usePathname();
  const base = routeMeta(pathname, me);
  const page = usePageTitle();
  const crumb = page?.crumb ?? base.crumb;
  const title = page?.title ?? base.title;
  const navSheet = useSheetSlot("nav");

  return (
    <header className="flex h-[72px] shrink-0 items-center gap-2.5 bg-card pl-4 pr-4 md:gap-3.5 md:pl-5 md:pr-6">
      <Sheet open={navSheet.open} onOpenChange={navSheet.onOpenChange}>
        <SheetTrigger asChild>
          <Button variant="outline" size="icon" className="size-9 shrink-0 bg-muted lg:hidden" aria-label="Меню">
            <Menu className="size-4" />
          </Button>
        </SheetTrigger>
        <SheetContent side="left" className="flex w-[264px] flex-col p-0">
          <SheetHeader className="sr-only">
            <SheetTitle>Навигация</SheetTitle>
          </SheetHeader>
          <div className="flex flex-col items-start gap-1.5 px-5 pt-5">
            <Logo onNavigate={() => navSheet.onOpenChange(false)} />
            <span className="block pl-0.5 font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
              додзё разработчика
            </span>
          </div>
          <Sidebar role={role} me={me} onNavigate={() => navSheet.onOpenChange(false)} className="h-full w-full flex-1" />
        </SheetContent>
      </Sheet>

      <div className="hidden w-[208px] shrink-0 flex-col items-start gap-1.5 pr-5 lg:flex">
        <Logo />
        <span className="block pl-0.5 font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
          додзё разработчика
        </span>
      </div>
      {/* Заголовок сжимается и обрезается (min-w-0 + truncate), а не
          выталкивает правую часть шапки. */}
      <div className="flex min-w-0 flex-col gap-1 lg:pl-3">
        <span className="block truncate font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-brand">{crumb}</span>
        <h1 className="truncate font-mono text-[16px] font-bold leading-none tracking-tight md:text-[19px]">{title}</h1>
      </div>

      <div className="flex-1" />

      <GlobalSearch />

      {role === "student" && (streakDays || me?.dan) ? (
        <div className="hidden items-center gap-3.5 2xl:flex">
          {streakDays ? (
            <Tooltip>
              <TooltipTrigger asChild>
                <div className="flex h-9 items-center gap-1.5 rounded-md border px-3 font-mono text-[12px] text-muted-foreground">
                  <Flame className="size-3.5 text-state" />
                  серия {streakDays}
                </div>
              </TooltipTrigger>
              <TooltipContent side="bottom">
                {streakDays} {plural(streakDays, ["день", "дня", "дней"])} подряд — не разрывай серию
              </TooltipContent>
            </Tooltip>
          ) : null}
          {me?.dan ? (
            <Tooltip>
              <TooltipTrigger asChild>
                <div className="flex h-9 items-center rounded-md border px-3 font-mono text-[12px]">
                  {me.dan.dan} дан
                </div>
              </TooltipTrigger>
              <TooltipContent side="bottom">
                {me.dan.next_threshold ? `До следующего дана — ${me.dan.next_threshold} рейтинга` : "Вершина дан-лестницы"}
              </TooltipContent>
            </Tooltip>
          ) : null}
        </div>
      ) : null}

      <ReportBugButton placement="header" />
      <div className="shrink-0">
        <NotificationsBell initialNotifications={initialNotifications} initialUnreadCount={initialUnreadCount} />
      </div>
      <div className="flex shrink-0 items-center border-l pl-3.5">
        <ThemeToggle />
      </div>
    </header>
  );
}

// Логотип — ссылка на главную; в шторке навигации заодно закрывает её.
function Logo({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <Link href="/" onClick={onNavigate} aria-label="StackForge — на главную" className="block rounded-sm kbd:outline-none kbd:ring-2 kbd:ring-ring">
      {/* eslint-disable-next-line @next/next/no-img-element -- статичный брендовый SVG */}
      <img src="/brand/logo-horizontal.svg" alt="StackForge" className="block h-6 w-auto dark:hidden" />
      {/* eslint-disable-next-line @next/next/no-img-element -- статичный брендовый SVG */}
      <img src="/brand/logo-inverted.svg" alt="StackForge" className="hidden h-6 w-auto dark:block" />
    </Link>
  );
}
