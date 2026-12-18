import { ClipboardCheck, LayoutDashboard, ShieldCheck, UserPlus } from "lucide-react";
import { cn } from "cn";
import { Reveal } from "@/shared/ui/Reveal";
import { Eyebrow } from "@/shared/ui/kit";
import { Badge } from "@/shared/ui/badge";

const BULLETS = [
  { icon: LayoutDashboard, text: "Прогресс по группе и по каждому студенту — по урокам, а не по баллам" },
  { icon: UserPlus, text: "Видно, на каком тесте студент буксует, а не только «не сдал»" },
  { icon: ClipboardCheck, text: "Очередь ручной проверки для задач, которые не сводятся к тестам" },
  { icon: ShieldCheck, text: "Роли и права: преподаватель, администратор, студент" },
];

// Лендинг без этого блока читался бы как инструмент только для студентов —
// а платформа в первую очередь LMS: курс ведёт преподаватель, студент в
// неё просто приходит решать. Показываем обе стороны (id="teachers" — цель
// пункта навигации "Вузам", см. widgets/site-header).
export function TeacherSection() {
  return (
    <section id="teachers" className="border-t border-border bg-surface-muted">
      <div className="mx-auto grid max-w-content items-center gap-12 px-4 py-24 sm:px-6 lg:grid-cols-2 lg:gap-16">
        <Reveal className="flex flex-col items-start gap-4">
          <Eyebrow tone="brand">для учебного заведения</Eyebrow>
          <h2 className="font-mono text-2xl font-bold tracking-tight sm:text-3xl">
            Ваша работа начинается там, где заканчивается проверка
          </h2>
          <p className="text-muted-foreground">
            Курс уже собран и проверяет себя сам. Преподаватель видит поток целиком — кто идёт вперёд, кто
            застрял и на каком именно тесте — без экспорта таблиц и ручного пересчёта.
          </p>
          <ul className="mt-2 flex flex-col gap-3">
            {BULLETS.map(({ icon: Icon, text }) => (
              <li key={text} className="flex items-center gap-3 text-sm text-foreground">
                <span className="flex size-6 shrink-0 items-center justify-center rounded-md bg-surface-muted">
                  <Icon className="size-3.5 text-brand" />
                </span>
                {text}
              </li>
            ))}
          </ul>
        </Reveal>
        <Reveal delay={120}>
          <GroupProgress />
        </Reveal>
      </div>
    </section>
  );
}

const ROWS = [
  { nickname: "kate_py", progress: 92, needsAttention: false },
  { nickname: "n1kolay", progress: 74, needsAttention: false },
  { nickname: "d.ivanova", progress: 41, needsAttention: true },
  { nickname: "sam_92", progress: 88, needsAttention: false },
];

// Пример, не отчёт — конкретные ники и проценты придуманы для иллюстрации
// (см. CLAUDE.md, "Шаг 8"). Прогресс — bg-brand, не bg-primary: дорожка
// нейтральная, ember в прогресс-барах не появляется никогда.
function GroupProgress() {
  return (
    <div className="rounded-lg border border-border bg-surface">
      <div className="flex items-center gap-3 border-b border-border px-5 py-4">
        <div className="min-w-0">
          <p className="font-mono text-[15px] font-bold tracking-tight">Алгоритмы и структуры данных</p>
          <p className="mt-1 font-mono text-[11px] text-muted-foreground">24 студента · поток 2026</p>
        </div>
        <Badge variant="outline" className="ml-auto shrink-0 whitespace-nowrap font-mono text-[10.5px] font-normal">
          роль: преподаватель
        </Badge>
      </div>
      <div className="p-5">
        <div className="space-y-3.5">
          {ROWS.map((r) => (
            <div key={r.nickname} className="flex items-center gap-4">
              <span className="w-24 shrink-0 truncate font-mono text-[12.5px]">{r.nickname}</span>
              <span className="h-1.5 flex-1 overflow-hidden rounded-full bg-muted">
                <span className={cn("block h-full rounded-full", r.needsAttention ? "bg-state" : "bg-brand")} style={{ width: `${r.progress}%` }} />
              </span>
              <span className="w-10 shrink-0 text-right font-mono text-xs text-muted-foreground">{r.progress}%</span>
            </div>
          ))}
        </div>
        <div className="mt-5 flex items-center gap-2.5 rounded-md border bg-muted/50 px-3.5 py-2.5">
          <ClipboardCheck className="size-4 shrink-0 text-state" />
          <span className="text-[12.5px]">3 сабмита ждут ручной проверки</span>
        </div>
      </div>
    </div>
  );
}
