/** "2026-09" → "сентябрь" (именительный, для заголовка "сезон · сентябрь"). */
export function seasonMonth(period: string): string {
  const [y, m] = period.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, 1)).toLocaleDateString("ru-RU", { month: "long", timeZone: "UTC" });
}
