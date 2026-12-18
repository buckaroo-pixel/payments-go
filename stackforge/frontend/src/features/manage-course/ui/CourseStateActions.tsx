"use client";

import { useActionState, useEffect } from "react";
import { toast } from "sonner";
import { publishCourse, archiveCourse, unarchiveCourse, type CourseFormState } from "../api/manage-course";
import type { CourseState } from "@/entities/course";
import { Button } from "@/shared/ui/button";

const initialState: CourseFormState = {};

// Ровно одно действие на экране, по текущему состоянию — не три кнопки
// сразу: draft->live необратим (см. backend), live<->archived оба
// разрешены. Ember уже занят "Сохранить" в EditCourseForm — здесь outline.
export function CourseStateActions({ courseId, state }: { courseId: number; state: CourseState }) {
  const action =
    state === "draft"
      ? publishCourse.bind(null, courseId)
      : state === "live"
        ? archiveCourse.bind(null, courseId)
        : unarchiveCourse.bind(null, courseId);
  const [formState, formAction, pending] = useActionState(action, initialState);

  useEffect(() => {
    if (formState.error) toast.error(formState.error);
    else if (formState !== initialState) {
      toast.success(state === "draft" ? "Курс опубликован" : state === "live" ? "Курс архивирован" : "Курс возвращён из архива");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [formState]);

  const label = state === "draft" ? "Опубликовать курс" : state === "live" ? "Архивировать курс" : "Вернуть из архива";

  return (
    <form action={formAction}>
      <Button type="submit" variant="outline" size="sm" disabled={pending}>
        {pending ? "…" : label}
      </Button>
    </form>
  );
}
