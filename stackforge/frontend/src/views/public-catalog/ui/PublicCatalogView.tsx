import Link from "next/link";
import { ArrowUpRight, BookOpen, Code2, Star, Terminal } from "lucide-react";
import { cn } from "cn";
import { listPublicCourses, courseTypeLabel, formatPrice, type PublicCourse } from "@/entities/course";
import { CourseCover } from "@/entities/course/ui/CourseCover";
import { EmptyState } from "@/shared/ui";
import { Card } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { markdownExcerpt, plural } from "@/shared/lib";

// Публичная витрина платформенных курсов — для гостя, без входа. Порядок и состав
// серверные (GET /public/courses): живые платформенные курсы, больше студентов
// выше. Вход нужен только чтобы записаться — это делается уже на странице курса.
export async function PublicCatalogView() {
  const courses = await listPublicCourses();

  return (
    <div className="mx-auto w-full max-w-content px-4 py-10 sm:px-6 sm:py-14">
      <Eyebrow tone="brand">каталог</Eyebrow>
      <h1 className="mt-2 max-w-3xl font-mono text-3xl font-bold leading-tight tracking-tight sm:text-4xl">Курсы для самостоятельного обучения</h1>
      <p className="mt-3 max-w-[65ch] text-muted-foreground">
        Автопроверка кода и настоящие Linux-окружения прямо в браузере. Учитесь в своём темпе — без дедлайнов, расписания и преподавателя на проводе.
      </p>

      <div className="mt-10">
        {courses.length === 0 ? (
          <EmptyState icon={BookOpen} title="Каталог скоро пополнится" description="Первые курсы появятся здесь — загляните позже." />
        ) : (
          <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {courses.map((c) => (
              <li key={c.slug} className="flex">
                <PublicCourseCard course={c} />
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

function PublicCourseCard({ course: c }: { course: PublicCourse }) {
  const sandbox = c.type === "ssh_sandbox";
  const TypeIcon = sandbox ? Terminal : Code2;
  return (
    <Card className="group relative w-full overflow-hidden transition-colors hover:border-brand/60">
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
          {c.rating_count ? (
            <span className="flex items-center gap-1 font-mono text-[11px] text-muted-foreground">
              <Star className="size-3.5 fill-current text-state" aria-hidden />
              {c.rating_average?.toLocaleString("ru-RU")} · {c.rating_count}
            </span>
          ) : null}
        </div>
        <div>
          <h2 className="font-mono text-[18px] font-bold leading-snug tracking-tight">
            <Link href={`/catalog/${c.slug}`} className="after:absolute after:inset-0 hover:text-brand">
              {c.title}
            </Link>
          </h2>
          <p className="mt-2 line-clamp-3 text-sm leading-relaxed text-muted-foreground">
            {c.description ? markdownExcerpt(c.description) : c.highlights.join(" · ")}
          </p>
        </div>
        <div className="mt-auto flex items-center justify-between gap-4 border-t pt-4">
          <span className="font-mono text-[12px] text-muted-foreground">
            {c.lessons_count} {plural(c.lessons_count, ["урок", "урока", "уроков"])} · {c.tasks_count}{" "}
            {plural(c.tasks_count, ["задача", "задачи", "задач"])}
          </span>
          <span className="flex items-center gap-1 font-mono text-[13px]">
            {formatPrice(c.price_rub)}
            <ArrowUpRight className="size-3.5 text-muted-foreground" aria-hidden />
          </span>
        </div>
      </div>
    </Card>
  );
}
