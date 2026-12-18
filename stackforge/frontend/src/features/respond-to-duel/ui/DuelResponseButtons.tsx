"use client";

import { useActionState, useEffect } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { acceptDuel, declineDuel, cancelDuel, type RespondState } from "../api/respond-to-duel";
import { Button, type buttonVariants } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import type { VariantProps } from "class-variance-authority";

const initialState: RespondState = {};

// acceptVariant/size — переопределение только кнопки "Принять": список
// дуэлей (/duels) держит компактный ember по умолчанию, а карточка вызова на
// Главной — вторичный стиль (там ember уже занят "Продолжить", см. CLAUDE.md,
// "Шаг 6" — ember-дисциплина).
export function DuelResponseButtons({
  duelId,
  canRespond,
  canCancel,
  acceptVariant = "default",
  size = "xs",
}: {
  duelId: number;
  canRespond: boolean;
  canCancel: boolean;
  acceptVariant?: VariantProps<typeof buttonVariants>["variant"];
  size?: VariantProps<typeof buttonVariants>["size"];
}) {
  const router = useRouter();
  const acceptAction = acceptDuel.bind(null, duelId);
  const declineAction = declineDuel.bind(null, duelId);
  const cancelAction = cancelDuel.bind(null, duelId);

  const [acceptState, acceptFormAction, acceptPending] = useActionState(acceptAction, initialState);
  const [declineState, declineFormAction, declinePending] = useActionState(declineAction, initialState);
  const [cancelState, cancelFormAction, cancelPending] = useActionState(cancelAction, initialState);

  useEffect(() => {
    if (acceptState.duel) {
      toast.success("Дуэль принята — общий старт через 5 секунд");
      router.push(`/duels/${acceptState.duel.id}`);
      router.refresh();
    }
    else if (acceptState.error) toast.error(acceptState.error);
  }, [acceptState, router]);

  useEffect(() => {
    if (declineState.duel) {
      toast.success("Дуэль отклонена");
      router.refresh();
    }
    else if (declineState.error) toast.error(declineState.error);
  }, [declineState, router]);

  useEffect(() => {
    if (cancelState.duel) {
      toast.success("Вызов отменён");
      router.refresh();
    }
    else if (cancelState.error) toast.error(cancelState.error);
  }, [cancelState, router]);

  if (canCancel) {
    return (
      <div>
        <ConfirmDialog
          trigger={
            <Button type="button" variant="ghost" size={size} disabled={cancelPending} className="text-muted-foreground">
              {cancelPending ? "…" : "Отменить вызов"}
            </Button>
          }
          title="Отменить вызов?"
          description="Соперник больше не сможет принять дуэль. Чтобы сыграть, придётся вызвать его заново."
          confirmLabel="Отменить вызов"
          cancelLabel="Оставить"
          pendingLabel="Отменяем…"
          onConfirm={() => cancelFormAction()}
        />
        {cancelState.error && <p className="text-xs text-danger">{cancelState.error}</p>}
      </div>
    );
  }

  if (!canRespond) {
    return null;
  }

  // Принять и отклонить — взаимоисключающие ответы: пока идёт любой из них,
  // заблокированы оба (сервер всё равно применит только один переход).
  const responding = acceptPending || declinePending;

  return (
    <div className="flex items-center gap-3">
      <form action={acceptFormAction}>
        <Button type="submit" variant={acceptVariant} size={size} disabled={responding}>
          {acceptPending ? "…" : "Принять"}
        </Button>
      </form>
      <form action={declineFormAction}>
        <Button type="submit" variant="outline" size={size} disabled={responding}>
          {declinePending ? "…" : "Отклонить"}
        </Button>
      </form>
      {(acceptState.error || declineState.error) && (
        <p className="text-xs text-danger">{acceptState.error ?? declineState.error}</p>
      )}
    </div>
  );
}
