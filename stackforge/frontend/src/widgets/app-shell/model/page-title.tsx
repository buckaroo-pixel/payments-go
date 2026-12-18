"use client";

import { createContext, useContext, useLayoutEffect, useState } from "react";

// Заголовок шапки из данных экрана (название урока, курса потока, режим
// дуэли): шапка называет то, что открыто, а не раздел.
// Экран-сущность рендерит <PageTitle>, шапка читает его отсюда; без него —
// заголовок раздела по пути (routeMeta). На первом рендере страницы с
// сервера в шапке заголовок раздела, после гидрации — заголовок экрана; при
// переходах внутри приложения замена идёт в том же кадре.
type Meta = { crumb?: string; title: string } | null;

const PageTitleContext = createContext<{ meta: Meta; setMeta: (m: Meta) => void } | null>(null);

export function PageTitleProvider({ children }: { children: React.ReactNode }) {
  const [meta, setMeta] = useState<Meta>(null);
  return <PageTitleContext.Provider value={{ meta, setMeta }}>{children}</PageTitleContext.Provider>;
}

export function usePageTitle(): Meta {
  return useContext(PageTitleContext)?.meta ?? null;
}

/** Задаёт заголовок шапки, пока экран открыт; ничего не рисует. */
export function PageTitle({ title, crumb }: { title: string; crumb?: string }) {
  const setMeta = useContext(PageTitleContext)?.setMeta;
  useLayoutEffect(() => {
    if (!setMeta) return;
    setMeta({ title, crumb });
    return () => setMeta(null);
  }, [setMeta, title, crumb]);
  return null;
}
