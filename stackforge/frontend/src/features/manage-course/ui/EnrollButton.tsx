"use client";

import { useTransition } from "react";
import { toast } from "sonner";
import { enrollInCourse } from "../api/manage-course";
import { Button } from "@/shared/ui/button";

// EnrollButton — запись на бесплатный платформенный курс одной кнопкой. Это
// настоящий CTA экрана, поэтому по умолчанию основной (ember) вариант; в
// карточках витрины, где CTA один на экран, передаётся outline.
export function EnrollButton({
  courseId,
  variant = "default",
  size = "default",
}: {
  courseId: number;
  variant?: "default" | "outline";
  size?: "default" | "sm";
}) {
  const [pending, startTransition] = useTransition();
  return (
    <Button
      type="button"
      variant={variant}
      size={size}
      disabled={pending}
      onClick={() =>
        startTransition(async () => {
          const res = await enrollInCourse(courseId);
          if (res?.error) toast.error(res.error);
        })
      }
    >
      {pending ? "Записываем…" : "Записаться"}
    </Button>
  );
}
