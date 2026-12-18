"use client";

import { ChevronDown } from "lucide-react";
import type { LessonsByCourse } from "@/entities/lesson";
import { useSheetSlot } from "@/widgets/app-shell/model/active-sheet";
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from "@/shared/ui/sheet";
import { Button } from "@/shared/ui/button";
import { LessonToc } from "./LessonToc";

/**
 * Оглавление курса в шторке слева — на всех ширинах: постоянной колонки
 * оглавления на экране урока больше нет (шаги «теория → задача», см.
 * CLAUDE.md, «Каркас»). Триггер — «Урок N из M ▾» в полосе урока.
 * Шторка живёт в той же Sheet-механике, что и мобильное меню сайдбара (см.
 * widgets/app-shell/model/active-sheet — обе исключают друг друга) и
 * закрывается при переходе на другой урок.
 */
export function LessonTocSheet({
  courseId,
  courseTitle,
  activeLessonId,
  lessonsByCourse,
}: {
  courseId: string | number;
  courseTitle: string;
  activeLessonId: number;
  lessonsByCourse: LessonsByCourse;
}) {
  const tocSheet = useSheetSlot("toc");
  const { lessons } = lessonsByCourse;
  const index = lessons.findIndex((l) => l.id === activeLessonId);

  return (
    <Sheet open={tocSheet.open} onOpenChange={tocSheet.onOpenChange}>
      <SheetTrigger asChild>
        <Button variant="ghost" size="sm" className="min-w-0 shrink gap-1.5 px-2 font-mono text-[12.5px] font-normal">
          <span className="truncate">
            {index >= 0 ? `Урок ${index + 1} из ${lessons.length}` : "Оглавление курса"}
          </span>
          <ChevronDown className="size-3.5 text-muted-foreground" />
        </Button>
      </SheetTrigger>
      <SheetContent side="left" className="flex w-[300px] flex-col gap-0 p-0 pt-4">
        <SheetHeader className="sr-only">
          <SheetTitle>Оглавление курса</SheetTitle>
        </SheetHeader>
        <LessonToc
          courseId={courseId}
          courseTitle={courseTitle}
          activeLessonId={activeLessonId}
          lessonsByCourse={lessonsByCourse}
          onNavigate={() => tocSheet.onOpenChange(false)}
          className="min-h-0 flex-1 px-3"
        />
      </SheetContent>
    </Sheet>
  );
}
