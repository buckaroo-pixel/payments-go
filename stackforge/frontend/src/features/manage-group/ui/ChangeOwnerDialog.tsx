"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { UserRoundCog } from "lucide-react";
import { changeGroupOwner } from "../api/manage-group";
import { UserPicker } from "./UserPicker";
import type { UserSearchItem } from "@/entities/user";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";

// Передать поток другому преподавателю — только admin. Нынешний владелец
// виден в списке с пометкой и не выбирается: передача самому себе ничего
// не меняет.
export function ChangeOwnerDialog({ groupId, ownerId }: { groupId: number; ownerId: number }) {
  const [open, setOpen] = useState(false);
  const [owner, setOwner] = useState<UserSearchItem | null>(null);
  const [pending, startTransition] = useTransition();

  function submit() {
    if (!owner) return;
    startTransition(async () => {
      const res = await changeGroupOwner(groupId, owner.id);
      if (res.error) {
        toast.error(res.error);
        return;
      }
      toast.success(`Поток передан — ${owner.nickname}`);
      setOpen(false);
      setOwner(null);
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm" className="gap-1.5 font-mono text-[12px]">
          <UserRoundCog className="size-3.5" />
          Сменить преподавателя
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">Сменить преподавателя</DialogTitle>
          <DialogDescription>Новый преподаватель получит поток целиком: состав, очередь проверки и заявки на правку курса.</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-3">
          <UserPicker
            id="group-new-owner"
            label="Преподаватель"
            role="teacher"
            value={owner}
            onChange={setOwner}
            excludeIds={new Set([ownerId])}
            excludedLabel="ведёт сейчас"
            disabled={pending}
          />
          <DialogFooter>
            <Button type="button" onClick={submit} disabled={pending || !owner} className="h-10">
              {pending ? "Передаём…" : "Передать поток"}
            </Button>
          </DialogFooter>
        </div>
      </DialogContent>
    </Dialog>
  );
}
