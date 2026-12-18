"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { UserPlus } from "lucide-react";
import { addGroupMember } from "../api/manage-group";
import { UserPicker } from "./UserPicker";
import type { UserSearchItem } from "@/entities/user";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";

// Добавить студента в поток поиском по нику — у admin и у преподавателя-
// владельца (так же пускает POST /groups/{id}/members). Уже состоящие видны
// с пометкой.
export function AddMemberDialog({ groupId, memberIds }: { groupId: number; memberIds: number[] }) {
  const [open, setOpen] = useState(false);
  const [student, setStudent] = useState<UserSearchItem | null>(null);
  const [pending, startTransition] = useTransition();

  function submit() {
    if (!student) return;
    startTransition(async () => {
      const res = await addGroupMember(groupId, student.id);
      if (res.error) {
        toast.error(res.error);
        return;
      }
      toast.success(`${student.nickname} в потоке`);
      setStudent(null);
      setOpen(false);
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm" className="gap-1.5 font-mono text-[12px]">
          <UserPlus className="size-3.5" />
          Добавить студента
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">Добавить студента</DialogTitle>
          <DialogDescription>Если студент ещё не записан на курс потока, запись появится вместе с добавлением.</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-3">
          <UserPicker
            id="group-add-member"
            label="Студент"
            role="student"
            value={student}
            onChange={setStudent}
            excludeIds={new Set(memberIds)}
            disabled={pending}
          />
          <DialogFooter>
            <Button type="button" onClick={submit} disabled={pending || !student} className="h-10">
              {pending ? "Добавляем…" : "Добавить"}
            </Button>
          </DialogFooter>
        </div>
      </DialogContent>
    </Dialog>
  );
}
