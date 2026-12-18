"use client";

import { useActionState, useEffect } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import { toast } from "sonner";
import type { TestCase } from "@/entities/task";
import { createTestCase, type TestCaseFormState } from "../api/manage-test-case";
import { Button } from "@/shared/ui/button";
import { Textarea } from "@/shared/ui/textarea";
import { Checkbox } from "@/shared/ui/checkbox";
import { Label } from "@/shared/ui/label";

const initialState: TestCaseFormState = {};

// onCreated — только для встраивания в widgets/lesson-constructor: та
// страница не /admin/tasks/{id}, revalidatePath внутри createTestCase её не
// затронет, список ведёт свой локальный стейт. У старой страницы (см.
// AdminTaskDetailView) колбэка нет — там всё ещё держится на revalidatePath.
export function CreateTestCaseForm({ taskId, onCreated }: { taskId: number; onCreated?: (tc: TestCase) => void }) {
  const action = createTestCase.bind(null, taskId);
  const [state, formAction, pending] = useActionState(withKeptForm(action), initialState);

  useEffect(() => {
    if (state.error) toast.error(state.error);
    else if (state.testCase) {
      toast.success("Тест-кейс добавлен");
      onCreated?.(state.testCase);
    }
  }, [state, onCreated]);

  return (
    <form action={formAction} className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-4">
      <h3 className="text-sm font-medium">Новый тест-кейс</h3>
      <Textarea name="input" placeholder="Вход (stdin)" rows={2} className="font-mono text-xs" />
      <Textarea name="expected_output" placeholder="Ожидаемый вывод" required rows={2} className="font-mono text-xs" />
      <div className="flex items-center gap-2">
        <Checkbox id="test-case-hidden" name="hidden" />
        <Label htmlFor="test-case-hidden">Скрытый (не виден студенту)</Label>
      </div>
      <Button type="submit" disabled={pending} className="self-start">
        {pending ? "Добавляем…" : "Добавить тест-кейс"}
      </Button>
      {state.error && <p className="text-sm text-danger">{state.error}</p>}
    </form>
  );
}
