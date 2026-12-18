"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { deleteGroup } from "../api/manage-group";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";

// Удалить поток — только admin, с подтверждением. Записи студентов на курс
// и их прогресс остаются: удаляется группа, а не учёба.
export function DeleteGroupDialog({ groupId, groupName }: { groupId: number; groupName: string }) {
  const [open, setOpen] = useState(false);
  const [pending, startTransition] = useTransition();

  function submit() {
    startTransition(async () => {
      // Успех — redirect на /groups внутри действия; сюда возвращается только ошибка.
      const res = await deleteGroup(groupId);
      if (res?.error) toast.error(res.error);
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="ghost" size="sm" className="font-mono text-[12px] text-destructive hover:text-destructive">
          Удалить поток
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">Удалить поток «{groupName}»?</DialogTitle>
          <DialogDescription>
            Пропадут состав потока и его заявки на правку курса. Студенты останутся записаны на курс, их прогресс и сдачи не
            тронутся.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" onClick={() => setOpen(false)} disabled={pending}>
            Отмена
          </Button>
          <Button variant="destructive" onClick={submit} disabled={pending}>
            {pending ? "Удаляем…" : "Удалить"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
