"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { MessageSquarePlus } from "lucide-react";
import { sendTeacherNote } from "../api/write-student-note";
import { Button } from "@/shared/ui/button";
import { Textarea } from "@/shared/ui/textarea";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";

const MAX_LEN = 200;

// Одна заметка в день на пару (преподаватель, студент) — бэкенд отказывает
// второй попытке (apperr.Invalid), здесь это просто текст ошибки, не
// клиентский предрасчёт (не знаем здесь, отправлял ли учитель заметку этому
// студенту сегодня без похода в API). Ответа у студента нет — заметка идёт
// в его ленту уведомлений тем же каналом, что и отклонённая работа.
export function WriteNoteDialog({ groupId, studentId, studentNickname }: { groupId: number; studentId: number; studentNickname: string }) {
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const [pending, startTransition] = useTransition();

  function submit() {
    startTransition(async () => {
      try {
        await sendTeacherNote(groupId, studentId, text.trim());
        toast.success(`Заметка отправлена — ${studentNickname}`);
        setOpen(false);
        setText("");
      } catch (err) {
        toast.error(err instanceof Error ? err.message : "не удалось отправить заметку");
      }
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="xs" className="gap-1.5">
          <MessageSquarePlus className="size-3.5" />
          написать студенту
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">Заметка — {studentNickname}</DialogTitle>
          <DialogDescription>
            Короткое сообщение без вложений. Студент увидит его в уведомлениях, ответить не сможет — не больше одной заметки в день.
          </DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-2">
          <Textarea
            value={text}
            onChange={(e) => setText(e.target.value.slice(0, MAX_LEN))}
            maxLength={MAX_LEN}
            placeholder="Например: отличная работа над задачей на права доступа!"
            className="min-h-24 text-[13.5px]"
            disabled={pending}
            aria-label="Текст заметки"
          />
          <span className="self-end font-mono text-[11px] text-muted-foreground">
            {text.length}/{MAX_LEN}
          </span>
          <DialogFooter>
            <Button type="button" onClick={submit} disabled={pending || text.trim() === ""} className="h-10">
              {pending ? "Отправляем…" : "Отправить"}
            </Button>
          </DialogFooter>
        </div>
      </DialogContent>
    </Dialog>
  );
}
