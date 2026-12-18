import Link from "next/link";
import { ArrowRight } from "lucide-react";
import type { EnrollmentView } from "@/entities/enrollment";
import type { LessonListItem } from "@/entities/lesson";
import { Card, CardContent } from "@/shared/ui/card";
import { Progress } from "@/shared/ui/progress";
import { Eyebrow } from "@/shared/ui/kit";
import { Button } from "@/shared/ui/button";

// Единственный ember на Главной — "Продолжить"/"Открыть курс" здесь (см.
// CLAUDE.md, "Шаг 6"): при полном прохождении курса действие ведёт в
// миссии уже без ember — продолжать в этом курсе больше нечего.
export function CoursePath({
  activeCourse,
  nextLesson,
  completed,
  secondary,
}: {
  activeCourse: EnrollmentView;
  nextLesson: LessonListItem | null;
  completed: boolean;
  secondary: EnrollmentView[];
}) {
  return (
    <div className="flex flex-col gap-4">
      <Card>
        <CardContent className="flex flex-col items-stretch gap-4 p-5 sm:flex-row sm:items-center sm:gap-5">
          <div className="min-w-0 flex-1">
            <Eyebrow tone="brand">продолжить путь</Eyebrow>
            <div className="mt-2 font-mono text-[19px] font-bold tracking-tight">{activeCourse.course_title}</div>
            {completed ? (
              <p className="mt-1.5 text-[13.5px] text-muted-foreground">Курс пройден полностью.</p>
            ) : nextLesson ? (
              <p className="mt-1.5 truncate text-[13.5px] text-muted-foreground">{nextLesson.title}</p>
            ) : (
              <p className="mt-1.5 text-[13.5px] text-muted-foreground">Остались задачи вне уроков.</p>
            )}
            <div className="mt-3.5 flex items-center gap-3">
              <Progress value={activeCourse.progress} className="h-1.5" />
              <span className="font-mono text-[12px] text-muted-foreground">{activeCourse.progress}%</span>
            </div>
          </div>
          {completed ? (
            <Button variant="outline" className="h-11 shrink-0 gap-2 sm:w-auto" asChild>
              <Link href="/missions">
                Открыть миссии
                <ArrowRight className="size-4" />
              </Link>
            </Button>
          ) : (
            <Button className="h-11 shrink-0 gap-2 sm:w-auto" asChild>
              <Link href={nextLesson ? `/courses/${activeCourse.course_id}/lessons/${nextLesson.id}` : `/courses/${activeCourse.course_id}`}>
                {nextLesson ? "Продолжить урок" : "Открыть курс"}
                <ArrowRight className="size-4" />
              </Link>
            </Button>
          )}
        </CardContent>
      </Card>

      {secondary.length > 0 && (
        <div className="flex flex-col gap-4 sm:flex-row">
          {secondary.map((e) => (
            <Card key={e.id} className="flex-1">
              <CardContent className="p-4">
                <div className="font-mono text-[16px] font-bold tracking-tight">{e.course_title}</div>
                <p className="mt-1.5 font-mono text-[12px] text-muted-foreground">{e.progress}% пройдено</p>
                <Progress value={e.progress} className="mt-3.5 h-1.5" />
                <Button variant="link" className="mt-2 h-auto p-0 font-mono text-[12px] text-brand" asChild>
                  <Link href={`/courses/${e.course_id}`}>{e.progress > 0 ? "продолжить" : "начать путь"} →</Link>
                </Button>
              </CardContent>
            </Card>
          ))}
        </div>
      )}
    </div>
  );
}
