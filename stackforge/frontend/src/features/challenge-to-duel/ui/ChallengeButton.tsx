"use client";

import { useActionState, useEffect, useState } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Swords } from "lucide-react";
import { challengeToDuel, type ChallengeState } from "../api/challenge-to-duel";
import type { Task } from "@/entities/task/model/types";
import { Button } from "@/shared/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";
import { Label } from "@/shared/ui/label";
import { DuelTaskPicker } from "./DuelTaskPicker";

const initialState: ChallengeState = {};

// ChallengeButton — вызов на дуэль: выбор задачи и вида дуэли — в окне по
// центру, а не формой прямо в строке (строка узкая, раскладка съезжала
// вбок). trigger: "link" — компактное «Вызвать» в строке лидерборда,
// "button" — главная кнопка профиля «Вызвать на дуэль» (ember: на чужом
// профиле это единственное действие экрана).
export function ChallengeButton({
  opponentId,
  opponentNickname,
  tasks,
  trigger = "link",
}: {
  opponentId: number;
  opponentNickname?: string;
  tasks: Task[];
  trigger?: "link" | "button";
}) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [taskId, setTaskId] = useState(() => String(tasks[0]?.id ?? ""));
  const action = challengeToDuel.bind(null, opponentId);
  const [state, formAction, pending] = useActionState(withKeptForm(action), initialState);

  useEffect(() => {
    if (state.duel) {
      toast.success("Вызов отправлен");
      router.push(`/duels/${state.duel.id}`);
    } else if (state.error) {
      toast.error(state.error);
    }
  }, [router, state]);

  if (state.duel) {
    return <span className={trigger === "button" ? "text-sm text-success" : "text-xs text-success"}>Вызов отправлен</span>;
  }

  if (tasks.length === 0) {
    return null;
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        {trigger === "button" ? (
          <Button type="button" className="gap-1.5">
            <Swords />
            Вызвать на дуэль
          </Button>
        ) : (
          <Button type="button" variant="link" size="xs">
            Вызвать
          </Button>
        )}
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">
            Вызов на дуэль{opponentNickname ? ` — @${opponentNickname}` : ""}
          </DialogTitle>
          <DialogDescription>
            Гонка начнётся, когда соперник примет вызов. Рейтинговая дуэль меняет Эло, дружеская — нет.
          </DialogDescription>
        </DialogHeader>
        <form action={formAction} className="flex flex-col gap-4">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor={`duel-mode-${opponentId}`}>Режим</Label>
            <Select name="mode" defaultValue="friendly">
              <SelectTrigger id={`duel-mode-${opponentId}`} className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="friendly">Дружеская</SelectItem>
                <SelectItem value="ranked">Рейтинговая</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <DuelTaskPicker id={`duel-task-${opponentId}`} tasks={tasks} value={taskId} onValueChange={setTaskId} />
          <DialogFooter>
            <Button type="submit" disabled={pending} className="h-10">
              {pending ? "Отправляем…" : "Бросить вызов"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
