"use client";

import { useActionState, useEffect, useRef } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import { toast } from "sonner";
import { changePassword, type ChangePasswordState } from "../api/change-password";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";

// Смена пароля — второстепенное действие профиля: кнопка outline, ember на
// экране один — у «Сохранить» формы профиля.
export function ChangePasswordForm() {
  const [state, formAction, pending] = useActionState<ChangePasswordState, FormData>(withKeptForm(changePassword), {});
  const formRef = useRef<HTMLFormElement>(null);

  useEffect(() => {
    if (!state.at) return;
    if (state.ok) {
      toast.success("Пароль изменён", { description: "Другие устройства попросят войти заново." });
      formRef.current?.reset();
    } else if (state.error) {
      toast.error(state.error);
    }
  }, [state]);

  return (
    <form ref={formRef} action={formAction} className="flex flex-col gap-4">
      <div>
        <Label htmlFor="current_password" className="mb-1">
          Текущий пароль
        </Label>
        <Input id="current_password" name="current_password" type="password" autoComplete="current-password" required />
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <div>
          <Label htmlFor="new_password" className="mb-1">
            Новый пароль
          </Label>
          <Input id="new_password" name="new_password" type="password" autoComplete="new-password" minLength={8} required />
        </div>
        <div>
          <Label htmlFor="confirm_password" className="mb-1">
            Повтор нового
          </Label>
          <Input id="confirm_password" name="confirm_password" type="password" autoComplete="new-password" minLength={8} required />
        </div>
      </div>
      <p className="text-xs text-muted-foreground">Не короче 8 символов. После смены другие устройства попросят войти заново.</p>
      <Button type="submit" variant="outline" disabled={pending} className="self-start">
        {pending ? "Меняем…" : "Сменить пароль"}
      </Button>
    </form>
  );
}
