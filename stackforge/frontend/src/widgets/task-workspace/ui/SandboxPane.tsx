"use client";

import { useState, useTransition } from "react";
import { Power, RotateCw, Square } from "lucide-react";
import { toast } from "sonner";
import { startSandbox, stopSandbox } from "@/features/manage-sandbox";
import { TerminalView, type TerminalStatus } from "@/widgets/terminal";
import { cn } from "cn";
import { Button } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { IconAction } from "./IconAction";

const statusText: Record<TerminalStatus, string> = {
  connecting: "подключаемся…",
  reconnecting: "связь потеряна, переподключаемся…",
  open: "подключено",
  closed: "соединение закрыто",
  error: "нет подключения",
};

/**
 * Правая панель задачи ssh_sandbox: шапка «Песочница» со статусом, справа
 * перезапуск/остановка песочницы (те же start/stop, что и везде — start
 * идемпотентен на сервере) и кнопки раскладки; ниже — терминал на всю
 * высоту. Песочница поднимается по кнопке, а не при открытии страницы:
 * контейнер — ресурс, и читать условие можно без него.
 */
export function SandboxPane({ taskId, layoutActions }: { taskId: number; layoutActions: React.ReactNode }) {
  const [active, setActive] = useState(false);
  const [generation, setGeneration] = useState(0);
  const [confirm, setConfirm] = useState<"restart" | "stop" | null>(null);
  const [status, setStatus] = useState<TerminalStatus | null>(null);
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string>();

  function start(restart: boolean) {
    setError(undefined);
    startTransition(async () => {
      try {
        if (restart) await stopSandbox(taskId);
        await startSandbox(taskId);
        setActive(true);
        setStatus("connecting");
        setGeneration((g) => g + 1);
        toast.success(restart ? "Песочница перезапущена" : "Песочница запущена");
      } catch (err) {
        const message = err instanceof Error ? err.message : "не удалось запустить песочницу";
        setError(message);
        toast.error(message);
      }
    });
  }

  function stop() {
    startTransition(async () => {
      try {
        await stopSandbox(taskId);
        setActive(false);
        setStatus(null);
        toast.success("Песочница остановлена");
      } catch (err) {
        toast.error(err instanceof Error ? err.message : "не удалось остановить песочницу");
      }
    });
  }

  const label = pending ? "подождите…" : active && status ? statusText[status] : "не запущена";
  const tone = active && status === "open" ? "bg-success" : active && status === "error" ? "bg-destructive" : "bg-muted-foreground/40";

  return (
    <>
      <ConfirmDialog
        open={confirm === "restart"}
        onOpenChange={(o) => !o && setConfirm(null)}
        title="Перезапустить песочницу?"
        description="Всё, что вы сделали в терминале — файлы, установленные пакеты, запущенные процессы, — будет потеряно."
        confirmLabel="Перезапустить"
        pendingLabel="Перезапускаем…"
        onConfirm={() => start(true)}
      />
      <ConfirmDialog
        open={confirm === "stop"}
        onOpenChange={(o) => !o && setConfirm(null)}
        title="Остановить песочницу?"
        description="Контейнер будет уничтожен вместе со всем, что вы в нём сделали. Новая песочница начнётся с чистого состояния."
        confirmLabel="Остановить"
        pendingLabel="Останавливаем…"
        onConfirm={stop}
      />
      <div className="flex h-10 shrink-0 items-center gap-2 border-b bg-card px-3">
        <span className="font-mono text-[12px] font-bold">Песочница</span>
        <span className={cn("size-1.5 shrink-0 rounded-full", tone)} aria-hidden="true" />
        <span className="truncate font-mono text-[11px] text-muted-foreground">{label}</span>
        <div className="ml-auto flex items-center gap-0.5">
          {active && (
            <>
              <IconAction icon={RotateCw} label="Перезапустить песочницу" onClick={() => setConfirm("restart")} disabled={pending} />
              <IconAction icon={Square} label="Остановить песочницу" onClick={() => setConfirm("stop")} disabled={pending} />
            </>
          )}
          {layoutActions}
        </div>
      </div>
      <div className="relative min-h-0 flex-1 bg-code">
        {active ? (
          <TerminalView key={generation} taskId={taskId} fill onStatusChange={setStatus} />
        ) : (
          <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
            <p className="max-w-sm text-[13px] text-zinc-400">
              Терминал подключается к вашей личной песочнице. Запустите её, когда будете готовы выполнять задание.
            </p>
            <Button type="button" variant="outline" onClick={() => start(false)} disabled={pending} className="gap-2">
              <Power className="size-4" />
              {pending ? "Запускаем…" : "Запустить песочницу"}
            </Button>
            {error && <p className="text-[12.5px] text-destructive">{error}</p>}
          </div>
        )}
      </div>
    </>
  );
}
