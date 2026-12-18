"use client";

import { useCallback, useSyncExternalStore } from "react";

// Булев флаг интерфейса (свёрнутая панель и т.п.) в localStorage: переживает
// перезагрузку, одинаков во всех вкладках (событие storage) и в одной
// вкладке у нескольких компонентов (своё событие). Это удобство отдельного
// браузера — при недоступном хранилище (приватный режим) флаг просто живёт в
// памяти страницы и снова равен значению по умолчанию после перезагрузки.
// На сервере и при гидратации возвращает fallback — без расхождения разметки.
const EVENT = "persistent-flag-change";
const memory = new Map<string, boolean>();

function read(key: string, fallback: boolean): boolean {
  try {
    const raw = window.localStorage.getItem(key);
    if (raw === "1") return true;
    if (raw === "0") return false;
  } catch {
    // хранилище недоступно — берём значение из памяти
  }
  return memory.get(key) ?? fallback;
}

function subscribe(callback: () => void) {
  window.addEventListener("storage", callback);
  window.addEventListener(EVENT, callback);
  return () => {
    window.removeEventListener("storage", callback);
    window.removeEventListener(EVENT, callback);
  };
}

export function usePersistentFlag(key: string, fallback = false): [boolean, (next: boolean) => void] {
  const value = useSyncExternalStore(
    subscribe,
    () => read(key, fallback),
    () => fallback,
  );
  const set = useCallback(
    (next: boolean) => {
      memory.set(key, next);
      try {
        window.localStorage.setItem(key, next ? "1" : "0");
      } catch {
        // см. выше
      }
      window.dispatchEvent(new Event(EVENT));
    },
    [key],
  );
  return [value, set];
}
