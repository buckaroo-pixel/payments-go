"use client";

import { Laptop, LogOut, Smartphone } from "lucide-react";
import { toast } from "sonner";
import type { AccountSession } from "@/entities/account-session";
import { Button } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";
import { revokeOtherSessionsAction, revokeSessionAction } from "../api/manage-sessions";

const MOBILE = /Android|iOS/;

// Список устройств, на которых выполнен вход: текущее помечено, остальные можно
// завершить по одному или все сразу. Завершённая сессия при следующем
// обновлении токена (до 15 минут) выходит на вход.
export function SessionList({ sessions }: { sessions: AccountSession[] }) {
  const others = sessions.filter((s) => !s.current);

  async function revokeOne(id: string) {
    const res = await revokeSessionAction(id);
    if (res.error) toast.error(res.error);
    else toast.success("Сессия завершена");
  }

  async function revokeOthers() {
    const res = await revokeOtherSessionsAction();
    if (res.error) toast.error(res.error);
    else toast.success(res.revoked ? `Завершено сессий: ${res.revoked}` : "Других сессий не было");
  }

  return (
    <div className="flex flex-col gap-3">
      <ul className="divide-y overflow-hidden rounded-md border">
        {sessions.map((s) => {
          const Icon = MOBILE.test(s.device) ? Smartphone : Laptop;
          return (
            <li key={s.id} className="flex items-center gap-3 bg-card px-4 py-3">
              <Icon className="size-5 shrink-0 text-muted-foreground" aria-hidden />
              <div className="min-w-0 flex-1">
                <p className="flex flex-wrap items-center gap-2 text-sm">
                  <span className="truncate">{s.device}</span>
                  {s.current && <span className="rounded border border-success/40 px-1.5 py-0.5 font-mono text-[10.5px] text-success">это устройство</span>}
                </p>
                <p className="font-mono text-xs text-muted-foreground">
                  {s.ip || "адрес неизвестен"}
                  {s.last_seen_at && (
                    <>
                      {" · активна "}
                      <LocalDateTime value={s.last_seen_at} options={{ day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }} />
                    </>
                  )}
                </p>
              </div>
              {!s.current && (
                <ConfirmDialog
                  trigger={
                    <Button type="button" variant="ghost" size="sm" className="text-danger hover:text-danger">
                      Завершить
                    </Button>
                  }
                  title="Завершить сессию?"
                  description={`Устройство «${s.device}» выйдет из аккаунта — понадобится войти заново.`}
                  confirmLabel="Завершить"
                  pendingLabel="Завершаем…"
                  onConfirm={() => revokeOne(s.id)}
                />
              )}
            </li>
          );
        })}
      </ul>
      {others.length > 0 && (
        <ConfirmDialog
          trigger={
            <Button type="button" variant="outline" size="sm" className="gap-2 self-start">
              <LogOut />
              Выйти на всех других устройствах
            </Button>
          }
          title="Выйти на всех других устройствах?"
          description={`Будет завершено сессий: ${others.length}. Это устройство останется в аккаунте.`}
          confirmLabel="Выйти"
          pendingLabel="Завершаем…"
          onConfirm={revokeOthers}
        />
      )}
    </div>
  );
}
