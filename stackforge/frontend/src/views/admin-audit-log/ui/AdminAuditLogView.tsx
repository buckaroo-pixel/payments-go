import { requireSession } from "@/shared/session";
import { AUDIT_SECTIONS, listAuditLog, type AuditSection } from "@/entities/audit-log";
import { AuditLogTable } from "@/widgets/audit-log-table";
import { PageContainer } from "@/shared/ui";

// «Журнал действий» (admin): что администраторы меняли на платформе.
export async function AdminAuditLogView({ section, cursor }: { section?: string; cursor?: string }) {
  const session = await requireSession();
  const filter = AUDIT_SECTIONS.includes(section as AuditSection) ? (section as AuditSection) : "";
  const log = await listAuditLog(session.accessToken, { section: filter || undefined, cursor });
  return (
    <PageContainer>
      <AuditLogTable log={log} section={filter} />
    </PageContainer>
  );
}
