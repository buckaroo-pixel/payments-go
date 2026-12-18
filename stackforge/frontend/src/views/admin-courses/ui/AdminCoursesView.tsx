import { requireSession } from "@/shared/session";
import { getAdminCoursesOverview } from "@/entities/course";
import { AdminCoursesTable } from "@/widgets/admin-courses-table";
import { PageContainer } from "@/shared/ui";

// Рабочий стол мастерской: то, что мы собираем по материалам вузов.
// Заголовок страницы даёт Topbar по
// routeMeta ("Курсы") — своего PageHeader здесь нет, карточка таблицы уже
// несёт заголовок ("N курсов · M в потоках").
export async function AdminCoursesView() {
  const session = await requireSession();
  const courses = await getAdminCoursesOverview(session.accessToken);

  return (
    <PageContainer>
      <AdminCoursesTable courses={courses} />
    </PageContainer>
  );
}
