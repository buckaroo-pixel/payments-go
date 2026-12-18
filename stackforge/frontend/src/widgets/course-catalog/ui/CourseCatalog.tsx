"use client";

import { useCallback } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { ArrowRight, ArrowUpRight, BookOpen, Check, Code2, Lock, Star, Terminal } from "lucide-react";
import { cn } from "cn";
import type { CourseAudience, CourseCatalogItem, CourseType } from "@/entities/course";
import { courseTypeLabel, formatPrice } from "@/entities/course/model/types";
import { EnrollButton } from "@/features/manage-course";
import { BuyButton } from "@/features/buy-course";
import { CourseCover } from "@/entities/course/ui/CourseCover";
import { CourseStateBadge } from "@/entities/course/ui/CourseStateBadge";
import { Card } from "@/shared/ui/card";
import { Button } from "@/shared/ui/button";
import { Progress } from "@/shared/ui/progress";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Eyebrow } from "@/shared/ui/kit";
import { markdownExcerpt, plural } from "@/shared/lib";

type Branch = "all" | CourseType;

// Витрина курсов. Порядок карточек и доступ — серверные (GET /courses/catalog):
// фронт не переставляет курсы, а только делит выдачу на «Мои» и остальные и
// даёт переключатель ветки. Ember на экране один — «Продолжить» у курса, на
// котором студент остановился (первый записанный непройденный: сервер уже
// ставит проходимые вперёд).
const BRANCH_KEYS = new Set<Branch>(["all", "code_judge", "ssh_sandbox"]);
const AUDIENCE_KEYS = new Set<CourseAudience>(["platform", "university"]);

export function CourseCatalog({ courses }: { courses: CourseCatalogItem[] }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const raw = searchParams.get("branch");
  const branch: Branch = raw && BRANCH_KEYS.has(raw as Branch) ? (raw as Branch) : "all";

  // Две вкладки каталога — по аудитории: «Платформенные» (наши курсы для
  // самостоятельного обучения) и «Курсы вуза». Выбор — в адресе (?audience=);
  // без него открывается вкладка первой карточки (сервер ставит проходимые
  // курсы вперёд, так что студент попадает туда, где учится).
  const platformCount = courses.filter((c) => c.audience === "platform").length;
  const rawAudience = searchParams.get("audience");
  const defaultAudience: CourseAudience = courses[0]?.audience ?? "platform";
  const audience: CourseAudience =
    rawAudience && AUDIENCE_KEYS.has(rawAudience as CourseAudience) ? (rawAudience as CourseAudience) : defaultAudience;

  const setParam = useCallback(
    (key: string, value: string | null) => {
      const params = new URLSearchParams(searchParams);
      if (value === null) params.delete(key);
      else params.set(key, value);
      const qs = params.toString();
      router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
    },
    [pathname, router, searchParams],
  );
  // Ветку (Код / DevOps) переключатель хранит в адресе, не в локальном
  // состоянии: иначе выбор слетает при обновлении страницы.
  const setBranch = (next: Branch) => setParam("branch", next === "all" ? null : next);

  if (courses.length === 0) {
    return <EmptyState icon={BookOpen} title="Курсов пока нет" description="Загляните позже — новые курсы появятся здесь." />;
  }

  const inAudience = courses.filter((c) => c.audience === audience);
  const hasBothBranches = new Set(inAudience.map((c) => c.type)).size > 1;
  const shown = branch === "all" ? inAudience : inAudience.filter((c) => c.type === branch);
  const mine = shown.filter((c) => c.enrolled);
  const rest = shown.filter((c) => !c.enrolled);
  const current = mine.find((c) => c.can_open && c.state !== "archived" && (c.progress ?? 0) < 100);

  return (
    <div className="flex flex-col gap-8">
      {platformCount > 0 && platformCount < courses.length && (
        <AudienceTabs
          value={audience}
          onChange={(a) => setParam("audience", a)}
          platform={platformCount}
          university={courses.length - platformCount}
        />
      )}
      {hasBothBranches && <BranchTabs value={branch} onChange={setBranch} courses={inAudience} />}
      {current && <ContinueBanner course={current} />}
      {mine.length > 0 && <CourseSection title="Мои курсы" courses={mine} />}
      {rest.length > 0 && <CourseSection title={mine.length > 0 ? "Другие курсы" : "Все курсы"} courses={rest} />}
      {shown.length === 0 && <EmptyState icon={BookOpen} title="В этой ветке курсов пока нет" description="Выберите другую вкладку." />}
    </div>
  );
}

function AudienceTabs({
  value,
  onChange,
  platform,
  university,
}: {
  value: CourseAudience;
  onChange: (a: CourseAudience) => void;
  platform: number;
  university: number;
}) {
  const items: { id: CourseAudience; label: string; count: number }[] = [
    { id: "platform", label: "Платформенные", count: platform },
    { id: "university", label: "Курсы вуза", count: university },
  ];
  return (
    <div role="tablist" aria-label="Каталог курсов" className="flex gap-6 border-b">
      {items.map((i) => (
        <button
          key={i.id}
          type="button"
          role="tab"
          aria-selected={value === i.id}
          onClick={() => onChange(i.id)}
          className={cn(
            "-mb-px border-b-2 px-1 pb-2.5 font-mono text-[13.5px] transition-colors",
            value === i.id ? "border-brand text-brand" : "border-transparent text-muted-foreground hover:text-foreground",
          )}
        >
          {i.label}
          <span className="ml-2 opacity-70">{i.count}</span>
        </button>
      ))}
    </div>
  );
}

function BranchTabs({ value, onChange, courses }: { value: Branch; onChange: (b: Branch) => void; courses: CourseCatalogItem[] }) {
  const items: { id: Branch; label: string; count: number }[] = [
    { id: "all", label: "Все", count: courses.length },
    { id: "code_judge", label: "Код", count: courses.filter((c) => c.type === "code_judge").length },
    { id: "ssh_sandbox", label: "DevOps", count: courses.filter((c) => c.type === "ssh_sandbox").length },
  ];
  return (
    <div role="group" aria-label="Ветка курсов" className="flex flex-wrap gap-2">
      {items
        .filter((i) => i.count > 0)
        .map((i) => (
          <button
            key={i.id}
            type="button"
            aria-pressed={value === i.id}
            onClick={() => onChange(i.id)}
            className={cn(
              "rounded border px-3 py-1.5 font-mono text-[12.5px] transition-colors",
              value === i.id ? "border-brand bg-brand-soft text-brand" : "bg-card text-muted-foreground hover:border-brand/60 hover:text-foreground",
            )}
          >
            {i.label}
            <span className="ml-2 opacity-70">{i.count}</span>
          </button>
        ))}
    </div>
  );
}

function ContinueBanner({ course: c }: { course: CourseCatalogItem }) {
  const sandbox = c.type === "ssh_sandbox";
  const progress = c.progress ?? 0;
  const started = progress > 0;
  return (
    <Card className={cn("overflow-hidden border-t-2", sandbox ? "border-t-state" : "border-t-brand")}>
      <div className="grid lg:grid-cols-[minmax(0,1.4fr)_minmax(280px,0.6fr)]">
        <div className="flex flex-col gap-3 p-6 sm:p-8">
          <Eyebrow tone={sandbox ? "state" : "brand"}>{started ? "продолжить обучение" : "начни здесь"}</Eyebrow>
          <h2 className="font-mono text-2xl font-bold leading-tight tracking-tight sm:text-3xl">{c.title}</h2>
          {c.highlights.length > 0 ? (
            <CourseHighlights items={c.highlights} className="max-w-[70ch]" />
          ) : (
            c.description && <p className="line-clamp-2 max-w-[70ch] text-sm text-muted-foreground">{markdownExcerpt(c.description)}</p>
          )}
          <p className="font-mono text-[12px] text-muted-foreground">{volume(c)}</p>
          {c.next_lesson && (
            <p className="truncate text-[13px]">
              Дальше: <span className="text-muted-foreground">{c.next_lesson.title}</span>
            </p>
          )}
        </div>
        <div className="flex flex-col justify-center gap-4 border-t bg-muted/40 p-6 sm:p-8 lg:border-l lg:border-t-0">
          <div>
            <div className="flex items-baseline justify-between">
              <Eyebrow>твой прогресс</Eyebrow>
              <span className="font-mono text-[28px] leading-none">{progress}%</span>
            </div>
            <Progress value={progress} className="mt-3 h-2" />
          </div>
          <Button className="h-11 gap-2" asChild>
            <Link href={c.next_lesson ? `/courses/${c.id}/lessons/${c.next_lesson.id}` : `/courses/${c.id}`}>
              {started ? "Продолжить" : "Начать курс"}
              <ArrowRight className="size-4" />
            </Link>
          </Button>
        </div>
      </div>
    </Card>
  );
}

// CourseHighlights — пункты курса в витрине: показываются целиком, без обрезки
// (поэтому их число и длина ограничены на сервере).
function CourseHighlights({ items, className }: { items: string[]; className?: string }) {
  return (
    <ul className={cn("flex flex-col gap-2", className)}>
      {items.map((item, i) => (
        <li key={i} className="flex items-start gap-2 text-sm leading-snug text-muted-foreground">
          <Check className="mt-0.5 size-3.5 shrink-0 text-brand" aria-hidden />
          <span>{item}</span>
        </li>
      ))}
    </ul>
  );
}

function CourseSection({ title, courses }: { title: string; courses: CourseCatalogItem[] }) {
  return (
    <section>
      <Eyebrow className="mb-3">
        {title} · {courses.length}
      </Eyebrow>
      <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {courses.map((c) => (
          <li key={c.id} className="flex">
            <CourseCard course={c} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function volume(c: CourseCatalogItem) {
  const base = `${c.lessons_count} ${plural(c.lessons_count, ["урок", "урока", "уроков"])} · ${c.tasks_count} ${plural(c.tasks_count, ["задача", "задачи", "задач"])}`;
  // Счётчик записанных — только когда он есть: «0 студентов» ничего не говорит.
  return c.students_count > 0 ? `${base} · ${c.students_count} ${plural(c.students_count, ["студент", "студента", "студентов"])}` : base;
}

function CourseCard({ course: c }: { course: CourseCatalogItem }) {
  const sandbox = c.type === "ssh_sandbox";
  const TypeIcon = sandbox ? Terminal : Code2;
  const done = c.progress === 100;

  return (
    <Card className="group w-full overflow-hidden transition-colors hover:border-brand/60">
      <CourseCover sandbox={sandbox} className="h-36" />
      <div className="flex flex-1 flex-col gap-4 p-5">
        <div className="flex flex-wrap items-center gap-2">
          <span
            className={cn(
              "flex items-center gap-1.5 rounded border px-2 py-0.5 font-mono text-[11px]",
              sandbox ? "bg-state-soft text-state" : "bg-brand-soft text-brand",
            )}
          >
            <TypeIcon className="size-3.5" aria-hidden />
            {courseTypeLabel[c.type]}
          </span>
          {c.state !== "live" && <CourseStateBadge state={c.state} />}
          {c.audience === "platform" && (
            <span className="rounded border px-2 py-0.5 font-mono text-[11px] text-foreground">{formatPrice(c.price_rub)}</span>
          )}
          {c.rating_count ? (
            <span className="flex items-center gap-1 font-mono text-[11px] text-muted-foreground">
              <Star className="size-3.5 fill-current text-state" aria-hidden />
              {c.rating_average?.toLocaleString("ru-RU")} · {c.rating_count}
            </span>
          ) : null}
          {done && (
            <span className="flex items-center gap-1 font-mono text-[11px] text-success">
              <Check className="size-3.5" aria-hidden />
              пройден
            </span>
          )}
        </div>
        <div>
          <h2 className="font-mono text-[18px] font-bold leading-snug tracking-tight">{c.title}</h2>
          {c.highlights.length > 0 ? (
            <CourseHighlights items={c.highlights} className="mt-3" />
          ) : (
            <p className="mt-2 line-clamp-3 text-sm leading-relaxed text-muted-foreground">
              {c.description ? markdownExcerpt(c.description) : "Описание курса пока готовится."}
            </p>
          )}
        </div>
        <div className="mt-auto flex flex-col gap-4">
          {c.progress !== undefined ? (
            <div>
              <div className="mb-2 flex justify-between font-mono text-[12px] text-muted-foreground">
                <span>{done ? "курс пройден" : "пройдено"}</span>
                <span className={done ? "text-success" : "text-foreground"}>{c.progress}%</span>
              </div>
              <Progress value={c.progress} className="h-1.5" />
            </div>
          ) : null}
          <div className="flex items-center justify-between gap-4 border-t pt-4">
            <span className="font-mono text-[12px] text-muted-foreground">{volume(c)}</span>
            {c.can_open ? (
              <Button variant="outline" size="sm" asChild>
                <Link href={`/courses/${c.id}`}>
                  {c.enrolled && !done ? "Продолжить" : "Открыть"}
                  <ArrowUpRight />
                </Link>
              </Button>
            ) : c.enroll_mode === "open" ? (
              <EnrollButton courseId={c.id} variant="outline" size="sm" />
            ) : c.enroll_mode === "buy" ? (
              <BuyButton title={c.title} slug={c.slug} courseId={c.id} label={`Купить · ${formatPrice(c.price_rub)}`} variant="outline" size="sm" />
            ) : (
              <span className="flex items-center gap-1.5 text-[13px] text-muted-foreground">
                <Lock className="size-3.5" aria-hidden />
                {c.enroll_mode === "paid" ? "доступ выдаёт администратор" : c.enroll_mode === "closed" ? "набор закрыт" : "по приглашению"}
              </span>
            )}
          </div>
        </div>
      </div>
    </Card>
  );
}
