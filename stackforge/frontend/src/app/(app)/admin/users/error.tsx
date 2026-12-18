"use client";

import { PageContainer } from "@/shared/ui";
import { RouteError } from "@/shared/ui/RouteError";

export default function AdminUsersError({ error, retry }: { error: Error & { digest?: string }; retry: () => void }) {
  return (
    <PageContainer>
      <RouteError title="Не удалось загрузить пользователей" error={error} retry={retry} />
    </PageContainer>
  );
}
