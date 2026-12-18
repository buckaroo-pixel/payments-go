"use client";

import { useState } from "react";
import { keepFormValues } from "@/shared/lib/keep-form";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { signIn } from "next-auth/react";
import { LOGIN_THROTTLED_CODE } from "@/shared/lib/login-throttled";
import { toast } from "sonner";
import { startRouteProgress } from "@/shared/ui/RouteProgress";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";

export function SignInForm({ callbackUrl }: { callbackUrl?: string }) {
  const router = useRouter();
  const [pending, setPending] = useState(false);

  async function handleSubmit(formData: FormData) {
    setPending(true);
    const result = await signIn("credentials", {
      login: String(formData.get("login") ?? "").trim(),
      password: String(formData.get("password") ?? ""),
      redirect: false,
    });
    setPending(false);

    // Причину (неверный логин или неверный пароль) не различаем намеренно
    // — не хинтить, что именно неверно.
    if (!result || result.error) {
      keepFormValues();
      if (result?.code === LOGIN_THROTTLED_CODE) {
        toast.error("Слишком много попыток входа. Подождите немного и повторите — пауза растёт с каждой ошибкой");
        return;
      }
      toast.error("Неверный логин или пароль");
      return;
    }
    startRouteProgress();
    router.push(callbackUrl ?? "/");
    router.refresh();
  }

  return (
    <form action={handleSubmit} className="flex flex-col gap-4">
      <div>
        <Label htmlFor="login" className="mb-1">
          Email или никнейм
        </Label>
        <Input id="login" name="login" type="text" required autoComplete="username" autoCapitalize="none" spellCheck={false} />
      </div>
      <div>
        <Label htmlFor="password" className="mb-1">
          Пароль
        </Label>
        <Input id="password" name="password" type="password" required autoComplete="current-password" />
      </div>
      <Button type="submit" disabled={pending} className="w-full">
        {pending ? "Входим…" : "Войти"}
      </Button>
      <Link
        href="/forgot-password"
        className="text-center text-sm text-muted-foreground hover:text-foreground"
      >
        Забыли пароль?
      </Link>
    </form>
  );
}
