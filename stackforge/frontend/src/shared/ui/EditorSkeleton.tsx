import { Skeleton } from "./skeleton";

// Заглушка редактора кода на время загрузки Monaco: тёмная панель той же
// формы, что и сам редактор (--code одинакова в обеих темах), с полосками
// вместо строк — ничего не прыгает, когда редактор появляется. Заменяет
// голый "Loading…" из @monaco-editor/react.
const LINES = ["w-2/5", "w-3/5", "w-1/3", "w-1/2", "w-2/3", "w-1/4"];

export function EditorSkeleton() {
  return (
    <div className="flex h-full min-h-[180px] w-full flex-col gap-3 bg-code px-4 py-4" role="status" aria-label="Редактор загружается">
      {LINES.map((w, i) => (
        <Skeleton key={i} className={`h-3 ${w} bg-white/10`} />
      ))}
    </div>
  );
}
