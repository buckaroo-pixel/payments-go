import { requireSession } from "@/shared/session";
import { listCourseCatalog } from "@/entities/course";
import { CourseCatalog } from "@/widgets/course-catalog";
import { PageContainer } from "@/shared/ui";

export async function CoursesView() {
  const session = await requireSession();
  const courses = await listCourseCatalog(session.accessToken);

  return (
    <PageContainer>
      <CourseCatalog courses={courses} />
    </PageContainer>
  );
}
