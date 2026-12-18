"use client";

import { useState } from "react";
import { keepFormValues } from "@/shared/lib/keep-form";
import { toast } from "sonner";
import { forgotPassword } from "../api/forgot-password";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";

export function ForgotPasswordForm() {
  const [pending, setPending] = useState(false);
  const [sent, setSent] = useState(false);

  async function handleSubmit(formData: FormData) {
    const email = String(formData.get("email") ?? "");
    setPending(true);
    const result = await forgotPassword(email);
    setPending(false);
    if (result.error) {
      keepFormValues();
      toast.error(result.error);
      return;
    }
    // Ответ core-api нейтральный независимо от того, найден ли email — тем
    // же текстом сообщаем об "успехе" в обоих случаях, не намекая,
    // зарегистрирован ли адрес.
    setSent(true);
  }

  if (sent) {
    return (
      <p className="text-sm text-muted-foreground">
        Если такой email зарегистрирован, на него отправлена ссылка для восстановления пароля.
      </p>
    );
  }

  return (
    <form action={handleSubmit} className="flex flex-col gap-4">
      <div>
        <Label htmlFor="forgot-email" className="mb-1">
          Email
        </Label>
        <Input id="forgot-email" name="email" type="email" required autoComplete="email" />
      </div>
      <Button type="submit" disabled={pending} className="w-full">
        {pending ? "Отправляем…" : "Отправить ссылку"}
      </Button>
    </form>
  );
}
