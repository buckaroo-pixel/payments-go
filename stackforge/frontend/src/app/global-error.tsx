"use client";

import { useEffect } from "react";
import "./globals.css";

// Последний рубеж: ошибка в самом корневом layout (error.tsx его не ловит).
// Этот файл заменяет корневой layout, поэтому свои <html>/<body>, глобальные
// стили, без провайдеров приложения: тема здесь всегда светлая (класс .dark ставит
// next-themes, а его в этом файле нет).
// Только то, что не зависит от остального приложения.
export default function GlobalError({ error, retry }: { error: Error & { digest?: string }; retry: () => void }) {
  useEffect(() => {
    console.error(error);
  }, [error]);

  return (
    <html lang="ru">
      <body className="flex min-h-screen items-center justify-center bg-background px-4 text-foreground">
        <title>StackForge — ошибка</title>
        <div className="flex max-w-md flex-col items-center gap-5 text-center">
          <span className="font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-state">ошибка 500</span>
          <h1 className="font-mono text-[21px] font-bold tracking-tight">Что-то пошло не так</h1>
          <p className="text-[14px] leading-relaxed text-muted-foreground">
            Приложение не смогло загрузиться. Обычно помогает повторить через несколько секунд.
          </p>
          {error.digest && <p className="font-mono text-[11px] text-muted-foreground">код ошибки: {error.digest}</p>}
          <button
            onClick={() => retry()}
            className="h-11 rounded-md bg-primary px-6 font-mono text-[14px] text-primary-foreground transition-opacity hover:opacity-90"
          >
            Повторить
          </button>
        </div>
      </body>
    </html>
  );
}
