"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { concedeDuel } from "@/features/respond-to-duel/api/respond-to-duel";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";

// Сдаться — стоит ровно столько же, сколько поражение по таймеру (см.
// backend, CLAUDE.md "Волна 2, Блок 1"), поэтому не главное действие экрана:
// ghost в ряду действий рядом с ember "Отправить решение" (ревью волны 2,
// п. 10). Обычная кнопка, а не своя форма — стоит внутри формы отправки.
// onConceded триггерит немедленный refetch комнаты в DuelRace — сам
// concedeDuel возвращает только Duel (имена+статус, без рейтинга/прогресса),
// которого недостаточно для DuelRoom-состояния гонки.
export function ConcedeButton({ duelId, onConceded }: { duelId: number; onConceded: () => void }) {
  const [open, setOpen] = useState(false);
  const [pending, startTransition] = useTransition();

  function concede() {
    startTransition(async () => {
      const result = await concedeDuel(duelId, {});
      if (result.duel) {
        setOpen(false);
        toast.success("Вы сдались");
        onConceded();
      }
      else if (result.error) toast.error(result.error);
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button type="button" variant="ghost" className="h-11 text-muted-foreground">Сдаться</Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>Сдаться в дуэли?</DialogTitle>
          <DialogDescription>
            Соперник сразу победит. В рейтинговой дуэли это изменит Эло так же, как обычное поражение.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <DialogClose asChild><Button type="button" variant="outline">Продолжить дуэль</Button></DialogClose>
          <Button type="button" variant="destructive" onClick={concede} disabled={pending}>
            {pending ? "Завершаем…" : "Да, сдаться"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
