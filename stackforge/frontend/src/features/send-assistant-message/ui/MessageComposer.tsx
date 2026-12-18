"use client";

import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { cn } from "cn";
import { SendHorizontal } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Textarea } from "@/shared/ui/textarea";

export function MessageComposer({
  disabled,
  onSubmit,
  variant = "bar",
}: {
  disabled?: boolean;
  // bar — полоса внизу чата; hero — крупная карточка по центру пустого экрана.
  variant?: "bar" | "hero";
  onSubmit: (text: string) => void;
}) {
  const [text, setText] = useState("");
  const areaRef = useRef<HTMLTextAreaElement>(null);

  // Поле ввода снова в фокусе, когда Stacky закончил отвечать (пока он отвечал,
  // поле заблокировано и фокус терялся) — можно сразу печатать дальше.
  // Только на устройствах с мышью: на телефоне фокус открыл бы клавиатуру.
  useEffect(() => {
    if (!disabled && window.matchMedia("(pointer: fine)").matches) areaRef.current?.focus();
  }, [disabled]);

  function submit() {
    const trimmed = text.trim();
    if (!trimmed || disabled) return;
    onSubmit(trimmed);
    setText("");
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    submit();
  }

  function handleKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      submit();
    }
  }

  const hero = variant === "hero";
  // Единый блок: рамка — у контейнера, поле ввода внутри без
  // своей рамки, кнопка отправки — в его правом нижнем углу.
  const block = (
    <form
      onSubmit={handleSubmit}
      className={cn(
        "flex items-end gap-2 rounded-xl border bg-card p-2 transition-[border-color,box-shadow] focus-within:border-ring kbd-within:ring-[3px] kbd-within:ring-ring/30",
        !hero && "mx-auto max-w-4xl",
      )}
    >
      <Textarea
        ref={areaRef}
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={handleKeyDown}
        placeholder="Спросите что угодно про курс или платформу…"
        rows={hero ? 3 : 1}
        disabled={disabled}
        className={cn(
          "max-h-60 flex-1 resize-none border-0 bg-transparent px-2 text-base shadow-none focus:border-0 kbd:ring-0 md:text-base dark:bg-transparent",
          hero ? "min-h-20" : "min-h-10",
        )}
      />
      <Button type="submit" size="icon" className="size-10 shrink-0" disabled={disabled || !text.trim()} aria-label="Отправить">
        <SendHorizontal />
      </Button>
    </form>
  );

  return hero ? block : <div className="border-t bg-card p-3 lg:px-6">{block}</div>;
}
