import { requireSession } from "@/shared/session";
import { DEMO_REQUEST_STATES, listDemoRequests, type DemoRequestState } from "@/entities/demo-request";
import { DemoRequestsTable } from "@/widgets/demo-requests-table";
import { PageContainer } from "@/shared/ui";

// «Заявки на демо» (admin): формы вузов с лендинга.
export async function AdminDemoRequestsView({ state, cursor }: { state?: string; cursor?: string }) {
  const session = await requireSession();
  const filter = DEMO_REQUEST_STATES.includes(state as DemoRequestState) ? (state as DemoRequestState) : "";
  const requests = await listDemoRequests(session.accessToken, { state: filter || undefined, cursor });
  return (
    <PageContainer>
      <DemoRequestsTable requests={requests} state={filter} />
    </PageContainer>
  );
}
