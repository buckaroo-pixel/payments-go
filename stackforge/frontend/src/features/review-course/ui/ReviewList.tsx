"use client";

import { useState, useTransition } from "react";
import Link from "next/link";
import { toast } from "sonner";
import { loadMoreReviews, removeReviewAsAdmin } from "../api/review-course";
import { Stars } from "./Stars";
import type { Review } from "@/entities/review";
import { Button } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

// ReviewList — отзывы курса, новые сверху; «Показать ещё» дописывает следующую
// страницу. Порядок серверный, фронт его не меняет. Админ видит «Удалить» на
// любом отзыве (модерация).
export function ReviewList({ courseId, initial, nextCursor, admin }: { courseId: number; initial: Review[]; nextCursor?: number; admin: boolean }) {
  const [items, setItems] = useState(initial);
  const [cursor, setCursor] = useState(nextCursor);
  const [pending, startTransition] = useTransition();

  function more() {
    if (cursor === undefined) return;
    startTransition(async () => {
      try {
        const page = await loadMoreReviews(courseId, cursor);
        // Отзыв, появившийся между страницами, мог сдвинуть выдачу — повторы по id отбрасываем.
        setItems((prev) => [...prev, ...page.items.filter((r) => !prev.some((p) => p.id === r.id))]);
        setCursor(page.next_cursor);
      } catch {
        toast.error("Не удалось загрузить отзывы — повторите");
      }
    });
  }

  return (
    <div className="flex flex-col gap-4">
      <ul className="flex flex-col divide-y rounded border">
        {items.map((r) => (
          <li key={r.id} className="flex flex-col gap-2 p-4">
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <Stars value={r.rating} />
              <Link href={`/users/${encodeURIComponent(r.nickname)}`} className="font-mono text-[13px] hover:text-brand">
                {r.author_name || `@${r.nickname}`}
              </Link>
              {r.mine && <span className="font-mono text-[11px] text-brand">ваш отзыв</span>}
              <span className="ml-auto font-mono text-[12px] text-muted-foreground">
                <LocalDateTime value={r.created_at} options={{ day: "numeric", month: "long", year: "numeric" }} />
              </span>
            </div>
            {r.body && <p className="whitespace-pre-line text-sm leading-relaxed">{r.body}</p>}
            {admin && !r.mine && (
              <div>
                <ConfirmDialog
                  trigger={
                    <Button type="button" variant="ghost" size="sm" className="text-danger hover:text-danger">
                      Удалить отзыв
                    </Button>
                  }
                  title="Удалить отзыв?"
                  description={`Отзыв ${r.author_name || `@${r.nickname}`} будет удалён, оценка выйдет из рейтинга курса.`}
                  confirmLabel="Удалить"
                  pendingLabel="Удаляем…"
                  onConfirm={async () => {
                    const res = await removeReviewAsAdmin(courseId, r.user_id);
                    if (res.error) {
                      toast.error(res.error);
                      throw new Error(res.error);
                    }
                    setItems((prev) => prev.filter((p) => p.id !== r.id));
                  }}
                />
              </div>
            )}
          </li>
        ))}
      </ul>
      {cursor !== undefined && (
        <Button type="button" variant="outline" className="w-fit" disabled={pending} onClick={more}>
          {pending ? "Загружаем…" : "Показать ещё"}
        </Button>
      )}
    </div>
  );
}
