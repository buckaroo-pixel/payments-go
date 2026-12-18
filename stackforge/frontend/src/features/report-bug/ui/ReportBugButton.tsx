"use client";

import { useActionState, useState } from "react";
import { usePathname } from "next/navigation";
import { Bug, CheckCircle2 } from "lucide-react";
import { isFullBleed } from "@/shared/lib/full-bleed";
import { withKeptForm } from "@/shared/lib/keep-form";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/shared/ui/tooltip";
import { reportBug, type ReportBugState } from "../api/report-bug";

const initial: ReportBugState = {};

/**
 * Кнопка «Сообщить об ошибке». Два места, чтобы не мешать:
 *  - `floating` — плавающая в правом нижнем углу рабочей области на обычных
 *    экранах, красная и поверх содержимого (на задачах и дуэлях правый нижний
 *    угол занят редактором, поэтому там — иконка в шапке);
 *  - `header` — иконка в шапке, только на экранах во всю область (урок,
 *    задача, дуэль, Stacky), где плавающей кнопке места нет.
 */
export function ReportBugButton({ placement }: { placement: "floating" | "header" }) {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);
  const [formKey, setFormKey] = useState(0);
  const bleed = isFullBleed(pathname);
  if ((placement === "floating") === bleed) return null;

  return (
    <Dialog
      open={open}
      onOpenChange={(v) => {
        setOpen(v);
        // Новое открытие — чистая форма, а не прошлое «отправлено».
        if (!v) setFormKey((k) => k + 1);
      }}
    >
      <Tooltip>
        <TooltipTrigger asChild>
          <DialogTrigger asChild>
            <Button
              type="button"
              variant="outline"
              size="icon"
              aria-label="Сообщить об ошибке"
              className={
                placement === "floating"
                  ? "absolute bottom-4 right-4 z-40 size-10 border-destructive bg-destructive text-white hover:bg-destructive/90 hover:text-white"
                  : "size-9 shrink-0 bg-muted text-muted-foreground hover:text-foreground"
              }
            >
              <Bug className="size-4" />
            </Button>
          </DialogTrigger>
        </TooltipTrigger>
        <TooltipContent side={placement === "floating" ? "left" : "bottom"}>Сообщить об ошибке</TooltipContent>
      </Tooltip>
      <DialogContent className="sm:max-w-lg">
        <ReportBugForm key={formKey} pathname={pathname} onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

function ReportBugForm({ pathname, onDone }: { pathname: string; onDone: () => void }) {
  const [state, formAction, pending] = useActionState(withKeptForm(reportBug), initial);

  if (state.ok) {
    return (
      <div className="flex flex-col items-center gap-3 py-6 text-center">
        <CheckCircle2 className="size-8 text-success" />
        <DialogTitle className="font-mono text-[18px] font-bold">Спасибо, репорт отправлен</DialogTitle>
        <DialogDescription>Разберёмся и исправим. Страницу и браузер мы приложили сами.</DialogDescription>
        <Button type="button" variant="outline" className="mt-2" onClick={onDone}>
          Закрыть
        </Button>
      </div>
    );
  }

  return (
    <>
      <DialogHeader>
        <DialogTitle className="font-mono text-[18px] font-bold">Сообщить об ошибке</DialogTitle>
        <DialogDescription>Что пошло не так? Опишите, что вы делали и что ожидали увидеть.</DialogDescription>
      </DialogHeader>
      <form action={formAction} className="flex flex-col gap-3.5">
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="bug-body">Описание</Label>
          <Textarea id="bug-body" name="body" rows={6} required minLength={10} maxLength={4000} autoFocus placeholder="Нажал «Отправить» — ничего не произошло" />
        </div>
        <input type="hidden" name="page_path" value={pathname} />
        <input type="hidden" name="user_agent" value={typeof navigator === "undefined" ? "" : navigator.userAgent} />
        {state.error && <p className="text-sm text-destructive">{state.error}</p>}
        <Button type="submit" disabled={pending} className="h-11">
          {pending ? "Отправляем…" : "Отправить"}
        </Button>
        <p className="text-center font-mono text-[11px] text-muted-foreground">К репорту прикладываются страница и браузер.</p>
      </form>
    </>
  );
}
