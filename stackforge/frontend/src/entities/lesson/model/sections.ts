import type { LessonModule } from "./types";

// Section — подряд идущие уроки одного раздела (module — null: уроки без
// раздела). Раздел — подпись на уроках, а не отдельный порядок: уроки идут в
// том порядке, в котором пришли, и новая секция начинается там, где раздел
// меняется. Поэтому если автор разнёс уроки одного раздела, заголовок
// повторится, а не потеряет уроки.
export interface LessonSection<L extends { module_id: number | null }> {
  module: LessonModule | null;
  lessons: L[];
}

export function groupLessonsByModule<L extends { module_id: number | null }>(lessons: L[], modules: LessonModule[]): LessonSection<L>[] {
  const byId = new Map(modules.map((m) => [m.id, m]));
  const sections: LessonSection<L>[] = [];
  for (const lesson of lessons) {
    const section = lesson.module_id != null ? (byId.get(lesson.module_id) ?? null) : null;
    const last = sections[sections.length - 1];
    if (last && (last.module?.id ?? null) === (section?.id ?? null)) last.lessons.push(lesson);
    else sections.push({ module: section, lessons: [lesson] });
  }
  return sections;
}
