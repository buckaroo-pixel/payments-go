import { MessageSquare } from "lucide-react";
import { listReviews } from "@/entities/review";
import { ReviewForm, ReviewList, Stars } from "@/features/review-course";
import { Eyebrow } from "@/shared/ui/kit";
import { plural } from "@/shared/lib";

// Отзывы о платформенном курсе: сводка оценки, форма для тех, кто начал курс, и
// список. Блок без данных не рисуется: если отзывов нет и оставить его
// пока нельзя, раздела на странице нет вовсе.
export async function CourseReviews({
  accessToken,
  courseId,
  canReview,
  admin,
}: {
  accessToken: string;
  courseId: number;
  canReview: boolean;
  admin: boolean;
}) {
  const page = await listReviews(accessToken, courseId);
  if (page.total_count === 0 && !canReview) return null;

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <MessageSquare className="size-4 text-brand" aria-hidden />
        <h2 className="font-mono text-[15px] font-bold">Отзывы</h2>
        {page.summary.count > 0 && (
          <span className="flex items-center gap-2 font-mono text-[13px]">
            <Stars value={page.summary.average} />
            {page.summary.average.toLocaleString("ru-RU")}
            <span className="text-muted-foreground">
              · {page.summary.count} {plural(page.summary.count, ["отзыв", "отзыва", "отзывов"])}
            </span>
          </span>
        )}
      </div>
      {canReview && (
        <div className="rounded border p-4">
          <Eyebrow className="mb-3">{page.mine ? "ваш отзыв" : "оцените курс"}</Eyebrow>
          <ReviewForm courseId={courseId} initial={page.mine} />
        </div>
      )}
      {page.items.length > 0 && <ReviewList courseId={courseId} initial={page.items} nextCursor={page.next_cursor} admin={admin} />}
    </section>
  );
}
