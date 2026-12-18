"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { Button } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { Progress } from "@/shared/ui/progress";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";
import { enrollUser, unenrollUser } from "../api/manage-user";

export interface EnrollmentRow {
  course_id: number;
  course_title: string;
  progress: number;
  completed_at: string | null;
  enrolled_at: string;
}

// Записи пользователя на курсы: прогресс, снятие записи (с подтверждением —
// доступ к материалам пропадёт, сдачи останутся) и запись на ещё один курс.
// options — курсы, на которые можно записать (не черновики, без уже
// записанных): список собирает сервер страницы.
export function UserEnrollments({
  userId,
  enrollments,
  options,
}: {
  userId: number;
  enrollments: EnrollmentRow[];
  options: { id: number; title: string }[];
}) {
  const [courseId, setCourseId] = useState("");
  const [pending, startTransition] = useTransition();

  function add() {
    const id = Number(courseId);
    if (!id) return;
    startTransition(async () => {
      const res = await enrollUser(userId, id);
      if (res.error) toast.error(res.error);
      else {
        toast.success("Записан на курс");
        setCourseId("");
      }
    });
  }

  async function remove(id: number) {
    const res = await unenrollUser(userId, id);
    if (res.error) toast.error(res.error);
    else toast.success("Запись снята");
  }

  return (
    <div className="flex flex-col gap-3">
      {enrollments.length === 0 ? (
        <p className="text-[13px] text-muted-foreground">Не записан ни на один курс.</p>
      ) : (
        <ul className="divide-y rounded-md border">
          {enrollments.map((e) => (
            <li key={e.course_id} className="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:gap-4">
              <div className="min-w-0 flex-1">
                <div className="truncate font-mono text-[13px]">{e.course_title || `Курс #${e.course_id}`}</div>
                <div className="mt-0.5 font-mono text-[11.5px] text-muted-foreground">
                  с <LocalDateTime value={e.enrolled_at} options={{ day: "numeric", month: "long", year: "numeric" }} />
                  {e.completed_at && " · пройден"}
                </div>
              </div>
              <div className="flex items-center gap-3 sm:w-52">
                <Progress value={e.progress} className="h-1.5 flex-1" />
                <span className="w-9 text-right font-mono text-[12px]">{e.progress}%</span>
              </div>
              <ConfirmDialog
                trigger={
                  <Button type="button" variant="ghost" size="xs" className="text-danger hover:text-danger">
                    Снять
                  </Button>
                }
                title="Снять запись с курса?"
                description="Доступ к материалам курса пропадёт. Сданные решения сохранятся — при повторной записи прогресс вернётся."
                confirmLabel="Снять запись"
                pendingLabel="Снимаем…"
                onConfirm={() => remove(e.course_id)}
              />
            </li>
          ))}
        </ul>
      )}

      {options.length > 0 && (
        <div className="flex max-w-md items-center gap-2">
          <Select value={courseId} onValueChange={setCourseId} disabled={pending}>
            <SelectTrigger className="flex-1" aria-label="Курс для записи">
              <SelectValue placeholder="Записать на курс…" />
            </SelectTrigger>
            <SelectContent>
              {options.map((c) => (
                <SelectItem key={c.id} value={String(c.id)}>
                  {c.title}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button type="button" variant="outline" disabled={pending || !courseId} onClick={add} className="shrink-0">
            {pending ? "Записываем…" : "Записать"}
          </Button>
        </div>
      )}
    </div>
  );
}
