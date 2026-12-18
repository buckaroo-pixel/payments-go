import { PageContainer } from "@/shared/ui";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Skeleton } from "@/shared/ui/skeleton";

// Скелетон по форме реального экрана (поиск и две иконки — фильтры и
// сортировка — над обеими колонками →
// таблица → карточка "Ветки"), не серые прямоугольники наугад — см.
// CLAUDE.md, "Дизайн-система" → "Состояния".
export default function MissionsLoading() {
  return (
    <PageContainer>
      <div className="flex flex-col gap-3">
        <div className="flex items-center gap-1.5">
          <Skeleton className="h-9 min-w-0 flex-1 sm:max-w-md" />
          <Skeleton className="size-9 shrink-0" />
          <Skeleton className="size-9 shrink-0" />
        </div>
        <div className="flex flex-col gap-4 xl:flex-row">
          <div className="flex min-w-0 flex-1 flex-col gap-3">
            <Card>
              <CardHeader className="flex-row items-center justify-between space-y-0 px-4 py-3">
                <Skeleton className="h-3 w-24" />
              </CardHeader>
              <CardContent className="space-y-px p-0 pb-1">
                {Array.from({ length: 8 }).map((_, i) => (
                  <div key={i} className="flex items-center gap-4 border-t px-4 py-3">
                    <Skeleton className="size-2 shrink-0 rounded-full" />
                    <Skeleton className="h-5 w-14 shrink-0" />
                    <Skeleton className="h-4 flex-1" />
                    <Skeleton className="h-4 w-10 shrink-0" />
                  </div>
                ))}
              </CardContent>
            </Card>
          </div>
          <div className="flex w-full shrink-0 flex-col gap-4 xl:w-[312px]">
            <Card>
              <CardContent className="space-y-4 p-4">
                <Skeleton className="h-4 w-16" />
                <Skeleton className="h-1.5 w-full" />
                <Skeleton className="h-1.5 w-full" />
              </CardContent>
            </Card>
          </div>
        </div>
      </div>
    </PageContainer>
  );
}
