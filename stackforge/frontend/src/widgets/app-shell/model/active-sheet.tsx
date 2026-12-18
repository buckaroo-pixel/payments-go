"use client";

import { createContext, useContext, useState } from "react";

// Какая из шторок каркаса открыта прямо сейчас — на весь экран ровно одна:
// мобильное меню (Topbar) и оглавление урока (LessonToc) живут в разных
// поддеревьях компонентов, но их Sheet должны исключать друг друга (см.
// CLAUDE.md, "Шаг 3": "если открыта одна, вторая закрыта"). Без этого
// контекста каждая шторка сама решала бы, открываться ли, не зная про соседей.
type ActiveSheet = "nav" | "toc" | null;

const ActiveSheetContext = createContext<{
  active: ActiveSheet;
  setActive: (v: ActiveSheet) => void;
} | null>(null);

export function ActiveSheetProvider({ children }: { children: React.ReactNode }) {
  const [active, setActive] = useState<ActiveSheet>(null);
  return <ActiveSheetContext.Provider value={{ active, setActive }}>{children}</ActiveSheetContext.Provider>;
}

/** open/onOpenChange — тот же контракт, что и у Sheet, готово к open={...} onOpenChange={...}. */
export function useSheetSlot(id: "nav" | "toc") {
  const ctx = useContext(ActiveSheetContext);
  if (!ctx) throw new Error("useSheetSlot вне ActiveSheetProvider");
  return {
    open: ctx.active === id,
    onOpenChange: (v: boolean) => ctx.setActive(v ? id : null),
  };
}
