"use client";

import { useState, useTransition } from "react";
import { gradeSubmission } from "../api/grade-submission";
import { Button } from "@/shared/ui/button";
import { Textarea } from "@/shared/ui/textarea";

// Единственный ember на экране проверки — "Зачесть"; "Отклонить" — outline
// (см. CLAUDE.md, "Дизайн-система"). Комментарий обязателен только при
// отклонении — без него отказ доходит студенту голым, без объяснения, что
// чинить (проверяет и бэкенд, Submission.Grade, — это финальная граница,
// проверка здесь только чтобы не гонять запрос впустую).
export function GradeActions({ submissionId, onGraded }: { submissionId: number; onGraded: (passed: boolean) => void }) {
  const [comment, setComment] = useState("");
  const [error, setError] = useState<string>();
  const [pending, startTransition] = useTransition();

  function submit(passed: boolean) {
    setError(undefined);
    if (!passed && comment.trim() === "") {
      setError("При отклонении нужно объяснить, что не так — иначе студент не поймёт, что чинить.");
      return;
    }
    startTransition(async () => {
      try {
        await gradeSubmission(submissionId, passed, comment.trim() || undefined);
        onGraded(passed);
      } catch (err) {
        setError(err instanceof Error ? err.message : "не удалось оценить сабмит");
      }
    });
  }

  return (
    <div className="flex flex-col gap-2.5">
      <Textarea
        placeholder="Комментарий — обязателен при отклонении"
        value={comment}
        onChange={(e) => setComment(e.target.value)}
        disabled={pending}
        className="min-h-20 text-[13px]"
        aria-label="Комментарий к оценке"
      />
      {error && <p className="text-[12.5px] text-destructive">{error}</p>}
      <div className="flex gap-2.5">
        <Button onClick={() => submit(true)} disabled={pending} className="h-10 flex-1">
          {pending ? "Отправляем…" : "Зачесть"}
        </Button>
        <Button variant="outline" onClick={() => submit(false)} disabled={pending} className="h-10 flex-1">
          Отклонить
        </Button>
      </div>
    </div>
  );
}
