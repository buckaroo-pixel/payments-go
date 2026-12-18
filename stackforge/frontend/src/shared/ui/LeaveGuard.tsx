"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { ConfirmDialog } from "./ConfirmDialog";

// Предупреждение о несохранённых изменениях. Пока active — закрытие и
// перезагрузка вкладки спрашивают у браузера подтверждение, а переход по
// внутренней ссылке (сайдбар, вкладки разделов, «назад» на странице) сначала
// открывает модалку «Уйти без сохранения?». Ссылки с модификаторами,
// target/download и якоря на этой же странице не перехватываются.
//
// Кнопка «назад» браузера и программные router.push не перехватываются — для
// них остаётся только предупреждение браузера при закрытии.
export function LeaveGuard({ active }: { active: boolean }) {
  const router = useRouter();
  const [target, setTarget] = useState<string | null>(null);

  useEffect(() => {
    if (!active) return;

    const onBeforeUnload = (e: BeforeUnloadEvent) => e.preventDefault();

    const onClick = (e: MouseEvent) => {
      if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      const anchor = (e.target as Element | null)?.closest?.("a[href]") as HTMLAnchorElement | null;
      if (!anchor || (anchor.target && anchor.target !== "_self") || anchor.hasAttribute("download")) return;
      const url = new URL(anchor.href, window.location.href);
      if (url.origin !== window.location.origin) return;
      if (url.pathname === window.location.pathname && url.search === window.location.search) return;
      e.preventDefault();
      e.stopPropagation();
      setTarget(url.pathname + url.search + url.hash);
    };

    window.addEventListener("beforeunload", onBeforeUnload);
    document.addEventListener("click", onClick, true);
    return () => {
      window.removeEventListener("beforeunload", onBeforeUnload);
      document.removeEventListener("click", onClick, true);
    };
  }, [active]);

  return (
    <ConfirmDialog
      open={target !== null}
      onOpenChange={(o) => !o && setTarget(null)}
      title="Есть несохранённые изменения"
      description="Если уйти сейчас, введённое будет потеряно."
      confirmLabel="Уйти без сохранения"
      cancelLabel="Остаться"
      onConfirm={() => {
        const to = target;
        setTarget(null);
        if (to) router.push(to);
      }}
    />
  );
}
