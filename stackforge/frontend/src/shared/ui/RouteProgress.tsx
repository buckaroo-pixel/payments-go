"use client";

import { useEffect, useRef, useState } from "react";
import { usePathname } from "next/navigation";

// App Router (в отличие от старого Pages Router) не даёт единого события
// "навигация началась/закончилась", поэтому старт полосы ловим сами по
// клику на внутреннюю ссылку (оптимистично, до фактической смены
// маршрута), а конец — по изменению pathname (маршрут действительно
// сменился). Кривая роста — приём из nprogress: движение замедляется по
// мере приближения к 90%, до 100% добирается только по факту смены
// маршрута — так полоса никогда не "врёт", что страница уже загрузилась.
//
// Клики по <Link>/<a> ловятся сами — для мест, где переход вместо этого
// программный (router.push() после успешного входа/регистрации в
// SignInForm/RegisterForm, не по клику на ссылку), вызывающий код сам
// зовёт startRouteProgress() перед push — см. использование там же.
const MAX_VISIBLE_MS = 4000;
const START_EVENT = "routeprogress:start";

export function startRouteProgress() {
  if (typeof window !== "undefined") {
    window.dispatchEvent(new Event(START_EVENT));
  }
}

export function RouteProgress() {
  const pathname = usePathname();
  const [progress, setProgress] = useState(0);
  const [visible, setVisible] = useState(false);
  const frameRef = useRef<number | null>(null);
  const safetyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const hideTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const prevPathnameRef = useRef(pathname);

  function stopTimers() {
    if (frameRef.current !== null) cancelAnimationFrame(frameRef.current);
    if (safetyTimerRef.current) clearTimeout(safetyTimerRef.current);
  }

  function complete() {
    stopTimers();
    setProgress(100);
    if (hideTimerRef.current) clearTimeout(hideTimerRef.current);
    hideTimerRef.current = setTimeout(() => {
      setVisible(false);
      setProgress(0);
    }, 250);
  }

  useEffect(() => {
    function tick() {
      setProgress((p) => (p >= 90 ? p : p + (90 - p) * 0.06));
      frameRef.current = requestAnimationFrame(tick);
    }

    function start() {
      stopTimers();
      setVisible(true);
      setProgress(15);
      frameRef.current = requestAnimationFrame(tick);
      // Подстраховка: переход без смены pathname (например, только
      // query-параметры) или отменённая навигация не должны вешать полосу
      // навсегда.
      safetyTimerRef.current = setTimeout(complete, MAX_VISIBLE_MS);
    }

    function handleClick(e: MouseEvent) {
      if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      const anchor = (e.target as HTMLElement | null)?.closest("a");
      if (!anchor || !anchor.href) return;
      if (anchor.target && anchor.target !== "_self") return;
      if (anchor.hasAttribute("download")) return;
      let url: URL;
      try {
        url = new URL(anchor.href, window.location.href);
      } catch {
        return;
      }
      if (url.origin !== window.location.origin) return;
      // Тот же путь (якорь/хэш на этой же странице) — не переход, а
      // прокрутка (см. scroll-behavior: smooth в globals.css).
      if (url.pathname === window.location.pathname) return;
      start();
    }

    document.addEventListener("click", handleClick);
    window.addEventListener(START_EVENT, start);
    return () => {
      document.removeEventListener("click", handleClick);
      window.removeEventListener(START_EVENT, start);
      stopTimers();
      if (hideTimerRef.current) clearTimeout(hideTimerRef.current);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (prevPathnameRef.current === pathname) return;
    prevPathnameRef.current = pathname;
    complete();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pathname]);

  return (
    <div
      aria-hidden
      className="pointer-events-none fixed inset-x-0 top-0 z-[100] h-[3px] bg-brand transition-[width,opacity] duration-200 ease-out motion-reduce:transition-none"
      style={{ width: `${progress}%`, opacity: visible ? 1 : 0 }}
    />
  );
}
