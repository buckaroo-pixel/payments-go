import { PageContainer } from "@/shared/ui";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Skeleton } from "@/shared/ui/skeleton";

// Скелетон по форме экрана заказов: четыре показателя и список.
export default function AdminOrdersLoading() {
  return (
    <PageContainer>
      <div className="flex flex-col gap-4">
        <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-[88px] w-full" />
          ))}
        </div>
        <Card className="min-w-0">
          <CardHeader className="flex-row items-center justify-between space-y-0 px-4 py-3">
            <Skeleton className="h-3 w-24" />
            <Skeleton className="h-8 w-96 max-w-full" />
          </CardHeader>
          <CardContent className="p-0">
            {Array.from({ length: 5 }).map((_, i) => (
              <div key={i} className="flex items-center gap-6 border-t px-4 py-3.5">
                <div className="flex-1 space-y-2">
                  <Skeleton className="h-4 w-56" />
                  <Skeleton className="h-3.5 w-80 max-w-full" />
                </div>
                <Skeleton className="h-8 w-36" />
              </div>
            ))}
          </CardContent>
        </Card>
      </div>
    </PageContainer>
  );
}
