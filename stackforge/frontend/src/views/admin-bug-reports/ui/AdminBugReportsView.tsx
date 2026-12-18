import { requireSession } from "@/shared/session";
import { BUG_REPORT_STATES, listBugReports, type BugReportState } from "@/entities/bug-report";
import { BugReportsTable } from "@/widgets/bug-reports-table";
import { PageContainer } from "@/shared/ui";

// «Баг-репорты» (admin): сообщения пользователей из кнопки с жучком.
export async function AdminBugReportsView({ state, cursor }: { state?: string; cursor?: string }) {
  const session = await requireSession();
  const filter = BUG_REPORT_STATES.includes(state as BugReportState) ? (state as BugReportState) : "";
  const reports = await listBugReports(session.accessToken, { state: filter || undefined, cursor });
  return (
    <PageContainer>
      <BugReportsTable reports={reports} state={filter} />
    </PageContainer>
  );
}
