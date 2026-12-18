import { requireSession, isStaff } from "@/shared/session";
import { getSelfDuelPool, listCatalogTags, listMissions, type CatalogFilter, type CatalogSort, type Task } from "@/entities/task";
import { getBranchProgress } from "@/entities/branch-progress";
import { getMe } from "@/entities/user";
import { getMyPracticeStrip } from "@/entities/activity";
import { MissionCatalog } from "@/widgets/mission-catalog";
import { PageContainer } from "@/shared/ui";

// Миссии — каталог задач вне курсов: первая страница под фильтр и порядок
// из адреса (GET /tasks — фильтр, порядок, окно, статистика и состояние
// зрителя считает сервер, см. backend, handleListMissions), чипы тегов
// выбранной ветки (GET /tasks/tags?branch=), прогресс по веткам (GET /me/branch-progress),
// профиль/ранг (GET /me — «мастерская ступень» в карточке «Ветки»),
// 14-дневная полоса практики (GET /me/activity/practice-strip) и, студенту,
// пул карточки «Задача на вырост» (GET /me/self-duel-pool).
export async function MissionsView({ filter, sort }: { filter: CatalogFilter; sort: CatalogSort }) {
  const session = await requireSession();
  const isStudent = !isStaff(session);
  const [page, tags, branchProgress, me, practiceStrip, selfDuelPool] = await Promise.all([
    listMissions(session.accessToken, { ...filter, sort }),
    listCatalogTags(session.accessToken, filter.branch),
    getBranchProgress(session.accessToken),
    getMe(session.accessToken),
    getMyPracticeStrip(session.accessToken),
    isStudent ? getSelfDuelPool(session.accessToken) : Promise.resolve<Task[]>([]),
  ]);

  return (
    <PageContainer>
      <MissionCatalog
        page={page}
        tags={tags}
        filter={filter}
        sort={sort}
        branchProgress={branchProgress}
        me={me}
        practiceDays={practiceStrip.days}
        selfDuelPool={selfDuelPool}
        isStudent={isStudent}
      />
    </PageContainer>
  );
}
