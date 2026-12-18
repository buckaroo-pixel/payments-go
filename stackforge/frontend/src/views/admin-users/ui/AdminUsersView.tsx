import { requireSession } from "@/shared/session";
import { getMe, listAdminUsers, USER_ROLES, USER_SORTS, USER_STATUSES, type UserRole, type UserSort, type UserStatus } from "@/entities/user";
import { AdminUsersTable } from "@/widgets/admin-users-table";
import { PageContainer } from "@/shared/ui";

// Экран «Пользователи» (admin): поиск, фильтры, порядок, смена роли, переход
// в карточку. Заголовок даёт Topbar по routeMeta, своего PageHeader нет.
export async function AdminUsersView({
  q,
  role,
  status,
  sort,
  cursor,
}: {
  q?: string;
  role?: string;
  status?: string;
  sort?: string;
  cursor?: string;
}) {
  const session = await requireSession();
  // Мусор из URL — без фильтра, а не ошибка.
  const filter = {
    q: (q ?? "").trim(),
    role: USER_ROLES.includes(role as UserRole) ? (role as UserRole) : "",
    status: USER_STATUSES.includes(status as UserStatus) ? (status as UserStatus) : "",
    sort: USER_SORTS.includes(sort as UserSort) ? (sort as UserSort) : "created",
  };

  const [me, users] = await Promise.all([
    getMe(session.accessToken),
    listAdminUsers(session.accessToken, { ...filter, cursor }),
  ]);

  return (
    <PageContainer>
      <AdminUsersTable users={users} filter={filter} meId={me.id} />
    </PageContainer>
  );
}
