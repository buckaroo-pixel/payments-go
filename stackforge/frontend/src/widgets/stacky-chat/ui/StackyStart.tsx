"use client";

import { useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { StackyAvatar } from "@/shared/ui";
import { Button } from "@/shared/ui/button";
import { MessageComposer } from "@/features/send-assistant-message";
import { startThreadAction } from "@/features/manage-assistant-thread";
import { GREETINGS, pendingMessageKey } from "../model/prompts";

// Пустой экран Stacky без выбранного чата: аватар, фраза и поле ввода по
// центру. Первое сообщение создаёт тред и переводит в него; текст
// передаётся через sessionStorage, а отправляет его уже StackyChat нового
// треда (там живёт стриминг ответа).
export function StackyStart({ greetingIndex, suggestions }: { greetingIndex: number; suggestions: string[] }) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();

  function handleSubmit(text: string) {
    startTransition(async () => {
      const result = await startThreadAction();
      if (result.error || !result.id) {
        toast.error(result.error ?? "не удалось создать чат");
        return;
      }
      try {
        sessionStorage.setItem(pendingMessageKey(result.id), text);
      } catch {
        // хранилище недоступно — чат откроется пустым, текст придётся ввести снова
      }
      router.push(`/stacky/${result.id}`);
    });
  }

  return (
    <div className="flex min-w-0 flex-1 flex-col items-center justify-center overflow-y-auto px-4 pb-[18vh] pt-10">
      {/* Блок по центру экрана держится на аватаре, приветствии и поле ввода;
          подсказки висят под полем (absolute) и вертикальное положение не
          сдвигают — при их появлении раскладка не прыгает. */}
      <div className="relative flex w-full max-w-2xl flex-col items-center gap-8">
        <div className="flex flex-col items-center gap-5 text-center">
          <StackyAvatar size={96} />
          <h1 className="font-mono text-2xl text-foreground md:text-3xl">{GREETINGS[greetingIndex % GREETINGS.length]}</h1>
        </div>
        <div className="w-full">
          <MessageComposer variant="hero" disabled={pending} onSubmit={handleSubmit} />
        </div>
        {suggestions.length > 0 && (
          <div className="absolute inset-x-0 top-full flex flex-wrap justify-center gap-2 pt-4">
            {suggestions.map((prompt) => (
              <Button
                key={prompt}
                type="button"
                variant="outline"
                size="sm"
                disabled={pending}
                onClick={() => handleSubmit(prompt)}
              >
                {prompt}
              </Button>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
