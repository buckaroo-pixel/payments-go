"use client";

import { useSyncExternalStore } from "react";

function subscribe(onChange: () => void) {
  window.addEventListener("online", onChange);
  window.addEventListener("offline", onChange);
  return () => {
    window.removeEventListener("online", onChange);
    window.removeEventListener("offline", onChange);
  };
}

// useOnline — есть ли у браузера сеть (navigator.onLine). На сервере и до
// гидратации — true, чтобы разметка не расходилась. Флаг честен только в
// одну сторону: «нет сети» браузер сообщает надёжно, «есть» — не гарантия, что
// сервер отвечает.
export function useOnline(): boolean {
  return useSyncExternalStore(
    subscribe,
    () => navigator.onLine,
    () => true,
  );
}
