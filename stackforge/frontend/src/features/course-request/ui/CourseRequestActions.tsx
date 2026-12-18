"use client";

import { useTransition } from "react";
import { toast } from "sonner";
import { claimCourseRequest, closeCourseRequest } from "../api/course-request";
import type { CourseRequestState } from "@/entities/course-request";
import { Button } from "@/shared/ui/button";

export function CourseRequestActions({ id, state }: { id: number; state: CourseRequestState }) {
  const [pending, startTransition] = useTransition();
  if (state === "closed") return null;

  const claim = state === "new";
  function run() {
    startTransition(async () => {
      try {
        await (claim ? claimCourseRequest(id) : closeCourseRequest(id));
      } catch (err) {
        toast.error(err instanceof Error ? err.message : "не удалось изменить заявку");
      }
    });
  }

  return (
    <Button variant="outline" size="xs" onClick={run} disabled={pending}>
      {claim ? "взять в работу" : "закрыть"}
    </Button>
  );
}
