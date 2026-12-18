import { Check, GraduationCap, Target } from "lucide-react";
import { Card, CardContent } from "@/shared/ui/card";
import { Reveal } from "@/shared/ui/Reveal";

const AUDIENCES = [
  {
    icon: GraduationCap,
    title: "Вузам и учебным центрам",
    items: [
      "Курс по вашей программе — собираем и поддерживаем мы",
      "Группы, потоки и роли преподавателей",
      "Прогресс каждого студента по урокам, а не по баллам",
      "Проверка решений не отнимает вечера",
    ],
  },
  {
    icon: Target,
    title: "Разработчикам",
    items: [
      "Каталог задач вне курсов — по веткам и сложности",
      "Ранги кю и дан вместо абстрактных бейджей",
      "Дуэли: дружеские и рейтинговые, с Эло",
      "Сезонный лидерборд, который обнуляется каждый месяц",
    ],
  },
];

// Два входа в платформу — не одна аудитория. Вуз покупает готовый курс,
// разработчик приходит сам решать задачи; у каждого свой список того, что
// для него в платформе есть.
export function Audiences() {
  return (
    <section className="mx-auto max-w-content px-4 py-24 sm:px-6">
      <div className="grid gap-5 md:grid-cols-2">
        {AUDIENCES.map((c, i) => (
          <Reveal key={c.title} delay={i * 120}>
            <Card className="h-full">
              <CardContent className="p-6">
                <div className="flex size-11 items-center justify-center rounded-md border">
                  <c.icon className="size-5 text-brand" />
                </div>
                <h3 className="mt-4 font-mono text-[18px] font-bold tracking-tight">{c.title}</h3>
                <ul className="mt-4 flex flex-col gap-2.5">
                  {c.items.map((item) => (
                    <li key={item} className="flex gap-2.5">
                      <Check className="mt-0.5 size-4 shrink-0 text-success" />
                      <span className="text-sm leading-relaxed text-muted-foreground">{item}</span>
                    </li>
                  ))}
                </ul>
              </CardContent>
            </Card>
          </Reveal>
        ))}
      </div>
    </section>
  );
}
