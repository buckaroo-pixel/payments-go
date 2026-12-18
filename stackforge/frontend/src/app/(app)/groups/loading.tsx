import { PageContainer, PageHeader } from "@/shared/ui";
import { Card, CardContent } from "@/shared/ui/card";
import { Skeleton } from "@/shared/ui/skeleton";

// Скелетон по форме карточной сетки потоков — см. CLAUDE.md, "Дизайн-система"
// → "Состояния". Заголовок неизвестен до роли (учитель/админ), общий
// нейтральный плейсхолдер не пляшет при подгрузке настоящего.
export default function GroupsLoading() {
  return (
    <PageContainer>
      <PageHeader title={<Skeleton className="h-7 w-40" />} />
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {Array.from({ length: 3 }).map((_, i) => (
          <Card key={i}>
            <CardContent className="flex items-center gap-3 p-4">
              <div className="min-w-0 flex-1 space-y-2">
                <Skeleton className="h-3 w-20" />
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-3 w-16" />
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
    </PageContainer>
  );
}
