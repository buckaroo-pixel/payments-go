import type { LessonSchedule } from "@/entities/lesson";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

const WHEN = { dateStyle: "long", timeStyle: "short" } as const;

// LessonScheduleBanner — мягкое предупреждение на странице урока по расписанию
// потока: «ещё не открыт по плану» или «срок прошёл». Только подсказка — урок
// доступен и сдать задачу можно в любой момент (замков в курсе нет); у открытого
// урока и у сданного баннера нет.
export function LessonScheduleBanner({ schedule }: { schedule: LessonSchedule | undefined }) {
  if (!schedule) return null;
  if (schedule.state === "upcoming" && schedule.opens_at) {
    return (
      <p role="status" className="mb-5 rounded border border-state/30 bg-state-soft px-3.5 py-2.5 text-[13.5px]">
        По расписанию потока этот урок откроется <LocalDateTime value={schedule.opens_at} options={WHEN} />. Изучать его можно уже сейчас —
        преподаватель ждёт сдачу позже.
      </p>
    );
  }
  if (schedule.state === "overdue" && schedule.due_at) {
    return (
      <p role="status" className="mb-5 rounded border border-state/30 bg-state-soft px-3.5 py-2.5 text-[13.5px]">
        Срок сдачи по расписанию потока прошёл <LocalDateTime value={schedule.due_at} options={WHEN} />. Сдать задачи можно и сейчас — преподаватель
        увидит, что сдано после срока.
      </p>
    );
  }
  if (schedule.state === "due_soon" && schedule.due_at) {
    return (
      <p role="status" className="mb-5 rounded border border-border px-3.5 py-2.5 text-[13.5px]">
        Срок сдачи по расписанию потока — <LocalDateTime value={schedule.due_at} options={WHEN} />.
      </p>
    );
  }
  return null;
}
