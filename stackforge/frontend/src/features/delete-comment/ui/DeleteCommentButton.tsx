"use client";

import { useState, useTransition } from "react";
import { Trash2 } from "lucide-react";
import { toast } from "sonner";
import { deleteComment } from "../api/delete-comment";
import { Button } from "@/shared/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/shared/ui/dialog";

// Удаление необратимо (текст и реакции стираются), поэтому через
// подтверждение. Ответы на удалённый комментарий остаются в ветке.
export function DeleteCommentButton({ commentId, onDeleted }: { commentId: number; onDeleted: () => void }) {
  const [open, setOpen] = useState(false);
  const [pending, startTransition] = useTransition();

  function confirm() {
    startTransition(async () => {
      const result = await deleteComment(commentId);
      if (result.error) {
        toast.error(result.error);
        return;
      }
      setOpen(false);
      onDeleted();
      toast.success("Комментарий удалён");
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button type="button" variant="ghost" size="xs" className="gap-1.5 text-muted-foreground hover:text-destructive">
          <Trash2 className="size-3.5" />
          удалить
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">Удалить комментарий?</DialogTitle>
          <DialogDescription>Текст и реакции исчезнут без возможности восстановления; ответы на комментарий останутся.</DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
            Отмена
          </Button>
          <Button type="button" variant="destructive" onClick={confirm} disabled={pending}>
            {pending ? "Удаляем…" : "Удалить"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
