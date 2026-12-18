"use client";

import { useState, useTransition, type FormEvent } from "react";
import { toast } from "sonner";
import { Input } from "@/shared/ui/input";
import { renameThreadAction } from "../api/manage-assistant-thread";

// Инлайн-переименование: клиентская мутация с useTransition (как у
// DeleteThreadButton), не useActionState/<form action> — результат нужно
// отдать наверх (оптимистичное обновление списка в StackyThreadsList), а не
// полагаться на revalidatePath/ремаунт чат-пейна соседнего треда.
export function RenameThreadForm({
  threadId,
  initialTitle,
  onRenamed,
  onCancel,
}: {
  threadId: number;
  initialTitle: string;
  onRenamed: (title: string) => void;
  onCancel: () => void;
}) {
  const [title, setTitle] = useState(initialTitle);
  const [pending, startTransition] = useTransition();

  function submit() {
    const trimmed = title.trim();
    if (!trimmed || trimmed === initialTitle) {
      onCancel();
      return;
    }
    startTransition(async () => {
      const result = await renameThreadAction(threadId, trimmed);
      if (result.error) {
        toast.error(result.error);
        onCancel();
        return;
      }
      onRenamed(trimmed);
    });
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    submit();
  }

  return (
    <form onSubmit={handleSubmit}>
      <Input
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        autoFocus
        disabled={pending}
        onBlur={submit}
        onKeyDown={(e) => e.key === "Escape" && onCancel()}
        className="h-7 text-sm"
      />
    </form>
  );
}
