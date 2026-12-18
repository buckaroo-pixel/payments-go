"use client";

import { RouteError } from "@/shared/ui/RouteError";

export default function GroupError({ error, retry }: { error: Error & { digest?: string }; retry: () => void }) {
  return <RouteError title="Не удалось загрузить поток" error={error} retry={retry} />;
}
