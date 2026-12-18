import { cn } from "cn";
import { Reveal } from "@/shared/ui/Reveal";
import { Eyebrow } from "@/shared/ui/kit";

// Цвет каждого шага — тот же порядок, что и в самом знаке StackForge (три
// шеврона снизу вверх: brand → state → primary) — таймлайн буквально
// повторяет форму логотипа, а не просто пронумерован.
const STEPS = [
  {
    title: "Передаёте материалы",
    body: "Программа, методички, задачи и критерии оценки — в любом виде, в котором они у вас уже есть.",
    ring: "border-brand/30 text-brand",
  },
  {
    title: "Мы собираем курс",
    body: "Разбиваем на уроки, пишем тест-кейсы и чекеры, прогоняем каждый в песочнице. Вы согласуете результат до публикации.",
    ring: "border-state/40 text-state",
  },
  {
    title: "Ведёте поток",
    body: "Приглашаете студентов, смотрите прогресс группы и забираете на ручную проверку то, что не сводится к тестам.",
    ring: "border-brand bg-brand-soft text-brand",
  },
] as const;

// Не сетка из одинаковых карточек с иконками — числовой таймлайн с
// соединительной линией, ближе к тому, как устроен сам флоу (шаг за шагом),
// а не набор параллельных фич.
export function HowItWorks() {
  return (
    <section id="how" className="border-t border-border bg-surface-muted">
      <div className="mx-auto max-w-content px-4 py-24 sm:px-6">
        <Reveal className="max-w-md">
          <Eyebrow tone="brand">как это устроено</Eyebrow>
          <h2 className="mt-3 font-mono text-2xl font-bold tracking-tight sm:text-3xl">Курс собираем мы — вы ведёте поток</h2>
          <p className="mt-4 text-[15px] leading-relaxed text-muted-foreground">
            Методисту не нужно осваивать конструктор и писать чекеры. Программа приходит от вас, сборка и
            автопроверка — наша работа.
          </p>
        </Reveal>
        <div className="relative mt-14 grid gap-10 sm:grid-cols-3 sm:gap-8">
          <div aria-hidden className="absolute top-5 right-0 left-0 hidden h-px bg-border sm:block" />
          {STEPS.map((step, i) => (
            <Reveal key={step.title} delay={i * 150} className="relative flex flex-col gap-3">
              <span className={cn("relative z-10 flex size-10 items-center justify-center rounded-full border-2 bg-surface font-mono text-sm font-medium", step.ring)}>
                {String(i + 1).padStart(2, "0")}
              </span>
              <h3 className="font-mono text-[17px] font-bold tracking-tight">{step.title}</h3>
              <p className="text-sm leading-relaxed text-muted-foreground">{step.body}</p>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}
