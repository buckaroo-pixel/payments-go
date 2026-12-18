import { requireSession } from "@/shared/session";
import { listMissions } from "@/entities/task";
import { AdminMissionsTable } from "@/widgets/admin-missions-table";
import { PageContainer } from "@/shared/ui";

// "Каталог задач" — самостоятельный пункт меню мастерской, не подэкран
// "Курсов": заголовок даёт Topbar по routeMeta, ссылки "назад" нет — идти
// назад некуда. Создание задачи — ember в шапке таблицы (шторка). Каталог
// приходит страницами (GET /tasks без sort — по дате создания): первую
// рисует сервер, «Показать ещё» дописывает следующие (AdminMissionRows).
export async function AdminMissionsView() {
  const session = await requireSession();
  const page = await listMissions(session.accessToken);

  return (
    <PageContainer>
      <AdminMissionsTable page={page} />
    </PageContainer>
  );
}
