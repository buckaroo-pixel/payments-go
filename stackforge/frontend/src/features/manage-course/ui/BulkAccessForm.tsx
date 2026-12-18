"use client";

import { useActionState } from "react";
import { grantCourseAccessBulk, type BulkAccessState } from "../api/manage-course";
import { Button } from "@/shared/ui/button";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";

const initial: BulkAccessState = {};

// Запись на курс списком: ники и почты через перевод строки или запятую
// (до 200 за раз). Итог — кто записан, кого не нашли, на ком сорвалось.
export function BulkAccessForm({ courseId }: { courseId: number }) {
  const [state, formAction, pending] = useActionState(grantCourseAccessBulk.bind(null, courseId), initial);
  const done = state.enrolled !== undefined;

  return (
    <form action={formAction} className="flex max-w-md flex-col gap-2">
      <Label htmlFor="bulk-logins">Записать списком</Label>
      <Textarea
        id="bulk-logins"
        name="logins"
        rows={4}
        placeholder={"ник или почта — по одному на строке\nivan_p\nanna@example.com"}
        className="font-mono text-[12px]"
      />
      {state.error && <p className="text-sm text-destructive">{state.error}</p>}
      {done && (
        <ul className="space-y-0.5 font-mono text-[12px]">
          <li className="text-success">записано: {state.enrolled!.length}</li>
          {state.notFound!.length > 0 && <li className="text-destructive">не найдены: {state.notFound!.join(", ")}</li>}
          {state.failed!.length > 0 && <li className="text-destructive">не удалось: {state.failed!.join(", ")}</li>}
        </ul>
      )}
      <Button type="submit" variant="outline" disabled={pending} className="self-start">
        {pending ? "Записываем…" : "Записать список"}
      </Button>
    </form>
  );
}
