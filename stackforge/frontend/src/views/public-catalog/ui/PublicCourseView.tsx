import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, ArrowRight, Check, Code2, Star, Terminal } from "lucide-react";
import { cn } from "cn";
import { auth } from "@/auth";
import { isUsableSession } from "@/shared/session";
import { getPublicCourse, courseTypeLabel, formatPrice } from "@/entities/course";
import { Markdown } from "@/shared/ui";
import { Button } from "@/shared/ui/button";
import { Card } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";
import { plural, markdownExcerpt } from "@/shared/lib";
import { AuthLink } from "@/widgets/auth-sheet";
import { JsonLd } from "@/shared/seo/JsonLd";
import { SITE_NAME, absoluteUrl } from "@/shared/seo/site";

// Страница платформенного курса для гостя: что внутри, программа, цена, отзывы.
// Вошедшему вместо регистрации — переход в сам курс. Записывается человек уже
// в приложении (бесплатный курс — одной кнопкой, платный — доступ выдаёт
// администратор): публичная страница ничего не создаёт.
export async function PublicCourseView({ slug }: { slug: string }) {
  const course = await getPublicCourse(slug);
  if (!course) notFound();

  const session = await auth();
  const signedIn = isUsableSession(session);
  const target = `/courses/${course.course_id}`;
  const signUp = `/login?tab=sign-up&callbackUrl=${encodeURIComponent(target)}`;
  const signIn = `/login?callbackUrl=${encodeURIComponent(target)}`;

  const sandbox = course.type === "ssh_sandbox";
  const TypeIcon = sandbox ? Terminal : Code2;
  const free = course.price_rub === 0;

  const pageUrl = absoluteUrl(`/catalog/${encodeURIComponent(course.slug)}`);
  const org = { "@type": "Organization", name: SITE_NAME, url: absoluteUrl("/") };

  return (
    <div className="mx-auto w-full max-w-content px-4 py-8 sm:px-6 sm:py-12">
      {/* Структурированные данные: курс с ценой, оценкой студентов и хлебными
          крошками — для расширенного сниппета. Оценка только если отзывы есть. */}
      <JsonLd
        data={[
          {
            "@context": "https://schema.org",
            "@type": "Course",
            name: course.title,
            description: markdownExcerpt(course.description || course.highlights.join(". "), 300),
            url: pageUrl,
            inLanguage: "ru",
            provider: org,
            offers: { "@type": "Offer", price: course.price_rub, priceCurrency: "RUB", availability: "https://schema.org/InStock", url: pageUrl },
            hasCourseInstance: { "@type": "CourseInstance", courseMode: "online", courseWorkload: `${course.lessons_count} уроков, ${course.tasks_count} задач` },
            ...(course.rating_count
              ? { aggregateRating: { "@type": "AggregateRating", ratingValue: course.rating_average, reviewCount: course.rating_count, bestRating: 5, worstRating: 1 } }
              : {}),
            ...(course.reviews.length > 0
              ? {
                  review: course.reviews.map((r) => ({
                    "@type": "Review",
                    author: { "@type": "Person", name: r.author },
                    datePublished: r.created_at,
                    reviewBody: r.body || undefined,
                    reviewRating: { "@type": "Rating", ratingValue: r.rating, bestRating: 5, worstRating: 1 },
                  })),
                }
              : {}),
          },
          {
            "@context": "https://schema.org",
            "@type": "BreadcrumbList",
            itemListElement: [
              { "@type": "ListItem", position: 1, name: "Курсы", item: absoluteUrl("/catalog") },
              { "@type": "ListItem", position: 2, name: course.title, item: pageUrl },
            ],
          },
        ]}
      />
      <Button variant="ghost" size="sm" asChild className="mb-4 -ml-2">
        <Link href="/catalog">
          <ArrowLeft aria-hidden />
          Все курсы
        </Link>
      </Button>

      <Card className={cn("overflow-hidden border-t-2", sandbox ? "border-t-state" : "border-t-brand")}>
        <div className="grid lg:grid-cols-[minmax(0,1.5fr)_minmax(300px,0.5fr)]">
          <section className="flex flex-col gap-5 p-6 sm:p-8">
            <div className="flex flex-wrap items-center gap-3">
              <span
                className={cn(
                  "flex items-center gap-1.5 rounded border px-2 py-0.5 font-mono text-[11px]",
                  sandbox ? "bg-state-soft text-state" : "bg-brand-soft text-brand",
                )}
              >
                <TypeIcon className="size-3.5" aria-hidden />
                {courseTypeLabel[course.type]}
              </span>
              {course.rating_count ? (
                <span className="flex items-center gap-1.5 font-mono text-[12px] text-muted-foreground">
                  <Star className="size-3.5 fill-current text-state" aria-hidden />
                  {course.rating_average?.toLocaleString("ru-RU")} · {course.rating_count}{" "}
                  {plural(course.rating_count, ["отзыв", "отзыва", "отзывов"])}
                </span>
              ) : null}
            </div>
            <h1 className="max-w-3xl font-mono text-3xl font-bold leading-tight tracking-tight sm:text-4xl">{course.title}</h1>
            {course.highlights.length > 0 && (
              <ul className="flex max-w-[70ch] flex-col gap-2">
                {course.highlights.map((h, i) => (
                  <li key={i} className="flex items-start gap-2 text-[15px] leading-snug">
                    <Check className="mt-0.5 size-4 shrink-0 text-brand" aria-hidden />
                    <span>{h}</span>
                  </li>
                ))}
              </ul>
            )}
            <dl className="flex flex-wrap gap-x-8 gap-y-3 font-mono text-[13px]">
              <Fact value={course.lessons_count} unit={["урок", "урока", "уроков"]} />
              <Fact value={course.tasks_count} unit={["задача", "задачи", "задач"]} />
              {course.students_count > 0 && <Fact value={course.students_count} unit={["студент", "студента", "студентов"]} />}
            </dl>
          </section>

          <aside className="flex flex-col justify-center gap-4 border-t bg-muted/40 p-6 sm:p-8 lg:border-l lg:border-t-0">
            <div>
              <Eyebrow>стоимость</Eyebrow>
              <div className="mt-1 font-mono text-[32px] leading-none">{formatPrice(course.price_rub)}</div>
            </div>
            {signedIn ? (
              <Button className="h-11 gap-2" asChild>
                <Link href={target}>
                  Перейти к курсу
                  <ArrowRight className="size-4" aria-hidden />
                </Link>
              </Button>
            ) : (
              <div className="flex flex-col gap-2">
                <Button className="h-11 gap-2" asChild>
                  <AuthLink mode="sign-up" href={signUp} callbackUrl={target}>
                    {free ? "Начать бесплатно" : "Зарегистрироваться"}
                    <ArrowRight className="size-4" aria-hidden />
                  </AuthLink>
                </Button>
                <p className="text-[12.5px] text-muted-foreground">
                  Уже есть аккаунт?{" "}
                  <AuthLink mode="sign-in" href={signIn} callbackUrl={target} className="text-brand hover:underline">
                    Войти
                  </AuthLink>
                </p>
              </div>
            )}
            <p className="text-[12.5px] leading-relaxed text-muted-foreground">
              {free
                ? "Курс бесплатный: после входа запишитесь одной кнопкой и учитесь в своём темпе."
                : course.purchasable
                  ? "Курс платный: после регистрации его можно купить на платформе."
                  : "Курс платный: после регистрации доступ к нему откроет администратор."}
            </p>
          </aside>
        </div>
      </Card>

      <div className="mt-10 grid grid-cols-1 gap-10 lg:grid-cols-[minmax(0,1.5fr)_minmax(280px,0.5fr)]">
        <div className="flex min-w-0 flex-col gap-10">
          {course.sections.length > 0 && (
            <section>
              <h2 className="mb-4 font-mono text-[15px] font-bold">Программа</h2>
              <div className="flex flex-col gap-5">
                {course.sections.map((s, i) => (
                  <div key={i}>
                    {s.title && <h3 className="mb-2 font-mono text-[12px] font-bold uppercase tracking-[0.1em] text-brand">{s.title}</h3>}
                    <ol className="divide-y rounded border">
                      {s.lessons.map((l, j) => (
                        <li key={j} className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                          <span className="min-w-0 truncate">{l.title}</span>
                          {l.tasks_count > 0 && (
                            <span className="shrink-0 font-mono text-[12px] text-muted-foreground">
                              {l.tasks_count} {plural(l.tasks_count, ["задача", "задачи", "задач"])}
                            </span>
                          )}
                        </li>
                      ))}
                    </ol>
                  </div>
                ))}
              </div>
            </section>
          )}

          {course.reviews.length > 0 && (
            <section>
              <h2 className="mb-4 font-mono text-[15px] font-bold">Отзывы</h2>
              <ul className="flex flex-col divide-y rounded border">
                {course.reviews.map((r, i) => (
                  <li key={i} className="flex flex-col gap-2 p-4">
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <span role="img" aria-label={`Оценка ${r.rating} из 5`} className="inline-flex gap-0.5 text-state">
                        {[1, 2, 3, 4, 5].map((n) => (
                          <Star key={n} className={cn("size-3.5", n <= r.rating ? "fill-current" : "text-muted-foreground/50")} aria-hidden />
                        ))}
                      </span>
                      <span className="font-mono text-[13px]">{r.author}</span>
                      <span className="ml-auto font-mono text-[12px] text-muted-foreground">
                        <LocalDateTime value={r.created_at} options={{ day: "numeric", month: "long", year: "numeric" }} />
                      </span>
                    </div>
                    {r.body && <p className="whitespace-pre-line text-sm leading-relaxed">{r.body}</p>}
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>

        {course.description && (
          <aside>
            <Card className="p-4">
              <Eyebrow className="mb-3">о курсе</Eyebrow>
              <Markdown className="text-[13.5px] text-muted-foreground">{course.description}</Markdown>
            </Card>
          </aside>
        )}
      </div>
    </div>
  );
}

function Fact({ value, unit }: { value: number; unit: [string, string, string] }) {
  return (
    <div className="flex items-baseline gap-2">
      <dt className="text-[22px] leading-none">{value}</dt>
      <dd className="text-muted-foreground">{plural(value, unit)}</dd>
    </div>
  );
}
