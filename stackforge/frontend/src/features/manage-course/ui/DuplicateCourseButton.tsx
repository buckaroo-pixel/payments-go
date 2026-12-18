"use client";

import { useTransition } from "react";
import { Copy } from "lucide-react";
import { toast } from "sonner";
import { duplicateCourse } from "../api/manage-course";
import { Button } from "@/shared/ui/button";

// Копия курса — всегда новый черновик, исходный не меняется; необратимого
// здесь нет (копию можно удалить), поэтому без подтверждения.
export function DuplicateCourseButton({ courseId }: { courseId: number }) {
  const [pending, startTransition] = useTransition();
  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      disabled={pending}
      onClick={() =>
        startTransition(async () => {
          const res = await duplicateCourse(courseId);
          if (res?.error) toast.error(res.error);
        })
      }
    >
      <Copy aria-hidden />
      {pending ? "Копируем…" : "Дублировать курс"}
    </Button>
  );
}
