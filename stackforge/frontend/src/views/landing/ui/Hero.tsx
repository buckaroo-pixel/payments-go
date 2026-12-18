import { ArrowRight, Play } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Reveal } from "@/shared/ui/Reveal";
import { RequestDemoDialog } from "@/features/request-demo";
import { AuthLink } from "@/widgets/auth-sheet";
import { HeroPanel } from "./HeroPanel";

export function Hero() {
  return (
    <section className="blueprint relative overflow-hidden border-b border-border">
      {/* Увеличенный фирменный знак фоном — не градиентный блоб "по
          умолчанию", а сам бренд-мотив (три восходящих шеврона), почти
          невидимый, только текстура за текстом. Скрыт на мобильных: на узких
          экранах декор либо съезжает за пределы блока, либо просто отъедает
          и без того тесное место у текста — декор без функции там не нужен. */}
      <svg
        viewBox="0 0 36 36"
        aria-hidden
        className="pointer-events-none absolute -top-24 right-[-10%] hidden h-[640px] w-[640px] opacity-[0.08] sm:right-[-4%] sm:block"
        fill="none"
        strokeWidth={1.4}
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M4,32 L18,24 L32,32" className="stroke-brand" />
        <path d="M8,21 L18,13 L28,21" className="stroke-state" />
        <path d="M12,10 L18,2 L24,10" className="stroke-primary" />
      </svg>

      <div className="relative mx-auto grid max-w-content gap-16 px-4 py-20 sm:px-6 lg:grid-cols-[1.1fr_1fr] lg:items-center lg:py-28">
        <div className="flex flex-col items-start gap-6">
          <span className="rounded-md border border-brand/25 bg-brand-soft px-3 py-1 font-mono text-[11px] text-brand">
            LMS для учебных заведений
          </span>
          <h1 className="font-mono text-4xl leading-[1.1] font-bold tracking-tight sm:text-5xl">
            Код проверяет машина.
            <br />
            Инфраструктуру — тоже.
          </h1>
          <p className="max-w-md text-lg text-muted-foreground">
            Вы передаёте материалы курса — мы собираем из них уроки с автопроверкой: движок для кода
            гоняет тест-кейсы, движок для инфраструктуры поднимает SSH-песочницу прямо в браузере. Вузу
            остаётся смотреть, кто и как учится.
          </p>
          <div className="flex flex-wrap items-center gap-3">
            <RequestDemoDialog>
              <Button size="lg">
                Запросить демо для вуза
                <ArrowRight />
              </Button>
            </RequestDemoDialog>
            <Button asChild variant="outline" size="lg">
              <AuthLink mode="sign-up" href="/login?tab=sign-up">
                <Play className="fill-current" />
                Попробовать додзё
              </AuthLink>
            </Button>
          </div>
          <p className="font-mono text-[11.5px] text-muted-foreground">регистрация занимает минуту · карта не нужна</p>
        </div>

        <Reveal delay={150} className="relative">
          <HeroPanel />
        </Reveal>
      </div>
    </section>
  );
}

