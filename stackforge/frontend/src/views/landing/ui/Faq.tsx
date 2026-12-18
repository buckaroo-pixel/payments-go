import { cn } from "cn";
import { QUESTIONS } from "../model/faq";
import { Reveal } from "@/shared/ui/Reveal";
import { Eyebrow } from "@/shared/ui/kit";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/shared/ui/accordion";



// Самый длинный ответ — по нему резервируется высота блока.
const LONGEST = QUESTIONS.reduce((best, f, i) => (f.a.length > QUESTIONS[best].a.length ? i : best), 0);

function FaqList({ className, defaultValue, placeholder }: { className?: string; defaultValue?: string; placeholder?: boolean }) {
  return (
    <Accordion
      type="single"
      collapsible
      defaultValue={defaultValue}
      className={cn("w-full", className)}
      aria-hidden={placeholder || undefined}
      inert={placeholder || undefined}
    >
      {QUESTIONS.map((f, i) => (
        <AccordionItem key={f.q} value={`q${i}`}>
          <AccordionTrigger className="text-left text-[15px] font-medium hover:no-underline">{f.q}</AccordionTrigger>
          <AccordionContent className="text-sm leading-relaxed text-muted-foreground">{f.a}</AccordionContent>
        </AccordionItem>
      ))}
    </Accordion>
  );
}

export function Faq() {
  return (
    <section id="faq" className="border-t border-border bg-surface-muted">
      <div className="mx-auto grid max-w-content gap-12 px-4 py-24 sm:px-6 lg:grid-cols-[1fr_1.3fr]">
        <Reveal>
          <Eyebrow tone="brand">вопросы</Eyebrow>
          <h2 className="mt-3 font-mono text-2xl font-bold tracking-tight sm:text-3xl">Коротко о важном</h2>
        </Reveal>
        <Reveal delay={100}>
          {/* Высота блока фиксирована: под настоящим аккордеоном в той же
              ячейке сетки лежит невидимая копия с раскрытым самым длинным
              ответом — блок всегда её высоты, и раскрытие вопроса не сдвигает
              страницу. Открыт максимум один вопрос (type="single"). */}
          <div className="grid">
            <FaqList className="col-start-1 row-start-1" />
            <FaqList className="invisible col-start-1 row-start-1" defaultValue={`q${LONGEST}`} placeholder />
          </div>
        </Reveal>
      </div>
    </section>
  );
}
