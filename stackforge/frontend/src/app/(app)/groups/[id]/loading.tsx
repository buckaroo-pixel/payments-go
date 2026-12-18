import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Skeleton } from "@/shared/ui/skeleton";

// Скелетон по форме реального экрана: шапка курса+статы → таблица студентов
// → правая колонка (очередь проверки + "требует внимания") — см. CLAUDE.md,
// "Дизайн-система" → "Состояния".
export default function GroupDetailLoading() {
  return (
    <>
      <div className="flex min-h-0 flex-1 flex-col gap-4 xl:flex-row">
        <div className="flex min-w-0 flex-1 flex-col gap-4 xl:min-h-0">
          <Card>
            <CardContent className="flex flex-col items-start gap-5 p-5 md:flex-row md:items-center">
              <div className="min-w-0 flex-1 space-y-2.5">
                <Skeleton className="h-3 w-28" />
                <Skeleton className="h-5 w-40" />
                <Skeleton className="h-3 w-48" />
              </div>
              <Skeleton className="h-16 w-full md:w-64" />
            </CardContent>
          </Card>

          <Card className="flex min-h-[420px] flex-col xl:min-h-0 xl:flex-1">
            <CardHeader className="flex-row items-center justify-between space-y-0 px-5 py-4">
              <Skeleton className="h-4 w-20" />
              <Skeleton className="h-5 w-8" />
            </CardHeader>
            <CardContent className="space-y-px p-0 pb-1">
              {Array.from({ length: 6 }).map((_, i) => (
                <div key={i} className="flex items-center gap-3 border-t px-5 py-3">
                  <Skeleton className="size-7 shrink-0 rounded" />
                  <Skeleton className="h-3.5 w-24" />
                  <Skeleton className="h-1.5 flex-1" />
                  <Skeleton className="hidden h-3.5 w-10 shrink-0 sm:block" />
                  <Skeleton className="hidden h-3.5 w-32 shrink-0 md:block" />
                </div>
              ))}
            </CardContent>
          </Card>
        </div>

        <div className="flex w-full shrink-0 flex-col gap-4 xl:w-[340px]">
          <Card>
            <CardContent className="space-y-3 p-4">
              <Skeleton className="h-4 w-28" />
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
            </CardContent>
          </Card>
          <Card>
            <CardContent className="space-y-2.5 p-4">
              <Skeleton className="h-3 w-24" />
              <Skeleton className="h-4 w-full" />
              <Skeleton className="h-4 w-3/4" />
            </CardContent>
          </Card>
        </div>
      </div>
    </>
  );
}
