"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { Skeleton } from "@/shared/ui/skeleton";
import { confirmEmailChange, type ConfirmEmailChangeResult } from "../api/change-email";

// Подтверждает токен сразу при открытии страницы. ref — чтобы двойной запуск
// эффекта в StrictMode не погасил одноразовый токен вторым запросом.
export function ConfirmEmailChange({ token, signedIn }: { token: string; signedIn: boolean }) {
  const started = useRef(false);
  const [result, setResult] = useState<ConfirmEmailChangeResult | null>(null);

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    confirmEmailChange(token).then(setResult, () => setResult({ error: "Не удалось подтвердить смену почты" }));
  }, [token]);

  const next = signedIn ? { href: "/profile?section=account", label: "К настройкам аккаунта" } : { href: "/login", label: "Войти" };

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
        <p className="text-success">
          Почта изменена{result.email ? <>: <span className="font-mono">{result.email}</span></> : null}. Входить теперь нужно с новым адресом.
        </p>
        <Link href={next.href} className="text-brand hover:underline">
          {next.label}
        </Link>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-3 text-sm">
      <p className="text-destructive">{result.error}</p>
      <p className="text-muted-foreground">Ссылка одноразовая и действует 24 часа. Новую можно запросить в настройках аккаунта.</p>
      <Link href={next.href} className="text-brand hover:underline">
        {next.label}
      </Link>
    </div>
  );
}
