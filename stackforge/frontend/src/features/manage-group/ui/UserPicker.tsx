"use client";

import { useEffect, useState } from "react";
import { Check, Search } from "lucide-react";
import { cn } from "cn";
import type { UserRole, UserSearchItem } from "@/entities/user";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Skeleton } from "@/shared/ui/skeleton";

type Status = "loading" | "error" | "done";

// UserPicker — выбор пользователя поиском. Студенты — по префиксу ника
// (GET /users/students, открыт и преподавателю, без email), остальные роли —
// по префиксу email/ника (GET /admin/users, только admin). Пустое поле —
// первые по нику: для владельца потока это сразу список преподавателей.
// excludeIds — уже выбранные в другом месте (состав потока): видны, но
// недоступны, с пометкой, а не спрятаны — иначе "не нашёлся" путается с
// "уже в потоке".
export function UserPicker({
  id,
  label,
  role,
  value,
  onChange,
  excludeIds,
  excludedLabel = "уже в потоке",
  disabled,
}: {
  id: string;
  label: string;
  role: UserRole;
  value: UserSearchItem | null;
  onChange: (user: UserSearchItem) => void;
  excludeIds?: ReadonlySet<number>;
  excludedLabel?: string;
  disabled?: boolean;
}) {
  const [q, setQ] = useState("");
  const [status, setStatus] = useState<Status>("loading");
  const [items, setItems] = useState<UserSearchItem[]>([]);
  const [errorText, setErrorText] = useState("");
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const ctrl = new AbortController();
    const timer = setTimeout(async () => {
      setStatus("loading");
      try {
        // Студентов ищем отдельным поиском — только по нику и без email, он
        // открыт и преподавателю; остальные роли — админский поиск.
        const url =
          role === "student"
            ? `/api/users/students?${new URLSearchParams({ q: q.trim() })}`
            : `/api/admin/users?${new URLSearchParams({ q: q.trim(), role })}`;
        const res = await fetch(url, { signal: ctrl.signal });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(typeof data?.error === "string" ? data.error : "поиск недоступен");
        setItems(data.items ?? []);
        setStatus("done");
      } catch (err) {
        if (ctrl.signal.aborted) return;
        setErrorText(err instanceof Error ? err.message : "поиск недоступен");
        setStatus("error");
      }
    }, 250);
    return () => {
      clearTimeout(timer);
      ctrl.abort();
    };
  }, [q, role, attempt]);

  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id} className="font-mono text-[12px]">
        {label}
      </Label>
      <div className="relative">
        <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          id={id}
          type="search"
          autoComplete="off"
          placeholder={role === "student" ? "ник студента" : "email или ник"}
          value={q}
          onChange={(e) => setQ(e.target.value)}
          disabled={disabled}
          className="pl-9 text-[13.5px]"
        />
      </div>
      <div className="h-48 overflow-auto rounded-md border" role="listbox" aria-label={label}>
        {status === "loading" && (
          <div className="flex flex-col gap-2 p-3">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-8 w-full" />
            ))}
          </div>
        )}
        {status === "error" && (
          <div className="flex flex-col items-start gap-2 p-3">
            <p className="text-[13px] text-destructive">Не удалось загрузить список: {errorText}.</p>
            <button type="button" onClick={() => setAttempt((n) => n + 1)} className="font-mono text-[12px] text-brand hover:underline">
              повторить
            </button>
          </div>
        )}
        {status === "done" && items.length === 0 && (
          <p className="p-3 text-[13px] text-muted-foreground">
            {q.trim() ? `Никого не нашлось по «${q.trim()}».` : role === "teacher" ? "На платформе пока нет преподавателей." : "На платформе пока нет студентов."}
          </p>
        )}
        {status === "done" &&
          items.map((u) => {
            const excluded = excludeIds?.has(u.id) ?? false;
            const selected = value?.id === u.id;
            return (
              <button
                key={u.id}
                type="button"
                role="option"
                aria-selected={selected}
                disabled={disabled || excluded}
                onClick={() => onChange(u)}
                className={cn(
                  "flex w-full items-center gap-3 border-b px-3 py-2 text-left last:border-b-0 hover:bg-muted disabled:cursor-not-allowed disabled:opacity-60 disabled:hover:bg-transparent",
                  selected && "bg-brand-soft hover:bg-brand-soft",
                )}
              >
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-mono text-[13px]">{u.nickname}</span>
                  <span className="block truncate text-[12px] text-muted-foreground">
                    {[u.display_name !== u.nickname ? u.display_name : null, u.email].filter(Boolean).join(" · ")}
                  </span>
                </span>
                {excluded && <span className="shrink-0 font-mono text-[11px] text-muted-foreground">{excludedLabel}</span>}
                {selected && <Check className="size-4 shrink-0 text-brand" />}
              </button>
            );
          })}
      </div>
    </div>
  );
}
