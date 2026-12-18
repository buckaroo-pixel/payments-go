"use client";

import { useEffect, useState, useTransition, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Check, LoaderCircle, Search, Swords } from "lucide-react";
import { toast } from "sonner";
import { cn } from "cn";
import type { Task } from "@/entities/task/model/types";
import type { UserSearchItem } from "@/entities/user";
import { UserAvatar } from "@/entities/avatar/ui/UserAvatar";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Skeleton } from "@/shared/ui/skeleton";
import { challengeSelectedUser } from "../api/challenge-to-duel";
import { DuelTaskPicker } from "./DuelTaskPicker";
type SearchStatus = "idle" | "loading" | "done" | "error";

export function ChallengeUserDialog({ currentUserId, tasks }: { currentUserId: number; tasks: Task[] }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [items, setItems] = useState<UserSearchItem[]>([]);
  const [selected, setSelected] = useState<UserSearchItem | null>(null);
  const [status, setStatus] = useState<SearchStatus>("idle");
  const [resolvedQuery, setResolvedQuery] = useState("");
  const [errorText, setErrorText] = useState("");
  const [attempt, setAttempt] = useState(0);
  const [pending, startTransition] = useTransition();
  const [taskId, setTaskId] = useState(() => String(tasks[0]?.id ?? ""));

  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    const timer = setTimeout(async () => {
      setStatus("loading");
      const searchedQuery = query.trim();
      try {
        const params = new URLSearchParams({ q: searchedQuery });
        const response = await fetch(`/api/users/search?${params}`, { signal: controller.signal });
        const data = await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(typeof data?.error === "string" ? data.error : "поиск недоступен");
        setItems((data.items ?? []).filter((user: UserSearchItem) => user.id !== currentUserId));
        setResolvedQuery(searchedQuery);
        setStatus("done");
      } catch (error) {
        if (controller.signal.aborted) return;
        setErrorText(error instanceof Error ? error.message : "поиск недоступен");
        setStatus("error");
      }
    }, 250);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [attempt, currentUserId, open, query]);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const formData = new FormData(event.currentTarget);
    startTransition(async () => {
      const result = await challengeSelectedUser({}, formData);
      if (result.duel) {
        toast.success("Вызов отправлен");
        setOpen(false);
        setSelected(null);
        setQuery("");
        setItems([]);
        setResolvedQuery("");
        setStatus("idle");
        router.push(`/duels/${result.duel.id}`);
      } else if (result.error) {
        toast.error(result.error);
      }
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button type="button" className="gap-1.5" disabled={tasks.length === 0}>
          <Swords />
          Бросить вызов
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">Новая дуэль</DialogTitle>
          <DialogDescription>Найдите любого пользователя по нику, выберите задачу и формат гонки.</DialogDescription>
        </DialogHeader>

        <form onSubmit={submit} className="flex min-h-0 flex-col gap-4">
          <input type="hidden" name="opponent_id" value={selected?.id ?? ""} />
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="duel-user-search">Соперник</Label>
            <div className="relative">
              {status === "loading"
                ? <LoaderCircle className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 animate-spin text-muted-foreground" />
                : <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />}
              <Input
                id="duel-user-search"
                type="search"
                autoComplete="off"
                autoFocus
                placeholder="Введите ник"
                value={query}
                onChange={(event) => {
                  setQuery(event.target.value);
                  setSelected(null);
                  setStatus("loading");
                }}
                className="pl-9"
              />
            </div>
            <div
              className="h-48 overflow-y-auto rounded-md border"
              role="listbox"
              aria-label="Найденные пользователи"
              aria-busy={status === "loading"}
            >
              {(status === "idle" || status === "loading") && items.length === 0 && (
                <div className="flex flex-col gap-2 p-3">
                  {Array.from({ length: 3 }).map((_, index) => <Skeleton key={index} className="h-10 w-full" />)}
                </div>
              )}
              {status === "error" && items.length === 0 && (
                <div className="flex flex-col items-start gap-2 p-3 text-sm">
                  <p className="text-destructive">Не удалось выполнить поиск: {errorText}.</p>
                  <button type="button" className="font-mono text-xs text-brand hover:underline" onClick={() => setAttempt((value) => value + 1)}>
                    повторить
                  </button>
                </div>
              )}
              {status === "error" && items.length > 0 && (
                <div className="flex items-center justify-between gap-3 border-b bg-destructive/5 px-3 py-2 text-xs text-destructive">
                  <span>Не удалось обновить список.</span>
                  <button type="button" className="shrink-0 font-mono hover:underline" onClick={() => setAttempt((value) => value + 1)}>
                    повторить
                  </button>
                </div>
              )}
              {status === "done" && items.length === 0 && (
                <p className="p-4 text-sm text-muted-foreground">
                  {resolvedQuery ? `По нику «${resolvedQuery}» никого не найдено.` : "Других пользователей пока нет."}
                </p>
              )}
              {items.map((user) => {
                const active = selected?.id === user.id;
                return (
                  <button
                    key={user.id}
                    type="button"
                    role="option"
                    aria-selected={active}
                    onClick={() => setSelected(user)}
                    className={cn(
                      "flex w-full items-center gap-2 border-b px-3 py-2 text-left last:border-b-0 hover:bg-muted",
                      active && "bg-brand-soft hover:bg-brand-soft",
                    )}
                  >
                    <UserAvatar userId={user.id} />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-mono text-[13px]">@{user.nickname}</span>
                      {user.display_name !== user.nickname && <span className="block truncate text-xs text-muted-foreground">{user.display_name}</span>}
                    </span>
                    {active && <Check className="size-4 shrink-0 text-brand" />}
                  </button>
                );
              })}
            </div>
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="duel-mode">Режим</Label>
            <Select name="mode" defaultValue="friendly">
              <SelectTrigger id="duel-mode" className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="friendly">Дружеская</SelectItem>
                <SelectItem value="ranked">Рейтинговая</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <DuelTaskPicker id="duel-task-search" tasks={tasks} value={taskId} onValueChange={setTaskId} />

          <DialogFooter>
            <Button type="submit" disabled={pending || !selected || tasks.length === 0}>
              {pending ? "Отправляем…" : selected ? `Вызвать @${selected.nickname}` : "Выберите соперника"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
