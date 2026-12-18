/** "сегодня, 11:40" / "вчера, 21:05" / "20 сентября" — время события в
 *  ленте "Последнее в додзё". */
export function activityWhen(iso: string): string {
  const d = new Date(iso);
  const now = new Date();
  const time = d.toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit" });
  const dayDiff = Math.floor((startOfDay(now).getTime() - startOfDay(d).getTime()) / 86_400_000);
  if (dayDiff === 0) return `сегодня, ${time}`;
  if (dayDiff === 1) return `вчера, ${time}`;
  return d.toLocaleDateString("ru-RU", { day: "numeric", month: "long" });
}

/** Только время события (лента одного дня). */
export function activityTime(iso: string): string {
  return new Date(iso).toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit" });
}

function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}
