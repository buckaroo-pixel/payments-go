"use client";

import { useSyncExternalStore } from "react";
import { useTheme } from "next-themes";
import { Moon, Sun } from "lucide-react";
import { Switch } from "@/shared/ui/switch";

// Переключатель темы «солнце — тумблер — луна».
// Положение тумблера — фактическая тема (resolvedTheme), в том числе когда
// она пришла из системной настройки; щелчок фиксирует выбранную явно.
export function ThemeToggle() {
  const { resolvedTheme, setTheme } = useTheme();
  // До монтирования на клиенте next-themes ещё не знает разрешённую тему —
  // тумблер рисуется в выключенном положении и невидимым, чтобы не словить
  // hydration mismatch. useSyncExternalStore вместо useEffect+setState — тот
  // же результат без cascading render.
  const mounted = useSyncExternalStore(
    () => () => {},
    () => true,
    () => false,
  );
  const dark = mounted && resolvedTheme === "dark";

  return (
    <div className="flex items-center gap-2">
      <Sun className="size-3.5 text-muted-foreground" aria-hidden />
      <Switch
        checked={dark}
        onCheckedChange={(v) => setTheme(v ? "dark" : "light")}
        aria-label="Тёмная тема"
        className={mounted ? "data-[state=checked]:bg-brand" : "opacity-0"}
      />
      <Moon className="size-3.5 text-muted-foreground" aria-hidden />
    </div>
  );
}
