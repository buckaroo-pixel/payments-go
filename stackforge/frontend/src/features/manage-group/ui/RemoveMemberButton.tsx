"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { UserMinus } from "lucide-react";
import { removeGroupMember } from "../api/manage-group";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";

// Убрать студента из потока — владелец потока или admin, с подтверждением.
// С курса не отчисляет (см. groups command.RemoveMember).
export function RemoveMemberButton({ groupId, studentId, studentNickname }: { groupId: number; studentId: number; studentNickname: string }) {
  const [open, setOpen] = useState(false);
  const [pending, startTransition] = useTransition();

  function submit() {
    startTransition(async () => {
      const res = await removeGroupMember(groupId, studentId);
      if (res.error) {
        toast.error(res.error);
        return;
      }
      toast.success(`${studentNickname} убран из потока`);
      setOpen(false);
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="ghost" size="icon" className="size-7 text-muted-foreground hover:text-destructive" aria-label={`Убрать ${studentNickname} из потока`}>
          <UserMinus className="size-3.5" />
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">Убрать {studentNickname} из потока?</DialogTitle>
          <DialogDescription>
            Студент пропадёт из состава и очереди проверки потока. Запись на курс, прогресс и сдачи останутся.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" onClick={() => setOpen(false)} disabled={pending}>
            Отмена
          </Button>
          <Button variant="destructive" onClick={submit} disabled={pending}>
            {pending ? "Убираем…" : "Убрать"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
