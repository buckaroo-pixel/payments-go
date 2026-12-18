"use client";

import { useActionState, useState } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import { ArrowRight, CheckCircle2 } from "lucide-react";
import { requestDemo, type RequestDemoState } from "../api/request-demo";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";

const initial: RequestDemoState = {};

// Заявка вуза на демо: сохраняется в core-api (core.demo_requests), админ
// видит её в «Заявках на демо». После отправки — подтверждение вместо формы.
export function RequestDemoDialog({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState(false);
  const [formKey, setFormKey] = useState(0);
  return (
    <Dialog
      open={open}
      onOpenChange={(v) => {
        setOpen(v);
        // Новое открытие — чистая форма, а не прошлое «заявка отправлена».
        if (!v) setFormKey((k) => k + 1);
      }}
    >
      <DialogTrigger asChild>{children}</DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <RequestDemoForm key={formKey} onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

function RequestDemoForm({ onDone }: { onDone: () => void }) {
  const [state, formAction, pending] = useActionState(withKeptForm(requestDemo), initial);

  if (state.ok) {
    return (
      <div className="flex flex-col items-center gap-3 py-6 text-center">
        <CheckCircle2 className="size-8 text-success" />
        <DialogTitle className="font-mono text-[18px] font-bold">Заявка отправлена</DialogTitle>
        <DialogDescription>Свяжемся с вами по почте в течение рабочего дня и договоримся о показе.</DialogDescription>
        <Button type="button" variant="outline" className="mt-2" onClick={onDone}>
          Закрыть
        </Button>
      </div>
    );
  }

  return (
    <>
      <DialogHeader>
        <DialogTitle className="font-mono text-[18px] font-bold">Демо для вуза</DialogTitle>
        <DialogDescription>Покажем платформу на вашей программе: курс, автопроверку, поток и прогресс группы.</DialogDescription>
      </DialogHeader>
      <form action={formAction} className="flex flex-col gap-3.5">
        <Field id="demo-institution" label="Учебное заведение" name="institution" required placeholder="МГТУ им. Н. Э. Баумана" />
        <Field id="demo-name" label="Как к вам обращаться" name="contact_name" required placeholder="Анна Петрова, методист" />
        <div className="grid gap-3.5 sm:grid-cols-2">
          <Field id="demo-email" label="Почта" name="email" type="email" required placeholder="name@university.ru" />
          <Field id="demo-phone" label="Телефон (по желанию)" name="phone" type="tel" placeholder="+7 900 000-00-00" />
        </div>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="demo-comment">Что хотите посмотреть (по желанию)</Label>
          <Textarea id="demo-comment" name="comment" rows={3} maxLength={2000} placeholder="Курсы, размер потока, сроки" />
        </div>
        {/* Ловушка для ботов: человек это поле не видит и не заполняет. */}
        <input type="text" name="website" tabIndex={-1} autoComplete="off" aria-hidden className="hidden" />
        {state.error && <p className="text-sm text-destructive">{state.error}</p>}
        <Button type="submit" disabled={pending} className="mt-1 h-11 gap-1.5">
          {pending ? "Отправляем…" : "Отправить заявку"}
          {!pending && <ArrowRight />}
        </Button>
        <p className="text-center font-mono text-[11px] text-muted-foreground">Данные нужны только для связи по демо.</p>
      </form>
    </>
  );
}

function Field({
  id,
  label,
  name,
  type = "text",
  required,
  placeholder,
}: {
  id: string;
  label: string;
  name: string;
  type?: string;
  required?: boolean;
  placeholder?: string;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input id={id} name={name} type={type} required={required} placeholder={placeholder} />
    </div>
  );
}
