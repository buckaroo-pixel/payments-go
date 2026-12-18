"use client";

import { useCallback, useMemo, useState } from "react";
import { AuthSheetContext } from "../model/context";
import { AuthTabs, type AuthTab } from "./AuthTabs";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/shared/ui/sheet";

const COPY: Record<AuthTab, { title: string; description: string }> = {
  "sign-in": { title: "Вход в StackForge", description: "Войдите по email или никнейму, чтобы продолжить обучение." },
  "sign-up": { title: "Создайте аккаунт", description: "Регистрация занимает минуту, карта не нужна." },
};

// AuthSheetProvider — вход и регистрация в шторке справа вместо отдельной
// страницы: посетитель лендинга или витрины не уходит со страницы. Та же
// механика Sheet, что у оглавления урока (там слева, здесь справа). Страница
// /login остаётся для прямых ссылок, приглашений и редиректов с закрытых
// страниц. Формы — те же, что на странице входа (AuthTabs): после успешного
// входа они сами переходят на callbackUrl или «/».
export function AuthSheetProvider({ children }: { children: React.ReactNode }) {
  const [state, setState] = useState<{ open: boolean; tab: AuthTab; callbackUrl?: string }>({ open: false, tab: "sign-in" });

  const open = useCallback((tab: AuthTab, callbackUrl?: string) => setState({ open: true, tab, callbackUrl }), []);
  const api = useMemo(() => ({ open }), [open]);
  const copy = COPY[state.tab];

  return (
    <AuthSheetContext.Provider value={api}>
      {children}
      <Sheet open={state.open} onOpenChange={(next) => setState((s) => ({ ...s, open: next }))}>
        <SheetContent side="right" className="flex w-full flex-col gap-0 overflow-y-auto p-0 sm:max-w-[440px]">
          <SheetHeader className="gap-1.5 px-6 pb-2 pt-8 pr-12">
            <SheetTitle className="font-mono text-xl font-bold tracking-tight">{copy.title}</SheetTitle>
            <SheetDescription>{copy.description}</SheetDescription>
          </SheetHeader>
          <div className="px-6 pb-8 pt-4 [&_form_button]:h-11 [&_form_button]:text-base [&_form_input]:h-11 [&_form_input]:text-base [&_form_label]:text-base">
            <AuthTabs callbackUrl={state.callbackUrl} tab={state.tab} onTabChange={(tab) => setState((s) => ({ ...s, tab }))} />
          </div>
        </SheetContent>
      </Sheet>
    </AuthSheetContext.Provider>
  );
}
