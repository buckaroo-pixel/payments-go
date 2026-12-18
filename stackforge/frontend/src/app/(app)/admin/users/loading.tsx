import { PageContainer } from "@/shared/ui";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Skeleton } from "@/shared/ui/skeleton";

export default function AdminUsersLoading() {
  return (
    <PageContainer>
      <Card className="min-w-0">
        <CardHeader className="flex-col gap-3 space-y-0 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
          <Skeleton className="h-3 w-32" />
          <div className="flex flex-wrap items-center gap-2">
            <Skeleton className="h-9 w-56" />
            <Skeleton className="h-9 w-44" />
            <Skeleton className="h-9 w-20" />
          </div>
        </CardHeader>
        <CardContent className="space-y-px p-0 pb-1">
          {Array.from({ length: 8 }).map((_, i) => (
            <div key={i} className="flex items-center gap-4 border-t px-4 py-3">
              <Skeleton className="h-4 flex-1" />
              <Skeleton className="hidden h-3.5 w-48 md:block" />
              <Skeleton className="h-8 w-44" />
              <Skeleton className="hidden h-3.5 w-24 md:block" />
            </div>
          ))}
        </CardContent>
      </Card>
    </PageContainer>
  );
}
