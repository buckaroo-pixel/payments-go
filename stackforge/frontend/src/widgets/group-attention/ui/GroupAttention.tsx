import { Check } from "lucide-react";
import type { GroupRosterEntry } from "@/entities/group";
import { plural } from "@/shared/lib";
import { WriteNoteDialog } from "@/features/write-student-note";
import { Card, CardContent } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";

function attentionSentence(entry: GroupRosterEntry): string {
  const a = entry.attention;
  if (!a) return "";
  if (a.type === "stuck_test") {
    return `валит тест «${a.test_name}» — ${a.attempts} попыток подряд. Возможно, дело не в невнимательности, а в непонятой теме.`;
  }
  return `не заходил ${a.days} ${plural(a.days ?? 0, ["день", "дня", "дней"])}.`;
}

// Верхняя строка ростера (он уже отсортирован по нужде на бэкенде, см.
// groups.sortRosterByNeed) — единственный приоритет, который учитель должен
// увидеть сразу. Кнопка "написать студенту" — заметка через notifications
// (см. CLAUDE.md, Волна 2, Блок 7); раньше здесь стоял текст без действия —
// доставлять было нечем, это исправлено.
export function GroupAttention({ groupId, hasMembers, topEntry }: { groupId: number; hasMembers: boolean; topEntry?: GroupRosterEntry }) {
  if (!hasMembers) {
    return (
      <Card>
        <CardContent className="p-4">
          <Eyebrow className="mb-2.5">требует внимания</Eyebrow>
          <p className="text-[13px] leading-relaxed text-muted-foreground">В потоке пока нет студентов.</p>
        </CardContent>
      </Card>
    );
  }

  if (!topEntry?.attention) {
    return (
      <Card>
        <CardContent className="p-4">
          <Eyebrow tone="brand" className="mb-2.5">
            всё по плану
          </Eyebrow>
          <p className="flex items-start gap-2 text-[13px] leading-relaxed text-muted-foreground">
            <Check className="mt-0.5 size-3.5 shrink-0 text-success" />
            Никто из потока сейчас не требует внимания.
          </p>
        </CardContent>
      </Card>
    );
  }

  return (
    <Card>
      <CardContent className="p-4">
        <Eyebrow tone="state" className="mb-2.5">
          требует внимания
        </Eyebrow>
        <p className="text-[13px] leading-relaxed text-muted-foreground">
          <span className="text-foreground">{topEntry.nickname}</span> {attentionSentence(topEntry)}
        </p>
        <div className="mt-3">
          <WriteNoteDialog groupId={groupId} studentId={topEntry.user_id} studentNickname={topEntry.nickname} />
        </div>
      </CardContent>
    </Card>
  );
}
