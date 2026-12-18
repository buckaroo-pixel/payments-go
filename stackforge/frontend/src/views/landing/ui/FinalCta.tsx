import { ArrowRight } from "lucide-react";
import { cn } from "cn";
import { RequestDemoDialog } from "@/features/request-demo";
import { Button } from "@/shared/ui/button";
import { Reveal } from "@/shared/ui/Reveal";
import { AuthLink } from "@/widgets/auth-sheet";

// Тот же порядок цветов и тот же стиль номера, что и в HowItWorks — эти три
// шага повторяют шаги оттуда одним и тем же визуальным языком.
const STEPS = [
  { label: "Регистрация", ring: "border-brand/30 text-brand" },
  { label: "Старт", ring: "border-state/40 text-state" },
  { label: "Результат", ring: "border-brand bg-brand-soft text-brand" },
] as const;

export function FinalCta() {
  return (
    <section className="blueprint relative overflow-hidden border-t border-border">
      <svg
        viewBox="0 0 36 36"
        aria-hidden
        className="pointer-events-none absolute top-1/2 right-[-8%] hidden h-80 w-80 -translate-y-1/2 opacity-[0.08] sm:block"
        fill="none"
        strokeWidth={1.6}
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M4,32 L18,24 L32,32" className="stroke-brand" />
        <path d="M8,21 L18,13 L28,21" className="stroke-state" />
        <path d="M12,10 L18,2 L24,10" className="stroke-primary" />
      </svg>

      <Reveal className="relative mx-auto flex max-w-content flex-col items-center gap-10 px-4 py-24 text-center sm:px-6 lg:flex-row lg:items-center lg:justify-between lg:text-left">
        <div className="flex flex-col items-center gap-8 sm:items-start sm:text-left">
          <h2 className="max-w-lg font-mono text-4xl font-bold tracking-tight sm:text-5xl">Готовы начать?</h2>
          <p className="mx-auto max-w-md text-lg text-muted-foreground sm:mx-0">
            Открытая регистрация. Первая задача с автопроверкой — сразу после входа.
          </p>
          <div className="flex flex-wrap items-center justify-center gap-3 sm:justify-start">
            <RequestDemoDialog>
              <Button size="lg" className="h-12 px-8 text-base">
                Запросить демо
                <ArrowRight />
              </Button>
            </RequestDemoDialog>
            <Button asChild variant="outline" size="lg" className="h-12 px-6 text-base">
              <AuthLink mode="sign-up" href="/login?tab=sign-up">
                Зарегистрироваться как разработчик
              </AuthLink>
            </Button>
          </div>
        </div>

        <div className="relative flex w-full max-w-3xl shrink-0 justify-between gap-10">
          <div aria-hidden className="absolute top-7 right-0 left-0 h-px bg-border" />
          {STEPS.map((step, i) => (
            <div key={step.label} className="relative flex flex-col items-center gap-4">
              <span className={cn("relative z-10 flex size-14 items-center justify-center rounded-full border-2 bg-surface font-mono text-lg font-medium", step.ring)}>
                {String(i + 1).padStart(2, "0")}
              </span>
              <span className="text-base font-medium whitespace-nowrap text-foreground">{step.label}</span>
            </div>
          ))}
        </div>
      </Reveal>
    </section>
  );
}
