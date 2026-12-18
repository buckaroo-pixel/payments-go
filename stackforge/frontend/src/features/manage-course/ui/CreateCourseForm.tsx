"use client";

import { useActionState, useEffect, useState } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import { toast } from "sonner";
import { createCourse, type CourseFormState } from "../api/manage-course";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Textarea } from "@/shared/ui/textarea";
import { MarkdownEditor } from "@/shared/ui/MarkdownEditor";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";

const initialState: CourseFormState = {};

export function CreateCourseForm() {
  const [state, formAction, pending] = useActionState(withKeptForm(createCourse), initialState);
  const [audience, setAudience] = useState("university");

  useEffect(() => {
    if (state.error) toast.error(state.error);
  }, [state]);

  return (
    <form action={formAction} className="flex flex-col gap-3">
      <Input name="slug" placeholder="slug" required />
      <Input name="title" placeholder="Название" required />
      <MarkdownEditor name="description" placeholder="Описание курса" minRows={5} />
      <div className="flex flex-col gap-1.5">
        <Textarea name="highlights" placeholder={"Хайлайты для витрины — по одному пункту в строке (до 6, каждый до 120 символов)"} rows={4} />
      </div>
      <Select name="type" required>
        <SelectTrigger className="w-full">
          <SelectValue placeholder="Тип курса" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="code_judge">Автопроверка кода</SelectItem>
          <SelectItem value="ssh_sandbox">SSH-песочница</SelectItem>
        </SelectContent>
      </Select>
      <Select name="audience" value={audience} onValueChange={setAudience}>
        <SelectTrigger className="w-full" aria-label="Для кого курс">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="university">Курс вуза — потоки, преподаватель, по приглашению</SelectItem>
          <SelectItem value="platform">Платформенный — самостоятельное обучение</SelectItem>
        </SelectContent>
      </Select>
      {audience === "platform" && (
        <Input name="price_rub" inputMode="numeric" placeholder="Цена в рублях (пусто или 0 — бесплатный)" aria-label="Цена в рублях" />
      )}
      <Button type="submit" disabled={pending} className="h-11">
        {pending ? "Создаём…" : "Создать курс"}
      </Button>
      {state.error && <p className="text-[13px] text-destructive">{state.error}</p>}
    </form>
  );
}
