"use client";

import { useState } from "react";
import { keepFormValues } from "@/shared/lib/keep-form";
import { useRouter } from "next/navigation";
import { signIn } from "next-auth/react";
import { toast } from "sonner";
import { registerAccount } from "../api/register";
import { startRouteProgress } from "@/shared/ui/RouteProgress";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";

export function RegisterForm({ callbackUrl }: { callbackUrl?: string }) {
  const router = useRouter();
  const [pending, setPending] = useState(false);

  async function handleSubmit(formData: FormData) {
    const email = String(formData.get("email") ?? "");
    const nickname = String(formData.get("nickname") ?? "").trim();
    const firstName = String(formData.get("first_name") ?? "").trim();
    const lastName = String(formData.get("last_name") ?? "").trim();
    const password = String(formData.get("password") ?? "");
    const confirmPassword = String(formData.get("confirmPassword") ?? "");
    if (password !== confirmPassword) {
      keepFormValues();
      toast.error("Пароли не совпадают");
      return;
    }

    setPending(true);
    const result = await registerAccount(email, nickname, firstName, lastName, password);
    if (result.error) {
      setPending(false);
      keepFormValues();
      toast.error(result.error);
      return;
    }

    // Сразу входим тем же кодом, что и обычный логин — без отдельного шага
    // "теперь войдите сами".
    const signInResult = await signIn("credentials", { login: email, password, redirect: false });
    setPending(false);
    if (!signInResult || signInResult.error) {
      keepFormValues();
      toast.error("Аккаунт создан, но войти не удалось — попробуйте войти вручную");
      return;
    }
    startRouteProgress();
    router.push(callbackUrl ?? "/");
    router.refresh();
  }

  return (
    <form action={handleSubmit} className="flex flex-col gap-4">
      <div>
        <Label htmlFor="reg-email" className="mb-1">
          Email
        </Label>
        <Input id="reg-email" name="email" type="email" required autoComplete="email" />
      </div>
      <div className="grid grid-cols-2 gap-4">
        <div>
          <Label htmlFor="reg-first-name" className="mb-1">
            Имя
          </Label>
          <Input id="reg-first-name" name="first_name" required maxLength={64} autoComplete="given-name" />
        </div>
        <div>
          <Label htmlFor="reg-last-name" className="mb-1">
            Фамилия
          </Label>
          <Input id="reg-last-name" name="last_name" required maxLength={64} autoComplete="family-name" />
        </div>
      </div>
      <div>
        <Label htmlFor="reg-nickname" className="mb-1">
          Никнейм
        </Label>
        <Input
          id="reg-nickname"
          name="nickname"
          required
          minLength={3}
          maxLength={32}
          pattern="[\p{L}\p{N}_.\-]{3,32}"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
        />
        <p className="mt-1 text-xs text-muted-foreground">Виден всем и годится для входа. 3–32 символа: буквы, цифры, «_», «.», «-».</p>
      </div>
      <div>
        <Label htmlFor="reg-password" className="mb-1">
          Пароль
        </Label>
        <Input
          id="reg-password"
          name="password"
          type="password"
          required
          minLength={8}
          autoComplete="new-password"
        />
        <p className="mt-1 text-xs text-muted-foreground">Не короче 8 символов.</p>
      </div>
      <div>
        <Label htmlFor="reg-confirm-password" className="mb-1">
          Подтвердите пароль
        </Label>
        <Input
          id="reg-confirm-password"
          name="confirmPassword"
          type="password"
          required
          minLength={8}
          autoComplete="new-password"
        />
      </div>
      <Button type="submit" disabled={pending} className="w-full">
        {pending ? "Регистрируем…" : "Зарегистрироваться"}
      </Button>
    </form>
  );
}
