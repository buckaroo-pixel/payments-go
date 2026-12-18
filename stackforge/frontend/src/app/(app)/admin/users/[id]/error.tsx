"use client";

import { PageContainer } from "@/shared/ui";
import { RouteError } from "@/shared/ui/RouteError";

export default function AdminUserDetailError({ error, retry }: { error: Error & { digest?: string }; retry: () => void }) {
  return (
    <PageContainer>
      <RouteError title="Не удалось загрузить пользователя" error={error} retry={retry} />
    </PageContainer>
  );
}
