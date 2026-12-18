"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { confirmEmail, type VerifyEmailResult } from "../api/verify-email";
import { Skeleton } from "@/shared/ui/skeleton";

// Подтверждает токен сразу при открытии страницы. ref — чтобы двойной
// запуск эффекта в StrictMode не погасил одноразовый токен вторым запросом
// и не показал ошибку поверх успеха.
export function ConfirmEmail({ token, signedIn }: { token: string; signedIn: boolean }) {
  const started = useRef(false);
  const [result, setResult] = useState<VerifyEmailResult | null>(null);

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    confirmEmail(token).then(setResult, () => setResult({ error: "Не удалось подтвердить почту" }));
  }, [token]);

  const next = signedIn ? { href: "/profile", label: "Перейти в профиль" } : { href: "/login", label: "Войти" };

  if (!result) {
    return (
      <div className="flex flex-col gap-2" aria-busy="true">
        <Skeleton className="h-4 w-56" />
        <Skeleton className="h-4 w-40" />
      </div>
    );
  }

  if (result.ok) {
    return (
      <div className="flex flex-col gap-3 text-sm">
        <p className="text-success">Почта подтверждена.</p>
        <Link href={next.href} className="text-brand hover:underline">
          {next.label}
        </Link>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3 text-sm">
      <p className="text-destructive">{result.error}</p>
      <p className="text-muted-foreground">
        Ссылка одноразовая и действует 24 часа. Новое письмо можно запросить в профиле.
      </p>
      <Link href={next.href} className="text-brand hover:underline">
        {next.label}
      </Link>
    </div>
  );
}
