"use client";

import { useState, useTransition } from "react";
import { Star } from "lucide-react";
import { toast } from "sonner";
import { cn } from "cn";
import { rateCourse, removeMyReview } from "../api/review-course";
import { Button } from "@/shared/ui/button";
import { Textarea } from "@/shared/ui/textarea";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";

const MAX = 2000;

// ReviewForm — оценка курса и отзыв (пятизвёздочная шкала + текст). Показывается
// записанным, кто уже начал курс; повторная отправка правит тот же отзыв.
export function ReviewForm({ courseId, initial }: { courseId: number; initial: { rating: number; body: string } | null }) {
  const [rating, setRating] = useState(initial?.rating ?? 0);
  const [hover, setHover] = useState(0);
  const [body, setBody] = useState(initial?.body ?? "");
  const [pending, startTransition] = useTransition();
  const shown = hover || rating;

  function save() {
    startTransition(async () => {
      const res = await rateCourse(courseId, rating, body);
      if (res.error) toast.error(res.error);
      else toast.success(initial ? "Отзыв обновлён" : "Спасибо за отзыв!");
    });
  }

  return (
    <div className="flex flex-col gap-3">
      <div role="radiogroup" aria-label="Оценка курса" className="flex gap-1" onMouseLeave={() => setHover(0)}>
        {[1, 2, 3, 4, 5].map((n) => (
          <button
            key={n}
            type="button"
            role="radio"
            aria-checked={rating === n}
            aria-label={`${n} из 5`}
            onClick={() => setRating(n)}
            onMouseEnter={() => setHover(n)}
            className="rounded p-0.5 kbd:ring-[3px] kbd:ring-ring"
          >
            <Star className={cn("size-6", n <= shown ? "fill-current text-state" : "text-muted-foreground/50")} aria-hidden />
          </button>
        ))}
      </div>
      <Textarea
        value={body}
        onChange={(e) => setBody(e.target.value)}
        maxLength={MAX}
        rows={3}
        placeholder="Что понравилось, чего не хватило? (необязательно)"
        aria-label="Текст отзыва"
      />
      <div className="flex items-center gap-2">
        <Button type="button" variant="outline" disabled={pending || rating === 0} onClick={save}>
          {pending ? "Сохраняем…" : initial ? "Обновить отзыв" : "Оставить отзыв"}
        </Button>
        {initial && (
          <ConfirmDialog
            trigger={
              <Button type="button" variant="ghost" disabled={pending}>
                Удалить
              </Button>
            }
            title="Удалить отзыв?"
            description="Оценка и текст исчезнут из курса. Оставить новый отзыв можно в любой момент."
            confirmLabel="Удалить"
            pendingLabel="Удаляем…"
            onConfirm={async () => {
              const res = await removeMyReview(courseId);
              if (res.error) {
                toast.error(res.error);
                throw new Error(res.error);
              }
            }}
          />
        )}
      </div>
    </div>
  );
}
