import { Suspense } from "react";
import { requireSession } from "@/shared/session";
import { listAssistantThreads } from "@/entities/assistant-thread";
import { StackyRailSkeleton } from "@/shared/ui/page-skeletons";
import { StackyThreadsList } from "@/widgets/stacky-threads-list";

const THREADS_PAGE_LIMIT = 50;

// Рейка тредов живёт здесь, а не в page.tsx: Next.js не перерендеривает
// layout при переходе между /stacky/[threadId] (сохраняет состояние,
// остаётся интерактивным), поэтому переключение/создание/удаление/
// переименование треда не перезагружает список и не мигает всем экраном —
// меняется только содержимое справа (children).
//
// Список тредов грузится в своём Suspense: рейка показывает скелетон, пока
// идёт запрос, а контент справа (и его loading.tsx) не ждёт её и не ждёт
// layout целиком.
async function ThreadsRail() {
  const session = await requireSession();
  const threadsPage = await listAssistantThreads(session.accessToken, undefined, THREADS_PAGE_LIMIT);
  return <StackyThreadsList threads={threadsPage.items} />;
}

export default function StackyLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-0 flex-1">
      <Suspense fallback={<StackyRailSkeleton />}>
        <ThreadsRail />
      </Suspense>
      {/* Точечная сетка рабочей области (.blueprint), как у остальных экранов:
          Stacky идёт full-bleed без неё от каркаса, поэтому подложка здесь. */}
      <div className="blueprint flex min-h-0 min-w-0 flex-1">{children}</div>
    </div>
  );
}
