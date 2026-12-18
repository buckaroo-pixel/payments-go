import { PageContainer } from "@/shared/ui";
import { Card, CardContent } from "@/shared/ui/card";
import { Skeleton } from "@/shared/ui/skeleton";

// Скелетон по форме реального экрана: шапка "сёгун додзё" → вкладки+таблица →
// "твоё место"/"лестница сезона"/"как считается"/"прошлые сезоны" справа — см. CLAUDE.md, "Дизайн-система" →
// "Состояния".
export default function LeaderboardLoading() {
  return (
    <PageContainer>
      <div className="flex min-h-0 flex-1 flex-col gap-4 xl:flex-row">
        <div className="flex min-w-0 flex-1 flex-col gap-4 xl:min-h-0">
          <Card>
            <CardContent className="flex items-center gap-5 p-5">
              <Skeleton className="size-14 shrink-0 rounded" />
              <div className="min-w-0 flex-1 space-y-2.5">
                <Skeleton className="h-3 w-28" />
                <Skeleton className="h-5 w-64" />
                <Skeleton className="h-3 w-72" />
              </div>
            </CardContent>
          </Card>

          <div className="flex gap-2">
            <Skeleton className="h-9 w-40" />
            <Skeleton className="h-9 w-32" />
          </div>

          <Card className="flex min-h-[420px] flex-col">
            <CardContent className="space-y-px p-0 pt-4">
              {Array.from({ length: 8 }).map((_, i) => (
                <div key={i} className="flex items-center gap-4 px-5 py-3">
                  <Skeleton className="h-4 w-6" />
                  <Skeleton className="size-7 shrink-0 rounded" />
                  <Skeleton className="h-4 flex-1" />
                  <Skeleton className="hidden h-3.5 w-14 md:block" />
                  <Skeleton className="h-4 w-14" />
                  <Skeleton className="h-3.5 w-12" />
                </div>
              ))}
            </CardContent>
          </Card>
        </div>

        <div className="flex w-full shrink-0 flex-col gap-4 xl:w-[330px]">
          <Card>
            <CardContent className="space-y-3 p-4">
              <Skeleton className="h-3 w-20" />
              <Skeleton className="h-8 w-24" />
              <Skeleton className="h-1.5 w-full" />
              <Skeleton className="h-3 w-40" />
            </CardContent>
          </Card>
          {Array.from({ length: 3 }).map((_, i) => (
            <Card key={i}>
              <CardContent className="space-y-2.5 p-4">
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-3.5 w-full" />
                <Skeleton className="h-3.5 w-full" />
                <Skeleton className="h-3.5 w-full" />
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </PageContainer>
  );
}
