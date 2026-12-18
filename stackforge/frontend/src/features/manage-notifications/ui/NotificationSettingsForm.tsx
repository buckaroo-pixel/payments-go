"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import type { EmailMode, NotificationCategory } from "@/entities/notification";
import { Switch } from "@/shared/ui/switch";
import { cn } from "cn";
import { saveEmailModeAction, saveNotificationChannelsAction } from "../api/manage-notifications";

type Channel = "in_app" | "email";

// Каналы по категориям: колокольчик и почта. Переключатель сохраняется сразу (PUT
// итогового состояния категории), при ошибке откатывается тостом.
export function NotificationSettingsForm({
  categories,
  emailConfigured,
  emailVerified,
  emailMode,
}: {
  categories: NotificationCategory[];
  emailConfigured: boolean;
  emailVerified: boolean;
  emailMode: EmailMode;
}) {
  const [items, setItems] = useState(categories);
  const [mode, setMode] = useState(emailMode);
  const [, startTransition] = useTransition();

  // Режим почты сохраняется сразу вместе с часовым поясом браузера: по нему считается «утро».
  function changeMode(next: EmailMode) {
    if (next === mode) return;
    const prev = mode;
    setMode(next);
    const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || "Europe/Moscow";
    startTransition(async () => {
      const res = await saveEmailModeAction(next, timezone);
      if (res.error) {
        setMode(prev);
        toast.error(res.error);
      }
    });
  }

  function toggle(category: string, channel: Channel, value: boolean) {
    const prev = items;
    const next = items.map((c) => (c.category === category ? { ...c, [channel]: value } : c));
    setItems(next);
    const changed = next.find((c) => c.category === category)!;
    startTransition(async () => {
      const res = await saveNotificationChannelsAction(category, { in_app: changed.in_app, email: changed.email });
      if (res.error) {
        setItems(prev);
        toast.error(res.error);
      }
    });
  }

  return (
    <div className="flex flex-col gap-4">
      {!emailConfigured && (
        <p className="rounded-md border border-state/40 bg-state-soft p-3 text-sm">
          Отправка писем на этом сервере пока не подключена: выбор почты сохраняется и заработает, как только её включат.
        </p>
      )}
      {emailConfigured && !emailVerified && (
        <p className="rounded-md border border-state/40 bg-state-soft p-3 text-sm">Письма приходят только на подтверждённую почту — подтвердите её в разделе «Аккаунт».</p>
      )}
      <div className="flex flex-col gap-2 rounded-md border bg-muted/40 p-4">
        <p className="text-sm">Как присылать письма</p>
        <div role="radiogroup" aria-label="Режим писем" className="flex w-fit flex-wrap gap-1 rounded-md bg-muted p-[3px]">
          {(
            [
              ["instant", "Сразу"],
              ["daily", "Раз в день"],
            ] as const
          ).map(([value, label]) => (
            <button
              key={value}
              type="button"
              role="radio"
              aria-checked={mode === value}
              onClick={() => changeMode(value)}
              className={cn(
                "rounded-sm px-3 py-1 font-mono text-[12px]",
                mode === value ? "bg-background text-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {label}
            </button>
          ))}
        </div>
        <p className="text-xs text-muted-foreground">
          {mode === "daily"
            ? "Все письма за сутки приходят одним дайджестом в 8:00 по вашему времени. Квитанции об оплате приходят сразу."
            : "Каждое уведомление приходит отдельным письмом."}
        </p>
      </div>
      <div className="overflow-hidden rounded-md border">
        <div className="hidden grid-cols-[minmax(0,1fr)_88px_88px] gap-3 border-b bg-muted/40 px-4 py-2 font-mono text-[11px] uppercase tracking-wide text-muted-foreground sm:grid">
          <span>категория</span>
          <span className="text-center">колокольчик</span>
          <span className="text-center">почта</span>
        </div>
        <ul className="divide-y">
          {items.map((c) => (
            <li key={c.category} className="grid grid-cols-2 items-center gap-3 bg-card px-4 py-3 sm:grid-cols-[minmax(0,1fr)_88px_88px]">
              <div className="col-span-2 min-w-0 sm:col-span-1">
                <p className="text-sm">{c.title}</p>
                <p className="text-xs text-muted-foreground">{c.description}</p>
              </div>
              <label className="flex items-center justify-between gap-2 text-xs text-muted-foreground sm:justify-center">
                <span className="sm:sr-only">Колокольчик</span>
                <Switch checked={c.in_app} onCheckedChange={(v) => toggle(c.category, "in_app", v)} aria-label={`${c.title}: колокольчик`} />
              </label>
              <label className="flex items-center justify-between gap-2 text-xs text-muted-foreground sm:justify-center">
                <span className="sm:sr-only">Почта</span>
                <Switch checked={c.email} onCheckedChange={(v) => toggle(c.category, "email", v)} aria-label={`${c.title}: почта`} />
              </label>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
