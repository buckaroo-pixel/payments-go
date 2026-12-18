"use client";

import { PageContainer } from "@/shared/ui";
import { RouteError } from "@/shared/ui/RouteError";

export default function AdminBugReportsError({ error, retry }: { error: Error & { digest?: string }; retry: () => void }) {
  return (
    <PageContainer>
      <RouteError title="Не удалось загрузить баг-репорты" error={error} retry={retry} />
    </PageContainer>
  );
}
