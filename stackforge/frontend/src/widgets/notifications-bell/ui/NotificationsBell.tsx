"use client";

import { useCallback, useEffect, useState, useTransition } from "react";
import Link from "next/link";
import { Bell, BookOpen, CalendarClock, CheckCircle2, MessageSquare, Swords, Unlock } from "lucide-react";
import { toast } from "sonner";
import type { Notification, NotificationKind } from "@/entities/notification";
import { markAllNotificationsRead, markNotificationRead } from "@/features/manage-notifications";
import { Button } from "@/shared/ui/button";
import { EmptyState } from "@/shared/ui";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/shared/ui/dropdown-menu";

const KIND_ICONS: Record<NotificationKind, typeof Bell> = {
  enrollment: BookOpen,
  grading: CheckCircle2,
  duel_challenge: Swords,
  duel_accepted: Swords,
  teacher_note: MessageSquare,
  lesson_opened: Unlock,
  deadline_soon: CalendarClock,
};

// Страховочный поллинг: основной путь — SSE-поток, см. useEffect ниже.
const POLL_INTERVAL_MS = 120_000;

// Небольшой ручной форматтер вместо библиотеки date-fns/dayjs — в проекте
// таких зависимостей ещё нет, а формат нужен максимально простой.
function formatRelativeTime(iso: string): string {
  const diffMs = Date.now() - new Date(iso).getTime();
  const minutes = Math.floor(diffMs / 60_000);
  if (minutes < 1) return "только что";
  if (minutes < 60) return `${minutes}м назад`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}ч назад`;
  const days = Math.floor(hours / 24);
  return `${days}д назад`;
}

export function NotificationsBell({
  initialNotifications,
  initialUnreadCount,
}: {
  initialNotifications: Notification[];
  initialUnreadCount: number;
}) {
  const [notifications, setNotifications] = useState(initialNotifications);
  const [unreadCount, setUnreadCount] = useState(initialUnreadCount);
  const [isMarkingAll, startMarkAllTransition] = useTransition();
  const [, startRowTransition] = useTransition();

  // Поллинг списка вместе со счётчиком: раньше обновлялся только счётчик,
  // и новый индикатор появлялся, а само уведомление — лишь после
  // перезагрузки. accessToken клиенту недоступен (core-api-client
  // server-only), поэтому запрос идёт через собственный route handler.
  const refresh = useCallback(() => {
    fetch("/api/notifications")
      .then((res) => (res.ok ? res.json() : null))
      .then((data: { items?: Notification[]; unread_count?: number } | null) => {
        if (!data) return;
        if (Array.isArray(data.items)) setNotifications(data.items);
        if (typeof data.unread_count === "number") setUnreadCount(data.unread_count);
      })
      .catch(() => {
        // тихо игнорируем — следующий тик поллинга самокорректируется
      });
  }, []);

  // Мгновенное обновление — по событию changed из SSE-потока (сервер шлёт
  // его, как только уведомление создано или прочитано в другой вкладке).
  // EventSource сам переподключается после обрыва; на переподключении
  // список перечитывается, чтобы догнать то, что пришло, пока потока не было.
  // Редкий поллинг остаётся страховкой, если поток режет прокси.
  useEffect(() => {
    const source = new EventSource("/api/notifications/stream");
    let opened = false;
    source.addEventListener("changed", refresh);
    source.addEventListener("open", () => {
      if (opened) refresh();
      opened = true;
    });
    const interval = setInterval(refresh, POLL_INTERVAL_MS);
    return () => {
      source.close();
      clearInterval(interval);
    };
  }, [refresh]);

  function handleRowClick(notification: Notification) {
    if (notification.read_at) return;
    // Оптимистично помечаем прочитанным локально, серверный вызов — фоном.
    setNotifications((prev) =>
      prev.map((n) => (n.id === notification.id ? { ...n, read_at: new Date().toISOString() } : n)),
    );
    setUnreadCount((prev) => Math.max(0, prev - 1));
    startRowTransition(async () => {
      try {
        await markNotificationRead(notification.id);
      } catch (err) {
        toast.error(err instanceof Error ? err.message : "не удалось отметить уведомление прочитанным");
      }
    });
  }

  function handleMarkAll() {
    setNotifications((prev) => prev.map((n) => ({ ...n, read_at: n.read_at ?? new Date().toISOString() })));
    setUnreadCount(0);
    startMarkAllTransition(async () => {
      try {
        await markAllNotificationsRead();
      } catch (err) {
        toast.error(err instanceof Error ? err.message : "не удалось отметить уведомления прочитанными");
      }
    });
  }

  const displayCount = unreadCount > 9 ? "9+" : String(unreadCount);

  return (
    <DropdownMenu onOpenChange={(open) => open && refresh()}>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="icon" aria-label="Уведомления" className="relative size-9 bg-muted" data-overflow-ok>
          <Bell className="size-4" />
          {unreadCount > 0 && (
            <span className="absolute -top-1 -right-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-state px-1 font-mono text-[10px] leading-none text-white">
              {displayCount}
            </span>
          )}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-80">
        <div className="flex items-center justify-between px-2 py-1.5">
          <span className="text-sm font-medium text-foreground">Уведомления</span>
          {unreadCount > 0 && (
            <Button type="button" variant="ghost" size="xs" onClick={handleMarkAll} disabled={isMarkingAll}>
              Прочитать всё
            </Button>
          )}
        </div>
        {notifications.length === 0 ? (
          <EmptyState icon={Bell} title="Уведомлений пока нет" className="border-none px-4 py-8" />
        ) : (
          <div className="flex max-h-96 flex-col overflow-y-auto">
            {notifications.map((notification) => (
              <NotificationRow key={notification.id} notification={notification} onRowClick={handleRowClick} />
            ))}
          </div>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function NotificationRow({
  notification,
  onRowClick,
}: {
  notification: Notification;
  onRowClick: (notification: Notification) => void;
}) {
  // Неизвестный вид (бэкенд завёл новый раньше фронта) — общая иконка, а не падение.
  const Icon = KIND_ICONS[notification.kind] ?? Bell;
  const isUnread = !notification.read_at;

  const content = (
    <div className="flex w-full items-start gap-2.5 rounded-sm px-2 py-2 text-sm">
      <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <div className="flex items-center gap-1.5">
          {isUnread && <span className="size-1.5 shrink-0 rounded-full bg-state" />}
          <span className="truncate font-medium text-foreground">{notification.title}</span>
        </div>
        <span className="line-clamp-2 text-xs text-muted-foreground">{notification.body}</span>
        <span className="text-[11px] text-muted-foreground">{formatRelativeTime(notification.created_at)}</span>
      </div>
    </div>
  );

  // Строка одновременно должна и переходить по ссылке, и помечать
  // уведомление прочитанным — DropdownMenuItem asChild оборачивает Link,
  // когда ссылка есть; без ссылки это просто DropdownMenuItem с onClick.
  if (notification.link) {
    return (
      <DropdownMenuItem asChild className="p-0">
        <Link href={notification.link} onClick={() => onRowClick(notification)}>
          {content}
        </Link>
      </DropdownMenuItem>
    );
  }

  return (
    <DropdownMenuItem className="p-0" onClick={() => onRowClick(notification)}>
      {content}
    </DropdownMenuItem>
  );
}
