import { notFound } from "next/navigation";
import { requireSession, isStaff } from "@/shared/session";
import { CoreApiError } from "@/shared/api";
import { getGroup } from "@/entities/group";
import { getCourse } from "@/entities/course";
import { GroupNav } from "@/widgets/group-nav";
import { PageTitle } from "@/widgets/app-shell";
import { PageContainer } from "@/shared/ui";

// Общая оболочка потока остаётся на месте между «Обзором», «Журналом» и
// «Аналитикой». Меняется только children: вкладки сохраняют отдельные URL,
// но навигация ощущается локальной, а не переходом на новый экран.
export default async function GroupLayout({ children, params }: LayoutProps<"/groups/[id]">) {
  const session = await requireSession();
  if (!isStaff(session)) notFound();

  const { id } = await params;
  let group;
  let course;
  try {
    group = await getGroup(session.accessToken, id);
    course = await getCourse(session.accessToken, group.course_id);
  } catch (err) {
    if (err instanceof CoreApiError && (err.status === 404 || err.status === 403)) notFound();
    throw err;
  }

  return (
    <PageContainer>
      <PageTitle crumb={`поток / ${group.name.toLowerCase()}`} title={course.title} />
      <GroupNav groupId={group.id} />
      {children}
    </PageContainer>
  );
}
