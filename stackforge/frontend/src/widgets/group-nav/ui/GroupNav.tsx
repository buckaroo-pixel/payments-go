"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { cn } from "cn";

const TABS = [
  { key: "overview", label: "Обзор", suffix: "" },
  { key: "journal", label: "Журнал", suffix: "/journal" },
  { key: "analytics", label: "Аналитика", suffix: "/analytics" },
  { key: "schedule", label: "Расписание", suffix: "/schedule" },
] as const;

// GroupNav — разделы потока: обзор (ростер, очередь проверки), журнал
// «студент × задача» с ведомостью и аналитика по курсу. Ссылки, а не
// вкладки в состоянии: у каждого раздела свой адрес и свой загрузчик.
// Компонент живёт в общем layout потока и сам определяет активный адрес,
// поэтому навигация не размонтируется между соседними разделами.
export function GroupNav({ groupId }: { groupId: number | string }) {
  const pathname = usePathname();
  const base = `/groups/${groupId}`;
  const active = pathname.startsWith(`${base}/journal`)
    ? "journal"
    : pathname.startsWith(`${base}/analytics`)
      ? "analytics"
      : pathname.startsWith(`${base}/schedule`)
        ? "schedule"
        : "overview";

  return (
    <nav className="mb-4 flex gap-1 border-b" aria-label="Разделы потока">
      {TABS.map((t) => (
        <Link
          key={t.key}
          href={`/groups/${groupId}${t.suffix}`}
          aria-current={t.key === active ? "page" : undefined}
          className={cn(
            "-mb-px border-b-2 px-3 py-2 text-[14px] transition-colors",
            t.key === active ? "border-brand text-foreground" : "border-transparent text-muted-foreground hover:text-foreground",
          )}
        >
          {t.label}
        </Link>
      ))}
    </nav>
  );
}
