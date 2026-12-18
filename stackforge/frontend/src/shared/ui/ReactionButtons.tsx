"use client";

import { useTransition } from "react";
import { ThumbsDown, ThumbsUp } from "lucide-react";
import { toast } from "sonner";
import { cn } from "cn";
import { Button } from "@/shared/ui/button";

export type Reaction = "like" | "dislike" | null;

// ReactionState — то, что видит пользователь: число «нравится» и своя
// реакция. Числа «не нравится» нет ни в данных, ни на экране.
export interface ReactionState {
  likeCount: number;
  mine: Reaction;
}

/**
 * Пара «нравится / не нравится» — общая для комментариев и самой задачи.
 * Оптимистично: состояние меняется сразу, `send` отправляет итоговую
 * реакцию (PUT, не переключатель), ответ сервера — источник истины,
 * при ошибке — откат. Повторный клик по своей реакции её снимает.
 */
export function ReactionButtons({
  state,
  onChange,
  send,
  size = "xs",
  className,
}: {
  state: ReactionState;
  onChange: (next: ReactionState) => void;
  send: (value: Reaction) => Promise<ReactionState>;
  size?: "xs" | "sm";
  className?: string;
}) {
  const [pending, startTransition] = useTransition();

  function choose(target: "like" | "dislike") {
    const next: Reaction = state.mine === target ? null : target;
    const prev = state;
    const delta = (next === "like" ? 1 : 0) - (prev.mine === "like" ? 1 : 0);
    onChange({ likeCount: prev.likeCount + delta, mine: next });
    startTransition(async () => {
      try {
        onChange(await send(next));
      } catch (err) {
        onChange(prev);
        toast.error(err instanceof Error ? err.message : "не удалось сохранить реакцию");
      }
    });
  }

  const icon = size === "sm" ? "size-4" : "size-3.5";
  return (
    <div className={cn("flex items-center gap-1", className)}>
      <Button
        type="button"
        variant="ghost"
        size={size}
        onClick={() => choose("like")}
        disabled={pending}
        aria-pressed={state.mine === "like"}
        aria-label={state.mine === "like" ? "Убрать «нравится»" : "Нравится"}
        className={cn("gap-1 font-mono", state.mine === "like" ? "text-brand hover:text-brand" : "text-muted-foreground")}
      >
        <ThumbsUp className={cn(icon, state.mine === "like" && "fill-current")} />
        {state.likeCount > 0 && <span>{state.likeCount}</span>}
      </Button>
      <Button
        type="button"
        variant="ghost"
        size={size}
        onClick={() => choose("dislike")}
        disabled={pending}
        aria-pressed={state.mine === "dislike"}
        aria-label={state.mine === "dislike" ? "Убрать «не нравится»" : "Не нравится"}
        className={cn(state.mine === "dislike" ? "text-foreground" : "text-muted-foreground")}
      >
        <ThumbsDown className={cn(icon, state.mine === "dislike" && "fill-current")} />
      </Button>
    </div>
  );
}
