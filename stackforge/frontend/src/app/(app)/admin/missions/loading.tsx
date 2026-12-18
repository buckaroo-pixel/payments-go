import { PageContainer } from "@/shared/ui";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Skeleton } from "@/shared/ui/skeleton";

// Форма повторяет AdminMissionsTable: шапка со счётчиком и кнопкой, строки
// "тир · задача с тегами · ветка · проверка · решили · сдачи".
export default function AdminMissionsLoading() {
  return (
    <PageContainer>
      <Card className="min-w-0">
        <CardHeader className="flex-row items-center justify-between gap-3 space-y-0 px-4 py-3">
          <Skeleton className="h-3 w-44" />
          <Skeleton className="h-9 w-36" />
        </CardHeader>
        <CardContent className="space-y-px p-0 pb-1">
          {Array.from({ length: 8 }).map((_, i) => (
            <div key={i} className="flex items-center gap-4 border-t px-4 py-3">
              <Skeleton className="h-5 w-12" />
              <div className="flex flex-1 flex-col gap-1.5">
                <Skeleton className="h-4 w-3/5" />
                <Skeleton className="h-3 w-1/4" />
              </div>
              <Skeleton className="hidden h-3.5 w-32 lg:block" />
              <Skeleton className="h-5 w-24" />
              <Skeleton className="hidden h-3.5 w-10 md:block" />
              <Skeleton className="h-3.5 w-10" />
            </div>
          ))}
        </CardContent>
      </Card>
    </PageContainer>
  );
}
