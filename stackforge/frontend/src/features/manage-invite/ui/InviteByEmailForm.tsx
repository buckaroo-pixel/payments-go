"use client";

import { useActionState, useEffect } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import { toast } from "sonner";
import { inviteByEmail, type InviteFormState } from "../api/manage-invite";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";

const initialState: InviteFormState = {};

export function InviteByEmailForm({ courseId }: { courseId: number }) {
  const action = inviteByEmail.bind(null, courseId);
  const [state, formAction, pending] = useActionState(withKeptForm(action), initialState);

  useEffect(() => {
    if (state.error) toast.error(state.error);
    // "Создано", а не "отправлено" — письмо уходит асинхронно через
    // core-api (см. internal/mailer), сам этот запрос не ждёт его
    // доставки и не гарантирует, что SMTP вообще настроен.
    else if (state !== initialState) toast.success("Приглашение создано");
  }, [state]);

  return (
    <form action={formAction} className="flex flex-col gap-2 sm:flex-row sm:items-end">
      <div className="flex flex-1 flex-col gap-1.5">
        <Label htmlFor="invite-email">Email студента</Label>
        <Input id="invite-email" type="email" name="email" placeholder="student@example.com" required />
      </div>
      <Button type="submit" disabled={pending}>
        {pending ? "Отправляем…" : "Пригласить"}
      </Button>
    </form>
  );
}
