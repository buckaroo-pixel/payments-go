"use client";

import { useEffect, useRef } from "react";
import { useRouter } from "next/navigation";
import { WifiOff } from "lucide-react";
import { toast } from "sonner";
import { useOnline } from "@/shared/lib/use-online";

// Полоса «нет сети» поверх всего приложения. Экран не блокируем: у студента
// может быть набранный код или открытый терминал — они остаются на месте
// (черновик в localStorage, терминал сам переподключится), а полоса лишь
// объясняет, почему кнопки не срабатывают. Когда сеть вернулась — тост и
// router.refresh(), чтобы экран подтянул свежие данные.
export function OfflineBanner() {
  const online = useOnline();
  const router = useRouter();
  const wasOffline = useRef(false);

  useEffect(() => {
    if (!online) {
      wasOffline.current = true;
      return;
    }
    if (wasOffline.current) {
      wasOffline.current = false;
      toast.success("Связь восстановлена");
      router.refresh();
    }
  }, [online, router]);

  if (online) return null;

  return (
    <div
      role="status"
      aria-live="polite"
      className="fixed inset-x-0 top-0 z-[60] flex items-center justify-center gap-2 border-b border-state/40 bg-state-soft px-4 py-2 text-center font-mono text-[12.5px] text-state"
    >
      <WifiOff className="size-4 shrink-0" aria-hidden />
      Нет подключения к сети — изменения не сохранятся, пока связь не вернётся
    </div>
  );
}
