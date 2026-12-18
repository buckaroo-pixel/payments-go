import { PageContainer } from "@/shared/ui";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Skeleton } from "@/shared/ui/skeleton";

export default function AdminCoursesLoading() {
  return (
    <PageContainer>
      <Card className="min-w-0">
        <CardHeader className="flex-row items-center justify-between gap-3 space-y-0 px-4 py-3">
          <Skeleton className="h-3 w-36" />
          <Skeleton className="h-9 w-32" />
        </CardHeader>
        <CardContent className="space-y-px p-0 pb-1">
          {Array.from({ length: 6 }).map((_, i) => (
            <div key={i} className="flex items-center gap-4 border-t px-4 py-3">
              <Skeleton className="h-4 flex-1" />
              <Skeleton className="hidden h-3.5 w-40 lg:block" />
              <Skeleton className="hidden h-3.5 w-32 sm:block" />
              <Skeleton className="hidden h-3.5 w-20 md:block" />
            </div>
          ))}
        </CardContent>
      </Card>
    </PageContainer>
  );
}
