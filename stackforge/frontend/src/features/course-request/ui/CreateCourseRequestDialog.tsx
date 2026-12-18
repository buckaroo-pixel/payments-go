"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { FilePenLine } from "lucide-react";
import { createCourseRequest } from "../api/course-request";
import { Button } from "@/shared/ui/button";
import { Textarea } from "@/shared/ui/textarea";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";

const MAX_LEN = 2000;

// Вложений нет: в MVP нет объектного хранилища, кнопка "прикрепить файл"
// без загрузки была бы заглушкой (см. CLAUDE.md, "Заглушек нет") — материал
// вуза описывается текстом или ссылкой.
export function CreateCourseRequestDialog({ groupId }: { groupId: number }) {
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const [pending, startTransition] = useTransition();

  function submit() {
    startTransition(async () => {
      try {
        await createCourseRequest(groupId, text.trim());
        toast.success("Заявка отправлена");
        setOpen(false);
        setText("");
      } catch (err) {
        toast.error(err instanceof Error ? err.message : "не удалось отправить заявку");
      }
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm" className="h-9 w-full gap-1.5 font-mono text-[12px]">
          <FilePenLine className="size-3.5" />
          Подать заявку
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">Заявка на правку курса</DialogTitle>
          <DialogDescription>Что нужно изменить или добавить в материалах курса. Ссылку на файлы вуза можно вставить в текст.</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-2">
          <Textarea
            value={text}
            onChange={(e) => setText(e.target.value.slice(0, MAX_LEN))}
            className="min-h-32 text-[13.5px]"
            disabled={pending}
            aria-label="Текст заявки"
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
