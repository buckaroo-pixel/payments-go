"use client";

import { Plus } from "lucide-react";
import { CreateCourseForm } from "./CreateCourseForm";
import { Button } from "@/shared/ui/button";
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from "@/shared/ui/sheet";

// Единственный ember на экране "Курсы" — сама форма живёт в шторке, не
// раскрывается инлайн: создание курса — редкое действие, держать форму
// всегда на экране незачем (см. CLAUDE.md, "Курсы" — "Новый курс" — кнопка,
// не отдельный маршрут).
export function CreateCourseButton() {
  return (
    <Sheet>
      <SheetTrigger asChild>
        <Button className="h-9 shrink-0 gap-1.5 text-[13px]">
          <Plus className="size-4" />
          Новый курс
        </Button>
      </SheetTrigger>
      <SheetContent>
        <SheetHeader>
          <SheetTitle>Новый курс</SheetTitle>
        </SheetHeader>
        <CreateCourseForm />
      </SheetContent>
    </Sheet>
  );
}
