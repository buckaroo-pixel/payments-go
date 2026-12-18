"use client";

import { useState } from "react";
import { keepFormValues } from "@/shared/lib/keep-form";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { resetPassword } from "../api/reset-password";
import { startRouteProgress } from "@/shared/ui/RouteProgress";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";

export function ResetPasswordForm({ token }: { token: string }) {
  const router = useRouter();
  const [pending, setPending] = useState(false);

  async function handleSubmit(formData: FormData) {
    const password = String(formData.get("password") ?? "");
    const confirmPassword = String(formData.get("confirmPassword") ?? "");
    if (password !== confirmPassword) {
      keepFormValues();
      toast.error("Пароли не совпадают");
      return;
    }

    setPending(true);
    const result = await resetPassword(token, password);
    setPending(false);
    if (result.error) {
      keepFormValues();
      toast.error(result.error);
      return;
    }

    toast.success("Пароль обновлён, теперь можно войти");
    startRouteProgress();
    router.push("/login");
  }

  return (
    <form action={handleSubmit} className="flex flex-col gap-4">
      <div>
        <Label htmlFor="reset-password" className="mb-1">
          Новый пароль
        </Label>
        <Input
          id="reset-password"
          name="password"
          type="password"
          required
          minLength={8}
          autoComplete="new-password"
        />
        <p className="mt-1 text-xs text-muted-foreground">Не короче 8 символов.</p>
      </div>
      <div>
        <Label htmlFor="reset-confirm-password" className="mb-1">
          Подтвердите пароль
        </Label>
        <Input
          id="reset-confirm-password"
          name="confirmPassword"
          type="password"
          required
          minLength={8}
          autoComplete="new-password"
        />
      </div>
      <Button type="submit" disabled={pending} className="w-full">
        {pending ? "Сохраняем…" : "Сохранить пароль"}
      </Button>
    </form>
  );
}
