"use client";

import { useState, useTransition, type ReactNode } from "react";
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

// Подтверждение необратимого действия — модалка по центру экрана. Единый
// способ для всей платформы: удаление, отзыв, остановка и т.п. не выполняются
// с одного клика.
//
// Два режима: с trigger (кнопка, открывающая окно) или управляемый снаружи
// (open/onOpenChange — для пунктов меню, из которых окно открывается вручную).
// onConfirm выполняется в transition: пока идёт — кнопки заблокированы, после
// успеха окно закрывается; если бросил исключение — остаётся открытым (ошибку
// показывает сам вызывающий, обычно тостом). Redirect серверного действия
// пробрасывается как есть.
export function ConfirmDialog({
  trigger,
  open: controlledOpen,
  onOpenChange,
  title,
  description,
  confirmLabel = "Удалить",
  pendingLabel = "Выполняем…",
  cancelLabel = "Отмена",
  destructive = true,
  onConfirm,
}: {
  trigger?: ReactNode;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  title: ReactNode;
  description?: ReactNode;
  confirmLabel?: string;
  pendingLabel?: string;
  cancelLabel?: string;
  destructive?: boolean;
  onConfirm: () => void | Promise<void>;
}) {
  const [innerOpen, setInnerOpen] = useState(false);
  const [pending, startTransition] = useTransition();
  const open = controlledOpen ?? innerOpen;

  function setOpen(next: boolean) {
    if (pending) return;
    if (controlledOpen === undefined) setInnerOpen(next);
    onOpenChange?.(next);
  }

  function confirm() {
    startTransition(async () => {
      await onConfirm();
      if (controlledOpen === undefined) setInnerOpen(false);
      onOpenChange?.(false);
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      {trigger && <DialogTrigger asChild>{trigger}</DialogTrigger>}
      <DialogContent className="sm:max-w-sm" showCloseButton={false}>
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">{title}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
            {cancelLabel}
          </Button>
          <Button type="button" variant={destructive ? "destructive" : "default"} onClick={confirm} disabled={pending}>
            {pending ? pendingLabel : confirmLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
