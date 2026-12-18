"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { startSandbox, stopSandbox } from "@/features/manage-sandbox";
import { Button } from "@/shared/ui/button";
import { TerminalView } from "./TerminalView";

export function SandboxTerminal({ taskId }: { taskId: number }) {
  const [active, setActive] = useState(false);
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string>();

  function handleStart() {
    setError(undefined);
    startTransition(async () => {
      try {
        await startSandbox(taskId);
        setActive(true);
        toast.success("Песочница запущена");
      } catch (err) {
        const message = err instanceof Error ? err.message : "не удалось запустить песочницу";
        setError(message);
        toast.error(message);
      }
    });
  }

  function handleStop() {
    startTransition(async () => {
      await stopSandbox(taskId);
      setActive(false);
      toast.success("Сессия завершена");
    });
  }

  if (!active) {
    return (
      <div className="flex flex-col items-start gap-3">
        <Button onClick={handleStart} disabled={pending}>
          {pending ? "Запускаем…" : "Подключиться к терминалу"}
        </Button>
        {error && <p className="text-sm text-danger">{error}</p>}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3">
      <TerminalView taskId={taskId} />
      <Button
        variant="ghost"
        size="sm"
        onClick={handleStop}
        disabled={pending}
        className="self-start text-muted-foreground hover:text-foreground"
      >
        Завершить сессию
      </Button>
    </div>
  );
}
