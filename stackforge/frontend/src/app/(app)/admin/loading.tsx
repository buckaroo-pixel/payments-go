import { PageContainer } from "@/shared/ui";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Skeleton } from "@/shared/ui/skeleton";

// Скелетон по форме реального экрана: шапка+статы → каталог требует
// внимания → потоки вузов справа — см. CLAUDE.md, "Дизайн-система" →
// "Состояния".
export default function OpsLoading() {
  return (
    <PageContainer>
      <div className="flex min-h-0 flex-1 flex-col gap-4 xl:flex-row">
        <div className="flex min-w-0 flex-1 flex-col gap-4 xl:min-h-0">
          <Card>
            <CardContent className="flex flex-col items-start gap-5 p-5 md:flex-row md:items-center">
              <div className="min-w-0 flex-1 space-y-2.5">
                <Skeleton className="h-3 w-32" />
                <Skeleton className="h-5 w-44" />
                <Skeleton className="h-3 w-64" />
              </div>
              <Skeleton className="h-16 w-full md:w-64" />
            </CardContent>
          </Card>

          <Card className="min-w-0">
            <CardHeader className="px-4 py-3">
              <Skeleton className="h-3 w-40" />
            </CardHeader>
            <CardContent className="space-y-px p-0 pb-1">
              {Array.from({ length: 3 }).map((_, i) => (
                <div key={i} className="flex items-center gap-3 border-t px-4 py-3">
                  <Skeleton className="size-4 shrink-0" />
                  <Skeleton className="h-3.5 flex-1" />
                  <Skeleton className="h-8 w-24 shrink-0" />
                </div>
              ))}
            </CardContent>
          </Card>
        </div>

        <div className="flex w-full shrink-0 flex-col gap-4 xl:w-[340px]">
          <Card>
            <CardHeader className="p-4 pb-3">
              <Skeleton className="h-4 w-28" />
            </CardHeader>
            <CardContent className="space-y-4 p-4 pt-0">
              {Array.from({ length: 4 }).map((_, i) => (
                <div key={i} className="space-y-1.5">
                  <Skeleton className="h-3.5 w-full" />
                  <Skeleton className="h-1.5 w-full" />
                  <Skeleton className="h-3 w-3/4" />
                </div>
              ))}
            </CardContent>
          </Card>
        </div>
      </div>
    </PageContainer>
  );
}
