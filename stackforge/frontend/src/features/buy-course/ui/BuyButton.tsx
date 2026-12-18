"use client";

import { useTransition } from "react";
import { toast } from "sonner";
import { Button } from "@/shared/ui/button";
import { purchaseCourse } from "../api/buy-course";

export function BuyButton({
  courseId, title, slug, label, variant = "default", size = "default",
}: {
  courseId: number;
  title: string;
  slug: string;
  label: string;
  variant?: "default" | "outline";
  size?: "default" | "sm";
}) {
  const [pending, startTransition] = useTransition();
  const devops = /dev[ -]?ops/i.test(slug + " " + title);

  return (
      <Button type="button" variant={variant} size={size} disabled={pending}
        onClick={() => startTransition(async () => {
          const result = await purchaseCourse(courseId);
          if (result.error) toast.error(result.error);
        })}>
        {pending ? "Открываем оплату…" : devops ? "Оплатить курс" : label}
      </Button>
  );
}
