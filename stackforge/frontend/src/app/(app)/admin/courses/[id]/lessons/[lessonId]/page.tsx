import { redirect } from "next/navigation";

// Старая страница редактирования урока заменена мастером (см.
// widgets/lesson-constructor, CLAUDE.md "Шаг 7"/"Шаг 9") — никто на неё
// больше не ссылается, но у кого-то может быть старая закладка на этот URL,
// поэтому редирект, а не 404.
export default async function Page({ params }: PageProps<"/admin/courses/[id]/lessons/[lessonId]">) {
  const { lessonId } = await params;
  redirect(`/admin/constructor?lessonId=${lessonId}`);
}
