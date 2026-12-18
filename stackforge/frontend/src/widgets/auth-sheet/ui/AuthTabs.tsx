"use client";

import { useSearchParams } from "next/navigation";
import { cn } from "cn";
import { SignInForm } from "@/features/sign-in";
import { RegisterForm } from "@/features/sign-up";
import { Tabs, TabsList, TabsTrigger } from "@/shared/ui/tabs";

export type AuthTab = "sign-in" | "sign-up";

// Неактивная форма: невидима сразу. Переходы у потомков выключены — у
// кнопок transition-all анимирует и visibility, и без этого кнопка старой
// формы исчезала с задержкой, уже после появления новой.
const HIDDEN = "invisible [&_*]:!transition-none";

// Вход и регистрация — обе формы всегда в разметке, в одной ячейке сетки:
// карточка берёт высоту большей и не прыгает при переключении (TabsContent
// Radix убирал неактивную форму целиком). Неактивная — invisible и inert:
// не видна, не в табуляции, не заполняется. Переключение без анимации:
// у вкладок снят transition примитива — меняется только содержимое.
// Вкладка живёт в адресе (?tab=sign-up), а не в состоянии компонента:
// ссылки шапки «Войти»/«Начать» ведут на тот же маршрут, и состояние,
// заданное один раз при монтировании, их не замечало. Смена вкладки —
// window.history.replaceState, без запроса на сервер (useSearchParams его
// видит); поля обеих форм при этом не теряются.
//
// В шторке на публичных страницах (AuthSheetProvider) вкладка управляется
// снаружи (tab/onTabChange): адрес страницы, на которой открыта шторка, не
// трогаем.
export function AuthTabs({
  callbackUrl,
  tab: controlledTab,
  onTabChange,
}: {
  callbackUrl?: string;
  tab?: AuthTab;
  onTabChange?: (tab: AuthTab) => void;
}) {
  const searchParams = useSearchParams();
  const tab: AuthTab = controlledTab ?? (searchParams.get("tab") === "sign-up" ? "sign-up" : "sign-in");

  function selectTab(next: AuthTab) {
    if (onTabChange) {
      onTabChange(next);
      return;
    }
    const params = new URLSearchParams(searchParams);
    if (next === "sign-up") params.set("tab", "sign-up");
    else params.delete("tab");
    const query = params.toString();
    window.history.replaceState(null, "", query ? `?${query}` : window.location.pathname);
  }

  return (
    <Tabs value={tab} onValueChange={(v) => selectTab(v as AuthTab)}>
      <TabsList className="h-11 w-full">
        <TabsTrigger value="sign-in" className="text-base transition-none after:transition-none">
          Войти
        </TabsTrigger>
        <TabsTrigger value="sign-up" className="text-base transition-none after:transition-none">
          Регистрация
        </TabsTrigger>
      </TabsList>
      <div className="grid pt-6">
        <div className={cn("col-start-1 row-start-1", tab !== "sign-in" && HIDDEN)} inert={tab !== "sign-in"}>
          <SignInForm callbackUrl={callbackUrl} />
        </div>
        <div className={cn("col-start-1 row-start-1", tab !== "sign-up" && HIDDEN)} inert={tab !== "sign-up"}>
          <RegisterForm callbackUrl={callbackUrl} />
        </div>
      </div>
    </Tabs>
  );
}
