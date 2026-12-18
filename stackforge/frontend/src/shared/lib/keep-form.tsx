"use client";

import { useEffect } from "react";

// React 19 после form action сбрасывает неконтролируемую форму — и при
// ошибке студент теряет набранное. Действие, которое закончилось ошибкой,
// помечает сброс как ненужный (keepFormValues / withKeptForm), а один
// глобальный слушатель (KeepFormOnError в корне) отменяет именно этот reset.
let keepNextReset = false;
let timer: ReturnType<typeof setTimeout> | undefined;

/** Вызвать в обработчике формы перед выходом по ошибке: введённое останется. */
export function keepFormValues() {
  keepNextReset = true;
  clearTimeout(timer);
  // Сброс приходит сразу вслед за завершением действия; таймер — страховка,
  // чтобы флаг не пережил форму, у которой reset так и не случился.
  timer = setTimeout(() => (keepNextReset = false), 2000);
}

/** Обёртка для useActionState: если вернулось состояние с `error`, значения полей не сбрасываются. */
export function withKeptForm<S extends { error?: string }, P = FormData>(action: (prev: S, payload: P) => Promise<S>) {
  return async (prev: S, payload: P): Promise<S> => {
    const next = await action(prev, payload);
    if (next?.error) keepFormValues();
    return next;
  };
}

/** Один раз в корне приложения (app/layout.tsx). */
export function KeepFormOnError() {
  useEffect(() => {
    const onReset = (e: Event) => {
      if (!keepNextReset) return;
      keepNextReset = false;
      e.preventDefault();
    };
    document.addEventListener("reset", onReset, true);
    return () => document.removeEventListener("reset", onReset, true);
  }, []);
  return null;
}
