import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { AuditEntry, AuditSection } from "../model/types";

// Страница журнала действий админов, свежие сверху; section — раздел (пусто — все).
export function listAuditLog(accessToken: string, { section, cursor }: { section?: AuditSection; cursor?: string } = {}) {
  return coreApiFetch<Page<AuditEntry>>("/admin/audit-log", { accessToken, query: { section, cursor } });
}
