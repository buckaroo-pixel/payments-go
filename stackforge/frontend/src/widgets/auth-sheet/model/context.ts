"use client";

import { createContext, useContext } from "react";
import type { AuthTab } from "../ui/AuthTabs";

// AuthSheetApi — открыть шторку входа/регистрации. Контекст есть только на
// публичных страницах, где смонтирован AuthSheetProvider; без него (например, на
// самой странице /login) ссылки «Войти»/«Начать» работают как обычные.
export interface AuthSheetApi {
  open: (tab: AuthTab, callbackUrl?: string) => void;
}

export const AuthSheetContext = createContext<AuthSheetApi | null>(null);

export function useAuthSheet(): AuthSheetApi | null {
  return useContext(AuthSheetContext);
}
