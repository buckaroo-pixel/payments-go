"use client";

import { useActionState, useEffect, useState } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import { toast } from "sonner";
import { updateTestCase, deleteTestCase, type TestCaseFormState } from "../api/manage-test-case";
import type { TestCase } from "@/entities/task";
import { Button } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { Textarea } from "@/shared/ui/textarea";
import { Checkbox } from "@/shared/ui/checkbox";
import { Label } from "@/shared/ui/label";

const initialState: TestCaseFormState = {};

// onSaved/onDeleted — см. CreateTestCaseForm: только для widgets/lesson-constructor,
// у старой страницы их нет, там держит revalidatePath.
export function TestCaseRow({
  testCase,
  taskId,
  onSaved,
  onDeleted,
}: {
  testCase: TestCase;
  taskId: number;
  onSaved?: (tc: TestCase) => void;
  onDeleted?: (id: number) => void;
}) {
  const [editing, setEditing] = useState(false);
  const action = updateTestCase.bind(null, testCase.id, taskId);
  const [state, formAction, pending] = useActionState(withKeptForm(action), initialState);
  const [handledState, setHandledState] = useState(initialState);

  // После успешного сохранения сворачиваем обратно в просмотр — без этого
  // форма осталась бы открытой со старым defaultValue (React не обновляет
  // defaultValue у не размонтированного поля при новых данных с сервера).
  if (state !== handledState && !state.error) {
    setHandledState(state);
    setEditing(false);
  }

  useEffect(() => {
    if (state.error) toast.error(state.error);
    else if (state.testCase) {
      toast.success("Тест-кейс сохранён");
      onSaved?.(state.testCase);
    }
  }, [state, onSaved]);

  async function handleDelete() {
    try {
      await deleteTestCase(testCase.id, taskId);
      toast.success("Тест-кейс удалён");
      onDeleted?.(testCase.id);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "не удалось удалить тест-кейс");
    }
  }

  if (!editing) {
    return (
      <li className="flex items-center justify-between gap-3 rounded-lg border border-border bg-surface px-4 py-3 text-sm">
        <span className="truncate font-mono text-xs text-muted-foreground">
          {testCase.input || "∅"} → {testCase.expected_output}
          {testCase.hidden ? " (скрыт)" : ""}
        </span>
        <span className="flex shrink-0 items-center gap-3">
          <Button type="button" variant="link" size="xs" onClick={() => setEditing(true)}>
            Изменить
          </Button>
          <ConfirmDialog
            trigger={
              <Button type="button" variant="ghost" size="xs" className="text-danger hover:text-danger">
                Удалить
              </Button>
            }
            title="Удалить тест-кейс?"
            description="Проверка задачи снимется, её придётся пройти заново."
            confirmLabel="Удалить"
            pendingLabel="Удаляем…"
            onConfirm={handleDelete}
          />
        </span>
      </li>
    );
  }

  return (
    <li className="rounded-lg border border-border bg-surface p-4">
      <form action={formAction} className="flex flex-col gap-3">
        <Textarea name="input" defaultValue={testCase.input} rows={2} className="font-mono text-xs" />
        <Textarea
          name="expected_output"
          defaultValue={testCase.expected_output}
          required
          rows={2}
          className="font-mono text-xs"
        />
        <div className="flex items-center gap-2">
          <Checkbox id={`test-case-${testCase.id}-hidden`} name="hidden" defaultChecked={testCase.hidden} />
          <Label htmlFor={`test-case-${testCase.id}-hidden`}>Скрытый (не виден студенту)</Label>
        </div>
        <div className="flex items-center gap-3">
          <Button type="submit" size="sm" disabled={pending}>
            {pending ? "Сохраняем…" : "Сохранить"}
          </Button>
          <Button type="button" variant="ghost" size="sm" onClick={() => setEditing(false)}>
            Отмена
          </Button>
        </div>
        {state.error && <p className="text-xs text-danger">{state.error}</p>}
      </form>
    </li>
  );
}
