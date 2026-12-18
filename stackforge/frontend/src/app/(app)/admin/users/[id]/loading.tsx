import { PageContainer } from "@/shared/ui";
import { Card, CardContent } from "@/shared/ui/card";
import { Skeleton } from "@/shared/ui/skeleton";

// Скелетон по форме карточки пользователя.
export default function AdminUserDetailLoading() {
  return (
    <PageContainer>
      <div className="flex flex-col gap-4">
        <Skeleton className="h-4 w-36" />
        <Card>
          <CardContent className="space-y-4 p-5">
            <Skeleton className="h-6 w-48" />
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
              {Array.from({ length: 4 }).map((_, i) => (
                <Skeleton key={i} className="h-10" />
              ))}
            </div>
            <Skeleton className="h-8 w-80" />
          </CardContent>
        </Card>
        <Card>
          <CardContent className="space-y-3 p-5">
            <Skeleton className="h-14" />
            <Skeleton className="h-14" />
          </CardContent>
        </Card>
      </div>
    </PageContainer>
  );
}
