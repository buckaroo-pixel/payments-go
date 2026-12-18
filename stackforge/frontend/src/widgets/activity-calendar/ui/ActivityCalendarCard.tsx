"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { cn } from "cn";
import type { ActivityCalendar } from "@/entities/activity";
import { Card, CardContent } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { plural } from "@/shared/lib";

// Заливка по уровню 0–4 (уровень считает сервер). Роль brand — структура и
// прогресс; ember сюда не идёт никогда.
const LEVEL_CLASS = ["bg-muted", "bg-brand/25", "bg-brand/50", "bg-brand/75", "bg-brand"];

// Подписи дней недели у строк 1, 3, 5 (пн, ср, пт), как в GitLab.
const WEEKDAY_LABELS: Record<number, string> = { 0: "пн", 2: "ср", 4: "пт" };

// Подсказка появляется после небольшой паузы наведения (чтобы не мельтешила
// при движении мыши по календарю). Переход на другую клетку убирает прежнюю
// подсказку сразу и ждёт паузу заново — удерживать надо каждый день.
const HOVER_DELAY_MS = 350;

const monthFormat = new Intl.DateTimeFormat("ru-RU", { month: "short", timeZone: "UTC" });
const dayFormat = new Intl.DateTimeFormat("ru-RU", { weekday: "short", day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

function events(n: number) {
  return `${n} ${plural(n, ["событие", "события", "событий"])}`;
}

interface Hover {
  date: string;
  count: number;
  future: boolean;
  // Центр верха клетки в координатах окна — подсказка fixed, поэтому не
  // обрезается прокруткой календаря.
  x: number;
  y: number;
}

// ActivityCalendarCard — календарь активности за год в духе GitLab: столбец —
// неделя с понедельника, клетка — день по UTC, заливка — число событий ленты
// (сдача, дуэль, урок, ранг). Сетка растягивается на всю ширину карточки, клетки
// квадратные, поэтому на широком экране они крупные. Подсказка при наведении
// (с небольшой задержкой); на профиле (передан profileHref) каждая клетка года
// кликабельна: открывает ленту этого дня, повторный клик снимает выбор
// (selectedDay — из адреса, ?day=). Даты, уровни и серии пришли с сервера;
// здесь только раскладка по неделям и подписи месяцев. Без years/profileHref
// (Главная) клетки не кликаются.
export function ActivityCalendarCard({
  calendar,
  years,
  profileHref,
  selectedDay,
}: {
  calendar: ActivityCalendar;
  years?: number[];
  profileHref?: string;
  selectedDay?: string;
}) {
  const [hover, setHover] = useState<Hover | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);

  const today = new Date().toISOString().slice(0, 10);
  const weekCount = Math.ceil(calendar.days.length / 7);

  function hide() {
    clearTimeout(timer.current);
    setHover(null);
  }

  function show(el: HTMLElement, date: string, count: number, future: boolean) {
    const r = el.getBoundingClientRect();
    const next: Hover = { date, count, future, x: r.left + r.width / 2, y: r.top };
    clearTimeout(timer.current);
    setHover(null);
    timer.current = setTimeout(() => setHover(next), HOVER_DELAY_MS);
  }

  // Месяц подписываем над неделей, в которой находится его первое число.
  const monthLabels: { week: number; text: string }[] = [];
  for (let w = 0; w < weekCount; w++) {
    const first = calendar.days.slice(w * 7, w * 7 + 7).find((day) => {
      const date = new Date(`${day.date}T00:00:00Z`);
      return date.getUTCFullYear() === calendar.year && date.getUTCDate() === 1;
    });
    if (first) monthLabels.push({ week: w, text: monthFormat.format(new Date(`${first.date}T00:00:00Z`)).replace(".", "") });
  }

  return (
    <Card>
      <CardContent className="p-5">
        <div className="mb-4 flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
          <div className="flex flex-col gap-1">
            <Eyebrow>активность за {calendar.year} год</Eyebrow>
            <span className="font-mono text-[12px] text-muted-foreground">
              {events(calendar.total)}
              {calendar.current_streak > 0 && <> · серия {calendar.current_streak} дн.</>}
              {calendar.longest_streak > 1 && <> · рекорд {calendar.longest_streak} дн.</>}
            </span>
          </div>
          {years && profileHref && years.length > 1 && (
            <nav className="flex flex-wrap gap-1" aria-label="Год активности">
              {years.map((year) => (
                <Link
                  key={year}
                  href={`${profileHref}?year=${year}`}
                  aria-current={year === calendar.year ? "page" : undefined}
                  className={cn(
                    "rounded-md px-2.5 py-1 text-center font-mono text-[12px] text-muted-foreground transition-colors hover:bg-muted hover:text-foreground",
                    year === calendar.year && "bg-brand text-white hover:bg-brand hover:text-white",
                  )}
                >
                  {year}
                </Link>
              ))}
            </nav>
          )}
        </div>

        <div className="overflow-x-auto pb-1" onScroll={hide}>
          <div
            className="grid min-w-[760px] gap-[3px]"
            style={{ gridTemplateColumns: `1.5rem repeat(${weekCount}, minmax(0, 1fr))` }}
            onMouseLeave={hide}
          >
            {monthLabels.map((m) => (
              <span
                key={m.week}
                className="whitespace-nowrap font-mono text-[10.5px] text-muted-foreground"
                style={{ gridColumn: m.week + 2, gridRow: 1 }}
              >
                {m.text}
              </span>
            ))}
            {Object.entries(WEEKDAY_LABELS).map(([row, label]) => (
              <span
                key={row}
                className="flex items-center font-mono text-[10.5px] text-muted-foreground"
                style={{ gridColumn: 1, gridRow: Number(row) + 2 }}
              >
                {label}
              </span>
            ))}
            {calendar.days.map((day, i) => {
              const inYear = day.date.startsWith(`${calendar.year}-`);
              const future = inYear && day.date > today;
              const selected = day.date === selectedDay;
              const place = { gridColumn: Math.floor(i / 7) + 2, gridRow: (i % 7) + 2 };
              const cellClass = cn(
                "block aspect-square w-full rounded-[3px]",
                LEVEL_CLASS[day.level] ?? LEVEL_CLASS[4],
                !inYear && "opacity-30",
                future && "opacity-50",
                selected && "ring-2 ring-foreground",
              );
              if (!inYear) return <span key={day.date} className={cellClass} style={place} />;
              const hoverProps = {
                onMouseEnter: (e: React.MouseEvent<HTMLElement>) => show(e.currentTarget, day.date, day.count, future),
                onFocus: (e: React.FocusEvent<HTMLElement>) => show(e.currentTarget, day.date, day.count, future),
                onBlur: hide,
              };
              if (profileHref) {
                const base = `${profileHref}?year=${calendar.year}`;
                return (
                  <Link
                    key={day.date}
                    href={selected ? base : `${base}&day=${day.date}`}
                    replace
                    scroll={false}
                    prefetch={false}
                    aria-label={`${future ? "Будущий день" : day.count ? events(day.count) : "Нет событий"}, ${dayFormat.format(new Date(`${day.date}T00:00:00Z`))}`}
                    aria-current={selected ? "date" : undefined}
                    className={cn(cellClass, "cursor-pointer")}
                    style={place}
                    {...hoverProps}
                  />
                );
              }
              return <span key={day.date} className={cellClass} style={place} {...hoverProps} />;
            })}
          </div>
        </div>

        <div className="mt-3 flex flex-wrap items-center justify-between gap-x-6 gap-y-2 font-mono text-[11px] text-muted-foreground">
          <div className="flex items-center gap-[3px]">
            <span className="mr-1">меньше</span>
            {LEVEL_CLASS.map((c) => (
              <span key={c} className={cn("size-3 rounded-[3px]", c)} />
            ))}
            <span className="ml-1">больше</span>
          </div>
          <span>Сдачи задач, дуэли, уроки и ранги.</span>
        </div>
      </CardContent>
      {hover && (
        <div
          role="tooltip"
          className="pointer-events-none fixed z-50 -translate-x-1/2 -translate-y-full whitespace-nowrap rounded-md bg-foreground px-2.5 py-1.5 text-center text-xs text-background"
          style={{ left: hover.x, top: hover.y - 6 }}
        >
          <div className="font-mono">{hover.future ? "Будущий день" : hover.count ? events(hover.count) : "Нет событий"}</div>
          <div className="opacity-70">{dayFormat.format(new Date(`${hover.date}T00:00:00Z`))}</div>
        </div>
      )}
    </Card>
  );
}
