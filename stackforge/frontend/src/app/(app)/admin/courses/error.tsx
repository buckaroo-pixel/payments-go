"use client";

import { PageContainer } from "@/shared/ui";
import { RouteError } from "@/shared/ui/RouteError";

export default function AdminCoursesError({ error, retry }: { error: Error & { digest?: string }; retry: () => void }) {
  return (
    <PageContainer>
      <RouteError title="Не удалось загрузить курсы" error={error} retry={retry} />
    </PageContainer>
  );
}
