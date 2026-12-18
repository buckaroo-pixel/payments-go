import { useSyncExternalStore } from "react";

function subscribe() {
  return () => {};
}

/**
 * false на сервере и во время гидратации, true сразу после неё. Всё, что
 * читает браузерное хранилище (черновики редактора), рисуется только с
 * этого момента — иначе разметка сервера и клиента разошлась бы.
 */
export function useIsClient(): boolean {
  return useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
}
