import { Bell, ClipboardCheck, Mail, MessageSquare, ShieldCheck, Swords, UserCog } from "lucide-react";
import { cn } from "cn";
import { Reveal } from "@/shared/ui/Reveal";
import { Eyebrow } from "@/shared/ui/kit";

// Бенто вместо ряда одинаковых карточек — разный размер плиток отражает
// разный вес фич: соревновательность (дуэли + лидерборд) — главная,
// остальное — обвязка платформы вокруг неё, а не пять равнозначных пунктов.
export function PlatformGrid() {
  return (
    <section id="platform" className="border-t border-border bg-surface-muted">
      <div className="mx-auto max-w-content px-4 py-24 sm:px-6">
        <Reveal className="mb-12 max-w-2xl">
          <Eyebrow tone="brand">платформа</Eyebrow>
          <h2 className="mt-3 font-mono text-2xl font-bold tracking-tight sm:text-3xl">Под каждой задачей — целая LMS</h2>
          <p className="mt-4 text-[15px] leading-relaxed text-muted-foreground">
            То, что обычно докупают отдельными сервисами: соревновательный слой, обсуждения, приглашения,
            права и уведомления — всё внутри курса.
          </p>
        </Reveal>

        <div className="grid grid-cols-1 gap-4 lg:grid-cols-4 lg:grid-rows-2">
          <Reveal className="lg:col-span-2 lg:row-span-2">
            <CompeteTile />
          </Reveal>
          <Reveal delay={100}>
            <GridTile icon={UserCog} title="Роли и права" body="Студент, преподаватель, администратор — назначаются один раз и работают везде." />
          </Reveal>
          <Reveal delay={160}>
            <GridTile icon={Mail} title="Приглашения" body="По email, разовой ссылкой на курс или открытой регистрацией — на выбор преподавателя." />
          </Reveal>
          <Reveal delay={220}>
            <GridTile icon={MessageSquare} title="Комментарии" body="Ветка под задачей открывается после сдачи — разбор подходов без спойлеров для тех, кто ещё решает." />
          </Reveal>
          <Reveal delay={280}>
            <GridTile icon={Bell} title="Уведомления" body="О записи на курс, результате проверки и вызове на дуэль — прямо в приложении." />
          </Reveal>
        </div>

        <div className="mt-5 grid gap-5 sm:grid-cols-2">
          <Reveal delay={100}>
            <GridTile icon={ShieldCheck} title="Ранги кю и дан" body="Очки за курсы и свободные задачи поднимают ступень, победы в дуэлях двигают Эло." />
          </Reveal>
          <Reveal delay={160}>
            <GridTile icon={ClipboardCheck} title="Ручная проверка" body="Задачи, которые не сводятся к тестам, собираются в очередь вашего преподавателя." />
          </Reveal>
        </div>
      </div>
    </section>
  );
}

function GridTile({ icon: Icon, title, body }: { icon: React.ComponentType<{ className?: string }>; title: string; body: string }) {
  return (
    <div className="flex h-full flex-col gap-3 rounded-lg border border-border bg-surface p-5">
      <Icon className="size-5 text-brand" />
      <h3 className="font-mono text-[15px] font-bold tracking-tight">{title}</h3>
      <p className="text-sm leading-relaxed text-muted-foreground">{body}</p>
    </div>
  );
}

// Пример лидерборда — те же имена-примеры, что и на остальных экранах
// продукта (kate_py, n1kolay и т.п.), не отчёт о реальных участниках.
const ROWS = [
  { rank: 1, nickname: "aushev_a", points: 2140 },
  { rank: 2, nickname: "kate_py", points: 1985 },
  { rank: 3, nickname: "n1kolay", points: 1820 },
];

function CompeteTile() {
  return (
    <div className="flex h-full flex-col gap-4 rounded-lg border border-border bg-surface p-5">
      <div>
        <Swords className="size-5 text-state" />
        <h3 className="mt-3 font-mono text-[18px] font-bold tracking-tight">Дуэли и лидерборд</h3>
        <p className="mt-1 text-sm leading-relaxed text-muted-foreground">
          Каждая решённая задача поднимает в рейтинге курса. Не хватает азарта — вызови другого студента на
          дуэль: кто быстрее и чище решит одну и ту же задачу.
        </p>
      </div>

      <ol className="flex flex-col gap-1 rounded-md border border-border bg-muted/50 p-1.5">
        {ROWS.map((row) => (
          <li key={row.rank} className={cn("flex items-center gap-3 rounded-md px-2.5 py-2", row.rank === 1 && "bg-brand-soft")}>
            <span className={cn("w-4 shrink-0 text-right font-mono text-sm font-medium", row.rank === 1 ? "text-brand" : "text-muted-foreground")}>{row.rank}</span>
            <span className="flex-1 text-sm font-medium text-foreground">{row.nickname}</span>
            <span className="font-mono text-xs text-muted-foreground">{row.points} очков</span>
          </li>
        ))}
      </ol>

      <div className="mt-auto flex items-center gap-3 rounded-md border border-border bg-muted/50 px-3 py-2.5">
        <Swords className="size-4 shrink-0 text-state" />
        <p className="text-sm text-foreground">
          Вызов от <span className="font-medium">kate_py</span> — «merge_intervals», лимит 15 минут
        </p>
      </div>
    </div>
  );
}
