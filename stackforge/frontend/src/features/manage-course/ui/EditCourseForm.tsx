"use client";

import { useActionState, useEffect, useState } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import { toast } from "sonner";
import { updateCourse, type CourseFormState } from "../api/manage-course";
import type { Course } from "@/entities/course";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Textarea } from "@/shared/ui/textarea";
import { MarkdownEditor } from "@/shared/ui/MarkdownEditor";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";

const initialState: CourseFormState = {};

export function EditCourseForm({ course }: { course: Course }) {
  const action = updateCourse.bind(null, course.id);
  const [state, formAction, pending] = useActionState(withKeptForm(action), initialState);
  const draft = course.state === "draft";
  const [audience, setAudience] = useState<string>(course.audience);

  useEffect(() => {
    if (state.error) toast.error(state.error);
    else if (state !== initialState) toast.success("Курс обновлён");
  }, [state]);

  return (
    <form action={formAction} className="flex flex-col gap-3">
      <Input name="title" defaultValue={course.title} required />
      <MarkdownEditor name="description" defaultValue={course.description} minRows={5} />
      <div className="flex flex-col gap-1.5">
        <Textarea
          name="highlights"
          defaultValue={course.highlights.join("\n")}
          placeholder={"Хайлайты для витрины — по одному пункту в строке (до 6, каждый до 120 символов)"}
          rows={4}
        />
      </div>
      {draft ? (
        // Аудиторию выбирают до публикации: у вузовского курса потом бывают потоки.
        <Select name="audience" value={audience} onValueChange={setAudience}>
          <SelectTrigger className="w-full" aria-label="Для кого курс">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="university">Курс вуза — потоки, преподаватель, по приглашению</SelectItem>
            <SelectItem value="platform">Платформенный — самостоятельное обучение</SelectItem>
          </SelectContent>
        </Select>
      ) : (
        <p className="text-sm text-muted-foreground">
          {course.audience === "platform" ? "Платформенный курс — самостоятельное обучение" : "Курс вуза"} · аудиторию после публикации не меняют
        </p>
      )}
      {audience === "platform" && (
        <Input
          name="price_rub"
          inputMode="numeric"
          defaultValue={course.price_rub > 0 ? String(course.price_rub) : ""}
          placeholder="Цена в рублях (пусто или 0 — бесплатный)"
          aria-label="Цена в рублях"
        />
      )}
      <Button type="submit" disabled={pending} className="self-start">
        {pending ? "Сохраняем…" : "Сохранить"}
      </Button>
      {state.error && <p className="text-sm text-danger">{state.error}</p>}
    </form>
  );
}
