"use client";

import { useEffect } from "react";
import { RotateCw, TriangleAlert, WifiOff } from "lucide-react";
import { useOnline } from "@/shared/lib/use-online";
import { Button } from "./button";

// Общий экран ошибки маршрута (error.tsx): что сломалось и что нажать, повтор
// без перезагрузки (см. CLAUDE.md, "Состояния"). Сырой error.message не
// показываем: в production React заменяет текст серверной ошибки на
// "Minified React error #441…", читателю он ничего не говорит. Вместо него —
// код (digest), по которому ошибку находят в логах сервера.
// retry, не reset: reset перерисовывает без повторного запроса к серверу и
// серверную ошибку не лечит.
export function RouteError({
  title,
  error,
  retry,
}: {
  title: string;
  error: Error & { digest?: string };
  retry: () => void;
}) {
  const online = useOnline();
  useEffect(() => {
    console.error(error);
  }, [error]);

  // Экран не загрузился, потому что у пользователя пропала сеть, — это не
  // поломка сервера: честно говорим про сеть, код ошибки не показываем.
  if (!online) {
    return (
      <div className="flex flex-col items-center gap-3 rounded-md border border-dashed border-state/40 bg-card px-6 py-16 text-center">
        <WifiOff className="size-8 text-state" strokeWidth={1.5} />
        <div className="flex max-w-md flex-col gap-1.5">
          <p className="font-mono text-[15px] font-bold tracking-tight">Нет подключения к сети</p>
          <p className="text-[13.5px] leading-relaxed text-muted-foreground">
            Проверьте интернет и, когда связь вернётся, нажмите «Повторить».
          </p>
        </div>
        <Button variant="outline" onClick={() => retry()} className="mt-1 gap-2">
          <RotateCw className="size-4" />
          Повторить
        </Button>
      </div>
    );
  }

  return (
    <div className="flex flex-col items-center gap-3 rounded-md border border-dashed border-destructive/40 bg-card px-6 py-16 text-center">
      <TriangleAlert className="size-8 text-destructive" strokeWidth={1.5} />
      <div className="flex max-w-md flex-col gap-1.5">
        <p className="font-mono text-[15px] font-bold tracking-tight">{title}</p>
        <p className="text-[13.5px] leading-relaxed text-muted-foreground">
          Сервер не смог подготовить данные. Обычно помогает повторить через несколько секунд.
        </p>
        {error.digest && <p className="font-mono text-[11px] text-muted-foreground">код ошибки: {error.digest}</p>}
      </div>
      <Button variant="outline" onClick={() => retry()} className="mt-1 gap-2">
        <RotateCw className="size-4" />
        Повторить
      </Button>
    </div>
  );
}
