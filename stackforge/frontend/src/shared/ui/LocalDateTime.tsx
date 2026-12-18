"use client";

import { useSyncExternalStore } from "react";

// Дата/время в часовом поясе браузера. Сервер не знает пояс пользователя:
// на сервере и при гидратации формат одинаковый (UTC) — без расхождения
// текста (React #418), — а сразу после монтирования перерисовывается в
// местное время. Формат — Intl.DateTimeFormat ru-RU с переданными опциями.
export function LocalDateTime({
  value,
  options = { dateStyle: "medium", timeStyle: "short" },
  className,
}: {
  value: string | Date;
  options?: Intl.DateTimeFormatOptions;
  className?: string;
}) {
  const mounted = useSyncExternalStore(
    () => () => {},
    () => true,
    () => false,
  );
  const date = typeof value === "string" ? new Date(value) : value;
  const text = new Intl.DateTimeFormat("ru-RU", mounted ? options : { ...options, timeZone: "UTC" }).format(date);
  return (
    <time dateTime={date.toISOString()} className={className}>
      {text}
    </time>
  );
}
