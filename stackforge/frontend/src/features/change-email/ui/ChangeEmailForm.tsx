"use client";

import { useActionState, useEffect, useRef } from "react";
import { toast } from "sonner";
import { withKeptForm } from "@/shared/lib/keep-form";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { cancelEmailChange, requestEmailChange, type ChangeEmailState } from "../api/change-email";

// Смена почты: новый адрес + текущий пароль. Письмо со ссылкой уходит на новый
// адрес; до перехода по ссылке почта аккаунта прежняя — это видно ниже вместе
// с отменой.
export function ChangeEmailForm({ currentEmail, pendingEmail }: { currentEmail: string; pendingEmail: string | null }) {
  const [state, formAction, pending] = useActionState<ChangeEmailState, FormData>(withKeptForm(requestEmailChange), {});
  const formRef = useRef<HTMLFormElement>(null);
  const handled = useRef(0);

  useEffect(() => {
    if (!state.at || handled.current === state.at) return;
    handled.current = state.at;
    if (state.ok) {
      toast.success("Письмо отправлено", { description: "Перейдите по ссылке из письма на новый адрес — ссылка действует 24 часа." });
      formRef.current?.reset();
    } else if (state.error) {
      toast.error(state.error);
    }
  }, [state]);

  async function cancel() {
    const res = await cancelEmailChange();
    if (res.error) toast.error(res.error);
    else toast.success("Смена почты отменена");
  }

  return (
    <div className="flex flex-col gap-4">
      {pendingEmail && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-state/40 bg-state-soft p-3 text-sm">
          <p>
            Ждём подтверждения: письмо отправлено на <span className="font-mono">{pendingEmail}</span>. Почта останется прежней, пока вы не перейдёте по ссылке.
          </p>
          <Button type="button" variant="outline" size="sm" onClick={cancel}>
            Отменить смену
          </Button>
        </div>
      )}
      <form ref={formRef} action={formAction} className="flex flex-col gap-4">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <Label htmlFor="new_email" className="mb-1">
              Новая почта
            </Label>
            <Input id="new_email" name="new_email" type="email" required autoComplete="email" placeholder={currentEmail} />
          </div>
          <div>
            <Label htmlFor="email_password" className="mb-1">
              Текущий пароль
            </Label>
            <Input id="email_password" name="password" type="password" required autoComplete="current-password" />
          </div>
        </div>
        <Button type="submit" variant="outline" disabled={pending} className="self-start">
          {pending ? "Отправляем…" : "Сменить почту"}
        </Button>
      </form>
    </div>
  );
}
