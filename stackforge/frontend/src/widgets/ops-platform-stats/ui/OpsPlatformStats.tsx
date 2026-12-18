import type { PlatformStats } from "@/entities/ops";
import { Card, CardContent } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";

const rub = new Intl.NumberFormat("ru-RU");

// Сводка платформы за неделю и месяц: люди, сдачи, записи, деньги. Числа
// посчитаны сервером одним запросом (`GET /admin/platform-stats`).
export function OpsPlatformStats({ stats }: { stats: PlatformStats }) {
  const tiles: { label: string; value: string; hint: string }[] = [
    { label: "пользователей", value: rub.format(stats.users_total), hint: `+${stats.new_users_7d} за 7 дней` },
    { label: "активны за 7 дней", value: rub.format(stats.active_users_7d), hint: "заходили на платформу" },
    {
      label: "сдач за 7 дней",
      value: rub.format(stats.submissions_7d),
      hint: `зачтено ${rub.format(stats.passed_7d)}`,
    },
    { label: "записей на курсы", value: rub.format(stats.enrollments_7d), hint: `прошли курс: ${stats.completed_courses_7d} за 7 дней` },
    {
      label: "выручка за 30 дней",
      value: `${rub.format(stats.revenue_rub_30d)} ₽`,
      hint: `оплаченных заказов: ${stats.paid_orders_30d}`,
    },
  ];
  return (
    <Card>
      <CardContent className="grid grid-cols-2 divide-x divide-y p-0 sm:grid-cols-3 lg:grid-cols-5 lg:divide-y-0">
        {tiles.map((t) => (
          <div key={t.label} className="px-4 py-3">
            <Eyebrow className="mb-1.5">{t.label}</Eyebrow>
            <div className="font-mono text-[19px] leading-none">{t.value}</div>
            <div className="mt-1.5 font-mono text-[11px] text-muted-foreground">{t.hint}</div>
          </div>
        ))}
      </CardContent>
    </Card>
  );
}
